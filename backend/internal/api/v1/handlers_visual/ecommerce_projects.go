package handlers_visual

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/google/uuid"
)

type ecommerceSlotOverride struct {
	SlotKey      string    `json:"slot_key"`
	CustomPrompt string    `json:"custom_prompt"`
	UpdatedAt    time.Time `json:"updated_at"`
	UpdatedBy    string    `json:"updated_by,omitempty"`
}

type ecommerceProjectView struct {
	ID                   string                           `json:"id"`
	WorkspaceID          string                           `json:"workspace_id"`
	MasterAssetID        string                           `json:"master_asset_id"`
	ProductName          string                           `json:"product_name"`
	PlatformTemplate     string                           `json:"platform_template"`
	DeliveryTier         string                           `json:"delivery_tier"`
	CoreSelling          string                           `json:"core_selling_points"`
	TargetAudience       string                           `json:"target_audience"`
	StyleNotes           string                           `json:"style_notes"`
	CopyIntro            string                           `json:"copy_intro"`
	CopyDetail           string                           `json:"copy_detail"`
	CopySpecs            string                           `json:"copy_specs"`
	ProductSHA256        string                           `json:"product_sha256,omitempty"`
	ClientRequestID      string                           `json:"client_request_id,omitempty"`
	SlotOverrides        map[string]ecommerceSlotOverride `json:"slot_overrides,omitempty"`
	CanRetry             bool                             `json:"can_retry,omitempty"`
	LastTaskID           string                           `json:"last_task_id,omitempty"`
	ErrorMessage         string                           `json:"error_message,omitempty"`
	Status               string                           `json:"status"`
	Slots                []ecommerceSlot                  `json:"slots"`
	CategoryProgress     map[string]any                   `json:"category_progress"`
	StartedAt            *time.Time                       `json:"started_at,omitempty"`
	FinishedAt           *time.Time                       `json:"finished_at,omitempty"`
	ActiveDurationMs     int64                            `json:"active_duration_ms"`
	GenerationDurationMs int64                            `json:"generation_duration_ms"`
	CreatedAt            time.Time                        `json:"created_at"`
	UpdatedAt            time.Time                        `json:"updated_at"`
}

// 内存项目兜底（仅当无 PostgreSQL 连接的单元测试环境下生效）
var memEcomStore = struct {
	sync.RWMutex
	items map[string]*ecommerceProjectView
}{items: map[string]*ecommerceProjectView{}}

func buildEcommerceSlots(productName string, plat ecommercePlatform, tier ecommerceTier, selling, audience, styleNotes, copyIntro, copyDetail, copySpecs string) []ecommerceSlot {
	return buildEcommerceSlotsWithCatalog(nil, productName, plat, tier, selling, audience, styleNotes, copyIntro, copyDetail, copySpecs)
}

func buildEcommerceSlotsWithCatalog(d *common.Deps, productName string, plat ecommercePlatform, tier ecommerceTier, selling, audience, styleNotes, copyIntro, copyDetail, copySpecs string) []ecommerceSlot {
	cat := loadEcommerceVariantsCatalog(d)
	baseLock := fmt.Sprintf("严格保持参考商品母图「%s」的外观、比例、颜色、材质、Logo文字与部件数量完全一致，禁止改款换色或虚构配件；平台模板：%s（%s）；卖点：%s；受众：%s；补充：%s。",
		productName, plat.Name, plat.StyleGuide, selling, audience, styleNotes)
	facts := strings.TrimSpace(strings.Join([]string{copyIntro, copyDetail, copySpecs}, "；"))
	if facts != "" {
		baseLock += " 已提供原文事实：" + truncateRunes(facts, 180) + "。"
	}
	slots := make([]ecommerceSlot, 0, tier.Total)
	idx := 1

	mainTotal := tier.Breakdown["main"]
	for i := 0; i < mainTotal; i++ {
		v := cat.MainVariants[i%len(cat.MainVariants)]
		prompt := fmt.Sprintf("%s 本组唯一主图槽位 %s（%s，第 %d/%d 张）：机位为%s；构图为%s；用途是%s；环境禁忌：%s。禁止退化为同背景只换文案或镜像构图；按 1:1 安全区完整保留主体。",
			baseLock, v.Key, v.Label, i+1, mainTotal, v.Camera, v.Composition, v.Purpose, v.Environment)
		slots = append(slots, ecommerceSlot{
			Index: idx, SlotKey: v.Key, Category: "main", DirName: "01_商品主图", Title: v.Label,
			VariantKey: v.Key, VariantLabel: v.Label, VisualBrief: v.Purpose,
			DeliveryAspect: "1:1", DeliveryFormat: "1024x1024", Size: "1024x1024",
			Disclosure: "AI生成电商候选图", Prompt: prompt, Status: queue.StatusQueued,
		})
		idx++
	}

	detailTotal := tier.Breakdown["detail"]
	for i := 0; i < detailTotal; i++ {
		v := cat.DetailVariants[i%len(cat.DetailVariants)]
		prompt := fmt.Sprintf("%s 本组唯一详情模块 %s（%s，第 %d/%d 张）：模块为“%s”；版式为“%s”；主题是“%s”；版式禁忌：%s。禁止做成商品主图或仅换标题复用版式；按 3:4 安全区居中构图。",
			baseLock, v.Key, v.Label, i+1, detailTotal, v.Module, v.Layout, v.Theme, v.Visual)
		slots = append(slots, ecommerceSlot{
			Index: idx, SlotKey: v.Key, Category: "detail", DirName: "02_商品详情页", Title: v.Label,
			VariantKey: v.Key, VariantLabel: v.Label, VisualBrief: v.Theme,
			DeliveryAspect: "3:4", DeliveryFormat: "1080x1440", Size: "896x1152",
			Disclosure: "AI生成电商候选图", Prompt: prompt, Status: queue.StatusQueued,
		})
		idx++
	}

	buyerTotal := tier.Breakdown["buyer_show"]
	for i := 0; i < buyerTotal; i++ {
		v := cat.BuyerVariants[i%len(cat.BuyerVariants)]
		prompt := fmt.Sprintf("%s 本组唯一 AI 场景示意 %s（%s，第 %d/%d 张）：%s。场所、拍摄距离与人物动作须与同组明显区分，禁止伪造买家评论截图或星级；按 3:4 安全区构图。",
			baseLock, v.Key, v.Label, i+1, buyerTotal, v.Visual)
		slots = append(slots, ecommerceSlot{
			Index: idx, SlotKey: v.Key, Category: "buyer_show", DirName: "03_AI买家秀", Title: v.Label,
			VariantKey: v.Key, VariantLabel: v.Label, VisualBrief: v.Visual,
			DeliveryAspect: "3:4", DeliveryFormat: "1080x1440", Size: "896x1152",
			Disclosure: "AI场景示意，非真实买家评价", Prompt: prompt, Status: queue.StatusQueued,
		})
		idx++
	}

	longSpecs := []struct {
		key, ch, title, label, brief string
	}{
		{"LONG_WECHAT", "wechat", "微信朋友圈长图-超长图-01", "微信朋友圈/视频号超长详情图", "微信暗金主题 1080xauto：主图、详情页与8节中文文案本地拼合"},
		{"LONG_XIAOHONGSHU", "xiaohongshu", "小红书长图-超长图-01", "小红书超长详情图", "小红书暖粉主题 1080xauto：主图、详情页与8节中文文案本地拼合"},
	}
	longCount := tier.Breakdown["long_poster"]
	for i := 0; i < longCount && i < len(longSpecs); i++ {
		ls := longSpecs[i]
		slots = append(slots, ecommerceSlot{
			Index: idx, SlotKey: ls.key, Category: "long_poster", DirName: "04_电商超长图", Title: ls.title,
			VariantKey: ls.key, VariantLabel: ls.label, VisualBrief: ls.brief, Channel: ls.ch,
			DeliveryAspect: "ultra-long", DeliveryFormat: "1080xauto", Size: "1080xauto",
			Disclosure: "AI生成素材本地组合，发布前请人工复核文字",
			Prompt:     fmt.Sprintf("本机 CPU 零算力拼合 %s（%s）：基于已完成主图、详情页与原文绑定文案组合 1080xauto 长图", ls.label, ls.ch),
			Status:     queue.StatusQueued,
		})
		idx++
	}
	return slots
}

func summarizeCategoryProgress(slots []ecommerceSlot) map[string]any {
	cats := []string{"main", "detail", "buyer_show", "long_poster"}
	out := make(map[string]any, len(cats))
	for _, c := range cats {
		total, done, failed, running := 0, 0, 0, 0
		for _, s := range slots {
			if s.Category != c {
				continue
			}
			total++
			switch s.Status {
			case queue.StatusCompleted:
				done++
			case queue.StatusFailed:
				failed++
			case queue.StatusRunning:
				running++
			}
		}
		out[c] = map[string]int{"total": total, "completed": done, "failed": failed, "running": running}
	}
	return out
}

func findEcommerceProjectByClientRequestID(ctx context.Context, d *common.Deps, wsID, clientReqID string) (*ecommerceProjectView, bool) {
	if clientReqID == "" {
		return nil, false
	}
	if !hasDB(d) {
		memEcomStore.RLock()
		defer memEcomStore.RUnlock()
		for _, p := range memEcomStore.items {
			if p.WorkspaceID == wsID && p.ClientRequestID == clientReqID {
				cp := cloneEcommerceProject(p)
				return cp, true
			}
		}
		return nil, false
	}
	var id string
	err := d.DB.Pool.QueryRow(ctx, `
		SELECT id FROM ecommerce_projects WHERE workspace_id=$1 AND client_request_id=$2 LIMIT 1
	`, wsID, clientReqID).Scan(&id)
	if err != nil || id == "" {
		return nil, false
	}
	proj, err := loadEcommerceProject(ctx, d, wsID, id)
	return proj, err == nil
}

func handleCreateEcommerceProject(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		var req struct {
			ClientRequestID  string `json:"client_request_id"`
			RequestID        string `json:"request_id"`
			MasterAssetID    string `json:"master_asset_id"`
			ProductName      string `json:"product_name"`
			PlatformTemplate string `json:"platform_template"`
			DeliveryTier     string `json:"delivery_tier"`
			CoreSelling      string `json:"core_selling_points"`
			TargetAudience   string `json:"target_audience"`
			StyleNotes       string `json:"style_notes"`
			CopyIntro        string `json:"copy_intro"`
			CopyDetail       string `json:"copy_detail"`
			CopySpecs        string `json:"copy_specs"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		rawReqID := strings.TrimSpace(req.ClientRequestID)
		if rawReqID == "" {
			rawReqID = strings.TrimSpace(req.RequestID)
		}
		clientReqID, reqErr := validateEcommerceClientRequestID(rawReqID)
		if reqErr != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, reqErr.Error())
			return
		}
		if existing, hit := findEcommerceProjectByClientRequestID(r.Context(), d, claims.WorkspaceID, clientReqID); hit {
			common.OK(w, map[string]any{"project": existing, "task_id": existing.LastTaskID, "deduplicated": true})
			return
		}
		if req.ProductName == "" || req.MasterAssetID == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "product_name 与 master_asset_id 不能为空")
			return
		}
		plat, okP := findEcommercePlatform(req.PlatformTemplate)
		if !okP {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "不支持的电商平台模板")
			return
		}
		tier, okT := findEcommerceTier(req.DeliveryTier)
		if !okT {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "不支持的交付档位（仅支持 v1_flagship/v2_standard/v3_lite）")
			return
		}
		masterPart, _, err := loadAssetFilePart(r.Context(), d, claims.WorkspaceID, req.MasterAssetID)
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "加载商品母图失败: "+err.Error())
			return
		}
		if _, mErr := validateEcommerceMasterImage(masterPart); mErr != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, mErr.Error())
			return
		}
		productSHA := computeProductSHA256(masterPart.Data)
		slots := buildEcommerceSlotsWithCatalog(d, req.ProductName, plat, tier, req.CoreSelling, req.TargetAudience, req.StyleNotes, req.CopyIntro, req.CopyDetail, req.CopySpecs)
		now := time.Now()
		proj := &ecommerceProjectView{
			ID: "ecp_" + uuid.NewString()[:12], WorkspaceID: claims.WorkspaceID, MasterAssetID: req.MasterAssetID,
			ProductName: req.ProductName, PlatformTemplate: plat.ID, DeliveryTier: tier.ID,
			CoreSelling: req.CoreSelling, TargetAudience: req.TargetAudience, StyleNotes: req.StyleNotes,
			CopyIntro: req.CopyIntro, CopyDetail: req.CopyDetail, CopySpecs: req.CopySpecs,
			ProductSHA256: productSHA, ClientRequestID: clientReqID,
			SlotOverrides: map[string]ecommerceSlotOverride{}, Status: queue.StatusQueued,
			Slots: slots, CategoryProgress: summarizeCategoryProgress(slots), CreatedAt: now, UpdatedAt: now,
		}
		finalizeEcommerceProjectCreate(w, r, d, claims, proj, masterPart)
	}
}

func cloneEcommerceProject(p *ecommerceProjectView) *ecommerceProjectView {
	if p == nil {
		return nil
	}
	cp := *p
	cp.Slots = append([]ecommerceSlot(nil), p.Slots...)
	if p.SlotOverrides != nil {
		cp.SlotOverrides = make(map[string]ecommerceSlotOverride, len(p.SlotOverrides))
		for k, v := range p.SlotOverrides {
			cp.SlotOverrides[k] = v
		}
	}
	return &cp
}

func finalizeEcommerceProjectCreate(w http.ResponseWriter, r *http.Request, d *common.Deps, claims *security.Claims, proj *ecommerceProjectView, masterPart srvor.FilePart) {
	task, err := createAsyncTask(r.Context(), d, &queue.Task{
		WorkspaceID:     claims.WorkspaceID,
		UserID:          claims.UserID,
		Module:          "ecommerce",
		SubMode:         proj.DeliveryTier,
		Engine:          "srvor_local",
		PricingKey:      "ecommerce",
		PricingQuantity: len(proj.Slots),
		Title:           fmt.Sprintf("电商套图 · %s (%d张)", proj.ProductName, len(proj.Slots)),
		SegTotal:        len(proj.Slots),
		Stage:           "排队生成电商四分类套图",
		ParamsSnapshot: map[string]any{
			"project_id": proj.ID, "platform": proj.PlatformTemplate, "tier": proj.DeliveryTier,
			"master_asset_id": proj.MasterAssetID, "product_sha256": proj.ProductSHA256,
			"client_request_id": proj.ClientRequestID,
		},
	})
	if err != nil {
		common.WriteTaskCreateError(w, err)
		return
	}
	proj.LastTaskID = task.ID
	if err := saveEcommerceProject(r.Context(), d, claims.UserID, proj, true); err != nil {
		updateTaskProgress(r.Context(), d, claims.WorkspaceID, task.ID, queue.StatusFailed, 0, 0, len(proj.Slots), "保存电商套图项目失败", err.Error(), "", nil)
		common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
		return
	}
	launchEcommerceSlots(d, claims.WorkspaceID, claims.UserID, task.ID, proj, masterPart, false)
	common.OK(w, map[string]any{"project": proj, "task_id": task.ID, "product_sha256": proj.ProductSHA256})
}
