package handlers_visual

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/draw"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"math"
	"net/http"
	"regexp"
	"strings"
)

var (
	continuityShotHeaderPattern = regexp.MustCompile(`(?i)\bintegrated_multimodal_description\s*:\s*(?:\[Shot\s*\d+\]\s*)?`)
	continuityShotTagPattern    = regexp.MustCompile(`(?i)\[Shot\s*\d+\]\s*(?:At\s+\d{2}:\d{2}\.\d{3},?\s*)?`)
	continuitySoundCutPattern   = regexp.MustCompile(`(?is)\n+\s*(?:overall_soundscape|non_diegetic_music)\s*:.*$`)
	continuityRefTagPattern     = regexp.MustCompile(`(?i)<(?:Picture|Video|Audio)\s*\d+>\s*`)
	continuityBibleTagPattern   = regexp.MustCompile(`(?i)\[(?:资产圣经|asset\s*bible)\s*[:：]\s*([^\]]+)\]`)

	// 中英文“重启构图/从零开始”禁忌短语，跨段接力时必须剥离，防止下段重回初始姿势。
	continuityRestartRegexes = []*regexp.Regexp{
		regexp.MustCompile(`(?i)\b(?:starting\s+)?from\s+the\s+(?:opening|initial|first)\s+(?:pose|frame|shot|position|stance)\b`),
		regexp.MustCompile(`(?i)\b(?:reset|return|back)\s+to\s+(?:the\s+)?(?:opening|initial|starting)\s+(?:pose|frame|position)\b`),
		regexp.MustCompile(`(?i)\b(?:begins?|starts?)\s+(?:slowly\s+)?(?:by|from|with)\b`),
		regexp.MustCompile(`(?i)\b(?:at\s+the\s+(?:very\s+)?(?:beginning|start)|initially|from\s+scratch|opening\s+pose|establishing\s+shot)\b`),
		regexp.MustCompile(`(?:从(?:首帧|第一帧|头|零)|回到(?:首帧|初始姿势|起始画面|开场))(?:开始)?`),
		regexp.MustCompile(`(?:保持首帧(?:姿势|构图)?|起始构图|初始站位|初始姿势|重新开始|开始缓缓|缓缓开始|镜头建立)`),
	}

	// 中英文“瞬时完成动作”短语，不得作为持久外貌约束透传至后续段，应转为既定态。
	continuityTransientPhrases = []string{
		"turns around", "turned around", "turns back", "turned back",
		"picks up", "picked up", "puts down", "put down",
		"opens the door", "opened the door", "closes the door", "closed the door",
		"sits down", "sat down", "stands up", "stood up",
		"takes off", "took off", "puts on", "reaches out",
		"grabs", "grabbed", "drops", "dropped",
		"nods", "nodded", "waves", "waved",
		"steps into", "stepped into", "walks over", "walks away",
		"jumps", "jumped", "leaps", "leaped", "bows", "kneels",
		"raises hand", "lowers hand", "looks back",
		"转身", "回过头", "回身", "伸手拿起", "拿起", "拾起", "放下",
		"推开门", "打开门", "关上门", "坐下", "站起身", "起身",
		"脱下", "穿上", "接过", "递出", "扔出", "点头", "挥手",
		"迈步进入", "走近", "跳起", "鞠躬", "跪下", "抬手", "放下手", "举起",
	}

	continuityTransientRewriteRules = []struct {
		pattern *regexp.Regexp
		replace string
	}{
		{regexp.MustCompile(`(?i)\bturns\s+around\b`), "has already turned around"},
		{regexp.MustCompile(`(?i)\bturns\s+back\b`), "has already turned back"},
		{regexp.MustCompile(`(?i)\bpicks\s+up\b`), "is already holding"},
		{regexp.MustCompile(`(?i)\bputs\s+down\b`), "has already put down"},
		{regexp.MustCompile(`(?i)\bopens\s+the\s+door\b`), "with the door already opened"},
		{regexp.MustCompile(`(?i)\bcloses\s+the\s+door\b`), "with the door now closed"},
		{regexp.MustCompile(`(?i)\bsits\s+down\b`), "is already seated"},
		{regexp.MustCompile(`(?i)\bstands\s+up\b`), "is already standing"},
		{regexp.MustCompile(`(?i)\btakes\s+off\b`), "has already taken off"},
		{regexp.MustCompile(`(?i)\bputs\s+on\b`), "is already wearing"},
		{regexp.MustCompile(`(?i)\bsteps\s+into\b`), "has already stepped into"},
		{regexp.MustCompile(`(?:已+)?伸手拿起`), "已握持"},
		{regexp.MustCompile(`(?:已+)?转身`), "已完成转身"},
		{regexp.MustCompile(`(?:已+)?(?:回过头|回身)`), "已转头面向"},
		{regexp.MustCompile(`(?:已+)?(?:拿起|拾起)`), "已拿起"},
		{regexp.MustCompile(`(?:已+)?放下`), "已放下"},
		{regexp.MustCompile(`(?:已+)?(?:推开门|打开门)`), "门已推开"},
		{regexp.MustCompile(`(?:已+)?关上门`), "门已合上"},
		{regexp.MustCompile(`(?:已+)?坐下`), "已处于坐姿"},
		{regexp.MustCompile(`(?:已+)?(?:站起身|起身)`), "已站立"},
		{regexp.MustCompile(`(?:已+)?迈步进入`), "已步入场景"},
	}

	// 持久属性白名单关键词：涵盖人物身份、五官、发型、服饰材质、光源色调、环境与机位美学。
	continuityPersistentKeywords = []string{
		"hair", "eye", "eyes", "face", "facial", "skin", "portrait", "appearance", "age", "identity",
		"wear", "wearing", "dressed", "coat", "jacket", "dress", "shirt", "suit", "skirt", "hat", "glasses",
		"silk", "cotton", "linen", "wool", "leather", "denim", "fabric", "texture", "material",
		"light", "lighting", "rim light", "backlight", "warm", "cool", "golden", "tungsten", "neon",
		"color", "palette", "tone", "mood", "atmosphere", "cinematic", "film", "35mm", "bokeh",
		"shallow depth", "camera", "lens", "framing", "style", "aesthetic", "background", "setting",
		"发", "发型", "发色", "瞳", "眼", "五官", "面容", "脸", "肤", "气质", "主角", "角色", "人物", "男主", "女主",
		"穿", "身着", "佩戴", "风衣", "大衣", "外套", "衬衫", "连衣裙", "西装", "牛仔", "丝绸", "皮革", "材质", "面料",
		"光", "逆光", "侧光", "暖光", "冷光", "色温", "色调", "配色", "影调", "氛围", "质感", "电影感", "画风",
		"机位", "景深", "镜头风格", "背景", "环境", "场景",
	}
)

func stripContinuityProtocolNoise(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	s = continuitySoundCutPattern.ReplaceAllString(s, "")
	s = continuityShotHeaderPattern.ReplaceAllString(s, "")
	s = continuityShotTagPattern.ReplaceAllString(s, "")
	s = continuityRefTagPattern.ReplaceAllString(s, "")
	s = continuityBibleTagPattern.ReplaceAllString(s, "$1")
	return strings.TrimSpace(strings.Join(strings.Fields(s), " "))
}

func stripContinuityRestartPhrases(s string) string {
	out := s
	for _, re := range continuityRestartRegexes {
		out = re.ReplaceAllString(out, " ")
	}
	out = strings.TrimSpace(strings.Join(strings.Fields(out), " "))
	return strings.Trim(out, ",;，；、 ")
}

func containsContinuityTransientAction(s string) bool {
	low := strings.ToLower(s)
	for _, pat := range continuityTransientPhrases {
		if strings.Contains(low, pat) {
			return true
		}
	}
	return false
}

func isPersistentContinuityClause(s string) bool {
	low := strings.ToLower(strings.TrimSpace(s))
	if low == "" || containsContinuityTransientAction(low) {
		return false
	}
	for _, kw := range continuityPersistentKeywords {
		if strings.Contains(low, kw) {
			return true
		}
	}
	return false
}

func splitContinuityClauses(text string) []string {
	repl := strings.NewReplacer(
		"\r\n", "\n",
		"。", "\n", "；", "\n", ";", "\n", ".", "\n",
		"，", "\n", ",", "\n", "、", "\n",
		" and ", "\n", " then ", "\n", " 然后 ", "\n", " 接着 ", "\n", " 并 ", "\n",
	)
	rawLines := strings.Split(repl.Replace(text), "\n")
	out := make([]string, 0, len(rawLines))
	for _, line := range rawLines {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func appendUniqueLock(dst []string, seen map[string]bool, clause string) []string {
	norm := strings.TrimSpace(strings.Trim(clause, ",.;，。； "))
	if norm == "" {
		return dst
	}
	key := strings.ToLower(norm)
	if seen[key] {
		return dst
	}
	seen[key] = true
	return append(dst, norm)
}

func convertTransientToEstablishedState(clause string) string {
	out := stripContinuityRestartPhrases(clause)
	if out == "" {
		return ""
	}
	for _, rule := range continuityTransientRewriteRules {
		out = rule.pattern.ReplaceAllString(out, rule.replace)
	}
	out = strings.ReplaceAll(out, "已已", "已")
	return strings.TrimSpace(strings.Join(strings.Fields(out), " "))
}

// ApplyMultiSegmentContinuityPolicy 在多段连续生成时剥离前段中英文重启构图词与瞬时动作词防重演，
// 仅透传持久外貌/光色/服饰锁，并将前段最后 1–4 条事件改写为“既定背景态（Established state）”承接后续动作。
func ApplyMultiSegmentContinuityPolicy(prevPrompts []string, curPrompt string, assetBible []string) string {
	locks := make([]string, 0, 8)
	seenLocks := map[string]bool{}

	for _, item := range assetBible {
		cleaned := stripContinuityProtocolNoise(item)
		for _, cl := range splitContinuityClauses(cleaned) {
			noRestart := stripContinuityRestartPhrases(cl)
			if noRestart == "" || containsContinuityTransientAction(noRestart) {
				continue
			}
			locks = appendUniqueLock(locks, seenLocks, noRestart)
		}
	}

	nonEmptyPrev := make([]string, 0, len(prevPrompts))
	for _, p := range prevPrompts {
		if cleaned := stripContinuityProtocolNoise(p); cleaned != "" {
			nonEmptyPrev = append(nonEmptyPrev, cleaned)
		}
	}

	rawEvents := make([]string, 0, 12)
	for _, prev := range nonEmptyPrev {
		for _, cl := range splitContinuityClauses(prev) {
			noRestart := stripContinuityRestartPhrases(cl)
			if noRestart == "" {
				continue
			}
			if isPersistentContinuityClause(noRestart) {
				locks = appendUniqueLock(locks, seenLocks, noRestart)
				continue
			}
			if est := convertTransientToEstablishedState(noRestart); est != "" {
				rawEvents = append(rawEvents, est)
			}
		}
	}
	if len(rawEvents) == 0 && len(nonEmptyPrev) > 0 {
		if fallback := convertTransientToEstablishedState(nonEmptyPrev[len(nonEmptyPrev)-1]); fallback != "" {
			rawEvents = append(rawEvents, fallback)
		}
	}
	if len(rawEvents) > 4 {
		rawEvents = rawEvents[len(rawEvents)-4:]
	}

	curClean := stripContinuityProtocolNoise(curPrompt)
	if len(nonEmptyPrev) > 0 {
		if stripped := stripContinuityRestartPhrases(curClean); stripped != "" {
			curClean = stripped
		}
	}

	parts := make([]string, 0, 3)
	if len(locks) > 0 {
		parts = append(parts, fmt.Sprintf("(Visual continuity locks: %s)", strings.Join(locks, "; ")))
	}
	if len(nonEmptyPrev) > 0 && len(rawEvents) > 0 {
		parts = append(parts, fmt.Sprintf(
			"Established state: %s — continue directly from the next continuous state without replaying prior completed actions.",
			strings.Join(rawEvents, "; "),
		))
	}
	if curClean != "" {
		parts = append(parts, curClean)
	}
	return strings.TrimSpace(strings.Join(parts, " "))
}

// PhysicalFiveStepChain 描述物理五步因果动作链：预备 -> 接触发力 -> 空间轨迹 -> 物理结果 -> 稳态收势。
type PhysicalFiveStepChain struct {
	Preparation       string `json:"preparation"`        // 1. 预备蓄势（起势前重心与视线准备）
	ContactForce      string `json:"contact_force"`      // 2. 接触发力（肢体/外力与物体的真实物理接触）
	SpatialTrajectory string `json:"spatial_trajectory"` // 3. 空间轨迹（运动方向、速度与空间路径）
	PhysicalOutcome   string `json:"physical_outcome"`   // 4. 物理结果（受迫形变、位移或环境联动反馈）
	SettledState      string `json:"settled_state"`      // 5. 稳态收势（动作落定后的自然静止或延续态势）
}

// FormatPhysicalFiveStepChain 将五步物理因果字段组装为连贯的时空物理动作描写。
func FormatPhysicalFiveStepChain(chain PhysicalFiveStepChain) string {
	steps := make([]string, 0, 5)
	for _, raw := range []string{
		chain.Preparation,
		chain.ContactForce,
		chain.SpatialTrajectory,
		chain.PhysicalOutcome,
		chain.SettledState,
	} {
		if s := strings.TrimSpace(raw); s != "" {
			steps = append(steps, s)
		}
	}
	return strings.Join(steps, " -> ")
}

// BuildPhysicalFiveStepGuidancePrompt 返回用于视频 AI 写作与分镜生成提示词模板的物理五步因果链强制规范。
func BuildPhysicalFiveStepGuidancePrompt(lang string) string {
	if strings.EqualFold(strings.TrimSpace(lang), "en") {
		return "Physical 5-step causality rule: every physical action must strictly progress through " +
			"(1) preparation/anticipation -> (2) physical contact & force application -> (3) spatial trajectory -> " +
			"(4) tangible physical outcome/reaction -> (5) settled end state."
	}
	return "物理五步因果链规范：所有动态动作描写必须严格遵循" +
		"「1.预备蓄势 → 2.接触发力 → 3.空间轨迹 → 4.物理结果 → 5.稳态收势」顺序推进，禁止瞬移或跳步。"
}

// EnhancePromptWithPhysicalFiveStep 将结构化物理五步因果链无损融入既有视频提示词。
func EnhancePromptWithPhysicalFiveStep(prompt string, chain *PhysicalFiveStepChain) string {
	base := strings.TrimSpace(prompt)
	if chain == nil {
		return base
	}
	formatted := FormatPhysicalFiveStepChain(*chain)
	if formatted == "" {
		return base
	}
	if base == "" {
		return formatted
	}
	return base + " " + formatted
}

// EncodeImageForVLM 将输入图像等比缩放至长边不超过 maxLong（上限 512px）并编码为 JPEG，
// 返回 (JPEG 字节切片, 可直接用于 VLM image_url 的 dataURL, error)；透明通道自动合成浅白底避免变黑。
func EncodeImageForVLM(raw []byte, maxLong int, jpegQ int) ([]byte, string, error) {
	if len(raw) == 0 {
		return nil, "", errors.New("输入图像为空，无法编码 VLM 缩图")
	}
	if maxLong <= 0 || maxLong > 512 {
		maxLong = 512
	}
	if jpegQ <= 0 || jpegQ > 100 {
		jpegQ = 85
	}

	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		if http.DetectContentType(raw) == "image/webp" {
			cp := append([]byte(nil), raw...)
			return cp, "data:image/webp;base64," + base64.StdEncoding.EncodeToString(cp), nil
		}
		return nil, "", fmt.Errorf("解码 VLM 输入图像失败: %w", err)
	}

	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	if sw <= 0 || sh <= 0 {
		return nil, "", errors.New("输入图像宽高无效")
	}

	dstW, dstH := sw, sh
	if longEdge := max(sw, sh); longEdge > maxLong {
		scale := float64(maxLong) / float64(longEdge)
		dstW = max(1, int(math.Round(float64(sw)*scale)))
		dstH = max(1, int(math.Round(float64(sh)*scale)))
	}

	var rgbImg *image.RGBA
	if dstW == sw && dstH == sh {
		rgbImg = image.NewRGBA(image.Rect(0, 0, sw, sh))
		draw.Draw(rgbImg, rgbImg.Bounds(), image.White, image.Point{}, draw.Src)
		draw.Draw(rgbImg, rgbImg.Bounds(), src, sb.Min, draw.Over)
	} else {
		rgbImg = resizeImageToRGBA(src, dstW, dstH)
	}

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, rgbImg, &jpeg.Options{Quality: jpegQ}); err != nil {
		return nil, "", fmt.Errorf("编码 VLM JPEG 缩图失败: %w", err)
	}
	outBytes := buf.Bytes()
	dataURL := "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(outBytes)
	return outBytes, dataURL, nil
}

// encodeImageDataURLForVLM 统一将参考/产物图片压缩编码为 ≤512px JPEG DataURL；若入参为非完整解码图片则退回原始 MIME Base64 兜底。
func encodeImageDataURLForVLM(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	if _, dataURL, err := EncodeImageForVLM(raw, 512, 85); err == nil && dataURL != "" {
		return dataURL
	}
	ct := http.DetectContentType(raw)
	if ct != "image/png" && ct != "image/jpeg" && ct != "image/webp" {
		ct = "image/png"
	}
	return "data:" + ct + ";base64," + base64.StdEncoding.EncodeToString(raw)
}
