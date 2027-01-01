package handlers_avatar_audio

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/ai-opc/opc-server/internal/srvor"
)

type hdFixedH3Profile struct {
	Task        string
	TurboMode   string
	Steps       int
	SamplerMode string
	FlowShift   float64
	Width       int
	Height      int
}

// resolveHDFixedH3Profile 将 4 种 sampling_mode 与辅助侧脸图真实映射至 MiniMax-H3 推理契约参数。
func resolveHDFixedH3Profile(samplingMode string, hasSideProfile bool, wDim, hDim int) hdFixedH3Profile {
	task := "fl2va"
	turbo := "fl2v_turbo4"
	if hasSideProfile {
		// 存在辅助侧脸参考图时使用 ref2va 多图参考接口（input_references: [主图, 侧脸图]），避免 fl2va 误将侧脸图当尾帧
		task = "ref2va"
		turbo = "ref2v_turbo8"
	}
	prof := hdFixedH3Profile{
		Task: task, Width: wDim, Height: hDim,
	}
	switch strings.ToLower(strings.TrimSpace(samplingMode)) {
	case "full_frame":
		// 全帧高精模式：关闭 Turbo，走完整 25 步 res_multistep 高保真推理
		prof.TurboMode = ""
		prof.Steps = 25
		prof.SamplerMode = "res_multistep"
		prof.FlowShift = 12.0
	case "full_stream":
		// 流式极速模式：启用官方 Turbo LoRA 低延迟出片
		prof.TurboMode = turbo
	case "full_offload":
		// 全卸载低显存稳态模式：启用 Turbo 并将高分辨率画布按 32px 对齐温和限幅以降低峰值显存
		prof.TurboMode = turbo
		if prof.Width > 576 && prof.Height > 576 {
			scale := 512.0 / float64(min(prof.Width, prof.Height))
			prof.Width = max(256, (int(math.Round(float64(prof.Width)*scale))/32)*32)
			prof.Height = max(256, (int(math.Round(float64(prof.Height)*scale))/32)*32)
		}
	default: // spatial_tile：空间分块精细采样（非 Turbo 20 步 euler 保留面部细节与空间一致性）
		prof.TurboMode = ""
		prof.Steps = 20
		prof.SamplerMode = "euler"
		prof.FlowShift = 9.0
	}
	return prof
}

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
		tempPath, tErr := h.resolveTempVoicePath(ctx, claims.WorkspaceID, req.VoiceSource, req.TempAudioAssetID, 3.0, 20.0)
		if tErr != nil {
			h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 12, 0, 0, "临时参考音色校验失败", tErr.Error(), "", nil)
			return
		}
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusRunning, 12, 0, 0, "正在合成高清固定镜头口播配音", "", "", nil)
		langNorm := strings.ToLower(strings.TrimSpace(req.Language))
		synth, err := h.synthesizeVoiceAudio(ctx, claims, synthAudioParams{
			VoiceSource: defaultStr(req.VoiceSource, "system"), VoiceID: req.VoiceID,
			Dialect: req.Dialect, Language: req.Language, Text: req.Script, OutputFormat: "wav",
			TempRefPath: tempPath,
			AutoTranslate: langNorm != "" && langNorm != "zh" && langNorm != "zh-cn" && langNorm != "chinese",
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

	// 主力默认模式（v1.5.0）：采用 Wan2.2-S2V-14B（或 Ditto 6DoF Full-Head）固定机位活体渲染 + 可选高清超分，彻底消除乱码字幕与静态贴嘴。
	// 仅当显式指定 driver_engine="h3_ref2va"（如多图侧脸 ref2va 实验路径）时走 MiniMax-H3 + Ditto。
	reqEngine := normalizeLivingAvatarEngine(req.DriverEngine)
	if reqEngine != livingEngineH3Ref2VA {
		hdRes, upscaleTarget := resolveLivingAvatarResolution(defaultStr(req.Resolution, "720p"))
		framing := normalizeLivingFraming(req.Framing, "upper_body", h.resolveAvatarFraming(ctx, req.AvatarID))
		posePart := h.resolveMotionTemplatePoseVideo(ctx, claims.WorkspaceID, req.MotionTemplateID)
		customHD := "locked tripod fixed studio camera framing, zero camera drift, crisp 720p facial clarity"
		if p := strings.TrimSpace(req.PerformancePrompt); p != "" {
			customHD = customHD + ", " + p
		}
		if len(sideBytes) > 0 {
			customHD += ", consistent 3D facial identity and side profile geometry"
		}
		hdPrompt := buildLivingAvatarPrompt(framing, req.ExpressionStyle, customHD, nil)
		livCtx := h.attachAvatarInferHook(ctx, claims.WorkspaceID, taskID, queue.StatusRunning, 40, 0, 0, fmt.Sprintf("正在调用 %s 渲染高清固定镜头活体数字人（%s）", livingAvatarEngineLabel(reqEngine), hdRes))
		livRes, livErr := h.callLivingAvatar(livCtx, livingAvatarCallParams{
			ImagePart:  srvor.FilePart{Filename: ensureExt(mainFn, ".png"), Data: mainBytes},
			AudioPart:  srvor.FilePart{Filename: audioAsset.Filename, Data: audioBytes},
			PoseVideo:  posePart,
			Engine:     reqEngine,
			Framing:    framing,
			Prompt:     hdPrompt,
			Resolution: hdRes,
			FPS:        16,
			Seed:       req.Seed,
		})
		if livErr != nil {
			h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 70, 0, 0, "高清固定镜头活体渲染失败", livErr.Error(), "", nil)
			return
		}
		finalBytes := livRes.MP4Bytes
		outRes := hdRes
		if upscaleTarget != "" && h.d != nil && h.d.Media != nil {
			if dir, dErr := h.allocTempWorkDir("hdfixed_up"); dErr == nil {
				rawP := filepath.Join(dir, "raw.mp4")
				upP := filepath.Join(dir, "up.mp4")
				if os.WriteFile(rawP, finalBytes, 0o600) == nil {
					if _, uErr := h.d.Media.Upscale(ctx, map[string]any{
						"input_path": rawP, "output_path": upP, "target_resolution": upscaleTarget,
					}); uErr == nil {
						if b, rErr := os.ReadFile(upP); rErr == nil && len(b) > 0 {
							finalBytes = b
							outRes = upscaleTarget
						}
					}
				}
				_ = os.RemoveAll(dir)
			}
		}
		engLabel := livingAvatarEngineLabel(livRes.EffectiveEngine)
		asset, err := h.saveMediaAsset(context.Background(), claims, "video", "digital_human", "hd_fixed_"+taskID+".mp4", "video/mp4", finalBytes, map[string]any{
			"mode": "hd_fixed", "fps": 24, "aligned_frames": alignedFrames,
			"aligned_duration_sec": alignedSec, "sampling_mode": req.SamplingMode,
			"driver_engine": livRes.EffectiveEngine, "engine": livRes.EffectiveEngine,
			"engine_label": engLabel, "resolution": outRes, "framing": framing,
			"detected_framing": livRes.DetectedFraming, "effective_framing": livRes.EffectiveFraming, "framing_action": livRes.FramingAction,
			"motion_template_id": req.MotionTemplateID, "elapsed_ms": livRes.ElapsedMS,
			"has_side_profile": len(sideBytes) > 0, "has_aux_face": len(sideBytes) > 0, "aux_face_asset_id": req.AuxFaceAssetID,
		})
		if err != nil {
			h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 94, 0, 0, "归档成片失败", err.Error(), "", nil)
			return
		}
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusCompleted, 100, 0, 0, "高清固定镜头数字人生成完成", "", asset.ID, map[string]any{
			"asset_id": asset.ID, "video_url": asset.PublicURL, "fps": 24,
			"aligned_frames": alignedFrames, "aligned_duration_sec": alignedSec, "duration_sec": asset.DurationSec,
			"sampling_mode": req.SamplingMode, "driver_engine": livRes.EffectiveEngine,
			"engine_label": engLabel, "resolution": outRes, "framing": framing,
			"detected_framing": livRes.DetectedFraming, "effective_framing": livRes.EffectiveFraming, "framing_action": livRes.FramingAction,
			"motion_template_id": req.MotionTemplateID, "elapsed_ms": livRes.ElapsedMS,
			"has_aux_face": len(sideBytes) > 0, "aux_face_asset_id": req.AuxFaceAssetID,
		})
		return
	}

	// 兼容实验路径（driver_engine="h3_ref2va"）：MiniMax-H3 构图/多视角参考推理 + 精准浮点对齐静音 + Ditto LivePortrait
	hasSide := len(sideBytes) > 0
	prof := resolveHDFixedH3Profile(req.SamplingMode, hasSide, wDim, hDim)
	genSound := false
	h3Dur := int(math.Round(alignedSec))
	if h3Dur < 4 {
		h3Dur = 4
	}
	if h3Dur > 12 {
		h3Dur = 12
	}
	var refImages []srvor.FilePart
	if hasSide {
		sideName := sideFn
		if strings.TrimSpace(sideName) == "" {
			sideName = "side_profile.png"
		}
		refImages = []srvor.FilePart{
			{Filename: ensureExt(mainFn, ".png"), Data: mainBytes},
			{Filename: "side_" + ensureExt(sideName, ".png"), Data: sideBytes},
		}
	} else {
		refImages = []srvor.FilePart{
			{Filename: ensureExt(mainFn, ".png"), Data: mainBytes},
			{Filename: "end_" + ensureExt(mainFn, ".png"), Data: mainBytes}, // 首尾同图强锁定固定构图
		}
	}
	prompt := buildSafeH3PortraitPrompt(fmt.Sprintf("Locked tripod fixed camera framing, high definition portrait, %s, %s, crisp facial details, zero camera drift",
		buildStylePrompt(req.ExpressionStyle, req.PerformancePrompt), ""))
	if hasSide {
		prompt += ", consistent 3D facial identity and jawline geometry matching both front portrait and side profile reference images"
	}

	targetAudioDur := alignedSec
	if exactDur := h.probeDurationSec(ctx, audioAsset.AbsPath, nil); exactDur > 0 {
		targetAudioDur = exactDur
	}

	var baseMP4 []byte
	h3Ctx := h.attachAvatarInferHook(ctx, claims.WorkspaceID, taskID, queue.StatusRunning, 38, 0, 0, fmt.Sprintf("正在调用 MiniMax-H3 %s 生成高清固定构图底片（%s）", prof.Task, req.SamplingMode))
	h3Res, h3Err := h.d.SRVOR.GenerateH3VideoSync(h3Ctx, srvor.H3VideoRequest{
		Prompt:            prompt,
		Task:              prof.Task,
		Duration:          h3Dur,
		FPS:               24,
		Width:             prof.Width,
		Height:            prof.Height,
		Seed:              req.Seed,
		GenerateSound:     &genSound,
		TurboMode:         prof.TurboMode,
		NumInferenceSteps: prof.Steps,
		SamplerMode:       prof.SamplerMode,
		FlowShift:         prof.FlowShift,
		InputImages:       refImages,
	})
	if h3Err == nil && len(h3Res.MP4Bytes) > 0 {
		baseMP4 = h3Res.MP4Bytes
		// 喂给 Ditto 前必须按真实音频浮点时长精确对齐并剥离杂音轨，杜绝整数秒漂移导致口型错位
		if aligned, aErr := h.alignAndMuteH3Bytes(ctx, baseMP4, targetAudioDur, wDim, hDim, 24.0); aErr == nil && len(aligned) > 0 {
			baseMP4 = aligned
		}
	} else {
		// H3 繁忙或离线时平滑降级为 media-worker 24fps 精确浮点时长静态纯净底片
		workDir, wErr := h.allocTempWorkDir("hdfix")
		if wErr != nil {
			h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 45, 0, 0, "创建临时目录失败", wErr.Error(), "", nil)
			return
		}
		defer os.RemoveAll(workDir)
		tmpBase := filepath.Join(workDir, "fixed_base.mp4")
		if bErr := h.buildBaseDriverVideo(ctx, mainAbs, mainBytes, prompt, targetAudioDur, wDim, hDim, 24.0, false, tmpBase); bErr != nil {
			h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 48, 0, 0, "生成固定镜头底片失败", bErr.Error(), "", nil)
			return
		}
		baseMP4, _ = os.ReadFile(tmpBase)
	}

	// 2. 调用 :29198 Ditto LivePortrait 强口型驱动（close_silent_mouth: true）
	lipCtx := h.attachAvatarInferHook(ctx, claims.WorkspaceID, taskID, queue.StatusRunning, 72, 0, 0, "正在调用 Ditto LivePortrait 强口型同步")
	lipRes, err := h.d.SRVOR.ProcessLipsync(lipCtx,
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

	engineName := fmt.Sprintf("minimax_h3_%s+ditto_liveportrait", prof.Task)
	asset, err := h.saveMediaAsset(context.Background(), claims, "video", "digital_human", "hd_fixed_"+taskID+".mp4", "video/mp4", lipRes.BinaryData, map[string]any{
		"mode": "hd_fixed", "fps": 24, "aligned_frames": alignedFrames,
		"aligned_duration_sec": alignedSec, "sampling_mode": req.SamplingMode,
		"h3_task": prof.Task, "h3_turbo_mode": prof.TurboMode, "h3_steps": prof.Steps,
		"h3_sampler_mode": prof.SamplerMode, "ref_image_count": len(refImages),
		"has_side_profile": hasSide, "engine": engineName,
	})
	if err != nil {
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 94, 0, 0, "归档成片失败", err.Error(), "", nil)
		return
	}
	h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusCompleted, 100, 0, 0, "高清固定镜头数字人生成完成", "", asset.ID, map[string]any{
		"asset_id": asset.ID, "video_url": asset.PublicURL, "fps": 24,
		"aligned_frames": alignedFrames, "aligned_duration_sec": alignedSec, "duration_sec": asset.DurationSec,
		"sampling_mode": req.SamplingMode, "h3_task": prof.Task, "has_side_profile": hasSide,
		"ref_image_count": len(refImages),
	})
}
