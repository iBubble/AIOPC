package handlers_clip_ops

import (
	"encoding/json"
	"math"
	"net/http"
	"strings"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/go-chi/chi/v5"
)

func handlePatchClipCandidate(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		cid := chi.URLParam(r, "cid")
		var projID, title, framing, approval string
		var startF, endF int
		var fps float64
		var subRaw, audRaw []byte
		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT c.project_id, c.title, c.start_frame, c.end_frame, c.fps,
			       c.subtitle_cues, c.framing_mode, c.audio_config, c.approval_status
			FROM clip_candidates c
			JOIN clip_projects p ON p.id = c.project_id
			WHERE c.id=$1 AND p.workspace_id=$2
		`, cid, claims.WorkspaceID).Scan(&projID, &title, &startF, &endF, &fps, &subRaw, &framing, &audRaw, &approval)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "候选切片不存在")
			return
		}
		if fps <= 0 {
			fps = 30.0
		}

		var req struct {
			Title            *string            `json:"title"`
			StartFrame       *int               `json:"start_frame"`
			EndFrame         *int               `json:"end_frame"`
			StartSec         *float64           `json:"start_sec"`
			EndSec           *float64           `json:"end_sec"`
			SubtitleCues     *[]SubtitleCueItem `json:"subtitle_cues"`
			FramingMode      *string            `json:"framing_mode"`
			AudioConfig      map[string]any     `json:"audio_config"`
			MulticamOffsetMS *float64           `json:"multicam_offset_ms"`
			ApprovalStatus   *string            `json:"approval_status"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		if req.Title != nil {
			title = strings.TrimSpace(*req.Title)
		}
		if req.StartFrame != nil {
			startF = *req.StartFrame
		} else if req.StartSec != nil {
			startF = int(math.Round(*req.StartSec * fps))
		}
		if req.EndFrame != nil {
			endF = *req.EndFrame
		} else if req.EndSec != nil {
			endF = int(math.Round(*req.EndSec * fps))
		}
		if startF < 0 || endF <= startF {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "帧级入出点无效（出点帧必须大于入点帧且非负）")
			return
		}
		if req.FramingMode != nil {
			fm, okFM := normalizeFramingMode(*req.FramingMode)
			if !okFM {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "不支持的构图策略枚举")
				return
			}
			framing = fm
		}
		if req.ApprovalStatus != nil {
			st := strings.TrimSpace(*req.ApprovalStatus)
			if st != "pending" && st != "approved" && st != "rejected" {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "审批状态仅支持 pending/approved/rejected")
				return
			}
			approval = st
		}
		subJSON := string(subRaw)
		if req.SubtitleCues != nil {
			subJSON = marshalJSON(*req.SubtitleCues, "[]")
		}
		audMap := unmarshalJSONOr(audRaw, map[string]any{})
		if req.AudioConfig != nil {
			for k, v := range req.AudioConfig {
				audMap[k] = v
			}
		}
		if req.MulticamOffsetMS != nil {
			audMap["multicam_offset_ms"] = *req.MulticamOffsetMS
		}
		audJSON := marshalJSON(audMap, "{}")

		_, err = d.DB.Pool.Exec(r.Context(), `
			UPDATE clip_candidates
			SET title=$2, start_frame=$3, end_frame=$4, subtitle_cues=$5::jsonb,
			    framing_mode=$6, audio_config=$7::jsonb, approval_status=$8, updated_at=NOW()
			WHERE id=$1
		`, cid, title, startF, endF, subJSON, framing, audJSON, approval)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "更新候选切片失败")
			return
		}
		common.OK(w, map[string]any{
			"id": cid, "project_id": projID, "title": title,
			"start_frame": startF, "end_frame": endF, "fps": fps,
			"start_sec": round3(float64(startF) / fps), "end_sec": round3(float64(endF) / fps),
			"framing_mode": framing, "approval_status": approval,
		})
	}
}

func handleListClipVersions(d *common.Deps) http.HandlerFunc {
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
		items := queryProjectVersions(r.Context(), d, projID)
		common.OK(w, map[string]any{"items": items, "total": len(items)})
	}
}

func handleClipVersionAction(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		projID := chi.URLParam(r, "id")
		var renderCfgRaw []byte
		if err := d.DB.Pool.QueryRow(r.Context(), `SELECT render_config FROM clip_projects WHERE id=$1 AND workspace_id=$2`, projID, claims.WorkspaceID).Scan(&renderCfgRaw); err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "剪辑工程不存在")
			return
		}
		var req struct {
			Action    string `json:"action"` // create | restore
			Note      string `json:"note"`
			VersionID string `json:"version_id"`
			VersionNo int    `json:"version_no"`
		}
		_ = common.DecodeJSON(r, &req)
		action := strings.ToLower(strings.TrimSpace(req.Action))
		if action == "restore" || req.VersionID != "" || req.VersionNo > 0 {
			restoreClipVersion(w, r, d, projID, req.VersionID, req.VersionNo)
			return
		}

		// 创建版本快照
		var maxVer int
		_ = d.DB.Pool.QueryRow(r.Context(), `SELECT COALESCE(MAX(version_no), 0) FROM clip_versions WHERE project_id=$1`, projID).Scan(&maxVer)
		nextVer := maxVer + 1
		snap := map[string]any{
			"render_config": unmarshalJSONOr(renderCfgRaw, map[string]any{}),
			"candidates":    queryProjectCandidates(r.Context(), d, projID),
		}
		vid := newID("ver")
		_, err := d.DB.Pool.Exec(r.Context(), `
			INSERT INTO clip_versions(id, project_id, version_no, note, snapshot, created_by)
			VALUES($1,$2,$3,$4,$5::jsonb,$6)
		`, vid, projID, nextVer, strings.TrimSpace(req.Note), marshalJSON(snap, "{}"), claims.UserID)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "保存版本快照失败")
			return
		}
		common.OK(w, map[string]any{"id": vid, "project_id": projID, "version_no": nextVer, "note": req.Note, "snapshot": snap})
	}
}

func restoreClipVersion(w http.ResponseWriter, r *http.Request, d *common.Deps, projID, versionID string, versionNo int) {
	var snapRaw []byte
	var foundVer int
	var err error
	if versionID != "" {
		err = d.DB.Pool.QueryRow(r.Context(), `SELECT version_no, snapshot FROM clip_versions WHERE id=$1 AND project_id=$2`, versionID, projID).Scan(&foundVer, &snapRaw)
	} else {
		err = d.DB.Pool.QueryRow(r.Context(), `SELECT version_no, snapshot FROM clip_versions WHERE version_no=$1 AND project_id=$2`, versionNo, projID).Scan(&foundVer, &snapRaw)
	}
	if err != nil {
		common.Error(w, http.StatusNotFound, common.CodeNotFound, "目标版本快照不存在")
		return
	}
	var snap struct {
		RenderConfig map[string]any   `json:"render_config"`
		Candidates   []map[string]any `json:"candidates"`
	}
	if err := json.Unmarshal(snapRaw, &snap); err != nil {
		common.Error(w, http.StatusInternalServerError, common.CodeInternal, "解析版本快照数据失败")
		return
	}
	tx, err := d.DB.Pool.Begin(r.Context())
	if err != nil {
		common.Error(w, http.StatusInternalServerError, common.CodeInternal, "开启恢复事务失败")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()
	_, _ = tx.Exec(r.Context(), `UPDATE clip_projects SET render_config=$2::jsonb, updated_at=NOW() WHERE id=$1`, projID, marshalJSON(snap.RenderConfig, "{}"))
	_, _ = tx.Exec(r.Context(), `DELETE FROM clip_candidates WHERE project_id=$1`, projID)
	for _, c := range snap.Candidates {
		cid := strFromAny(c["id"])
		if cid == "" {
			cid = newID("cnd")
		}
		fps := floatFromAny(c["fps"])
		if fps <= 0 {
			fps = 30.0
		}
		framing := strFromAny(c["framing_mode"])
		if framing == "" {
			framing = "keep_full"
		}
		approval := strFromAny(c["approval_status"])
		if approval == "" {
			approval = "pending"
		}
		_, _ = tx.Exec(r.Context(), `
			INSERT INTO clip_candidates(id, project_id, title, start_frame, end_frame, fps,
				semantic_score, risk_flags, subtitle_cues, framing_mode, audio_config, approval_status)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8::jsonb,$9::jsonb,$10,$11::jsonb,$12)
		`, cid, projID, strFromAny(c["title"]), intFromAny(c["start_frame"]), intFromAny(c["end_frame"]), fps,
			floatFromAny(c["semantic_score"]), marshalJSON(c["risk_flags"], "[]"),
			marshalJSON(c["subtitle_cues"], "[]"), framing, marshalJSON(c["audio_config"], "{}"), approval)
	}
	if err := tx.Commit(r.Context()); err != nil {
		common.Error(w, http.StatusInternalServerError, common.CodeInternal, "提交版本恢复事务失败")
		return
	}
	common.OK(w, map[string]any{"restored": true, "project_id": projID, "version_no": foundVer, "restored_candidates": len(snap.Candidates)})
}
