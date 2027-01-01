package handlers_avatar_audio

import (
	"context"
	"encoding/json"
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
	livingEngineWan22S2V      = "wan22_s2v"
	livingEngineEchoMimicV3   = "echomimic_v3" // 历史别名，兼容旧快照与重试任务
	livingEngineDittoFullHead = "ditto_fullhead"
	livingEngineH3Ref2VA      = "h3_ref2va"
)

// normalizeLivingAvatarEngine 统一将前端与历史快照中的引擎名映射至 v1.5.0 活体双引擎体系：
// 默认主力旗舰 "wan22_s2v"（Wan2.2-S2V-14B）；历史 "echomimic_v3" 自动升级至 "wan22_s2v"；
// 旧值 "ditto_liveportrait" / "ditto" 自动升级至 "ditto_fullhead"（6DoF 全头驱动）。
func normalizeLivingAvatarEngine(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "wan22_s2v", "wan2.2", "wan22", "s2v", "echomimic_v3", "echomimic", "living", "auto":
		return livingEngineWan22S2V
	case "ditto_fullhead", "ditto_liveportrait", "ditto", "fullhead":
		return livingEngineDittoFullHead
	case "h3_ref2va", "h3":
		return livingEngineH3Ref2VA
	default:
		return livingEngineWan22S2V
	}
}

func isAcceptedTextAvatarEngine(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "wan22_s2v", "wan2.2", "wan22", "s2v", "echomimic_v3", "echomimic", "ditto_fullhead", "ditto_liveportrait", "ditto", "h3_ref2va":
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
		return "Wan2.2-S2V-14B 全身活体数字人引擎"
	}
}

// normalizeLivingFraming 将前端景别或可见部位参数统一规范为 Wan2.2-S2V 支持的 full_body / half_body / portrait。
func normalizeLivingFraming(framing, visibleBody, fallback string) string {
	pick := func(v string) string {
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "full_body", "full", "全身":
			return "full_body"
		case "half_body", "half", "upper_body", "upper_body_hands", "upper_no_hands", "upper_with_hands", "半身":
			return "half_body"
		case "portrait", "head_shoulders", "closeup", "特写", "头像":
			return "portrait"
		default:
			return ""
		}
	}
	if s := pick(framing); s != "" {
		return s
	}
	if s := pick(visibleBody); s != "" {
		return s
	}
	if s := pick(fallback); s != "" {
		return s
	}
	return "full_body"
}

// resolveAvatarFraming 从公开主播清单读取选中形象的默认景别。
func (h *Handler) resolveAvatarFraming(ctx context.Context, avatarID string) string {
	id := strings.TrimSpace(avatarID)
	if id == "" || h == nil {
		return ""
	}
	for _, av := range h.loadPublicAvatarsList(ctx) {
		if toString(av["id"]) == id {
			return normalizeLivingFraming(toString(av["framing"]), "", "")
		}
	}
	return ""
}

// buildLivingAvatarPrompt 构造专为 Wan2.2-S2V-14B 调优的双语表演提示词，突出全身/半身自然肢体动作与零字幕。
func buildLivingAvatarPrompt(visibleBody, style, customPrompt string, timeline []timelineActionItem) string {
	parts := []string{
		"A natural living presenter speaking directly to camera with warm eye contact, realistic eye blinking, subtle natural head tilts and nods, gentle upper-body breathing motion, accurate lip movement",
	}
	if preset, ok := resolveExpressionStylePreset(style); ok && preset.SafeEnglish != "" {
		parts = append(parts, preset.SafeEnglish)
	}
	switch strings.ToLower(strings.TrimSpace(visibleBody)) {
	case "full_body":
		parts = append(parts, "full-body standing framing from head to toe with natural expressive hand gestures and balanced posture while speaking")
	case "", "upper_body_hands", "upper_with_hands", "half_body":
		parts = append(parts, "with natural expressive hand gestures while speaking")
	case "upper_body", "upper_no_hands":
		parts = append(parts, "medium upper-body framing with natural shoulder and torso micro-movements")
	case "head_shoulders", "portrait":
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

// resolveLivingAvatarResolution 将业务档位映射为 opc-avatar 渲染分辨率（480p 稳态显存）与 media-worker 超分目标。
func resolveLivingAvatarResolution(targetRes string) (genRes string, upscaleTarget string) {
	switch strings.ToLower(strings.TrimSpace(targetRes)) {
	case "480p":
		return "480p", ""
	case "512p":
		return "512p", ""
	case "720p":
		return "480p", "720p"
	case "1080p":
		return "480p", "1080p"
	case "2k":
		return "480p", "4k"
	default:
		return "480p", ""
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
	MP4Bytes         []byte
	EffectiveEngine  string
	ElapsedMS        int64
	DurationSec      float64
	DetectedFraming  string
	EffectiveFraming string
	FramingAction    string
}

type livingAvatarCallParams struct {
	ImagePart  srvor.FilePart
	AudioPart  srvor.FilePart
	PoseVideo  *srvor.FilePart
	Engine     string
	Framing    string
	Prompt     string
	Resolution string
	FPS        int
	Seed       *int64
}

// resolveMotionTemplatePoseVideo 根据 motion_template_id 从系统动作模板目录或数据库中读取源动作视频字节，供 Wan2.2-S2V 提取姿态骨架。
func (h *Handler) resolveMotionTemplatePoseVideo(ctx context.Context, wsID, motionTemplateID string) *srvor.FilePart {
	id := strings.TrimSpace(motionTemplateID)
	if id == "" || h == nil {
		return nil
	}
	var catPaths []string
	if h.d != nil && h.d.Config != nil && h.d.Config.AssetsDir != "" {
		catPaths = append(catPaths, filepath.Join(h.d.Config.AssetsDir, "catalog", "motion_templates.json"))
	}
	catPaths = append(catPaths, "assets/catalog/motion_templates.json", "../assets/catalog/motion_templates.json")
	for _, p := range catPaths {
		templates, ok := loadCachedAvatarCatalog(p, func(raw []byte) ([]map[string]any, bool) {
			var doc struct {
				Templates []map[string]any `json:"templates"`
			}
			if json.Unmarshal(raw, &doc) != nil || len(doc.Templates) == 0 {
				return nil, false
			}
			return doc.Templates, true
		})
		if !ok {
			continue
		}
		for _, t := range templates {
			if toString(t["id"]) != id {
				continue
			}
			for _, key := range []string{"source_video_path", "video_path"} {
				rel := toString(t[key])
				if rel == "" {
					continue
				}
				if abs, ok := h.resolveProjectOrStorePath(rel); ok {
					if data, rErr := os.ReadFile(abs); rErr == nil && len(data) > 0 {
						return &srvor.FilePart{Filename: filepath.Base(abs), Data: data}
					}
				}
			}
		}
	}
	if h.hasDB() {
		var srcAssetID, outAssetID string
		qErr := h.d.DB.Pool.QueryRow(ctx, `
			SELECT COALESCE(source_video_asset_id,''), COALESCE(output_asset_id,'')
			FROM motion_templates WHERE id=$1 AND (workspace_id IS NULL OR workspace_id=$2)
		`, id, wsID).Scan(&srcAssetID, &outAssetID)
		if qErr == nil {
			for _, aid := range []string{srcAssetID, outAssetID} {
				if aid == "" {
					continue
				}
				if a, lErr := h.loadAsset(ctx, wsID, aid); lErr == nil {
					if data, rErr := os.ReadFile(a.AbsPath); rErr == nil && len(data) > 0 {
						return &srvor.FilePart{Filename: filepath.Base(a.AbsPath), Data: data}
					}
				}
			}
		}
	}
	return nil
}

// callLivingAvatar 调用本地常驻活体数字人引擎 (:29132/v1/avatar/generate)，支持 framing 与可选 PoseVideo；
// 若首选 wan22_s2v 暂不可用且非用户主动取消，自动优雅回退至 ditto_fullhead 并如实回报实际生效引擎。
func (h *Handler) callLivingAvatar(ctx context.Context, params livingAvatarCallParams) (*livingAvatarResult, error) {
	if h == nil || h.d == nil || h.d.SRVOR == nil {
		return nil, errors.New("活体数字人引擎客户端未初始化")
	}
	eng := normalizeLivingAvatarEngine(params.Engine)
	if eng == livingEngineH3Ref2VA {
		eng = livingEngineWan22S2V
	}
	resMode := normalizeLivingGenRes(params.Resolution, "480p")
	framing := normalizeLivingFraming(params.Framing, "", "full_body")
	fps := params.FPS
	if fps <= 0 {
		fps = 16
	}
	invoke := func(targetEng string) (*livingAvatarResult, error) {
		steps := 6
		reqFPS := fps
		if targetEng == livingEngineDittoFullHead {
			steps = 8
			if reqFPS < 24 {
				reqFPS = 24
			}
		}
		out, err := h.d.SRVOR.GenerateLivingAvatar(ctx, srvor.AvatarGenerateRequest{
			Image:      params.ImagePart,
			Audio:      params.AudioPart,
			PoseVideo:  params.PoseVideo,
			Engine:     targetEng,
			Framing:    framing,
			Prompt:     params.Prompt,
			FPS:        reqFPS,
			Resolution: resMode,
			NumSteps:   steps,
			Seed:       params.Seed,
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
		detFraming := strings.TrimSpace(out.Headers["X-Avatar-Detected-Framing"])
		effFraming := strings.TrimSpace(out.Headers["X-Avatar-Effective-Framing"])
		if effFraming == "" {
			effFraming = framing
		}
		framingAct := strings.TrimSpace(out.Headers["X-Avatar-Framing-Action"])
		return &livingAvatarResult{
			MP4Bytes:         out.BinaryData,
			EffectiveEngine:  eff,
			ElapsedMS:        elapsed,
			DurationSec:      dur,
			DetectedFraming:  detFraming,
			EffectiveFraming: effFraming,
			FramingAction:    framingAct,
		}, nil
	}

	primaryRes, primaryErr := invoke(eng)
	if primaryErr == nil {
		return primaryRes, nil
	}
	if eng == livingEngineWan22S2V && ctx.Err() == nil {
		if fbRes, fbErr := invoke(livingEngineDittoFullHead); fbErr == nil {
			return fbRes, nil
		}
	}
	return nil, primaryErr
}

func formatInferQueuedStage(ev srvor.InferQueueEvent, defaultEngine string) string {
	if r := strings.TrimSpace(ev.Reason); r != "" {
		return r
	}
	eng := strings.TrimSpace(ev.Engine)
	if eng == "" {
		eng = defaultEngine
	}
	if ev.Ahead > 0 {
		return fmt.Sprintf("%s排队中（前方 %d 个任务）", eng, ev.Ahead)
	}
	if ev.Position > 0 {
		return fmt.Sprintf("%s排队中（第 %d 位）", eng, ev.Position)
	}
	return eng + "排队等待中"
}

func (h *Handler) attachAvatarInferHook(ctx context.Context, wsID, taskID, activeStatus string, progress, segIdx, segTotal int, runningStage string) context.Context {
	if activeStatus == "" {
		activeStatus = queue.StatusRunning
	}
	return srvor.WithInferStatusHook(ctx, func(ev srvor.InferQueueEvent) {
		if ctx.Err() != nil {
			return
		}
		switch ev.Status {
		case "queued":
			h.updateTaskProgress(context.Background(), wsID, taskID, queue.StatusQueued, progress, segIdx, segTotal, formatInferQueuedStage(ev, "数字人推理引擎"), "", "", nil)
		case "running":
			h.updateTaskProgress(context.Background(), wsID, taskID, activeStatus, progress, segIdx, segTotal, runningStage, "", "", nil)
		}
	})
}

// callLivingAvatarEngine 兼容保留历史位置参数调用签名并转发至 callLivingAvatar。
func (h *Handler) callLivingAvatarEngine(
	ctx context.Context, imagePart, audioPart srvor.FilePart,
	engine, prompt, resolution string, fps int, seed *int64,
) (*livingAvatarResult, error) {
	return h.callLivingAvatar(ctx, livingAvatarCallParams{
		ImagePart:  imagePart,
		AudioPart:  audioPart,
		Engine:     engine,
		Prompt:     prompt,
		Resolution: resolution,
		FPS:        fps,
		Seed:       seed,
	})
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

// runLivingAvatarLongPipeline 使用 opc-avatar (:29132) 活体双引擎（Wan2.2-S2V-14B / Ditto 6DoF Full-Head）执行单图数字人长音频/全驱管线：
// - <= 45s 音频：依托 Wan2.2-S2V 跨窗无缝续接直接整段一步渲染，零切段跳变；
// - > 45s 超长音频：按 30s 大段切分、末帧无缝续接并经 ConcatVideo 传 trim_durations + replace_audio_path 零漂移合片。
func (h *Handler) runLivingAvatarLongPipeline(ctx context.Context, claims *security.Claims, taskID string, opts longAudioPipelineOpts) (*assetInfo, int, string, error) {
	if opts.FPS <= 0 {
		opts.FPS = 16.0
	}
	engine := normalizeLivingAvatarEngine(opts.DriverEngine)
	if engine == livingEngineH3Ref2VA {
		engine = livingEngineWan22S2V
	}
	genRes := normalizeLivingGenRes(opts.Resolution, "480p")
	framing := normalizeLivingFraming(opts.Framing, opts.VisibleBody, "full_body")
	var posePart *srvor.FilePart
	if opts.MotionTemplateID != "" {
		posePart = h.resolveMotionTemplatePoseVideo(ctx, claims.WorkspaceID, opts.MotionTemplateID)
	}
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
	detectedFraming := ""
	effectiveFraming := framing
	framingAction := ""

	if audioDur <= 45.05 {
		// <= 45s 直接整段送 opc-avatar :29132，原生跨窗无缝续接一步出片
		audioBytes, rErr := os.ReadFile(opts.AudioPath)
		if rErr != nil {
			return nil, 0, engine, fmt.Errorf("读取驱动音频失败: %w", rErr)
		}
		prompt := buildLivingAvatarPrompt(defaultStr(opts.VisibleBody, framing), opts.PerformanceStyle, opts.PerformancePrompt, sortedActions)
		livCtx := h.attachAvatarInferHook(ctx, claims.WorkspaceID, taskID, queue.StatusRunning, 28, 1, 1, fmt.Sprintf("正在调用 %s 整段无缝渲染活体数字人（%s）", livingAvatarEngineLabel(engine), genRes))
		res, callErr := h.callLivingAvatar(livCtx, livingAvatarCallParams{
			ImagePart:  srvor.FilePart{Filename: ensureExt(filepath.Base(opts.ImagePath), ".png"), Data: opts.ImageBytes},
			AudioPart:  srvor.FilePart{Filename: filepath.Base(opts.AudioPath), Data: audioBytes},
			PoseVideo:  posePart,
			Engine:     engine,
			Framing:    framing,
			Prompt:     prompt,
			Resolution: genRes,
			FPS:        int(opts.FPS),
			Seed:       opts.Seed,
		})
		if callErr != nil {
			return nil, 1, engine, fmt.Errorf("活体数字人整段渲染失败: %w", callErr)
		}
		effectiveEngine = res.EffectiveEngine
		detectedFraming = res.DetectedFraming
		if res.EffectiveFraming != "" {
			effectiveFraming = res.EffectiveFraming
		}
		framingAction = res.FramingAction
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
		segCacheDir := h.taskWorkspaceSegCacheDir(claims.WorkspaceID, taskID)
		if !opts.Resume {
			_ = os.RemoveAll(segCacheDir)
		}
		_ = os.MkdirAll(segCacheDir, 0o755)
		completedCache := map[int]string{}
		if opts.Resume {
			completedCache = h.loadCompletedSegmentCache(ctx, taskID)
		}
		for _, s := range segs {
			if _, ok := completedCache[s.Index]; !ok {
				h.upsertTaskSegment(context.Background(), taskID, s.Index, queue.StatusQueued, s.StartSec, s.EndSec, "", "", nil)
			}
		}
		completedSegments := make([]map[string]any, 0, segTotal)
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
			if cachedClip, ok := completedCache[seg.Index]; ok {
				if rawClip, rErr := os.ReadFile(cachedClip); rErr == nil && len(rawClip) > 0 {
					clipPaths = append(clipPaths, cachedClip)
					trimDurations = append(trimDurations, segDur)
					completedSegments = append(completedSegments, map[string]any{
						"seg_index": seg.Index, "index": seg.Index, "label": fmt.Sprintf("第 %d/%d 大段（断点复用）", seg.Index, segTotal),
						"clip_path": cachedClip, "duration_sec": segDur, "status": queue.StatusCompleted, "media_type": "video", "reused": true,
					})
					if i < segTotal-1 {
						nextFrame := filepath.Join(workDir, fmt.Sprintf("last_%04d.png", seg.Index))
						if _, tErr := h.d.Media.Thumbnail(ctx, cachedClip, nextFrame, math.Max(0.0, segDur-0.08), 1280); tErr == nil {
							if b, bErr := os.ReadFile(nextFrame); bErr == nil && len(b) > 0 {
								curImgPath, curImgBytes = nextFrame, b
							}
						} else if h.d.SRVOR != nil {
							if lf, lfErr := h.d.SRVOR.ExtractLastFrame(ctx, srvor.FilePart{Filename: filepath.Base(cachedClip), Data: rawClip}); lfErr == nil && lf.IsBinary && len(lf.BinaryData) > 0 {
								if os.WriteFile(nextFrame, lf.BinaryData, 0o600) == nil {
									curImgPath, curImgBytes = nextFrame, lf.BinaryData
								}
							}
						}
					}
					pct := 14 + int(float64(seg.Index)/float64(segTotal)*70.0)
					h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusSegmented, pct, seg.Index, segTotal,
						fmt.Sprintf("已复用第 %d/%d 大段断点成片", seg.Index, segTotal), "", "", map[string]any{"completed_segments": completedSegments})
					continue
				}
			}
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
			segPrompt := buildLivingAvatarPrompt(defaultStr(opts.VisibleBody, framing), opts.PerformanceStyle, opts.PerformancePrompt, matchedActs)
			pct := 14 + int(float64(i)/float64(segTotal)*70.0)
			segCtx := h.attachAvatarInferHook(ctx, claims.WorkspaceID, taskID, queue.StatusSegmented, pct, seg.Index, segTotal, fmt.Sprintf("第 %d/%d 大段 · %s 活体渲染", seg.Index, segTotal, livingAvatarEngineLabel(engine)))
			res, callErr := h.callLivingAvatar(segCtx, livingAvatarCallParams{
				ImagePart:  srvor.FilePart{Filename: ensureExt(filepath.Base(curImgPath), ".png"), Data: curImgBytes},
				AudioPart:  srvor.FilePart{Filename: filepath.Base(seg.Path), Data: segAudio},
				PoseVideo:  posePart,
				Engine:     engine,
				Framing:    framing,
				Prompt:     segPrompt,
				Resolution: genRes,
				FPS:        int(opts.FPS),
				Seed:       opts.Seed,
			})
			if callErr != nil {
				h.upsertTaskSegment(context.Background(), taskID, seg.Index, queue.StatusFailed, seg.StartSec, seg.EndSec, "", callErr.Error(), nil)
				return nil, segTotal, effectiveEngine, fmt.Errorf("第 %d/%d 大段活体渲染失败: %w", seg.Index, segTotal, callErr)
			}
			effectiveEngine = res.EffectiveEngine
			if i == 0 || detectedFraming == "" {
				detectedFraming = res.DetectedFraming
				if res.EffectiveFraming != "" {
					effectiveFraming = res.EffectiveFraming
				}
				framingAction = res.FramingAction
			}
			segMP4 := filepath.Join(segCacheDir, fmt.Sprintf("living_seg_%04d.mp4", seg.Index))
			if wErr := os.WriteFile(segMP4, res.MP4Bytes, 0o600); wErr != nil {
				return nil, segTotal, effectiveEngine, wErr
			}
			h.upsertTaskSegment(context.Background(), taskID, seg.Index, queue.StatusCompleted, seg.StartSec, seg.EndSec, "", "", map[string]any{
				"clip_path": segMP4, "engine": effectiveEngine, "duration_sec": segDur,
			})
			completedSegments = append(completedSegments, map[string]any{
				"seg_index": seg.Index, "index": seg.Index, "label": fmt.Sprintf("第 %d/%d 大段", seg.Index, segTotal),
				"clip_path": segMP4, "duration_sec": segDur, "status": queue.StatusCompleted, "media_type": "video",
			})
			pctDone := 14 + int(float64(seg.Index)/float64(segTotal)*70.0)
			h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusSegmented, pctDone, seg.Index, segTotal,
				fmt.Sprintf("已完成第 %d/%d 大段活体渲染", seg.Index, segTotal), "", "", map[string]any{"completed_segments": completedSegments})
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
		defer os.RemoveAll(segCacheDir)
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
		"engine_label": engLabel, "gen_resolution": genRes, "framing": framing,
		"detected_framing": detectedFraming, "effective_framing": effectiveFraming, "framing_action": framingAction,
		"motion_template_id": opts.MotionTemplateID, "upscale_applied": upscaleApplied,
		"original_audio_preserved": true, "timeline_applied": len(sortedActions) > 0,
	})
	return asset, segTotal, effectiveEngine, regErr
}
