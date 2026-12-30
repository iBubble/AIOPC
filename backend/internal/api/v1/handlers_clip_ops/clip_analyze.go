package handlers_clip_ops

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/go-chi/chi/v5"
)

func handleGetClipProject(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		projID := chi.URLParam(r, "id")
		var id, name, mode, structure, tplID, ratio, res, status, outID, cleanID, srtID string
		var srcRaw, asrRaw, syncRaw, cfgRaw, metaRaw, expRaw []byte
		var createdAt, updatedAt time.Time
		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT p.id, p.name, p.processing_mode, p.content_structure, p.template_id, p.aspect_ratio, p.resolution,
			       p.status, p.source_assets, p.asr_transcript, p.multicam_sync, p.render_config,
			       COALESCE(p.project_meta, '{}'::jsonb), COALESCE(p.export_history, '[]'::jsonb),
			       p.created_at, p.updated_at,
			       COALESCE(NULLIF(p.render_config->>'output_asset_id',''),
			         (SELECT m.id FROM media_assets m WHERE m.project_id = p.id AND m.source_tag='clip_output' AND m.asset_type='video' AND COALESCE(m.meta->>'variant','packaged') <> 'clean_master' AND m.deleted_at IS NULL ORDER BY m.created_at DESC LIMIT 1), '') AS out_asset_id,
			       COALESCE(NULLIF(p.render_config->>'clean_asset_id',''),
			         (SELECT m.id FROM media_assets m WHERE m.project_id = p.id AND m.source_tag='clip_output' AND m.asset_type='video' AND m.meta->>'variant'='clean_master' AND m.deleted_at IS NULL ORDER BY m.created_at DESC LIMIT 1), '') AS clean_asset_id,
			       COALESCE(NULLIF(p.render_config->>'srt_asset_id',''),
			         (SELECT m.id FROM media_assets m WHERE m.project_id = p.id AND m.source_tag='clip_output' AND m.asset_type='subtitle' AND m.deleted_at IS NULL ORDER BY m.created_at DESC LIMIT 1), '') AS srt_asset_id
			FROM clip_projects p WHERE p.id=$1 AND p.workspace_id=$2
		`, projID, claims.WorkspaceID).Scan(
			&id, &name, &mode, &structure, &tplID, &ratio, &res, &status,
			&srcRaw, &asrRaw, &syncRaw, &cfgRaw, &metaRaw, &expRaw, &createdAt, &updatedAt, &outID, &cleanID, &srtID,
		)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "剪辑工程不存在")
			return
		}
		cands := queryProjectCandidates(r.Context(), d, projID)
		versions := queryProjectVersions(r.Context(), d, projID)
		common.OK(w, map[string]any{
			"id":                id,
			"name":              name,
			"processing_mode":   mode,
			"content_structure": structure,
			"template_id":       tplID,
			"aspect_ratio":      ratio,
			"resolution":        res,
			"status":            status,
			"source_assets":     unmarshalJSONOr(srcRaw, []map[string]any{}),
			"asr_transcript":    unmarshalJSONOr(asrRaw, map[string]any{}),
			"multicam_sync":     unmarshalJSONOr(syncRaw, map[string]any{}),
			"render_config":     unmarshalJSONOr(cfgRaw, map[string]any{}),
			"project_meta":      unmarshalJSONOr(metaRaw, map[string]any{}),
			"export_history":    unmarshalJSONOr(expRaw, []map[string]any{}),
			"output_asset_id":   outID,
			"output_url":        assetDownloadURL(outID),
			"clean_asset_id":    cleanID,
			"clean_url":         assetDownloadURL(cleanID),
			"srt_asset_id":      srtID,
			"srt_url":           assetDownloadURL(srtID),
			"candidates":        cands,
			"versions":          versions,
			"created_at":        createdAt,
			"updated_at":        updatedAt,
		})
	}
}

func handleAnalyzeClipProject(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		projID := chi.URLParam(r, "id")
		var name, mode, structure string
		var srcRaw, asrRaw []byte
		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT name, processing_mode, content_structure, source_assets, asr_transcript
			FROM clip_projects WHERE id=$1 AND workspace_id=$2
		`, projID, claims.WorkspaceID).Scan(&name, &mode, &structure, &srcRaw, &asrRaw)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "剪辑工程不存在")
			return
		}

		var req struct {
			TargetDurationSec int    `json:"target_duration_sec"`
			CandidateCount    int    `json:"candidate_count"`
			TopicKeywords     string `json:"topic_keywords"`
			Langs             string `json:"langs"`
			AutoApproveSafe   bool   `json:"auto_approve_safe"`
			UseExternal       bool   `json:"use_external"`
		}
		_ = common.DecodeJSON(r, &req)
		if req.TargetDurationSec <= 0 {
			req.TargetDurationSec = 60
		}
		if req.CandidateCount <= 0 || req.CandidateCount > 20 {
			req.CandidateCount = 3
		}
		if req.Langs == "" {
			req.Langs = "zh"
		}

		task, err := d.Queue.Create(r.Context(), &queue.Task{
			WorkspaceID: claims.WorkspaceID,
			UserID:      claims.UserID,
			Module:      "clip",
			SubMode:     "analyze",
			Engine:      "srvor_local",
			PricingKey:  "clip_analyze", PricingQuantity: 1,
			Title: "智能剪辑高光分析: " + name,
			Stage: "初始化分析队列",
			ParamsSnapshot: map[string]any{
				"project_id": projID, "target_duration_sec": req.TargetDurationSec,
				"candidate_count": req.CandidateCount, "topic_keywords": req.TopicKeywords,
				"use_external": req.UseExternal,
			},
		})
		if err != nil {
			common.WriteTaskCreateError(w, err)
			return
		}
		_, _ = d.DB.Pool.Exec(r.Context(), `UPDATE clip_projects SET status='analyzing', updated_at=NOW() WHERE id=$1`, projID)

		srcAssets := unmarshalJSONOr(srcRaw, []clipSourceAssetReq{})
		existingASR := unmarshalJSONOr(asrRaw, map[string]any{})
		go executeClipAnalysis(d, claims.WorkspaceID, projID, task.ID, mode, structure, srcAssets, existingASR, req.Langs, req.TopicKeywords, req.TargetDurationSec, req.CandidateCount, req.AutoApproveSafe, req.UseExternal)

		common.OK(w, map[string]any{
			"task_id": task.ID, "project_id": projID, "status": "analyzing",
			"engine": "srvor_local", "model": "qwen3.8-27b",
		})
	}
}

type resolvedClipSource struct {
	AssetID string
	Path    string
	FPS     float64
	DurSec  float64
}

func resolveClipAnalysisSources(ctx context.Context, d *common.Deps, workspaceID string, srcAssets []clipSourceAssetReq) []resolvedClipSource {
	limit := len(srcAssets)
	if limit > 100 {
		limit = 100
	}
	out := make([]resolvedClipSource, 0, limit)
	for _, sa := range srcAssets[:limit] {
		if sa.AssetID != "" {
			if ast, err := loadAsset(ctx, d, workspaceID, sa.AssetID); err == nil && ast.AbsPath != "" {
				fps := ast.FPS
				if fps <= 0 {
					fps = 30.0
				}
				out = append(out, resolvedClipSource{AssetID: ast.ID, Path: ast.AbsPath, FPS: fps, DurSec: ast.DurationSec})
				continue
			}
		}
		if sa.MediaPath != "" {
			if _, err := os.Stat(sa.MediaPath); err == nil {
				out = append(out, resolvedClipSource{Path: sa.MediaPath, FPS: 30.0})
			}
		}
	}
	return out
}

func extractClipProjectASR(ctx context.Context, d *common.Deps, mode, langs, topicKeywords string, resolved []resolvedClipSource, existing map[string]any) (map[string]any, []SubtitleCueItem) {
	cues := extractCuesFromMap(existing)
	if len(cues) > 0 || len(resolved) == 0 || d.SRVOR == nil {
		return existing, cues
	}
	maxASR := 1
	if mode == "multi_asset_assemble" && len(resolved) > 1 {
		maxASR = len(resolved)
		if maxASR > 10 {
			maxASR = 10
		}
	}
	mergedASR := map[string]any{"source": "srvor_whisper", "words": []any{}}
	var mergedCues []SubtitleCueItem
	var mergedWords []any
	offsetSec := 0.0
	for i := 0; i < maxASR; i++ {
		f, err := os.Open(resolved[i].Path)
		if err != nil {
			continue
		}
		extracted, exErr := d.SRVOR.ExtractSubtitles(ctx, srvor.FilePart{Filename: filepath.Base(resolved[i].Path), Reader: f}, langs, topicKeywords, true)
		_ = f.Close()
		if exErr != nil {
			continue
		}
		if i == 0 {
			for k, v := range extracted {
				mergedASR[k] = v
			}
		}
		for _, c := range extractCuesFromMap(extracted) {
			mergedCues = append(mergedCues, SubtitleCueItem{
				Index: len(mergedCues) + 1, StartSec: round3(offsetSec + c.StartSec), EndSec: round3(offsetSec + c.EndSec), Text: c.Text,
			})
		}
		if ws, ok := extracted["words"].([]any); ok {
			mergedWords = append(mergedWords, ws...)
		}
		dur := resolved[i].DurSec
		if dur <= 0 {
			dur = floatFromAny(extracted["duration_sec"])
		}
		offsetSec += dur
	}
	mergedASR["words"] = mergedWords
	return mergedASR, mergedCues
}

func executeClipAnalysis(
	d *common.Deps, workspaceID, projID, taskID, mode, structure string,
	srcAssets []clipSourceAssetReq, existingASR map[string]any,
	langs, topicKeywords string, targetDurSec, candCount int, autoApprove, useExternal bool,
) {
	markProjFailed := func(fCtx context.Context) {
		if d.DB != nil && d.DB.Pool != nil {
			_, _ = d.DB.Pool.Exec(fCtx, `UPDATE clip_projects SET status='failed', updated_at=NOW() WHERE id=$1`, projID)
		}
	}
	defer recoverClipOpsPanic(d, workspaceID, taskID, "智能剪辑高光分析", markProjFailed)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	d.Queue.RegisterWorkspaceCancel(workspaceID, taskID, cancel)
	defer d.Queue.UnregisterCancel(taskID)

	_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 10, 1, 4, "加载源素材与分块字幕提取", "", "", nil)
	resolved := resolveClipAnalysisSources(ctx, d, workspaceID, srcAssets)
	asrResult, cues := extractClipProjectASR(ctx, d, mode, langs, topicKeywords, resolved, existingASR)
	_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 40, 2, 4, "多机位音频偏移同步分析", "", "", nil)

	refAssetID := ""
	if len(resolved) > 0 {
		refAssetID = resolved[0].AssetID
	}
	syncReport := map[string]any{
		"enabled":            len(resolved) >= 2,
		"reference_index":    0,
		"reference_asset_id": refAssetID,
		"offsets":            []map[string]any{},
		"tracks":             []map[string]any{},
	}
	if len(resolved) >= 2 && d.Media != nil {
		maxTracks := len(resolved)
		if maxTracks > 16 {
			maxTracks = 16
		}
		offsets := make([]map[string]any, 0, maxTracks-1)
		for i := 1; i < maxTracks; i++ {
			syncOut, sErr := d.Media.AudioSyncOffset(ctx, resolved[0].Path, resolved[i].Path, 60, 10)
			entry := map[string]any{"track_index": i, "asset_id": resolved[i].AssetID, "filename": filepath.Base(resolved[i].Path)}
			if sErr != nil {
				entry["error"] = sErr.Error()
			} else {
				entry["offset_ms"] = syncOut["offset_ms"]
				entry["confidence"] = syncOut["confidence"]
				entry["is_valid"] = syncOut["is_valid"]
			}
			offsets = append(offsets, entry)
		}
		syncReport["offsets"] = offsets
		syncReport["tracks"] = offsets
	}

	_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 68, 3, 4, "Local-First Qwen3.8 语义分段与风险词标黄", "", "", nil)
	primaryFPS := 30.0
	if len(resolved) > 0 && resolved[0].FPS > 0 {
		primaryFPS = resolved[0].FPS
	}
	candidates, usedModel, engineSrc := analyzeHighlightCandidatesV2(ctx, d, workspaceID, mode, structure, topicKeywords, targetDurSec, candCount, refAssetID, primaryFPS, cues, useExternal)

	if asrResult == nil {
		asrResult = map[string]any{}
	}
	highlightedCues, allRisks := scanRiskWordsForCues(cues, nil)
	asrResult["cues"] = highlightedCues
	asrResult["cue_count"] = len(highlightedCues)
	asrResult["words"] = extractWordTimestampsFromASR(asrResult, highlightedCues, candidates)
	asrResult["risk_summary"] = map[string]any{"total_risks": len(allRisks), "words": allRisks}
	asrResult["engine"] = engineSrc
	asrResult["model"] = usedModel

	_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 90, 4, 4, "保存语义分段与多区间候选切片", "", "", nil)
	if d.DB != nil && d.DB.Pool != nil {
		_, _ = d.DB.Pool.Exec(ctx, `
			UPDATE clip_projects
			SET asr_transcript=$2::jsonb, multicam_sync=$3::jsonb, status='reviewing', updated_at=NOW()
			WHERE id=$1
		`, projID, marshalJSON(asrResult, "{}"), marshalJSON(syncReport, "{}"))

		for _, c := range candidates {
			approval := "pending"
			if autoApprove && len(c.RiskFlags) == 0 && c.SemanticScore >= 0.75 {
				approval = "approved"
			}
			_, _ = d.DB.Pool.Exec(ctx, `
				INSERT INTO clip_candidates(id, project_id, title, start_frame, end_frame, fps,
					semantic_score, risk_flags, subtitle_cues, framing_mode, audio_config, approval_status,
					ranges_json, face_track_meta, review_notes, version_tag)
				VALUES($1,$2,$3,$4,$5,$6,$7,$8::jsonb,$9::jsonb,'keep_full','{"volume":1.0,"denoise":true}'::jsonb,$10,
					$11::jsonb,$12::jsonb,$13,'v2')
			`, newID("cnd"), projID, c.Title, c.StartFrame, c.EndFrame, primaryFPS, c.SemanticScore,
				marshalJSON(c.RiskFlags, "[]"), marshalJSON(c.SubtitleCues, "[]"), approval,
				marshalJSON(c.Ranges, "[]"), marshalJSON(c.FaceTrackMeta, "{}"), c.ReviewNotes)
		}
	}
	_ = d.Queue.UpdateProgress(context.Background(), workspaceID, taskID, queue.StatusCompleted, 100, 4, 4, "高光分析完成，可进入审片精修", "", "", map[string]any{
		"project_id": projID, "candidate_count": len(candidates), "multicam_sync": syncReport,
		"engine": engineSrc, "model": usedModel,
	})
}
