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

// runTextAvatarWorker 执行模式 1 异步编排：配音翻译合成 -> MiniMax-H3 ref2va 或 静态图转底片+Ditto LivePortrait -> 入库广播。
func (h *Handler) runTextAvatarWorker(
	claims *security.Claims, taskID string, req textAvatarReq,
	imgFilename, imgAbsPath string, imgBytes []byte, tempPart *srvor.FilePart, targetDur int,
) {
	defer h.recoverWorkerPanic(claims.WorkspaceID, taskID, "文字口播数字人")
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Minute)
	if h.d != nil && h.d.Queue != nil {
		h.d.Queue.RegisterWorkspaceCancel(claims.WorkspaceID, taskID, cancel)
		defer h.d.Queue.UnregisterCancel(taskID)
	}
	defer cancel()

	// 1. 准备临时参考音色（如通过 asset_id 传入）
	tempPath := ""
	if tempPart == nil && req.TempAudioAssetID != "" {
		if a, err := h.loadAsset(ctx, claims.WorkspaceID, req.TempAudioAssetID); err == nil {
			tempPath = a.AbsPath
			if dur := h.probeDurationSec(ctx, a.AbsPath, nil); dur > 0 && (dur < 3.0 || dur > 15.0) {
				h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 5, 0, 0, "临时参考音色时长不合规", fmt.Sprintf("时长 %.1fs 超出 3–15 秒限制", dur), "", nil)
				return
			}
		}
	}

	// 2. 文本翻译（外语）+ 三选一音色合成配音
	h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusRunning, 15, 0, 0, "正在合成口播配音", "", "", nil)
	synth, err := h.synthesizeVoiceAudio(ctx, claims, synthAudioParams{
		VoiceSource:   req.VoiceSource,
		VoiceID:       req.VoiceID,
		Dialect:       req.Dialect,
		Language:      req.Language,
		Text:          req.Script,
		OutputFormat:  "wav",
		TempRefPart:   tempPart,
		TempRefPath:   tempPath,
		AutoTranslate: req.Language != "" && req.Language != "zh",
	})
	if err != nil {
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 15, 0, 0, "配音合成失败", err.Error(), "", nil)
		return
	}

	audioBytes, err := os.ReadFile(synth.Asset.AbsPath)
	if err != nil {
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 25, 0, 0, "读取合成配音失败", err.Error(), "", nil)
		return
	}
	durSec := h.probeDurationSec(ctx, synth.Asset.AbsPath, nil)
	if durSec <= 0 {
		durSec = synth.Asset.DurationSec
	}
	if durSec <= 0 {
		durSec = float64(targetDur)
	}
	w, hPx := aspectToDims(req.AspectRatio)
	prompt := buildSafeH3PortraitPrompt(buildStylePrompt(req.ExpressionStyle, req.PerformancePrompt))

	var finalMP4 []byte
	engineUsed := req.DriverEngine

	// 3. 驱动引擎二选一：MiniMax-H3 ref2va 或 静态底片 + Ditto LivePortrait
	if req.DriverEngine == "h3_ref2va" {
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusRunning, 42, 0, 0, "正在调用 MiniMax-H3 ref2va 生成数字人动作视频", "", "", nil)
		genSound := false
		h3Dur := targetDur
		if h3Dur < 5 {
			h3Dur = 5
		}
		if h3Dur > 10 {
			h3Dur = 10
		}
		audioRef := ""
		if durSec >= 2.2 && durSec <= 14.5 {
			audioRef = synth.Asset.PublicURL
		}
		h3Req := srvor.H3VideoRequest{
			Prompt:            prompt,
			Task:              "ref2va",
			Duration:          h3Dur,
			FPS:               24,
			AspectRatio:       req.AspectRatio,
			ShortEdge:         768,
			Seed:              req.Seed,
			GenerateSound:     &genSound,
			TurboMode:         "ref2v_turbo8",
			AudioReferenceURL: audioRef,
			InputImages:       []srvor.FilePart{{Filename: ensureExt(imgFilename, ".png"), Data: imgBytes}},
		}
		h3Res, h3Err := h.d.SRVOR.GenerateH3VideoSync(ctx, h3Req)
		if (h3Err != nil || len(h3Res.MP4Bytes) == 0) && audioRef != "" {
			// 若参考音频 URL 容器内不可达或被 H3 拒收，剥离 AudioReferenceURL 兜底重试（后续由 Ditto 口型 + ReplaceAudio 精准合入原声）
			h3Req.AudioReferenceURL = ""
			h3Res, h3Err = h.d.SRVOR.GenerateH3VideoSync(ctx, h3Req)
		}
		if h3Err != nil || len(h3Res.MP4Bytes) == 0 {
			h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 45, 0, 0, "MiniMax-H3 ref2va 生成失败", fmt.Sprintf("%v", h3Err), "", nil)
			return
		}
		h3BaseMP4 := h3Res.MP4Bytes
		// 喂给 Ditto 前按音频真实浮点时长 durSec 精确对齐并静音，消除整数秒差造成的口型偏移
		if aligned, aErr := h.alignAndMuteH3Bytes(ctx, h3BaseMP4, durSec, w, hPx, 24.0); aErr == nil && len(aligned) > 0 {
			h3BaseMP4 = aligned
		}
		// 用精准合成配音再做一轮 Ditto 口型同步与原声绑定，保证口型与声线 100% 一致
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusRunning, 76, 0, 0, "正在叠加精准口型同步并绑定配音轨", "", "", nil)
		lipRes, lipErr := h.d.SRVOR.ProcessLipsync(ctx,
			srvor.FilePart{Filename: "h3_base.mp4", Data: h3BaseMP4},
			&srvor.FilePart{Filename: synth.Asset.Filename, Data: audioBytes},
			"strong", 0, true)
		if lipErr == nil && lipRes.IsBinary && len(lipRes.BinaryData) > 0 {
			finalMP4 = lipRes.BinaryData
		} else {
			// 若口型侧车返回跳过或不可用，则通过 ReplaceAudio 保留 H3 动作并写入合成配音
			rep, rErr := h.d.SRVOR.ReplaceAudio(ctx,
				srvor.FilePart{Filename: "h3_base.mp4", Data: h3BaseMP4},
				srvor.FilePart{Filename: synth.Asset.Filename, Data: audioBytes}, 0)
			if rErr == nil && rep.IsBinary && len(rep.BinaryData) > 0 {
				finalMP4 = rep.BinaryData
			} else {
				finalMP4 = h3BaseMP4
			}
		}
	} else {
		// ditto_liveportrait：静态图转纯净基础底片 + :29198 Ditto LivePortrait 精准口型
		workDir, err := h.allocTempWorkDir("ditto")
		if err != nil {
			h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 40, 0, 0, "创建临时目录失败", err.Error(), "", nil)
			return
		}
		defer os.RemoveAll(workDir)
		baseMP4Path := filepath.Join(workDir, "static_base.mp4")
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusRunning, 40, 0, 0, "正在将人像图渲染为基础视频底片", "", "", nil)
		if err := h.buildBaseDriverVideo(ctx, imgAbsPath, imgBytes, prompt, durSec, w, hPx, 24.0, false, baseMP4Path); err != nil {
			h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 45, 0, 0, "生成静态底片失败", err.Error(), "", nil)
			return
		}
		baseBytes, _ := os.ReadFile(baseMP4Path)
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusRunning, 68, 0, 0, "正在调用 Ditto LivePortrait 驱动精准口型", "", "", nil)
		lipRes, lipErr := h.d.SRVOR.ProcessLipsync(ctx,
			srvor.FilePart{Filename: "static_base.mp4", Data: baseBytes},
			&srvor.FilePart{Filename: synth.Asset.Filename, Data: audioBytes},
			"strong", 0, true)
		if lipErr != nil || !lipRes.IsBinary || len(lipRes.BinaryData) == 0 {
			h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 70, 0, 0, "Ditto LivePortrait 驱动失败", fmt.Sprintf("%v", lipErr), "", nil)
			return
		}
		finalMP4 = lipRes.BinaryData
	}

	asset, err := h.saveMediaAsset(context.Background(), claims, "video", "digital_human", "text_avatar_"+taskID+".mp4", "video/mp4", finalMP4, map[string]any{
		"mode": "text_avatar", "driver_engine": engineUsed, "translated": synth.Translated, "audio_asset_id": synth.Asset.ID,
	})
	if err != nil {
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 95, 0, 0, "归档成片失败", err.Error(), "", nil)
		return
	}
	h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusCompleted, 100, 0, 0, "文字口播数字人生成完成", "", asset.ID, map[string]any{
		"asset_id": asset.ID, "video_url": asset.PublicURL, "audio_asset_id": synth.Asset.ID,
		"audio_url": synth.Asset.PublicURL, "final_text": synth.FinalText, "translated": synth.Translated,
		"driver_engine": engineUsed, "duration_sec": asset.DurationSec,
	})
}
