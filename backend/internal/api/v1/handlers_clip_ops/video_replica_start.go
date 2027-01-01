package handlers_clip_ops

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
)

type replicaSegmentPlan struct {
	Index    int     `json:"index"`
	StartSec float64 `json:"start_sec"`
	EndSec   float64 `json:"end_sec"`
	Prompt   string  `json:"prompt,omitempty"`
}

func handleReplicaOriginalStart(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		var req struct {
			TaskID             string   `json:"task_id"`
			AnalysisID         string   `json:"analysis_id"`
			ResumeFromTaskID   string   `json:"resume_from_task_id"` // 兼容前端断点续跑字段
			Resume             bool     `json:"resume"`
			RetryFailedOnly    bool     `json:"retry_failed_only"`
			SourceVideoAssetID string   `json:"source_video_asset_id"`
			SourceAssetID      string   `json:"source_asset_id"` // 兼容视频复刻前端字段
			CharacterAssetID   string   `json:"character_asset_id"`
			PortraitAssetID    string   `json:"portrait_asset_id"` // 兼容视频复刻前端字段
			CharacterID        string   `json:"character_id"`      // 兼容角色库 chr_* ID 字段
			Prompt             string   `json:"prompt"`
			CropRatio          string   `json:"crop_ratio"`
			LoRAID             string   `json:"lora_id"`
			LoRAScale          *float64 `json:"lora_scale"`
			LoRA               *struct {
				Name      string  `json:"name"`
				LocalPath string  `json:"local_path"`
				Scale     float64 `json:"scale"`
			} `json:"lora"`
			SelectedCuts []float64 `json:"selected_cuts"`
			CutPoints    []struct {
				TimestampSec float64 `json:"timestamp_sec"`
				TimeSec      float64 `json:"time_sec"`
				Selected     bool    `json:"selected"`
			} `json:"cut_points"` // 兼容前端切点对象数组
			Segments []replicaSegmentPlan `json:"segments"`
			Quality  string               `json:"quality"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		parsedMentions := parseReplicaPromptMentions(req.Prompt)
		if strings.TrimSpace(req.SourceVideoAssetID) == "" {
			req.SourceVideoAssetID = strings.TrimSpace(req.SourceAssetID)
		}
		if strings.TrimSpace(req.CharacterAssetID) == "" {
			req.CharacterAssetID = firstNonEmptyStr(req.PortraitAssetID, req.CharacterID)
		}
		if strings.TrimSpace(req.CharacterAssetID) == "" && len(parsedMentions.RoleIDs) > 0 {
			req.CharacterAssetID = parsedMentions.RoleIDs[0]
		}
		loraID := strings.TrimSpace(req.LoRAID)
		loraScale := 1.0
		if req.LoRAScale != nil && *req.LoRAScale > 0 {
			loraScale = *req.LoRAScale
		}
		if req.LoRA != nil {
			if loraID == "" {
				loraID = strings.TrimSpace(req.LoRA.Name)
				if loraID == "" && strings.TrimSpace(req.LoRA.LocalPath) != "" {
					loraID = filepath.Base(strings.TrimSpace(req.LoRA.LocalPath))
				}
			}
			if (req.LoRAScale == nil || *req.LoRAScale <= 0) && req.LoRA.Scale > 0 {
				loraScale = req.LoRA.Scale
			}
		}
		if len(req.SelectedCuts) == 0 && len(req.CutPoints) > 0 {
			for _, cp := range req.CutPoints {
				if !cp.Selected {
					continue
				}
				ts := cp.TimestampSec
				if ts <= 0 {
					ts = cp.TimeSec
				}
				if ts > 0 {
					req.SelectedCuts = append(req.SelectedCuts, ts)
				}
			}
		}
		taskID := strings.TrimSpace(req.TaskID)
		if taskID == "" && strings.TrimSpace(req.ResumeFromTaskID) != "" {
			taskID = strings.TrimSpace(req.ResumeFromTaskID)
			req.Resume = true
		}
		if taskID == "" {
			taskID = strings.TrimSpace(req.AnalysisID)
		}

		// 若传入已有任务 ID，读取快照以支持审批启动或中断任务断点续跑
		var existingSnap []byte
		if taskID != "" {
			if err := d.DB.Pool.QueryRow(r.Context(), `
				SELECT params_snapshot FROM generation_tasks WHERE id=$1 AND workspace_id=$2
			`, taskID, claims.WorkspaceID).Scan(&existingSnap); err != nil {
				common.Error(w, http.StatusNotFound, common.CodeNotFound, "指定的复刻任务不存在")
				return
			}
			snap := unmarshalJSONOr(existingSnap, map[string]any{})
			if req.SourceVideoAssetID == "" {
				req.SourceVideoAssetID = strFromAny(snap["source_video_asset_id"])
			}
			if req.CharacterAssetID == "" {
				req.CharacterAssetID = strFromAny(snap["character_asset_id"])
			}
		}
		if req.SourceVideoAssetID == "" || req.CharacterAssetID == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "必须提供源视频 source_video_asset_id 与替换角色图 character_asset_id")
			return
		}

		srcVid, err := loadAsset(r.Context(), d, claims.WorkspaceID, req.SourceVideoAssetID)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "源视频资产不存在")
			return
		}
		if _, okChar := resolveReplicaCharImage(r.Context(), d, claims.WorkspaceID, req.CharacterAssetID); !okChar {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "替换角色参考图不存在")
			return
		}

		if taskID == "" {
			snapInit := map[string]any{
				"source_video_asset_id": req.SourceVideoAssetID, "character_asset_id": req.CharacterAssetID, "prompt": req.Prompt,
			}
			if strings.TrimSpace(req.CropRatio) != "" {
				snapInit["portrait_crop"] = strings.TrimSpace(req.CropRatio)
			}
			t, err := d.Queue.Create(r.Context(), &queue.Task{
				WorkspaceID: claims.WorkspaceID, UserID: claims.UserID,
				Module: "replica", SubMode: "original_replace", Engine: "srvor_local",
				PricingKey: "replica_replace", PricingQuantity: 1,
				Title: "原视频角色替换复刻: " + srcVid.Filename, Stage: "初始化分段重绘计划",
				ParamsSnapshot: snapInit,
			})
			if err != nil {
				common.WriteTaskCreateError(w, err)
				return
			}
			taskID = t.ID
		} else if d.Points != nil {
			// 从切点分析复核后启动替换合成或断点续跑替换时，为替换合成阶段单独扣费并更新 _billing.charge_ref_id
			replaceRefID := fmt.Sprintf("%s:replace:%d", taskID, time.Now().UnixNano())
			if _, _, cErr := d.Points.ChargeForTaskWithQty(r.Context(), claims.UserID, claims.WorkspaceID, "replica_replace", replaceRefID, "原视频角色替换复刻: "+srcVid.Filename, 1); cErr != nil {
				common.WriteTaskCreateError(w, cErr)
				return
			}
			billingJSON, _ := json.Marshal(map[string]any{
				"pricing_key":   "replica_replace",
				"quantity":      1,
				"charge_ref_id": replaceRefID,
			})
			_, _ = d.DB.Pool.Exec(r.Context(), `
				UPDATE generation_tasks
				SET params_snapshot = jsonb_set(COALESCE(params_snapshot, '{}'::jsonb), '{_billing}', $2::jsonb, true),
				    updated_at = NOW()
				WHERE id=$1 AND workspace_id=$3
			`, taskID, string(billingJSON), claims.WorkspaceID)
		}

		// 若非续跑或尚无 task_segments，则依据人工复核后的切点写入持久化分段计划
		var existingSegCount int
		_ = d.DB.Pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM task_segments WHERE task_id=$1`, taskID).Scan(&existingSegCount)
		if existingSegCount == 0 || !req.Resume {
			plans := buildReplicaSegmentPlans(req.Segments, req.SelectedCuts, srcVid.DurationSec, parsedMentions.CleanPrompt)
			if existingSegCount > 0 && !req.Resume {
				_, _ = d.DB.Pool.Exec(r.Context(), `DELETE FROM task_segments WHERE task_id=$1`, taskID)
			}
			for _, p := range plans {
				_, _ = d.DB.Pool.Exec(r.Context(), `
					INSERT INTO task_segments(id, task_id, seg_index, status, start_sec, end_sec, prompt)
					VALUES($1,$2,$3,'queued',$4,$5,$6)
					ON CONFLICT (task_id, seg_index) DO NOTHING
				`, newID("seg"), taskID, p.Index, p.StartSec, p.EndSec, p.Prompt)
			}
		} else if req.RetryFailedOnly {
			_, _ = d.DB.Pool.Exec(r.Context(), `UPDATE task_segments SET status='queued', error_message='', updated_at=NOW() WHERE task_id=$1 AND status <> 'completed'`, taskID)
		}

		snapPatch := map[string]any{}
		if loraID != "" {
			snapPatch["lora_id"] = loraID
			snapPatch["lora_scale"] = loraScale
		}
		if strings.TrimSpace(req.CropRatio) != "" {
			snapPatch["portrait_crop"] = strings.TrimSpace(req.CropRatio)
		}
		if len(snapPatch) > 0 {
			patchRaw, _ := json.Marshal(snapPatch)
			_, _ = d.DB.Pool.Exec(r.Context(), `
				UPDATE generation_tasks
				SET params_snapshot = COALESCE(params_snapshot, '{}'::jsonb) || $2::jsonb, updated_at = NOW()
				WHERE id=$1 AND workspace_id=$3
			`, taskID, string(patchRaw), claims.WorkspaceID)
		}
		shortEdge := 768
		if req.Quality == "512" {
			shortEdge = 512
		}
		loraCfg := srvor.ResolveH3LoRAConfig(loraID, loraScale)
		promptNorm := srvor.InjectRefPromptTokens(parsedMentions.CleanPrompt, 1, 1, 0)
		go executeOriginalReplicaSegmented(d, claims.WorkspaceID, claims.UserID, taskID, req.SourceVideoAssetID, req.CharacterAssetID, parsedMentions.CleanPrompt, shortEdge)
		common.OK(w, map[string]any{
			"task_id": taskID, "resumed": req.Resume && existingSegCount > 0,
			"prompt_normalized": promptNorm, "lora": loraCfg, "status": queue.StatusSegmented,
		})
	}
}

func buildReplicaSegmentPlans(explicit []replicaSegmentPlan, cuts []float64, totalDur float64, defaultPrompt string) []replicaSegmentPlan {
	if len(explicit) > 0 {
		for i := range explicit {
			if explicit[i].Index <= 0 {
				explicit[i].Index = i + 1
			}
			if explicit[i].Prompt == "" {
				explicit[i].Prompt = defaultPrompt
			}
		}
		return explicit
	}
	if totalDur <= 0 {
		totalDur = 8.0
	}
	bounds := []float64{0}
	sort.Float64s(cuts)
	for _, c := range cuts {
		if c > 0.2 && c < totalDur-0.2 {
			bounds = append(bounds, round3(c))
		}
	}
	bounds = append(bounds, round3(totalDur))
	plans := make([]replicaSegmentPlan, 0, len(bounds)-1)
	for i := 0; i < len(bounds)-1; i++ {
		if bounds[i+1] > bounds[i]+0.1 {
			plans = append(plans, replicaSegmentPlan{Index: len(plans) + 1, StartSec: bounds[i], EndSec: bounds[i+1], Prompt: defaultPrompt})
		}
	}
	return plans
}

func executeOriginalReplicaSegmented(d *common.Deps, workspaceID, userID, taskID, srcVidID, charID, basePrompt string, shortEdge int) {
	defer recoverClipOpsPanic(d, workspaceID, taskID, "原视频分段复刻", nil)
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Hour)
	defer cancel()
	d.Queue.RegisterWorkspaceCancel(workspaceID, taskID, cancel)
	defer d.Queue.UnregisterCancel(taskID)

	fail := func(msg string) {
		failTaskSafe(d, workspaceID, taskID, msg)
	}
	srcVid, err := loadAsset(ctx, d, workspaceID, srcVidID)
	if err != nil {
		fail("源视频不存在")
		return
	}
	charFile, okChar := resolveReplicaCharImage(ctx, d, workspaceID, charID)
	if !okChar || len(charFile.Data) == 0 {
		fail("替换角色参考图不存在")
		return
	}
	charFilename := firstNonEmptyStr(charFile.Filename, "character.png")
	charRaw := charFile.Data
	// 读取 portrait_crop 与 lora_id 快照并对角色参考图做真实区域裁切
	var cropMode string
	var loraCfg *srvor.LoRAConfig
	if d.DB != nil && d.DB.Pool != nil {
		var snapRaw []byte
		if d.DB.Pool.QueryRow(ctx, `SELECT params_snapshot FROM generation_tasks WHERE id=$1`, taskID).Scan(&snapRaw) == nil {
			snap := unmarshalJSONOr(snapRaw, map[string]any{})
			cropMode = strFromAny(snap["portrait_crop"])
			if lid := strFromAny(snap["lora_id"]); lid != "" {
				loraCfg = srvor.ResolveH3LoRAConfig(lid, floatFromAny(snap["lora_scale"]))
			}
		}
	}
	if cropMode != "" && cropMode != "full" {
		charRaw = cropPortraitImage(charRaw, cropMode)
	}

	type segRow struct {
		ID, Status, Prompt, OutputAssetID string
		Idx                               int
		StartSec, EndSec                  float64
	}
	rows, err := d.DB.Pool.Query(ctx, `
		SELECT id, seg_index, status, start_sec, end_sec, prompt, COALESCE(output_asset_id,'')
		FROM task_segments WHERE task_id=$1 ORDER BY seg_index ASC
	`, taskID)
	if err != nil {
		fail("加载分段计划失败")
		return
	}
	segs := make([]segRow, 0)
	for rows.Next() {
		var sr segRow
		if rows.Scan(&sr.ID, &sr.Idx, &sr.Status, &sr.StartSec, &sr.EndSec, &sr.Prompt, &sr.OutputAssetID) == nil {
			segs = append(segs, sr)
		}
	}
	rows.Close()
	if len(segs) == 0 {
		fail("任务分段计划为空")
		return
	}

	aspectRatio := "9:16"
	if srcVid.Width > srcVid.Height {
		aspectRatio = "16:9"
	}
	segPaths := make([]string, 0, len(segs))
	trimDurs := make([]float64, 0, len(segs))
	completedSegs := make([]map[string]any, 0, len(segs))
	totalKeyframesUsed, reusedCount := 0, 0
	var lastPromptNorm string
	for i, seg := range segs {
		if ctx.Err() != nil {
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				fail("原视频分段复刻执行超时（已完成分段可断点续跑）")
			}
			return
		}
		segSpan := math.Max(0.5, seg.EndSec-seg.StartSec)
		if seg.Status == "completed" && seg.OutputAssetID != "" {
			if existingAst, err := loadAsset(ctx, d, workspaceID, seg.OutputAssetID); err == nil && existingAst.AbsPath != "" {
				if _, stErr := os.Stat(existingAst.AbsPath); stErr == nil {
					reusedCount++
					segPaths = append(segPaths, existingAst.AbsPath)
					trimDurs = append(trimDurs, round3(segSpan))
					completedSegs = append(completedSegs, map[string]any{
						"seg_index": seg.Idx, "asset_id": existingAst.ID, "url": assetDownloadURL(existingAst.ID), "reused": true,
					})
					continue
				}
			}
		}

		pct := 15 + int(float64(i)/float64(len(segs))*70.0)
		_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusSegmented, pct, i+1, len(segs),
			fmt.Sprintf("执行第 %d/%d 段源视频角色替换重绘 (%.1fs-%.1fs)", i+1, len(segs), seg.StartSec, seg.EndSec), "", "", map[string]any{
				"completed_segments": completedSegs, "reused_segments_count": reusedCount,
			})
		_, _ = d.DB.Pool.Exec(ctx, `UPDATE task_segments SET status='running', updated_at=NOW() WHERE id=$1`, seg.ID)

		var segImgInputs []srvor.FilePart
		var segVidInputs []srvor.FilePart
		segImgInputs = append(segImgInputs, srvor.FilePart{Filename: charFilename, Data: charRaw})
		if segSpan >= 2.0 && segSpan <= 15.0 {
			if vp, okVp := prepareRef2VAVideoPart(ctx, d, srcVid.AbsPath, seg.StartSec, segSpan); okVp {
				segVidInputs = append(segVidInputs, *vp)
			}
		}
		if len(segVidInputs) == 0 {
			segKFs := extractSegmentReferenceFrames(ctx, d, srcVid.AbsPath, seg.StartSec, seg.EndSec)
			totalKeyframesUsed += len(segKFs)
			segImgInputs = append(segImgInputs, segKFs...)
		}

		dur := int(math.Round(segSpan))
		if dur < 4 {
			dur = 4
		}
		if dur > 15 {
			dur = 15
		}
		rawSegPrompt := strings.TrimSpace(seg.Prompt)
		if rawSegPrompt == "" {
			rawSegPrompt = strings.TrimSpace(basePrompt)
		}
		if rawSegPrompt == "" {
			rawSegPrompt = "将参考视频片段中的主角替换为参考人物，完整保留场景背景、光照氛围、构图与动作节奏。"
		}
		segPromptNorm := srvor.InjectRefPromptTokens(rawSegPrompt, len(segImgInputs), len(segVidInputs), 0)
		lastPromptNorm = segPromptNorm
		genSound := false
		h3Ctx := srvor.WithH3StatusHook(ctx, func(st string) {
			switch st {
			case "queued", "pending", "waiting", "submitted", "in_queue":
				_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusQueued, pct, i+1, len(segs), "上游视频引擎排队等待中", "", "", nil)
			case "running", "in_progress", "processing":
				_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusSegmented, pct, i+1, len(segs),
					fmt.Sprintf("执行第 %d/%d 段源视频角色替换重绘 (%.1fs-%.1fs)", i+1, len(segs), seg.StartSec, seg.EndSec), "", "", nil)
			}
		})
		res, err := d.SRVOR.GenerateH3VideoSync(h3Ctx, srvor.H3VideoRequest{
			Prompt: segPromptNorm, Task: "ref2va", Duration: dur, FPS: 24, AspectRatio: aspectRatio,
			ShortEdge: shortEdge, TurboMode: "ref2v_turbo8", GenerateSound: &genSound,
			InputImages: segImgInputs, InputVideos: segVidInputs, LoRA: loraCfg,
		})
		if err != nil {
			_, _ = d.DB.Pool.Exec(ctx, `UPDATE task_segments SET status='failed', error_message=$2, updated_at=NOW() WHERE id=$1`, seg.ID, err.Error())
			fail(fmt.Sprintf("第 %d 段重绘中断（支持断点续跑）: %v", i+1, err))
			return
		}
		segAst, err := registerAssetFromBytes(ctx, d, workspaceID, userID, "video", "gen_video",
			fmt.Sprintf("replica_%s_seg%02d.mp4", taskID, seg.Idx), "video/mp4", "", res.MP4Bytes, map[string]any{
				"task_id": taskID, "seg_index": seg.Idx, "prompt_normalized": segPromptNorm,
			})
		if err != nil {
			fail(err.Error())
			return
		}
		_, _ = d.DB.Pool.Exec(ctx, `UPDATE task_segments SET status='completed', output_asset_id=$2, error_message='', updated_at=NOW() WHERE id=$1`, seg.ID, segAst.ID)
		segPaths = append(segPaths, segAst.AbsPath)
		trimDurs = append(trimDurs, round3(segSpan))
		completedSegs = append(completedSegs, map[string]any{
			"seg_index": seg.Idx, "asset_id": segAst.ID, "url": assetDownloadURL(segAst.ID), "reused": false,
		})
	}

	// 按每段精确原片时长 trim_durations 裁切拼接全段并无缝保留原视频完整音轨
	_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 90, len(segs), len(segs), "按原片时长精准裁切拼接全段并保留原声音轨", "", "", nil)
	outRel := filepath.Join("assets", workspaceID, "gen_video", fmt.Sprintf("replica_final_%s.mp4", taskID))
	outAbs, _ := d.Storage.SafePath(outRel)
	_ = os.MkdirAll(filepath.Dir(outAbs), 0o755)
	audioPreserved := true
	concatReq := map[string]any{
		"input_paths":        segPaths,
		"output_path":        outAbs,
		"mode":               "concat",
		"trim_durations":     trimDurs,
		"replace_audio_path": srcVid.AbsPath,
	}
	if _, err := d.Media.ConcatVideo(ctx, concatReq); err != nil {
		// 若原视频无音轨导致 replace_audio_path 报错，剥离原音轨覆盖仅按精准时长拼接
		audioPreserved = false
		delete(concatReq, "replace_audio_path")
		if _, err2 := d.Media.ConcatVideo(ctx, concatReq); err2 != nil {
			fail("分段拼接失败: " + err2.Error())
			return
		}
	}
	localEngine := "minimax_h3_ref2va_segmented_video_guided"
	if totalKeyframesUsed > 0 {
		localEngine = "minimax_h3_ref2va_segmented_keyframe_guided"
	}
	finalAst, err := registerAssetAtPath(ctx, d, workspaceID, userID, "video", "gen_video", filepath.Base(outAbs), "video/mp4", "", outRel, outAbs, 0, "", map[string]any{
		"source_video_asset_id": srcVidID, "segment_count": len(segs), "reused_segments_count": reusedCount,
		"local_engine": localEngine, "source_keyframes_used": totalKeyframesUsed,
		"prompt_normalized": lastPromptNorm, "original_audio_preserved": audioPreserved, "portrait_crop": cropMode,
	})
	if err != nil {
		fail(err.Error())
		return
	}
	recordAssetLineageEdge(ctx, d, workspaceID, srcVidID, finalAst.ID, "replica_original_source", taskID, map[string]any{"segment_count": len(segs), "reused_segments": reusedCount})
	recordReplicaCharacterLineage(ctx, d, workspaceID, taskID, finalAst.ID, "replica_character_replace", charID, map[string]any{"portrait_crop": cropMode})

	outURL := assetDownloadURL(finalAst.ID)
	_ = d.Queue.UpdateProgress(context.Background(), workspaceID, taskID, queue.StatusCompleted, 100, len(segs), len(segs), "原视频复刻拼接完成", "", finalAst.ID, map[string]any{
		"output_asset_id": finalAst.ID, "output_url": outURL, "video_url": outURL,
		"segment_count": len(segs), "reused_segments_count": reusedCount, "completed_segments": completedSegs,
		"local_engine": localEngine, "prompt_normalized": lastPromptNorm,
		"source_keyframes_used": totalKeyframesUsed, "original_audio_preserved": audioPreserved,
	})
}
