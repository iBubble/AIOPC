package handlers_avatar_audio

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

type matchActionClipInput struct {
	Text     string  `json:"text"`
	Start    float64 `json:"start"`
	End      float64 `json:"end"`
	StartSec float64 `json:"start_sec"`
	EndSec   float64 `json:"end_sec"`
}

var (
	reMultiLangClauseSplit = regexp.MustCompile(`([^\n。！？；，、?!;،؟.]+[。！？；，、?!;،؟.]*)`)
	reCTAKeywords          = regexp.MustCompile(`(?i)留言|试试|加入|联系我|下单|请关注|subscribe|join\s+us|comment|follow`)
	reGreetingKeywords     = regexp.MustCompile(`(?i)大家好|你好|欢迎|\bhello\b|\bwelcome\b|こんにちは|안녕하세요|bonjour|привет|สวัสดี|مرحبا`)
	reQuestionKeywords     = regexp.MustCompile(`(?i)[?？؟]|为什么|怎么|是不是|如何|\b(?:why|how|what)\b|なぜ|どう|왜|어떻게|pourquoi|comment|почему|как|ทำไม|อย่างไร|لماذا|كيف`)
	reHighlightKeywords    = regexp.MustCompile(`(?i)关键|重点|核心|优势|只需|节省|提升|最重要|\b(?:only|benefit|key|important|core)\b|重要|ポイント|핵심|중요|clé|essentiel|важно|ключев|สำคัญ|مهم|رئيسي`)
	reContrastKeywords     = regexp.MustCompile(`(?i)但是|然而|不过|其实|\b(?:but|however|actually)\b|しかし|でも|하지만|그러나|mais|cependant|но|однако|แต่|لكن`)
	reNoHandsForbidden     = regexp.MustCompile(`(?i)手|臂|掌|挥|指向|比划|比画|握拳|摊开|抱胸|鼓掌|\b(?:hand|hands|arm|arms|finger|palm|wave)\b`)
	reActionHallucination  = regexp.MustCompile(`(?i)运镜|推镜|拉镜|镜头拉|镜头推|切换镜头|摇镜|特写镜头|字幕|花字|转场|特效|说出|念出|台词|旁白|动作停顿|无动作|保持不动|双手|跳跃|起身|转身|走路|迈步|蹲下|\b(?:camera|zoom|pan|subtitle|caption|jump)\b`)
)

func hasWordOrDigit(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

func spokenRuneWeight(s string) int {
	cnt := 0
	for _, r := range s {
		if !unicode.IsSpace(r) && !unicode.IsPunct(r) {
			cnt++
		}
	}
	return cnt + 1
}

// buildClipScriptLines 根据分段实测边界 clips 按目标总时长比例校准，并在段内按多语种标点与有效字重切分台词行。
func buildClipScriptLines(clips []matchActionClipInput, totalDuration float64) ([]whisperLine, float64, error) {
	if len(clips) == 0 || len(clips) > 1000 {
		return nil, 0, errors.New("请提供有效的分段口播文案（1~1000 段）")
	}
	type normClip struct {
		text       string
		start, end float64
	}
	normed := make([]normClip, 0, len(clips))
	var maxEnd, lastEnd float64
	totalChars := 0
	for _, c := range clips {
		s := c.Start
		if s == 0 && c.StartSec > 0 {
			s = c.StartSec
		}
		e := c.End
		if e == 0 && c.EndSec > 0 {
			e = c.EndSec
		}
		if totalChars += len([]rune(c.Text)); totalChars > 30000 || math.IsNaN(s) || math.IsNaN(e) || s < 0 || s < lastEnd-0.05 || e <= s {
			return nil, 0, errors.New("文案片段与配音时间边界不匹配")
		}
		if s < lastEnd {
			s = lastEnd
		}
		lastEnd = e
		if e > maxEnd {
			maxEnd = e
		}
		normed = append(normed, normClip{text: c.Text, start: s, end: e})
	}
	targetDur := totalDuration
	if targetDur <= 0 {
		targetDur = maxEnd
	}
	if targetDur <= 0 || targetDur > 3600 {
		return nil, 0, errors.New("请提供不超过 60 分钟的有效配音时长")
	}
	scale := 1.0
	if maxEnd > 0 && math.Abs(maxEnd-targetDur) > 0.05 {
		scale = targetDur / maxEnd
	}
	lines := make([]whisperLine, 0, len(normed)*2)
	for _, nc := range normed {
		cs, ce := nc.start*scale, nc.end*scale
		if ce > targetDur {
			ce = targetDur
		}
		if ce <= cs {
			continue
		}
		var phrases []string
		for _, rawRow := range strings.Split(nc.text, "\n") {
			for _, seg := range reMultiLangClauseSplit.FindAllString(strings.TrimSpace(rawRow), -1) {
				if p := strings.TrimSpace(seg); p != "" && hasWordOrDigit(p) {
					phrases = append(phrases, p)
				}
			}
		}
		if len(phrases) == 0 && hasWordOrDigit(nc.text) {
			phrases = []string{strings.TrimSpace(nc.text)}
		}
		if len(phrases) == 0 {
			continue
		}
		weights := make([]int, len(phrases))
		totalW := 0
		for i, p := range phrases {
			weights[i] = spokenRuneWeight(p)
			totalW += weights[i]
		}
		acc := 0
		for i, p := range phrases {
			b := cs + (ce-cs)*float64(acc)/float64(totalW)
			acc += weights[i]
			e := cs + (ce-cs)*float64(acc)/float64(totalW)
			lines = append(lines, whisperLine{
				LineID: fmt.Sprintf("L%02d", len(lines)+1),
				Text:   p,
				Start:  math.Round(b*1000) / 1000,
				End:    math.Round(e*1000) / 1000,
			})
		}
	}
	if len(lines) == 0 || len(lines) > 2000 {
		return nil, 0, errors.New("请检查口播文案内容和分段数量")
	}
	return lines, targetDur, nil
}

// scoreActionEmphasis 执行 8 语种（中/英/日/韩/法/俄/泰/阿）4 级情感优先级打分并返回本地规则动作建议。
func scoreActionEmphasis(text string, hands bool) (int, string) {
	if reCTAKeywords.MatchString(text) {
		if hands {
			return 4, "微笑看向镜头，单手掌心向上轻轻示意后收回"
		}
		return 4, "目光回到镜头，微笑并轻轻点头"
	}
	if reGreetingKeywords.MatchString(text) {
		return 4, "看向镜头，微笑着轻点头一次"
	}
	if reQuestionKeywords.MatchString(text) {
		return 3, "看向镜头，眉毛轻轻上扬，短暂停留"
	}
	if reHighlightKeywords.MatchString(text) {
		if hands {
			return 3, "单手在身前小幅展开，停顿后自然收回"
		}
		return 3, "目光坚定，缓慢点头一次"
	}
	if reContrastKeywords.MatchString(text) {
		return 3, "头部轻微侧倾，视线随即回到镜头"
	}
	return 0, ""
}

// parseLLMActionSuggestions 解析并严格校验模型仅返回 {line_id, text} 的动作建议，非法格式返回 false 触发降级。
func parseLLMActionSuggestions(raw string, batch []whisperLine) (map[string]string, bool) {
	txt := strings.TrimSpace(reStyleCodeFence.ReplaceAllString(raw, ""))
	if txt == "" {
		return nil, false
	}
	validIDs := make(map[string]bool, len(batch))
	for _, ln := range batch {
		validIDs[ln.LineID] = true
	}
	type rawCue struct {
		LineID string `json:"line_id"`
		Text   string `json:"text"`
	}
	var cues []rawCue
	var wrap struct {
		Actions []rawCue `json:"actions"`
	}
	if objStart := strings.Index(txt, "{"); objStart >= 0 {
		if objEnd := strings.LastIndex(txt, "}"); objEnd > objStart {
			if json.Unmarshal([]byte(txt[objStart:objEnd+1]), &wrap) == nil && wrap.Actions != nil {
				cues = wrap.Actions
			}
		}
	}
	if cues == nil {
		if arrStart := strings.Index(txt, "["); arrStart >= 0 {
			if arrEnd := strings.LastIndex(txt, "]"); arrEnd > arrStart {
				var arr []rawCue
				if json.Unmarshal([]byte(txt[arrStart:arrEnd+1]), &arr) == nil {
					hasLineID := false
					for _, c := range arr {
						if strings.TrimSpace(c.LineID) != "" {
							hasLineID = true
							break
						}
					}
					if hasLineID || len(arr) == 0 {
						cues = arr
					}
				}
			}
		}
	}
	if cues == nil {
		return nil, false
	}
	out := make(map[string]string, len(cues))
	for _, c := range cues {
		lid := strings.TrimSpace(c.LineID)
		act := strings.TrimSpace(c.Text)
		if lid == "" || !validIDs[lid] || act == "" || len([]rune(act)) > 100 {
			continue
		}
		if _, exists := out[lid]; !exists {
			out[lid] = act
		}
	}
	return out, true
}

func filterActionSuggestionText(text, lineText, lastText string, hands bool) string {
	t := strings.TrimSpace(text)
	if t == "" || t == lastText || t == strings.TrimSpace(lineText) {
		return ""
	}
	if !hands && reNoHandsForbidden.MatchString(t) {
		return ""
	}
	if reActionHallucination.MatchString(t) {
		return ""
	}
	return t
}

// scheduleAvatarActions 在 Go 侧完成规则过滤、8 语种打分补位及防碰撞调度（动作间距 >=5s、补位 >=12s、单段 <=3s）。
func scheduleAvatarActions(lines []whisperLine, suggestions map[string]string, duration float64, hands bool) []map[string]any {
	limit := int(math.Floor(duration))
	if limit < 2 {
		if duration >= 1 {
			limit = int(math.Ceil(duration))
		} else {
			return []map[string]any{}
		}
	}
	type candidate struct {
		start, stop, priority int
		text, lineID, quote   string
	}
	cands := make([]candidate, 0, len(lines))
	lastText := ""
	for _, ln := range lines {
		start := int(math.Floor(ln.Start))
		if start < 0 {
			start = 0
		}
		if start > limit-1 {
			start = limit - 1
		}
		stop := start + 3
		if stop > limit {
			stop = limit
		}
		if stop <= start || ln.Start >= duration || !hasWordOrDigit(ln.Text) {
			continue
		}
		rank, alt := scoreActionEmphasis(ln.Text, hands)
		text := filterActionSuggestionText(suggestions[ln.LineID], ln.Text, lastText, hands)
		priority := rank
		if priority == 0 {
			if text != "" {
				priority = 2
			} else {
				priority = 1
			}
		}
		if text == "" {
			text = alt
		}
		if text == "" {
			if ln.Start < 5 || spokenRuneWeight(ln.Text)-1 < 4 {
				continue
			}
			if hands {
				text = "讲解时单手小幅摊开示意，稍停后自然放回"
			} else {
				text = "视线略微移动后自然回到镜头"
			}
		}
		lastText = text
		cands = append(cands, candidate{
			start: start, stop: stop, priority: priority,
			text: text, lineID: ln.LineID, quote: ln.Text,
		})
	}
	sort.SliceStable(cands, func(i, j int) bool {
		if cands[i].priority != cands[j].priority {
			return cands[i].priority > cands[j].priority
		}
		return cands[i].start < cands[j].start
	})
	picked := make([]candidate, 0, len(cands))
	for _, c := range cands {
		collide := false
		for _, o := range picked {
			if c.start < o.stop+5 && o.start < c.stop+5 {
				collide = true
				break
			}
			if c.priority == 1 && int(math.Abs(float64(o.start-c.start))) < 12 {
				collide = true
				break
			}
		}
		if !collide {
			picked = append(picked, c)
		}
	}
	sort.SliceStable(picked, func(i, j int) bool {
		return picked[i].start < picked[j].start
	})
	out := make([]map[string]any, 0, len(picked))
	for _, p := range picked {
		out = append(out, map[string]any{
			"start":     p.start,
			"stop":      p.stop,
			"start_sec": p.start,
			"end_sec":   p.stop,
			"text":      p.text,
			"action":    p.text,
			"line_id":   p.lineID,
			"quote":     p.quote,
		})
	}
	return out
}
