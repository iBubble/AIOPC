package handlers_avatar_audio

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/ai-opc/opc-server/internal/srvor"
)

const (
	livingEngineEchoMimicV3   = "echomimic_v3"
	livingEngineDittoFullHead = "ditto_fullhead"
	livingEngineH3Ref2VA      = "h3_ref2va"
)

// normalizeLivingAvatarEngine 统一将前端与历史快照中的引擎名映射至 v1.4.0 活体双引擎体系：
// 默认主力旗舰 "echomimic_v3"；旧值 "ditto_liveportrait" / "ditto" 自动升级至 "ditto_fullhead"（6DoF 全头驱动）。
func normalizeLivingAvatarEngine(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "echomimic_v3", "echomimic", "living", "auto":
		return livingEngineEchoMimicV3
	case "ditto_fullhead", "ditto_liveportrait", "ditto", "fullhead":
		return livingEngineDittoFullHead
	case "h3_ref2va", "h3":
		return livingEngineH3Ref2VA
	default:
		return livingEngineEchoMimicV3
	}
}

func isAcceptedTextAvatarEngine(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "echomimic_v3", "echomimic", "ditto_fullhead", "ditto_liveportrait", "ditto", "h3_ref2va":
		return true
	default:
		return false
	}
}

func livingAvatarEngineLabel(engine string) string {
	switch normalizeLivingAvatarEngine(engine) {
	case livingEngineDittoFullHead:
		return "Ditto 6DoF 全头活体数字人引擎"
	case livingEngineH3Ref2VA:
		return "MiniMax-H3 电影级动态数字人引擎"
	default:
		return "EchoMimicV3-Flash-Pro 活体手势数字人引擎"
	}
}

// buildLivingAvatarPrompt 构造专为 EchoMimicV3-Flash-Pro 调优的英文表演提示词，突出自然眼神、眨眼、头动、呼吸与手势并强约束零乱码字幕。
func buildLivingAvatarPrompt(visibleBody, style, customPrompt string, timeline []timelineActionItem) string {
	parts := []string{
		"A natural living presenter speaking directly to camera with warm eye contact, realistic eye blinking, subtle natural head tilts and nods, gentle upper-body breathing motion, accurate lip movement",
	}
	switch strings.ToLower(strings.TrimSpace(style)) {
	case "passionate", "热情观点讲解", "enthusiastic":
		parts = append(parts, "expressive lively facial emotions, confident energetic delivery")
	case "calm", "自然沉稳口播":
		parts = append(parts, "calm composed demeanor, poised steady broadcast presence")
	}
	switch strings.ToLower(strings.TrimSpace(visibleBody)) {
	case "", "upper_body_hands":
		parts = append(parts, "with natural expressive hand gestures while speaking")
	case "upper_body":
		parts = append(parts, "medium upper-body framing with natural shoulder and torso micro-movements")
	case "head_shoulders":
		parts = append(parts, "close-up head and shoulders portrait framing, focused natural facial expressions")
	default:
		parts = append(parts, "with natural expressive hand gestures while speaking")
	}
	if cp := strings.TrimSpace(customPrompt); cp != "" {
		parts = append(parts, cp)
	}
	sorted := normalizeTimelineActions(timeline)
	if len(sorted) > 0 {
		acts := make([]string, 0, len(sorted))
		for _, a := range sorted {
			acts = append(acts, fmt.Sprintf("[%ds-%ds] %s", a.StartSec, a.EndSec, a.Action))
		}
		parts = append(parts, "choreographed gestures and actions: "+strings.Join(acts, "; "))
	}
	parts = append(parts, "clean studio background, high clarity, strictly no text, no subtitles, no captions, no watermark")
	return strings.Join(parts, ", ")
}

// resolveLivingAvatarResolution 将业务档位映射为 opc-avatar 渲染分辨率与 media-worker 超分目标，兼顾速度与清晰度。
func resolveLivingAvatarResolution(targetRes string) (genRes string, upscaleTarget string) {
	switch strings.ToLower(strings.TrimSpace(targetRes)) {
	case "480p":
		return "480p", ""
	case "512p":
		return "512p", ""
	case "720p":
		return "512p", "720p"
	case "1080p":
		return "720p", "1080p"
	case "2k":
		return "720p", "4k"
	default:
		return "512p", ""
	}
}

func normalizeLivingGenRes(raw, fallback string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "480p", "512p", "720p":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return fallback
	}
}

type livingAvatarResult struct {
	MP4Bytes        []byte
	EffectiveEngine string
	ElapsedMS       int64
	DurationSec     float64
}

// callLivingAvatarEngine 调用本地常驻活体数字人引擎 (:29132/v1/avatar/generate)；
// 若首选 echomimic_v3 暂不可用且非用户主动取消，自动优雅回退至 ditto_fullhead 并如实回报实际生效引擎。
func (h *Handler) callLivingAvatarEngine(
	ctx context.Context, imagePart, audioPart srvor.FilePart,
	engine, prompt, resolution string, fps int, seed *int64,
) (*livingAvatarResult, error) {
	if h == nil || h.d == nil || h.d.SRVOR == nil {
		return nil, errors.New("活体数字人引擎客户端未初始化")
	}
	eng := normalizeLivingAvatarEngine(engine)
	if eng == livingEngineH3Ref2VA {
		eng = livingEngineEchoMimicV3
	}
	resMode := normalizeLivingGenRes(resolution, "512p")
	if fps <= 0 {
		fps = 24
	}
	invoke := func(targetEng string) (*livingAvatarResult, error) {
		out, err := h.d.SRVOR.GenerateLivingAvatar(ctx, srvor.AvatarGenerateRequest{
			Image:      imagePart,
			Audio:      audioPart,
			Engine:     targetEng,
			Prompt:     prompt,
			FPS:        fps,
			Resolution: resMode,
			NumSteps:   8,
			Seed:       seed,
			Emo:        4,
		})
		if err != nil {
			return nil, err
		}
		if out == nil || !out.IsBinary || len(out.BinaryData) == 0 {
			return nil, fmt.Errorf("活体数字人引擎(%s)未返回有效 MP4 视频流", targetEng)
		}
		eff := strings.TrimSpace(out.Headers["X-Avatar-Engine"])
		if eff == "" {
			eff = targetEng
		}
		elapsed, _ := strconv.ParseInt(strings.TrimSpace(out.Headers["X-Avatar-Elapsed-Ms"]), 10, 64)
		dur, _ := strconv.ParseFloat(strings.TrimSpace(out.Headers["X-Avatar-Duration"]), 64)
		return &livingAvatarResult{
			MP4Bytes:        out.BinaryData,
			EffectiveEngine: eff,
			ElapsedMS:       elapsed,
			DurationSec:     dur,
		}, nil
	}

	primaryRes, primaryErr := invoke(eng)
	if primaryErr == nil {
		return primaryRes, nil
	}
	if eng == livingEngineEchoMimicV3 && ctx.Err() == nil {
		if fbRes, fbErr := invoke(livingEngineDittoFullHead); fbErr == nil {
			return fbRes, nil
		}
	}
	return nil, primaryErr
}

// resolveLoopbackAudioURL 将指向本服务的公网音频 URL 优先转为宿主机 127.0.0.1 本地回环地址，避免容器访问公网绕行。
func (h *Handler) resolveLoopbackAudioURL(pubURL string) string {
	raw := strings.TrimSpace(pubURL)
	if raw == "" {
		return ""
	}
	loopbackBase := "http://127.0.0.1:29130"
	if h != nil && h.d != nil && h.d.Config != nil && strings.TrimSpace(h.d.Config.ListenAddr) != "" {
		addr := strings.TrimSpace(h.d.Config.ListenAddr)
		if strings.HasPrefix(addr, ":") {
			addr = "127.0.0.1" + addr
		}
		addr = strings.Replace(addr, "0.0.0.0:", "127.0.0.1:", 1)
		loopbackBase = "http://" + strings.TrimPrefix(strings.TrimPrefix(addr, "http://"), "https://")
	}
	if strings.HasPrefix(raw, "/") {
		return loopbackBase + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	if strings.HasPrefix(u.Path, "/api/v1/assets/") || strings.HasPrefix(u.Path, "/media/s/") || strings.HasPrefix(u.Path, "/output/") {
		res := loopbackBase + u.Path
		if u.RawQuery != "" {
			res += "?" + u.RawQuery
		}
		return res
	}
	return raw
}

// runLivingAvatarLongPipeline 使用 opc-avatar (:29132) 活体双引擎（EchoMimicV3-Flash-Pro / Ditto 6DoF Full-Head）执行单图数字人长音频/全驱管线：
// - <= 45s 音频：依托 EchoMimicV3 内置 chunk=81/overlap=9 跨窗无缝续接直接整段一步渲染，零切段跳变；
// - > 45s 超长音频：按 30s 大段切分、末帧无缝续接并经 ConcatVideo 传 trim_durations + replace_audio_path 零漂移合片。
func (h *Handler) runLivingAvatarLongPipeline(ctx context.Context, claims *security.Claims, taskID string, opts longAudioPipelineOpts) (*assetInfo, int, string, error) {
	if opts.FPS <= 0 {
		opts.FPS = 24.0
	}
	engine := normalizeLivingAvatarEngine(opts.DriverEngine)
	if engine == livingEngineH3Ref2VA {
		engine = livingEngineEchoMimicV3
	}
	genRes := normalizeLivingGenRes(opts.Resolution, "512p")
	workDir, err := h.allocTempWorkDir("dhliving")
	if err != nil {
		return nil, 0, engine, err
	}
	defer os.RemoveAll(workDir)

	audioDur := h.probeDurationSec(ctx, opts.AudioPath, nil)
	if audioDur <= 0 {
		audioDur = parseWAVDurationFile(opts.AudioPath)
	}
	sortedActions := normalizeTimelineActions(opts.TimelineActions)

	var mergedPath string
	segTotal := 1
	effectiveEngine := engine

	if audioDur <= 45.05 {
		// <= 45s 直接整段送 opc-avatar :29132，原生跨窗无缝续接一步出片
		audioBytes, rErr := os.ReadFile(opts.AudioPath)
		if rErr != nil {
			return nil, 0, engine, fmt.Errorf("读取驱动音频失败: %w", rErr)
		}
		prompt := buildLivingAvatarPrompt(opts.VisibleBody, opts.PerformanceStyle, opts.PerformancePrompt, sortedActions)
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusRunning, 28, 1, 1, fmt.Sprintf("正在调用 %s 整段无缝渲染活体数字人（%s）", livingAvatarEngineLabel(engine), genRes), "", "", nil)
		res, callErr := h.callLivingAvatarEngine(ctx,
			srvor.FilePart{Filename: ensureExt(filepath.Base(opts.ImagePath), ".png"), Data: opts.ImageBytes},
			srvor.FilePart{Filename: filepath.Base(opts.AudioPath), Data: audioBytes},
			engine, prompt, genRes, int(opts.FPS), opts.Seed)
		if callErr != nil {
			return nil, 1, engine, fmt.Errorf("活体数字人整段渲染失败: %w", callErr)
		}
		effectiveEngine = res.EffectiveEngine
		mergedPath = filepath.Join(workDir, "living_single.mp4")
		if wErr := os.WriteFile(mergedPath, res.MP4Bytes, 0o600); wErr != nil {
			return nil, 1, effectiveEngine, wErr
		}
	} else {
		// > 45s 超长音频：按 30s 大段切分、末帧续接并传 trim_durations 零漂移拼接
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusRunning, 10, 0, 0, "超长音频 >45s，正在按 30 秒大段智能切分", "", "", nil)
		segDir := filepath.Join(workDir, "audio_segs")
		segResp, sErr := h.d.Media.SegmentAudio(ctx, map[string]any{
			"input_path": opts.AudioPath, "output_dir": segDir,
			"segment_sec": 30.0, "mode": "silence", "sample_rate": 16000, "channels": 1,
		})
		if sErr != nil {
			return nil, 0, engine, fmt.Errorf("超长音频切段失败: %w", sErr)
		}
		segs := parseAudioSegments(segResp)
		if len(segs) == 0 {
			return nil, 0, engine, errors.New("超长音频切段结果为空")
		}
		segTotal = len(segs)
		curImgPath, curImgBytes := opts.ImagePath, opts.ImageBytes
		clipPaths := make([]string, 0, segTotal)
		trimDurations := make([]float64, 0, segTotal)
		for i, seg := range segs {
			if ctx.Err() != nil {
				return nil, segTotal, effectiveEngine, ctx.Err()
			}
			segDur := seg.DurSec
			if segDur <= 0 {
				segDur = seg.EndSec - seg.StartSec
			}
			if segDur < 0.1 {
				segDur = 1.0
			}
			segDur = math.Round(segDur*1000) / 1000
			segAudio, rErr := os.ReadFile(seg.Path)
			if rErr != nil {
				return nil, segTotal, effectiveEngine, rErr
			}
			matchedActs := make([]timelineActionItem, 0)
			for _, a := range sortedActions {
				if float64(a.StartSec) < seg.EndSec && float64(a.EndSec) > seg.StartSec {
					matchedActs = append(matchedActs, a)
				}
			}
			segPrompt := buildLivingAvatarPrompt(opts.VisibleBody, opts.PerformanceStyle, opts.PerformancePrompt, matchedActs)
			pct := 14 + int(float64(i)/float64(segTotal)*70.0)
			h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusSegmented, pct, seg.Index, segTotal, fmt.Sprintf("第 %d/%d 大段 · %s 活体渲染", seg.Index, segTotal, livingAvatarEngineLabel(engine)), "", "", nil)
			res, callErr := h.callLivingAvatarEngine(ctx,
				srvor.FilePart{Filename: ensureExt(filepath.Base(curImgPath), ".png"), Data: curImgBytes},
				srvor.FilePart{Filename: filepath.Base(seg.Path), Data: segAudio},
				engine, segPrompt, genRes, int(opts.FPS), opts.Seed)
			if callErr != nil {
				return nil, segTotal, effectiveEngine, fmt.Errorf("第 %d/%d 大段活体渲染失败: %w", seg.Index, segTotal, callErr)
			}
			effectiveEngine = res.EffectiveEngine
			segMP4 := filepath.Join(workDir, fmt.Sprintf("living_seg_%04d.mp4", seg.Index))
			if wErr := os.WriteFile(segMP4, res.MP4Bytes, 0o600); wErr != nil {
				return nil, segTotal, effectiveEngine, wErr
			}
			clipPaths = append(clipPaths, segMP4)
			trimDurations = append(trimDurations, segDur)
			// 抽末帧供下一大段无缝续接
			if i < segTotal-1 {
				nextFrame := filepath.Join(workDir, fmt.Sprintf("last_%04d.png", seg.Index))
				thumbAt := math.Max(0.0, segDur-0.08)
				_, tErr := h.d.Media.Thumbnail(ctx, segMP4, nextFrame, thumbAt, 1280)
				if b, bErr := os.ReadFile(nextFrame); tErr == nil && bErr == nil && len(b) > 0 {
					curImgPath, curImgBytes = nextFrame, b
				} else if h.d.SRVOR != nil {
					if lf, lfErr := h.d.SRVOR.ExtractLastFrame(ctx, srvor.FilePart{Filename: filepath.Base(segMP4), Data: res.MP4Bytes}); lfErr == nil && lf.IsBinary && len(lf.BinaryData) > 0 {
						if os.WriteFile(nextFrame, lf.BinaryData, 0o600) == nil {
							curImgPath, curImgBytes = nextFrame, lf.BinaryData
						}
					}
				}
			}
		}
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusRunning, 86, segTotal, segTotal, "正在无痕拼接各大段并覆盖完整原声音轨", "", "", nil)
		mergedPath = filepath.Join(workDir, "living_merged.mp4")
		concatReq := map[string]any{
			"input_paths": clipPaths, "trim_durations": trimDurations,
			"output_path": mergedPath, "mode": "concat",
			"replace_audio_path": opts.AudioPath, "target_fps": opts.FPS,
		}
		if _, cErr := h.d.Media.ConcatVideo(ctx, concatReq); cErr != nil {
			return nil, segTotal, effectiveEngine, fmt.Errorf("超长活体数字人拼接失败: %w", cErr)
		}
	}

	finalOut := mergedPath
	upscaleApplied := false
	if opts.TargetUpscaleRes != "" && h.d != nil && h.d.Media != nil {
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusRunning, 93, segTotal, segTotal, "正在执行分辨率画质增强（"+strings.ToUpper(opts.TargetUpscaleRes)+"）", "", "", nil)
		upPath := filepath.Join(workDir, "living_upscaled.mp4")
		if _, uErr := h.d.Media.Upscale(ctx, map[string]any{
			"input_path": mergedPath, "output_path": upPath, "target_resolution": opts.TargetUpscaleRes,
		}); uErr == nil {
			if st, sErr := os.Stat(upPath); sErr == nil && st.Size() > 0 {
				finalOut = upPath
				upscaleApplied = true
			}
		}
	}

	engLabel := livingAvatarEngineLabel(effectiveEngine)
	asset, regErr := h.registerExistingFileAsset(context.Background(), claims, "video", "digital_human", finalOut, "digital_human_"+taskID+".mp4", "video/mp4", map[string]any{
		"segments_total": segTotal, "driver_engine": effectiveEngine, "engine": effectiveEngine,
		"engine_label": engLabel, "gen_resolution": genRes, "upscale_applied": upscaleApplied,
		"original_audio_preserved": true, "timeline_applied": len(sortedActions) > 0,
	})
	return asset, segTotal, effectiveEngine, regErr
}
