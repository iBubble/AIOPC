package handlers_avatar_audio

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"regexp"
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
	return recommendDurationByChars(text, "zh")
}

// recommendDurationByChars 按语种与字数智能推荐视频时长（对齐 5/8/10/15/20 秒档位，兼顾中文与外语）。
func recommendDurationByChars(text, langCode string) (recommendedSec int, estimatedSec float64) {
	cleaned := strings.TrimSpace(reMultiSpaces.ReplaceAllString(text, " "))
	chars := utf8.RuneCountInString(cleaned)
	if chars <= 0 {
		return 5, 5.0
	}
	low := strings.ToLower(strings.TrimSpace(langCode))
	isCJK := low == "" || low == "zh" || low == "zh-cn" || low == "chinese" ||
		low == "ja" || low == "japanese" || low == "ko" || low == "korean" ||
		low == "yue" || low == "cantonese"
	var est float64
	if isCJK {
		// 中文/日韩粤播报约 3.8 字/秒，预留 0.8s 起止呼吸空间
		est = float64(chars)/3.8 + 0.8
	} else {
		// 西文/拉丁/阿拉伯等按字符约 12 字符/秒，预留 1.8s 呼吸空间
		est = float64(chars)/12.0 + 1.8
	}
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

type dhLanguageSpec struct {
	Code        string
	EnglishName string
	Label       string
	TargetDesc  string
}

var supported11Languages = []dhLanguageSpec{
	{Code: "zh", EnglishName: "Chinese", Label: "中文（普通话）", TargetDesc: "Simplified Chinese (简体中文)"},
	{Code: "en", EnglishName: "English", Label: "英语 English", TargetDesc: "English"},
	{Code: "ja", EnglishName: "Japanese", Label: "日语 日本語", TargetDesc: "Japanese (日本語)"},
	{Code: "ko", EnglishName: "Korean", Label: "韩语 한국어", TargetDesc: "Korean (한국어)"},
	{Code: "yue", EnglishName: "Cantonese", Label: "粤语（粵語）", TargetDesc: "natural spoken Cantonese written in Traditional Chinese (粤语)"},
	{Code: "es", EnglishName: "Spanish", Label: "西班牙语 Español", TargetDesc: "Spanish (Español)"},
	{Code: "fr", EnglishName: "French", Label: "法语 Français", TargetDesc: "French (Français)"},
	{Code: "de", EnglishName: "German", Label: "德语 Deutsch", TargetDesc: "German (Deutsch)"},
	{Code: "pt", EnglishName: "Portuguese", Label: "葡萄牙语 Português", TargetDesc: "Portuguese (Português)"},
	{Code: "ru", EnglishName: "Russian", Label: "俄语 Русский", TargetDesc: "Russian (Русский)"},
	{Code: "ar", EnglishName: "Arabic", Label: "阿拉伯语 العربية", TargetDesc: "Arabic (العربية)"},
}

func resolveTranslationTargetName(lang string) (string, bool) {
	norm := strings.ToLower(strings.TrimSpace(lang))
	switch norm {
	case "zh", "zh-cn", "chinese", "中文", "普通话":
		return "Simplified Chinese (简体中文)", true
	case "en", "english", "英语", "英文":
		return "English", true
	case "ja", "jp", "japanese", "日语", "日文":
		return "Japanese (日本語)", true
	case "ko", "kr", "korean", "韩语", "韩文":
		return "Korean (한국어)", true
	case "yue", "zh-hk", "cantonese", "粤语", "广东话":
		return "natural spoken Cantonese written in Traditional Chinese (粤语)", true
	case "es", "spanish", "西班牙语":
		return "Spanish (Español)", true
	case "fr", "french", "法语", "法文":
		return "French (Français)", true
	case "de", "german", "德语", "德文":
		return "German (Deutsch)", true
	case "pt", "portuguese", "葡萄牙语":
		return "Portuguese (Português)", true
	case "ru", "russian", "俄语", "俄文":
		return "Russian (Русский)", true
	case "ar", "arabic", "阿拉伯语":
		return "Arabic (العربية)", true
	case "th", "thai", "泰语":
		return "Thai (ไทย)", true
	default:
		return "", false
	}
}

var (
	reDTagStrip      = regexp.MustCompile(`(?i)</?d>`)
	reTransFenceOpen = regexp.MustCompile(`(?is)^` + "```" + `(?:json|text|markdown)?\s*`)
	reTransFenceEnd  = regexp.MustCompile("(?is)\\s*```$")
	reTransPrefix    = regexp.MustCompile(`(?i)^(?:translation|translated dialogue|translated text|result|译文|翻译结果)\s*[:：]\s*`)
)

func normalizeTranslationSourceText(value string) string {
	s := reDTagStrip.ReplaceAllString(value, "")
	s = strings.NewReplacer("<", "《", ">", "》").Replace(s)
	s = reMultiSpaces.ReplaceAllString(strings.TrimSpace(s), " ")
	return strings.TrimSpace(s)
}

func buildDigitalHumanTranslationInstruction(text, targetLang string) (string, error) {
	source := normalizeTranslationSourceText(text)
	if source == "" {
		return "", errors.New("请输入需要翻译的数字人口播文字")
	}
	targetName, ok := resolveTranslationTargetName(targetLang)
	if !ok {
		return "", errors.New("不支持的数字人口播目标语言")
	}
	return fmt.Sprintf(`You are a professional audiovisual dialogue translator. Detect the source language and translate the following spoken dialogue into %s.

Rules:
- Output only the final translated dialogue. Do not output a label, explanation, quotation marks, Markdown, alternatives, romanization, pronunciation guide, or the source text.
- Use natural native spoken wording suitable for a presenter speaking directly to camera.
- Preserve the complete meaning, sentence order, numbers, punctuation intent, product names, brand names, and proper nouns such as AI-OPC.
- Do not add, omit, summarize, censor, or repeat information.
- If the dialogue is already in %s, return it unchanged.

Source dialogue:
%s`, targetName, targetName, source), nil
}

func cleanTranslationOutput(value string) string {
	s := strings.TrimSpace(value)
	s = reTransFenceOpen.ReplaceAllString(s, "")
	s = reTransFenceEnd.ReplaceAllString(s, "")
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}") {
		var parsed struct {
			Translation string `json:"translation"`
		}
		if json.Unmarshal([]byte(s), &parsed) == nil && strings.TrimSpace(parsed.Translation) != "" {
			s = strings.TrimSpace(parsed.Translation)
		}
	}
	s = strings.TrimSpace(reTransPrefix.ReplaceAllString(s, ""))
	for _, pair := range [][2]string{{`"`, `"`}, {"'", "'"}, {"“", "”"}, {"‘", "’"}} {
		if strings.HasPrefix(s, pair[0]) && strings.HasSuffix(s, pair[1]) && len(s) > len(pair[0])+len(pair[1]) {
			s = strings.TrimSpace(s[len(pair[0]) : len(s)-len(pair[1])])
			break
		}
	}
	return normalizeTranslationSourceText(s)
}

// translateIfForeign 当目标语种为外语（支持 11 语种含粤语/西语/德语/葡语等）时调用本地 Qwen3.8-27B 自动将口播稿译为自然口语台词。
func (h *Handler) translateIfForeign(ctx context.Context, text, targetLang string) (string, bool, error) {
	lang := strings.ToLower(strings.TrimSpace(targetLang))
	source := normalizeTranslationSourceText(text)
	if source == "" {
		return text, false, nil
	}
	if lang == "" || ((lang == "zh" || lang == "zh-cn" || lang == "chinese" || lang == "中文" || lang == "普通话") && containsCJK(source)) {
		return source, false, nil
	}
	if h.d == nil || h.d.SRVOR == nil {
		return source, false, nil
	}
	instruction, err := buildDigitalHumanTranslationInstruction(source, targetLang)
	if err != nil {
		// 未知语言编码兜底翻译提示
		instruction = fmt.Sprintf("你是专业短视频口播译者。仅输出翻译后的口播台词正文，不附加解释、引号或注释。\n\n请将以下口播台词翻译为%s：\n%s", targetLang, source)
	}
	temp := 0.2
	resp, err := h.d.SRVOR.ChatCompletions(ctx, srvor.ChatRequest{
		Model: "qwen3.8-27b",
		Messages: []srvor.ChatMessage{
			{Role: "system", Content: "You are a professional audiovisual dialogue translator. Output only the final translated dialogue with no commentary."},
			{Role: "user", Content: instruction},
		},
		Temperature:     &temp,
		MaxTokens:       4096,
		DisableThinking: true,
	}, false)
	if err != nil {
		return source, false, fmt.Errorf("调用 Qwen3.8 自动翻译失败: %w", err)
	}
	translated := cleanTranslationOutput(extractLLMText(resp))
	if translated == "" {
		return source, false, errors.New("Qwen3.8 翻译返回空内容")
	}
	return translated, translated != source, nil
}
