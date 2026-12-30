package common

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// PromptCraftFilter 描述技法库分页查询与统计过滤参数。
type PromptCraftFilter struct {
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

// SearchPromptCraftItems 执行多维度过滤、分页与统计聚合。
func SearchPromptCraftItems(ctx context.Context, d *Deps, f PromptCraftFilter) PromptCraftSearchResult {
	all := LoadPromptCraftItems(ctx, d, f.IncludeDisabled)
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

	for _, it := range all {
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
		if q != "" {
			tagsRaw, _ := json.Marshal(it.Tags)
			hay := strings.ToLower(it.Title + " " + it.Summary + " " + it.Category + " " + it.SubCategory + " " + it.PromptZH + " " + it.PromptEN + " " + string(tagsRaw))
			if !strings.Contains(hay, q) {
				continue
			}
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

// FindPromptCraftByID 按 ID 精确查询单条技法资产（含磁盘兜底）。
func FindPromptCraftByID(ctx context.Context, d *Deps, id string) (*PromptCraftItem, bool) {
	target := strings.TrimSpace(id)
	if target == "" {
		return nil, false
	}
	all := LoadPromptCraftItems(ctx, d, true)
	for i := range all {
		if all[i].ID == target {
			cp := all[i]
			return &cp, true
		}
	}
	return nil, false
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
	if arc, ok := FindPromptCraftByID(ctx, d, arcID); ok {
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
	if cam, ok := FindPromptCraftByID(ctx, d, cameraID); ok {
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
		if it, ok := FindPromptCraftByID(ctx, d, cid); ok {
			parts = append(parts, fmt.Sprintf("Craft Reference [%s · %s]: %s", it.Domain, it.Title, it.PromptZH))
		}
	}
	return strings.Join(parts, "\n\n")
}
