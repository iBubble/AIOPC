package handlers_avatar_audio

import (
	"context"
	"fmt"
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

const musicFolkTranslationRulesPrompt = "CRITICAL Chinese/orchestral instrument rules (MUST preserve verbatim if present in source): 古筝=guzheng (NEVER write guqin), 古琴=guqin (NEVER write guzheng), 堂鼓=Chinese tanggu barrel drum (NEVER write taiko), 琵琶=pipa, 二胡=erhu, 圆号=French horn, 箫/洞箫=xiao."

type folkInstrumentRule struct {
	Keyword       string
	RequiredToken string
	ForbiddenWord string
	IssueMessage  string
}

var musicFolkInstrumentRules = []folkInstrumentRule{
	{Keyword: "古筝", RequiredToken: "guzheng", ForbiddenWord: "guqin", IssueMessage: "「古筝」必须翻译为 guzheng，严禁写成 guqin"},
	{Keyword: "古琴", RequiredToken: "guqin", ForbiddenWord: "guzheng", IssueMessage: "「古琴」必须保留为 guqin，严禁写成 guzheng"},
	{Keyword: "堂鼓", RequiredToken: "tanggu", ForbiddenWord: "taiko", IssueMessage: "「堂鼓」必须翻译为 Chinese tanggu barrel drum，严禁写成日式太鼓 taiko"},
	{Keyword: "琵琶", RequiredToken: "pipa", IssueMessage: "「琵琶」必须保留/翻译为 pipa"},
	{Keyword: "二胡", RequiredToken: "erhu", IssueMessage: "「二胡」必须保留/翻译为 erhu"},
	{Keyword: "圆号", RequiredToken: "french horn", IssueMessage: "「圆号」必须翻译为 French horn"},
	{Keyword: "洞箫", RequiredToken: "xiao", ForbiddenWord: "shakuhachi", IssueMessage: "「洞箫」必须翻译为 xiao，严禁写成 shakuhachi"},
}

// findMusicInstrumentViolations 对齐 music-caption.cjs 民乐译名守卫：检查输入中的指定乐器在译文中是否遗漏或误译。
func findMusicInstrumentViolations(source, output string) []string {
	src := strings.TrimSpace(source)
	out := strings.ToLower(strings.TrimSpace(output))
	if src == "" || out == "" {
		return nil
	}
	issues := make([]string, 0)
	for _, r := range musicFolkInstrumentRules {
		if !strings.Contains(src, r.Keyword) {
			continue
		}
		if r.ForbiddenWord != "" && regexp.MustCompile(`(?i)\b`+regexp.QuoteMeta(r.ForbiddenWord)+`\b`).MatchString(out) {
			issues = append(issues, r.IssueMessage)
			continue
		}
		if !strings.Contains(out, r.RequiredToken) {
			issues = append(issues, r.IssueMessage)
		}
	}
	if strings.Contains(src, "箫") && !strings.Contains(src, "洞箫") && !strings.Contains(out, "xiao") {
		issues = append(issues, "「箫」必须保留/翻译为 xiao")
	}
	return issues
}

// fixMusicInstrumentOutputDeterministic 当二次自纠仍存在违例时，兜底修复错误译名或补全缺失中国民乐术语。
func fixMusicInstrumentOutputDeterministic(source, output string) string {
	out := strings.TrimSpace(output)
	for _, r := range musicFolkInstrumentRules {
		if !strings.Contains(source, r.Keyword) {
			continue
		}
		if r.ForbiddenWord != "" {
			reForbid := regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(r.ForbiddenWord) + `\b`)
			repl := r.RequiredToken
			if r.Keyword == "堂鼓" {
				repl = "Chinese tanggu barrel drum"
			}
			out = reForbid.ReplaceAllString(out, repl)
		}
		if !strings.Contains(strings.ToLower(out), r.RequiredToken) {
			token := r.RequiredToken
			if r.Keyword == "堂鼓" {
				token = "Chinese tanggu barrel drum"
			} else if r.Keyword == "圆号" {
				token = "French horn"
			}
			if out == "" {
				out = token
			} else {
				out = out + ", " + token
			}
		}
	}
	if strings.Contains(source, "箫") && !strings.Contains(strings.ToLower(out), "xiao") {
		if out == "" {
			out = "xiao"
		} else {
			out = out + ", xiao"
		}
	}
	return out
}

// refineInstrumentalStyleWithLLM 对仍含中文或过长的纯音乐标签执行一次 10s 极速 Qwen3.8 提炼（含民乐守卫二次自纠），转换为紧凑纯英文器乐标签；任何失败均回退规则结果。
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
	sysContent := "You are a YuE2-3B instrumental music tag compressor. Translate and condense the user's music style description into ONE single compact line of comma-separated English instrumental tags (genre, BPM, lead instruments, mood, mix reverb; <= 180 chars). Strictly NO markdown, NO bullet points, NO explanations, and strictly FORBID any vocal-related words (vocal, vocals, voice, singer, singing, choir, rap, humming, lyrics). " + musicFolkTranslationRulesPrompt
	resp, err := h.d.SRVOR.ChatCompletions(llmCtx, srvor.ChatRequest{
		Model: "qwen3.8-27b",
		Messages: []srvor.ChatMessage{
			{Role: "system", Content: sysContent},
			{Role: "user", Content: cleaned},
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
	if issues := findMusicInstrumentViolations(cleaned, txt); len(issues) > 0 {
		fixTemp := 0.1
		fixPrompt := fmt.Sprintf("Previous output violated instrument rules:\n- %s\nFix ONLY those errors in one single comma-separated line of English tags without vocals. Source: %s", strings.Join(issues, "\n- "), cleaned)
		if resp2, err2 := h.d.SRVOR.ChatCompletions(llmCtx, srvor.ChatRequest{
			Model: "qwen3.8-27b",
			Messages: []srvor.ChatMessage{
				{Role: "system", Content: sysContent},
				{Role: "user", Content: cleaned},
				{Role: "assistant", Content: txt},
				{Role: "user", Content: fixPrompt},
			},
			Temperature:     &fixTemp,
			MaxTokens:       512,
			DisableThinking: true,
		}, false); err2 == nil {
			if txt2 := sanitizeInstrumentalStyle(extractLLMText(resp2)); txt2 != "" {
				txt = txt2
			}
		}
		if len(findMusicInstrumentViolations(cleaned, txt)) > 0 {
			txt = sanitizeInstrumentalStyle(fixMusicInstrumentOutputDeterministic(cleaned, txt))
		}
	}
	return txt
}
