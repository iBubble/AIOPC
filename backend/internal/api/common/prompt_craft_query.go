package common

import (
	"context"
	"fmt"
	"strings"
)

// PromptCraftFilter 描述技法库分页查询与统计过滤参数。
type PromptCraftFilter struct {
	WorkspaceID     string
	Domain          string
	Category        string
	Module          string
	Query           string
	EnabledFilter   string // "" | "true" | "false"
	IncludeDisabled bool
	Page            int
	PageSize        int
}

// PromptCraftSearchResult 为分页查询与域/分类聚合计数结果。
type PromptCraftSearchResult struct {
	Items              []PromptCraftItem         `json:"items"`
	Total              int                       `json:"total"`
	Page               int                       `json:"page"`
	PageSize           int                       `json:"page_size"`
	DomainCounts       map[string]int            `json:"domain_counts"`
	CategoriesByDomain map[string]map[string]int `json:"categories_by_domain"`
	Domains            []PromptCraftDomainInfo   `json:"domains"`
}

var craftDomainOrder = []string{
	"emotion_arc", "expression", "action_closeup",
	"camera_movement", "cinema_style", "performance_rule", "new_media_skill",
}

// SearchPromptCraftItems 执行多维度过滤、分页与统计聚合（直接复用预建索引只读快照，零全表拷贝与重复序列化）。
func SearchPromptCraftItems(ctx context.Context, d *Deps, f PromptCraftFilter) PromptCraftSearchResult {
	snap := loadPromptCraftSnapshotForWorkspace(ctx, d, f.WorkspaceID)
	dom := strings.ToLower(strings.TrimSpace(f.Domain))
	if dom == "all" {
		dom = ""
	}
	cat := strings.TrimSpace(f.Category)
	mod := strings.ToLower(strings.TrimSpace(f.Module))
	q := strings.ToLower(strings.TrimSpace(f.Query))
	ef := strings.ToLower(strings.TrimSpace(f.EnabledFilter))

	domCounts := make(map[string]int, len(craftDomainOrder))
	catByDom := make(map[string]map[string]int, len(craftDomainOrder))
	filtered := make([]PromptCraftItem, 0, 64)

	if snap != nil {
		for idx, it := range snap.allSorted {
			if !f.IncludeDisabled && !it.Enabled {
				continue
			}
			if ef == "true" && !it.Enabled {
				continue
			}
			if ef == "false" && it.Enabled {
				continue
			}
			if mod != "" && mod != "all" {
				matched := false
				for _, am := range it.ApplicableModules {
					if strings.EqualFold(am, mod) {
						matched = true
						break
					}
				}
				if !matched {
					continue
				}
			}
			if q != "" && !strings.Contains(snap.hayLower[idx], q) {
				continue
			}
			domCounts[it.Domain]++
			if catByDom[it.Domain] == nil {
				catByDom[it.Domain] = map[string]int{}
			}
			if it.Category != "" {
				catByDom[it.Domain][it.Category]++
			}
			if dom != "" && it.Domain != dom {
				continue
			}
			if cat != "" && it.Category != cat && it.SubCategory != cat {
				continue
			}
			filtered = append(filtered, it)
		}
	}

	page, size := f.Page, f.PageSize
	if page <= 0 {
		page = 1
	}
	if size <= 0 {
		size = 24
	}
	if size > 200 {
		size = 200
	}
	total := len(filtered)
	start := (page - 1) * size
	if start > total {
		start = total
	}
	end := start + size
	if end > total {
		end = total
	}

	domains := make([]PromptCraftDomainInfo, 0, len(craftDomainOrder))
	for _, k := range craftDomainOrder {
		if info, ok := ValidPromptCraftDomains[k]; ok {
			domains = append(domains, info)
		}
	}
	return PromptCraftSearchResult{
		Items:              filtered[start:end],
		Total:              total,
		Page:               page,
		PageSize:           size,
		DomainCounts:       domCounts,
		CategoriesByDomain: catByDom,
		Domains:            domains,
	}
}

// FindPromptCraftByIDForWorkspace 按 ID 在指定工作空间/公开可见范围内 O(1) 查询单条技法资产。
func FindPromptCraftByIDForWorkspace(ctx context.Context, d *Deps, workspaceID, id string) (*PromptCraftItem, bool) {
	target := strings.TrimSpace(id)
	if target == "" {
		return nil, false
	}
	snap := loadPromptCraftSnapshotForWorkspace(ctx, d, workspaceID)
	if snap == nil {
		return nil, false
	}
	it, ok := snap.byID[target]
	if !ok {
		return nil, false
	}
	cp := it
	return &cp, true
}

// FindPromptCraftByID 按 ID 精确查询单条公开可见技法资产（含磁盘兜底）。
func FindPromptCraftByID(ctx context.Context, d *Deps, id string) (*PromptCraftItem, bool) {
	return FindPromptCraftByIDForWorkspace(ctx, d, "", id)
}

// BuildPromptCraftGuidanceBlock 将选中的情绪弧线、运镜技法与三轴表演参数转为导演写作注入正文。
func BuildPromptCraftGuidanceBlock(ctx context.Context, d *Deps, arcID, cameraID string, craftIDs []string, threeAxis map[string]int) string {
	var parts []string
	if len(threeAxis) > 0 {
		p := threeAxis["pressure"]
		a := threeAxis["amplitude"]
		c := threeAxis["control"]
		if p > 0 || a > 0 || c > 0 {
			gap := p - a
			hint := "balanced emotional expression"
			if gap >= 2 && c >= 4 {
				hint = "high self-control under strong internal pressure: prioritize micro-expression leaks (eye moisture, jaw tension, swallowing, shallow breath) over broad melodramatic acting"
			} else if a >= 4 {
				hint = "visible physical and facial release aligned with peak emotion"
			}
			parts = append(parts, fmt.Sprintf("Performance Three-Axis Control: Internal Pressure %d/5 | External Amplitude %d/5 | Self-Control %d/5 (%s).", p, a, c, hint))
		}
	}
	snap := loadPromptCraftSnapshotForWorkspace(ctx, d, "")
	lookup := func(id string) (PromptCraftItem, bool) {
		if snap == nil {
			return PromptCraftItem{}, false
		}
		it, ok := snap.byID[strings.TrimSpace(id)]
		return it, ok
	}
	if arc, ok := lookup(arcID); ok {
		line := fmt.Sprintf("Selected Emotion Arc (%s): %s", arc.Title, arc.Summary)
		if rawBeats, exists := arc.Meta["timeline_beats"].([]any); exists && len(rawBeats) > 0 {
			beats := make([]string, 0, len(rawBeats))
			for _, rb := range rawBeats {
				if bm, ok := rb.(map[string]any); ok {
					beats = append(beats, fmt.Sprintf("[%v] %v", bm["time"], bm["desc"]))
				}
			}
			if len(beats) > 0 {
				line += "\nTimeline beats to adapt cleanly into the requested duration:\n" + strings.Join(beats, "\n")
			}
		} else if arc.PromptZH != "" {
			line += "\n" + arc.PromptZH
		}
		parts = append(parts, line)
	}
	if cam, ok := lookup(cameraID); ok {
		txt := cam.PromptZH
		if cam.PromptEN != "" {
			txt += " (" + cam.PromptEN + ")"
		}
		parts = append(parts, fmt.Sprintf("Selected Camera Craft (%s): %s", cam.Title, txt))
	}
	for _, cid := range craftIDs {
		if cid == arcID || cid == cameraID {
			continue
		}
		if it, ok := lookup(cid); ok {
			parts = append(parts, fmt.Sprintf("Craft Reference [%s · %s]: %s", it.Domain, it.Title, it.PromptZH))
		}
	}
	return strings.Join(parts, "\n\n")
}

// buildDefaultPerformanceNegativeGuardFromItems 从只读切片中提取结构化防畸变负面约束包，避免重复读取数据库/磁盘。
func buildDefaultPerformanceNegativeGuardFromItems(items []PromptCraftItem, lang string) string {
	isZH := strings.EqualFold(strings.TrimSpace(lang), "zh")
	var zhParts, enParts []string
	seen := map[string]bool{}
	addUnique := func(dst *[]string, s string) {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			return
		}
		seen[s] = true
		*dst = append(*dst, s)
	}
	ruleENMap := map[string]string{
		"craft_rule_036": "facial distortion, warped eyes, asymmetrical eye drift, exaggerated cartoonish expression",
		"craft_rule_037": "extra fingers, deformed hands, fused fingers, limb clipping, body interpenetration, foot sliding, teleportation, clothing clipping",
		"craft_rule_038": "identity drift, hairstyle change, outfit inconsistency, sudden lighting or style jump",
		"craft_rule_039": "flickering background, unstable camera jitter",
	}
	for _, it := range items {
		if it.Domain != "performance_rule" {
			continue
		}
		if it.Category != "结构化负面约束包" && !strings.HasPrefix(it.ID, "craft_rule_03") {
			continue
		}
		if it.ID != "craft_rule_036" && it.ID != "craft_rule_037" && it.ID != "craft_rule_038" && it.ID != "craft_rule_039" && it.Category != "结构化负面约束包" {
			continue
		}
		if isZH {
			addUnique(&zhParts, fallbackNonEmptyStr(it.NegativePrompt, it.PromptZH))
		} else {
			if strings.TrimSpace(it.PromptEN) != "" {
				addUnique(&enParts, it.PromptEN)
			} else if mapped, ok := ruleENMap[it.ID]; ok {
				addUnique(&enParts, mapped)
			}
		}
	}
	if isZH {
		if len(zhParts) == 0 {
			return "面部稳定不变形，五官位置恒定，表情不夸张不卡通，手部五指正确，肢体与服装不穿模，人物发型穿搭光影全程一致，背景不闪烁"
		}
		return strings.Join(zhParts, "；")
	}
	if len(enParts) == 0 {
		return "facial distortion, deformed hands, extra fingers, limb clipping, identity drift, flickering background, unstable camera jitter"
	}
	return strings.Join(enParts, ", ")
}

// BuildDefaultPerformanceNegativeGuard 从技法库召回结构化防畸变负面约束包（craft_rule_036~039），输出中/英文负向提示词。
func BuildDefaultPerformanceNegativeGuard(ctx context.Context, d *Deps, lang string) string {
	snap := loadPromptCraftSnapshotForWorkspace(ctx, d, "")
	if snap == nil {
		return buildDefaultPerformanceNegativeGuardFromItems(nil, lang)
	}
	return buildDefaultPerformanceNegativeGuardFromItems(snap.enabled, lang)
}

// BuildImplicitFACSCraftGuidance 根据剧情文案隐式召回 FACS 微表情肌肉规则、表情词典与负面约束摘要（<=600字）。
func BuildImplicitFACSCraftGuidance(ctx context.Context, d *Deps, storyText string) string {
	snap := loadPromptCraftSnapshotForWorkspace(ctx, d, "")
	if snap == nil || len(snap.enabled) == 0 {
		return ""
	}
	items := snap.enabled
	lowStory := strings.ToLower(strings.TrimSpace(storyText))
	keywordGroups := [][]string{
		{"悬疑", "神秘", "警惕", "警觉", "紧张", "恐惧", "害怕", "颤抖", "密信", "追踪", "逃", "dark", "tense", "suspense", "alert", "wary", "fear"},
		{"微笑", "笑", "温暖", "希望", "释怀", "愉悦", "喜", "夕阳", "重逢", "坚定", "smile", "warm", "hopeful", "relief", "joy"},
		{"悲伤", "伤痛", "失落", "失望", "隐忍", "哭", "泪", "离别", "克制", "sad", "grief", "tears", "restrained"},
		{"愤怒", "对峙", "冲突", "怒", "质问", "冷峻", "angry", "confront", "glare", "firm"},
	}
	matchedKw := make([]string, 0, 12)
	for _, grp := range keywordGroups {
		hit := false
		for _, kw := range grp {
			if lowStory != "" && strings.Contains(lowStory, kw) {
				hit = true
				break
			}
		}
		if hit {
			matchedKw = append(matchedKw, grp...)
		}
	}
	if len(matchedKw) == 0 {
		matchedKw = []string{"警惕", "坚定", "微笑", "克制", "眉", "眼", "唇"}
	}
	scoreItem := func(it PromptCraftItem) int {
		hay := strings.ToLower(it.Title + " " + it.Summary + " " + it.Category + " " + it.PromptZH + " " + it.PromptEN)
		score := 0
		for _, kw := range matchedKw {
			if strings.Contains(hay, kw) {
				score += 2
			}
		}
		if it.Domain == "performance_rule" && strings.Contains(it.Category, "复合表情") {
			score += 2
		}
		if it.Domain == "performance_rule" && (strings.Contains(it.Category, "眉部") || strings.Contains(it.Category, "眼部") || strings.Contains(it.Category, "唇部")) {
			score++
		}
		return score
	}

	var perfPicked, exprPicked []string
	for _, it := range items {
		if it.Domain == "performance_rule" && it.Category != "结构化负面约束包" {
			if len(perfPicked) < 3 && scoreItem(it) >= 2 {
				perfPicked = append(perfPicked, fmt.Sprintf("%s（%s）", it.Title, it.PromptZH))
			}
			continue
		}
		if it.Domain == "expression" && len(exprPicked) < 2 && scoreItem(it) >= 2 {
			en := strings.TrimSpace(it.PromptEN)
			if en != "" {
				exprPicked = append(exprPicked, fmt.Sprintf("%s: %s", it.Title, en))
			} else {
				exprPicked = append(exprPicked, fmt.Sprintf("%s: %s", it.Title, it.PromptZH))
			}
		}
	}
	negSummary := buildDefaultPerformanceNegativeGuardFromItems(items, "zh")

	var blocks []string
	if len(perfPicked) > 0 {
		blocks = append(blocks, "FACS 肌肉微动作规范："+strings.Join(perfPicked, "；"))
	}
	if len(exprPicked) > 0 {
		blocks = append(blocks, "表情英译控词参考："+strings.Join(exprPicked, "；"))
	}
	if negSummary != "" {
		blocks = append(blocks, "防畸变约束："+negSummary)
	}
	out := strings.Join(blocks, "\n")
	runes := []rune(out)
	if len(runes) > 600 {
		return string(runes[:597]) + "..."
	}
	return out
}

func fallbackNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
