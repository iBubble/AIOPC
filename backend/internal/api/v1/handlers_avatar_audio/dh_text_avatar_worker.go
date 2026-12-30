package handlers_avatar_audio

import (
	"context"
	"fmt"
	"os"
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
	engineUsed := normalizeLivingAvatarEngine(req.DriverEngine)
	var elapsedMS int64
	genRes := normalizeLivingGenRes(req.Resolution, "480p")
	framing := normalizeLivingFraming(req.Framing, "", h.resolveAvatarFraming(ctx, req.AvatarID))
	detectedFraming := ""
	effectiveFraming := framing
	framingAction := ""

	// 3. 驱动引擎路由：主力默认 Wan2.2-S2V-14B（全身/半身手势+口型+可选姿态驱动）或 Ditto 6DoF 全头；可选 MiniMax-H3 ref2va。
	if engineUsed == livingEngineH3Ref2VA {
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
			audioRef = h.resolveLoopbackAudioURL(synth.Asset.PublicURL)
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
			h3Req.AudioReferenceURL = ""
			h3Res, h3Err = h.d.SRVOR.GenerateH3VideoSync(ctx, h3Req)
		}
		if h3Err != nil || len(h3Res.MP4Bytes) == 0 {
			h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 45, 0, 0, "MiniMax-H3 ref2va 生成失败", fmt.Sprintf("%v", h3Err), "", nil)
			return
		}
		h3BaseMP4 := h3Res.MP4Bytes
		if aligned, aErr := h.alignAndMuteH3Bytes(ctx, h3BaseMP4, durSec, w, hPx, 24.0); aErr == nil && len(aligned) > 0 {
			h3BaseMP4 = aligned
		}
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusRunning, 76, 0, 0, "正在叠加精准口型同步并绑定配音轨", "", "", nil)
		lipRes, lipErr := h.d.SRVOR.ProcessLipsync(ctx,
			srvor.FilePart{Filename: "h3_base.mp4", Data: h3BaseMP4},
			&srvor.FilePart{Filename: synth.Asset.Filename, Data: audioBytes},
			"strong", 0, true)
		if lipErr == nil && lipRes.IsBinary && len(lipRes.BinaryData) > 0 {
			finalMP4 = lipRes.BinaryData
		} else {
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
		// 主力活体引擎：Wan2.2-S2V-14B（全身/半身自然动作+手势+可选骨架姿态迁移）或 Ditto 6DoF Full-Head（极速全头）
		livingPrompt := buildLivingAvatarPrompt(framing, req.ExpressionStyle, req.PerformancePrompt, nil)
		posePart := h.resolveMotionTemplatePoseVideo(ctx, claims.WorkspaceID, req.MotionTemplateID)
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusRunning, 45, 0, 0, "正在调用 "+livingAvatarEngineLabel(engineUsed)+" 渲染活体数字人", "", "", nil)
		livRes, livErr := h.callLivingAvatar(ctx, livingAvatarCallParams{
			ImagePart:  srvor.FilePart{Filename: ensureExt(imgFilename, ".png"), Data: imgBytes},
			AudioPart:  srvor.FilePart{Filename: synth.Asset.Filename, Data: audioBytes},
			PoseVideo:  posePart,
			Engine:     engineUsed,
			Framing:    framing,
			Prompt:     livingPrompt,
			Resolution: genRes,
			FPS:        16,
			Seed:       req.Seed,
		})
		if livErr != nil {
			h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 65, 0, 0, "活体数字人渲染失败", livErr.Error(), "", nil)
			return
		}
		finalMP4 = livRes.MP4Bytes
		engineUsed = livRes.EffectiveEngine
		elapsedMS = livRes.ElapsedMS
		detectedFraming = livRes.DetectedFraming
		if livRes.EffectiveFraming != "" {
			effectiveFraming = livRes.EffectiveFraming
		}
		framingAction = livRes.FramingAction
	}

	engLabel := livingAvatarEngineLabel(engineUsed)
	asset, err := h.saveMediaAsset(context.Background(), claims, "video", "digital_human", "text_avatar_"+taskID+".mp4", "video/mp4", finalMP4, map[string]any{
		"mode": "text_avatar", "driver_engine": engineUsed, "engine_label": engLabel,
		"resolution": genRes, "framing": framing,
		"detected_framing": detectedFraming, "effective_framing": effectiveFraming, "framing_action": framingAction,
		"motion_template_id": req.MotionTemplateID,
		"elapsed_ms":         elapsedMS, "translated": synth.Translated, "audio_asset_id": synth.Asset.ID,
	})
	if err != nil {
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 95, 0, 0, "归档成片失败", err.Error(), "", nil)
		return
	}
	h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusCompleted, 100, 0, 0, "文字口播数字人生成完成", "", asset.ID, map[string]any{
		"asset_id": asset.ID, "video_url": asset.PublicURL, "audio_asset_id": synth.Asset.ID,
		"audio_url": synth.Asset.PublicURL, "final_text": synth.FinalText, "translated": synth.Translated,
		"driver_engine": engineUsed, "engine_label": engLabel, "resolution": genRes,
		"framing": framing, "detected_framing": detectedFraming, "effective_framing": effectiveFraming, "framing_action": framingAction,
		"motion_template_id": req.MotionTemplateID,
		"elapsed_ms":         elapsedMS, "duration_sec": asset.DurationSec,
	})
}
