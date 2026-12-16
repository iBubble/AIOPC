package handlers_avatar_audio

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ai-opc/opc-server/internal/srvor"
)

// parseWAVDurationBytes 从标准 PCM WAV 头部解析音频时长秒数（当媒体侧车离线时作为可靠兜底）。
func parseWAVDurationBytes(b []byte) float64 {
	if len(b) < 44 || string(b[0:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return 0
	}
	var byteRate uint32
	var dataSize uint32
	pos := 12
	for pos+8 <= len(b) {
		chunkID := string(b[pos : pos+4])
		chunkLen := binary.LittleEndian.Uint32(b[pos+4 : pos+8])
		pos += 8
		if chunkID == "fmt " && chunkLen >= 16 && pos+16 <= len(b) {
			byteRate = binary.LittleEndian.Uint32(b[pos+8 : pos+12])
		} else if chunkID == "data" {
			dataSize = chunkLen
			break
		}
		step := int(chunkLen)
		if step%2 == 1 {
			step++
		}
		if step < 0 || pos+step > len(b) {
			break
		}
		pos += step
	}
	if byteRate == 0 || dataSize == 0 {
		return 0
	}
	return math.Round((float64(dataSize)/float64(byteRate))*1000) / 1000
}

func parseWAVDurationFile(path string) float64 {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	return parseWAVDurationBytes(b)
}

// probeDurationSec 通过 media-worker 探测媒体文件时长（秒），失败时回退 WAV 头解析。
func (h *Handler) probeDurationSec(ctx context.Context, absPath string, rawFallback []byte) float64 {
	if h.d != nil && h.d.Media != nil && absPath != "" {
		pCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		meta, err := h.d.Media.Probe(pCtx, absPath)
		cancel()
		if err == nil {
			if dur := toFloat(meta["duration_sec"]); dur > 0 {
				return dur
			}
		}
	}
	if len(rawFallback) > 0 {
		if dur := parseWAVDurationBytes(rawFallback); dur > 0 {
			return dur
		}
	}
	if absPath != "" {
		return parseWAVDurationFile(absPath)
	}
	return 0
}

// recommendDurationByText 根据口播台词字数智能推荐视频时长（对齐 5/8/10/15/20 秒档位）。
func recommendDurationByText(text string) (recommendedSec int, estimatedSec float64) {
	cleaned := strings.TrimSpace(text)
	chars := utf8.RuneCountInString(cleaned)
	if chars <= 0 {
		return 5, 5.0
	}
	// 中文播报约 3.8 字/秒，预留 0.8s 起止呼吸空间
	est := float64(chars)/3.8 + 0.8
	estimatedSec = math.Round(est*10) / 10
	switch {
	case est <= 5.5:
		return 5, estimatedSec
	case est <= 8.5:
		return 8, estimatedSec
	case est <= 11.0:
		return 10, estimatedSec
	case est <= 16.0:
		return 15, estimatedSec
	default:
		return 20, estimatedSec
	}
}

// alignFrames24FPS 按 24fps 模型时间步对齐帧数（遵循 4k+1 帧约束），返回对齐帧数与秒数。
func alignFrames24FPS(durationSec float64) (frames int, alignedSec float64) {
	if durationSec <= 0 {
		durationSec = 3.0
	}
	raw := int(math.Round(durationSec * 24.0))
	if raw < 25 {
		raw = 25
	}
	// 向上对齐至 4k+1 帧（常见视频扩散模型 4x 时序 VAE 约束）
	rem := (raw - 1) % 4
	if rem != 0 {
		raw += 4 - rem
	}
	return raw, math.Round((float64(raw)/24.0)*1000) / 1000
}

// translateIfForeign 当目标语种为外语时调用本地 Qwen3.8-27B 自动将中文台词译为自然口播稿。
func (h *Handler) translateIfForeign(ctx context.Context, text, targetLang string) (string, bool, error) {
	lang := strings.ToLower(strings.TrimSpace(targetLang))
	if lang == "" || lang == "zh" || lang == "zh-cn" || lang == "chinese" {
		return text, false, nil
	}
	langNames := map[string]string{
		"en": "自然流畅的英文", "ja": "自然地道的日文", "ko": "自然地道的韩文",
		"fr": "自然优雅的法文", "ru": "自然地道的俄文", "th": "自然口语化的泰文", "ar": "自然流畅的阿拉伯文",
	}
	label, ok := langNames[lang]
	if !ok {
		label = lang
	}
	if h.d == nil || h.d.SRVOR == nil {
		return text, false, nil
	}
	temp := 0.2
	resp, err := h.d.SRVOR.ChatCompletions(ctx, srvor.ChatRequest{
		Model: "qwen3.8-27b",
		Messages: []srvor.ChatMessage{
			{Role: "system", Content: "你是专业短视频口播译者。仅输出翻译后的口播台词正文，不附加解释、引号或注释。"},
			{Role: "user", Content: fmt.Sprintf("请将以下口播台词翻译为%s：\n%s", label, text)},
		},
		Temperature: &temp,
		MaxTokens:   1024,
	}, false)
	if err != nil {
		return text, false, fmt.Errorf("调用 Qwen3.8 自动翻译失败: %w", err)
	}
	if len(resp.Choices) == 0 || strings.TrimSpace(resp.Choices[0].Message.Content) == "" {
		return text, false, errors.New("Qwen3.8 翻译返回空内容")
	}
	return strings.TrimSpace(resp.Choices[0].Message.Content), true, nil
}
