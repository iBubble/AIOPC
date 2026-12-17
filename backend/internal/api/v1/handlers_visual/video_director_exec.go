package handlers_visual

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/google/uuid"
)

func executeDirectorPipeline(
	ctx context.Context, d *common.Deps, wsID, userID, taskID, wfID, turboMode string,
	steps, defaultShortEdge int, cp directorCommonParams, segs []directorSegmentInput,
) (*savedAsset, error) {
	// 解析公共参数区的提示词 @ 引用与公共参考图
	commonClean, _, commonMentionParts := resolvePromptMentions(ctx, d, wsID, cp.CommonPrompt)
	commonImgParts := make([]srvor.FilePart, 0, len(cp.ImageAssetIDs)+len(commonMentionParts))
	for _, aid := range cp.ImageAssetIDs {
		if fp, _, err := loadAssetFilePart(ctx, d, wsID, aid); err == nil {
			commonImgParts = append(commonImgParts, fp)
		}
	}
	commonImgParts = append(commonImgParts, commonMentionParts...)

	fps := cp.FPS
	if fps <= 0 {
		fps = 24
	}
	shortEdge := cp.ShortEdge
	if shortEdge <= 0 {
		shortEdge = defaultShortEdge
	}
	genSound := strings.ToLower(cp.SoundMode) != "mute"
	clipPaths := make([]string, 0, len(segs))
	var firstSegAsset *savedAsset
	var prevLastFrame *srvor.FilePart
	cursorSec := 0.0

	for i, seg := range segs {
		segID := "seg_" + uuid.NewString()[:10]
		segClean, _, segMentionParts := resolvePromptMentions(ctx, d, wsID, seg.Prompt)
		mergedPrompt := strings.TrimSpace(strings.Join([]string{commonClean, segClean}, " "))
		if cp.FaceRefine {
			mergedPrompt += ", crisp facial micro-details, natural skin texture"
		}
		if mergedPrompt == "" {
			mergedPrompt = "cinematic smooth shot"
		}
		upsertTaskSegment(ctx, d, segID, taskID, i+1, queue.StatusRunning, cursorSec, cursorSec+float64(seg.DurationSec), mergedPrompt, "", "")
		updateTaskProgress(ctx, d, wsID, taskID, queue.StatusSegmented, 10+(i*75)/len(segs), i+1, len(segs),
			fmt.Sprintf("导演台渲染第 %d/%d 段 (%s)", i+1, len(segs), wfID), "", "", nil)

		segParts := make([]srvor.FilePart, 0, 4)
		if seg.ChainLastFrame && prevLastFrame != nil {
			segParts = append(segParts, *prevLastFrame)
		}
		for _, aid := range seg.ReferenceAssetIDs {
			if fp, _, err := loadAssetFilePart(ctx, d, wsID, aid); err == nil {
				segParts = append(segParts, fp)
			}
		}
		segParts = append(segParts, segMentionParts...)
		if len(segParts) == 0 && len(commonImgParts) > 0 && seg.Mode != "t2v" {
			segParts = append(segParts, commonImgParts...)
		}

		h3Task := allowedDirectorModes[seg.Mode]
		if h3Task != "t2va" && len(segParts) == 0 {
			h3Task = "t2va"
		}
		segTurbo := turboMode
		segSteps := steps
		if h3Task == "fl2va" && segTurbo == "ref2v_turbo8" {
			segTurbo = "fl2v_turbo4"
			segSteps = 5
		}
		if h3Task == "t2va" {
			segTurbo = ""
			if segSteps <= 9 {
				segSteps = 25
			}
		}

		var loraCfg *srvor.LoRAConfig
		if seg.LoRAID != "" && segTurbo == "" {
			loraCfg, _, _ = resolveLoRAConfig(d, seg.LoRAID, "video", nil)
		} else if cp.FaceRefine && segTurbo == "" {
			loraCfg, _, _ = resolveLoRAConfig(d, "h3-realism-slider", "video", nil)
		}

		h3Res, err := d.SRVOR.GenerateH3VideoSync(ctx, srvor.H3VideoRequest{
			Prompt:            mergedPrompt,
			Task:              h3Task,
			Duration:          seg.DurationSec,
			FPS:               fps,
			AspectRatio:       cp.AspectRatio,
			ShortEdge:         shortEdge,
			NumInferenceSteps: segSteps,
			SamplerMode:       map[bool]string{true: "euler", false: "res_multistep"}[cp.SelfLift],
			Seed:              seg.Seed,
			NegativePrompt:    cp.NegativePrompt,
			GenerateSound:     &genSound,
			InputImages:       segParts,
			TurboMode:         segTurbo,
			LoRA:              loraCfg,
		})
		if err != nil {
			upsertTaskSegment(ctx, d, segID, taskID, i+1, queue.StatusFailed, cursorSec, cursorSec+float64(seg.DurationSec), mergedPrompt, "", err.Error())
			return nil, fmt.Errorf("第 %d 段视频生成失败: %w", i+1, err)
		}

		segAsset, err := saveAndRegisterAsset(ctx, d, wsID, userID, "video", "director_seg",
			fmt.Sprintf("dir_%s_seg%02d.mp4", taskID[len(taskID)-6:], i+1), "video/mp4", taskID, "segment", h3Res.MP4Bytes, nil)
		if err != nil {
			return nil, err
		}
		upsertTaskSegment(ctx, d, segID, taskID, i+1, queue.StatusCompleted, cursorSec, cursorSec+float64(seg.DurationSec), mergedPrompt, segAsset.ID, "")
		if firstSegAsset == nil {
			firstSegAsset = segAsset
		}
		clipPaths = append(clipPaths, segAsset.AbsPath)
		cursorSec += float64(seg.DurationSec)

		// 提取本段尾帧 PNG 供下一段无缝衔接
		if i+1 < len(segs) && d.SRVOR != nil {
			if lf, lfErr := d.SRVOR.ExtractLastFrame(ctx, srvor.FilePart{Filename: segAsset.Filename, Data: h3Res.MP4Bytes}); lfErr == nil && lf.IsBinary && len(lf.BinaryData) > 0 {
				cpPart := srvor.FilePart{Filename: fmt.Sprintf("lastframe_%02d.png", i+1), Data: lf.BinaryData}
				prevLastFrame = &cpPart
			}
		}
	}

	if len(clipPaths) == 1 && firstSegAsset != nil {
		updateTaskProgress(ctx, d, wsID, taskID, queue.StatusCompleted, 100, 1, 1, "导演台单段渲染完成", "", firstSegAsset.ID, map[string]any{"asset": firstSegAsset})
		return firstSegAsset, nil
	}

	updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 92, len(segs), len(segs), "正在无缝拼接全部导演分段", "", "", nil)
	outRel := filepath.Join("assets", sanitizeForRel(wsID), "gen_video", fmt.Sprintf("director_%s.mp4", taskID))
	outAbs, err := d.Storage.SafePath(outRel)
	if err != nil {
		return nil, err
	}
	concatReq := map[string]any{"input_paths": clipPaths, "output_path": outAbs, "mode": "concat", "target_fps": float64(fps)}
	if strings.ToLower(cp.SoundMode) == "original" && len(cp.AudioAssetIDs) > 0 {
		if aAbs, _, _, aErr := resolveAssetRecord(ctx, d, wsID, cp.AudioAssetIDs[0]); aErr == nil {
			concatReq["replace_audio_path"] = aAbs
		}
	}
	if _, err := d.Media.ConcatVideo(ctx, concatReq); err != nil {
		return nil, fmt.Errorf("导演台多段拼接失败: %w", err)
	}
	finalAsset, err := registerExistingFileAsset(ctx, d, wsID, userID, "video", "gen_video", filepath.Base(outAbs), "video/mp4", taskID, "director", outRel, outAbs, 0, "", map[string]any{
		"task_id": taskID, "workflow_id": wfID, "segments_count": len(segs),
	})
	if err != nil {
		return nil, err
	}
	updateTaskProgress(ctx, d, wsID, taskID, queue.StatusCompleted, 100, len(segs), len(segs), "导演台多段成片完成", "", finalAsset.ID, map[string]any{"asset": finalAsset})
	return finalAsset, nil
}

func upsertTaskSegment(ctx context.Context, d *common.Deps, segID, taskID string, segIdx int, status string, startSec, endSec float64, prompt, outAssetID, errMsg string) {
	if !hasDB(d) {
		return
	}
	_, _ = d.DB.Pool.Exec(ctx, `
		INSERT INTO task_segments(id, task_id, seg_index, status, start_sec, end_sec, prompt, output_asset_id, error_message)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (task_id, seg_index) DO UPDATE
		SET status=EXCLUDED.status, output_asset_id=COALESCE(EXCLUDED.output_asset_id, task_segments.output_asset_id),
		    error_message=EXCLUDED.error_message, updated_at=NOW()
	`, segID, taskID, segIdx, status, startSec, endSec, prompt, nullableStr(outAssetID), errMsg)
}

func saveDirectorPackRecord(ctx context.Context, d *common.Deps, wsID, userID, wfID string, req directorSubmitReq, active []directorSegmentInput) string {
	packID := "dpk_" + uuid.NewString()[:12]
	if !hasDB(d) {
		return packID
	}
	cpJSON, _ := json.Marshal(req.CommonParams)
	segJSON, _ := json.Marshal(active)
	refsJSON, _ := json.Marshal(append(append([]string{}, req.CommonParams.ImageAssetIDs...), req.CommonParams.VideoAssetIDs...))
	_, _ = d.DB.Pool.Exec(ctx, `
		INSERT INTO director_packs(id, workspace_id, user_id, name, description, workflow_id, common_params, segments, asset_refs)
		VALUES($1,$2,$3,$4,$5,$6,$7::jsonb,$8::jsonb,$9::jsonb)
	`, packID, wsID, userID, strings.TrimSpace(req.PackName), req.PackDesc, wfID, string(cpJSON), string(segJSON), string(refsJSON))
	return packID
}
