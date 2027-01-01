package handlers_visual

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/srvor"
)

const defaultBrightSmileExcludeNeg = "露齿大笑，灿烂微笑，甜美笑容，弯眼月牙笑，苹果肌鼓起，咧嘴露齿笑"

var genFilenameNoisePattern = regexp.MustCompile(`(?i)\b(?:gemini_generated_image|comfyui|sd_output|img|image|photo|upload)_[a-z0-9_\-]+(?:\s*\(\d+\))?(?:\.[a-z]{3,4})?`)

type expressionEditPlan struct {
	MatchedIDs            []string
	TargetLabel           string
	VisualEditZH          string
	ActionUnits           string
	ConflictNeg           string
	ForbidBrightSmile     bool
	MatchedLegacySnippets []string
}

type sourceExpressionAnalysis struct {
	CurrentExpression string `json:"current_expression"`
	MouthState        string `json:"mouth_state"`
	EyeState          string `json:"eye_state"`
	HasSmile          bool   `json:"has_smile"`
	TeethVisible      bool   `json:"teeth_visible"`
}

var exprVLMSourceCache = struct {
	sync.RWMutex
	items map[string]sourceExpressionAnalysis
}{items: map[string]sourceExpressionAnalysis{}}

func resetExpressionVLMCacheForTest() {
	exprVLMSourceCache.Lock()
	exprVLMSourceCache.items = map[string]sourceExpressionAnalysis{}
	exprVLMSourceCache.Unlock()
}

func sha256HexShort(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func cleanReferenceNoiseLabel(label string) string {
	lbl := strings.TrimSpace(label)
	for _, ext := range []string{".png", ".jpg", ".jpeg", ".webp", ".PNG", ".JPG", ".JPEG", ".WEBP"} {
		lbl = strings.TrimSuffix(lbl, ext)
	}
	lbl = genFilenameNoisePattern.ReplaceAllString(lbl, "")
	lbl = strings.TrimSpace(strings.Trim(lbl, "·•-_ "))
	if lbl == "" || strings.HasPrefix(lbl, "图") && len([]rune(lbl)) <= 3 {
		return "图中的人物"
	}
	return lbl
}

// sanitizeImageEditUserPrompt 清除提示词中的 @[image:...] / Gemini_Generated_Image_*.png 乱码标签噪音，统一转为清晰图号指代。
func sanitizeImageEditUserPrompt(rawPrompt, cleanPrompt string, metas []imageEditRefMeta) string {
	src := strings.TrimSpace(rawPrompt)
	if src == "" {
		src = strings.TrimSpace(cleanPrompt)
	}
	if src == "" {
		return ""
	}
	byID := make(map[string]imageEditRefMeta, len(metas)*3)
	for _, m := range metas {
		for _, k := range []string{m.RefID, m.CharID, m.GalleryID} {
			if k = strings.TrimSpace(k); k != "" {
				if _, ok := byID[k]; !ok {
					byID[k] = m
				}
			}
		}
	}
	matches := structuredMentionExtPattern.FindAllStringSubmatchIndex(src, -1)
	if len(matches) == 0 {
		out := genFilenameNoisePattern.ReplaceAllString(src, "")
		return strings.Join(strings.Fields(out), " ")
	}
	var b strings.Builder
	cursor := 0
	for _, idx := range matches {
		b.WriteString(src[cursor:idx[0]])
		id := strings.TrimSpace(src[idx[4]:idx[5]])
		label := strings.TrimSpace(src[idx[6]:idx[7]])
		if m, ok := byID[id]; ok {
			b.WriteString(formatSlotRoleRef(m))
		} else {
			b.WriteString(cleanReferenceNoiseLabel(label))
		}
		cursor = idx[1]
	}
	b.WriteString(src[cursor:])
	cleaned := genFilenameNoisePattern.ReplaceAllString(b.String(), "")
	return strings.Join(strings.Fields(cleaned), " ")
}

func isForbidBrightSmileExpression(it common.PromptCraftItem) bool {
	id := strings.TrimSpace(it.ID)
	switch id {
	case "craft_expr_010", "craft_expr_011", "craft_expr_013", "craft_expr_014", "craft_expr_100", "craft_expr_101":
		return true
	case "craft_expr_001", "craft_expr_002", "craft_expr_003", "craft_expr_004", "craft_expr_005",
		"craft_expr_006", "craft_expr_007", "craft_expr_008", "craft_expr_009", "craft_expr_012",
		"craft_expr_015", "craft_expr_016", "craft_expr_017", "craft_expr_018", "craft_expr_019",
		"craft_expr_020", "craft_expr_091", "craft_expr_092", "craft_expr_095", "craft_expr_098", "craft_expr_099":
		return false
	}
	if strings.HasPrefix(id, "craft_expr_02") || strings.HasPrefix(id, "craft_expr_03") ||
		strings.HasPrefix(id, "craft_expr_04") || strings.HasPrefix(id, "craft_expr_05") ||
		strings.HasPrefix(id, "craft_expr_06") || strings.HasPrefix(id, "craft_expr_07") ||
		strings.HasPrefix(id, "craft_expr_08") {
		return id != "craft_expr_059" && id != "craft_expr_090"
	}
	neg, _ := it.Meta["conflict_negative_zh"].(string)
	if neg == "" {
		neg = it.NegativePrompt
	}
	return strings.Contains(neg, "露齿大笑") || strings.Contains(neg, "灿烂微笑")
}

func isNegatedExpressionMatch(text string, matchIdx int) bool {
	if matchIdx <= 0 {
		return false
	}
	prefix := text[:matchIdx]
	runes := []rune(prefix)
	if len(runes) > 6 {
		runes = runes[len(runes)-6:]
	}
	tail := strings.ToLower(strings.TrimSpace(string(runes)))
	for _, neg := range []string{"不要", "别", "勿", "禁止", "不能", "不是", "没有", "无", "不"} {
		if strings.HasSuffix(tail, neg) {
			return true
		}
	}
	return false
}

func metaString(meta map[string]any, key string) string {
	if meta == nil {
		return ""
	}
	v, _ := meta[key].(string)
	return strings.TrimSpace(v)
}

func splitChinesePhrases(s string) []string {
	parts := strings.FieldsFunc(s, func(r rune) bool {
		return r == '，' || r == ',' || r == '；' || r == ';' || r == '。' || r == '、'
	})
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); utf8.RuneCountInString(t) >= 3 {
			out = append(out, t)
		}
	}
	return out
}

func detectExpressionEditPlan(ctx context.Context, d *common.Deps, rawPrompt, cleanPrompt string, craftItemIDs []string) *expressionEditPlan {
	all := common.LoadPromptCraftItems(ctx, d, false)
	if len(all) == 0 {
		return nil
	}
	exprByID := make(map[string]common.PromptCraftItem, 128)
	exprItems := make([]common.PromptCraftItem, 0, 128)
	for _, it := range all {
		if it.Domain == "expression" {
			exprByID[it.ID] = it
			exprItems = append(exprItems, it)
		}
	}
	if len(exprItems) == 0 {
		return nil
	}

	picked := make([]common.PromptCraftItem, 0, 2)
	seenPicked := map[string]bool{}
	for _, cid := range craftItemIDs {
		if it, ok := exprByID[strings.TrimSpace(cid)]; ok && !seenPicked[it.ID] {
			seenPicked[it.ID] = true
			picked = append(picked, it)
			if len(picked) >= 2 {
				break
			}
		}
	}

	scanRaw := strings.TrimSpace(structuredMentionExtPattern.ReplaceAllString(rawPrompt, " "))
	if scanRaw == "" {
		scanRaw = cleanPrompt
	}
	scanLow := strings.ToLower(scanRaw + " " + cleanPrompt)

	type candidate struct {
		phrase string
		item   common.PromptCraftItem
		isEN   bool
	}
	cands := make([]candidate, 0, len(exprItems)*4)
	for _, it := range exprItems {
		addCand := func(p string, isEN bool) {
			p = strings.TrimSpace(p)
			if utf8.RuneCountInString(p) < 2 {
				return
			}
			cands = append(cands, candidate{phrase: strings.ToLower(p), item: it, isEN: isEN})
		}
		if leg := metaString(it.Meta, "legacy_prompt_zh"); leg != "" {
			addCand(leg, false)
			for _, sub := range splitChinesePhrases(leg) {
				addCand(sub, false)
			}
		}
		if strings.TrimSpace(it.PromptZH) != "" {
			addCand(it.PromptZH, false)
			for _, sub := range splitChinesePhrases(it.PromptZH) {
				addCand(sub, false)
			}
		}
		if sc := strings.TrimSpace(it.SubCategory); utf8.RuneCountInString(sc) >= 2 {
			addCand(sc, false)
		}
		if enLbl := metaString(it.Meta, "en_label"); len(enLbl) >= 4 {
			addCand(enLbl, true)
		}
	}
	sort.Slice(cands, func(i, j int) bool {
		ri, rj := utf8.RuneCountInString(cands[i].phrase), utf8.RuneCountInString(cands[j].phrase)
		if ri != rj {
			return ri > rj
		}
		return cands[i].item.ID < cands[j].item.ID
	})

	legacyHits := make([]string, 0, 8)
	seenLegacy := map[string]bool{}
	masked := scanLow
	for _, c := range cands {
		idx := strings.Index(masked, c.phrase)
		if idx < 0 {
			continue
		}
		if c.isEN {
			reEN, err := regexp.Compile(`\b` + regexp.QuoteMeta(c.phrase) + `\b`)
			if err != nil || !reEN.MatchString(masked) {
				continue
			}
		}
		if isNegatedExpressionMatch(masked, idx) {
			continue
		}
		if !seenPicked[c.item.ID] && len(picked) < 2 {
			seenPicked[c.item.ID] = true
			picked = append(picked, c.item)
		}
		if leg := metaString(c.item.Meta, "legacy_prompt_zh"); leg != "" {
			if !seenLegacy[leg] {
				seenLegacy[leg] = true
				legacyHits = append(legacyHits, leg)
			}
			for _, lp := range splitChinesePhrases(leg) {
				if !seenLegacy[lp] {
					seenLegacy[lp] = true
					legacyHits = append(legacyHits, lp)
				}
			}
		}
		masked = strings.ReplaceAll(masked, c.phrase, strings.Repeat(" ", len(c.phrase)))
	}
	if len(picked) == 0 {
		return nil
	}
	return assembleExpressionPlan(picked, legacyHits)
}

func assembleExpressionPlan(picked []common.PromptCraftItem, legacyHits []string) *expressionEditPlan {
	var ids, labels, visuals, aus, negs []string
	forbidSmile := false
	for _, it := range picked {
		ids = append(ids, it.ID)
		lbl := strings.TrimSpace(it.SubCategory)
		if lbl == "" {
			lbl = strings.TrimSpace(it.Title)
		}
		if lbl != "" {
			labels = append(labels, lbl)
		}
		vis := metaString(it.Meta, "visual_edit_zh")
		if vis == "" {
			vis = strings.TrimSpace(it.PromptZH)
		}
		if vis != "" {
			visuals = append(visuals, vis)
		}
		if au := metaString(it.Meta, "f_action_units"); au != "" {
			aus = append(aus, au)
		}
		neg := metaString(it.Meta, "conflict_negative_zh")
		if neg == "" {
			neg = strings.TrimSpace(it.NegativePrompt)
		}
		if neg != "" {
			negs = append(negs, neg)
		}
		if isForbidBrightSmileExpression(it) {
			forbidSmile = true
		}
	}
	if forbidSmile {
		negs = append(negs, defaultBrightSmileExcludeNeg)
	}
	return &expressionEditPlan{
		MatchedIDs:            ids,
		TargetLabel:           strings.Join(labels, " + "),
		VisualEditZH:          strings.Join(visuals, "；"),
		ActionUnits:           strings.Join(aus, "；"),
		ConflictNeg:           mergeUniquePromptClauses(negs...),
		ForbidBrightSmile:     forbidSmile,
		MatchedLegacySnippets: legacyHits,
	}
}

func mergeUniquePromptClauses(parts ...string) string {
	seen := map[string]bool{}
	out := make([]string, 0, 16)
	for _, p := range parts {
		for _, seg := range strings.FieldsFunc(p, func(r rune) bool {
			return r == '，' || r == ',' || r == '；' || r == ';'
		}) {
			t := strings.TrimSpace(seg)
			if t == "" {
				continue
			}
			low := strings.ToLower(t)
			if !seen[low] {
				seen[low] = true
				out = append(out, t)
			}
		}
	}
	return strings.Join(out, "，")
}

func stripLegacyExpressionSnippets(note string, plan *expressionEditPlan) string {
	if note == "" || plan == nil || len(plan.MatchedLegacySnippets) == 0 {
		return note
	}
	out := note
	snips := append([]string(nil), plan.MatchedLegacySnippets...)
	sort.Slice(snips, func(i, j int) bool {
		return utf8.RuneCountInString(snips[i]) > utf8.RuneCountInString(snips[j])
	})
	for _, s := range snips {
		if s != "" {
			out = strings.ReplaceAll(out, s, " ")
		}
	}
	out = strings.Trim(strings.Join(strings.Fields(out), " "), "，。、,.;；:：!！")
	return out
}

func analyzeSourceExpressionWithVLM(ctx context.Context, d *common.Deps, imgBytes []byte) *sourceExpressionAnalysis {
	if d == nil || d.SRVOR == nil || len(imgBytes) == 0 {
		return nil
	}
	key := sha256HexShort(imgBytes)
	exprVLMSourceCache.RLock()
	if hit, ok := exprVLMSourceCache.items[key]; ok {
		exprVLMSourceCache.RUnlock()
		cp := hit
		return &cp
	}
	exprVLMSourceCache.RUnlock()

	ct := http.DetectContentType(imgBytes)
	if ct != "image/png" && ct != "image/jpeg" && ct != "image/webp" {
		ct = "image/png"
	}
	dataURL := "data:" + ct + ";base64," + base64.StdEncoding.EncodeToString(imgBytes)
	sys := "你是严谨的面部微表情分析师。请客观识别参考图中主人物当前的面部表情特征，仅输出单行合法 JSON：" +
		"{\"current_expression\":\"简洁中文描述\",\"mouth_state\":\"闭唇/露齿微笑/微张/抿唇等\",\"eye_state\":\"弯眼笑/平视/微眯等\",\"has_smile\":true,\"teeth_visible\":true}。"
	temp := 0.1
	vlmCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	resp, err := d.SRVOR.ChatCompletions(vlmCtx, srvor.ChatRequest{
		Messages: []srvor.ChatMessage{
			{Role: "system", Content: sys},
			{Role: "user", Content: buildGridPlanUserContent("请客观分析图中人物当前五官表情、口唇开合与是否露齿微笑。", []string{dataURL})},
		},
		Temperature:     &temp,
		MaxTokens:       220,
		DisableThinking: true,
	}, false)
	cancel()
	if err != nil {
		return nil
	}
	var parsed sourceExpressionAnalysis
	if json.Unmarshal([]byte(extractJSONObject(extractChatReplyText(resp))), &parsed) != nil || strings.TrimSpace(parsed.CurrentExpression) == "" {
		return nil
	}
	exprVLMSourceCache.Lock()
	if len(exprVLMSourceCache.items) >= 128 {
		exprVLMSourceCache.items = map[string]sourceExpressionAnalysis{}
	}
	exprVLMSourceCache.items[key] = parsed
	exprVLMSourceCache.Unlock()
	return &parsed
}

func buildSourceDiffInstruction(src *sourceExpressionAnalysis, plan *expressionEditPlan) string {
	if src == nil || plan == nil || strings.TrimSpace(src.CurrentExpression) == "" {
		return ""
	}
	stateDesc := strings.TrimSpace(src.CurrentExpression)
	detail := strings.TrimSpace(joinNonEmptyUnique([]string{src.MouthState, src.EyeState}))
	if detail != "" {
		stateDesc += "（" + detail + "）"
	}
	if (src.HasSmile || src.TeethVisible) && plan.ForbidBrightSmile {
		return fmt.Sprintf("原图人物当前呈现「%s」，必须彻底消除原图露出的牙齿、上扬的苹果肌与眼尾笑纹，完全关闭笑容并重塑五官为目标表情。", stateDesc)
	}
	return fmt.Sprintf("原图人物当前为「%s」，请彻底打破并替换原有五官表情肌肉状态。", stateDesc)
}

func buildExpressionAwareImageEditPrompts(
	rawPrompt, cleanPrompt, negPrompt string,
	metas []imageEditRefMeta,
	plan *expressionEditPlan,
	srcAnalysis *sourceExpressionAnalysis,
	alreadyRoleWrapped bool,
) (string, string) {
	if plan == nil {
		return cleanPrompt, negPrompt
	}
	primarySlot := 1
	for _, m := range metas {
		if m.Role != "pose" && m.Role != "outfit" {
			primarySlot = m.SlotIndex
			break
		}
	}
	var sb strings.Builder
	if alreadyRoleWrapped {
		sb.WriteString(strings.TrimSpace(cleanPrompt))
		sb.WriteString(" ")
	}
	fmt.Fprintf(&sb, "【面部表情精修】将图%d中人物的面部表情彻底修改替换为「%s」，完全清除图%d原有的表情与嘴型。", primarySlot, plan.TargetLabel, primarySlot)
	if diff := buildSourceDiffInstruction(srcAnalysis, plan); diff != "" {
		fmt.Fprintf(&sb, "【原图表情差分修正】%s", diff)
	}
	if plan.VisualEditZH != "" {
		fmt.Fprintf(&sb, "【目标五官肌肉形态】%s", plan.VisualEditZH)
		if plan.ActionUnits != "" {
			fmt.Fprintf(&sb, "（FACS要点：%s）", plan.ActionUnits)
		}
		sb.WriteString("。")
	}
	if !alreadyRoleWrapped {
		fmt.Fprintf(&sb, "【身份与画面锁死】严格保持图%d人物的真实五官容貌身份、脸型、发色发型、服饰、机位构图、光影与背景环境完全不变，真实写实摄影质感。", primarySlot)
		note := sanitizeImageEditUserPrompt(rawPrompt, cleanPrompt, metas)
		note = stripLegacyExpressionSnippets(note, plan)
		for _, tok := range []string{fmt.Sprintf("图%d中的人物", primarySlot), "图中的人物"} {
			note = strings.ReplaceAll(note, tok, " ")
		}
		for _, lbl := range strings.Fields(plan.TargetLabel) {
			if lbl != "+" {
				note = strings.ReplaceAll(note, lbl, " ")
			}
		}
		if note = strings.Trim(strings.Join(strings.Fields(note), " "), "，。、,.;；:：!！"); note != "" {
			fmt.Fprintf(&sb, "【用户补充要求】%s", note)
		}
	}
	return sb.String(), mergeUniquePromptClauses(negPrompt, plan.ConflictNeg)
}

func verifyEditedExpressionWithVLM(ctx context.Context, d *common.Deps, imgBytes []byte, plan *expressionEditPlan) (bool, string, string, string) {
	if plan == nil || d == nil || d.SRVOR == nil || len(imgBytes) == 0 {
		return true, "", "", ""
	}
	ct := http.DetectContentType(imgBytes)
	if ct != "image/png" && ct != "image/jpeg" && ct != "image/webp" {
		ct = "image/png"
	}
	dataURL := "data:" + ct + ";base64," + base64.StdEncoding.EncodeToString(imgBytes)
	forbidRule := ""
	if plan.ForbidBrightSmile {
		forbidRule = "；特别注意：当前目标禁止露齿大笑或灿烂弯眼甜笑，若成图依然呈现露齿微笑、苹果肌鼓起或明显友善笑意，必须判定 ok=false"
	}
	sys := "你是严谨的影视表情质检员。请核对输入成图中主人物的五官、嘴唇开合、嘴角弧度、苹果肌与眼神是否与目标表情一致" + forbidRule +
		"。仅输出单行合法 JSON：{\"ok\":true,\"detected_expression\":\"\",\"issue\":\"\",\"fix_prompt\":\"\",\"extra_negative\":\"\"}；若偏差明显则置 ok=false 并给出精准肌肉修正 fix_prompt 与 extra_negative。"
	userMsg := fmt.Sprintf("目标表情：%s；五官形态要求：%s（FACS：%s）。请核验成图是否达标。", plan.TargetLabel, plan.VisualEditZH, plan.ActionUnits)
	temp := 0.1
	vlmCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	resp, err := d.SRVOR.ChatCompletions(vlmCtx, srvor.ChatRequest{
		Messages: []srvor.ChatMessage{
			{Role: "system", Content: sys},
			{Role: "user", Content: buildGridPlanUserContent(userMsg, []string{dataURL})},
		},
		Temperature:     &temp,
		MaxTokens:       240,
		DisableThinking: true,
	}, false)
	cancel()
	if err != nil {
		return true, "", "", ""
	}
	var parsed struct {
		OK            *bool  `json:"ok"`
		Issue         string `json:"issue"`
		FixPrompt     string `json:"fix_prompt"`
		ExtraNegative string `json:"extra_negative"`
	}
	if json.Unmarshal([]byte(extractJSONObject(extractChatReplyText(resp))), &parsed) != nil || parsed.OK == nil {
		return true, "", "", ""
	}
	if !*parsed.OK && (strings.TrimSpace(parsed.Issue) != "" || strings.TrimSpace(parsed.FixPrompt) != "") {
		fix := fallbackStr(parsed.FixPrompt, plan.VisualEditZH)
		extraNeg := fallbackStr(parsed.ExtraNegative, plan.ConflictNeg)
		return false, strings.TrimSpace(parsed.Issue), strings.TrimSpace(fix), strings.TrimSpace(extraNeg)
	}
	return true, "", "", ""
}

// enhanceT2IExpressionPrompt 在纯文生图路径中将命中旧版冲突短语的文本无损替换为新版 FACS 描述。
func enhanceT2IExpressionPrompt(ctx context.Context, d *common.Deps, cleanPrompt string) string {
	out := cleanPrompt
	for _, it := range common.LoadPromptCraftItems(ctx, d, false) {
		if it.Domain != "expression" {
			continue
		}
		leg := metaString(it.Meta, "legacy_prompt_zh")
		if leg != "" && strings.Contains(out, leg) && strings.TrimSpace(it.PromptZH) != "" {
			out = strings.ReplaceAll(out, leg, strings.TrimSpace(it.PromptZH))
		}
	}
	return out
}
