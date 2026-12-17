package handlers_avatar_audio

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"time"

	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/ai-opc/opc-server/internal/srvor"
)

// runHDFixedWorker 执行模式 5 异步管线：MiniMax-H3 fl2va 固定首尾帧构图约束 + Ditto LivePortrait 强口型驱动。
func (h *Handler) runHDFixedWorker(
	claims *security.Claims, taskID string, req hdFixedReq,
	mainFn, mainAbs string, mainBytes []byte, sideFn string, sideBytes []byte,
	audioAsset *assetInfo, alignedFrames int, alignedSec float64, wDim, hDim int,
) {
	defer h.recoverWorkerPanic(claims.WorkspaceID, taskID, "高清固定镜头数字人")
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Minute)
	if h.d != nil && h.d.Queue != nil {
		h.d.Queue.RegisterWorkspaceCancel(claims.WorkspaceID, taskID, cancel)
		defer h.d.Queue.UnregisterCancel(taskID)
	}
	defer cancel()

	// 若输入为台词，先合成 3-12s 音频并重算 24fps 对齐
	if audioAsset == nil {
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusRunning, 12, 0, 0, "正在合成高清固定镜头口播配音", "", "", nil)
		synth, err := h.synthesizeVoiceAudio(ctx, claims, synthAudioParams{
			VoiceSource: defaultStr(req.VoiceSource, "system"), VoiceID: req.VoiceID,
			Dialect: req.Dialect, Text: req.Script, OutputFormat: "wav",
		})
		if err != nil {
			h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 15, 0, 0, "配音合成失败", err.Error(), "", nil)
			return
		}
		audioAsset = synth.Asset
		if d := h.probeDurationSec(ctx, audioAsset.AbsPath, nil); d > 0 {
			if d < 3.0 || d > 12.05 {
				h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 18, 0, 0, "合成音频时长不合规", fmt.Sprintf("合成音频 %.1fs 超出 3–12 秒范围", d), "", nil)
				return
			}
			alignedFrames, alignedSec = alignFrames24FPS(d)
		}
	}

	audioBytes, err := os.ReadFile(audioAsset.AbsPath)
	if err != nil {
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 20, 0, 0, "读取口播音频失败", err.Error(), "", nil)
		return
	}

	// 1. MiniMax-H3 fl2va 固定首尾帧构图约束（若传主图则以主图锁定首尾帧构图，传侧脸图时融合辅助视角约束）
	h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusRunning, 35, 0, 0, "正在调用 MiniMax-H3 fl2va 生成高清固定构图底片", "", "", nil)
	genSound := false
	h3Dur := int(math.Round(alignedSec))
	if h3Dur < 3 {
		h3Dur = 3
	}
	if h3Dur > 12 {
		h3Dur = 12
	}
	refImages := []srvor.FilePart{
		{Filename: ensureExt(mainFn, ".png"), Data: mainBytes},
		{Filename: "end_" + ensureExt(mainFn, ".png"), Data: mainBytes}, // 首尾同图强锁定固定构图
	}
	prompt := fmt.Sprintf("Locked tripod fixed camera framing, high definition portrait presenter, %s, sampling=%s, crisp facial details, zero camera drift",
		buildStylePrompt(req.ExpressionStyle, ""), req.SamplingMode)
	if len(sideBytes) > 0 && sideFn != "" {
		prompt += ", consistent 3D facial geometry aligned with side profile reference"
	}

	var baseMP4 []byte
	h3Res, h3Err := h.d.SRVOR.GenerateH3VideoSync(ctx, srvor.H3VideoRequest{
		Prompt:        prompt,
		Task:          "fl2va",
		Duration:      h3Dur,
		FPS:           24,
		Width:         wDim,
		Height:        hDim,
		Seed:          req.Seed,
		GenerateSound: &genSound,
		TurboMode:     "fl2v_turbo4",
		InputImages:   refImages,
	})
	if h3Err == nil && len(h3Res.MP4Bytes) > 0 {
		baseMP4 = h3Res.MP4Bytes
	} else {
		// H3 繁忙或离线时平滑降级为 media-worker 24fps 静态固定底片
		workDir, wErr := h.allocTempWorkDir("hdfix")
		if wErr != nil {
			h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 45, 0, 0, "创建临时目录失败", wErr.Error(), "", nil)
			return
		}
		defer os.RemoveAll(workDir)
		tmpBase := filepath.Join(workDir, "fixed_base.mp4")
		if bErr := h.buildBaseDriverVideo(ctx, mainAbs, mainBytes, prompt, alignedSec, wDim, hDim, 24.0, true, tmpBase); bErr != nil {
			h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 48, 0, 0, "生成固定镜头底片失败", bErr.Error(), "", nil)
			return
		}
		baseMP4, _ = os.ReadFile(tmpBase)
	}

	// 2. 调用 :29198 Ditto LivePortrait 强口型驱动（close_silent_mouth: true）
	h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusRunning, 72, 0, 0, "正在调用 Ditto LivePortrait 强口型同步", "", "", nil)
	lipRes, err := h.d.SRVOR.ProcessLipsync(ctx,
		srvor.FilePart{Filename: "hd_fixed_base.mp4", Data: baseMP4},
		&srvor.FilePart{Filename: audioAsset.Filename, Data: audioBytes},
		"strong", 0, true)
	if err != nil || !lipRes.IsBinary || len(lipRes.BinaryData) == 0 {
		msg := "Ditto LivePortrait 口型驱动失败"
		if err != nil {
			msg += ": " + err.Error()
		}
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 75, 0, 0, "强口型驱动失败", msg, "", nil)
		return
	}

	asset, err := h.saveMediaAsset(context.Background(), claims, "video", "digital_human", "hd_fixed_"+taskID+".mp4", "video/mp4", lipRes.BinaryData, map[string]any{
		"mode": "hd_fixed", "fps": 24, "aligned_frames": alignedFrames,
		"aligned_duration_sec": alignedSec, "sampling_mode": req.SamplingMode,
		"has_side_profile": len(sideBytes) > 0, "engine": "minimax_h3_fl2va+ditto_liveportrait",
	})
	if err != nil {
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 94, 0, 0, "归档成片失败", err.Error(), "", nil)
		return
	}
	h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusCompleted, 100, 0, 0, "高清固定镜头数字人生成完成", "", asset.ID, map[string]any{
		"asset_id": asset.ID, "video_url": asset.PublicURL, "fps": 24,
		"aligned_frames": alignedFrames, "aligned_duration_sec": alignedSec, "duration_sec": asset.DurationSec,
	})
}
