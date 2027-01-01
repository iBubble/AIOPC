package handlers_avatar_audio

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var (
	reABCChord          = regexp.MustCompile(`"[^"]*"`)
	reABCInlineField    = regexp.MustCompile(`\[[MLKQPV]:[^\]]*\]`)
	reABCMelodyNote     = regexp.MustCompile(`[A-Ga-g]`)
	reABCMultiRest      = regexp.MustCompile(`^Z(\d*)$`)
	reABCRestOnly       = regexp.MustCompile(`^(?:[zZ]\d*|\s|\(|\)|-|\.)*$`)
	reABCBarDelim       = regexp.MustCompile(`\|\]|\|\||:\||\|:|\|`)
	reABCVocalSection   = regexp.MustCompile(`(?i)^%\s*(?:pre[-\s_]*chorus|post[-\s_]*chorus|verse|chorus|bridge|hook|vocal|rap|singing|refrain)(?:\s*\d*|\b.*)$`)
	reABCVoiceNameVocal = regexp.MustCompile(`(?i)\bvocal\b`)
	reABCVoiceNameIns   = regexp.MustCompile(`(?i)\b(?:ins|inst|instrumental|accompaniment|piano|guitar|strings)\b`)
)

type abcBar struct {
	text  string
	delim string
}

type abcVoiceBlock struct {
	role       string // "vocal" | "ins" | "other"
	headerLine string
	musicLines []string
}

type abcSection struct {
	commentLine string
	blocks      []abcVoiceBlock
}

// parseABCMeter 解析 M:4/4、M:3/4、M:6/8、M:C、M:C| 为分子分母。
func parseABCMeter(val string) (int, int, bool) {
	v := strings.TrimSpace(val)
	switch v {
	case "C":
		return 4, 4, true
	case "C|":
		return 2, 2, true
	}
	parts := strings.SplitN(v, "/", 2)
	if len(parts) != 2 {
		return 0, 0, false
	}
	num, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	den, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err1 != nil || err2 != nil || num <= 0 || den <= 0 {
		return 0, 0, false
	}
	return num, den, true
}

func calcABCBarUnits(mNum, mDen, lNum, lDen int) int {
	if mNum <= 0 || mDen <= 0 || lNum <= 0 || lDen <= 0 {
		return 32
	}
	units := (mNum * lDen) / (mDen * lNum)
	if units <= 0 {
		return 32
	}
	return units
}

func parseVoiceIDAndRole(line string, roleMap map[string]string) (id, role string) {
	rest := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "V:"))
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return "", "other"
	}
	id = strings.ToLower(fields[0])
	if r, ok := roleMap[id]; ok {
		return id, r
	}
	if reABCVoiceNameVocal.MatchString(rest) {
		return id, "vocal"
	}
	if reABCVoiceNameIns.MatchString(rest) {
		return id, "ins"
	}
	return id, "other"
}

func normalizeABCSectionComment(line string) string {
	trimmed := strings.TrimSpace(line)
	if reABCVocalSection.MatchString(trimmed) {
		return "% instrumental"
	}
	return line
}

func splitABCBars(body string) []abcBar {
	s := strings.TrimSpace(body)
	if s == "" {
		return nil
	}
	locs := reABCBarDelim.FindAllStringIndex(s, -1)
	if len(locs) == 0 {
		return []abcBar{{text: s, delim: "|"}}
	}
	bars := make([]abcBar, 0, len(locs)+1)
	pos := 0
	for _, loc := range locs {
		seg := strings.TrimSpace(s[pos:loc[0]])
		delim := s[loc[0]:loc[1]]
		if seg == "" {
			// 行首前导重复小节线（如 |:）合并到后续处理，不制造空小节
			pos = loc[1]
			continue
		}
		bars = append(bars, abcBar{text: seg, delim: delim})
		pos = loc[1]
	}
	if tail := strings.TrimSpace(s[pos:]); tail != "" {
		bars = append(bars, abcBar{text: tail, delim: "|"})
	}
	return bars
}

func expandMultiMeasureRests(bars []abcBar) []abcBar {
	out := make([]abcBar, 0, len(bars))
	for _, b := range bars {
		stripped := strings.TrimSpace(reABCChord.ReplaceAllString(b.text, ""))
		if m := reABCMultiRest.FindStringSubmatch(stripped); m != nil {
			cnt := 1
			if m[1] != "" {
				if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
					cnt = n
				}
			}
			if cnt > 64 {
				cnt = 64
			}
			for i := 0; i < cnt; i++ {
				delim := "|"
				if i == cnt-1 {
					delim = b.delim
				}
				out = append(out, abcBar{text: "Z", delim: delim})
			}
			continue
		}
		out = append(out, b)
	}
	return out
}

func hasABCMelodyNotes(barText string) bool {
	s := reABCChord.ReplaceAllString(barText, "")
	s = reABCInlineField.ReplaceAllString(s, "")
	return reABCMelodyNote.MatchString(s)
}

func isABCRestOrEmpty(barText string) bool {
	s := reABCChord.ReplaceAllString(barText, "")
	s = reABCInlineField.ReplaceAllString(s, "")
	s = strings.TrimSpace(s)
	if s == "" {
		return true
	}
	return reABCRestOnly.MatchString(s)
}

func extractABCMelodyWithoutChords(barText string) string {
	s := reABCChord.ReplaceAllString(barText, "")
	return strings.TrimSpace(reMultiSpaces.ReplaceAllString(s, " "))
}

func parsePureMultiRestSpan(barText string) (int, bool) {
	if reABCChord.MatchString(barText) || reABCInlineField.MatchString(barText) {
		return 0, false
	}
	t := strings.TrimSpace(barText)
	m := reABCMultiRest.FindStringSubmatch(t)
	if m == nil {
		return 0, false
	}
	if m[1] == "" {
		return 1, true
	}
	n, err := strconv.Atoi(m[1])
	if err != nil || n <= 0 {
		return 1, true
	}
	if n > 64 {
		n = 64
	}
	return n, true
}

// silenceABCVocalBar 将单个 V: Vocal 小节彻底静音化，仅保留和弦标记与精确配平的 z 休止符（或无和弦 Z/Z3）。
func silenceABCVocalBar(barText string, barUnits int) string {
	if barUnits <= 0 {
		barUnits = 32
	}
	if _, ok := parsePureMultiRestSpan(barText); ok {
		return strings.TrimSpace(barText)
	}
	inlinePrefix := strings.Join(reABCInlineField.FindAllString(barText, -1), "")
	chords := reABCChord.FindAllString(barText, -1)
	if len(chords) == 0 {
		return inlinePrefix + fmt.Sprintf("z%d", barUnits)
	}
	k := len(chords)
	base := barUnits / k
	rem := barUnits % k
	var sb strings.Builder
	sb.WriteString(inlinePrefix)
	for i, ch := range chords {
		u := base
		if i < rem {
			u++
		}
		if u <= 0 {
			u = 1
		}
		sb.WriteString(ch)
		sb.WriteString(fmt.Sprintf("z%d", u))
	}
	return sb.String()
}

func updateUnitsFromInlineFields(barText string, mNum, mDen, lNum, lDen *int) int {
	for _, f := range reABCInlineField.FindAllString(barText, -1) {
		inner := strings.TrimSuffix(strings.TrimPrefix(f, "["), "]")
		if strings.HasPrefix(inner, "M:") {
			if n, d, ok := parseABCMeter(strings.TrimPrefix(inner, "M:")); ok {
				*mNum, *mDen = n, d
			}
		} else if strings.HasPrefix(inner, "L:") {
			if n, d, ok := parseABCMeter(strings.TrimPrefix(inner, "L:")); ok {
				*lNum, *lDen = n, d
			}
		}
	}
	return calcABCBarUnits(*mNum, *mDen, *lNum, *lDen)
}

func renderABCBars(bars []abcBar) string {
	var sb strings.Builder
	for _, b := range bars {
		sb.WriteString(b.text)
		if b.delim == "" {
			sb.WriteString("|")
		} else {
			sb.WriteString(b.delim)
		}
	}
	return sb.String()
}

// processABCVocalInsPair 对单对 (Vocal, Ins) 声部执行逐小节对齐：Vocal 旋律无损移交空闲 Ins 小节，Vocal 100% 静音化。
func processABCVocalInsPair(vocal *abcVoiceBlock, ins *abcVoiceBlock, mNum, mDen, lNum, lDen int) (*abcVoiceBlock, *abcVoiceBlock) {
	vBars := splitABCBars(strings.Join(vocal.musicLines, " "))
	var iBars []abcBar
	hasOrigIns := ins != nil
	if hasOrigIns {
		iBars = expandMultiMeasureRests(splitABCBars(strings.Join(ins.musicLines, " ")))
	}

	transferred := false
	insIdx := 0
	for i := range vBars {
		curUnits := updateUnitsFromInlineFields(vBars[i].text, &mNum, &mDen, &lNum, &lDen)
		if span, isMultiZ := parsePureMultiRestSpan(vBars[i].text); isMultiZ {
			insIdx += span
			continue
		}
		for len(iBars) <= insIdx {
			iBars = append(iBars, abcBar{text: "Z", delim: "|"})
		}
		if hasABCMelodyNotes(vBars[i].text) && isABCRestOrEmpty(iBars[insIdx].text) {
			if mel := extractABCMelodyWithoutChords(vBars[i].text); mel != "" {
				iBars[insIdx].text = mel
				if iBars[insIdx].delim == "" {
					iBars[insIdx].delim = vBars[i].delim
				}
				transferred = true
			}
		}
		vBars[i].text = silenceABCVocalBar(vBars[i].text, curUnits)
		insIdx++
	}

	vocalOut := &abcVoiceBlock{
		role:       "vocal",
		headerLine: vocal.headerLine,
		musicLines: []string{renderABCBars(vBars)},
	}
	if !hasOrigIns {
		if !transferred {
			return vocalOut, nil
		}
		barUnits := calcABCBarUnits(mNum, mDen, lNum, lDen)
		for i := range iBars {
			if iBars[i].text == "Z" {
				iBars[i].text = fmt.Sprintf("z%d", barUnits)
			}
		}
		return vocalOut, &abcVoiceBlock{
			role:       "ins",
			headerLine: "V: Ins",
			musicLines: []string{renderABCBars(iBars)},
		}
	}
	return vocalOut, &abcVoiceBlock{
		role:       "ins",
		headerLine: ins.headerLine,
		musicLines: []string{renderABCBars(iBars)},
	}
}

// convertABCToPureInstrumental 将 YuE2 ABC 乐谱彻底纯器乐化：
// 1) 保留头部信息，将 % verse/% chorus/% bridge/% pre-chorus 等人声段落注释改标为 % instrumental；
// 2) 逐小节展开 V: Ins 的 Z3/Z4 多小节休止，将 V: Vocal 的旋律音符（剥离和弦后）无损移交给对应空闲 V: Ins 小节；
// 3) 将 V: Vocal 的每一小节强制静音化为和弦+等拍 z 休止符（或无和弦 Z/Z3），并删除所有 w:/W: 歌词行，保证人声声部严格 0 音符。
func convertABCToPureInstrumental(abc string) string {
	raw := strings.ReplaceAll(strings.TrimSpace(abc), "\r\n", "\n")
	if raw == "" {
		return ""
	}
	lines := strings.Split(raw, "\n")

	mNum, mDen := 4, 4
	lNum, lDen := 1, 32
	roleMap := map[string]string{"vocal": "vocal", "ins": "ins", "inst": "ins", "instrumental": "ins"}

	var headerLines []string
	bodyStart := len(lines)
	for i, ln := range lines {
		t := strings.TrimSpace(ln)
		if t == "" && len(headerLines) > 0 {
			continue
		}
		if strings.HasPrefix(t, "M:") {
			if n, d, ok := parseABCMeter(strings.TrimPrefix(t, "M:")); ok {
				mNum, mDen = n, d
			}
		} else if strings.HasPrefix(t, "L:") {
			if n, d, ok := parseABCMeter(strings.TrimPrefix(t, "L:")); ok {
				lNum, lDen = n, d
			}
		} else if strings.HasPrefix(t, "V:") {
			id, role := parseVoiceIDAndRole(t, roleMap)
			if id != "" && role != "other" {
				roleMap[id] = role
			}
		}
		headerLines = append(headerLines, ln)
		if strings.HasPrefix(t, "K:") {
			bodyStart = i + 1
			break
		}
	}

	// 若未找到 K: 头，直接返回原样（安全兜底不破坏未知文本）
	if bodyStart >= len(lines) {
		return raw
	}

	var sections []abcSection
	curSec := abcSection{}
	var curBlock *abcVoiceBlock
	flushBlock := func() {
		if curBlock != nil {
			curSec.blocks = append(curSec.blocks, *curBlock)
			curBlock = nil
		}
	}
	flushSection := func() {
		flushBlock()
		if curSec.commentLine != "" || len(curSec.blocks) > 0 {
			sections = append(sections, curSec)
			curSec = abcSection{}
		}
	}

	for _, ln := range lines[bodyStart:] {
		t := strings.TrimSpace(ln)
		if t == "" {
			continue
		}
		if strings.HasPrefix(t, "%") {
			flushSection()
			curSec.commentLine = normalizeABCSectionComment(ln)
			continue
		}
		if strings.HasPrefix(t, "w:") || strings.HasPrefix(t, "W:") {
			// 彻底移除所有歌词行
			continue
		}
		if strings.HasPrefix(t, "V:") {
			flushBlock()
			_, role := parseVoiceIDAndRole(t, roleMap)
			curBlock = &abcVoiceBlock{role: role, headerLine: t}
			continue
		}
		if curBlock == nil {
			curBlock = &abcVoiceBlock{role: "other"}
		}
		curBlock.musicLines = append(curBlock.musicLines, t)
	}
	flushSection()

	out := make([]string, 0, len(lines)+8)
	out = append(out, headerLines...)

	for _, sec := range sections {
		if sec.commentLine != "" {
			out = append(out, sec.commentLine)
		}
		i := 0
		for i < len(sec.blocks) {
			b := sec.blocks[i]
			if b.role == "vocal" {
				var insPtr *abcVoiceBlock
				if i+1 < len(sec.blocks) && sec.blocks[i+1].role == "ins" {
					nxt := sec.blocks[i+1]
					insPtr = &nxt
					i += 2
				} else {
					i++
				}
				vOut, iOut := processABCVocalInsPair(&b, insPtr, mNum, mDen, lNum, lDen)
				out = append(out, vOut.headerLine)
				out = append(out, vOut.musicLines...)
				if iOut != nil {
					out = append(out, iOut.headerLine)
					out = append(out, iOut.musicLines...)
				}
				continue
			}
			if b.role == "ins" && i+1 < len(sec.blocks) && sec.blocks[i+1].role == "vocal" {
				voc := sec.blocks[i+1]
				vOut, iOut := processABCVocalInsPair(&voc, &b, mNum, mDen, lNum, lDen)
				if iOut != nil {
					out = append(out, iOut.headerLine)
					out = append(out, iOut.musicLines...)
				}
				out = append(out, vOut.headerLine)
				out = append(out, vOut.musicLines...)
				i += 2
				continue
			}
			if b.headerLine != "" {
				out = append(out, b.headerLine)
			}
			out = append(out, b.musicLines...)
			i++
		}
	}
	return strings.Join(out, "\n")
}

// verifyABCVocalSilent 断言 ABC 乐谱所有 V: Vocal 声部严格 0 个旋律音符且 0 行 w:/W: 歌词。
func verifyABCVocalSilent(abc string) bool {
	lines := strings.Split(strings.ReplaceAll(abc, "\r\n", "\n"), "\n")
	roleMap := map[string]string{"vocal": "vocal", "ins": "ins", "inst": "ins", "instrumental": "ins"}
	inBody := false
	curRole := ""
	for _, ln := range lines {
		t := strings.TrimSpace(ln)
		if t == "" {
			continue
		}
		if !inBody {
			if strings.HasPrefix(t, "V:") {
				id, role := parseVoiceIDAndRole(t, roleMap)
				if id != "" && role != "other" {
					roleMap[id] = role
				}
			}
			if strings.HasPrefix(t, "K:") {
				inBody = true
			}
			continue
		}
		if strings.HasPrefix(t, "%") {
			curRole = ""
			continue
		}
		if strings.HasPrefix(t, "w:") || strings.HasPrefix(t, "W:") {
			return false
		}
		if strings.HasPrefix(t, "V:") {
			_, curRole = parseVoiceIDAndRole(t, roleMap)
			continue
		}
		if curRole == "vocal" {
			// 剥离行尾注释、双引号和弦、内联字段后不得残留任何 [A-Ga-g] 旋律音符
			if idx := strings.Index(t, "%"); idx >= 0 {
				t = t[:idx]
			}
			if hasABCMelodyNotes(t) {
				return false
			}
		}
	}
	return true
}

// ConvertABCToPureInstrumental 导出纯器乐 ABC 转换器供跨模块复用。
func ConvertABCToPureInstrumental(abc string) string {
	return convertABCToPureInstrumental(abc)
}
