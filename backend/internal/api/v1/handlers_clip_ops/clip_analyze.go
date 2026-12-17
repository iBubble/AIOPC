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
		var srcRaw, asrRaw, syncRaw, cfgRaw []byte
		var createdAt, updatedAt time.Time
		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT p.id, p.name, p.processing_mode, p.content_structure, p.template_id, p.aspect_ratio, p.resolution,
			       p.status, p.source_assets, p.asr_transcript, p.multicam_sync, p.render_config, p.created_at, p.updated_at,
			       COALESCE(NULLIF(p.render_config->>'output_asset_id',''),
			         (SELECT m.id FROM media_assets m WHERE m.project_id = p.id AND m.source_tag='clip_output' AND m.asset_type='video' AND COALESCE(m.meta->>'variant','packaged') <> 'clean_master' AND m.deleted_at IS NULL ORDER BY m.created_at DESC LIMIT 1), '') AS out_asset_id,
			       COALESCE(NULLIF(p.render_config->>'clean_asset_id',''),
			         (SELECT m.id FROM media_assets m WHERE m.project_id = p.id AND m.source_tag='clip_output' AND m.asset_type='video' AND m.meta->>'variant'='clean_master' AND m.deleted_at IS NULL ORDER BY m.created_at DESC LIMIT 1), '') AS clean_asset_id,
			       COALESCE(NULLIF(p.render_config->>'srt_asset_id',''),
			         (SELECT m.id FROM media_assets m WHERE m.project_id = p.id AND m.source_tag='clip_output' AND m.asset_type='subtitle' AND m.deleted_at IS NULL ORDER BY m.created_at DESC LIMIT 1), '') AS srt_asset_id
			FROM clip_projects p WHERE p.id=$1 AND p.workspace_id=$2
		`, projID, claims.WorkspaceID).Scan(
			&id, &name, &mode, &structure, &tplID, &ratio, &res, &status,
			&srcRaw, &asrRaw, &syncRaw, &cfgRaw, &createdAt, &updatedAt, &outID, &cleanID, &srtID,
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
			Title:       "智能剪辑高光分析: " + name,
			Stage:       "初始化分析队列",
			ParamsSnapshot: map[string]any{
				"project_id": projID, "target_duration_sec": req.TargetDurationSec,
				"candidate_count": req.CandidateCount, "topic_keywords": req.TopicKeywords,
			},
		})
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		_, _ = d.DB.Pool.Exec(r.Context(), `UPDATE clip_projects SET status='analyzing', updated_at=NOW() WHERE id=$1`, projID)

		srcAssets := unmarshalJSONOr(srcRaw, []clipSourceAssetReq{})
		existingASR := unmarshalJSONOr(asrRaw, map[string]any{})
		go executeClipAnalysis(d, claims.WorkspaceID, projID, task.ID, mode, structure, srcAssets, existingASR, req.Langs, req.TopicKeywords, req.TargetDurationSec, req.CandidateCount, req.AutoApproveSafe)

		common.OK(w, map[string]any{"task_id": task.ID, "project_id": projID, "status": "analyzing"})
	}
}

func executeClipAnalysis(
	d *common.Deps, workspaceID, projID, taskID, mode, structure string,
	srcAssets []clipSourceAssetReq, existingASR map[string]any,
	langs, topicKeywords string, targetDurSec, candCount int, autoApprove bool,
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

	_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 10, 1, 3, "加载源素材与字幕", "", "", nil)

	resolvedPaths := make([]string, 0, len(srcAssets))
	for _, sa := range srcAssets {
		if sa.AssetID != "" {
			if ast, err := loadAsset(ctx, d, workspaceID, sa.AssetID); err == nil && ast.AbsPath != "" {
				resolvedPaths = append(resolvedPaths, ast.AbsPath)
				continue
			}
		}
		if sa.MediaPath != "" {
			if _, err := os.Stat(sa.MediaPath); err == nil {
				resolvedPaths = append(resolvedPaths, sa.MediaPath)
			}
		}
	}

	// 步骤 1: 调用 :29196/v1/subtitles/extract 提取词级时间戳全文
	cues := extractCuesFromMap(existingASR)
	asrResult := existingASR
	if len(cues) == 0 && len(resolvedPaths) > 0 && d.SRVOR != nil {
		if raw, err := os.ReadFile(resolvedPaths[0]); err == nil {
			if extracted, err := d.SRVOR.ExtractSubtitles(ctx, srvor.FilePart{Filename: "source.mp4", Data: raw}, langs, topicKeywords, true); err == nil {
				asrResult = extracted
				cues = extractCuesFromMap(extracted)
			}
		}
	}
	_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 40, 2, 3, "多机位音频偏移同步", "", "", nil)

	// 步骤 2: 多机位自动调 media-worker /internal/v1/audio/sync-offset 计算精准 ms 偏移
	syncReport := map[string]any{"reference_index": 0, "offsets": []map[string]any{}}
	if len(resolvedPaths) >= 2 && d.Media != nil {
		offsets := make([]map[string]any, 0, len(resolvedPaths)-1)
		for i := 1; i < len(resolvedPaths); i++ {
			var syncOut map[string]any
			err := d.Media.CallJSON(ctx, "/internal/v1/audio/sync-offset", map[string]any{
				"reference_path": resolvedPaths[0],
				"target_path":    resolvedPaths[i],
			}, &syncOut)
			entry := map[string]any{"track_index": i, "filename": filepath.Base(resolvedPaths[i])}
			if err != nil {
				entry["error"] = err.Error()
			} else {
				entry["offset_ms"] = syncOut["offset_ms"]
				entry["confidence"] = syncOut["confidence"]
				entry["is_valid"] = syncOut["is_valid"]
			}
			offsets = append(offsets, entry)
		}
		syncReport["offsets"] = offsets
	}

	_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 70, 3, 3, "Qwen3.8 高光切片与语义风险分析", "", "", nil)
	candidates := analyzeHighlightCandidates(ctx, d, workspaceID, mode, structure, topicKeywords, targetDurSec, candCount, cues)

	// 持久化转写全文、多机位同步与候选切片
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
					semantic_score, risk_flags, subtitle_cues, framing_mode, audio_config, approval_status)
				VALUES($1,$2,$3,$4,$5,30.0,$6,$7::jsonb,$8::jsonb,'keep_full','{"volume":1.0,"denoise":true}'::jsonb,$9)
			`, newID("cnd"), projID, c.Title, c.StartFrame, c.EndFrame, c.SemanticScore,
				marshalJSON(c.RiskFlags, "[]"), marshalJSON(c.SubtitleCues, "[]"), approval)
		}
	}
	_ = d.Queue.UpdateProgress(context.Background(), workspaceID, taskID, queue.StatusCompleted, 100, 3, 3, "高光分析完成，可进入审片精修", "", "", map[string]any{
		"project_id": projID, "candidate_count": len(candidates), "multicam_sync": syncReport,
	})
}
