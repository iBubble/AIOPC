package handlers_clip_ops

import (
	"context"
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
			TaskID             string               `json:"task_id"`
			AnalysisID         string               `json:"analysis_id"`
			ResumeFromTaskID   string               `json:"resume_from_task_id"` // 兼容前端断点续跑字段
			Resume             bool                 `json:"resume"`
			SourceVideoAssetID string               `json:"source_video_asset_id"`
			SourceAssetID      string               `json:"source_asset_id"` // 兼容视频复刻前端字段
			CharacterAssetID   string               `json:"character_asset_id"`
			PortraitAssetID    string               `json:"portrait_asset_id"` // 兼容视频复刻前端字段
			Prompt             string               `json:"prompt"`
			SelectedCuts       []float64            `json:"selected_cuts"`
			CutPoints          []struct {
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
		if strings.TrimSpace(req.SourceVideoAssetID) == "" {
			req.SourceVideoAssetID = strings.TrimSpace(req.SourceAssetID)
		}
		if strings.TrimSpace(req.CharacterAssetID) == "" {
			req.CharacterAssetID = strings.TrimSpace(req.PortraitAssetID)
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

		if taskID == "" {
			t, err := d.Queue.Create(r.Context(), &queue.Task{
				WorkspaceID: claims.WorkspaceID, UserID: claims.UserID,
				Module: "replica", SubMode: "original_replace", Engine: "srvor_local",
				Title: "原视频角色替换复刻: " + srcVid.Filename, Stage: "初始化分段重绘计划",
				ParamsSnapshot: map[string]any{
					"source_video_asset_id": req.SourceVideoAssetID, "character_asset_id": req.CharacterAssetID, "prompt": req.Prompt,
				},
			})
			if err != nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
				return
			}
			taskID = t.ID
		}

		// 若非续跑或尚无 task_segments，则依据人工复核后的切点写入持久化分段计划
		var existingSegCount int
		_ = d.DB.Pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM task_segments WHERE task_id=$1`, taskID).Scan(&existingSegCount)
		if existingSegCount == 0 || !req.Resume {
			plans := buildReplicaSegmentPlans(req.Segments, req.SelectedCuts, srcVid.DurationSec, req.Prompt)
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
		}

		shortEdge := 768
		if req.Quality == "512" {
			shortEdge = 512
		}
		go executeOriginalReplicaSegmented(d, claims.WorkspaceID, claims.UserID, taskID, req.SourceVideoAssetID, req.CharacterAssetID, req.Prompt, shortEdge)
		common.OK(w, map[string]any{"task_id": taskID, "resumed": req.Resume && existingSegCount > 0, "status": queue.StatusSegmented})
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
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Minute)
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
	charAst, err := loadAsset(ctx, d, workspaceID, charID)
	if err != nil || charAst.AbsPath == "" {
		fail("替换角色参考图不存在")
		return
	}
	charRaw, err := os.ReadFile(charAst.AbsPath)
	if err != nil {
		fail("读取角色图失败: " + err.Error())
		return
	}
	// 读取 portrait_crop 快照并对角色参考图做真实区域裁切
	var cropMode string
	if d.DB != nil && d.DB.Pool != nil {
		var snapRaw []byte
		if d.DB.Pool.QueryRow(ctx, `SELECT params_snapshot FROM generation_tasks WHERE id=$1`, taskID).Scan(&snapRaw) == nil {
			snap := unmarshalJSONOr(snapRaw, map[string]any{})
			cropMode = strFromAny(snap["portrait_crop"])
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
	totalKeyframesUsed := 0
	for i, seg := range segs {
		if ctx.Err() != nil {
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				fail("原视频分段复刻执行超时（已完成分段可断点续跑）")
			}
			return
		}
		segSpan := math.Max(0.5, seg.EndSec-seg.StartSec)
		// 断点续跑核心：已完成且产物存在的分段直接跳过复用！
		if seg.Status == "completed" && seg.OutputAssetID != "" {
			if existingAst, err := loadAsset(ctx, d, workspaceID, seg.OutputAssetID); err == nil && existingAst.AbsPath != "" {
				if _, stErr := os.Stat(existingAst.AbsPath); stErr == nil {
					segPaths = append(segPaths, existingAst.AbsPath)
					trimDurs = append(trimDurs, round3(segSpan))
					continue
				}
			}
		}

		pct := 15 + int(float64(i)/float64(len(segs))*70.0)
		_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusSegmented, pct, i+1, len(segs),
			fmt.Sprintf("抽取第 %d/%d 段源视频关键帧并执行角色替换重绘 (%.1fs-%.1fs)", i+1, len(segs), seg.StartSec, seg.EndSec), "", "", nil)
		_, _ = d.DB.Pool.Exec(ctx, `UPDATE task_segments SET status='running', updated_at=NOW() WHERE id=$1`, seg.ID)

		// 从源视频对应区间 [seg.StartSec, seg.EndSec] 抽取首尾关键帧与角色图联合驱动，绝不只传单张静态角色图盲生
		segKFs := extractSegmentReferenceFrames(ctx, d, srcVid.AbsPath, seg.StartSec, seg.EndSec)
		totalKeyframesUsed += len(segKFs)
		segInputs := make([]srvor.FilePart, 0, 1+len(segKFs))
		segInputs = append(segInputs, srvor.FilePart{Filename: charAst.Filename, Data: charRaw})
		segInputs = append(segInputs, segKFs...)

		dur := int(math.Round(segSpan))
		if dur < 4 {
			dur = 4
		}
		if dur > 10 {
			dur = 10
		}
		segPrompt := strings.TrimSpace(seg.Prompt)
		if segPrompt == "" {
			segPrompt = strings.TrimSpace(basePrompt)
		}
		if segPrompt == "" {
			segPrompt = "将后续源视频参考帧中的主角无缝替换为首张参考人物，完整保留源视频场景背景、光照氛围、构图与动作节奏。"
		}
		genSound := false
		res, err := d.SRVOR.GenerateH3VideoSync(ctx, srvor.H3VideoRequest{
			Prompt: segPrompt, Task: "ref2va", Duration: dur, FPS: 24, AspectRatio: aspectRatio,
			ShortEdge: shortEdge, TurboMode: "ref2v_turbo8", GenerateSound: &genSound,
			InputImages: segInputs,
		})
		if err != nil {
			_, _ = d.DB.Pool.Exec(ctx, `UPDATE task_segments SET status='failed', error_message=$2, updated_at=NOW() WHERE id=$1`, seg.ID, err.Error())
			fail(fmt.Sprintf("第 %d 段重绘中断（支持断点续跑）: %v", i+1, err))
			return
		}
		segAst, err := registerAssetFromBytes(ctx, d, workspaceID, userID, "video", "gen_video",
			fmt.Sprintf("replica_%s_seg%02d.mp4", taskID, seg.Idx), "video/mp4", "", res.MP4Bytes, map[string]any{
				"task_id": taskID, "seg_index": seg.Idx, "keyframes_used": len(segKFs),
			})
		if err != nil {
			fail(err.Error())
			return
		}
		_, _ = d.DB.Pool.Exec(ctx, `UPDATE task_segments SET status='completed', output_asset_id=$2, error_message='', updated_at=NOW() WHERE id=$1`, seg.ID, segAst.ID)
		segPaths = append(segPaths, segAst.AbsPath)
		trimDurs = append(trimDurs, round3(segSpan))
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
	localEngine := "minimax_h3_ref2va_segmented_keyframe_guided"
	finalAst, err := registerAssetAtPath(ctx, d, workspaceID, userID, "video", "gen_video", filepath.Base(outAbs), "video/mp4", "", outRel, outAbs, 0, "", map[string]any{
		"source_video_asset_id": srcVidID, "segment_count": len(segs),
		"local_engine": localEngine, "source_keyframes_used": totalKeyframesUsed,
		"original_audio_preserved": audioPreserved, "portrait_crop": cropMode,
	})
	if err != nil {
		fail(err.Error())
		return
	}
	outURL := assetDownloadURL(finalAst.ID)
	_ = d.Queue.UpdateProgress(context.Background(), workspaceID, taskID, queue.StatusCompleted, 100, len(segs), len(segs), "原视频复刻拼接完成", "", finalAst.ID, map[string]any{
		"output_asset_id": finalAst.ID, "output_url": outURL, "video_url": outURL,
		"segment_count": len(segs), "local_engine": localEngine,
		"source_keyframes_used": totalKeyframesUsed, "original_audio_preserved": audioPreserved,
	})
}
