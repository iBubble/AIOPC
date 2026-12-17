package handlers_clip_ops

import (
	"context"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/go-chi/chi/v5"
)

func resolveProjectPrimarySourceURL(ctx context.Context, d *common.Deps, projectID string) (string, string) {
	if d == nil || d.DB == nil || d.DB.Pool == nil || projectID == "" {
		return "", ""
	}
	var srcRaw []byte
	if err := d.DB.Pool.QueryRow(ctx, `SELECT source_assets FROM clip_projects WHERE id=$1`, projectID).Scan(&srcRaw); err != nil {
		return "", ""
	}
	assets := unmarshalJSONOr(srcRaw, []clipSourceAssetReq{})
	var firstID string
	for _, sa := range assets {
		if strings.TrimSpace(sa.AssetID) == "" {
			continue
		}
		if firstID == "" {
			firstID = strings.TrimSpace(sa.AssetID)
		}
		if strings.EqualFold(sa.Role, "primary") {
			return strings.TrimSpace(sa.AssetID), assetDownloadURL(sa.AssetID)
		}
	}
	return firstID, assetDownloadURL(firstID)
}

func queryProjectCandidates(ctx context.Context, d *common.Deps, projectID string) []map[string]any {
	items := make([]map[string]any, 0)
	if d == nil || d.DB == nil || d.DB.Pool == nil {
		return items
	}
	srcAssetID, srcVideoURL := resolveProjectPrimarySourceURL(ctx, d, projectID)
	rows, err := d.DB.Pool.Query(ctx, `
		SELECT id, project_id, title, start_frame, end_frame, fps, semantic_score,
		       risk_flags, subtitle_cues, framing_mode, audio_config, approval_status,
		       COALESCE(output_asset_id,''), COALESCE(clean_asset_id,''), created_at, updated_at
		FROM clip_candidates WHERE project_id=$1 ORDER BY start_frame ASC, created_at ASC
	`, projectID)
	if err != nil {
		return items
	}
	defer rows.Close()
	for rows.Next() {
		var id, pid, title, framing, approval, outID, cleanID string
		var startF, endF int
		var fps, score float64
		var riskRaw, subRaw, audRaw []byte
		var createdAt, updatedAt time.Time
		if err := rows.Scan(&id, &pid, &title, &startF, &endF, &fps, &score,
			&riskRaw, &subRaw, &framing, &audRaw, &approval, &outID, &cleanID, &createdAt, &updatedAt); err != nil {
			continue
		}
		if fps <= 0 {
			fps = 30.0
		}
		items = append(items, map[string]any{
			"id":                    id,
			"project_id":            pid,
			"title":                 title,
			"start_frame":           startF,
			"end_frame":             endF,
			"fps":                   fps,
			"start_sec":             round3(float64(startF) / fps),
			"end_sec":               round3(float64(endF) / fps),
			"duration_sec":          round3(float64(endF-startF) / fps),
			"semantic_score":        score,
			"risk_flags":            unmarshalJSONOr(riskRaw, []string{}),
			"subtitle_cues":         unmarshalJSONOr(subRaw, []SubtitleCueItem{}),
			"framing_mode":          framing,
			"audio_config":          unmarshalJSONOr(audRaw, map[string]any{}),
			"approval_status":       approval,
			"source_video_asset_id": srcAssetID,
			"source_video_url":      srcVideoURL,
			"output_asset_id":       outID,
			"output_url":            assetDownloadURL(outID),
			"clean_asset_id":        cleanID,
			"clean_url":             assetDownloadURL(cleanID),
			"created_at":            createdAt,
			"updated_at":            updatedAt,
		})
	}
	return items
}

func queryProjectVersions(ctx context.Context, d *common.Deps, projectID string) []map[string]any {
	items := make([]map[string]any, 0)
	if d == nil || d.DB == nil || d.DB.Pool == nil {
		return items
	}
	rows, err := d.DB.Pool.Query(ctx, `
		SELECT id, project_id, version_no, note, snapshot, COALESCE(created_by,''), created_at
		FROM clip_versions WHERE project_id=$1 ORDER BY version_no DESC
	`, projectID)
	if err != nil {
		return items
	}
	defer rows.Close()
	for rows.Next() {
		var id, pid, note, createdBy string
		var verNo int
		var snapRaw []byte
		var createdAt time.Time
		if err := rows.Scan(&id, &pid, &verNo, &note, &snapRaw, &createdBy, &createdAt); err != nil {
			continue
		}
		items = append(items, map[string]any{
			"id": id, "project_id": pid, "version_no": verNo, "note": note,
			"snapshot": unmarshalJSONOr(snapRaw, map[string]any{}), "created_by": createdBy, "created_at": createdAt,
		})
	}
	return items
}

func handleListClipCandidates(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		projID := chi.URLParam(r, "id")
		var exists bool
		_ = d.DB.Pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM clip_projects WHERE id=$1 AND workspace_id=$2)`, projID, claims.WorkspaceID).Scan(&exists)
		if !exists {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "剪辑工程不存在")
			return
		}
		items := queryProjectCandidates(r.Context(), d, projID)
		common.OK(w, map[string]any{"items": items, "total": len(items)})
	}
}

func handleCreateClipCandidate(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		projID := chi.URLParam(r, "id")
		var exists bool
		_ = d.DB.Pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM clip_projects WHERE id=$1 AND workspace_id=$2)`, projID, claims.WorkspaceID).Scan(&exists)
		if !exists {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "剪辑工程不存在")
			return
		}
		var req struct {
			Title        string            `json:"title"`
			StartFrame   *int              `json:"start_frame"`
			EndFrame     *int              `json:"end_frame"`
			StartSec     *float64          `json:"start_sec"`
			EndSec       *float64          `json:"end_sec"`
			FPS          float64           `json:"fps"`
			SubtitleCues []SubtitleCueItem `json:"subtitle_cues"`
			FramingMode  string            `json:"framing_mode"`
			AudioConfig  map[string]any    `json:"audio_config"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		fps := req.FPS
		if fps <= 0 {
			fps = 30.0
		}
		sf, ef := 0, 0
		if req.StartFrame != nil {
			sf = *req.StartFrame
		} else if req.StartSec != nil {
			sf = int(math.Round(*req.StartSec * fps))
		}
		if req.EndFrame != nil {
			ef = *req.EndFrame
		} else if req.EndSec != nil {
			ef = int(math.Round(*req.EndSec * fps))
		}
		if ef <= sf {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "出点帧号必须大于入点帧号")
			return
		}
		framing, okFrame := normalizeFramingMode(req.FramingMode)
		if !okFrame {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "不支持的构图策略")
			return
		}
		if strings.TrimSpace(req.Title) == "" {
			req.Title = "手动标注候选切片"
		}
		cid := newID("cnd")
		_, err := d.DB.Pool.Exec(r.Context(), `
			INSERT INTO clip_candidates(id, project_id, title, start_frame, end_frame, fps,
				semantic_score, risk_flags, subtitle_cues, framing_mode, audio_config, approval_status)
			VALUES($1,$2,$3,$4,$5,$6,1.0,'[]'::jsonb,$7::jsonb,$8,$9::jsonb,'pending')
		`, cid, projID, strings.TrimSpace(req.Title), sf, ef, fps,
			marshalJSON(req.SubtitleCues, "[]"), framing, marshalJSON(req.AudioConfig, `{"volume":1.0}`))
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "新建候选切片失败")
			return
		}
		common.OK(w, map[string]any{
			"id": cid, "project_id": projID, "title": req.Title,
			"start_frame": sf, "end_frame": ef, "fps": fps,
			"framing_mode": framing, "approval_status": "pending",
		})
	}
}
