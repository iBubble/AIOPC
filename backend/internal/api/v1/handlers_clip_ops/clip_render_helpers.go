package handlers_clip_ops

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/srvor"
)

func hasNonZhEnASRLang(langs string) bool {
	for _, p := range strings.Split(langs, ",") {
		switch strings.TrimSpace(strings.ToLower(p)) {
		case "", "zh", "en":
		default:
			return true
		}
	}
	return false
}

// extractTalkingSubtitlesMultiLang 执行口播 ASR（自动语音识别）抽取，针对多语种 translate-zh 直连 SubtitleURL 保留完整语种参数。
func extractTalkingSubtitlesMultiLang(
	ctx context.Context, d *common.Deps, srcPath, langs, promptTitle string,
) (map[string]any, error) {
	raw, err := os.ReadFile(srcPath)
	if err != nil {
		return nil, err
	}
	subURL := ""
	if d != nil && d.Config != nil {
		subURL = strings.TrimRight(strings.TrimSpace(d.Config.SRVOR.SubtitleURL), "/")
	}
	// srvor.Client.ExtractSubtitles 会收紧为 zh/en，多语种场景优先直连配置端点保留完整 langs
	if hasNonZhEnASRLang(langs) && subURL != "" {
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		if fw, wErr := mw.CreateFormFile("file", filepath.Base(srcPath)); wErr == nil {
			_, _ = fw.Write(raw)
		}
		_ = mw.WriteField("langs", langs)
		_ = mw.WriteField("word_timestamps", "true")
		if strings.TrimSpace(promptTitle) != "" {
			_ = mw.WriteField("prompt", promptTitle)
		}
		_ = mw.Close()

		req, reqErr := http.NewRequestWithContext(ctx, http.MethodPost, subURL+"/v1/subtitles/extract", &body)
		if reqErr == nil {
			req.Header.Set("Content-Type", mw.FormDataContentType())
			client := &http.Client{Timeout: 120 * time.Second}
			if resp, doErr := client.Do(req); doErr == nil {
				defer func() { _ = resp.Body.Close() }()
				respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
				if resp.StatusCode >= 200 && resp.StatusCode < 300 {
					var parsed map[string]any
					if jErr := json.Unmarshal(respBytes, &parsed); jErr == nil && parsed != nil {
						return parsed, nil
					}
				}
			}
		}
	}
	if d != nil && d.SRVOR != nil {
		return d.SRVOR.ExtractSubtitles(ctx, srvor.FilePart{Filename: filepath.Base(srcPath), Data: raw}, langs, promptTitle, true)
	}
	return nil, fmt.Errorf("ASR 服务未配置")
}

// cleanMasterFFmpegExport 使用纯 FFmpeg（经 Media.ConcatVideo 或本机 ffmpeg 命令）快速导出无字幕干净母版 MP4。
func cleanMasterFFmpegExport(
	ctx context.Context, d *common.Deps, cleanAbs, videoPath, imagePath, audioPath string,
	wDim, hDim int, fps, durSec float64,
) bool {
	if cleanAbs == "" {
		return false
	}
	_ = os.MkdirAll(filepath.Dir(cleanAbs), 0o755)
	if videoPath != "" {
		if d != nil && d.Media != nil {
			concatReq := map[string]any{
				"input_paths":   []string{videoPath},
				"output_path":   cleanAbs,
				"mode":          "concat",
				"crf":           20,
				"audio_declick": true,
			}
			if wDim > 0 && hDim > 0 {
				concatReq["target_width"] = wDim
				concatReq["target_height"] = hDim
			}
			if fps > 0 {
				concatReq["target_fps"] = fps
			}
			if audioPath != "" {
				concatReq["replace_audio_path"] = audioPath
			}
			if durSec > 0 {
				concatReq["trim_durations"] = []float64{durSec}
			}
			if _, err := d.Media.ConcatVideo(ctx, concatReq); err == nil {
				return true
			}
		}
		args := []string{"-y", "-i", videoPath}
		if audioPath != "" {
			args = append(args, "-i", audioPath, "-map", "0:v:0", "-map", "1:a:0")
		} else {
			args = append(args, "-map", "0:v:0", "-map", "0:a?")
		}
		if durSec > 0 {
			args = append(args, "-t", strconv.FormatFloat(durSec, 'f', 3, 64))
		}
		args = append(args, "-c:v", "libx264", "-preset", "veryfast", "-crf", "20", "-c:a", "aac", "-shortest", cleanAbs)
		return exec.CommandContext(ctx, "ffmpeg", args...).Run() == nil
	}
	if imagePath != "" {
		dur := durSec
		if dur <= 0 {
			dur = 5.0
		}
		args := []string{"-y", "-loop", "1", "-i", imagePath}
		if audioPath != "" {
			args = append(args, "-i", audioPath, "-shortest")
		}
		args = append(args, "-t", strconv.FormatFloat(dur, 'f', 3, 64))
		if wDim > 0 && hDim > 0 {
			args = append(args, "-vf", fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d", wDim, hDim, wDim, hDim))
		}
		if fps > 0 {
			args = append(args, "-r", strconv.FormatFloat(fps, 'f', 2, 64))
		}
		args = append(args, "-c:v", "libx264", "-tune", "stillimage", "-pix_fmt", "yuv420p", "-c:a", "aac", cleanAbs)
		return exec.CommandContext(ctx, "ffmpeg", args...).Run() == nil
	}
	return false
}

// stringSliceFromAny 将任意 JSON 数组或 []string 安全转换为去除空白的字符串切片，供快照复用回填。
func stringSliceFromAny(v any) []string {
	switch arr := v.(type) {
	case []string:
		out := make([]string, 0, len(arr))
		for _, s := range arr {
			if t := strings.TrimSpace(s); t != "" {
				out = append(out, t)
			}
		}
		return out
	case []any:
		out := make([]string, 0, len(arr))
		for _, item := range arr {
			if t := strings.TrimSpace(strFromAny(item)); t != "" {
				out = append(out, t)
			}
		}
		return out
	}
	return nil
}
