package handlers_visual

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"unicode"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/srvor"
)

// gridCharacterBinding 描述多参考图/多角色分镜中单个角色的图号绑定、外貌穿搭与专属道具。
type gridCharacterBinding struct {
	RefIndex int    `json:"ref_index,omitempty"`
	Name     string `json:"name,omitempty"`
	Design   string `json:"design,omitempty"`
	Prop     string `json:"prop,omitempty"`
}

// gridVisualLock 锁定全套宫格分镜的单一画风媒介、主角定妆形象、多角色清单、连续主场景、统一光影色调与关键道具。
type gridVisualLock struct {
	ArtStyle        string                 `json:"art_style,omitempty"`
	CharacterDesign string                 `json:"character_design,omitempty"`
	Characters      []gridCharacterBinding `json:"characters,omitempty"`
	PrimaryScene    string                 `json:"primary_scene,omitempty"`
	LightingPalette string                 `json:"lighting_palette,omitempty"`
	KeyProps        string                 `json:"key_props,omitempty"`
}

const defaultPhotorealGridArtStyle = "写实电影实拍摄影质感，35mm自然胶片纹理，真实人体比例与自然光影（严禁2D动漫线稿、美漫或3D游戏CG混入）"

func resolveDefaultArtStyle(explicitArtStyle, storyPrompt, styleNotes string) string {
	if s := strings.TrimSpace(explicitArtStyle); s != "" {
		return s
	}
	combined := strings.ToLower(strings.TrimSpace(storyPrompt + " " + styleNotes))
	styleHints := []struct {
		kws  []string
		desc string
	}{
		{[]string{"水墨", "国风插画", "ink wash"}, "东方传统水墨电影插画风格，统一笔触与宣纸留白肌理，全片媒介一致"},
		{[]string{"赛璐璐", "日系动漫", "二次元", "anime", "cel"}, "精致日系二次元电影动画质感，统一细腻赛璐璐平涂上色与光影"},
		{[]string{"国漫", "国风动漫"}, "高精国漫电影动画风格，统一角色比例、线条粗细与国风材质光影"},
		{[]string{"美漫", "美式漫画", "comic"}, "统一美式漫画硬朗线稿与网点上色风格，严禁切回实拍照片"},
		{[]string{"3d", "cg渲染", "皮克斯", "虚幻引擎", "unreal"}, "统一3D电影级CG写实渲染风格，PBR物理材质与立体次表面散射光影"},
		{[]string{"黏土", "定格动画", "clay"}, "统一手作黏土定格动画微缩质感，保持指纹肌理与柔棚布光"},
		{[]string{"油画", "古典画", "oil painting"}, "统一古典学院派油画厚涂笔触与画布肌理，严禁混入现代数码或动漫线稿"},
		{[]string{"像素", "pixel art"}, "统一精致复古像素艺术风格，固定像素颗粒密度与调色板"},
		{[]string{"动漫", "卡通", "手绘", "插画", "漫画", "cartoon", "illustration"}, "统一电影级手绘动画插画画风，保持固定笔触、色阶与人物比例"},
	}
	for _, h := range styleHints {
		for _, kw := range h.kws {
			if strings.Contains(combined, kw) {
				return h.desc
			}
		}
	}
	return defaultPhotorealGridArtStyle
}

func isPhotorealArtStyle(artStyle string) bool {
	low := strings.ToLower(strings.TrimSpace(artStyle))
	if low == "" {
		return true
	}
	nonPhoto := []string{"动漫", "二次元", "国漫", "美漫", "漫画", "3d", "cg", "水墨", "油画", "像素", "黏土", "赛璐璐", "手绘", "插画", "卡通", "anime", "cartoon", "comic", "illustration", "cel", "oil painting"}
	for _, np := range nonPhoto {
		if strings.Contains(low, np) {
			return false
		}
	}
	return true
}

// stripFormattedLockPrefixes 反复剥离「画风：」「主角定妆：」等嵌套前缀，避免 style_bible 回填套娃。
func stripFormattedLockPrefixes(s string) string {
	out := strings.TrimSpace(s)
	prefixes := []string{"画风：", "主角定妆：", "主场景：", "光影色调：", "核心道具：", "画风:", "主角定妆:", "主场景:", "光影色调:", "核心道具:"}
	for {
		trimmed := out
		for _, p := range prefixes {
			if strings.HasPrefix(trimmed, p) {
				trimmed = strings.TrimSpace(strings.TrimPrefix(trimmed, p))
			}
		}
		if trimmed == out {
			break
		}
		out = trimmed
	}
	return out
}

// parseVisualLockFromStyleBible 从格式化后的 style_bible 文本反向拆分视觉锁字段，防止二次拼装套娃。
func parseVisualLockFromStyleBible(styleBible string) gridVisualLock {
	var parsed gridVisualLock
	clauses := strings.FieldsFunc(strings.TrimSpace(styleBible), func(r rune) bool {
		return r == '；' || r == ';' || r == '\n'
	})
	for _, raw := range clauses {
		c := strings.TrimSpace(raw)
		if c == "" {
			continue
		}
		switch {
		case strings.HasPrefix(c, "画风：") || strings.HasPrefix(c, "画风:"):
			if parsed.ArtStyle == "" {
				parsed.ArtStyle = stripFormattedLockPrefixes(c)
			}
		case strings.HasPrefix(c, "主角定妆：") || strings.HasPrefix(c, "主角定妆:"):
			if parsed.CharacterDesign == "" {
				parsed.CharacterDesign = stripFormattedLockPrefixes(c)
			}
		case strings.HasPrefix(c, "主场景：") || strings.HasPrefix(c, "主场景:"):
			if parsed.PrimaryScene == "" {
				parsed.PrimaryScene = stripFormattedLockPrefixes(c)
			}
		case strings.HasPrefix(c, "光影色调：") || strings.HasPrefix(c, "光影色调:"):
			if parsed.LightingPalette == "" {
				parsed.LightingPalette = stripFormattedLockPrefixes(c)
			}
		case strings.HasPrefix(c, "核心道具：") || strings.HasPrefix(c, "核心道具:"):
			if parsed.KeyProps == "" {
				parsed.KeyProps = stripFormattedLockPrefixes(c)
			}
		}
	}
	return parsed
}

func normalizeVisualLock(lock gridVisualLock, fallbackBible, explicitArtStyle, storyPrompt, styleNotes string) (gridVisualLock, string) {
	lock.ArtStyle = stripFormattedLockPrefixes(lock.ArtStyle)
	lock.CharacterDesign = stripFormattedLockPrefixes(lock.CharacterDesign)
	lock.PrimaryScene = stripFormattedLockPrefixes(lock.PrimaryScene)
	lock.LightingPalette = stripFormattedLockPrefixes(lock.LightingPalette)
	lock.KeyProps = stripFormattedLockPrefixes(lock.KeyProps)
	if len(lock.Characters) > 0 {
		cleanedChars := make([]gridCharacterBinding, 0, len(lock.Characters))
		charDescs := make([]string, 0, len(lock.Characters))
		for idx, ch := range lock.Characters {
			ch.Name = strings.TrimSpace(ch.Name)
			ch.Design = stripFormattedLockPrefixes(ch.Design)
			ch.Prop = strings.TrimSpace(ch.Prop)
			if ch.RefIndex <= 0 {
				ch.RefIndex = idx + 1
			}
			if ch.Design == "" && ch.Name == "" && ch.Prop == "" {
				continue
			}
			cleanedChars = append(cleanedChars, ch)
			label := ch.Name
			if label == "" {
				label = fmt.Sprintf("图%d角色", ch.RefIndex)
			}
			desc := label
			if ch.Design != "" {
				desc += "：" + ch.Design
			}
			if ch.Prop != "" {
				desc += "（专属道具：" + ch.Prop + "）"
			}
			charDescs = append(charDescs, desc)
		}
		lock.Characters = cleanedChars
		if len(cleanedChars) >= 2 && (lock.CharacterDesign == "" || (!strings.Contains(lock.CharacterDesign, "图2") && !strings.Contains(lock.CharacterDesign, "角色2"))) {
			lock.CharacterDesign = strings.Join(charDescs, "；")
		} else if len(cleanedChars) == 1 && lock.CharacterDesign == "" && len(charDescs) == 1 {
			lock.CharacterDesign = charDescs[0]
		}
	}

	bibleParsed := parseVisualLockFromStyleBible(fallbackBible)
	hasFormattedBible := bibleParsed.ArtStyle != "" || bibleParsed.CharacterDesign != "" || bibleParsed.PrimaryScene != "" || bibleParsed.LightingPalette != ""

	resolvedArt := resolveDefaultArtStyle(explicitArtStyle, storyPrompt, styleNotes)
	if lock.ArtStyle == "" && bibleParsed.ArtStyle != "" {
		lock.ArtStyle = bibleParsed.ArtStyle
	}
	if lock.ArtStyle == "" || (strings.TrimSpace(explicitArtStyle) != "" && lock.ArtStyle != strings.TrimSpace(explicitArtStyle)) {
		lock.ArtStyle = resolvedArt
	}
	if lock.CharacterDesign == "" {
		if bibleParsed.CharacterDesign != "" {
			lock.CharacterDesign = bibleParsed.CharacterDesign
		} else if !hasFormattedBible && strings.TrimSpace(fallbackBible) != "" && !strings.Contains(fallbackBible, "画风：") {
			lock.CharacterDesign = truncateRunes(strings.TrimSpace(fallbackBible), 60)
		}
	}
	if lock.PrimaryScene == "" {
		if bibleParsed.PrimaryScene != "" {
			lock.PrimaryScene = bibleParsed.PrimaryScene
		} else {
			notesTrim := stripFormattedLockPrefixes(styleNotes)
			if notesTrim != "" && !strings.Contains(notesTrim, "画风：") && !strings.Contains(notesTrim, "主角定妆：") {
				lock.PrimaryScene = truncateRunes(notesTrim, 50)
			} else {
				lock.PrimaryScene = truncateRunes(strings.TrimSpace(storyPrompt), 50)
			}
		}
	}
	if lock.LightingPalette == "" {
		if bibleParsed.LightingPalette != "" {
			lock.LightingPalette = bibleParsed.LightingPalette
		} else if atmo := extractAtmosphereStyleOnly(fallbackBible); atmo != "" && !strings.Contains(atmo, "画风：") {
			lock.LightingPalette = atmo
		} else {
			lock.LightingPalette = "全片统一自然光影方向、色温与对比度"
		}
	}
	if lock.KeyProps == "" && bibleParsed.KeyProps != "" {
		lock.KeyProps = bibleParsed.KeyProps
	}

	parts := []string{"画风：" + lock.ArtStyle}
	if lock.CharacterDesign != "" {
		parts = append(parts, "主角定妆："+lock.CharacterDesign)
	}
	if lock.PrimaryScene != "" {
		parts = append(parts, "主场景："+lock.PrimaryScene)
	}
	if lock.LightingPalette != "" {
		parts = append(parts, "光影色调："+lock.LightingPalette)
	}
	if lock.KeyProps != "" {
		parts = append(parts, "核心道具："+lock.KeyProps)
	}
	return lock, strings.Join(parts, "；")
}

func formatVisualLockForShot(lock gridVisualLock, styleBible string, isPureEnv bool) string {
	art := strings.TrimSpace(lock.ArtStyle)
	if isPureEnv {
		var parts []string
		if art != "" {
			parts = append(parts, "画风："+art)
		}
		if lock.PrimaryScene != "" {
			parts = append(parts, "主场景："+lock.PrimaryScene)
		}
		if lock.LightingPalette != "" {
			parts = append(parts, "光影色调："+lock.LightingPalette)
		} else if atmo := extractAtmosphereStyleOnly(styleBible); atmo != "" {
			parts = append(parts, "光影色调："+atmo)
		}
		return strings.Join(parts, "；")
	}
	var parts []string
	if art != "" {
		parts = append(parts, "画风："+art)
	}
	if lock.CharacterDesign != "" {
		parts = append(parts, "主角形象与穿搭："+lock.CharacterDesign)
	}
	if lock.PrimaryScene != "" {
		parts = append(parts, "连续主场景："+lock.PrimaryScene)
	}
	if lock.LightingPalette != "" {
		parts = append(parts, "光影色调："+lock.LightingPalette)
	}
	if lock.KeyProps != "" {
		parts = append(parts, "核心道具："+lock.KeyProps)
	}
	if len(parts) == 0 {
		return strings.TrimSpace(styleBible)
	}
	return strings.Join(parts, "；")
}

// formatVisualLockForActiveRefs 按本镜实际出镜角色下标 activeRefIndices 生成单镜视觉约束（单人镜头彻底剥离未出镜角色与武器防串词）。
func formatVisualLockForActiveRefs(lock gridVisualLock, styleBible string, isPureEnv bool, activeRefIndices []int) string {
	if isPureEnv || len(lock.Characters) < 2 || len(activeRefIndices) == 0 || len(activeRefIndices) >= len(lock.Characters) {
		return formatVisualLockForShot(lock, styleBible, isPureEnv)
	}
	activeSet := make(map[int]bool, len(activeRefIndices))
	for _, idx := range activeRefIndices {
		activeSet[idx] = true
	}
	var charParts []string
	for i, ch := range lock.Characters {
		refNo := ch.RefIndex
		if refNo <= 0 {
			refNo = i + 1
		}
		if !activeSet[refNo] {
			continue
		}
		label := fallbackStr(strings.TrimSpace(ch.Name), fmt.Sprintf("图%d角色", refNo))
		desc := fmt.Sprintf("本镜仅出镜图%d（%s）：%s", refNo, label, ch.Design)
		if isConcreteGridProp(ch.Prop) {
			desc += "；唯一专属道具：" + strings.TrimSpace(ch.Prop)
		}
		charParts = append(charParts, desc)
	}
	if len(charParts) == 0 {
		return formatVisualLockForShot(lock, styleBible, isPureEnv)
	}
	var parts []string
	if art := strings.TrimSpace(lock.ArtStyle); art != "" {
		parts = append(parts, "画风："+art)
	}
	parts = append(parts, strings.Join(charParts, "；"))
	if lock.PrimaryScene != "" {
		parts = append(parts, "连续主场景："+lock.PrimaryScene)
	}
	if lock.LightingPalette != "" {
		parts = append(parts, "光影色调："+lock.LightingPalette)
	}
	return strings.Join(parts, "；")
}

func normalizeDiversityRunes(s string) []rune {
	out := make([]rune, 0, len(s))
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			out = append(out, r)
		}
	}
	return out
}

func sharedPrefixRuneLen(a, b []rune) int {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	i := 0
	for i < n && a[i] == b[i] {
		i++
	}
	return i
}

func runeBigramJaccard(a, b []rune) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	makeSet := func(rs []rune) map[string]struct{} {
		m := make(map[string]struct{}, len(rs))
		if len(rs) == 1 {
			m[string(rs)] = struct{}{}
			return m
		}
		for i := 0; i < len(rs)-1; i++ {
			m[string(rs[i:i+2])] = struct{}{}
		}
		return m
	}
	sa, sb := makeSet(a), makeSet(b)
	inter := 0
	for k := range sa {
		if _, ok := sb[k]; ok {
			inter++
		}
	}
	union := len(sa) + len(sb) - inter
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

func normalizeEnglishWords(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9')
	})
}

func wordBigramJaccard(a, b []string) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	makeSet := func(ws []string) map[string]struct{} {
		m := make(map[string]struct{}, len(ws))
		if len(ws) == 1 {
			m[ws[0]] = struct{}{}
			return m
		}
		for i := 0; i < len(ws)-1; i++ {
			m[ws[i]+" "+ws[i+1]] = struct{}{}
		}
		return m
	}
	sa, sb := makeSet(a), makeSet(b)
	inter := 0
	for k := range sa {
		if _, ok := sb[k]; ok {
			inter++
		}
	}
	union := len(sa) + len(sb) - inter
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

// validateGridPlanDiversity 校验全套宫格分镜在中文静帧词与英文动作词两端的差异化程度，阻止复制照抄与机械复读。
func validateGridPlanDiversity(shots []gridStoryboardShotMeta) (bool, []string) {
	n := len(shots)
	if n <= 1 {
		return true, nil
	}
	var reasons []string
	visRunes := make([][]rune, n)
	engWords := make([][]string, n)
	for i, s := range shots {
		visRunes[i] = normalizeDiversityRunes(s.VisualPrompt)
		engWords[i] = normalizeEnglishWords(s.MotionPrompt)
	}

	prefixPairs, simPairs, exactVis := 0, 0, 0
	engExact, engSim := 0, 0
	var firstExactPair, firstPrefixPair, firstSimPair, firstEngPair string
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			if len(visRunes[i]) > 0 && string(visRunes[i]) == string(visRunes[j]) {
				exactVis++
				if firstExactPair == "" {
					firstExactPair = fmt.Sprintf("#%d与#%d", shots[i].Index, shots[j].Index)
				}
			} else if minLen := min(len(visRunes[i]), len(visRunes[j])); minLen > 0 {
				if pref := sharedPrefixRuneLen(visRunes[i], visRunes[j]); pref >= 16 && float64(pref)/float64(minLen) > 0.40 {
					prefixPairs++
					if firstPrefixPair == "" {
						firstPrefixPair = fmt.Sprintf("#%d与#%d", shots[i].Index, shots[j].Index)
					}
				}
				if runeBigramJaccard(visRunes[i], visRunes[j]) >= 0.55 {
					simPairs++
					if firstSimPair == "" {
						firstSimPair = fmt.Sprintf("#%d与#%d", shots[i].Index, shots[j].Index)
					}
				}
			}

			if len(engWords[i]) > 0 && strings.Join(engWords[i], " ") == strings.Join(engWords[j], " ") {
				engExact++
				if firstEngPair == "" {
					firstEngPair = fmt.Sprintf("#%d与#%d", shots[i].Index, shots[j].Index)
				}
			} else if wordBigramJaccard(engWords[i], engWords[j]) >= 0.52 {
				engSim++
				if firstEngPair == "" {
					firstEngPair = fmt.Sprintf("#%d与#%d", shots[i].Index, shots[j].Index)
				}
			}
		}
	}

	if exactVis > 0 {
		reasons = append(reasons, fmt.Sprintf("存在 %d 对中文静帧词完全相同（如 %s），严禁复制粘贴相同描写", exactVis, firstExactPair))
	}
	if prefixPairs > 0 {
		reasons = append(reasons, fmt.Sprintf("存在 %d 对中文提示词共享超长相同开头（如 %s），必须改为各镜专属景别与机位开头", prefixPairs, firstPrefixPair))
	}
	maxSim := 1
	if n >= 9 {
		maxSim = 2
	}
	if simPairs > maxSim {
		reasons = append(reasons, fmt.Sprintf("存在 %d 对中文提示词字面高度雷同（如 %s），须大幅拉开景别、动作与焦点差异", simPairs, firstSimPair))
	}

	phraseCount := map[string]int{}
	for _, ws := range engWords {
		if len(ws) < 6 {
			continue
		}
		seen := map[string]bool{}
		for k := 0; k <= len(ws)-6; k++ {
			ph := strings.Join(ws[k:k+6], " ")
			if !seen[ph] {
				seen[ph] = true
				phraseCount[ph]++
			}
		}
	}
	repeatedPhrase := ""
	limitRep := max(2, n/2)
	for ph, cnt := range phraseCount {
		if cnt > limitRep {
			repeatedPhrase = ph
			break
		}
	}
	totalPairs := n * (n - 1) / 2
	if engExact > 0 || float64(engSim) > float64(totalPairs)*0.20 {
		reasons = append(reasons, fmt.Sprintf("英文 motion_prompt 存在高度复读（如 %s），请删除人物外貌与环境设定重述，只写纯运镜与起止动态", firstEngPair))
	}
	if repeatedPhrase != "" {
		reasons = append(reasons, fmt.Sprintf("超过半数镜头的英文动作词都在重复静态设定短语 %q，请精简为纯粹镜头运动+物理动作变化", repeatedPhrase))
	}
	return len(reasons) == 0, reasons
}

// shotIsNonFaceScene 判断当前镜头是否聚焦空镜、微距局部、全景远景或背影（非主角正面人脸镜头）。
func shotIsNonFaceScene(shot gridStoryboardShotMeta) bool {
	head := strings.ToLower(strings.TrimSpace(shot.Title + " " + shot.ShotSize))
	body := strings.ToLower(strings.TrimSpace(shot.VisualPrompt + " " + shot.MotionPrompt))
	faceHints := []string{"面部", "人脸", "五官", "眼神", "面容", "脸颊", "侧脸", "微笑", "神情", "面庞", "目光", "湿发特写", "正脸", "face", "eyes", "cheek", "expression"}
	for _, fh := range faceHints {
		if strings.Contains(head, fh) {
			return false
		}
	}
	nonFaceHints := []string{
		"雨滴", "水洼", "倒影", "空镜", "脚步", "鞋", "背影", "背面", "下摆", "衣摆", "衣领", "领口",
		"袖口", "手部", "指尖", "全景", "大远景", "远景", "霓虹", "橱窗", "街道", "行人", "环境",
		"天空", "云层", "夕阳", "落日", "照片", "信封", "火漆", "手套", "胶卷", "木箱", "乌篷船", "船影", "江面",
		"raindrop", "puddle", "reflection", "back view", "walking away", "over the shoulder",
		"empty street", "wide shot", "establishing", "hem", "collar", "cuff", "footstep", "shoe", "details",
		"sky", "sunset", "clouds", "photo", "envelope", "wax seal", "gloved hand", "film reel", "boat receding",
	}
	for _, nf := range nonFaceHints {
		if strings.Contains(head, nf) {
			return true
		}
	}
	for _, fh := range faceHints {
		if strings.Contains(body, fh) {
			return false
		}
	}
	for _, nf := range nonFaceHints {
		if strings.Contains(body, nf) {
			return true
		}
	}
	return false
}

// shotIsPureEnvironmentOrProp 识别纯天空/空镜/道具微距/远景行船镜头（严禁向此类镜头塞入主角外貌或锚点图）。
func shotIsPureEnvironmentOrProp(shot gridStoryboardShotMeta) bool {
	head := strings.ToLower(strings.TrimSpace(shot.Title + " " + shot.ShotSize))
	body := strings.ToLower(strings.TrimSpace(shot.VisualPrompt + " " + shot.MotionPrompt))
	pureHints := []string{
		"天空", "云层", "夕阳破云", "落日", "老照片", "黑白照", "旧照", "照片细节", "信封", "火漆", "手套",
		"手握胶卷", "胶卷特写", "木箱特写", "乌篷船", "船影", "江雾行船", "江雾收尾", "空镜", "微距",
		"sky", "sunset", "clouds", "black-and-white photo", "old pier", "wax-sealed envelope", "gloved hand",
		"film reel", "covered boat", "boat receding", "macro top-down",
	}
	// 若明确主体就是人物正面出场（如坐船头/街头人物特写），则不误判为空镜；但手部/道具/照片/天空/行船远景必须屏蔽主角全身插入
	if strings.Contains(head, "回望") || strings.Contains(head, "微笑") || strings.Contains(body, "sitting on the boat bow") || strings.Contains(body, "reporter's face") {
		return false
	}
	combined := head + " " + body
	for _, h := range pureHints {
		if strings.Contains(combined, h) {
			return true
		}
	}
	return false
}

// extractAtmosphereStyleOnly 从 style_bible 过滤掉人物外貌/穿搭描写，仅保留全片统一的光线、色调、季节气候与影调描述。
func extractAtmosphereStyleOnly(styleBible string) string {
	clauses := strings.FieldsFunc(strings.TrimSpace(styleBible), func(r rune) bool {
		return r == '。' || r == '；' || r == '\n' || r == '.' || r == ';'
	})
	charWords := []string{
		"主角", "女记者", "记者", "女性", "女子", "男子", "人物", "人设",
		"身穿", "着卡其", "穿着", "风衣", "牛仔裤", "西装", "皮鞋", "短发", "长发", "外貌", "五官", "神情", "冷峻", "干练",
		"protagonist", "reporter", "woman", "man", "character", "wearing", "trench coat", "jacket", "jeans", "hair",
	}
	atmoWords := []string{
		"光", "影", "色", "调", "质感", "气候", "雨", "雾", "清晨", "黄昏", "夕阳", "冷", "暖", "灰", "氛围", "电影",
		"light", "lighting", "tone", "palette", "color", "mood", "atmosphere", "cinematic", "mist", "rain", "warm", "cool",
	}
	kept := make([]string, 0, len(clauses))
	for _, raw := range clauses {
		c := strings.TrimSpace(raw)
		if c == "" {
			continue
		}
		low := strings.ToLower(c)
		hasChar := false
		for _, cw := range charWords {
			if strings.Contains(low, cw) {
				hasChar = true
				break
			}
		}
		if hasChar {
			continue
		}
		hasAtmo := false
		for _, aw := range atmoWords {
			if strings.Contains(low, aw) {
				hasAtmo = true
				break
			}
		}
		if hasAtmo {
			kept = append(kept, c)
		}
	}
	return strings.Join(kept, "，")
}

// enforceShotVisualDifferentiation 作为二轮重写后的终态安全网，清理残余公共长前缀与重复句并强化每镜独立构图主语。
func enforceShotVisualDifferentiation(shots []gridStoryboardShotMeta, styleBible string) []gridStoryboardShotMeta {
	if len(shots) <= 1 {
		return shots
	}
	out := append([]gridStoryboardShotMeta(nil), shots...)
	runesList := make([][]rune, len(out))
	for i := range out {
		runesList[i] = []rune(strings.TrimSpace(out[i].VisualPrompt))
	}
	commonPref := sharedPrefixRuneLen(runesList[0], runesList[1])
	for i := 2; i < len(runesList) && commonPref > 0; i++ {
		if p := sharedPrefixRuneLen(runesList[0][:commonPref], runesList[i]); p < commonPref {
			commonPref = p
		}
	}
	// 若半数以上镜共享超过 18 字的相同开头（典型照抄人设长段），只截取后半独有部分并前置专属景别机位标签
	angles := []string{"低机位仰拍", "平视建置", "高角度俯拍", "极近微距", "侧面跟拍", "过肩视角", "浅景深特写", "斜角透视", "远景剪影"}
	backupMotions := []string{
		"Slow steady push-in framing the opening arrival as misty atmosphere builds narrative tension.",
		"Intimate close-up tracking an unexpected visual trigger that shifts the character's focus.",
		"Smooth forward tracking glide as the character turns decisively and steps toward a new area.",
		"Wide lateral dolly crossing reflective pavement as pacing accelerates into the next beat.",
		"Sharp macro focus rack revealing a meaningful clue illuminated by changing ambient glow.",
		"Controlled over-the-shoulder push entering a contrasting threshold with shifting light warmth.",
		"Expressive medium hold capturing rising emotional tension and meaningful eye contact.",
		"Subtle dynamic gesture exchanging a key prop at the story's emotional turning point.",
		"Slow receding pull-back watching the silhouette move forward into the closing horizon.",
	}
	seenVis := map[string]int{}
	seenMot := map[string]int{}
	for i := range out {
		if strings.TrimSpace(out[i].StoryBeat) == "" {
			out[i].StoryBeat = storyBeatForShotIndex(out[i].Index, len(out))
		}
		vp := strings.TrimSpace(out[i].VisualPrompt)
		if commonPref >= 18 && len([]rune(vp)) > commonPref+10 {
			vp = strings.TrimLeft(string([]rune(vp)[commonPref:]), "，。；：、 ")
		}
		keyVis := string(normalizeDiversityRunes(vp))
		seenVis[keyVis]++
		if seenVis[keyVis] > 1 || vp == "" {
			ang := angles[i%len(angles)]
			focus := truncateRunes(out[i].Title, 16)
			vp = fmt.Sprintf("【%s·%s·%s】紧随「%s」剧情推进聚焦%s新动作与构图变化，%s（氛围基调：%s）", out[i].ShotSize, out[i].CameraMovement, ang, out[i].StoryBeat, focus, fallbackStr(vp, "呈现差异化景别与行动瞬间"), truncateRunes(styleBible, 30))
		} else if !strings.Contains(vp, out[i].ShotSize) {
			vp = fmt.Sprintf("【%s · %s · %s】%s", out[i].ShotSize, out[i].CameraMovement, angles[i%len(angles)], vp)
		}
		out[i].VisualPrompt = vp

		mp := sanitizeGridMotionPrompt(out[i].MotionPrompt)
		keyMot := strings.Join(normalizeEnglishWords(mp), " ")
		seenMot[keyMot]++
		if seenMot[keyMot] > 1 || mp == "" {
			mp = backupMotions[i%len(backupMotions)]
		}
		out[i].MotionPrompt = mp
	}
	return out
}

// shotNeedsProtagonistAnchor 判断该分镜是否需要绑定主角定妆与连续人物/场景一致性锚点；优先尊重显式 has_protagonist 标记。
func shotNeedsProtagonistAnchor(shot gridStoryboardShotMeta) bool {
	if shot.HasProtagonist != nil {
		return *shot.HasProtagonist
	}
	return !shotIsPureEnvironmentOrProp(shot)
}

// buildMasterAnchorPrompt 为无用户参考图模式生成正面清晰的主角定妆+主场景+唯一画风基准图提示词。
func buildMasterAnchorPrompt(lock gridVisualLock, styleBible, cleanStory string) string {
	return buildMasterAnchorPromptWithMode(lock, styleBible, cleanStory, len(lock.Characters) >= 2)
}

func buildMasterAnchorPromptWithMode(lock gridVisualLock, styleBible, cleanStory string, multiChar bool) string {
	var parts []string
	if s := strings.TrimSpace(lock.ArtStyle); s != "" {
		parts = append(parts, "统一画风媒介："+s)
	}
	if s := strings.TrimSpace(lock.CharacterDesign); s != "" {
		parts = append(parts, "角色定妆特征与全套穿搭："+s)
	}
	if s := strings.TrimSpace(lock.PrimaryScene); s != "" {
		parts = append(parts, "连续主场景环境："+s)
	}
	if s := strings.TrimSpace(lock.LightingPalette); s != "" {
		parts = append(parts, "全局光影色调："+s)
	}
	if s := strings.TrimSpace(lock.KeyProps); s != "" {
		parts = append(parts, "关键道具："+s)
	}
	if len(parts) == 0 {
		parts = append(parts, fallbackStr(styleBible, cleanStory))
	}
	if multiChar {
		return fmt.Sprintf("【全片多角色同框与场景一致性定妆基准图】所有主要角色按分工同框站立中全景，清晰区分每位角色的脸型五官、发色发型、服装穿着与各自专属道具（严禁角色长相同脸或互换道具），背景清晰呈现主场景建筑与统一光影，无文字水印。%s", strings.Join(parts, "；"))
	}
	return fmt.Sprintf("【全片主角与场景一致性定妆基准图】单一主角正面自然站立七分身中全景，面部五官清晰正视镜头、无遮挡、无夸张表情，发型发色、真实匀称体型与全套上衣下装鞋履清晰完整，背景清晰呈现主场景建筑/赛道材质与统一光影，无多余人物干扰，无文字水印。%s", strings.Join(parts, "；"))
}

// buildEmptySceneAnchorPrompt 生成纯无人、无杂物的连续主场景环境参考板（供带用户参考图模式锁画风/场景/光影，彻底杜绝人物姿态坍缩）。
func buildEmptySceneAnchorPrompt(lock gridVisualLock, styleBible string) string {
	var parts []string
	if s := strings.TrimSpace(lock.ArtStyle); s != "" {
		parts = append(parts, "统一画风媒介："+s)
	}
	if s := strings.TrimSpace(lock.PrimaryScene); s != "" {
		parts = append(parts, "连续主场景环境："+s)
	}
	if s := strings.TrimSpace(lock.LightingPalette); s != "" {
		parts = append(parts, "全局光影色调："+s)
	}
	if len(parts) == 0 {
		parts = append(parts, fallbackStr(extractAtmosphereStyleOnly(styleBible), "写实电影实拍自然外景"))
	}
	return fmt.Sprintf("【全片主场景纯空镜环境基准板】广角平视纯粹空景环境参考图，画面中绝对不能出现任何人物、人影、背影、身体局部或遗落草帽/包袋等个人随身物品！仅清晰稳定呈现主场景地面/赛道/建筑/海天背景材质、唯一艺术画风与全局光线色温，无文字水印。%s", strings.Join(parts, "；"))
}

func isConcreteGridProp(s string) bool {
	t := strings.ToLower(strings.TrimSpace(s))
	switch t {
	case "", "无", "none", "null", "n/a", "无道具", "无特殊道具", "无专属道具", "无明确道具":
		return false
	default:
		return true
	}
}

func hasCanonicalProps(lock gridVisualLock) bool {
	for _, ch := range lock.Characters {
		if isConcreteGridProp(ch.Prop) {
			return true
		}
	}
	return isConcreteGridProp(lock.KeyProps)
}

func shotMentionsCanonicalProp(prompt string, lock gridVisualLock) bool {
	lowP := strings.ToLower(prompt)
	var propSources []string
	for _, ch := range lock.Characters {
		if isConcreteGridProp(ch.Prop) {
			propSources = append(propSources, ch.Prop)
		}
	}
	if isConcreteGridProp(lock.KeyProps) {
		propSources = append(propSources, lock.KeyProps)
	}
	if len(propSources) == 0 {
		return false
	}
	combinedProps := strings.ToLower(strings.Join(propSources, " "))
	for _, kw := range []string{"武士刀", "长刀", "太刀", "短刀", "匕首", "刀锋", "刀刃", "刀鞘", "剑", "手枪", "左轮", "步枪", "长枪", "枪", "刀", "伞", "咖啡杯", "书", "戒", "镜", "笛", "扇"} {
		if strings.Contains(combinedProps, kw) && strings.Contains(lowP, kw) {
			return true
		}
	}
	return false
}

// buildPropSheetAnchorPrompt 生成纯无人物的静物道具造型定妆参考板提示词，锁定全片武器/关键道具的唯一尺寸与结构外观。
func buildPropSheetAnchorPrompt(lock gridVisualLock, styleBible string) string {
	var propEntries []string
	for i, ch := range lock.Characters {
		if !isConcreteGridProp(ch.Prop) {
			continue
		}
		refNo := ch.RefIndex
		if refNo <= 0 {
			refNo = i + 1
		}
		pos := fmt.Sprintf("第%d件", len(propEntries)+1)
		if len(propEntries) == 0 {
			pos = "左侧"
		} else if len(propEntries) == 1 {
			pos = "右侧"
		}
		label := fallbackStr(strings.TrimSpace(ch.Name), fmt.Sprintf("图%d角色", refNo))
		propEntries = append(propEntries, fmt.Sprintf("%s放置【%s专属道具】：%s", pos, label, strings.TrimSpace(ch.Prop)))
	}
	if len(propEntries) == 0 && isConcreteGridProp(lock.KeyProps) {
		propEntries = append(propEntries, "中央清晰平放【全片核心道具】："+strings.TrimSpace(lock.KeyProps))
	}
	art := fallbackStr(strings.TrimSpace(lock.ArtStyle), extractAtmosphereStyleOnly(styleBible))
	light := fallbackStr(strings.TrimSpace(lock.LightingPalette), "纯净中性棚拍漫反射光，清晰呈现金属刃面与材质结构纹理")
	return fmt.Sprintf("【全片核心道具造型固定参考板】纯静物俯拍展示图，简洁素净浅灰石材展台桌面%s。100%%清晰展示每件道具真实长度比例、轮廓弧度、材质纹理、护手/刀柄/刀鞘/枪管套筒细节；画面中绝对禁止出现任何人物、人脸、手指或身体部位，无文字标注水印。统一画风：%s；光影：%s",
		strings.Join(propEntries, "；"), fallbackStr(art, "写实电影实拍摄影质感"), light)
}

func classifyWeaponFamily(s string) (hasBlade, hasPistol, hasRifle bool) {
	low := strings.ToLower(s)
	for _, kw := range []string{"武士刀", "日本武士刀", "长刀", "太刀", "佩刀", "砍刀", "匕首", "短刀", "刀", "剑", "利刃"} {
		if strings.Contains(low, kw) {
			hasBlade = true
			break
		}
	}
	for _, kw := range []string{"半自动手枪", "手枪", "左轮", "pistol", "handgun", "revolver"} {
		if strings.Contains(low, kw) {
			hasPistol = true
			break
		}
	}
	for _, kw := range []string{"突击步枪", "步枪", "长枪", "狙击枪", "冲锋枪", "机关枪", "霰弹枪", "rifle", "shotgun"} {
		if strings.Contains(low, kw) {
			hasRifle = true
			break
		}
	}
	return hasBlade, hasPistol, hasRifle
}

// buildWeaponExclusionNegative 根据本镜出镜角色清单生成跨角色武器防串扰与防枪械变型负向约束词。
func buildWeaponExclusionNegative(lock gridVisualLock, activeRefIndices []int) string {
	var neg []string
	activeSet := map[int]bool{}
	for _, idx := range activeRefIndices {
		activeSet[idx] = true
	}
	var activeBlade, activePistol, activeRifle bool
	var inactiveBlade, inactivePistol, inactiveRifle bool
	for i, ch := range lock.Characters {
		refNo := ch.RefIndex
		if refNo <= 0 {
			refNo = i + 1
		}
		isAct := len(activeSet) == 0 || activeSet[refNo]
		b, p, r := classifyWeaponFamily(ch.Prop + " " + ch.Name)
		if isAct {
			activeBlade = activeBlade || b
			activePistol = activePistol || p
			activeRifle = activeRifle || r
		} else {
			inactiveBlade = inactiveBlade || b
			inactivePistol = inactivePistol || p
			inactiveRifle = inactiveRifle || r
		}
	}
	if len(lock.Characters) == 0 {
		activeBlade, activePistol, activeRifle = classifyWeaponFamily(lock.KeyProps)
	}
	if inactiveBlade && !activeBlade {
		neg = append(neg, "刀，长刀，武士刀，匕首，短刀，剑，利刃，刀柄，刀鞘，持刀")
	}
	if (inactivePistol || inactiveRifle) && !activePistol && !activeRifle {
		neg = append(neg, "枪，手枪，步枪，突击步枪，长枪，枪口，持枪，枪火，开枪")
	}
	if activePistol && !activeRifle {
		neg = append(neg, "突击步枪，长步枪，步枪，冲锋枪，机关枪，狙击枪，长枪管，枪托，瞄准镜，双人持步枪")
	}
	if len(lock.Characters) >= 2 && hasCanonicalProps(lock) {
		neg = append(neg, "武器互换，持刀者拿枪，持枪者拿刀，两人同持枪，两人同持刀，道具外观不一致，换刀，匕首替代长刀，短刀替代长刀")
	}
	return strings.Join(neg, "，")
}

// buildGridConsistencyNegativeGuard 汇总防畸变、防画风撕裂、防人物换脸换衣与防场景跳变的负面约束词。
func buildGridConsistencyNegativeGuard(ctx context.Context, d *common.Deps, lock gridVisualLock, isPureEnv bool) string {
	return buildGridConsistencyNegativeGuardWithOptions(ctx, d, lock, isPureEnv, false)
}

func buildGridConsistencyNegativeGuardWithOptions(ctx context.Context, d *common.Deps, lock gridVisualLock, isPureEnv, allowMultiChar bool) string {
	neg := common.BuildDefaultPerformanceNegativeGuard(ctx, d, "zh")
	extra := "画风突变，人物换脸，发型发色改变，服装款式颜色突变，体型夸张变形，场景无故切换至异地，多手多指，五官扭曲，面部白色颗粒点，水钻状汗珠，高反差亮白斑点，密集水珠白点，闪烁噪点"
	if allowMultiChar {
		extra += "，两人长相相同，两人发色相同，同一张脸重复出现，人物融合成一人，武器道具互换"
	} else {
		extra += "，双人分身"
	}
	if isPhotorealArtStyle(lock.ArtStyle) {
		extra += "，2D动漫，漫画粗黑线条，赛璐璐插画，美漫肌肉画风，3D游戏CG渲染"
	}
	if isPureEnv {
		extra += "，主角全身像，无关人物入镜"
	}
	if neg != "" {
		return neg + "；" + extra
	}
	return extra
}

func buildNarrativeArcGuide(gridCount int) string {
	switch gridCount {
	case 6:
		return "#1 起(主场景开端建置) -> #2 承(同场景触发事件) -> #3 承(同场景动作加速推进) -> #4 转(同场景局部细节/视角转折) -> #5 高潮(同场景情绪/动作核心爆发) -> #6 合(同场景结局余韵收束)"
	case 9:
		return "#1-#2 起(同一主场景开场建置->触发事件) -> #3-#4 承(同一主场景起动->动作推进与局部变化) -> #5-#6 转(同一主场景近景情绪/局部视角切换转折) -> #7-#8 高潮(同一主场景核心冲刺或互动爆发) -> #9 合(同一主场景结局余韵收尾)"
	case 18:
		return "#1-#3 起(主场景开端与线索建置) -> #4-#8 承(同场景行动展开与节奏推进) -> #9-#12 转(同场景视角切换与冲突转折) -> #13-#16 高潮(同场景核心爆发与情绪释放) -> #17-#18 合(同场景余韵收尾)"
	default:
		return "#1-#4 起(主场景开端建置与触发) -> #5-#10 承(同场景持续推进与历程) -> #11-#16 转(同场景转折揭示与视角变局) -> #17-#22 高潮(同场景高能爆发与释放) -> #23-#25 合(同场景收束落幕)"
	}
}

// validateGridNarrativeProgression 校验宫格分镜是否按时间线起承转合推进剧情，阻止无剧情推进的原地摆拍写真。
func validateGridNarrativeProgression(shots []gridStoryboardShotMeta) (bool, []string) {
	n := len(shots)
	if n <= 1 {
		return true, nil
	}
	var reasons []string
	beatSet := map[string]struct{}{}
	nonEmptyBeats := 0
	staticStallHints := []string{"站立", "站在", "原地", "静止", "久站", "凝立", "矗立", "standing still", "stands still", "motionless"}
	progressActionHints := []string{
		"走", "迈", "推", "转身", "拿起", "查看", "亮起", "穿过", "进入", "抬", "伸", "落座", "坐下",
		"递", "翻开", "打开", "跑", "回头", "接起", "停下", "离去", "走向", "奔向", "微笑", "合上", "握", "指",
		"walk", "step", "open", "turn", "reach", "enter", "pick", "look", "move", "cross", "sit", "smile",
		"lift", "grab", "stride", "push", "pull", "close", "unfold", "glance", "approach", "leave", "splash", "roll",
	}
	stalledCount := 0
	for _, s := range shots {
		if b := strings.TrimSpace(s.StoryBeat); b != "" {
			nonEmptyBeats++
			beatSet[b] = struct{}{}
		}
		text := strings.ToLower(s.Title + " " + s.VisualPrompt + " " + s.MotionPrompt)
		hasStatic := false
		for _, h := range staticStallHints {
			if strings.Contains(text, h) {
				hasStatic = true
				break
			}
		}
		if hasStatic {
			hasProgress := false
			for _, h := range progressActionHints {
				if strings.Contains(text, h) {
					hasProgress = true
					break
				}
			}
			if !hasProgress {
				stalledCount++
			}
		}
	}
	if n >= 6 {
		if nonEmptyBeats < n-1 {
			reasons = append(reasons, fmt.Sprintf("缺少剧情发展节拍 story_beat（当前仅 %d/%d 镜有标注），每镜必须标注起承转合阶段与事件节拍", nonEmptyBeats, n))
		}
		minUnique := max(3, n/2)
		if len(beatSet) < minUnique {
			reasons = append(reasons, fmt.Sprintf("剧情节拍 story_beat 种类过少（仅 %d 种），必须体现起→承→转→高潮→合的时间线递进", len(beatSet)))
		}
	}
	if stalledCount > n/2 {
		reasons = append(reasons, fmt.Sprintf("有 %d/%d 镜停留在原地静止站立摆拍而缺乏推进动作，请按剧情时间线编排连续行动、空间转移与转折收束", stalledCount, n))
	}
	return len(reasons) == 0, reasons
}

// gridRefIdentity 记录 VLM 对用户上传的单个参考图客观视觉身份的抽取结果。
type gridRefIdentity struct {
	RefIndex       int    `json:"ref_index,omitempty"`
	Summary        string `json:"summary"`
	Gender         string `json:"gender"`          // female | male | unknown
	HairDesc       string `json:"hair_desc"`       // 如 银灰色齐肩短发（侧边有白色丝带）
	OriginalOutfit string `json:"original_outfit"` // 原图穿着
	OriginalScene  string `json:"original_scene"`  // 原图背景（用于提示忽略无关旧背景）
}

func normalizeRefIdentity(id *gridRefIdentity, fallbackIdx int) bool {
	if id == nil {
		return false
	}
	if id.RefIndex <= 0 {
		id.RefIndex = fallbackIdx
	}
	id.Summary = strings.TrimSpace(id.Summary)
	id.Gender = strings.ToLower(strings.TrimSpace(id.Gender))
	id.HairDesc = strings.TrimSpace(id.HairDesc)
	id.OriginalOutfit = strings.TrimSpace(id.OriginalOutfit)
	id.OriginalScene = strings.TrimSpace(id.OriginalScene)
	if id.Summary == "" && id.Gender == "" && id.HairDesc == "" {
		return false
	}
	if id.Gender != "female" && id.Gender != "male" {
		lowSum := strings.ToLower(id.Summary)
		switch {
		case strings.Contains(lowSum, "女性") || strings.Contains(lowSum, "女子") || strings.Contains(lowSum, "女生") || strings.Contains(lowSum, "少女") || strings.Contains(lowSum, "woman") || strings.Contains(lowSum, "girl"):
			id.Gender = "female"
		case strings.Contains(lowSum, "男性") || strings.Contains(lowSum, "男子") || strings.Contains(lowSum, "男生") || strings.Contains(lowSum, "青年男") || strings.Contains(lowSum, "man") || strings.Contains(lowSum, "boy"):
			id.Gender = "male"
		default:
			id.Gender = "unknown"
		}
	}
	return true
}

// inspectRefIdentitiesWithVLM 调用本机 Qwen3.8-27B 逐张识别用户参考图中的人物性别、五官、发色与原背景（支持多参考图）。
func inspectRefIdentitiesWithVLM(ctx context.Context, d *common.Deps, refDataURLs []string) []*gridRefIdentity {
	if d == nil || d.SRVOR == nil || len(refDataURLs) == 0 {
		return nil
	}
	urls := refDataURLs
	if len(urls) > 3 {
		urls = urls[:3]
	}
	temp := 0.1
	if len(urls) == 1 {
		sys := "你是严谨的视觉资产分析员。请精准客观观察用户上传的首张参考图（图1），只输出单行合法 JSON：" +
			`{"summary":"一句话客观测写图1人物性别/年龄/发色发型/脸型气质","gender":"female|male|unknown","hair_desc":"准确发色与发型长度","original_outfit":"原图服装","original_scene":"原图背景地点"}`
		resp, err := d.SRVOR.ChatCompletions(ctx, srvor.ChatRequest{
			Messages: []srvor.ChatMessage{
				{Role: "system", Content: sys},
				{Role: "user", Content: buildGridPlanUserContent("请客观提取图1主角的真实性别、发色发型、面部特征以及原图穿着和背景。", urls)},
			},
			Temperature:     &temp,
			MaxTokens:       512,
			DisableThinking: true,
		}, false)
		if err != nil {
			return nil
		}
		var id gridRefIdentity
		if json.Unmarshal([]byte(extractJSONObject(extractChatReplyText(resp))), &id) != nil {
			return nil
		}
		if !normalizeRefIdentity(&id, 1) {
			return nil
		}
		return []*gridRefIdentity{&id}
	}

	sys := fmt.Sprintf("你是严谨的视觉资产分析员。用户共上传了 %d 张参考图（按传入顺序依次为图1、图2……），请逐张客观观察每一张参考图的人物性别、年龄、发色发型、原服装和原背景，绝不可漏掉或混淆图号，只输出单行合法 JSON 对象：", len(urls)) +
		`{"identities":[{"ref_index":1,"summary":"图1人物特征(无人物则写纯场景/道具)","gender":"female|male|unknown","hair_desc":"发色发型","original_outfit":"服装","original_scene":"背景"}]}`
	userText := fmt.Sprintf("请按顺序逐张提取全部 %d 张参考图（图1 到 图%d）的人物外貌特征与各自原本服装、背景，确保每个人独立记录。", len(urls), len(urls))
	resp, err := d.SRVOR.ChatCompletions(ctx, srvor.ChatRequest{
		Messages: []srvor.ChatMessage{
			{Role: "system", Content: sys},
			{Role: "user", Content: buildGridPlanUserContent(userText, urls)},
		},
		Temperature:     &temp,
		MaxTokens:       1024,
		DisableThinking: true,
	}, false)
	if err != nil {
		return nil
	}
	rawObj := extractJSONObject(extractChatReplyText(resp))
	var multi struct {
		Identities []gridRefIdentity `json:"identities"`
	}
	if json.Unmarshal([]byte(rawObj), &multi) == nil && len(multi.Identities) > 0 {
		out := make([]*gridRefIdentity, 0, len(multi.Identities))
		for i := range multi.Identities {
			cp := multi.Identities[i]
			if normalizeRefIdentity(&cp, i+1) {
				out = append(out, &cp)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	var single gridRefIdentity
	if json.Unmarshal([]byte(rawObj), &single) == nil && normalizeRefIdentity(&single, 1) {
		return []*gridRefIdentity{&single}
	}
	return nil
}

// inspectRefIdentityWithVLM 兼容保留单图身份识别入口，返回首张有效参考图身份。
func inspectRefIdentityWithVLM(ctx context.Context, d *common.Deps, refDataURLs []string) *gridRefIdentity {
	all := inspectRefIdentitiesWithVLM(ctx, d, refDataURLs)
	if len(all) == 0 {
		return nil
	}
	return all[0]
}

// isMultiCharacterGridStory 判断当前宫格任务是否属于双角色或多角色交互剧情。
func isMultiCharacterGridStory(cleanStory string, refIdentities []*gridRefIdentity, userRefCount int) bool {
	personCount := 0
	for _, id := range refIdentities {
		if id == nil {
			continue
		}
		if id.Gender == "female" || id.Gender == "male" {
			personCount++
			continue
		}
		low := strings.ToLower(id.Summary)
		for _, kw := range []string{"女", "男", "少女", "少年", "角色", "人物", "人像", "woman", "man", "girl", "boy", "person"} {
			if strings.Contains(low, kw) {
				personCount++
				break
			}
		}
	}
	if personCount >= 2 {
		return true
	}
	lowStory := strings.ToLower(strings.TrimSpace(cleanStory))
	multiHints := []string{"两人", "二人", "两个人", "双人", "对战", "对决", "对峙", "交手", "交锋", "对抗", "并肩", "对手戏", "男女主", "母女", "父子", "兄弟", "姐妹", "情侣", "two people", "two fighters", "duel", "versus"}
	for _, h := range multiHints {
		if strings.Contains(lowStory, h) {
			return true
		}
	}
	if userRefCount >= 2 && (strings.Contains(lowStory, "图1") || strings.Contains(lowStory, "图2")) {
		return true
	}
	return false
}

// buildRefCharacterRoleSummary 汇总多图/多角色分工简称，供生图阶段提示词显式绑定图号与道具。
func buildRefCharacterRoleSummary(lock gridVisualLock, refIdentities []*gridRefIdentity) string {
	if len(lock.Characters) > 0 {
		parts := make([]string, 0, len(lock.Characters))
		for idx, ch := range lock.Characters {
			refNo := ch.RefIndex
			if refNo <= 0 {
				refNo = idx + 1
			}
			label := strings.TrimSpace(ch.Name)
			if label == "" {
				label = fmt.Sprintf("图%d角色", refNo)
			}
			item := fmt.Sprintf("图%d(%s：%s", refNo, label, truncateRunes(ch.Design, 36))
			if strings.TrimSpace(ch.Prop) != "" {
				item += "，专属道具=" + strings.TrimSpace(ch.Prop)
			}
			item += ")"
			parts = append(parts, item)
		}
		if len(parts) > 0 {
			return strings.Join(parts, "；")
		}
	}
	if len(refIdentities) > 0 {
		parts := make([]string, 0, len(refIdentities))
		for idx, id := range refIdentities {
			if id == nil {
				continue
			}
			refNo := id.RefIndex
			if refNo <= 0 {
				refNo = idx + 1
			}
			parts = append(parts, fmt.Sprintf("图%d(%s)", refNo, truncateRunes(fallbackStr(id.Summary, id.HairDesc), 36)))
		}
		return strings.Join(parts, "；")
	}
	return ""
}

func cleanActiveRefIndices(indices []int, maxRef int) []int {
	if maxRef <= 0 {
		return nil
	}
	out := make([]int, 0, len(indices))
	seen := make(map[int]bool, len(indices))
	for _, idx := range indices {
		if idx >= 1 && idx <= maxRef && !seen[idx] {
			seen[idx] = true
			out = append(out, idx)
		}
	}
	return out
}

func characterDistinctTokens(ch gridCharacterBinding, allChars []gridCharacterBinding, selfIdx int) (names, hairs, props []string) {
	refNo := ch.RefIndex
	if refNo <= 0 {
		refNo = selfIdx + 1
	}
	names = append(names, fmt.Sprintf("图%d", refNo))
	if n := strings.TrimSpace(ch.Name); n != "" {
		names = append(names, strings.ToLower(n))
	}
	hairCandidates := []string{"银灰色", "银灰短发", "银灰", "银发", "白发", "黑长发", "黑色长直发", "黑色短发", "黑短发", "黑发", "金发", "金色长发", "红发", "棕发", "蓝发", "紫发", "粉发"}
	selfDesignLow := strings.ToLower(ch.Design)
	for _, hk := range hairCandidates {
		if !strings.Contains(selfDesignLow, hk) {
			continue
		}
		unique := true
		for j, och := range allChars {
			if j == selfIdx {
				continue
			}
			if strings.Contains(strings.ToLower(och.Design), hk) {
				unique = false
				break
			}
		}
		if unique {
			hairs = append(hairs, hk)
		}
	}
	b, p, r := classifyWeaponFamily(ch.Prop + " " + ch.Name)
	bOther, pOther, rOther := false, false, false
	for j, och := range allChars {
		if j == selfIdx {
			continue
		}
		ob, op, or := classifyWeaponFamily(och.Prop + " " + och.Name)
		bOther = bOther || ob
		pOther = pOther || op
		rOther = rOther || or
	}
	if b && !bOther {
		props = append(props, "武士刀", "长刀", "太刀", "刀锋", "刀刃", "刀身", "刀鞘", "刀柄", "拔刀", "挥刀", "砍", "持刀")
	}
	if p && !pOther {
		props = append(props, "手枪", "半自动手枪", "枪口", "枪火", "扳机", "举枪", "开枪", "握枪", "持枪")
	}
	if r && !rOther {
		props = append(props, "步枪", "长枪", "狙击枪", "瞄准")
	}
	return names, hairs, props
}

func containsAnyToken(text string, lists ...[]string) bool {
	for _, ls := range lists {
		for _, tok := range ls {
			if tok != "" && strings.Contains(text, tok) {
				return true
			}
		}
	}
	return false
}

// resolveShotActiveRefIndices 计算本镜实际出镜的角色参考图下标（单人镜头仅返回前景角色图号，双人同框/未知则返回全员）。
func resolveShotActiveRefIndices(shot gridStoryboardShotMeta, lock gridVisualLock, userRefCount int, multiChar bool) []int {
	if userRefCount <= 0 {
		return nil
	}
	allIdx := make([]int, 0, userRefCount)
	for i := 1; i <= userRefCount; i++ {
		allIdx = append(allIdx, i)
	}
	if !multiChar || userRefCount == 1 {
		return allIdx
	}
	if cleaned := cleanActiveRefIndices(shot.ActiveRefIndices, userRefCount); len(cleaned) > 0 {
		return cleaned
	}
	if len(lock.Characters) < 2 {
		return allIdx
	}
	visLow := strings.ToLower(shot.VisualPrompt)
	focusLow := strings.ToLower(shot.Title + " " + shot.SceneZone)
	clauses := strings.FieldsFunc(visLow, func(r rune) bool {
		return r == '。' || r == '；' || r == '，' || r == ','
	})
	passiveHints := []string{"在背景", "背景中虚化", "背景虚化", "画外", "画面外", "锁定左侧", "锁定右侧", "指向左侧", "指向右侧", "被瞄准"}

	var foregroundIdx []int
	for i, ch := range lock.Characters {
		refNo := ch.RefIndex
		if refNo <= 0 {
			refNo = i + 1
		}
		if refNo > userRefCount {
			continue
		}
		names, hairs, props := characterDistinctTokens(ch, lock.Characters, i)
		inFocus := containsAnyToken(focusLow, names, props)
		inVis := containsAnyToken(visLow, names, hairs, props)
		if !inFocus && !inVis {
			continue
		}
		activeClause := false
		for _, cl := range clauses {
			if !containsAnyToken(cl, names, hairs, props) {
				continue
			}
			isPassive := false
			for _, ph := range passiveHints {
				if strings.Contains(cl, ph) {
					isPassive = true
					break
				}
			}
			if !isPassive {
				activeClause = true
				break
			}
		}
		if inFocus || activeClause {
			foregroundIdx = append(foregroundIdx, refNo)
		}
	}
	foregroundIdx = cleanActiveRefIndices(foregroundIdx, userRefCount)
	if len(foregroundIdx) == 1 {
		return foregroundIdx
	}
	return allIdx
}

// verifyGridCellCharacterPropsWithVLM 调用本机 VLM 核验多角色单格成品的发色、人数与手中武器是否一致；仅在明确返回 ok=false 时触发重绘。
func verifyGridCellCharacterPropsWithVLM(ctx context.Context, d *common.Deps, imgBytes []byte, shot gridStoryboardShotMeta, lock gridVisualLock, activeIndices []int) (bool, string) {
	if d == nil || d.SRVOR == nil || len(imgBytes) == 0 || len(lock.Characters) < 2 {
		return true, ""
	}
	activeSet := map[int]bool{}
	for _, idx := range activeIndices {
		activeSet[idx] = true
	}
	var expectedParts []string
	for i, ch := range lock.Characters {
		refNo := ch.RefIndex
		if refNo <= 0 {
			refNo = i + 1
		}
		if len(activeSet) > 0 && !activeSet[refNo] {
			continue
		}
		item := fmt.Sprintf("图%d（%s：%s", refNo, fallbackStr(ch.Name, fmt.Sprintf("角色%d", refNo)), truncateRunes(ch.Design, 28))
		if isConcreteGridProp(ch.Prop) {
			item += "；唯一武器道具=" + strings.TrimSpace(ch.Prop)
		} else {
			item += "；无武器道具"
		}
		item += "）"
		expectedParts = append(expectedParts, item)
	}
	if len(expectedParts) == 0 {
		return true, ""
	}
	ct := http.DetectContentType(imgBytes)
	if ct != "image/png" && ct != "image/jpeg" && ct != "image/webp" {
		ct = "image/png"
	}
	dataURL := "data:" + ct + ";base64," + base64.StdEncoding.EncodeToString(imgBytes)
	temp := 0.1
	sys := "你是严谨的影视道具与角色一致性核验员。请核对图像中人物发色、人数、各自手持武器是否与预期一致：1）是否有人物错拿对方武器、两人互换武器或单人双手都拿武器；2）是否本应持手枪却画成了突击步枪/长步枪或匕首；3）是否本应单人出镜却错误画出两人同持枪或出现对方武器。仅输出单行合法 JSON：{\"ok\":true,\"issue\":\"\"} 或 {\"ok\":false,\"issue\":\"简洁具体的重绘纠错指令\"}。"
	userText := fmt.Sprintf("本镜预期出镜：%s；镜头画面描写：%s。请严格检查实际成图是否违反人物与专属武器对应关系。", strings.Join(expectedParts, "｜"), truncateRunes(shot.VisualPrompt, 90))
	resp, err := d.SRVOR.ChatCompletions(ctx, srvor.ChatRequest{
		Messages: []srvor.ChatMessage{
			{Role: "system", Content: sys},
			{Role: "user", Content: buildGridPlanUserContent(userText, []string{dataURL})},
		},
		Temperature:     &temp,
		MaxTokens:       256,
		DisableThinking: true,
	}, false)
	if err != nil {
		return true, ""
	}
	var parsed struct {
		OK    *bool  `json:"ok"`
		Issue string `json:"issue"`
	}
	if json.Unmarshal([]byte(extractJSONObject(extractChatReplyText(resp))), &parsed) != nil || parsed.OK == nil {
		return true, ""
	}
	if !*parsed.OK && strings.TrimSpace(parsed.Issue) != "" {
		return false, strings.TrimSpace(parsed.Issue)
	}
	return true, ""
}

// shotsConflictWithRefIdentity 检测当前拆镜文案是否把参考图人物写成了错误性别或错误发色。
func shotsConflictWithRefIdentity(shots []gridStoryboardShotMeta, styleBible string, lock gridVisualLock, id *gridRefIdentity) (bool, string) {
	if id == nil {
		return false, ""
	}
	joined := strings.ToLower(lock.CharacterDesign + " " + styleBible)
	for _, s := range shots {
		if s.HasProtagonist != nil && !*s.HasProtagonist {
			continue
		}
		joined += " " + strings.ToLower(s.Title+" "+s.VisualPrompt)
	}
	// 1. 性别冲突检测
	if id.Gender == "female" {
		maleWords := []string{"男性", "男主角", "青年男", "男跑者", "男生", "男子", "小伙", "帅哥", "男运动员"}
		femaleWords := []string{"女性", "女子", "女主角", "女跑者", "女生", "少女", "姑娘", "女运动员"}
		hasMale, hasFemale := false, false
		for _, w := range maleWords {
			if strings.Contains(joined, w) {
				hasMale = true
				break
			}
		}
		for _, w := range femaleWords {
			if strings.Contains(joined, w) {
				hasFemale = true
				break
			}
		}
		if hasMale && !hasFemale {
			return true, fmt.Sprintf("参考图1实为女性人物（%s），但分镜文案误写为了男性角色，必须立即改为忠实保留图1女性五官与形象", fallbackStr(id.Summary, "图1女性"))
		}
	} else if id.Gender == "male" {
		femaleWords := []string{"女性", "女主角", "青年女", "女跑者", "女生", "女子", "少女", "女运动员"}
		maleWords := []string{"男性", "男子", "男主角", "男跑者", "男生", "青年男", "男运动员"}
		hasFemale, hasMale := false, false
		for _, w := range femaleWords {
			if strings.Contains(joined, w) {
				hasFemale = true
				break
			}
		}
		for _, w := range maleWords {
			if strings.Contains(joined, w) {
				hasMale = true
				break
			}
		}
		if hasFemale && !hasMale {
			return true, fmt.Sprintf("参考图1实为男性人物（%s），但分镜文案误写为了女性角色，必须立即改为忠实保留图1男性五官与形象", fallbackStr(id.Summary, "图1男性"))
		}
	}
	// 2. 发色冲突检测（例如图1是银灰发，文案却误写黑色短发）
	nonBlackHair := []string{"银", "白", "灰", "金", "黄", "红", "紫", "蓝", "粉", "棕", "silver", "white", "blonde", "pink", "blue"}
	isNonBlack := false
	lowHair := strings.ToLower(id.HairDesc)
	for _, kw := range nonBlackHair {
		if strings.Contains(lowHair, kw) {
			isNonBlack = true
			break
		}
	}
	if isNonBlack && !strings.Contains(lowHair, "黑") && !strings.Contains(lowHair, "black") {
		blackHairTerms := []string{"黑色短发", "黑色短碎发", "黑短发", "黑长发", "乌黑短发", "黑色头发"}
		for _, bh := range blackHairTerms {
			if strings.Contains(joined, bh) {
				return true, fmt.Sprintf("参考图1发色为「%s」，但分镜文案误写成了「%s」，必须锁定保留图1原发色发型", id.HairDesc, bh)
			}
		}
	}
	return false, ""
}

// shotsConflictWithMultiRefIdentities 校验多参考图/多角色分镜未丢失第 2 位人物或将其合并给单人。
func shotsConflictWithMultiRefIdentities(shots []gridStoryboardShotMeta, styleBible string, lock gridVisualLock, refIdentities []*gridRefIdentity, multiChar bool) (bool, string) {
	if !multiChar {
		if len(refIdentities) > 0 {
			return shotsConflictWithRefIdentity(shots, styleBible, lock, refIdentities[0])
		}
		return false, ""
	}
	if len(refIdentities) < 2 {
		return false, ""
	}
	if len(lock.Characters) < 2 {
		return true, fmt.Sprintf("用户上传并指定了多角色参考图（图1：%s；图2：%s），但 visual_lock.characters 缺少图2角色绑定，必须在 characters 数组中分别定义 ref_index=1 和 ref_index=2 的角色外貌与专属道具，严禁合并为单人",
			fallbackStr(refIdentities[0].Summary, "图1角色"), fallbackStr(refIdentities[1].Summary, "图2角色"))
	}
	var shotBuf strings.Builder
	for _, s := range shots {
		if s.HasProtagonist != nil && !*s.HasProtagonist {
			continue
		}
		shotBuf.WriteString(" ")
		shotBuf.WriteString(strings.ToLower(s.Title + " " + s.VisualPrompt))
	}
	allShotText := shotBuf.String()
	ref2Hints := []string{"图2", "角色2", "第二位", "两人", "二人", "双方", "对方", "另一", "交手", "对峙", "对战", "对抗", "交锋"}
	if c2Name := strings.TrimSpace(lock.Characters[1].Name); c2Name != "" {
		ref2Hints = append(ref2Hints, strings.ToLower(c2Name))
	}
	for _, colorKw := range []string{"黑发", "黑长发", "黑短发", "黑色", "银发", "银灰", "金发", "红发", "棕发", "白发", "蓝发"} {
		if strings.Contains(strings.ToLower(refIdentities[1].HairDesc+" "+lock.Characters[1].Design), colorKw) &&
			!strings.Contains(strings.ToLower(refIdentities[0].HairDesc), colorKw) {
			ref2Hints = append(ref2Hints, colorKw)
		}
	}
	hasRef2Mention := false
	for _, kw := range ref2Hints {
		if strings.Contains(allShotText, kw) {
			hasRef2Mention = true
			break
		}
	}
	if !hasRef2Mention {
		return true, fmt.Sprintf("多角色分镜镜头文案丢失了图2角色（%s），必须保留图1和图2两位不同外貌角色与各自专属道具同场/交替出现，严禁合成为同一人",
			fallbackStr(refIdentities[1].Summary, lock.Characters[1].Design))
	}

	// 1. 道具外观蓝图详实度检查（阻止仅填「刀/枪」导致各镜刀具/枪械长度形态飘移）
	for i, ch := range lock.Characters {
		if isConcreteGridProp(ch.Prop) && len([]rune(strings.TrimSpace(ch.Prop))) < 8 {
			refNo := ch.RefIndex
			if refNo <= 0 {
				refNo = i + 1
			}
			return true, fmt.Sprintf("图%d角色专属道具「%s」过于笼统（不足8字），必须补全15-35字具体尺寸、形态弧度、材质、护手/刀鞘或短管套筒无枪托等外观细节（如「90厘米微弯银刃日本武士刀，黑缠绳长柄与圆形金属护手」），确保全片所有镜头道具一致", refNo, ch.Prop)
		}
	}

	// 2. 非保留原服装模式下检查两角色穿搭差异，防止两人同穿同款同色紧身衣导致画面难以分辨
	if !userRequestsKeepOriginalOutfit(styleBible) && len(lock.Characters) >= 2 {
		c0 := stripHairAndNameForOutfitCmp(lock.Characters[0])
		c1 := stripHairAndNameForOutfitCmp(lock.Characters[1])
		if c0 != "" && c1 != "" && (c0 == c1 || runeBigramJaccard([]rune(c0), []rune(c1)) >= 0.68) {
			return true, "图1与图2角色穿搭描述高度雷同（例如两人同穿相同黑色战术紧身衣），除非用户要求保留原服装，否则必须为两位角色设计轮廓与主色调明显区分的服装，避免同框难以辨识与武器错位"
		}
	}

	// 3. 单镜跨角色串词 & 双人镜显式手持武器检查
	for _, s := range shots {
		if s.HasProtagonist != nil && !*s.HasProtagonist {
			continue
		}
		active := resolveShotActiveRefIndices(s, lock, len(lock.Characters), true)
		visLow := strings.ToLower(s.VisualPrompt)
		if len(active) == 1 {
			actRef := active[0]
			for i, ch := range lock.Characters {
				refNo := ch.RefIndex
				if refNo <= 0 {
					refNo = i + 1
				}
				if refNo == actRef {
					continue
				}
				names, _, props := characterDistinctTokens(ch, lock.Characters, i)
				if chName := strings.TrimSpace(ch.Name); chName != "" && strings.Contains(visLow, strings.ToLower(chName)) {
					return true, fmt.Sprintf("第#%d镜为单人镜头（active_ref_indices=[%d]），不得在 visual_prompt 中提及另一角色称谓「%s」或对方武器，瞄准/警戒对象请改用「画外对手」", s.Index, actRef, chName)
				}
				_ = names
				for _, ptok := range props {
					if ptok != "" && strings.Contains(visLow, ptok) {
						return true, fmt.Sprintf("第#%d镜为图%d单人镜头，visual_prompt 中出现了另一角色的专属武器词「%s」，请删除对方武器字眼并改写为面向「画外对手」防扩散串词", s.Index, actRef, ptok)
					}
				}
			}
		} else if len(active) >= 2 && hasCanonicalProps(lock) {
			cleanVis := visLow
			for _, ch := range lock.Characters {
				if cn := strings.TrimSpace(ch.Name); cn != "" {
					cleanVis = strings.ReplaceAll(cleanVis, strings.ToLower(cn), "")
				}
			}
			for _, titleTok := range []string{"持刀女", "持枪女", "用刀", "用枪"} {
				cleanVis = strings.ReplaceAll(cleanVis, titleTok, "")
			}
			for i, ch := range lock.Characters {
				if !isConcreteGridProp(ch.Prop) {
					continue
				}
				b, p, r := classifyWeaponFamily(ch.Prop)
				hasExplicit := false
				if b {
					for _, k := range []string{"武士刀", "长刀", "太刀", "刀身", "刀柄", "刀刃", "刀锋", "刀鞘", "握刀", "拔刀", "横刀", "挥刀", "长刀"} {
						if strings.Contains(cleanVis, k) {
							hasExplicit = true
							break
						}
					}
				} else if p {
					for _, k := range []string{"手枪", "半自动手枪", "左轮", "短枪", "枪口", "套筒", "握枪", "举枪", "枪火", "扳机"} {
						if strings.Contains(cleanVis, k) {
							hasExplicit = true
							break
						}
					}
				} else if r {
					for _, k := range []string{"步枪", "长枪", "狙击枪", "枪口", "枪管"} {
						if strings.Contains(cleanVis, k) {
							hasExplicit = true
							break
						}
					}
				} else {
					hasExplicit = true
				}
				if !hasExplicit {
					refNo := ch.RefIndex
					if refNo <= 0 {
						refNo = i + 1
					}
					return true, fmt.Sprintf("第#%d镜双人同框时不能只用「%s」抽象代称，必须在 visual_prompt 显式写出图%d角色左右站位与双手持有「%s」的具体动作", s.Index, fallbackStr(ch.Name, "持械女"), refNo, truncateRunes(ch.Prop, 20))
				}
			}
		}
	}
	return false, ""
}

func stripHairAndNameForOutfitCmp(ch gridCharacterBinding) string {
	low := strings.ToLower(ch.Design)
	for _, tok := range []string{
		strings.ToLower(ch.Name), "年轻女性", "年轻男性", "女性", "男性", "银灰色齐肩短发", "黑色长直发", "黑色短发",
		"银灰短发", "银发", "黑发", "齐肩短发", "长直发", "自然垂落", "鹅蛋脸", "气质冷峻", "面容平静", "高挑身材", "20岁", "24岁",
	} {
		if tok != "" {
			low = strings.ReplaceAll(low, tok, "")
		}
	}
	return string(normalizeDiversityRunes(low))
}

// userRequestsKeepOriginalOutfit 判断用户原始剧情需求是否明确要求保留参考图原有服装、不得换装。
func userRequestsKeepOriginalOutfit(story string) bool {
	low := strings.ToLower(strings.TrimSpace(story))
	if low == "" {
		return false
	}
	kws := []string{
		"不要修改原本服装", "不修改原本服装", "不要改原本服装", "不要修改服装", "不修改服装",
		"不要换装", "不要换服装", "不要换衣服", "不换衣服", "不换服装", "不要改服装", "不要改穿搭",
		"保留原服装", "保留原本服装", "保留原穿搭", "保留原衣服", "保持原服装", "保持原本服装",
		"保持原穿搭", "维持原服装", "穿着不变", "服装不变", "原服装不变",
		"keep original outfit", "do not change outfit", "don't change outfit", "same outfit",
	}
	for _, kw := range kws {
		if strings.Contains(low, kw) {
			return true
		}
	}
	return false
}

// validateGridPlanConsistency 校验画风单一性、连续主场景不跳变异地、主角穿搭形态不突变及单参考图身份一致性。
func validateGridPlanConsistency(shots []gridStoryboardShotMeta, lock gridVisualLock, cleanStory, styleNotes string, refIdentity *gridRefIdentity) (bool, []string) {
	var refs []*gridRefIdentity
	if refIdentity != nil {
		refs = []*gridRefIdentity{refIdentity}
	}
	return validateGridPlanConsistencyWithRefs(shots, lock, cleanStory, styleNotes, refs, false)
}

func validateGridPlanConsistencyWithRefs(shots []gridStoryboardShotMeta, lock gridVisualLock, cleanStory, styleNotes string, refIdentities []*gridRefIdentity, multiChar bool) (bool, []string) {
	if len(shots) == 0 {
		return true, nil
	}
	var reasons []string
	storyAndNotes := strings.ToLower(cleanStory + " " + styleNotes + " " + lock.PrimaryScene + " " + lock.CharacterDesign)

	// 1. 画风单一性检查
	isPhoto := isPhotorealArtStyle(lock.ArtStyle)
	nonPhotoConflict := []string{"动漫", "二次元", "赛璐璐", "美漫", "漫画线", "3d渲染", "3d cg", "游戏cg", "夸张肌肉", "巨汉肌肉", "anime", "cel-shaded", "comic book", "manga"}
	photoConflict := []string{"真人实拍", "单反摄影", "纪实照片", "photorealistic dslr"}
	var styleErrShots []string
	for _, s := range shots {
		low := strings.ToLower(s.Title + " " + s.VisualPrompt)
		if isPhoto {
			for _, kw := range nonPhotoConflict {
				if strings.Contains(low, kw) && !strings.Contains(storyAndNotes, kw) {
					styleErrShots = append(styleErrShots, fmt.Sprintf("#%d(%s)", s.Index, kw))
					break
				}
			}
		} else {
			for _, kw := range photoConflict {
				if strings.Contains(low, kw) && !strings.Contains(storyAndNotes, kw) {
					styleErrShots = append(styleErrShots, fmt.Sprintf("#%d(%s)", s.Index, kw))
					break
				}
			}
		}
	}
	if len(styleErrShots) > 0 {
		reasons = append(reasons, fmt.Sprintf("第 %s 镜出现违背全片锁定画风「%s」的冲突画风词，必须统一全套画风媒介严禁混杂", strings.Join(styleErrShots, "、"), truncateRunes(lock.ArtStyle, 26)))
	}

	// 2. 异地场景擅自跳变检查
	remotePlaces := []string{
		"海滩", "沙滩", "大海", "海边", "海浪", "椰树", "泳池", "游泳池", "沙漠", "沙丘",
		"雪山", "冰川", "太空", "宇宙", "森林", "密林", "草原", "教室", "办公室", "地铁", "超市",
		"beach", "seashore", "ocean", "desert", "glacier", "forest", "classroom", "subway",
	}
	var driftShots []string
	for _, s := range shots {
		low := strings.ToLower(s.Title + " " + s.VisualPrompt + " " + s.SceneZone)
		for _, place := range remotePlaces {
			if strings.Contains(low, place) && !strings.Contains(storyAndNotes, place) {
				driftShots = append(driftShots, fmt.Sprintf("#%d(%s)", s.Index, place))
				break
			}
		}
	}
	if len(driftShots) > 0 {
		reasons = append(reasons, fmt.Sprintf("第 %s 镜擅自将主场景跳变至用户未指定的异地环境，必须全程保持在「%s」同一连续主场景内推进", strings.Join(driftShots, "、"), truncateRunes(fallbackStr(lock.PrimaryScene, cleanStory), 28)))
	}

	// 3. 穿搭/体型突变检查（当用户明确要求保留参考图原本服装时，不因旧 styleNotes 残留「短裤」误拦比基尼/裙装）
	if !userRequestsKeepOriginalOutfit(cleanStory) &&
		(strings.Contains(storyAndNotes, "短裤") || strings.Contains(storyAndNotes, "长裤") || strings.Contains(storyAndNotes, "运动裤")) &&
		!strings.Contains(storyAndNotes, "裙") && !strings.Contains(storyAndNotes, "泳衣") && !strings.Contains(storyAndNotes, "比基尼") {
		var outfitDrift []string
		for _, s := range shots {
			low := strings.ToLower(s.Title + " " + s.VisualPrompt)
			for _, bad := range []string{"裙摆", "短裙", "长裙", "连衣裙", "比基尼", "泳衣", "bikini", "skirt", "dress"} {
				if strings.Contains(low, bad) {
					outfitDrift = append(outfitDrift, fmt.Sprintf("#%d(%s)", s.Index, bad))
					break
				}
			}
		}
		if len(outfitDrift) > 0 {
			reasons = append(reasons, fmt.Sprintf("第 %s 镜出现擅自更换主角服装为裙装/泳装的突变，必须保持全程统一穿搭", strings.Join(outfitDrift, "、")))
		}
	}
	if okRef, refReason := shotsConflictWithMultiRefIdentities(shots, cleanStory+" "+styleNotes+" "+lock.ArtStyle, lock, refIdentities, multiChar); okRef {
		reasons = append(reasons, refReason)
	}
	return len(reasons) == 0, reasons
}

func buildGridPlanMessages(ctx context.Context, d *common.Deps, cleanStory, styleNotes, ratio, artStyle string, hasRefImages bool, refIdentities []*gridRefIdentity, multiChar bool, gridCount int, seeds []gridStoryboardShotMeta, repairFeedback []string) (string, string) {
	cols, rows, _, _, _ := gridLayoutSpec(gridCount)
	resolvedArt := resolveDefaultArtStyle(artStyle, cleanStory, styleNotes)
	seedLine := fmt.Sprintf("目标画幅：%s；强制锁定全片单一画风：%s", fallbackStr(ratio, "16:9"), resolvedArt)
	keepOrigOutfit := userRequestsKeepOriginalOutfit(cleanStory)
	styleNotesForPrompt := strings.TrimSpace(styleNotes)
	var firstRef *gridRefIdentity
	if len(refIdentities) > 0 {
		firstRef = refIdentities[0]
	}
	if hasRefImages {
		if len(refIdentities) >= 2 {
			descs := make([]string, 0, len(refIdentities))
			for idx, id := range refIdentities {
				if id == nil {
					continue
				}
				refNo := id.RefIndex
				if refNo <= 0 {
					refNo = idx + 1
				}
				descs = append(descs, fmt.Sprintf("图%d=%s（性别：%s；发色发型：%s；原服饰：%s；原背景：%s）",
					refNo, fallbackStr(id.Summary, "参考角色"), id.Gender, fallbackStr(id.HairDesc, "以图为准"), fallbackStr(id.OriginalOutfit, "以图为准"), fallbackStr(id.OriginalScene, "以图为准")))
			}
			seedLine += "；【多张参考图人物真实视觉核验（按图1、图2…一一对应，最高优先级不可合并或混淆）】： " + strings.Join(descs, " ｜ ")
		} else if firstRef != nil && firstRef.Summary != "" {
			seedLine += fmt.Sprintf("；【参考图1人物真实视觉核验（最高优先级绝对不可违背）】：%s（性别：%s；发色发型：%s；原图服饰：%s；原图背景：%s）",
				firstRef.Summary, firstRef.Gender, fallbackStr(firstRef.HairDesc, "以参考图为准"), fallbackStr(firstRef.OriginalOutfit, "以参考图为准"), fallbackStr(firstRef.OriginalScene, "以参考图为准"))
		} else {
			seedLine += "；【已上传人物/场景参考图】：你必须直接观察并忠实还原参考图中的人物真实性别、年龄段、脸型五官、发色发型与艺术画风，严禁编造不同性别或不同长相！"
		}
		if keepOrigOutfit {
			origOutfitDesc := "以参考图原本服装为准"
			if firstRef != nil && firstRef.OriginalOutfit != "" {
				origOutfitDesc = firstRef.OriginalOutfit
			}
			seedLine += "；【参考图保留原服装与换景铁律（用户明确要求最高优先级）】：用户已明确要求不修改原本服装！你必须 100% 锁死各参考图人物的真实性别、五官脸型、发色发型及各自原有服装（" + origOutfitDesc + "），严禁擅自换装，且忽略冲突旧描述；若指定了新场地则仅锁定新场地为主场景。"
			if styleNotesForPrompt != "" {
				styleNotesForPrompt += "（注意：其中若含与参考图原本服装冲突的旧服饰描写一律忽略，严格保留原服装）"
			}
		} else if multiChar && len(refIdentities) >= 2 {
			seedLine += "；【多图双人角色分工、差异化穿搭与规范道具铁律】：用户分别传入了图1、图2等多位角色，必须各自100%独立锁定其真实性别、脸型五官与发色发型，严禁将两人合并成同一个人！在未要求保留原服装时，必须为两位角色规划款式轮廓或主色明显区分的剧情穿搭（严禁两位角色穿完全相同的黑色紧身衣）！为每位角色在 visual_lock.characters[].prop 中填写15-35字「具体道具外观蓝图」（明确长度/尺寸/材质/颜色/护手或无枪托无瞄准镜短管手枪造型），并在全部镜头严格统一！彻底忽略参考图无关旧背景，全片锁定同一剧情主场景。"
		} else {
			seedLine += "；【参考图剧情换装与换景原则】：100%锁定图1人物的真实性别、五官脸型与发色发型绝不改变；若用户剧情指定了新场地（如塑胶跑道/街头/室内），必须彻底忽略参考图原有无关背景（如海滩/棚拍背景）并把全片锁定在剧情统一主场景；若图1原服装不适合剧情动作（如泳衣比基尼跑田径赛跑），须在保留图1同一人物五官发型前提下，为全片统一指定一套固定贴合剧情的服装并在全部镜头保持一致（若用户原文明确要求保留原服则必须服从原服）。"
		}
	}
	if len(repairFeedback) == 0 && len(seeds) > 0 {
		if okDiv, _ := validateGridPlanDiversity(seeds); okDiv {
			if seedJSON, err := json.Marshal(seeds); err == nil {
				seedLine += "；已有参考种子镜头：" + string(seedJSON)
			}
		}
	}
	facsGuide := common.BuildImplicitFACSCraftGuidance(ctx, d, cleanStory+" "+styleNotes)
	schemaLine := `严格输出单一合法 JSON 对象：{"title":"方案标题","visual_lock":{"art_style":"全片唯一锁定画风媒介","character_design":"主角性别年龄/具体发型发色/五官特征/自然匀称体型/固定上衣下装鞋履","primary_scene":"全片唯一连续主场景(具体地点与地面建筑材质，禁止跳跃到无关异地)","lighting_palette":"全片统一光线方向色温氛围","key_props":"仅填用户原始需求明确提及的关键剧情道具(无明确提及必须留空串\"\"，严禁填入参考图原有无关草帽/墨镜/包袋等杂物)"},"style_bible":"80-130字总视觉圣经汇总上述锁定项","shots":[{"index":1,"story_beat":"6-12字剧情节拍","title":"镜01简题","shot_size":"大远景|全景|中景|近景|特写|微距","camera_movement":"推镜|拉镜|横摇|跟拍|定机|俯拍|仰拍","duration_sec":4,"continuous_with_prev":false,"has_protagonist":true,"scene_zone":"同主场景内具体区域机位如起点助跑区/直道中段/终点线附近","visual_prompt":"60-110字中文静态构图画面词(严禁写跨格异地词，包含该镜一致的主角发色穿搭与主场景元素)","motion_prompt":"15-35 words single-line English pure camera and physical action progression prompt"}]}`
	charRuleLine := "3. 主角五官发型服饰全片铁锁：每张含主角镜头的 visual_prompt 须遵循 visual_lock.character_design 中的固定发色发型、服装款式颜色（如短裤不得变短裙/比基尼，短袖不得变长裙），纯空镜/道具微距设 has_protagonist=false 且不得强塞主角全身像。"
	poseRuleLine := "4. 单格单瞬间禁分身且姿态必须明确变化：每格 visual_prompt 只能定格描述「一个瞬间姿态」，并清晰写出当前镜头独特的人物站姿/奔跑/冲线/失衡/站立落泪姿态与景别机位（严禁含糊描写导致后半程回落成起点蹲姿）；严格避免同画面多手多余人体。"
	if multiChar {
		schemaLine = `严格输出单一合法 JSON 对象：{"title":"方案标题","visual_lock":{"art_style":"全片唯一锁定画风媒介","characters":[{"ref_index":1,"name":"图1角色称谓","design":"图1角色完整性别年龄/具体发色发型/五官气质/区分于他人的固定全套穿搭","prop":"15-35字图1专属道具具体外观蓝图(写清长度材质颜色护手刀鞘等固定特征)/无则留空"},{"ref_index":2,"name":"图2角色称谓","design":"图2角色完整性别年龄/具体发色发型/五官气质/区分于他人的固定全套穿搭","prop":"15-35字图2专属道具具体外观蓝图(如手枪须写明紧凑型短管半自动手枪无枪托无瞄准镜等)/无则留空"}],"character_design":"汇总上述全部角色各自外貌穿搭与具体道具","primary_scene":"全片唯一连续主场景(具体地点与地面建筑材质)","lighting_palette":"全片统一光线方向色温氛围","key_props":"汇总各角色明确提及的规范道具外观蓝图"},"style_bible":"90-140字总视觉圣经汇总多角色分工与场景","shots":[{"index":1,"story_beat":"6-12字剧情节拍","title":"镜01简题","shot_size":"大远景|全景|中景|近景|特写|微距","camera_movement":"推镜|拉镜|横摇|跟拍|定机|俯拍|仰拍","duration_sec":4,"continuous_with_prev":false,"has_protagonist":true,"active_ref_indices":[1,2],"scene_zone":"同主场景内各自区域或站位如画面左侧/画面右侧","visual_prompt":"70-120字中文静态构图画面词(双人镜头必须写清左右站位+图号发色穿搭+双手各自所持具体道具动作；单人镜头仅写出镜者与自身道具，用「画外对手」指代对手严禁出现对方武器词)","motion_prompt":"15-35 words single-line English pure camera and physical action progression prompt"}]}`
		charRuleLine = "3. 多角色、道具外观蓝图与单镜出镜隔离铁锁：visual_lock.characters[].prop 必须写明15-35字不可变外观细节；非保留原服装时各角色穿搭须有显著轮廓/主色差异。每一镜必须标注 active_ref_indices（如双人对峙填[1,2]、仅单人特写/拔刀/举枪填[1]或[2]）：单人镜头 visual_prompt 只写该角色与自身道具，写面向/瞄准「画外对手」，绝对禁止出现另一角色称谓或对方武器词；双人镜头必须写清左右站位（如「左侧图1…右手紧握90厘米长武士刀」「右侧图2…右手举紧凑短管半自动手枪」）并显式描写手中武器动作，严禁只写抽象称号对峙！"
		poseRuleLine = "4. 单格单瞬间禁止武器变异与角色合体：双人镜头严禁同持长步枪、严禁武器互换；所有含武器镜头必须沿用 visual_lock 中的同一长度尺寸与造型（如长刀不可忽变成短匕首，手枪不可变成突击步枪）；严格避免同画面多手畸变或两人长得一模一样。"
	}
	lines := []string{
		fmt.Sprintf("请把用户的整体剧情/角色/场景需求按真实电影时间线，精准拆分为严格 %d 个有因果剧情推进的连续分镜镜头（%d×%d 宫格）。请根据每个镜头的动作幅度、情绪张力与运镜复杂度，自行合理规划每一镜视频时长 duration_sec（整数 1–10 秒，连贯动作/推进/情绪高潮推荐 4–6 秒以契合视频引擎原生时长，快切反应镜头可设 2–3 秒）及是否延续上一镜结尾画面 continuous_with_prev。", gridCount, cols, rows),
		"本宫格剧情时间线节奏：" + buildNarrativeArcGuide(gridCount),
		schemaLine,
		"",
		"【强制画风统一、人物形象锁死、连续主场景不漂移与反雷同铁律 — 违反任意一条将直接被驳回重写】：",
		fmt.Sprintf("1. shots 长度严格等于 %d，index 从 1 到 %d；全片必须严格锁定同一画风「%s」，禁止一格实拍一格动漫/美漫/3D CG 混杂，禁止极端健美巨汉畸形肌肉。", gridCount, gridCount, resolvedArt),
		"2. 主场景绝对连续不跳变：除非用户原始需求明确写出多地点切换（如从咖啡馆走到街道），否则所有镜头必须发生在同一个连续主场景的不同区域或机位（如同一座体育场红色塑胶跑道的起点、直道、弯道、终点线），严禁擅自切到海滩、沙滩、森林、雪山等无关异地！",
		charRuleLine,
		poseRuleLine,
		"5. 物理空间常识与首帧一致性：人在桥面不得立于水中，运动动作符合人体力学；motion_prompt 仅写纯英文运镜与动态延续（slow dolly-in, steady tracking, rack focus），中英文机位视角一致，无台词镜头禁写张嘴说话。",
		"6. 表演微表情质感（FACS 规则）：人物神态用眼/眉/唇/呼吸/手部肌肉微动作替代抽象词，严禁夸张卡通表情变形。严禁在面部特写或近景中描写细密汗珠、满脸水珠、反光泪点或亮片闪粉（sweat beads / water droplets on face / glittering specks），此类高频小亮点在静态生图与视频推镜中极易演变为白色闪烁噪点；表达运动疲惫或感动请改用自然红润肤色、微湿发丝、眼神光与面部肌肉微表情刻画。",
		"",
		"用户原始需求：" + cleanStory,
		"补充风格要求：" + styleNotesForPrompt,
		seedLine,
	}
	if facsGuide != "" {
		lines = append(lines, "", "【自动挂载 FACS 微表情与防畸变技法规则】", facsGuide)
	}
	if len(repairFeedback) > 0 {
		lines = append(lines,
			"",
			"【上一轮生成的分镜未通过一致性/剧情演进/防重复质检，请彻底丢弃旧写法、从头重写全部镜头，逐条修正】：",
			"- "+strings.Join(repairFeedback, "\n- "),
		)
	}
	sys := "你是电影导演与视觉总监。你必须先通过 visual_lock 锁死全片唯一画风媒介、主角定妆穿搭与连续主场景，再编排连续推进的镜头，确保100%无画风撕裂、无人物变脸换装、无异地场景跳变。只输出单行合法 JSON。"
	return sys, strings.Join(lines, "\n")
}

func mergePlannedShotsResponse(raw string, gridCount int, fallbackTitle, fallbackBible string, fallbackShots []gridStoryboardShotMeta) (string, string, gridVisualLock, []gridStoryboardShotMeta, bool) {
	var parsed struct {
		Title      string                   `json:"title"`
		StyleBible string                   `json:"style_bible"`
		VisualLock gridVisualLock           `json:"visual_lock"`
		Shots      []gridStoryboardShotMeta `json:"shots"`
	}
	if json.Unmarshal([]byte(extractJSONObject(raw)), &parsed) != nil || len(parsed.Shots) == 0 {
		return fallbackTitle, fallbackBible, gridVisualLock{}, fallbackShots, false
	}
	title := fallbackTitle
	if strings.TrimSpace(parsed.Title) != "" {
		title = strings.TrimSpace(parsed.Title)
	}
	bible := fallbackStr(parsed.StyleBible, fallbackBible)
	durMap := normalizeGridShotDurationMap(gridCount)
	out := make([]gridStoryboardShotMeta, gridCount)
	copy(out, fallbackShots)
	for i := 0; i < len(parsed.Shots) && i < gridCount; i++ {
		ps := parsed.Shots[i]
		idx := i + 1
		if ps.Index >= 1 && ps.Index <= gridCount && strings.TrimSpace(ps.VisualPrompt) != "" {
			idx = ps.Index
		}
		target := out[idx-1]
		target.Index = idx
		target.StoryBeat = strings.TrimSpace(ps.StoryBeat)
		target.SceneZone = strings.TrimSpace(ps.SceneZone)
		if ps.HasProtagonist != nil {
			v := *ps.HasProtagonist
			target.HasProtagonist = &v
		}
		if len(ps.ActiveRefIndices) > 0 {
			target.ActiveRefIndices = cleanActiveRefIndices(ps.ActiveRefIndices, 4)
		}
		if ps.DurationSec >= 1 {
			d := ps.DurationSec
			if d > 10 {
				d = 10
			}
			target.DurationSec = d
		} else {
			target.DurationSec = clampGridShotDuration(target.DurationSec, durMap[idx])
		}
		if idx == 1 {
			f := false
			target.ContinuousWithPrev = &f
		} else if ps.ContinuousWithPrev != nil {
			v := *ps.ContinuousWithPrev
			target.ContinuousWithPrev = &v
		}
		if t := strings.TrimSpace(ps.Title); t != "" {
			target.Title = t
		}
		if sz := strings.TrimSpace(ps.ShotSize); sz != "" {
			target.ShotSize = sz
		}
		if cm := strings.TrimSpace(ps.CameraMovement); cm != "" {
			target.CameraMovement = cm
		}
		if vp := strings.TrimSpace(ps.VisualPrompt); vp != "" {
			target.VisualPrompt = vp
		}
		if mp := sanitizeGridMotionPrompt(ps.MotionPrompt); mp != "" {
			target.MotionPrompt = mp
		}
		out[idx-1] = target
	}
	return title, bible, parsed.VisualLock, out, true
}

func loadPlanRefImageDataURLs(ctx context.Context, d *common.Deps, wsID string, refAssetIDs []string, mentionImgs []resolvedMediaRef) []string {
	urls := make([]string, 0, 3)
	seen := map[string]bool{}
	addPart := func(data []byte) {
		if len(data) == 0 || len(urls) >= 3 {
			return
		}
		ct := http.DetectContentType(data)
		if ct != "image/png" && ct != "image/jpeg" && ct != "image/webp" {
			ct = "image/png"
		}
		urls = append(urls, "data:"+ct+";base64,"+base64.StdEncoding.EncodeToString(data))
	}
	for _, aid := range refAssetIDs {
		aid = strings.TrimSpace(aid)
		if aid == "" || seen[aid] {
			continue
		}
		seen[aid] = true
		if fp, _, err := loadRefAssetOrCharacter(ctx, d, wsID, aid); err == nil {
			addPart(fp.Data)
		}
	}
	for _, m := range mentionImgs {
		if m.FilePart == nil || len(m.FilePart.Data) == 0 || (m.ID != "" && seen[m.ID]) {
			continue
		}
		if m.ID != "" {
			seen[m.ID] = true
		}
		addPart(m.FilePart.Data)
	}
	return urls
}

func buildGridPlanUserContent(userText string, refDataURLs []string) any {
	if len(refDataURLs) == 0 {
		return userText
	}
	parts := make([]map[string]any, 0, 1+len(refDataURLs))
	parts = append(parts, map[string]any{"type": "text", "text": userText})
	for _, u := range refDataURLs {
		parts = append(parts, map[string]any{
			"type":      "image_url",
			"image_url": map[string]string{"url": u},
		})
	}
	return parts
}

func planGridShotsInternal(ctx context.Context, d *common.Deps, wsID string, req gridPlanRequest) (string, string, gridVisualLock, []gridStoryboardShotMeta, bool, bool) {
	gridCount := req.GridCount
	if _, _, _, _, ok := gridLayoutSpec(gridCount); !ok {
		gridCount = 9
	}
	mentionRes := resolvePromptMentionsDetailed(ctx, d, wsID, req.StoryPrompt, nil)
	cleanStory := mentionRes.CleanPrompt
	refDataURLs := loadPlanRefImageDataURLs(ctx, d, wsID, req.ReferenceAssetIDs, mentionRes.Images)
	hasRefs := len(refDataURLs) > 0 || len(req.ReferenceAssetIDs) > 0

	fallbackBible, fallbackShots := fallbackPlanGridShots(cleanStory, req.StyleNotes, gridCount, req.SeedShots)
	normFallbackLock, normFallbackBible := normalizeVisualLock(gridVisualLock{}, fallbackBible, req.ArtStyle, cleanStory, req.StyleNotes)
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = truncateRunes(cleanStory, 24)
		if title == "" {
			title = fmt.Sprintf("%d宫格分镜方案", gridCount)
		}
	}
	if d == nil || d.SRVOR == nil || strings.TrimSpace(cleanStory) == "" {
		return title, normFallbackBible, normFallbackLock, fallbackShots, true, false
	}

	var refIdentities []*gridRefIdentity
	if len(refDataURLs) > 0 {
		refIdentities = inspectRefIdentitiesWithVLM(ctx, d, refDataURLs)
	}
	multiChar := isMultiCharacterGridStory(cleanStory, refIdentities, len(refDataURLs))

	sysPrompt, userMsg := buildGridPlanMessages(ctx, d, cleanStory, req.StyleNotes, req.AspectRatio, req.ArtStyle, hasRefs, refIdentities, multiChar, gridCount, req.SeedShots, nil)
	temp := 0.45
	resp, err := d.SRVOR.ChatCompletions(ctx, srvor.ChatRequest{
		Messages: []srvor.ChatMessage{
			{Role: "system", Content: sysPrompt},
			{Role: "user", Content: buildGridPlanUserContent(userMsg, refDataURLs)},
		},
		Temperature:     &temp,
		MaxTokens:       8192,
		DisableThinking: true,
	}, false)
	if err != nil {
		return title, normFallbackBible, normFallbackLock, fallbackShots, true, false
	}
	curTitle, rawBible, rawLock, curShots, parsedOK := mergePlannedShotsResponse(extractChatReplyText(resp), gridCount, title, normFallbackBible, fallbackShots)
	if !parsedOK {
		return title, normFallbackBible, normFallbackLock, fallbackShots, true, false
	}
	curLock, curBible := normalizeVisualLock(rawLock, rawBible, req.ArtStyle, cleanStory, req.StyleNotes)

	_, divReasons := validateGridPlanDiversity(curShots)
	_, arcReasons := validateGridNarrativeProgression(curShots)
	_, consReasons := validateGridPlanConsistencyWithRefs(curShots, curLock, cleanStory, req.StyleNotes, refIdentities, multiChar)
	allReasons := append(append(divReasons, arcReasons...), consReasons...)
	repaired := false
	if len(allReasons) > 0 {
		repaired = true
		sysRetry, msgRetry := buildGridPlanMessages(ctx, d, cleanStory, req.StyleNotes, req.AspectRatio, req.ArtStyle, hasRefs, refIdentities, multiChar, gridCount, nil, allReasons)
		tempRetry := 0.50
		if resp2, err2 := d.SRVOR.ChatCompletions(ctx, srvor.ChatRequest{
			Messages: []srvor.ChatMessage{
				{Role: "system", Content: sysRetry},
				{Role: "user", Content: buildGridPlanUserContent(msgRetry, refDataURLs)},
			},
			Temperature:     &tempRetry,
			MaxTokens:       8192,
			DisableThinking: true,
		}, false); err2 == nil {
			if t2, b2, l2, s2, ok2 := mergePlannedShotsResponse(extractChatReplyText(resp2), gridCount, curTitle, curBible, curShots); ok2 {
				curTitle, curShots = t2, s2
				curLock, curBible = normalizeVisualLock(l2, b2, req.ArtStyle, cleanStory, req.StyleNotes)
			}
		}
		if stillOK, _ := validateGridPlanDiversity(curShots); !stillOK {
			curShots = enforceShotVisualDifferentiation(curShots, curBible)
		}
	}
	for i := range curShots {
		if strings.TrimSpace(curShots[i].StoryBeat) == "" {
			curShots[i].StoryBeat = storyBeatForShotIndex(curShots[i].Index, gridCount)
		}
		if curShots[i].HasProtagonist == nil {
			hp := !shotIsPureEnvironmentOrProp(curShots[i])
			curShots[i].HasProtagonist = &hp
		}
		if curShots[i].Index <= 1 {
			f := false
			curShots[i].ContinuousWithPrev = &f
		} else if curShots[i].ContinuousWithPrev == nil {
			c := curShots[i].HasProtagonist == nil || *curShots[i].HasProtagonist
			curShots[i].ContinuousWithPrev = &c
		}
	}
	return curTitle, curBible, curLock, curShots, false, repaired
}
