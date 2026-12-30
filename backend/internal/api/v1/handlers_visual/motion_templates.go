package handlers_visual

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/google/uuid"
)

type motionTemplateRecord struct {
	ID                 string         `json:"id"`
	WorkspaceID        string         `json:"workspace_id,omitempty"`
	Name               string         `json:"name"`
	TemplateType       string         `json:"template_type"` // white_model | depth
	SourceType         string         `json:"source_type"`   // extracted | imported | open_dataset
	SourceVideoAssetID string         `json:"source_video_asset_id,omitempty"`
	SourceAudioAssetID string         `json:"source_audio_asset_id,omitempty"`
	OutputAssetID      string         `json:"output_asset_id,omitempty"`
	LongSide           int            `json:"long_side"`     // 512 | 768
	WindowSec          int            `json:"window_sec"`    // 5 | 8
	ReviewStatus       string         `json:"review_status"` // pending_review | approved | rejected
	ReviewChecklist    map[string]any `json:"review_checklist,omitempty"`
	Meta               map[string]any `json:"meta,omitempty"`
	VideoURL           string         `json:"video_url,omitempty"`
	SourceVideoURL     string         `json:"source_video_url,omitempty"`
	ThumbnailURL       string         `json:"thumbnail_url,omitempty"`
	Category           string         `json:"category,omitempty"`
	Description        string         `json:"description,omitempty"`
	IsPublic           bool           `json:"is_public"`
	Deletable          bool           `json:"deletable"`
	CreatedAt          time.Time      `json:"created_at"`
	UpdatedAt          time.Time      `json:"updated_at"`
}

func hydrateMotionTemplateView(rec *motionTemplateRecord) {
	rec.IsPublic = rec.WorkspaceID == "" || rec.SourceType == "open_dataset" || rec.SourceType == "builtin"
	rec.Deletable = !rec.IsPublic
	if rec.OutputAssetID != "" && rec.VideoURL == "" {
		rec.VideoURL = fmt.Sprintf("/api/v1/assets/%s/download?inline=1", rec.OutputAssetID)
		rec.ThumbnailURL = fmt.Sprintf("/api/v1/assets/%s/download?thumb=1&inline=1", rec.OutputAssetID)
	}
	if rec.SourceVideoAssetID != "" && rec.SourceVideoURL == "" {
		rec.SourceVideoURL = fmt.Sprintf("/api/v1/assets/%s/download?inline=1", rec.SourceVideoAssetID)
	}
	if rec.Meta == nil {
		return
	}
	normURL := func(v string) string {
		s := strings.TrimSpace(v)
		if s == "" || strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "/") {
			return s
		}
		if strings.HasPrefix(s, "output/") {
			return "/" + s
		}
		return "/output/" + strings.TrimLeft(s, "/")
	}
	if rec.VideoURL == "" {
		rec.VideoURL = normURL(firstNonEmptyStr(rec.Meta, "video_url", "video_path"))
	}
	if rec.SourceVideoURL == "" {
		rec.SourceVideoURL = normURL(firstNonEmptyStr(rec.Meta, "source_video_url", "source_video_path"))
	}
	if rec.ThumbnailURL == "" {
		rec.ThumbnailURL = normURL(firstNonEmptyStr(rec.Meta, "thumbnail_url", "thumbnail_path"))
	}
	if rec.Category == "" {
		rec.Category = firstNonEmptyStr(rec.Meta, "category")
	}
	if rec.Description == "" {
		rec.Description = firstNonEmptyStr(rec.Meta, "description", "prompt_hint")
	}
}

var memMotionTemplates = struct {
	sync.RWMutex
	items map[string]*motionTemplateRecord
}{items: map[string]*motionTemplateRecord{}}

func handleListMotionTemplates(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		statusFilter := strings.TrimSpace(r.URL.Query().Get("review_status"))
		typeFilter := strings.TrimSpace(r.URL.Query().Get("template_type"))
		page, size := common.ParsePagination(r)
		if !hasDB(d) {
			memMotionTemplates.RLock()
			list := make([]*motionTemplateRecord, 0)
			for _, it := range memMotionTemplates.items {
				if it.WorkspaceID != "" && it.WorkspaceID != claims.WorkspaceID {
					continue
				}
				if statusFilter != "" && it.ReviewStatus != statusFilter {
					continue
				}
				if typeFilter != "" && it.TemplateType != typeFilter {
					continue
				}
				cp := *it
				hydrateMotionTemplateView(&cp)
				list = append(list, &cp)
			}
			memMotionTemplates.RUnlock()
			common.OK(w, common.PageData{Items: list, Total: int64(len(list)), Page: page, PageSize: size})
			return
		}
		rows, err := d.DB.Pool.Query(r.Context(), `
			SELECT id, COALESCE(workspace_id,''), name, template_type, source_type,
			       COALESCE(source_video_asset_id,''), COALESCE(source_audio_asset_id,''), COALESCE(output_asset_id,''),
			       long_side, window_sec, review_status, review_checklist, meta, created_at, updated_at
			FROM motion_templates
			WHERE (workspace_id IS NULL OR workspace_id=$1)
			  AND ($2='' OR review_status=$2)
			  AND ($3='' OR template_type=$3)
			ORDER BY created_at DESC LIMIT $4 OFFSET $5
		`, claims.WorkspaceID, statusFilter, typeFilter, size, (page-1)*size)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		defer rows.Close()
		items := make([]motionTemplateRecord, 0)
		for rows.Next() {
			var rec motionTemplateRecord
			var chkRaw, metaRaw []byte
			if rows.Scan(&rec.ID, &rec.WorkspaceID, &rec.Name, &rec.TemplateType, &rec.SourceType,
				&rec.SourceVideoAssetID, &rec.SourceAudioAssetID, &rec.OutputAssetID,
				&rec.LongSide, &rec.WindowSec, &rec.ReviewStatus, &chkRaw, &metaRaw, &rec.CreatedAt, &rec.UpdatedAt) == nil {
				_ = json.Unmarshal(chkRaw, &rec.ReviewChecklist)
				_ = json.Unmarshal(metaRaw, &rec.Meta)
				hydrateMotionTemplateView(&rec)
				items = append(items, rec)
			}
		}
		common.OK(w, common.PageData{Items: items, Total: int64(len(items)), Page: page, PageSize: size})
	}
}

func handleMotionTemplateFromVideo(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		var req struct {
			Name          string   `json:"name"`
			VideoAssetID  string   `json:"video_asset_id"`
			VideoAssetIDs []string `json:"video_asset_ids"`
			AudioAssetID  string   `json:"source_audio_asset_id"`
			LongSide      int      `json:"long_side"`  // 512 | 768
			WindowSec     int      `json:"window_sec"` // 5 | 8
			Duration      float64  `json:"duration"`
			Stride        int      `json:"stride"`
			Sync          bool     `json:"sync"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		ids := append([]string{}, req.VideoAssetIDs...)
		if strings.TrimSpace(req.VideoAssetID) != "" {
			ids = append([]string{strings.TrimSpace(req.VideoAssetID)}, ids...)
		}
		if len(ids) == 0 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "至少需要传入 1 个彩色原片 video_asset_id")
			return
		}
		if req.LongSide == 0 {
			req.LongSide = 512
		}
		if req.LongSide != 512 && req.LongSide != 768 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "long_side 仅支持 512（预览）或 768（标准）")
			return
		}
		if req.WindowSec == 0 {
			req.WindowSec = 5
		}
		if req.WindowSec != 5 && req.WindowSec != 8 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "window_sec 仅支持 5 秒或 8 秒窗口")
			return
		}
		if req.Stride <= 0 {
			req.Stride = 3
		}
		baseName := strings.TrimSpace(req.Name)
		if baseName == "" {
			baseName = "白模动作模板"
		}

		if !common.PrecheckSyncPoints(w, r, d, claims, "character_lib", len(ids)) {
			return
		}

		createdList := make([]map[string]any, 0, len(ids))
		for idx, vid := range ids {
			vidPart, _, err := loadAssetFilePart(r.Context(), d, claims.WorkspaceID, vid)
			if err != nil {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
				return
			}
			tplName := baseName
			if len(ids) > 1 {
				tplName = fmt.Sprintf("%s_%02d", baseName, idx+1)
			}
			now := time.Now()
			tpl := &motionTemplateRecord{
				ID: "mot_" + uuid.NewString()[:12], WorkspaceID: claims.WorkspaceID, Name: tplName,
				TemplateType: "white_model", SourceType: "extracted",
				SourceVideoAssetID: vid, SourceAudioAssetID: req.AudioAssetID,
				LongSide: req.LongSide, WindowSec: req.WindowSec, ReviewStatus: queue.StatusPendingReview,
				Meta: map[string]any{"mode": "subject_clay", "stride": req.Stride}, CreatedAt: now, UpdatedAt: now,
			}
			task, tErr := createAsyncTask(r.Context(), d, &queue.Task{
				WorkspaceID: claims.WorkspaceID, UserID: claims.UserID, Module: "character_lib",
				SubMode: "whitemodel_from_video", Engine: "srvor_local", PricingKey: "character_lib", PricingQuantity: 1,
				Title:    "白模制作 · " + tplName,
				SegTotal: 1, Stage: "正在调用 :29196 subject_clay 制作人体白模",
				ParamsSnapshot: map[string]any{"template_id": tpl.ID, "video_asset_id": vid, "long_side": req.LongSide, "window_sec": req.WindowSec},
			})
			if tErr != nil || task == nil {
				if tErr != nil {
					common.WriteTaskCreateError(w, tErr)
				} else {
					common.Error(w, http.StatusInternalServerError, common.CodeInternal, "创建白模制作任务失败")
				}
				return
			}
			_ = persistMotionTemplate(r.Context(), d, tpl, true)

			runOne := func(ctx context.Context) (*motionTemplateRecord, error) {
				res, err := d.SRVOR.GenerateWhiteModel(ctx, vidPart, "subject_clay", req.Duration, false, req.Stride)
				if err != nil {
					return nil, fmt.Errorf("调用 :29196/v1/whitemodel/generate 失败: %w", err)
				}
				var outAsset *savedAsset
				if b64 := firstNonEmptyStr(res, "video_b64", "b64_json"); b64 != "" {
					if raw, dErr := decodeBase64Payload(b64); dErr == nil && len(raw) > 0 {
						outAsset, _ = saveAndRegisterAsset(ctx, d, claims.WorkspaceID, claims.UserID, "video", "white_model", tpl.ID+".mp4", "video/mp4", tpl.ID, "white_model", raw, res)
					}
				} else if outPath := firstNonEmptyStr(res, "output_path", "video_path", "path"); outPath != "" {
					if raw, rErr := os.ReadFile(outPath); rErr == nil && len(raw) > 0 {
						outAsset, _ = saveAndRegisterAsset(ctx, d, claims.WorkspaceID, claims.UserID, "video", "white_model", tpl.ID+".mp4", "video/mp4", tpl.ID, "white_model", raw, res)
					}
				}
				if outAsset != nil {
					tpl.OutputAssetID = outAsset.ID
				}
				tpl.Meta["srvor_response"] = res
				tpl.Meta["task_id"] = task.ID
				tpl.ReviewStatus = queue.StatusPendingReview
				tpl.UpdatedAt = time.Now()
				_ = persistMotionTemplate(ctx, d, tpl, false)
				updateTaskProgress(ctx, d, claims.WorkspaceID, task.ID, queue.StatusPendingReview, 100, 1, 1,
					"白模已生成，等待人工勾选检查项验收保存", "", tpl.OutputAssetID, map[string]any{"template": tpl})
				return tpl, nil
			}
			if req.Sync {
				updated, err := runOne(r.Context())
				if err != nil {
					updateTaskProgress(r.Context(), d, claims.WorkspaceID, task.ID, queue.StatusFailed, 0, 0, 1, "白模制作失败", err.Error(), "", nil)
					common.Error(w, http.StatusBadGateway, common.CodeUpstream, err.Error())
					return
				}
				createdList = append(createdList, map[string]any{"template": updated, "task_id": task.ID})
			} else {
				respSnap := *tpl
				metaCopy := make(map[string]any, len(tpl.Meta))
				for k, v := range tpl.Meta {
					metaCopy[k] = v
				}
				respSnap.Meta = metaCopy
				launchTaskRunner(d, claims.WorkspaceID, task.ID, 30*time.Minute, func(ctx context.Context) error {
					_, err := runOne(ctx)
					return err
				})
				createdList = append(createdList, map[string]any{"template": &respSnap, "task_id": task.ID})
			}
		}
		common.OK(w, map[string]any{"items": createdList, "count": len(createdList)})
	}
}
