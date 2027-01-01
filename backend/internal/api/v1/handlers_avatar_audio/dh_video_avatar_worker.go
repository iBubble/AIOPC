package handlers_avatar_audio

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/ai-opc/opc-server/internal/srvor"
)

// runVideoAvatarWorker 执行模式 3 异步任务：video_motion 直调 :29198 对口型，或 first_frame_segmented 抽首帧复用分段管线。
func (h *Handler) runVideoAvatarWorker(claims *security.Claims, taskID string, req videoAvatarReq, videoAsset, audioAsset *assetInfo) {
	h.runVideoAvatarWorkerWithResume(claims, taskID, req, videoAsset, audioAsset, false)
}

func (h *Handler) runVideoAvatarWorkerWithResume(claims *security.Claims, taskID string, req videoAvatarReq, videoAsset, audioAsset *assetInfo, resume bool) {
	defer h.recoverWorkerPanic(claims.WorkspaceID, taskID, "视频人物口播数字人")
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Minute)
	if h.d != nil && h.d.Queue != nil {
		h.d.Queue.RegisterWorkspaceCancel(claims.WorkspaceID, taskID, cancel)
		defer h.d.Queue.UnregisterCancel(taskID)
	}
	defer cancel()

	// 若未提供音频而提供文字，先调用本地 TTS 合成配音
	if audioAsset == nil {
		tempPath, tErr := h.resolveTempVoicePath(ctx, claims.WorkspaceID, req.VoiceSource, req.TempAudioAssetID, 3.0, 20.0)
		if tErr != nil {
			h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 15, 0, 0, "临时参考音色校验失败", tErr.Error(), "", nil)
			return
		}
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusRunning, 15, 0, 0, "正在合成视频口播配音", "", "", nil)
		synth, err := h.synthesizeVoiceAudio(ctx, claims, synthAudioParams{
			VoiceSource: defaultStr(req.VoiceSource, "system"), VoiceID: req.VoiceID,
			Dialect: req.Dialect, Language: req.Language, Text: req.Script, OutputFormat: "wav",
			TempRefPath: tempPath,
		})
		if err != nil {
			h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 15, 0, 0, "合成配音失败", err.Error(), "", nil)
			return
		}
		audioAsset = synth.Asset
	}

	if req.DriveMode == "video_motion" {
		aDur := h.probeDurationSec(ctx, audioAsset.AbsPath, nil)
		vDur := h.probeDurationSec(ctx, videoAsset.AbsPath, nil)
		if aDur > 5.05 {
			h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 20, 0, 0, "配音时长超限", fmt.Sprintf("合成配音 %.1fs 超过 5 秒上限", aDur), "", nil)
			return
		}
		if vDur > 0 && aDur > 0 && vDur+0.05 < aDur {
			h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 20, 0, 0, "原视频时长不足", fmt.Sprintf("原视频 %.1fs 短于音频 %.1fs", vDur, aDur), "", nil)
			return
		}
		vBytes, err := os.ReadFile(videoAsset.AbsPath)
		if err != nil {
			h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 45, 0, 0, "读取原视频失败", err.Error(), "", nil)
			return
		}
		aBytes, err := os.ReadFile(audioAsset.AbsPath)
		if err != nil {
			h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 45, 0, 0, "读取配音失败", err.Error(), "", nil)
			return
		}
		lipCtx := h.attachAvatarInferHook(ctx, claims.WorkspaceID, taskID, queue.StatusRunning, 45, 0, 0, "正在直调 Lipsync NPU 对齐原视频人物口型")
		lipRes, err := h.d.SRVOR.ProcessLipsync(lipCtx,
			srvor.FilePart{Filename: videoAsset.Filename, Data: vBytes},
			&srvor.FilePart{Filename: audioAsset.Filename, Data: aBytes},
			req.LipsyncMode, 0, true)
		if err != nil || !lipRes.IsBinary || len(lipRes.BinaryData) == 0 {
			errMsg := "Lipsync NPU 未返回有效视频流"
			if err != nil {
				errMsg = err.Error()
			} else if lipRes != nil && lipRes.JSONPayload != nil {
				errMsg = fmt.Sprintf("口型跳过: %v", lipRes.JSONPayload)
			}
			h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 60, 0, 0, "原视频口型驱动失败", errMsg, "", nil)
			return
		}
		asset, err := h.saveMediaAsset(context.Background(), claims, "video", "digital_human", "video_avatar_"+taskID+".mp4", "video/mp4", lipRes.BinaryData, map[string]any{
			"drive_mode": "video_motion", "lipsync_mode": req.LipsyncMode, "source_video_id": videoAsset.ID,
		})
		if err != nil {
			h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 92, 0, 0, "保存成片失败", err.Error(), "", nil)
			return
		}
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusCompleted, 100, 0, 0, "视频人物口播生成完成", "", asset.ID, map[string]any{
			"asset_id": asset.ID, "video_url": asset.PublicURL, "drive_mode": "video_motion", "duration_sec": asset.DurationSec,
		})
		return
	}

	// first_frame_segmented：通过 media-worker 抽取清晰首帧后复用模式 2 长音频分段管线
	workDir, err := h.allocTempWorkDir("vff")
	if err != nil {
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 20, 0, 0, "创建临时目录失败", err.Error(), "", nil)
		return
	}
	defer os.RemoveAll(workDir)
	h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusRunning, 22, 0, 0, "正在抽取视频清晰首帧", "", "", nil)
	firstFramePath := filepath.Join(workDir, "first_frame.png")
	// 优先通过 Thumbnail(time_sec=0.0) 抽取真正第 0 秒首帧，若侧车未落盘则回退 ExtractFrames
	_, thumbErr := h.d.Media.Thumbnail(ctx, videoAsset.AbsPath, firstFramePath, 0.0, 1280)
	if st, sErr := os.Stat(firstFramePath); thumbErr != nil || sErr != nil || st.Size() == 0 {
		frameRes, err := h.d.Media.ExtractFrames(ctx, map[string]any{
			"input_path": videoAsset.AbsPath, "output_dir": filepath.Join(workDir, "first_frame"),
			"mode": "uniform", "max_frames": 1, "image_format": "png",
		})
		if err != nil {
			h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 25, 0, 0, "抽取视频首帧失败", err.Error(), "", nil)
			return
		}
		firstFramePath = extractFirstFramePath(frameRes)
	}
	frameBytes, err := os.ReadFile(firstFramePath)
	if err != nil {
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 25, 0, 0, "读取首帧图像失败", err.Error(), "", nil)
		return
	}

	asset, segTotal, err := h.runLongAudioPipeline(ctx, claims, taskID, longAudioPipelineOpts{
		ImagePath: firstFramePath, ImageBytes: frameBytes, AudioPath: audioAsset.AbsPath,
		SegmentSec: 7.0, PerformanceStyle: req.PerformanceStyle, PerformancePrompt: req.PerformancePrompt,
		FixedCamera: false, LipsyncMode: req.LipsyncMode, FPS: 24.0,
		EngineLabel: "video_first_frame_segmented", UseLegacyLipsync: true, Resume: resume,
	})
	if err != nil {
		if h.d != nil && h.d.Queue != nil && h.d.Queue.IsShuttingDown() {
			return
		}
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 50, 0, segTotal, "首帧分段口播失败", err.Error(), "", nil)
		return
	}
	h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusCompleted, 100, segTotal, segTotal, "首帧分段口播生成完成", "", asset.ID, map[string]any{
		"asset_id": asset.ID, "video_url": asset.PublicURL, "drive_mode": "first_frame_segmented", "seg_total": segTotal,
	})
}

func extractFirstFramePath(frameRes map[string]any) string {
	frames, ok := frameRes["frames"].([]any)
	if !ok || len(frames) == 0 {
		return ""
	}
	if m, ok := frames[0].(map[string]any); ok {
		return toString(m["path"])
	}
	return ""
}
