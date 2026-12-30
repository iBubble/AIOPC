package handlers_visual

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/srvor"
)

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
		"raindrop", "puddle", "reflection", "back view", "walking away", "over the shoulder",
		"empty street", "wide shot", "establishing", "hem", "collar", "cuff", "footstep", "shoe", "details",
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

func buildNarrativeArcGuide(gridCount int) string {
	switch gridCount {
	case 6:
		return "#1 起(开端建置) -> #2 承(事件触发) -> #3 承(行动推进) -> #4 转(转折/发现线索) -> #5 高潮(情绪/动作核心) -> #6 合(结局余韵收束)"
	case 9:
		return "#1-#2 起(开场建置->触发事件) -> #3-#4 承(决定行动->空间移动推进) -> #5-#6 转(空间切换/关键转折) -> #7-#8 高潮(核心互动/情绪释放) -> #9 合(结局余韵收尾)"
	case 18:
		return "#1-#3 起(开端与线索建置) -> #4-#8 承(行动展开与空间迁移) -> #9-#12 转(冲突转折与视角切换) -> #13-#16 高潮(核心爆发与释放) -> #17-#18 合(余韵收尾)"
	default:
		return "#1-#4 起(开端建置与触发) -> #5-#10 承(持续推进与历程) -> #11-#16 转(转折揭示与变局) -> #17-#22 高潮(高能爆发与释放) -> #23-#25 合(收束落幕)"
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

func buildGridPlanMessages(cleanStory, styleNotes, ratio string, gridCount int, seeds []gridStoryboardShotMeta, repairFeedback []string) (string, string) {
	cols, rows, totalSec, longShots, _ := gridLayoutSpec(gridCount)
	seedLine := fmt.Sprintf("目标画幅：%s", fallbackStr(ratio, "16:9"))
	if len(repairFeedback) == 0 && len(seeds) > 0 {
		if okDiv, _ := validateGridPlanDiversity(seeds); okDiv {
			if seedJSON, err := json.Marshal(seeds); err == nil {
				seedLine += "；已有参考种子镜头：" + string(seedJSON)
			}
		}
	}
	lines := []string{
		fmt.Sprintf("请把用户的整体剧情/角色/场景需求按真实电影时间线，精准拆分为严格 %d 个有因果剧情推进的连续分镜镜头（%d×%d 宫格，建议视频总时长 %d 秒，2秒镜头编号：%v，其余为1秒镜头）。", gridCount, cols, rows, totalSec, longShots),
		"本宫格剧情时间线节奏：" + buildNarrativeArcGuide(gridCount),
		`严格输出单一合法 JSON 对象：{"title":"方案标题","style_bible":"60-100字集中浓缩主角外貌服装、场景环境与电影光线色彩锚定","shots":[{"index":1,"story_beat":"6-12字剧情节拍如起·街口驻足/承·手机亮屏/转·推门入暖光/高潮·四目相对/合·雨窗收尾","title":"镜01简题","shot_size":"大远景|全景|中景|近景|特写|微距","camera_movement":"推镜|拉镜|横摇|跟拍|定机|俯拍|仰拍","duration_sec":2,"visual_prompt":"55-100字中文静态构图画面词","motion_prompt":"15-35 words single-line English pure camera and physical action progression prompt"}]}`,
		"",
		"【强制剧情发展时间线与反雷同铁律 — 违反任意一条将直接被驳回重写】：",
		fmt.Sprintf("1. shots 长度必须严格等于 %d，index 从 1 到 %d；全片必须按时间顺序展开因果故事，每一镜都是前一镜动作发展的下一拍（如触发事件→决定行动→空间移动/环境变换→发现线索/转折→核心互动/情绪释放→余韵收尾），天然适配首尾帧视频衔接。", gridCount, gridCount),
		"2. 若用户输入完整剧情则按情节点逐格落位；若用户仅提供人物外形与环境设定（未明写后续情节），AI 导演必须以该人物与场景为起点，主动编排出一条自然、有空间转移、有行动动机与情绪转折的完整微电影故事！严禁拍成主角站在同一位置一动不动的 9 张静态写真集。",
		"3. 每个镜头的 story_beat 必须清晰标出当前剧情阶段与具体事件变化（严禁缺失或重复）；全片景别与机位视角须交错拉开，避免连续多镜同景别。",
		"4. 每个镜头的 visual_prompt 必须用【本镜专属景别+机位视角+剧情推进到此刻的新动作/新位置】开头（如「大远景俯拍女子在红绿灯街口停步查看亮屏手机…」「中景过肩跟拍她转身推开暖光旧书店木门…」）；严禁复制用户长段设定，单镜中仅可用 8–15 字极简短称呼保持人物一致，非正脸/空镜无需强写五官。",
		"5. 每个镜头的 motion_prompt（英文视频/首尾帧动作词）只写「运镜轨迹 + 从当前动作如何推进到下一剧情节拍 + 雨光衣角等物理动态」，严禁复读人物年龄外貌与整段街道背景设定。",
		"6. 表演与运镜质感：人物神态必须写具体眼/眉/唇/手部微动作（如微蹙眉、抿唇、抬眼、手指攥紧）替代抽象情绪词，相邻镜头遵循景别递进与空间轴线连续，英文 motion_prompt 使用专业电影运镜动词（slow dolly-in, gentle pan, steady tracking, rack focus）。",
		"",
		"用户原始需求：" + cleanStory,
		"补充风格要求：" + strings.TrimSpace(styleNotes),
		seedLine,
	}
	if len(repairFeedback) > 0 {
		lines = append(lines,
			"",
			"【上一轮生成的分镜未通过剧情演进与防重复质检，请彻底丢弃旧写法、从头重写全部镜头，逐条修正】：",
			"- "+strings.Join(repairFeedback, "\n- "),
		)
	}
	sys := "你是电影导演与分镜摄影指导。必须严格依据时间线起承转合把用户需求编排成连续推进的故事分镜，绝不原地拍静态写真；同时保证每镜中文 visual_prompt 互异、英文 motion_prompt 纯写运镜与动作演化无外貌复读。只输出单行合法 JSON。"
	return sys, strings.Join(lines, "\n")
}

func mergePlannedShotsResponse(raw string, gridCount int, fallbackTitle, fallbackBible string, fallbackShots []gridStoryboardShotMeta) (string, string, []gridStoryboardShotMeta, bool) {
	var parsed struct {
		Title      string                   `json:"title"`
		StyleBible string                   `json:"style_bible"`
		Shots      []gridStoryboardShotMeta `json:"shots"`
	}
	if json.Unmarshal([]byte(extractJSONObject(raw)), &parsed) != nil || len(parsed.Shots) == 0 {
		return fallbackTitle, fallbackBible, fallbackShots, false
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
		if ps.DurationSec == 1 || ps.DurationSec == 2 {
			target.DurationSec = ps.DurationSec
		} else {
			target.DurationSec = durMap[idx]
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
	return title, bible, out, true
}

func planGridShotsInternal(ctx context.Context, d *common.Deps, wsID string, req gridPlanRequest) (string, string, []gridStoryboardShotMeta, bool, bool) {
	gridCount := req.GridCount
	if _, _, _, _, ok := gridLayoutSpec(gridCount); !ok {
		gridCount = 9
	}
	cleanStory, _, _ := resolvePromptMentions(ctx, d, wsID, req.StoryPrompt)
	fallbackBible, fallbackShots := fallbackPlanGridShots(cleanStory, req.StyleNotes, gridCount, req.SeedShots)
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = truncateRunes(cleanStory, 24)
		if title == "" {
			title = fmt.Sprintf("%d宫格分镜方案", gridCount)
		}
	}
	if d == nil || d.SRVOR == nil || strings.TrimSpace(cleanStory) == "" {
		return title, fallbackBible, fallbackShots, true, false
	}

	sysPrompt, userMsg := buildGridPlanMessages(cleanStory, req.StyleNotes, req.AspectRatio, gridCount, req.SeedShots, nil)
	temp := 0.45
	resp, err := d.SRVOR.ChatCompletions(ctx, srvor.ChatRequest{
		Messages: []srvor.ChatMessage{
			{Role: "system", Content: sysPrompt},
			{Role: "user", Content: userMsg},
		},
		Temperature:     &temp,
		MaxTokens:       8192,
		DisableThinking: true,
	}, false)
	if err != nil {
		return title, fallbackBible, fallbackShots, true, false
	}
	curTitle, curBible, curShots, parsedOK := mergePlannedShotsResponse(extractChatReplyText(resp), gridCount, title, fallbackBible, fallbackShots)
	if !parsedOK {
		return title, fallbackBible, fallbackShots, true, false
	}

	_, divReasons := validateGridPlanDiversity(curShots)
	_, arcReasons := validateGridNarrativeProgression(curShots)
	allReasons := append(divReasons, arcReasons...)
	repaired := false
	if len(allReasons) > 0 {
		repaired = true
		sysRetry, msgRetry := buildGridPlanMessages(cleanStory, req.StyleNotes, req.AspectRatio, gridCount, nil, allReasons)
		tempRetry := 0.55
		if resp2, err2 := d.SRVOR.ChatCompletions(ctx, srvor.ChatRequest{
			Messages: []srvor.ChatMessage{
				{Role: "system", Content: sysRetry},
				{Role: "user", Content: msgRetry},
			},
			Temperature:     &tempRetry,
			MaxTokens:       8192,
			DisableThinking: true,
		}, false); err2 == nil {
			if t2, b2, s2, ok2 := mergePlannedShotsResponse(extractChatReplyText(resp2), gridCount, curTitle, curBible, curShots); ok2 {
				curTitle, curBible, curShots = t2, b2, s2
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
	}
	return curTitle, curBible, curShots, false, repaired
}
