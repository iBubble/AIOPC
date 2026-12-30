package handlers_clip_ops

import (
	"encoding/json"
	"fmt"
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
		var projID, title, framing, approval, reviewNotes, versionTag string
		var startF, endF int
		var fps float64
		var subRaw, audRaw, rangesRaw, faceRaw []byte
		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT c.project_id, c.title, c.start_frame, c.end_frame, c.fps,
			       c.subtitle_cues, c.framing_mode, c.audio_config, c.approval_status,
			       COALESCE(c.ranges_json, '[]'::jsonb), COALESCE(c.face_track_meta, '{}'::jsonb),
			       COALESCE(c.review_notes, ''), COALESCE(c.version_tag, 'v1')
			FROM clip_candidates c
			JOIN clip_projects p ON p.id = c.project_id
			WHERE c.id=$1 AND p.workspace_id=$2
		`, cid, claims.WorkspaceID).Scan(&projID, &title, &startF, &endF, &fps, &subRaw, &framing, &audRaw, &approval,
			&rangesRaw, &faceRaw, &reviewNotes, &versionTag)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "候选切片不存在")
			return
		}
		if fps <= 0 {
			fps = 30.0
		}

		var req struct {
			Title            *string               `json:"title"`
			StartFrame       *int                  `json:"start_frame"`
			EndFrame         *int                  `json:"end_frame"`
			StartSec         *float64              `json:"start_sec"`
			EndSec           *float64              `json:"end_sec"`
			SubtitleCues     *[]SubtitleCueItem    `json:"subtitle_cues"`
			FramingMode      *string               `json:"framing_mode"`
			AudioConfig      map[string]any        `json:"audio_config"`
			MulticamOffsetMS *float64              `json:"multicam_offset_ms"`
			ApprovalStatus   *string               `json:"approval_status"`
			RangesJSON       *[]CandidateRangeItem `json:"ranges_json"`
			FaceTrackMeta    map[string]any        `json:"face_track_meta"`
			ReviewNotes      *string               `json:"review_notes"`
			VersionTag       *string               `json:"version_tag"`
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
		if req.ReviewNotes != nil {
			reviewNotes = strings.TrimSpace(*req.ReviewNotes)
		}
		if req.VersionTag != nil && strings.TrimSpace(*req.VersionTag) != "" {
			versionTag = strings.TrimSpace(*req.VersionTag)
		}
		cues := unmarshalJSONOr(subRaw, []SubtitleCueItem{})
		if req.SubtitleCues != nil {
			cues = *req.SubtitleCues
		}
		cues, hitRisks := scanRiskWordsForCues(cues, nil)
		audMap := unmarshalJSONOr(audRaw, map[string]any{})
		if req.AudioConfig != nil {
			for k, v := range req.AudioConfig {
				audMap[k] = v
			}
		}
		if req.MulticamOffsetMS != nil {
			audMap["multicam_offset_ms"] = *req.MulticamOffsetMS
		}
		faceMeta := unmarshalJSONOr(faceRaw, map[string]any{})
		if req.FaceTrackMeta != nil {
			for k, v := range req.FaceTrackMeta {
				faceMeta[k] = v
			}
		}
		if len(hitRisks) > 0 {
			faceMeta["risk_highlights"] = hitRisks
		}
		primaryAssetID, _ := resolveProjectPrimarySourceURL(r.Context(), d, projID)
		ranges := unmarshalJSONOr(rangesRaw, []CandidateRangeItem{})
		if req.RangesJSON != nil {
			var rErr error
			ranges, startF, endF, rErr = normalizeCandidateRanges(*req.RangesJSON, fps, framing, primaryAssetID, startF, endF)
			if rErr != nil {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, rErr.Error())
				return
			}
		} else {
			ranges, _, _, _ = normalizeCandidateRanges(ranges, fps, framing, primaryAssetID, startF, endF)
			if len(ranges) == 1 {
				ranges[0].StartFrame, ranges[0].EndFrame = startF, endF
				ranges[0].StartSec, ranges[0].EndSec = round3(float64(startF)/fps), round3(float64(endF)/fps)
				ranges[0].FramingMode = framing
			}
		}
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
		_, err = d.DB.Pool.Exec(r.Context(), `
			UPDATE clip_candidates
			SET title=$2, start_frame=$3, end_frame=$4, subtitle_cues=$5::jsonb,
			    framing_mode=$6, audio_config=$7::jsonb, approval_status=$8,
			    ranges_json=$9::jsonb, face_track_meta=$10::jsonb, review_notes=$11, version_tag=$12, updated_at=NOW()
			WHERE id=$1
		`, cid, title, startF, endF, marshalJSON(cues, "[]"), framing, marshalJSON(audMap, "{}"), approval,
			marshalJSON(ranges, "[]"), marshalJSON(faceMeta, "{}"), reviewNotes, versionTag)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "更新候选切片失败")
			return
		}
		common.OK(w, map[string]any{
			"id": cid, "project_id": projID, "title": title,
			"start_frame": startF, "end_frame": endF, "fps": fps,
			"start_sec": round3(float64(startF) / fps), "end_sec": round3(float64(endF) / fps),
			"framing_mode": framing, "audio_config": audMap, "approval_status": approval,
			"subtitle_cues": cues, "risk_highlights": hitRisks, "ranges_json": ranges,
			"face_track_meta": faceMeta, "review_notes": reviewNotes, "version_tag": versionTag,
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

func computeVersionDiffSummary(prevVer int, prevCands, currCands []map[string]any) map[string]any {
	prevMap := map[string]map[string]any{}
	for _, c := range prevCands {
		prevMap[strFromAny(c["id"])] = c
	}
	currMap := map[string]map[string]any{}
	var approved, rejected, pending, added, modified int
	changes := make([]map[string]any, 0)
	changedFieldsSet := map[string]bool{}
	watchFields := []string{"title", "start_frame", "end_frame", "framing_mode", "approval_status", "ranges_json", "subtitle_cues", "face_track_meta", "review_notes", "audio_config"}

	for _, c := range currCands {
		id := strFromAny(c["id"])
		currMap[id] = c
		switch strFromAny(c["approval_status"]) {
		case "approved":
			approved++
		case "rejected":
			rejected++
		default:
			pending++
		}
		old, exists := prevMap[id]
		if !exists {
			added++
			changes = append(changes, map[string]any{"candidate_id": id, "title": strFromAny(c["title"]), "change_type": "added", "fields": []string{}})
			continue
		}
		var diffFields []string
		for _, f := range watchFields {
			if marshalJSON(old[f], "") != marshalJSON(c[f], "") {
				diffFields = append(diffFields, f)
				changedFieldsSet[f] = true
			}
		}
		if len(diffFields) > 0 {
			modified++
			changes = append(changes, map[string]any{"candidate_id": id, "title": strFromAny(c["title"]), "change_type": "modified", "fields": diffFields})
		}
	}
	removed := 0
	for id, old := range prevMap {
		if _, ok := currMap[id]; !ok {
			removed++
			changes = append(changes, map[string]any{"candidate_id": id, "title": strFromAny(old["title"]), "change_type": "removed", "fields": []string{}})
		}
	}
	changedFields := make([]string, 0, len(changedFieldsSet))
	for f := range changedFieldsSet {
		changedFields = append(changedFields, f)
	}
	summaryText := fmt.Sprintf("初始快照：共 %d 条候选切片（已通过 %d 条）", len(currCands), approved)
	if prevVer > 0 {
		summaryText = fmt.Sprintf("较 v%d：新增 %d、修改 %d、移除 %d（已通过 %d 条）", prevVer, added, modified, removed, approved)
	}
	return map[string]any{
		"prev_version_no": prevVer, "candidate_count": len(currCands),
		"added_count": added, "removed_count": removed, "modified_count": modified,
		"approved_count": approved, "rejected_count": rejected, "pending_count": pending,
		"changed_fields": changedFields, "changes": changes, "summary_text": summaryText,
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

		var prevVer int
		var prevSnapRaw []byte
		_ = d.DB.Pool.QueryRow(r.Context(), `SELECT version_no, snapshot FROM clip_versions WHERE project_id=$1 ORDER BY version_no DESC LIMIT 1`, projID).Scan(&prevVer, &prevSnapRaw)
		nextVer := prevVer + 1
		var prevSnap struct {
			Candidates []map[string]any `json:"candidates"`
		}
		_ = json.Unmarshal(prevSnapRaw, &prevSnap)
		currCands := queryProjectCandidates(r.Context(), d, projID)
		diffSummary := computeVersionDiffSummary(prevVer, prevSnap.Candidates, currCands)
		snap := map[string]any{
			"render_config": unmarshalJSONOr(renderCfgRaw, map[string]any{}),
			"candidates":    currCands,
		}
		vid := newID("ver")
		_, err := d.DB.Pool.Exec(r.Context(), `
			INSERT INTO clip_versions(id, project_id, version_no, note, snapshot, diff_summary, created_by)
			VALUES($1,$2,$3,$4,$5::jsonb,$6::jsonb,$7)
		`, vid, projID, nextVer, strings.TrimSpace(req.Note), marshalJSON(snap, "{}"), marshalJSON(diffSummary, "{}"), claims.UserID)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "保存版本快照失败")
			return
		}
		common.OK(w, map[string]any{"id": vid, "project_id": projID, "version_no": nextVer, "note": req.Note, "diff_summary": diffSummary, "snapshot": snap})
	}
}

func handleRestoreClipVersionByID(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		projID := chi.URLParam(r, "id")
		vid := chi.URLParam(r, "vid")
		var exists bool
		_ = d.DB.Pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM clip_projects WHERE id=$1 AND workspace_id=$2)`, projID, claims.WorkspaceID).Scan(&exists)
		if !exists {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "剪辑工程不存在")
			return
		}
		restoreClipVersion(w, r, d, projID, vid, 0)
	}
}

func restoreClipVersion(w http.ResponseWriter, r *http.Request, d *common.Deps, projID, versionID string, versionNo int) {
	var foundID string
	var snapRaw, diffRaw []byte
	var foundVer int
	var err error
	if versionID != "" {
		err = d.DB.Pool.QueryRow(r.Context(), `SELECT id, version_no, snapshot, COALESCE(diff_summary,'{}'::jsonb) FROM clip_versions WHERE id=$1 AND project_id=$2`, versionID, projID).Scan(&foundID, &foundVer, &snapRaw, &diffRaw)
	} else {
		err = d.DB.Pool.QueryRow(r.Context(), `SELECT id, version_no, snapshot, COALESCE(diff_summary,'{}'::jsonb) FROM clip_versions WHERE version_no=$1 AND project_id=$2`, versionNo, projID).Scan(&foundID, &foundVer, &snapRaw, &diffRaw)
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
		vTag := defaultClipStr(strFromAny(c["version_tag"]), "v1")
		_, _ = tx.Exec(r.Context(), `
			INSERT INTO clip_candidates(id, project_id, title, start_frame, end_frame, fps,
				semantic_score, risk_flags, subtitle_cues, framing_mode, audio_config, approval_status,
				ranges_json, face_track_meta, review_notes, version_tag)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8::jsonb,$9::jsonb,$10,$11::jsonb,$12,$13::jsonb,$14::jsonb,$15,$16)
		`, cid, projID, strFromAny(c["title"]), intFromAny(c["start_frame"]), intFromAny(c["end_frame"]), fps,
			floatFromAny(c["semantic_score"]), marshalJSON(c["risk_flags"], "[]"),
			marshalJSON(c["subtitle_cues"], "[]"), framing, marshalJSON(c["audio_config"], "{}"), approval,
			marshalJSON(c["ranges_json"], "[]"), marshalJSON(c["face_track_meta"], "{}"), strFromAny(c["review_notes"]), vTag)
	}
	if err := tx.Commit(r.Context()); err != nil {
		common.Error(w, http.StatusInternalServerError, common.CodeInternal, "提交版本恢复事务失败")
		return
	}
	common.OK(w, map[string]any{
		"restored": true, "project_id": projID, "version_id": foundID, "version_no": foundVer,
		"diff_summary": unmarshalJSONOr(diffRaw, map[string]any{}), "restored_candidates": len(snap.Candidates),
	})
}

func handleSplitClipCandidate(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		cid := chi.URLParam(r, "cid")
		var projID, title, framing string
		var startF, endF int
		var fps float64
		var rangesRaw, subRaw, audRaw []byte
		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT c.project_id, c.title, c.start_frame, c.end_frame, c.fps,
			       COALESCE(c.ranges_json,'[]'::jsonb), c.framing_mode, c.subtitle_cues, c.audio_config
			FROM clip_candidates c JOIN clip_projects p ON p.id=c.project_id
			WHERE c.id=$1 AND p.workspace_id=$2
		`, cid, claims.WorkspaceID).Scan(&projID, &title, &startF, &endF, &fps, &rangesRaw, &framing, &subRaw, &audRaw)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "候选切片不存在")
			return
		}
		if fps <= 0 {
			fps = 30.0
		}
		var req struct {
			SplitFrame   *int     `json:"split_frame"`
			SplitSec     *float64 `json:"split_sec"`
			RangeID      string   `json:"range_id"`
			AsCandidates bool     `json:"as_candidates"`
		}
		_ = common.DecodeJSON(r, &req)
		splitF := (startF + endF) / 2
		if req.SplitFrame != nil {
			splitF = *req.SplitFrame
		} else if req.SplitSec != nil {
			splitF = int(math.Round(*req.SplitSec * fps))
		}
		primaryAssetID, _ := resolveProjectPrimarySourceURL(r.Context(), d, projID)
		ranges, _, _, _ := normalizeCandidateRanges(unmarshalJSONOr(rangesRaw, []CandidateRangeItem{}), fps, framing, primaryAssetID, startF, endF)
		if req.AsCandidates {
			if splitF <= startF || splitF >= endF {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "拆段帧号必须严格位于区间内部")
				return
			}
			r1, _, _, _ := normalizeCandidateRanges(nil, fps, framing, primaryAssetID, startF, splitF)
			r2, _, _, _ := normalizeCandidateRanges(nil, fps, framing, primaryAssetID, splitF, endF)
			_, _ = d.DB.Pool.Exec(r.Context(), `UPDATE clip_candidates SET end_frame=$2, ranges_json=$3::jsonb, updated_at=NOW() WHERE id=$1`, cid, splitF, marshalJSON(r1, "[]"))
			newCID := newID("cnd")
			_, _ = d.DB.Pool.Exec(r.Context(), `
				INSERT INTO clip_candidates(id, project_id, title, start_frame, end_frame, fps, semantic_score, risk_flags, subtitle_cues, framing_mode, audio_config, approval_status, ranges_json, version_tag)
				VALUES($1,$2,$3,$4,$5,$6,0.85,'[]'::jsonb,$7::jsonb,$8,$9::jsonb,'pending',$10::jsonb,'v2')
			`, newCID, projID, title+" (拆分段)", splitF, endF, fps, string(subRaw), framing, string(audRaw), marshalJSON(r2, "[]"))
			common.OK(w, map[string]any{
				"split": true, "mode": "candidates", "first_id": cid, "second_id": newCID,
				"candidates": queryProjectCandidates(r.Context(), d, projID),
			})
			return
		}
		out := make([]CandidateRangeItem, 0, len(ranges)+1)
		didSplit := false
		for _, rg := range ranges {
			if !didSplit && (req.RangeID == "" || rg.ID == req.RangeID) && splitF > rg.StartFrame && splitF < rg.EndFrame {
				didSplit = true
				left, right := rg, rg
				left.EndFrame, right.StartFrame = splitF, splitF
				left.ID, right.ID = fmt.Sprintf("rng_%d", len(out)+1), fmt.Sprintf("rng_%d", len(out)+2)
				out = append(out, left, right)
				continue
			}
			rg.ID = fmt.Sprintf("rng_%d", len(out)+1)
			out = append(out, rg)
		}
		if !didSplit {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "拆段帧号未命中可拆分区间")
			return
		}
		norm, minSF, maxEF, _ := normalizeCandidateRanges(out, fps, framing, primaryAssetID, startF, endF)
		_, _ = d.DB.Pool.Exec(r.Context(), `UPDATE clip_candidates SET start_frame=$2, end_frame=$3, ranges_json=$4::jsonb, updated_at=NOW() WHERE id=$1`, cid, minSF, maxEF, marshalJSON(norm, "[]"))
		common.OK(w, map[string]any{
			"split": true, "mode": "ranges", "id": cid, "ranges_json": norm,
			"candidates": queryProjectCandidates(r.Context(), d, projID),
		})
	}
}
