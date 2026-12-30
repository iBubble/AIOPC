package handlers_visual

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

const (
	H3ModeT2VA   = "t2va"
	H3ModeI2VA   = "i2va"
	H3ModeFL2VA  = "fl2va"
	H3ModeL2VA   = "l2va"
	H3ModeRef2VA = "ref2va"
)

// H3BaseFields 定义非 ref2va 模式下的官方多模态字段严格顺序。
var H3BaseFields = []string{
	"integrated_multimodal_description",
	"overall_soundscape",
	"non_diegetic_music",
}

// H3RefFields 定义 ref2va 模式下的官方多模态字段严格顺序。
var H3RefFields = []string{
	"subject_definitions",
	"summary",
	"retention_analysis",
	"detailed_description",
	"overall_soundscape",
	"non_diegetic_music",
}

// H3ModeLabels 映射 5 种官方 MiniMax-H3 模式中文标签。
var H3ModeLabels = map[string]string{
	H3ModeT2VA:   "T2VA 文生视频",
	H3ModeI2VA:   "I2VA 图生视频",
	H3ModeFL2VA:  "FL2VA 首尾帧生视频",
	H3ModeL2VA:   "L2VA 尾帧生视频",
	H3ModeRef2VA: "Ref2VA 全参考视频",
}

// H3DirectorFramework 描述导演写作的五维结构框架。
var H3DirectorFramework = []string{
	"叙事目标与观众钩子",
	"表演节拍与场面调度",
	"景别、机位、镜头运动与空间轴线",
	"光线、色彩、剪辑节奏与结尾落点",
	"环境声、动作声与非叙事音乐",
}

var h3ModeAliases = map[string]string{
	"text":         H3ModeT2VA,
	"t2v":          H3ModeT2VA,
	"t2va":         H3ModeT2VA,
	"single_image": H3ModeI2VA,
	"i2v":          H3ModeI2VA,
	"i2va":         H3ModeI2VA,
	"fl2v":         H3ModeFL2VA,
	"fl2va":        H3ModeFL2VA,
	"l2v":          H3ModeL2VA,
	"l2va":         H3ModeL2VA,
	"multi_image":  H3ModeRef2VA,
	"r2v":          H3ModeRef2VA,
	"rv2v":         H3ModeRef2VA,
	"v2v":          H3ModeRef2VA,
	"ref2v":        H3ModeRef2VA,
	"ref2va":       H3ModeRef2VA,
}

// H3ShotSummary 表示从 H3 主体段落中解析出的单个镜头。
type H3ShotSummary struct {
	Index     int     `json:"index"`
	Timestamp string  `json:"timestamp,omitempty"`
	AtSec     float64 `json:"at_sec"`
	Text      string  `json:"text"`
}

// H3StructuredSections 为解析后的结构化 H3 多模态字段。
type H3StructuredSections struct {
	Mode                            string          `json:"mode"`
	ModeLabel                       string          `json:"mode_label"`
	AlignmentLine                   string          `json:"alignment_line,omitempty"`
	SubjectDefinitions              string          `json:"subject_definitions,omitempty"`
	Summary                         string          `json:"summary,omitempty"`
	RetentionAnalysis               string          `json:"retention_analysis,omitempty"`
	DetailedDescription             string          `json:"detailed_description,omitempty"`
	IntegratedMultimodalDescription string          `json:"integrated_multimodal_description,omitempty"`
	OverallSoundscape               string          `json:"overall_soundscape"`
	NonDiegeticMusic                string          `json:"non_diegetic_music"`
	Shots                           []H3ShotSummary `json:"shots"`
	DialogueTags                    []string        `json:"dialogue_tags,omitempty"`
}

// H3ValidationReport 记录 H3 结构校验与确定性自修详情。
type H3ValidationReport struct {
	Valid            bool     `json:"valid"`
	Mode             string   `json:"mode"`
	DurationSec      float64  `json:"duration_sec"`
	ShotCount        int      `json:"shot_count"`
	FieldsOrder      []string `json:"fields_order"`
	Repaired         bool     `json:"repaired"`
	RepairAttempts   int      `json:"repair_attempts"`
	Errors           []string `json:"errors,omitempty"`
	Warnings         []string `json:"warnings,omitempty"`
	DialogueTagCount int      `json:"dialogue_tag_count"`
}

var (
	h3FenceStartRe     = regexp.MustCompile("(?i)^```(?:text|markdown|json)?\\s*")
	h3FenceEndRe       = regexp.MustCompile("\\s*```$")
	h3AlignPreludeRe   = regexp.MustCompile(`(?i)^(?:For the target video,[^\r\n]*|How the reference pictures align with the target video[^\r\n]*)(?:\r?\n+|$)`)
	h3BareShotRe       = regexp.MustCompile(`(?im)(?:^|\n)\s*Shot\s+(\d+)\s*[:：-]\s*`)
	h3ShotMarkerRe     = regexp.MustCompile(`(?i)\[Shot\s+(\d+)\]`)
	h3ShotLeadTimeRe   = regexp.MustCompile(`(?i)^\s*(?:At\s*)?(\d{1,2}):(\d{2})(?:[.:](\d{1,3}))?\s*[,，:：-]*\s*`)
	h3ShotLeadPunctRe  = regexp.MustCompile(`(?i)^\s*(?:At\s*)?[,，:：-]+\s*`)
	h3Shot1AtRe        = regexp.MustCompile(`(?i)\[Shot\s+1\]\s*At\b`)
	h3StrictShotOpenRe = regexp.MustCompile(`^\[Shot\s+\d+\]\s+At\s+(\d{2}):(\d{2})\.(\d{3})\s*,`)
	h3DialogueTagRe    = regexp.MustCompile(`(?s)<d>(.*?)</d>`)
	h3DialogueLangRe   = regexp.MustCompile(`^\[[^\]]+\]\s*\S+`)
)

// NormalizeH3Mode 将模式别名归一化为 5 种官方 H3 模式之一。
func NormalizeH3Mode(value string) string {
	key := strings.ToLower(strings.TrimSpace(value))
	if m, ok := h3ModeAliases[key]; ok {
		return m
	}
	return H3ModeT2VA
}

// H3ModeLabel 返回 H3 模式的中文说明标签。
func H3ModeLabel(mode string) string {
	if lbl, ok := H3ModeLabels[NormalizeH3Mode(mode)]; ok {
		return lbl
	}
	return H3ModeLabels[H3ModeT2VA]
}

// ExpectedH3Fields 返回当前模式要求的官方多模态字段严格顺序副本。
func ExpectedH3Fields(mode string) []string {
	src := H3BaseFields
	if NormalizeH3Mode(mode) == H3ModeRef2VA {
		src = H3RefFields
	}
	out := make([]string, len(src))
	copy(out, src)
	return out
}

// H3PromptDuration 将时长规范为 MiniMax-H3 官方接受范围（4~15 秒或 20 秒扩展档）。
func H3PromptDuration(seconds, fallback float64) float64 {
	if math.Abs(seconds-20) < 0.001 {
		return 20
	}
	v := seconds
	if v <= 0 {
		v = fallback
	}
	if v <= 0 {
		v = 8
	}
	if v < 4 {
		return 4
	}
	if v > 15 {
		return 15
	}
	return v
}

// H3AlignmentLine 生成 i2va / fl2va / l2va 模式的官方参考图对齐首句。
func H3AlignmentLine(mode string, duration float64, finalShot string) string {
	normalized := NormalizeH3Mode(mode)
	sec := fmt.Sprintf("%.2f", H3PromptDuration(duration, 8))
	if strings.TrimSpace(finalShot) == "" {
		finalShot = "N"
	}
	switch normalized {
	case H3ModeI2VA:
		return "For the target video, at 0.00 seconds into the target video, <Picture 1> (from [Shot 1]) is fully referenced."
	case H3ModeFL2VA:
		return fmt.Sprintf("How the reference pictures align with the target video — Picture 1 (from Shot 1) aligns with the 0.00-second mark of the target video; Picture 2 (from Shot %s) aligns with the %s-second mark of the target video.", finalShot, sec)
	case H3ModeL2VA:
		return fmt.Sprintf("How the reference pictures align with the target video — <Picture 1> (from [Shot %s]) aligns with the %s-second mark of the target video.", finalShot, sec)
	default:
		return ""
	}
}

// ValidateH3ReferenceCount 按 5 种官方模式严格校验参考图张数。
func ValidateH3ReferenceCount(mode string, count int) error {
	switch NormalizeH3Mode(mode) {
	case H3ModeI2VA:
		if count != 1 {
			return errors.New("I2VA 图生视频需要且只能上传 1 张有效参考图")
		}
	case H3ModeFL2VA:
		if count != 2 {
			return errors.New("FL2VA 首尾帧生视频需要且只能上传 2 张有效参考图")
		}
	case H3ModeL2VA:
		if count != 1 {
			return errors.New("L2VA 尾帧生视频需要且只能上传 1 张有效参考图")
		}
	case H3ModeRef2VA:
		if count < 2 || count > 9 {
			return errors.New("Ref2VA 全参考视频需要上传 2–9 张有效参考图")
		}
	default:
		if count > 9 {
			return errors.New("参考图数量不能超过 9 张")
		}
	}
	return nil
}

// StripH3Markdown 清除思考链标签与 Markdown 代码围栏。
func StripH3Markdown(value string) string {
	s := strings.TrimSpace(thinkTagPattern.ReplaceAllString(value, ""))
	s = h3FenceStartRe.ReplaceAllString(s, "")
	s = h3FenceEndRe.ReplaceAllString(s, "")
	return strings.TrimSpace(s)
}

func h3FieldHeaderRegex(field string) *regexp.Regexp {
	parts := strings.Split(field, "_")
	for i, p := range parts {
		parts[i] = regexp.QuoteMeta(p)
	}
	flex := strings.Join(parts, `[ \t_-]+`)
	pat := fmt.Sprintf(`(?im)^[ \t]*(?:#{1,6}[ \t]*)?(?:[-*+][ \t]*)?(?:\*\*|__)?[ \t]*%s[ \t]*(?:\*\*|__)?[ \t]*(?:[:：-][ \t]*|$)`, flex)
	return regexp.MustCompile(pat)
}

func canonicalizeH3FieldHeaders(value string, fields []string) string {
	out := strings.ReplaceAll(value, "\r\n", "\n")
	for _, field := range fields {
		out = h3FieldHeaderRegex(field).ReplaceAllString(out, field+": ")
	}
	return out
}

type h3SplitResult struct {
	Clean      string
	Sections   map[string]string
	HasHeaders bool
	Prelude    string
}

func splitH3FieldSections(value string, fields []string) h3SplitResult {
	clean := canonicalizeH3FieldHeaders(value, fields)
	escaped := make([]string, len(fields))
	for i, f := range fields {
		escaped[i] = regexp.QuoteMeta(f)
	}
	re := regexp.MustCompile(fmt.Sprintf(`(?im)^(%s):[ \t]*`, strings.Join(escaped, "|")))
	matches := re.FindAllStringSubmatchIndex(clean, -1)
	sections := make(map[string]string, len(fields))
	prelude := strings.TrimSpace(clean)
	if len(matches) > 0 {
		prelude = strings.TrimSpace(clean[:matches[0][0]])
	}
	for i, m := range matches {
		field := strings.ToLower(clean[m[2]:m[3]])
		endIdx := len(clean)
		if i+1 < len(matches) {
			endIdx = matches[i+1][0]
		}
		content := strings.TrimSpace(clean[m[1]:endIdx])
		if content != "" && sections[field] == "" {
			sections[field] = content
		}
	}
	return h3SplitResult{Clean: clean, Sections: sections, HasHeaders: len(matches) > 0, Prelude: prelude}
}

// ValidH3FieldOrder 验证官方多模态字段是否齐全且严格按顺序出现。
func ValidH3FieldOrder(value, mode string) bool {
	cursor := -1
	for _, field := range ExpectedH3Fields(mode) {
		searchStart := cursor + 1
		if searchStart >= len(value) {
			return false
		}
		idx := strings.Index(value[searchStart:], field+":")
		if idx < 0 {
			return false
		}
		cursor = searchStart + idx
	}
	return true
}

func formatH3ShotTimeMs(totalMs int) string {
	if totalMs < 0 {
		totalMs = 0
	}
	minutes := totalMs / 60000
	secs := (totalMs % 60000) / 1000
	ms := totalMs % 1000
	return fmt.Sprintf("%02d:%02d.%03d", minutes, secs, ms)
}

// FormatH3ShotTime 将秒数格式化为官方 MM:SS.mmm 时间字符串。
func FormatH3ShotTime(seconds float64) string {
	return formatH3ShotTimeMs(int(math.Round(math.Max(0, seconds) * 1000)))
}

// NormalizeH3ShotBody 规范镜头标记：Shot 1 禁带时间，后续严格 [Shot N] At MM:SS.mmm, 且递增不超时长。
func NormalizeH3ShotBody(value string, duration float64) string {
	seconds := H3PromptDuration(duration, 15)
	totalMs := int(math.Round(seconds * 1000))
	source := strings.TrimSpace(h3BareShotRe.ReplaceAllString(value, "\n[Shot $1] "))
	markers := h3ShotMarkerRe.FindAllStringIndex(source, -1)
	if len(markers) == 0 {
		if source == "" {
			return "[Shot 1]"
		}
		return "[Shot 1] " + source
	}
	var out strings.Builder
	previousMs := 0
	for i, loc := range markers {
		nextStart := len(source)
		if i+1 < len(markers) {
			nextStart = markers[i+1][0]
		}
		raw := source[loc[1]:nextStart]
		content := ""
		hasTime := false
		parsedMs := 0
		if tm := h3ShotLeadTimeRe.FindStringSubmatchIndex(raw); tm != nil {
			hasTime = true
			mm, _ := strconv.Atoi(raw[tm[2]:tm[3]])
			ss, _ := strconv.Atoi(raw[tm[4]:tm[5]])
			msPart := "0"
			if tm[6] >= 0 && tm[7] >= 0 {
				msPart = raw[tm[6]:tm[7]]
			}
			for len(msPart) < 3 {
				msPart += "0"
			}
			msVal, _ := strconv.Atoi(msPart[:3])
			parsedMs = (mm*60+ss)*1000 + msVal
			content = raw[tm[1]:]
		} else {
			content = h3ShotLeadPunctRe.ReplaceAllString(raw, "")
		}
		trimmedContent := strings.TrimSpace(content)
		if i == 0 {
			out.WriteString("[Shot 1] " + trimmedContent)
			continue
		}
		fallbackMs := int(math.Round(float64(totalMs) * float64(i) / float64(len(markers))))
		minimumMs := previousMs + 1
		maximumMs := totalMs - (len(markers) - i)
		candidateMs := fallbackMs
		if hasTime && parsedMs > previousMs && parsedMs < totalMs {
			candidateMs = parsedMs
		}
		atMs := min(maximumMs, max(minimumMs, candidateMs))
		previousMs = atMs
		fmt.Fprintf(&out, "\n\n[Shot %d] At %s, %s", i+1, formatH3ShotTimeMs(atMs), trimmedContent)
	}
	return strings.TrimSpace(out.String())
}

func extractMovedShotsFromTail(sound, music string) (string, string, string) {
	moved := ""
	pull := func(sec string) string {
		loc := h3ShotMarkerRe.FindStringIndex(sec)
		if loc == nil {
			return sec
		}
		tail := strings.TrimSpace(sec[loc[0]:])
		if tail != "" {
			if moved != "" {
				moved += "\n\n"
			}
			moved += tail
		}
		return strings.TrimSpace(sec[:loc[0]])
	}
	return pull(sound), pull(music), moved
}

// RepairH3RewriteOutput 确定性修复 H3 输出：规范标题、抽回误入 sound/music 的 [Shot N]、校准时间戳并补全对齐首句。
func RepairH3RewriteOutput(value, mode string, duration float64, fallbackRequirement string) string {
	normalized := NormalizeH3Mode(mode)
	clean := StripH3Markdown(value)
	if normalized != H3ModeRef2VA {
		parsed := splitH3FieldSections(clean, H3BaseFields)
		body := parsed.Sections["integrated_multimodal_description"]
		if body == "" {
			body = strings.TrimSpace(h3AlignPreludeRe.ReplaceAllString(parsed.Prelude, ""))
		}
		if body == "" && !parsed.HasHeaders {
			body = strings.TrimSpace(h3AlignPreludeRe.ReplaceAllString(clean, ""))
		}
		if body == "" {
			body = strings.TrimSpace(fallbackRequirement)
		}
		if body == "" {
			body = "Create the requested video while preserving the user's stated intent."
		}
		sound := parsed.Sections["overall_soundscape"]
		if sound == "" {
			sound = "Natural ambience, synchronized physical action sounds, and non-verbal human sounds follow the described scene."
		}
		music := parsed.Sections["non_diegetic_music"]
		if music == "" {
			music = "N/A"
		}
		var moved string
		sound, music, moved = extractMovedShotsFromTail(sound, music)
		if moved != "" {
			body = body + "\n\n" + moved
		}
		body = NormalizeH3ShotBody(body, duration)
		shotCount := max(1, len(h3ShotMarkerRe.FindAllStringIndex(body, -1)))
		prefix := H3AlignmentLine(normalized, duration, strconv.Itoa(shotCount))
		if sound == "" {
			sound = "Natural ambience and synchronized physical sounds follow the described scene."
		}
		if music == "" {
			music = "N/A"
		}
		if prefix != "" {
			return fmt.Sprintf("%s\n\nintegrated_multimodal_description: %s\n\noverall_soundscape: %s\n\nnon_diegetic_music: %s", prefix, body, sound, music)
		}
		return fmt.Sprintf("integrated_multimodal_description: %s\n\noverall_soundscape: %s\n\nnon_diegetic_music: %s", body, sound, music)
	}

	parsed := splitH3FieldSections(clean, H3RefFields)
	normClean := parsed.Clean
	bodyHeader := "detailed_description:"
	bodyStart := strings.Index(normClean, bodyHeader)
	soundStart := strings.Index(normClean, "overall_soundscape:")
	musicStart := strings.Index(normClean, "non_diegetic_music:")
	if bodyStart < 0 || soundStart < 0 || musicStart < 0 || !(bodyStart < soundStart && soundStart < musicStart) {
		return normClean
	}
	body := strings.TrimSpace(normClean[bodyStart+len(bodyHeader) : soundStart])
	sound := strings.TrimSpace(normClean[soundStart:musicStart])
	music := strings.TrimSpace(normClean[musicStart:])
	var moved string
	sound, music, moved = extractMovedShotsFromTail(sound, music)
	if moved != "" {
		body = body + "\n\n" + moved
	}
	body = NormalizeH3ShotBody(body, duration)
	if strings.TrimSpace(strings.TrimPrefix(sound, "overall_soundscape:")) == "" {
		sound = "overall_soundscape: Natural ambience and synchronized physical sounds follow the described scene."
	}
	if strings.TrimSpace(strings.TrimPrefix(music, "non_diegetic_music:")) == "" {
		music = "non_diegetic_music: N/A"
	}
	return strings.TrimSpace(fmt.Sprintf("%s%s %s\n\n%s\n\n%s", normClean[:bodyStart], bodyHeader, body, sound, music))
}

func validateDialogueTagBalance(clean string) error {
	openCount := strings.Count(clean, "<d>")
	closeCount := strings.Count(clean, "</d>")
	if openCount != closeCount {
		return errors.New("对白标签 <d>[Language] ...</d> 未成对闭合")
	}
	if openCount == 0 {
		return nil
	}
	idx := 0
	for i := 0; i < openCount; i++ {
		o := strings.Index(clean[idx:], "<d>")
		if o < 0 {
			return errors.New("对白标签 <d>[Language] ...</d> 未成对闭合")
		}
		start := idx + o + 3
		c := strings.Index(clean[start:], "</d>")
		if c < 0 {
			return errors.New("对白标签 <d>[Language] ...</d> 顺序错乱")
		}
		nextO := strings.Index(clean[start:], "<d>")
		if nextO >= 0 && nextO < c {
			return errors.New("对白标签 <d>[Language] ...</d> 禁止嵌套或漏闭合")
		}
		idx = start + c + 4
	}
	return nil
}

// ValidateH3Structure 按 MiniMax-H3 官方语法执行强校验，不通过时返回可读错误以驱动自修。
func ValidateH3Structure(value, mode string, duration float64) (string, error) {
	normalized := NormalizeH3Mode(mode)
	clean := StripH3Markdown(value)
	if !ValidH3FieldOrder(clean, normalized) {
		return "", fmt.Errorf("AI 编剧未按 %s 官方字段返回完整提示词", H3ModeLabel(normalized))
	}
	if normalized == H3ModeT2VA && !strings.HasPrefix(clean, "integrated_multimodal_description:") {
		return "", errors.New("T2VA 必须直接从 integrated_multimodal_description 开始")
	}
	if normalized == H3ModeRef2VA && !strings.HasPrefix(clean, "subject_definitions:") {
		return "", errors.New("Ref2VA 必须从 subject_definitions 开始")
	}
	bodyField := "integrated_multimodal_description"
	if normalized == H3ModeRef2VA {
		bodyField = "detailed_description"
	}
	bodyStart := strings.Index(clean, bodyField+":")
	soundStart := strings.Index(clean, "overall_soundscape:")
	musicStart := strings.Index(clean, "non_diegetic_music:")
	if bodyStart < 0 || soundStart < 0 || musicStart < 0 || !(bodyStart < soundStart && soundStart < musicStart) {
		return "", errors.New("H3 主体、环境声与非叙事音乐字段顺序错误")
	}
	body := clean[bodyStart:soundStart]
	tail := clean[soundStart:]
	if !strings.Contains(body, "[Shot 1]") {
		return "", fmt.Errorf("%s 缺少 [Shot 1]", bodyField)
	}
	markers := h3ShotMarkerRe.FindAllStringSubmatchIndex(body, -1)
	shotCount := max(1, len(markers))
	if reqAlign := H3AlignmentLine(normalized, duration, strconv.Itoa(shotCount)); reqAlign != "" && !strings.HasPrefix(clean, reqAlign+"\n\n") {
		return "", fmt.Errorf("%s 缺少官方参考素材对齐首句", H3ModeLabel(normalized))
	}
	if h3Shot1AtRe.MatchString(body) {
		return "", errors.New("[Shot 1] 不允许带时间戳")
	}
	if h3ShotMarkerRe.MatchString(tail) {
		return "", errors.New("所有镜头描述必须位于 overall_soundscape 之前")
	}
	if err := validateDialogueTagBalance(clean); err != nil {
		return "", err
	}
	seconds := H3PromptDuration(duration, 15)
	previousAt := 0.0
	for _, m := range markers {
		num, _ := strconv.Atoi(body[m[2]:m[3]])
		if num == 1 {
			continue
		}
		opening := h3StrictShotOpenRe.FindStringSubmatch(body[m[0]:])
		if opening == nil {
			return "", fmt.Errorf("[Shot %d] 必须使用 At MM:SS.mmm, 官方时间格式", num)
		}
		mm, _ := strconv.Atoi(opening[1])
		ss, _ := strconv.Atoi(opening[2])
		ms, _ := strconv.Atoi(opening[3])
		at := float64(mm*60+ss) + float64(ms)/1000.0
		if at <= previousAt {
			return "", errors.New("镜头切点必须严格递增")
		}
		if at >= seconds {
			return "", fmt.Errorf("镜头时间 %.3f 超出 %.2f 秒时长", at, seconds)
		}
		previousAt = at
	}
	return clean, nil
}

// ParseH3StructuredSections 将校验后的 H3 文本解析为结构化字段与镜头清单。
func ParseH3StructuredSections(prompt, mode string) H3StructuredSections {
	normalized := NormalizeH3Mode(mode)
	clean := StripH3Markdown(prompt)
	fields := ExpectedH3Fields(normalized)
	parsed := splitH3FieldSections(clean, fields)

	align := ""
	if normalized == H3ModeI2VA || normalized == H3ModeFL2VA || normalized == H3ModeL2VA {
		if firstLine, _, ok := strings.Cut(parsed.Prelude, "\n"); ok {
			align = strings.TrimSpace(firstLine)
		} else {
			align = strings.TrimSpace(parsed.Prelude)
		}
	}
	bodyText := parsed.Sections["integrated_multimodal_description"]
	if normalized == H3ModeRef2VA {
		bodyText = parsed.Sections["detailed_description"]
	}
	shots := extractH3ShotsSummary(bodyText)
	var dTags []string
	for _, dm := range h3DialogueTagRe.FindAllStringSubmatch(clean, -1) {
		if tagBody := strings.TrimSpace(dm[1]); tagBody != "" {
			dTags = append(dTags, "<d>"+tagBody+"</d>")
		}
	}
	return H3StructuredSections{
		Mode:                            normalized,
		ModeLabel:                       H3ModeLabel(normalized),
		AlignmentLine:                   align,
		SubjectDefinitions:              parsed.Sections["subject_definitions"],
		Summary:                         parsed.Sections["summary"],
		RetentionAnalysis:               parsed.Sections["retention_analysis"],
		DetailedDescription:             parsed.Sections["detailed_description"],
		IntegratedMultimodalDescription: parsed.Sections["integrated_multimodal_description"],
		OverallSoundscape:               parsed.Sections["overall_soundscape"],
		NonDiegeticMusic:                parsed.Sections["non_diegetic_music"],
		Shots:                           shots,
		DialogueTags:                    dTags,
	}
}

func extractH3ShotsSummary(body string) []H3ShotSummary {
	markers := h3ShotMarkerRe.FindAllStringSubmatchIndex(body, -1)
	shots := make([]H3ShotSummary, 0, len(markers))
	for i, m := range markers {
		num, _ := strconv.Atoi(body[m[2]:m[3]])
		nextStart := len(body)
		if i+1 < len(markers) {
			nextStart = markers[i+1][0]
		}
		seg := strings.TrimSpace(body[m[1]:nextStart])
		ts := ""
		atSec := 0.0
		if num != 1 {
			if op := h3StrictShotOpenRe.FindStringSubmatchIndex(body[m[0]:nextStart]); op != nil {
				mm, _ := strconv.Atoi(body[m[0]+op[2] : m[0]+op[3]])
				ss, _ := strconv.Atoi(body[m[0]+op[4] : m[0]+op[5]])
				ms, _ := strconv.Atoi(body[m[0]+op[6] : m[0]+op[7]])
				ts = fmt.Sprintf("%02d:%02d.%03d", mm, ss, ms)
				atSec = float64(mm*60+ss) + float64(ms)/1000.0
				seg = strings.TrimSpace(body[m[0]+op[1] : nextStart])
			}
		}
		shots = append(shots, H3ShotSummary{Index: num, Timestamp: ts, AtSec: atSec, Text: seg})
	}
	return shots
}

// BuildH3ValidationReport 生成结构校验与自修报告供接口返回及审计使用。
func BuildH3ValidationReport(prompt, mode string, duration float64, repaired bool, attempts int, valErr error) H3ValidationReport {
	normalized := NormalizeH3Mode(mode)
	structured := ParseH3StructuredSections(prompt, normalized)
	rep := H3ValidationReport{
		Valid:            valErr == nil,
		Mode:             normalized,
		DurationSec:      H3PromptDuration(duration, 8),
		ShotCount:        len(structured.Shots),
		FieldsOrder:      ExpectedH3Fields(normalized),
		Repaired:         repaired,
		RepairAttempts:   attempts,
		DialogueTagCount: len(structured.DialogueTags),
	}
	if valErr != nil {
		rep.Errors = []string{valErr.Error()}
	}
	for _, dm := range h3DialogueTagRe.FindAllStringSubmatch(prompt, -1) {
		if !h3DialogueLangRe.MatchString(strings.TrimSpace(dm[1])) {
			rep.Warnings = append(rep.Warnings, "部分对白标签建议标注语言前缀，如 <d>[Chinese] ...</d>")
			break
		}
	}
	return rep
}
