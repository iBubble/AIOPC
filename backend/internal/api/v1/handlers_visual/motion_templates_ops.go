package handlers_visual

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func persistMotionTemplate(ctx context.Context, d *common.Deps, rec *motionTemplateRecord, isInsert bool) error {
	if !hasDB(d) {
		memMotionTemplates.Lock()
		cp := *rec
		memMotionTemplates.items[rec.ID] = &cp
		memMotionTemplates.Unlock()
		return nil
	}
	chkB, _ := json.Marshal(rec.ReviewChecklist)
	metaB, _ := json.Marshal(rec.Meta)
	if isInsert {
		_, err := d.DB.Pool.Exec(ctx, `
			INSERT INTO motion_templates(
				id, workspace_id, name, template_type, source_type,
				source_video_asset_id, source_audio_asset_id, output_asset_id,
				long_side, window_sec, review_status, review_checklist, meta
			) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12::jsonb,$13::jsonb)
		`, rec.ID, rec.WorkspaceID, rec.Name, rec.TemplateType, rec.SourceType,
			nullableStr(rec.SourceVideoAssetID), nullableStr(rec.SourceAudioAssetID), nullableStr(rec.OutputAssetID),
			rec.LongSide, rec.WindowSec, rec.ReviewStatus, string(chkB), string(metaB))
		return err
	}
	_, err := d.DB.Pool.Exec(ctx, `
		UPDATE motion_templates
		SET output_asset_id=COALESCE($2::text, output_asset_id),
		    source_video_asset_id=COALESCE($3::text, source_video_asset_id),
		    source_audio_asset_id=COALESCE($4::text, source_audio_asset_id),
		    review_status=$5, review_checklist=$6::jsonb, meta=$7::jsonb, updated_at=NOW()
		WHERE id=$1 AND workspace_id=$8
	`, rec.ID, nullableStr(rec.OutputAssetID), nullableStr(rec.SourceVideoAssetID), nullableStr(rec.SourceAudioAssetID),
		rec.ReviewStatus, string(chkB), string(metaB), rec.WorkspaceID)
	return err
}

// validateMotionSourceAssets 校验动作模板关联的源视频与源音频资产均归属于当前工作空间，防止跨租户 IDOR 绑定。
func validateMotionSourceAssets(ctx context.Context, d *common.Deps, wsID, videoAssetID, audioAssetID string) error {
	if vid := strings.TrimSpace(videoAssetID); vid != "" {
		if _, _, _, err := resolveAssetRecord(ctx, d, wsID, vid); err != nil {
			return fmt.Errorf("关联源视频资产 %s 无效或无权访问: %w", vid, err)
		}
	}
	if aid := strings.TrimSpace(audioAssetID); aid != "" {
		if _, _, _, err := resolveAssetRecord(ctx, d, wsID, aid); err != nil {
			return fmt.Errorf("关联源音频资产 %s 无效或无权访问: %w", aid, err)
		}
	}
	return nil
}

func handleImportMotionTemplate(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		var req struct {
			Name               string `json:"name"`
			AssetID            string `json:"asset_id"`
			OutputAssetID      string `json:"output_asset_id"` // 兼容视频分析页传入字段
			SourceVideoAssetID string `json:"source_video_asset_id"`
			SourceAudioAssetID string `json:"source_audio_asset_id"`
			TemplateType       string `json:"template_type"` // white_model | depth
			LongSide           int    `json:"long_side"`
			WindowSec          int    `json:"window_sec"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		if strings.TrimSpace(req.AssetID) == "" {
			req.AssetID = strings.TrimSpace(req.OutputAssetID)
		}
		if strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.AssetID) == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "导入已有白模时 name 与 asset_id 不能为空")
			return
		}
		if _, _, _, err := resolveAssetRecord(r.Context(), d, claims.WorkspaceID, req.AssetID); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			return
		}
		srcVideoID := strings.TrimSpace(req.SourceVideoAssetID)
		srcAudioID := strings.TrimSpace(req.SourceAudioAssetID)
		if err := validateMotionSourceAssets(r.Context(), d, claims.WorkspaceID, srcVideoID, srcAudioID); err != nil {
			common.Error(w, http.StatusForbidden, common.CodeForbidden, err.Error())
			return
		}
		tType := strings.TrimSpace(req.TemplateType)
		if tType == "" {
			tType = "white_model"
		}
		if req.LongSide == 0 {
			req.LongSide = 512
		}
		if req.WindowSec == 0 {
			req.WindowSec = 5
		}
		now := time.Now()
		rec := &motionTemplateRecord{
			ID: "mot_" + uuid.NewString()[:12], WorkspaceID: claims.WorkspaceID, Name: strings.TrimSpace(req.Name),
			TemplateType: tType, SourceType: "imported",
			SourceVideoAssetID: srcVideoID, SourceAudioAssetID: srcAudioID, OutputAssetID: req.AssetID,
			LongSide: req.LongSide, WindowSec: req.WindowSec, ReviewStatus: queue.StatusPendingReview,
			Meta: map[string]any{"imported": true}, CreatedAt: now, UpdatedAt: now,
		}
		if err := persistMotionTemplate(r.Context(), d, rec, true); err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		common.OK(w, rec)
	}
}

func handleApproveMotionTemplate(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		id := strings.TrimSpace(chi.URLParam(r, "id"))
		var req struct {
			Approved           *bool          `json:"approved"`
			Checklist          map[string]any `json:"checklist"` // motion_accuracy / limb_integrity / prop_consistency / seam_quality
			SourceVideoAssetID string         `json:"source_video_asset_id"`
			SourceAudioAssetID string         `json:"source_audio_asset_id"`
			Note               string         `json:"note"`
		}
		if err := common.DecodeJSON(r, &req); err != nil || req.Approved == nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "必须显式传入 approved 布尔值")
			return
		}
		var rec motionTemplateRecord
		if hasDB(d) {
			var chkRaw, metaRaw []byte
			err := d.DB.Pool.QueryRow(r.Context(), `
				SELECT id, workspace_id, name, template_type, source_type,
				       COALESCE(source_video_asset_id,''), COALESCE(source_audio_asset_id,''), COALESCE(output_asset_id,''),
				       long_side, window_sec, review_status, review_checklist, meta, created_at, updated_at
				FROM motion_templates WHERE id=$1 AND workspace_id=$2
			`, id, claims.WorkspaceID).Scan(&rec.ID, &rec.WorkspaceID, &rec.Name, &rec.TemplateType, &rec.SourceType,
				&rec.SourceVideoAssetID, &rec.SourceAudioAssetID, &rec.OutputAssetID,
				&rec.LongSide, &rec.WindowSec, &rec.ReviewStatus, &chkRaw, &metaRaw, &rec.CreatedAt, &rec.UpdatedAt)
			if err != nil {
				common.Error(w, http.StatusNotFound, common.CodeNotFound, "未找到对应的白模动作模板")
				return
			}
			_ = json.Unmarshal(chkRaw, &rec.ReviewChecklist)
			_ = json.Unmarshal(metaRaw, &rec.Meta)
		} else {
			memMotionTemplates.RLock()
			ptr, found := memMotionTemplates.items[id]
			memMotionTemplates.RUnlock()
			if !found || ptr.WorkspaceID != claims.WorkspaceID {
				common.Error(w, http.StatusNotFound, common.CodeNotFound, "未找到对应的白模动作模板")
				return
			}
			rec = *ptr
		}

		if *req.Approved {
			if len(req.Checklist) == 0 {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "人工验收通过前必须提交勾选检查项 checklist（动作/肢体/道具/窗口接点）")
				return
			}
			rec.ReviewStatus = "approved"
		} else {
			rec.ReviewStatus = "rejected"
		}
		if sv := strings.TrimSpace(req.SourceVideoAssetID); sv != "" {
			rec.SourceVideoAssetID = sv
		}
		if sa := strings.TrimSpace(req.SourceAudioAssetID); sa != "" {
			rec.SourceAudioAssetID = sa
		}
		if err := validateMotionSourceAssets(r.Context(), d, claims.WorkspaceID, rec.SourceVideoAssetID, rec.SourceAudioAssetID); err != nil {
			common.Error(w, http.StatusForbidden, common.CodeForbidden, err.Error())
			return
		}
		if rec.Meta == nil {
			rec.Meta = map[string]any{}
		}
		rec.Meta["review_note"] = req.Note
		rec.Meta["reviewed_at"] = time.Now().Format(time.RFC3339)
		rec.ReviewChecklist = req.Checklist
		rec.UpdatedAt = time.Now()

		if err := persistMotionTemplate(r.Context(), d, &rec, false); err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		if taskID, _ := rec.Meta["task_id"].(string); taskID != "" {
			st := queue.StatusCompleted
			msg := "白模人工验收通过并已保存关联原片与原声"
			if !*req.Approved {
				st = queue.StatusFailed
				msg = "白模人工验收未通过"
			}
			updateTaskProgress(r.Context(), d, claims.WorkspaceID, taskID, st, 100, 1, 1, msg, "", rec.OutputAssetID, map[string]any{"template": rec})
		}
		common.OK(w, rec)
	}
}

func handleMotionOpenDatasets(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cat, err := loadLoRACatalog(d)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		motionModels := make([]map[string]any, 0)
		for _, m := range cat.OpenSourceModels {
			catStr := firstNonEmptyStr(m, "category")
			if strings.Contains(catStr, "姿态") || strings.Contains(catStr, "白模") || strings.Contains(catStr, "动作") || strings.Contains(catStr, "深度") || strings.Contains(catStr, "分割") {
				motionModels = append(motionModels, m)
			}
		}
		common.OK(w, map[string]any{
			"datasets":         cat.OpenMotionDatasets,
			"datasets_total":   len(cat.OpenMotionDatasets),
			"related_models":   motionModels,
			"source_grounding": cat.SourceGrounding,
		})
	}
}

func handleDeleteMotionTemplate(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		id := strings.TrimSpace(chi.URLParam(r, "id"))
		if id == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "动作模板 ID 不能为空")
			return
		}
		if !hasDB(d) {
			memMotionTemplates.Lock()
			rec, exists := memMotionTemplates.items[id]
			if !exists {
				memMotionTemplates.Unlock()
				common.Error(w, http.StatusNotFound, common.CodeNotFound, "白模动作模板不存在")
				return
			}
			if rec.WorkspaceID == "" || rec.SourceType == "open_dataset" || rec.SourceType == "builtin" {
				memMotionTemplates.Unlock()
				common.Error(w, http.StatusForbidden, common.CodeForbidden, "平台预置公开动作模板不允许删除")
				return
			}
			if rec.WorkspaceID != claims.WorkspaceID {
				memMotionTemplates.Unlock()
				common.Error(w, http.StatusNotFound, common.CodeNotFound, "白模动作模板不存在或无权删除")
				return
			}
			delete(memMotionTemplates.items, id)
			memMotionTemplates.Unlock()
			common.OK(w, map[string]any{"deleted": true, "id": id})
			return
		}
		var ownerWS, srcType string
		err := d.DB.Pool.QueryRow(r.Context(), `SELECT COALESCE(workspace_id, ''), source_type FROM motion_templates WHERE id=$1`, id).Scan(&ownerWS, &srcType)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "白模动作模板不存在")
			return
		}
		if ownerWS == "" || srcType == "open_dataset" || srcType == "builtin" {
			common.Error(w, http.StatusForbidden, common.CodeForbidden, "平台预置公开动作模板不允许删除")
			return
		}
		if ownerWS != claims.WorkspaceID {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "白模动作模板不存在或无权删除")
			return
		}
		tag, err := d.DB.Pool.Exec(r.Context(), `DELETE FROM motion_templates WHERE id=$1 AND workspace_id=$2`, id, claims.WorkspaceID)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "删除动作模板失败")
			return
		}
		if tag.RowsAffected() == 0 {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "白模动作模板不存在或已被删除")
			return
		}
		common.OK(w, map[string]any{"deleted": true, "id": id})
	}
}
