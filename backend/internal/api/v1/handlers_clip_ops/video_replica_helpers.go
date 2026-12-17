package handlers_clip_ops

import (
	"bytes"
	"context"
	"fmt"
	"image"
	_ "image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/srvor"
)

// extractKeyframesFromVideo 调用 media-worker /internal/v1/frames 抽取视频首尾与动作参考关键帧。
func extractKeyframesFromVideo(ctx context.Context, d *common.Deps, videoAbsPath string, maxFrames int) ([]srvor.FilePart, error) {
	if d == nil || d.Media == nil || strings.TrimSpace(videoAbsPath) == "" {
		return nil, fmt.Errorf("媒体侧车或源视频路径不可用")
	}
	if maxFrames <= 0 {
		maxFrames = 2
	}
	tmpDir, err := os.MkdirTemp("", "opc-kf-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)

	res, err := d.Media.ExtractFrames(ctx, map[string]any{
		"input_path":   videoAbsPath,
		"output_dir":   tmpDir,
		"mode":         "uniform",
		"max_frames":   maxFrames,
		"image_format": "png",
	})
	if err != nil {
		return nil, err
	}
	rawFrames, ok := res["frames"].([]any)
	if !ok || len(rawFrames) == 0 {
		return nil, fmt.Errorf("未从视频中提取到有效关键帧")
	}
	parts := make([]srvor.FilePart, 0, len(rawFrames))
	for i, rf := range rawFrames {
		m, ok := rf.(map[string]any)
		if !ok {
			continue
		}
		fp := strFromAny(m["path"])
		if fp == "" {
			continue
		}
		if b, rErr := os.ReadFile(fp); rErr == nil && len(b) > 0 {
			parts = append(parts, srvor.FilePart{
				Filename: fmt.Sprintf("motion_kf_%02d.png", i+1),
				Data:     b,
			})
		}
	}
	return parts, nil
}

// extractSegmentReferenceFrames 针对单段 [startSec, endSec] 抽取首帧与尾帧参考图（优先 Thumbnail 精准时间戳，失败回退 ExtractFrames）。
func extractSegmentReferenceFrames(ctx context.Context, d *common.Deps, videoAbsPath string, startSec, endSec float64) []srvor.FilePart {
	if d == nil || d.Media == nil || strings.TrimSpace(videoAbsPath) == "" {
		return nil
	}
	tmpDir, err := os.MkdirTemp("", "opc-segkf-*")
	if err != nil {
		return nil
	}
	defer os.RemoveAll(tmpDir)

	times := []float64{math.Max(0, startSec+0.05)}
	if endSec > startSec+0.4 {
		times = append(times, math.Max(startSec+0.1, endSec-0.05))
	}
	parts := make([]srvor.FilePart, 0, len(times))
	for i, ts := range times {
		outP := filepath.Join(tmpDir, fmt.Sprintf("seg_kf_%d.png", i+1))
		if _, tErr := d.Media.Thumbnail(ctx, videoAbsPath, outP, ts, 960); tErr == nil {
			if b, rErr := os.ReadFile(outP); rErr == nil && len(b) > 0 {
				parts = append(parts, srvor.FilePart{Filename: fmt.Sprintf("src_seg_kf_%d.png", i+1), Data: b})
			}
		}
	}
	if len(parts) > 0 {
		return parts
	}
	fallback, _ := extractKeyframesFromVideo(ctx, d, videoAbsPath, 2)
	return fallback
}

// trimAndMuxOriginalAudio 调 media-worker /internal/v1/video/concat 精准裁切对齐原片时长并无缝保留原音轨。
func trimAndMuxOriginalAudio(ctx context.Context, d *common.Deps, videoBytes []byte, targetDur float64, origAudioAbs string, keepAudio bool) ([]byte, bool) {
	if len(videoBytes) == 0 || d == nil || d.Media == nil {
		return videoBytes, false
	}
	tmpDir, err := os.MkdirTemp("", "opc-trimux-*")
	if err != nil {
		return videoBytes, false
	}
	defer os.RemoveAll(tmpDir)

	inPath := filepath.Join(tmpDir, "gen.mp4")
	outPath := filepath.Join(tmpDir, "aligned.mp4")
	if err := os.WriteFile(inPath, videoBytes, 0o600); err != nil {
		return videoBytes, false
	}
	req := map[string]any{
		"input_paths": []string{inPath},
		"output_path": outPath,
		"mode":        "concat",
	}
	if targetDur >= 0.5 {
		req["trim_durations"] = []float64{round3(targetDur)}
	}
	wantAudio := keepAudio && strings.TrimSpace(origAudioAbs) != ""
	if wantAudio {
		req["replace_audio_path"] = origAudioAbs
	} else if !keepAudio {
		req["mute"] = true
	}

	if _, err := d.Media.ConcatVideo(ctx, req); err == nil {
		if aligned, rErr := os.ReadFile(outPath); rErr == nil && len(aligned) > 0 {
			return aligned, wantAudio
		}
	}
	// 若原视频无音轨导致 replace_audio_path 失败，去掉音轨替换仅做精准时长裁切兜底
	if wantAudio {
		delete(req, "replace_audio_path")
		if _, err2 := d.Media.ConcatVideo(ctx, req); err2 == nil {
			if aligned, rErr := os.ReadFile(outPath); rErr == nil && len(aligned) > 0 {
				return aligned, false
			}
		}
	}
	return videoBytes, false
}

// cropPortraitImage 根据 portrait_crop（left_third / right_half / 1:1 / 3:4 / 9:16）对角色参考图做真实区域裁切。
func cropPortraitImage(raw []byte, cropMode string) []byte {
	mode := strings.ToLower(strings.TrimSpace(cropMode))
	if mode == "" || mode == "full" || len(raw) == 0 {
		return raw
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return raw
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 16 || h < 16 {
		return raw
	}
	var rect image.Rectangle
	switch mode {
	case "left_third":
		rect = image.Rect(b.Min.X, b.Min.Y, b.Min.X+w/3, b.Max.Y)
	case "right_half":
		rect = image.Rect(b.Min.X+w/2, b.Min.Y, b.Max.X, b.Max.Y)
	case "1:1", "3:4", "9:16":
		targetRatio := 1.0
		if mode == "3:4" {
			targetRatio = 3.0 / 4.0
		} else if mode == "9:16" {
			targetRatio = 9.0 / 16.0
		}
		cw, ch := w, h
		if float64(w)/float64(h) > targetRatio {
			cw = int(math.Round(float64(h) * targetRatio))
		} else {
			ch = int(math.Round(float64(w) / targetRatio))
		}
		x0 := b.Min.X + (w-cw)/2
		y0 := b.Min.Y + (h-ch)/2
		rect = image.Rect(x0, y0, x0+cw, y0+ch)
	default:
		return raw
	}
	dst := image.NewNRGBA(image.Rect(0, 0, rect.Dx(), rect.Dy()))
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			dst.Set(x-rect.Min.X, y-rect.Min.Y, img.At(x, y))
		}
	}
	var buf bytes.Buffer
	if png.Encode(&buf, dst) != nil {
		return raw
	}
	return buf.Bytes()
}
