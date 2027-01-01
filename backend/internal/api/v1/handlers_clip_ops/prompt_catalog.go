package handlers_clip_ops

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strings"

	"github.com/ai-opc/opc-server/internal/api/common"
)

// loadPromptCatalogItems 动态加载 assets/catalog/prompt_library.json 并合并数据库 prompt_templates。
func loadPromptCatalogItems(ctx context.Context, d *common.Deps, workspaceID string) []map[string]any {
	byID := make(map[string]map[string]any)
	addItem := func(item map[string]any, fallbackMod string) {
		id := strFromAny(item["id"])
		if id == "" {
			id = newID("prm")
		}
		cp := make(map[string]any, len(item)+2)
		for k, v := range item {
			cp[k] = v
		}
		cp["id"] = id
		if strFromAny(cp["modality"]) == "" && fallbackMod != "" {
			cp["modality"] = fallbackMod
		}
		if strFromAny(cp["category"]) == "" && strFromAny(cp["sub_category"]) != "" {
			cp["category"] = strFromAny(cp["sub_category"])
		}
		// 对 music 模态卡片透传 style / lyrics / duration_preset，并确保 prompt_zh 与 prompt_en 绝不为空串
		if meta, ok := cp["meta"].(map[string]any); ok {
			if strFromAny(cp["style"]) == "" && strFromAny(meta["style"]) != "" {
				cp["style"] = strFromAny(meta["style"])
			}
			if strFromAny(cp["lyrics"]) == "" && strFromAny(meta["lyrics"]) != "" {
				cp["lyrics"] = strFromAny(meta["lyrics"])
			}
			if cp["duration_preset"] == nil && meta["duration_preset"] != nil {
				cp["duration_preset"] = meta["duration_preset"]
			}
		}
		style := strFromAny(cp["style"])
		lyrics := strFromAny(cp["lyrics"])
		if strings.EqualFold(strFromAny(cp["modality"]), "music") || style != "" || lyrics != "" {
			if strFromAny(cp["prompt_en"]) == "" && style != "" {
				cp["prompt_en"] = style
			}
			if strFromAny(cp["prompt_zh"]) == "" {
				switch {
				case style != "" && lyrics != "":
					cp["prompt_zh"] = "曲风：" + style + "\n\n" + lyrics
				case lyrics != "":
					cp["prompt_zh"] = lyrics
				case style != "":
					cp["prompt_zh"] = style
				}
			}
		}
		byID[id] = cp
	}

	// 1. 加载磁盘资产库 assets/catalog/prompt_library.json（mtime 读写锁缓存，避免重复全量反序列化）
	type cachedPromptSeed struct {
		Modality string
		Data     map[string]any
	}
	jsonPath := resolveAssetFilePath(d, "catalog", "prompt_library.json")
	if seeds, ok := loadCachedCatalog(jsonPath, func(raw []byte) ([]cachedPromptSeed, bool) {
		var rootObj struct {
			Categories map[string][]map[string]any `json:"categories"`
			Prompts    []map[string]any            `json:"prompts"`
			Items      []map[string]any            `json:"items"`
		}
		var out []cachedPromptSeed
		if json.Unmarshal(raw, &rootObj) == nil && (len(rootObj.Categories) > 0 || len(rootObj.Prompts) > 0 || len(rootObj.Items) > 0) {
			for mod, arr := range rootObj.Categories {
				for _, item := range arr {
					out = append(out, cachedPromptSeed{Modality: mod, Data: item})
				}
			}
			for _, item := range rootObj.Prompts {
				out = append(out, cachedPromptSeed{Data: item})
			}
			for _, item := range rootObj.Items {
				out = append(out, cachedPromptSeed{Data: item})
			}
			return out, true
		}
		var arr []map[string]any
		if json.Unmarshal(raw, &arr) == nil {
			for _, item := range arr {
				out = append(out, cachedPromptSeed{Data: item})
			}
			return out, true
		}
		return nil, false
	}); ok {
		for _, s := range seeds {
			addItem(s.Data, s.Modality)
		}
	}

	// 2. 合并数据库 prompt_templates 表中该工作空间私有或公共种子条目
	if d != nil && d.DB != nil && d.DB.Pool != nil {
		rows, err := d.DB.Pool.Query(ctx, `
			SELECT id, modality, title, category, prompt_zh, prompt_en, negative_prompt, recommended_lora, tags, meta
			FROM prompt_templates WHERE workspace_id IS NULL OR workspace_id=$1
		`, workspaceID)
		if err == nil {
			for rows.Next() {
				var id, mod, title, cat, pzh, pen, neg, lora string
				var tagsRaw, metaRaw []byte
				if rows.Scan(&id, &mod, &title, &cat, &pzh, &pen, &neg, &lora, &tagsRaw, &metaRaw) == nil {
					if _, exists := byID[id]; !exists {
						addItem(map[string]any{
							"id": id, "modality": mod, "title": title, "category": cat, "sub_category": cat,
							"prompt_zh": pzh, "prompt_en": pen, "negative_prompt": neg,
							"recommended_lora": lora, "tags": unmarshalJSONOr(tagsRaw, []string{}),
							"meta": unmarshalJSONOr(metaRaw, map[string]any{}),
						}, mod)
					}
				}
			}
			rows.Close()
		}
	}

	res := make([]map[string]any, 0, len(byID))
	for _, v := range byID {
		res = append(res, v)
	}
	sort.Slice(res, func(i, j int) bool {
		return strFromAny(res[i]["id"]) < strFromAny(res[j]["id"])
	})
	return res
}

func handleListMasterPrompts(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		wsID := ""
		if claims, ok := requireClaims(w, r); ok {
			wsID = claims.WorkspaceID
		} else {
			return
		}
		modality := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("modality")))
		category := strings.TrimSpace(r.URL.Query().Get("category"))
		if category == "" {
			category = strings.TrimSpace(r.URL.Query().Get("sub_category"))
		}
		q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
		page, size := common.ParsePagination(r)

		all := loadPromptCatalogItems(r.Context(), d, wsID)
		modCounts := map[string]int{}
		catsByMod := map[string]map[string]int{}
		filtered := make([]map[string]any, 0, len(all))
		for _, item := range all {
			m := strings.ToLower(strFromAny(item["modality"]))
			modCounts[m]++
			c := strFromAny(item["sub_category"])
			if c == "" {
				c = strFromAny(item["category"])
			}
			if c != "" {
				if catsByMod[m] == nil {
					catsByMod[m] = map[string]int{}
				}
				catsByMod[m][c]++
			}
			if modality != "" && m != modality {
				continue
			}
			if category != "" && c != category && strFromAny(item["category"]) != category {
				continue
			}
			if q != "" {
				tagsRaw, _ := json.Marshal(item["tags"])
				hay := strings.ToLower(
					strFromAny(item["title"]) + " " +
						strFromAny(item["prompt_zh"]) + " " +
						strFromAny(item["prompt_en"]) + " " +
						strFromAny(item["style"]) + " " +
						strFromAny(item["lyrics"]) + " " +
						c + " " + string(tagsRaw),
				)
				if !strings.Contains(hay, q) {
					continue
				}
			}
			filtered = append(filtered, item)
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
		common.OK(w, map[string]any{
			"items":                  filtered[start:end],
			"total":                  total,
			"page":                   page,
			"page_size":              size,
			"modality_counts":        modCounts,
			"categories_by_modality": catsByMod,
		})
	}
}
