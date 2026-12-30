package handlers_clip_ops

import (
	"context"
	"fmt"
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
		       COALESCE(ranges_json, '[]'::jsonb), COALESCE(face_track_meta, '{}'::jsonb),
		       COALESCE(review_notes, ''), COALESCE(version_tag, 'v1'),
		       COALESCE(output_asset_id,''), COALESCE(clean_asset_id,''), created_at, updated_at
		FROM clip_candidates WHERE project_id=$1 ORDER BY start_frame ASC, created_at ASC
	`, projectID)
	if err != nil {
		return items
	}
	defer rows.Close()
	for rows.Next() {
		var id, pid, title, framing, approval, reviewNotes, versionTag, outID, cleanID string
		var startF, endF int
		var fps, score float64
		var riskRaw, subRaw, audRaw, rangesRaw, faceRaw []byte
		var createdAt, updatedAt time.Time
		if err := rows.Scan(&id, &pid, &title, &startF, &endF, &fps, &score,
			&riskRaw, &subRaw, &framing, &audRaw, &approval,
			&rangesRaw, &faceRaw, &reviewNotes, &versionTag,
			&outID, &cleanID, &createdAt, &updatedAt); err != nil {
			continue
		}
		if fps <= 0 {
			fps = 30.0
		}
		cues := unmarshalJSONOr(subRaw, []SubtitleCueItem{})
		cues, hitRisks := scanRiskWordsForCues(cues, nil)
		ranges, _, _, _ := normalizeCandidateRanges(unmarshalJSONOr(rangesRaw, []CandidateRangeItem{}), fps, framing, srcAssetID, startF, endF)
		faceMeta := unmarshalJSONOr(faceRaw, map[string]any{})
		if faceMeta["risk_highlights"] == nil && len(hitRisks) > 0 {
			faceMeta["risk_highlights"] = hitRisks
		}
		items = append(items, map[string]any{
			"id": id, "project_id": pid, "title": title,
			"start_frame": startF, "end_frame": endF, "fps": fps,
			"start_sec": round3(float64(startF) / fps), "end_sec": round3(float64(endF) / fps),
			"duration_sec":   round3(float64(endF-startF) / fps),
			"semantic_score": score, "risk_flags": unmarshalJSONOr(riskRaw, []string{}),
			"risk_highlights": hitRisks, "subtitle_cues": cues,
			"framing_mode": framing, "audio_config": unmarshalJSONOr(audRaw, map[string]any{}),
			"approval_status": approval, "ranges_json": ranges,
			"face_track_meta": faceMeta, "review_notes": reviewNotes, "version_tag": versionTag,
			"source_video_asset_id": srcAssetID, "source_video_url": srcVideoURL,
			"output_asset_id": outID, "output_url": assetDownloadURL(outID),
			"clean_asset_id": cleanID, "clean_url": assetDownloadURL(cleanID),
			"created_at": createdAt, "updated_at": updatedAt,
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
		SELECT id, project_id, version_no, note, snapshot, COALESCE(diff_summary,'{}'::jsonb), COALESCE(created_by,''), created_at
		FROM clip_versions WHERE project_id=$1 ORDER BY version_no DESC
	`, projectID)
	if err != nil {
		return items
	}
	defer rows.Close()
	for rows.Next() {
		var id, pid, note, createdBy string
		var verNo int
		var snapRaw, diffRaw []byte
		var createdAt time.Time
		if err := rows.Scan(&id, &pid, &verNo, &note, &snapRaw, &diffRaw, &createdBy, &createdAt); err != nil {
			continue
		}
		items = append(items, map[string]any{
			"id": id, "project_id": pid, "version_no": verNo, "note": note,
			"snapshot":     unmarshalJSONOr(snapRaw, map[string]any{}),
			"diff_summary": unmarshalJSONOr(diffRaw, map[string]any{}),
			"created_by":   createdBy, "created_at": createdAt,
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
			Title         string               `json:"title"`
			StartFrame    *int                 `json:"start_frame"`
			EndFrame      *int                 `json:"end_frame"`
			StartSec      *float64             `json:"start_sec"`
			EndSec        *float64             `json:"end_sec"`
			FPS           float64              `json:"fps"`
			SubtitleCues  []SubtitleCueItem    `json:"subtitle_cues"`
			FramingMode   string               `json:"framing_mode"`
			AudioConfig   map[string]any       `json:"audio_config"`
			RangesJSON    []CandidateRangeItem `json:"ranges_json"`
			FaceTrackMeta map[string]any       `json:"face_track_meta"`
			ReviewNotes   string               `json:"review_notes"`
			VersionTag    string               `json:"version_tag"`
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
		framing, okFrame := normalizeFramingMode(req.FramingMode)
		if !okFrame {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "不支持的构图策略")
			return
		}
		primaryAssetID, _ := resolveProjectPrimarySourceURL(r.Context(), d, projID)
		ranges, minSF, maxEF, rErr := normalizeCandidateRanges(req.RangesJSON, fps, framing, primaryAssetID, sf, ef)
		if rErr != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, rErr.Error())
			return
		}
		sf, ef = minSF, maxEF
		var rangeAssetIDs []string
		for _, rg := range ranges {
			if rg.AssetID != "" {
				rangeAssetIDs = append(rangeAssetIDs, rg.AssetID)
			}
		}
		if err := verifyWorkspaceAssetIDs(r.Context(), d, claims.WorkspaceID, rangeAssetIDs); err != nil {
			common.Error(w, http.StatusForbidden, common.CodeForbidden, err.Error())
			return
		}
		if strings.TrimSpace(req.Title) == "" {
			req.Title = "手动标注候选切片"
		}
		vTag := defaultClipStr(req.VersionTag, "v2")
		cues, hitRisks := scanRiskWordsForCues(req.SubtitleCues, nil)
		cid := newID("cnd")
		_, err := d.DB.Pool.Exec(r.Context(), `
			INSERT INTO clip_candidates(id, project_id, title, start_frame, end_frame, fps,
				semantic_score, risk_flags, subtitle_cues, framing_mode, audio_config, approval_status,
				ranges_json, face_track_meta, review_notes, version_tag)
			VALUES($1,$2,$3,$4,$5,$6,1.0,'[]'::jsonb,$7::jsonb,$8,$9::jsonb,'pending',$10::jsonb,$11::jsonb,$12,$13)
		`, cid, projID, strings.TrimSpace(req.Title), sf, ef, fps,
			marshalJSON(cues, "[]"), framing, marshalJSON(req.AudioConfig, `{"volume":1.0}`),
			marshalJSON(ranges, "[]"), marshalJSON(req.FaceTrackMeta, "{}"), strings.TrimSpace(req.ReviewNotes), vTag)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "新建候选切片失败")
			return
		}
		common.OK(w, map[string]any{
			"id": cid, "project_id": projID, "title": strings.TrimSpace(req.Title),
			"start_frame": sf, "end_frame": ef, "fps": fps,
			"framing_mode": framing, "approval_status": "pending",
			"ranges_json": ranges, "face_track_meta": req.FaceTrackMeta,
			"review_notes": strings.TrimSpace(req.ReviewNotes), "version_tag": vTag, "risk_highlights": hitRisks,
		})
	}
}

func handleDeleteClipCandidate(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		cid := strings.TrimSpace(chi.URLParam(r, "cid"))
		tag, err := d.DB.Pool.Exec(r.Context(), `
			DELETE FROM clip_candidates c
			USING clip_projects p
			WHERE c.id=$1 AND c.project_id = p.id AND p.workspace_id=$2
		`, cid, claims.WorkspaceID)
		if err != nil || tag.RowsAffected() == 0 {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "候选切片不存在")
			return
		}
		common.OK(w, map[string]any{"id": cid, "deleted": true})
	}
}

func handleMergeClipCandidates(d *common.Deps) http.HandlerFunc {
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
			CandidateIDs    []string `json:"candidate_ids"`
			Title           string   `json:"title"`
			DeleteOriginals bool     `json:"delete_originals"`
		}
		if err := common.DecodeJSON(r, &req); err != nil || len(req.CandidateIDs) < 2 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "合并操作至少需要选择 2 条候选切片")
			return
		}
		all := queryProjectCandidates(r.Context(), d, projID)
		byID := map[string]map[string]any{}
		for _, c := range all {
			byID[strFromAny(c["id"])] = c
		}
		mergedRanges := make([]CandidateRangeItem, 0)
		mergedCues := make([]SubtitleCueItem, 0)
		cursorSec := 0.0
		var titles []string
		for _, cid := range req.CandidateIDs {
			c, found := byID[strings.TrimSpace(cid)]
			if !found {
				common.Error(w, http.StatusNotFound, common.CodeNotFound, "包含不属于该工程的候选切片: "+cid)
				return
			}
			titles = append(titles, strFromAny(c["title"]))
			if rgs, ok := c["ranges_json"].([]CandidateRangeItem); ok {
				for _, rg := range rgs {
					rg.ID = fmt.Sprintf("rng_%d", len(mergedRanges)+1)
					mergedRanges = append(mergedRanges, rg)
				}
			}
			if cues, ok := c["subtitle_cues"].([]SubtitleCueItem); ok {
				for _, cue := range cues {
					mergedCues = append(mergedCues, SubtitleCueItem{
						Index: len(mergedCues) + 1, StartSec: round3(cursorSec + cue.StartSec),
						EndSec: round3(cursorSec + cue.EndSec), Text: cue.Text,
						RiskWords: cue.RiskWords, HasRisk: cue.HasRisk, HighlightColor: cue.HighlightColor,
					})
				}
			}
			cursorSec += floatFromAny(c["duration_sec"])
		}
		newTitle := strings.TrimSpace(req.Title)
		if newTitle == "" {
			newTitle = "合并切片：" + strings.Join(titles, " + ")
		}
		primaryAssetID, _ := resolveProjectPrimarySourceURL(r.Context(), d, projID)
		normRanges, minSF, maxEF, err := normalizeCandidateRanges(mergedRanges, 30.0, "keep_full", primaryAssetID, 0, 0)
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			return
		}
		newCID := newID("cnd")
		_, err = d.DB.Pool.Exec(r.Context(), `
			INSERT INTO clip_candidates(id, project_id, title, start_frame, end_frame, fps, semantic_score,
				risk_flags, subtitle_cues, framing_mode, audio_config, approval_status, ranges_json, review_notes, version_tag)
			VALUES($1,$2,$3,$4,$5,30.0,0.90,'[]'::jsonb,$6::jsonb,'keep_full','{"volume":1.0}'::jsonb,'pending',$7::jsonb,$8,'v2')
		`, newCID, projID, newTitle, minSF, maxEF, marshalJSON(mergedCues, "[]"), marshalJSON(normRanges, "[]"), "多段合并生成")
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "合并候选切片失败")
			return
		}
		if req.DeleteOriginals {
			_, _ = d.DB.Pool.Exec(r.Context(), `DELETE FROM clip_candidates WHERE project_id=$1 AND id = ANY($2)`, projID, req.CandidateIDs)
		}
		common.OK(w, map[string]any{
			"id": newCID, "project_id": projID, "title": newTitle,
			"start_frame": minSF, "end_frame": maxEF, "fps": 30.0,
			"start_sec": round3(float64(minSF) / 30.0), "end_sec": round3(float64(maxEF) / 30.0),
			"duration_sec": round3(float64(maxEF-minSF) / 30.0), "semantic_score": 0.90,
			"risk_flags": []string{}, "framing_mode": "keep_full",
			"audio_config": map[string]any{"volume": 1.0}, "approval_status": "pending",
			"ranges_json": normRanges, "subtitle_cues": mergedCues, "review_notes": "多段合并生成", "version_tag": "v2",
		})
	}
}
