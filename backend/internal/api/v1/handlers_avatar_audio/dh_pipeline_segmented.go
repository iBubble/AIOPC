package handlers_avatar_audio

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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
}

type audioSegSlice struct {
	Index    int
	Path     string
	StartSec float64
	EndSec   float64
	DurSec   float64
}

// runLongAudioPipeline 执行：音频智能切段 -> 逐段动作延续底片 + Lipsync 驱动 + SSE 分段进度 -> 无痕拼接并用原声完整覆盖音轨。
func (h *Handler) runLongAudioPipeline(ctx context.Context, claims *security.Claims, taskID string, opts longAudioPipelineOpts) (*assetInfo, int, error) {
	if opts.SegmentSec <= 0 {
		opts.SegmentSec = 7.0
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

	h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusRunning, 8, 0, 0, "正在智能切分长音频段落", "", "", nil)
	segDir := filepath.Join(workDir, "audio_segs")
	segResp, err := h.d.Media.SegmentAudio(ctx, map[string]any{
		"input_path": opts.AudioPath, "output_dir": segDir,
		"segment_sec": opts.SegmentSec, "mode": "silence", "sample_rate": 16000, "channels": 1,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("长音频切段失败: %w", err)
	}
	segs := parseAudioSegments(segResp)
	if len(segs) == 0 {
		return nil, 0, errors.New("长音频切段结果为空")
	}
	total := len(segs)
	for _, s := range segs {
		h.upsertTaskSegment(context.Background(), taskID, s.Index, queue.StatusQueued, s.StartSec, s.EndSec, "", "", nil)
	}
	h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusSegmented, 12, 0, total, fmt.Sprintf("第 0/%d 段 · 分段采样", total), "", "", nil)

	curImgPath := opts.ImagePath
	curImgBytes := opts.ImageBytes
	clipPaths := make([]string, 0, total)
	stylePrompt := buildStylePrompt(opts.PerformanceStyle, opts.PerformancePrompt)

	for i, seg := range segs {
		if ctx.Err() != nil {
			return nil, total, ctx.Err()
		}
		h.upsertTaskSegment(context.Background(), taskID, seg.Index, queue.StatusRunning, seg.StartSec, seg.EndSec, "", "", nil)
		baseClip := filepath.Join(workDir, fmt.Sprintf("base_%04d.mp4", seg.Index))
		if err := h.buildBaseDriverVideo(ctx, curImgPath, curImgBytes, stylePrompt, seg.DurSec, opts.Width, opts.Height, opts.FPS, opts.FixedCamera, baseClip); err != nil {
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
		lipRes, err := h.d.SRVOR.ProcessLipsync(ctx, srvor.FilePart{Filename: filepath.Base(baseClip), Data: baseBytes}, vocalsPart, opts.LipsyncMode, 0, true)
		if err != nil {
			h.upsertTaskSegment(context.Background(), taskID, seg.Index, queue.StatusFailed, seg.StartSec, seg.EndSec, "", err.Error(), nil)
			return nil, total, fmt.Errorf("第 %d/%d 段口型驱动失败: %w", seg.Index, total, err)
		}
		finalClip := filepath.Join(workDir, fmt.Sprintf("lip_%04d.mp4", seg.Index))
		segMeta := map[string]any{"lipsync_mode": opts.LipsyncMode}
		if lipRes.IsBinary && len(lipRes.BinaryData) > 0 {
			if err := os.WriteFile(finalClip, lipRes.BinaryData, 0o600); err != nil {
				return nil, total, err
			}
			// 非固定镜头时抽取当前段尾帧作为下一段动作延续起帧
			if !opts.FixedCamera && i < total-1 {
				if lf, lfErr := h.d.SRVOR.ExtractLastFrame(ctx, srvor.FilePart{Filename: filepath.Base(finalClip), Data: lipRes.BinaryData}); lfErr == nil && lf.IsBinary && len(lf.BinaryData) > 0 {
					nextFrame := filepath.Join(workDir, fmt.Sprintf("last_%04d.png", seg.Index))
					if os.WriteFile(nextFrame, lf.BinaryData, 0o600) == nil {
						curImgPath, curImgBytes = nextFrame, lf.BinaryData
					}
				}
			}
		} else {
			// 上游返回静音/无人脸跳过 JSON 时保留底片确保全片不断链
			finalClip = baseClip
			segMeta["lipsync_skipped"] = true
			segMeta["lipsync_notice"] = lipRes.JSONPayload
		}
		clipPaths = append(clipPaths, finalClip)
		pct := 12 + int(float64(seg.Index)/float64(total)*72.0)
		h.upsertTaskSegment(context.Background(), taskID, seg.Index, queue.StatusCompleted, seg.StartSec, seg.EndSec, "", "", segMeta)
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusSegmented, pct, seg.Index, total, fmt.Sprintf("第 %d/%d 段 · 分段采样", seg.Index, total), "", "", nil)
	}

	h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusRunning, 88, total, total, "正在无痕拼接并覆盖完整原声音轨", "", "", nil)
	mergedPath := filepath.Join(workDir, "merged_original_audio.mp4")
	concatReq := map[string]any{
		"input_paths":        clipPaths,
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
	if opts.TargetUpscaleRes != "" {
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusRunning, 93, total, total, "正在执行分辨率画质增强", "", "", nil)
		upPath := filepath.Join(workDir, "upscaled.mp4")
		if _, uErr := h.d.Media.Upscale(ctx, map[string]any{
			"input_path": mergedPath, "output_path": upPath, "target_resolution": opts.TargetUpscaleRes,
		}); uErr == nil {
			finalOut = upPath
		}
	}

	asset, err := h.registerExistingFileAsset(context.Background(), claims, "video", "digital_human", finalOut, "digital_human_"+taskID+".mp4", "video/mp4", map[string]any{
		"segments_total": total, "lipsync_mode": opts.LipsyncMode,
		"fixed_camera": opts.FixedCamera, "original_audio_preserved": true,
		"engine": defaultStr(opts.EngineLabel, "kungong_segmented_lipsync"),
	})
	return asset, total, err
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
	base := "Studio portrait talking presenter, natural expression, steady lighting, realistic lip motion"
	switch strings.ToLower(strings.TrimSpace(style)) {
	case "passionate", "热情观点讲解", "enthusiastic":
		base = "Expressive passionate studio presenter explaining viewpoints with lively natural facial expression"
	case "calm", "自然沉稳口播":
		base = "Calm confident studio presenter delivering clear steady speech with subtle head nods"
	}
	if strings.TrimSpace(custom) != "" {
		return base + ". " + strings.TrimSpace(custom)
	}
	return base
}
