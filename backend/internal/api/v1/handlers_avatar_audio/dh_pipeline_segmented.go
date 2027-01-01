package handlers_avatar_audio

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/ai-opc/opc-server/internal/srvor"
)

// longAudioPipelineOpts 定义长音频分段数字人编排管线的输入参数（供模式 2/3/6 共同复用）。
type longAudioPipelineOpts struct {
	ImagePath         string
	ImageBytes        []byte
	AudioPath         string
	SegmentSec        float64
	PerformanceStyle  string
	PerformancePrompt string
	FixedCamera       bool
	LipsyncMode       string // strong (Ditto LivePortrait) | light (MuseTalk)
	Width             int
	Height            int
	FPS               float64
	TargetUpscaleRes  string // 可选：720p | 1080p | 4k（全驱本地降级增强）
	EngineLabel       string
	TimelineActions   []timelineActionItem // 可选：全驱数字人整秒级动作时间轴
	VisibleBody       string               // 可选：full_body | head_shoulders | upper_body | upper_body_hands
	Framing           string               // 可选：full_body | half_body | portrait
	MotionTemplateID  string               // 可选：动作模板 ID（提取人体骨架驱动）
	MotionMode        string               // 可选：auto | timeline
	AIAutoMotion      bool
	DriverEngine      string // wan22_s2v (默认) | ditto_fullhead
	Resolution        string // 480p | 512p | 720p
	Seed              *int64
	UseLegacyLipsync  bool // 仅模式 3 首帧分段等需传统 :29198 分段路径时置 true
	Resume            bool // true 时复用已落盘的已完成分段，false 时清理历史缓存从头重跑
}

type audioSegSlice struct {
	Index    int
	Path     string
	StartSec float64
	EndSec   float64
	DurSec   float64
}

// runLongAudioPipeline 执行长音频/全驱数字人编排管线：默认路由至 opc-avatar (:29132) 活体双引擎，显式 UseLegacyLipsync 时走传统分段路径。
func (h *Handler) runLongAudioPipeline(ctx context.Context, claims *security.Claims, taskID string, opts longAudioPipelineOpts) (*assetInfo, int, error) {
	if !opts.UseLegacyLipsync {
		asset, segTotal, _, err := h.runLivingAvatarLongPipeline(ctx, claims, taskID, opts)
		return asset, segTotal, err
	}
	if opts.SegmentSec <= 0 {
		opts.SegmentSec = 7.0
	}
	// 当提供整秒动作时间轴时，按时间轴区间粒度微调切段时长，确保每条时间轴指令都能落到对应分段驱动
	sortedActions := normalizeTimelineActions(opts.TimelineActions)
	if len(sortedActions) > 0 {
		avgSpan := 0.0
		for _, a := range sortedActions {
			avgSpan += float64(a.EndSec - a.StartSec)
		}
		avgSpan /= float64(len(sortedActions))
		if avgSpan >= 3.0 && avgSpan <= 10.0 {
			opts.SegmentSec = avgSpan
		} else if avgSpan < 3.0 {
			opts.SegmentSec = 4.0
		}
	}
	if opts.LipsyncMode == "" {
		opts.LipsyncMode = "strong"
	}
	if opts.FPS <= 0 {
		opts.FPS = 24.0
	}
	workDir, err := h.allocTempWorkDir("dhseg")
	if err != nil {
		return nil, 0, err
	}
	defer os.RemoveAll(workDir)
	segCacheDir := h.taskWorkspaceSegCacheDir(claims.WorkspaceID, taskID)
	if !opts.Resume {
		_ = os.RemoveAll(segCacheDir)
	}
	_ = os.MkdirAll(segCacheDir, 0o755)

	h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusRunning, 8, 0, 0, "正在智能切分长音频段落", "", "", nil)
	segDir := filepath.Join(workDir, "audio_segs")
	segMode := "silence"
	if len(sortedActions) > 0 {
		segMode = "fixed"
	}
	segResp, err := h.d.Media.SegmentAudio(ctx, map[string]any{
		"input_path": opts.AudioPath, "output_dir": segDir,
		"segment_sec": opts.SegmentSec, "mode": segMode, "sample_rate": 16000, "channels": 1,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("长音频切段失败: %w", err)
	}
	segs := parseAudioSegments(segResp)
	if len(segs) == 0 {
		return nil, 0, errors.New("长音频切段结果为空")
	}
	total := len(segs)
	completedCache := map[int]string{}
	if opts.Resume {
		completedCache = h.loadCompletedSegmentCache(ctx, taskID)
	}
	for _, s := range segs {
		if _, ok := completedCache[s.Index]; !ok {
			h.upsertTaskSegment(context.Background(), taskID, s.Index, queue.StatusQueued, s.StartSec, s.EndSec, "", "", nil)
		}
	}
	h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusSegmented, 12, 0, total, fmt.Sprintf("第 0/%d 段 · 分段采样", total), "", "", nil)

	curImgPath := opts.ImagePath
	curImgBytes := opts.ImageBytes
	clipPaths := make([]string, 0, total)
	trimDurations := make([]float64, 0, total)
	completedSegments := make([]map[string]any, 0, total)
	baseStylePrompt := buildStylePrompt(opts.PerformanceStyle, opts.PerformancePrompt)
	// 默认走 media-worker 毫秒级纯净底片 + Ditto LivePortrait（0 乱码文字、0 乱张嘴打架、0 时长漂移）；
	// 仅当显式启用 timeline 模式且含有效动作指令时才允许受控闭口对齐 H3。
	allowH3Motion := !opts.FixedCamera && strings.EqualFold(strings.TrimSpace(opts.MotionMode), "timeline") && len(sortedActions) > 0

	for i, seg := range segs {
		if ctx.Err() != nil {
			return nil, total, ctx.Err()
		}
		segDur := seg.DurSec
		if segDur <= 0 {
			segDur = seg.EndSec - seg.StartSec
		}
		if segDur < 0.1 {
			segDur = 1.0
		}
		segDur = math.Round(segDur*1000) / 1000
		// 真断点续跑：若该分段已完成且缓存成片仍在磁盘，直接复用并抽取尾帧供下一段续接
		if cachedClip, ok := completedCache[seg.Index]; ok {
			if rawClip, rErr := os.ReadFile(cachedClip); rErr == nil && len(rawClip) > 0 {
				clipPaths = append(clipPaths, cachedClip)
				trimDurations = append(trimDurations, segDur)
				if allowH3Motion && i < total-1 {
					if lf, lfErr := h.d.SRVOR.ExtractLastFrame(ctx, srvor.FilePart{Filename: filepath.Base(cachedClip), Data: rawClip}); lfErr == nil && lf.IsBinary && len(lf.BinaryData) > 0 {
						nextFrame := filepath.Join(workDir, fmt.Sprintf("last_%04d.png", seg.Index))
						if os.WriteFile(nextFrame, lf.BinaryData, 0o600) == nil {
							curImgPath, curImgBytes = nextFrame, lf.BinaryData
						}
					}
				}
				completedSegments = append(completedSegments, map[string]any{
					"seg_index": seg.Index, "index": seg.Index, "label": fmt.Sprintf("第 %d/%d 段（断点复用）", seg.Index, total),
					"clip_path": cachedClip, "duration_sec": segDur, "status": queue.StatusCompleted, "media_type": "video", "reused": true,
				})
				pct := 12 + int(float64(seg.Index)/float64(total)*72.0)
				h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusSegmented, pct, seg.Index, total, fmt.Sprintf("第 %d/%d 段 · 复用断点已完成片段", seg.Index, total), "", "", map[string]any{
					"completed_segments": completedSegments,
				})
				continue
			}
		}

		segPrompt, matchedActions := buildSegmentTimelineDirective(baseStylePrompt, seg.StartSec, seg.EndSec, opts.VisibleBody, opts.MotionMode, opts.AIAutoMotion, sortedActions)
		h.upsertTaskSegment(context.Background(), taskID, seg.Index, queue.StatusRunning, seg.StartSec, seg.EndSec, "", "", map[string]any{
			"directive_prompt": segPrompt, "timeline_actions": matchedActions,
		})
		baseClip := filepath.Join(workDir, fmt.Sprintf("base_%04d.mp4", seg.Index))
		if err := h.buildBaseDriverVideo(ctx, curImgPath, curImgBytes, segPrompt, segDur, opts.Width, opts.Height, opts.FPS, allowH3Motion, baseClip); err != nil {
			h.upsertTaskSegment(context.Background(), taskID, seg.Index, queue.StatusFailed, seg.StartSec, seg.EndSec, "", err.Error(), nil)
			return nil, total, fmt.Errorf("生成第 %d/%d 段底片失败: %w", seg.Index, total, err)
		}
		baseBytes, err := os.ReadFile(baseClip)
		if err != nil {
			return nil, total, err
		}
		segAudioBytes, err := os.ReadFile(seg.Path)
		if err != nil {
			return nil, total, err
		}
		vocalsPart := &srvor.FilePart{Filename: filepath.Base(seg.Path), Data: segAudioBytes}
		lipCtx := h.attachAvatarInferHook(ctx, claims.WorkspaceID, taskID, queue.StatusSegmented, 12+int(float64(i)/float64(total)*72.0), seg.Index, total, fmt.Sprintf("第 %d/%d 段 · 口型驱动生成中", seg.Index, total))
		lipRes, err := h.d.SRVOR.ProcessLipsync(lipCtx, srvor.FilePart{Filename: filepath.Base(baseClip), Data: baseBytes}, vocalsPart, opts.LipsyncMode, 0, true)
		if err != nil {
			h.upsertTaskSegment(context.Background(), taskID, seg.Index, queue.StatusFailed, seg.StartSec, seg.EndSec, "", err.Error(), nil)
			return nil, total, fmt.Errorf("第 %d/%d 段口型驱动失败: %w", seg.Index, total, err)
		}
		finalClip := filepath.Join(segCacheDir, fmt.Sprintf("lip_%04d.mp4", seg.Index))
		segMeta := map[string]any{
			"lipsync_mode": opts.LipsyncMode, "directive_prompt": segPrompt,
			"timeline_actions": matchedActions, "clip_path": finalClip,
		}
		if lipRes.IsBinary && len(lipRes.BinaryData) > 0 {
			if err := os.WriteFile(finalClip, lipRes.BinaryData, 0o600); err != nil {
				return nil, total, err
			}
			// 仅当启用 H3 动态肢体时抽取当前段尾帧作为下一段动作延续起帧
			if allowH3Motion && i < total-1 {
				if lf, lfErr := h.d.SRVOR.ExtractLastFrame(ctx, srvor.FilePart{Filename: filepath.Base(finalClip), Data: lipRes.BinaryData}); lfErr == nil && lf.IsBinary && len(lf.BinaryData) > 0 {
					nextFrame := filepath.Join(workDir, fmt.Sprintf("last_%04d.png", seg.Index))
					if os.WriteFile(nextFrame, lf.BinaryData, 0o600) == nil {
						curImgPath, curImgBytes = nextFrame, lf.BinaryData
					}
				}
			}
		} else {
			// 上游返回静音/无人脸跳过 JSON 时保留底片确保全片不断链
			if err := os.WriteFile(finalClip, baseBytes, 0o600); err != nil {
				finalClip = baseClip
			}
			segMeta["lipsync_skipped"] = true
			segMeta["lipsync_notice"] = lipRes.JSONPayload
			segMeta["clip_path"] = finalClip
		}
		clipPaths = append(clipPaths, finalClip)
		trimDurations = append(trimDurations, segDur)
		completedSegments = append(completedSegments, map[string]any{
			"seg_index": seg.Index, "index": seg.Index, "label": fmt.Sprintf("第 %d/%d 段", seg.Index, total),
			"clip_path": finalClip, "duration_sec": segDur, "status": queue.StatusCompleted, "media_type": "video",
		})
		pct := 12 + int(float64(seg.Index)/float64(total)*72.0)
		h.upsertTaskSegment(context.Background(), taskID, seg.Index, queue.StatusCompleted, seg.StartSec, seg.EndSec, "", "", segMeta)
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusSegmented, pct, seg.Index, total, fmt.Sprintf("第 %d/%d 段 · 分段采样", seg.Index, total), "", "", map[string]any{
			"completed_segments": completedSegments,
		})
	}

	h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusRunning, 88, total, total, "正在无痕拼接并覆盖完整原声音轨", "", "", nil)
	mergedPath := filepath.Join(workDir, "merged_original_audio.mp4")
	concatReq := map[string]any{
		"input_paths":        clipPaths,
		"trim_durations":     trimDurations,
		"output_path":        mergedPath,
		"mode":               "concat",
		"replace_audio_path": opts.AudioPath,
		"target_fps":         opts.FPS,
	}
	if opts.Width > 0 && opts.Height > 0 {
		concatReq["target_width"] = opts.Width
		concatReq["target_height"] = opts.Height
	}
	if _, err := h.d.Media.ConcatVideo(ctx, concatReq); err != nil {
		return nil, total, fmt.Errorf("拼接数字人成片并覆盖原声失败: %w", err)
	}

	finalOut := mergedPath
	upscaleApplied := false
	if opts.TargetUpscaleRes != "" {
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusRunning, 93, total, total, "正在执行分辨率画质增强", "", "", nil)
		upPath := filepath.Join(workDir, "upscaled.mp4")
		if _, uErr := h.d.Media.Upscale(ctx, map[string]any{
			"input_path": mergedPath, "output_path": upPath, "target_resolution": opts.TargetUpscaleRes,
		}); uErr == nil {
			finalOut = upPath
			upscaleApplied = true
		}
	}

	asset, err := h.registerExistingFileAsset(context.Background(), claims, "video", "digital_human", finalOut, "digital_human_"+taskID+".mp4", "video/mp4", map[string]any{
		"segments_total": total, "lipsync_mode": opts.LipsyncMode,
		"fixed_camera": opts.FixedCamera, "original_audio_preserved": true,
		"upscale_applied": upscaleApplied, "timeline_applied": len(sortedActions) > 0,
		"engine": defaultStr(opts.EngineLabel, "local_segmented_lipsync"),
	})
	if err == nil {
		_ = os.RemoveAll(segCacheDir)
	}
	return asset, total, err
}

func (h *Handler) taskSegCacheDir(taskID string) string {
	return h.taskWorkspaceSegCacheDir("", taskID)
}

func (h *Handler) taskWorkspaceSegCacheDir(wsID, taskID string) string {
	if h != nil && h.d != nil && h.d.Storage != nil && strings.TrimSpace(wsID) != "" {
		safeWS := sanitizeFilename(wsID)
		safeTask := sanitizeFilename(taskID)
		if relPath, err := h.d.Storage.SafePath(filepath.Join("assets", safeWS, "dh_seg_cache", safeTask)); err == nil && relPath != "" {
			return relPath
		}
	}
	return filepath.Join(os.TempDir(), "opc-dh-segcache", sanitizeFilename(taskID))
}

func (h *Handler) loadCompletedSegmentCache(ctx context.Context, taskID string) map[int]string {
	res := map[int]string{}
	if !h.hasDB() || taskID == "" {
		return res
	}
	rows, err := h.d.DB.Pool.Query(ctx, `
		SELECT seg_index, meta FROM task_segments WHERE task_id=$1 AND status=$2
	`, taskID, queue.StatusCompleted)
	if err != nil {
		return res
	}
	defer rows.Close()
	for rows.Next() {
		var idx int
		var metaRaw []byte
		if rows.Scan(&idx, &metaRaw) != nil {
			continue
		}
		var m map[string]any
		if json.Unmarshal(metaRaw, &m) == nil {
			if p := toString(m["clip_path"]); p != "" {
				if st, stErr := os.Stat(p); stErr == nil && st.Size() > 0 {
					res[idx] = p
				}
			}
		}
	}
	return res
}

func normalizeTimelineActions(items []timelineActionItem) []timelineActionItem {
	if len(items) == 0 {
		return nil
	}
	out := make([]timelineActionItem, 0, len(items))
	for _, it := range items {
		act := strings.TrimSpace(it.Action)
		if act == "" || it.EndSec <= it.StartSec || it.StartSec < 0 {
			continue
		}
		out = append(out, timelineActionItem{StartSec: it.StartSec, EndSec: it.EndSec, Action: act})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].StartSec != out[j].StartSec {
			return out[i].StartSec < out[j].StartSec
		}
		return out[i].EndSec < out[j].EndSec
	})
	return out
}

// buildSegmentTimelineDirective 将全驱时间轴整秒动作、可见部位与自动动作编排转化为当前分段的结构化分镜表演指令。
func buildSegmentTimelineDirective(basePrompt string, segStart, segEnd float64, visibleBody, motionMode string, aiAuto bool, actions []timelineActionItem) (string, []timelineActionItem) {
	parts := []string{strings.TrimSpace(basePrompt)}
	switch strings.ToLower(strings.TrimSpace(visibleBody)) {
	case "head_shoulders":
		parts = append(parts, "Framing: close-up head and shoulders portrait, steady eye contact, minimal torso shift")
	case "upper_body":
		parts = append(parts, "Framing: medium upper-body framing from chest up, composed posture")
	case "upper_body_hands":
		parts = append(parts, "Framing: medium upper-body framing showing natural expressive hand gestures")
	}
	matched := make([]timelineActionItem, 0)
	directives := make([]string, 0)
	for _, a := range actions {
		if float64(a.StartSec) < segEnd && float64(a.EndSec) > segStart {
			matched = append(matched, a)
			directives = append(directives, fmt.Sprintf("[%ds-%ds] %s", a.StartSec, a.EndSec, a.Action))
		}
	}
	if len(directives) > 0 {
		parts = append(parts, "Timeline choreography directives: "+strings.Join(directives, "; "))
	} else if aiAuto || strings.EqualFold(motionMode, "auto") {
		parts = append(parts, "Subtle natural calm posture and gentle micro-expressions, lips gently closed, strictly NO text, NO subtitles")
	}
	return strings.Join(parts, ". "), matched
}

func parseAudioSegments(resp map[string]any) []audioSegSlice {
	raw, ok := resp["segments"].([]any)
	if !ok {
		return nil
	}
	out := make([]audioSegSlice, 0, len(raw))
	for i, item := range raw {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		idx := toInt(m["index"])
		if idx <= 0 {
			idx = i + 1
		}
		out = append(out, audioSegSlice{
			Index: idx, Path: toString(m["path"]),
			StartSec: toFloat(m["start_sec"]), EndSec: toFloat(m["end_sec"]), DurSec: toFloat(m["duration_sec"]),
		})
	}
	return out
}

func buildStylePrompt(style, custom string) string {
	base := "Silent closed-mouth studio portrait, natural calm posture, steady lighting, strictly NO text, NO subtitles, NO captions"
	if preset, ok := resolveExpressionStylePreset(style); ok && preset.SafeEnglish != "" {
		base = "Silent closed-mouth studio portrait, " + preset.SafeEnglish + ", steady lighting, strictly NO text, NO subtitles, NO captions"
	}
	if cleaned := sanitizeH3PromptExtra(custom); cleaned != "" {
		return base + ". " + cleaned
	}
	return base
}
