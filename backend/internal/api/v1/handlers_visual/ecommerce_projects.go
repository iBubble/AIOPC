package handlers_visual

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/google/uuid"
)

type ecommerceProjectView struct {
	ID               string          `json:"id"`
	WorkspaceID      string          `json:"workspace_id"`
	MasterAssetID    string          `json:"master_asset_id"`
	ProductName      string          `json:"product_name"`
	PlatformTemplate string          `json:"platform_template"`
	DeliveryTier     string          `json:"delivery_tier"`
	CoreSelling      string          `json:"core_selling_points"`
	TargetAudience   string          `json:"target_audience"`
	StyleNotes       string          `json:"style_notes"`
	CopyIntro        string          `json:"copy_intro"`
	CopyDetail       string          `json:"copy_detail"`
	CopySpecs        string          `json:"copy_specs"`
	Status           string          `json:"status"`
	Slots            []ecommerceSlot `json:"slots"`
	CategoryProgress map[string]any  `json:"category_progress"`
	CreatedAt        time.Time       `json:"created_at"`
	UpdatedAt        time.Time       `json:"updated_at"`
}

// 内存项目兜底（仅当无 PostgreSQL 连接的单元测试环境下生效）
var memEcomStore = struct {
	sync.RWMutex
	items map[string]*ecommerceProjectView
}{items: map[string]*ecommerceProjectView{}}

func buildEcommerceSlots(productName string, plat ecommercePlatform, tier ecommerceTier, selling, audience, styleNotes, copyIntro, copyDetail, copySpecs string) []ecommerceSlot {
	mainTitles := []string{"核心主视觉", "场景主图", "卖点主图", "规格主图", "材质特写", "使用演示", "组合陈列", "品牌氛围", "活动封面"}
	detailTitles := []string{"核心亮点海报", "场景痛点对比", "材质工艺特写", "功能结构解析", "尺寸规格示意", "多角度实拍", "适用人群展示", "包装礼盒展示", "品牌保障收尾"}
	buyerTitles := []string{"客厅自然光实拍", "桌面开箱场景", "户外随身使用", "居家日常搭配", "近景手持展示"}
	longTitles := []string{"微信朋友圈电商超长图", "小红书种草长图版"}

	baseConstraint := fmt.Sprintf("严格保持参考商品母图「%s」的外观轮廓、颜色、结构与商标完全一致，绝不变形；风格：%s；卖点：%s；受众：%s；补充：%s。",
		productName, plat.StyleGuide, selling, audience, styleNotes)
	introHint := strings.TrimSpace(copyIntro)
	detailHint := strings.TrimSpace(copyDetail)
	specsHint := strings.TrimSpace(copySpecs)
	slots := make([]ecommerceSlot, 0, tier.Total)
	idx := 1
	addGroup := func(cat, dir, size string, titles []string, count int, suffix, copyCtx string) {
		for i := 0; i < count; i++ {
			title := titles[i%len(titles)]
			extra := ""
			if copyCtx != "" {
				extra = " 文案视觉呼应：" + truncateRunes(copyCtx, 120) + "。"
			}
			slots = append(slots, ecommerceSlot{
				Index:    idx,
				Category: cat,
				DirName:  dir,
				Title:    title,
				Size:     size,
				Prompt:   fmt.Sprintf("%s 本图用途：%s（%s）。%s%s", baseConstraint, title, dir, suffix, extra),
				Status:   queue.StatusQueued,
			})
			idx++
		}
	}
	addGroup("main", "01_商品主图", "1024x1024", mainTitles, tier.Breakdown["main"], "商业电商 1:1 高清主图构图，突出商品主体，画面干净无乱码文字。", introHint)
	addGroup("detail", "02_商品详情页", "896x1152", detailTitles, tier.Breakdown["detail"], "3:4 电商详情页独立版式视觉底图，预留干净排版留白，画质锐利。", strings.TrimSpace(detailHint+" "+specsHint))
	addGroup("buyer_show", "03_AI买家秀", "896x1152", buyerTitles, tier.Breakdown["buyer_show"], "真实自然光日常实拍买家秀质感，手机/单反自然景深，亲切可信。", introHint)
	addGroup("long_poster", "04_电商超长图", "768x1344", longTitles, tier.Breakdown["long_poster"], "9:16 竖版社交媒体种草长图视觉构图，层次分明高转化。", strings.TrimSpace(introHint+" "+detailHint))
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

func handleCreateEcommerceProject(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		var req struct {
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

		slots := buildEcommerceSlots(req.ProductName, plat, tier, req.CoreSelling, req.TargetAudience, req.StyleNotes, req.CopyIntro, req.CopyDetail, req.CopySpecs)
		now := time.Now()
		proj := &ecommerceProjectView{
			ID:               "ecp_" + uuid.NewString()[:12],
			WorkspaceID:      claims.WorkspaceID,
			MasterAssetID:    req.MasterAssetID,
			ProductName:      req.ProductName,
			PlatformTemplate: plat.ID,
			DeliveryTier:     tier.ID,
			CoreSelling:      req.CoreSelling,
			TargetAudience:   req.TargetAudience,
			StyleNotes:       req.StyleNotes,
			CopyIntro:        req.CopyIntro,
			CopyDetail:       req.CopyDetail,
			CopySpecs:        req.CopySpecs,
			Status:           queue.StatusQueued,
			Slots:            slots,
			CategoryProgress: summarizeCategoryProgress(slots),
			CreatedAt:        now,
			UpdatedAt:        now,
		}
		if err := saveEcommerceProject(r.Context(), d, claims.UserID, proj, true); err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		task, err := createAsyncTask(r.Context(), d, &queue.Task{
			WorkspaceID: claims.WorkspaceID,
			UserID:      claims.UserID,
			Module:      "ecommerce",
			SubMode:     tier.ID,
			Engine:      "srvor_local",
			Title:       fmt.Sprintf("电商套图 · %s (%d张)", proj.ProductName, tier.Total),
			SegTotal:    len(slots),
			Stage:       "排队生成电商四分类套图",
			ParamsSnapshot: map[string]any{
				"project_id": proj.ID, "platform": plat.ID, "tier": tier.ID, "master_asset_id": req.MasterAssetID,
			},
		})
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		launchEcommerceSlots(d, claims.WorkspaceID, claims.UserID, task.ID, proj, masterPart, false)
		common.OK(w, map[string]any{"project": proj, "task_id": task.ID})
	}
}
