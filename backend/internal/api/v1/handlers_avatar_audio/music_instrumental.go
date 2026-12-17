package handlers_avatar_audio

import (
	"context"
	"encoding/binary"
	"math"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ai-opc/opc-server/internal/srvor"
)

const (
	instrumentalPolishPrefix = "instrumental, purely instrumental, no vocals, no singing, background music"
	instrumentalGenPrefix    = "instrumental, purely instrumental, no vocals, no singing, no voice, bgm"
	instrumentalRetryPrefix  = "purely instrumental, no vocals, no singing, no humming, no voice, no choir, solo instruments only"
	vocalRMSThresholdDBFS    = -26.0
)

var (
	reStyleCodeFence    = regexp.MustCompile("(?s)```[a-zA-Z0-9_-]*\\s*|```")
	reStyleLineLead     = regexp.MustCompile(`^\s*(?:#{1,6}\s*|[*\-•·]+\s*|\d+[.、)）]\s*)`)
	reStyleSegSplit     = regexp.MustCompile(`[\r\n,;，；。]+`)
	reMultiSpaces       = regexp.MustCompile(`\s{2,}`)
	reEmptyParens       = regexp.MustCompile(`\(\s*\)|（\s*）|\[\s*\]`)
	reInstGenericPhrase = regexp.MustCompile(`(?i)\b(?:purely\s+instrumental|instrumental\s+only|instrumental|no\s+vocals?|no\s+singing|no\s+humming|no\s+voice|no\s+choir|without\s+vocals?|background\s+music|solo\s+instruments?\s+only|bgm)\b`)
	reEngVocalTerms     = regexp.MustCompile(`(?i)\b(?:(?:female|male|lead|backing|background|ethereal|soft|warm|clear|airy|breathy|chorus|opera|sweet|deep|raspy)\s+)*(?:vocals?|vocalists?|singers?|singing|sung|voices?|choirs?|rapping|rapper|rap|spoken\s+word|humming|lyrics?|a\s*cappella|acapella|falsetto|soprano|tenor|baritone)\b`)
	reDanglingJoiners   = regexp.MustCompile(`(?i)^(?:\s*(?:with|and|or|feat\.?|featuring|by|of|for)\b\s*)+|(?:\s*\b(?:with|and|or|feat\.?|featuring|by|of|for)\s*)+$`)
)

// zhVocalKeywords 覆盖中文曲风描述中常见的人声/唱腔关键词（命中即视为人声描述）。
var zhVocalKeywords = []string{
	"人声质感", "若需人声", "如需人声", "空灵女声", "清澈女声", "温柔女声", "甜美女声",
	"磁性男声", "低沉男声", "浑厚男声", "男声", "女声", "人声", "气声", "唱腔",
	"独唱", "合唱", "说唱", "吟唱", "哼唱", "主唱", "伴唱", "清唱", "歌喉", "歌声", "声线", "嗓音", "声乐",
}

// normalizeMusicCoT 将前端传入的 cot 参数归一到上游 YuE2 合法枚举值："full" | "melody" | "off"。
func normalizeMusicCoT(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "full":
		return "full"
	case "melody":
		return "melody"
	case "off", "none":
		return "off"
	default:
		return "full"
	}
}

// calcMusicMaxNewTokens 按 YuE2 VAE 实测帧率（48000 / 1920 = 25 tokens/秒）换算目标 token 上限，附加 3 秒缓冲并钳位在 [450, 9000]。
func calcMusicMaxNewTokens(durationSec int) int {
	tokens := durationSec*25 + 75
	if tokens < 450 {
		return 450
	}
	if tokens > 9000 {
		return 9000
	}
	return tokens
}

// stripStyleMarkdownSingleLine 清除 LLM 偶发输出的 Markdown 粗体、代码块、分点列表与换行，折叠为单行紧凑标签。
func stripStyleMarkdownSingleLine(raw string) string {
	s := reStyleCodeFence.ReplaceAllString(strings.TrimSpace(raw), "")
	s = strings.NewReplacer("**", "", "__", "", "`", "").Replace(s)
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	cleaned := make([]string, 0, len(lines))
	for _, ln := range lines {
		ln = strings.TrimSpace(reStyleLineLead.ReplaceAllString(ln, ""))
		ln = strings.Trim(ln, `"'“”`)
		if ln != "" {
			cleaned = append(cleaned, ln)
		}
	}
	out := strings.Join(cleaned, ", ")
	out = reMultiSpaces.ReplaceAllString(out, " ")
	return strings.Trim(strings.TrimSpace(out), ",，;；")
}

func containsZhVocalKeyword(s string) bool {
	for _, kw := range zhVocalKeywords {
		if strings.Contains(s, kw) {
			return true
		}
	}
	return false
}

func containsCJK(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

// sanitizeInstrumentalStyle 彻底剔除 Markdown 及所有中英文人声/唱腔句段与词汇，返回干净的纯器乐核心标签。
func sanitizeInstrumentalStyle(style string) string {
	s := reStyleCodeFence.ReplaceAllString(strings.TrimSpace(style), "")
	s = strings.NewReplacer("**", "", "__", "", "`", "").Replace(s)
	parts := reStyleSegSplit.Split(s, -1)
	seen := make(map[string]struct{}, len(parts))
	out := make([]string, 0, len(parts))
	for _, seg := range parts {
		seg = strings.TrimSpace(reStyleLineLead.ReplaceAllString(seg, ""))
		if seg == "" {
			continue
		}
		// 若带冒号的标签标题本身为人声字段（如「人声质感：无（纯器乐）或 空灵女声」），整段移除。
		if idx := strings.IndexAny(seg, ":："); idx >= 0 {
			label := strings.TrimSpace(seg[:idx])
			if containsZhVocalKeyword(label) || reEngVocalTerms.MatchString(label) {
				continue
			}
			val := strings.TrimSpace(seg[idx+1:])
			if val != "" {
				seg = val
			}
		}
		if containsZhVocalKeyword(seg) {
			// 若为无冒号的顿号列举（如「古筝、空灵女声、长笛」），逐项筛除人声项保留纯乐器。
			if strings.Contains(seg, "、") && !strings.ContainsAny(seg, ":：") {
				subs := strings.Split(seg, "、")
				kept := make([]string, 0, len(subs))
				for _, sub := range subs {
					sub = strings.TrimSpace(sub)
					if sub != "" && !containsZhVocalKeyword(sub) {
						kept = append(kept, sub)
					}
				}
				if len(kept) == 0 {
					continue
				}
				seg = strings.Join(kept, "、")
			} else {
				continue
			}
		}
		seg = reInstGenericPhrase.ReplaceAllString(seg, "")
		seg = reEngVocalTerms.ReplaceAllString(seg, "")
		seg = strings.NewReplacer("纯器乐", "", "纯音乐", "", "无人声", "").Replace(seg)
		seg = reEmptyParens.ReplaceAllString(seg, "")
		seg = reMultiSpaces.ReplaceAllString(seg, " ")
		seg = strings.TrimSpace(seg)
		seg = reDanglingJoiners.ReplaceAllString(seg, "")
		seg = strings.Trim(strings.TrimSpace(seg), ",，;；:：、/- ")
		if seg == "" || seg == "无" || strings.EqualFold(seg, "none") || strings.EqualFold(seg, "no") {
			continue
		}
		key := strings.ToLower(seg)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, seg)
	}
	return strings.Join(out, ", ")
}

func formatInstrumentalPolishStyle(core string) string {
	c := sanitizeInstrumentalStyle(core)
	if c == "" {
		c = "ambient cinematic arrangement"
	}
	return instrumentalPolishPrefix + ", " + c
}

func formatInstrumentalGenStyle(core string) string {
	c := sanitizeInstrumentalStyle(core)
	if c == "" {
		c = "ambient cinematic arrangement"
	}
	return instrumentalGenPrefix + ", " + c
}

func formatInstrumentalRetryStyle(core string) string {
	c := sanitizeInstrumentalStyle(core)
	if c == "" {
		c = "ambient cinematic strings, piano, warm reverb"
	}
	return instrumentalRetryPrefix + ", " + c
}

// refineInstrumentalStyleWithLLM 对仍含中文或过长的纯音乐标签执行一次 10s 极速 Qwen3.8 提炼，转换为紧凑纯英文器乐标签；任何失败均回退规则结果。
func (h *Handler) refineInstrumentalStyleWithLLM(ctx context.Context, cleaned string) string {
	if h == nil || h.d == nil || h.d.SRVOR == nil {
		return cleaned
	}
	if !containsCJK(cleaned) && utf8.RuneCountInString(cleaned) <= 120 {
		return cleaned
	}
	llmCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	temp := 0.2
	resp, err := h.d.SRVOR.ChatCompletions(llmCtx, srvor.ChatRequest{
		Model: "qwen3.8-27b",
		Messages: []srvor.ChatMessage{
			{
				Role: "system",
				Content: "You are a YuE2-3B instrumental music tag compressor. Translate and condense the user's music style description into ONE single compact line of comma-separated English instrumental tags (genre, BPM, lead instruments, mood, mix reverb; <= 180 chars). Strictly NO markdown, NO bullet points, NO explanations, and strictly FORBID any vocal-related words (vocal, vocals, voice, singer, singing, choir, rap, humming, lyrics).",
			},
			{
				Role:    "user",
				Content: cleaned,
			},
		},
		Temperature:     &temp,
		MaxTokens:       512,
		DisableThinking: true,
	}, false)
	if err != nil {
		return cleaned
	}
	txt := sanitizeInstrumentalStyle(extractLLMText(resp))
	if txt == "" {
		return cleaned
	}
	return txt
}

// computeWAVRMSdBFS 计算 WAV 音频的均方根能量（RMS dBFS），支持标准 16-bit PCM 与 32-bit IEEE float WAV。
func computeWAVRMSdBFS(wav []byte) (float64, bool) {
	if len(wav) <= 44 || string(wav[0:4]) != "RIFF" || string(wav[8:12]) != "WAVE" {
		return 0, false
	}
	audioFormat := uint16(1)
	bitsPerSample := uint16(16)
	var pcm []byte

	// 安全扫描 RIFF 子块以定位 fmt 与 data（兼容扩展元数据头）
	offset := 12
	for offset+8 <= len(wav) {
		chunkID := string(wav[offset : offset+4])
		chunkSize := int(binary.LittleEndian.Uint32(wav[offset+4 : offset+8]))
		dataStart := offset + 8
		if chunkSize < 0 || dataStart > len(wav) {
			break
		}
		dataEnd := dataStart + chunkSize
		if dataEnd > len(wav) {
			dataEnd = len(wav)
		}
		switch chunkID {
		case "fmt ":
			if dataEnd-dataStart >= 16 {
				audioFormat = binary.LittleEndian.Uint16(wav[dataStart : dataStart+2])
				bitsPerSample = binary.LittleEndian.Uint16(wav[dataStart+14 : dataStart+16])
			}
		case "data":
			pcm = wav[dataStart:dataEnd]
		}
		step := chunkSize
		if step%2 == 1 {
			step++
		}
		offset = dataStart + step
	}
	if len(pcm) == 0 {
		pcm = wav[44:]
	}

	var sumSq float64
	var samples int
	if audioFormat == 3 && bitsPerSample == 32 {
		n := len(pcm) / 4
		for i := 0; i < n; i++ {
			v := float64(math.Float32frombits(binary.LittleEndian.Uint32(pcm[i*4 : i*4+4])))
			sumSq += v * v
		}
		samples = n
	} else {
		n := len(pcm) / 2
		for i := 0; i < n; i++ {
			s := int16(binary.LittleEndian.Uint16(pcm[i*2 : i*2+2]))
			v := float64(s) / 32768.0
			sumSq += v * v
		}
		samples = n
	}
	if samples == 0 {
		return 0, false
	}
	rms := math.Sqrt(sumSq / float64(samples))
	if rms <= 1e-6 {
		return -120.0, true
	}
	db := 20.0 * math.Log10(rms)
	return math.Round(db*100) / 100, true
}

// measureVocalRMSdBFS 调用 :29110/v1/voices/separate-vocals 分离人声轨并测算 RMS dBFS，任何上游异常不阻断主流程。
func (h *Handler) measureVocalRMSdBFS(ctx context.Context, audioBytes []byte, outFmt string) (float64, bool) {
	if h == nil || h.d == nil || h.d.SRVOR == nil || len(audioBytes) == 0 {
		return 0, false
	}
	ext := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(outFmt)), ".")
	if ext == "" {
		ext = "mp3"
	}
	sepCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	res, err := h.d.SRVOR.SeparateVocals(sepCtx, srvor.FilePart{
		Filename: "instrumental_check." + ext,
		Data:     audioBytes,
	})
	if err != nil || res == nil || !res.IsBinary || len(res.BinaryData) <= 44 {
		return 0, false
	}
	return computeWAVRMSdBFS(res.BinaryData)
}
