package common

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// PromptCraftItem 表示一条结构化的表演、运镜、风格、FACS规则或新媒体技能资产。
type PromptCraftItem struct {
	ID                string         `json:"id"`
	WorkspaceID       string         `json:"workspace_id,omitempty"`
	Domain            string         `json:"domain"`
	Category          string         `json:"category"`
	SubCategory       string         `json:"sub_category"`
	Title             string         `json:"title"`
	Summary           string         `json:"summary"`
	PromptZH          string         `json:"prompt_zh"`
	PromptEN          string         `json:"prompt_en"`
	NegativePrompt    string         `json:"negative_prompt"`
	ApplicableModules []string       `json:"applicable_modules"`
	Tags              []string       `json:"tags"`
	Meta              map[string]any `json:"meta"`
	Enabled           bool           `json:"enabled"`
	SortOrder         int            `json:"sort_order"`
	CreatedAt         *time.Time     `json:"created_at,omitempty"`
	UpdatedAt         *time.Time     `json:"updated_at,omitempty"`
}

// PromptCraftDomainInfo 描述技能域元数据。
type PromptCraftDomainInfo struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Desc  string `json:"desc"`
}

// ValidPromptCraftDomains 定义平台支持的 7 大技法域。
var ValidPromptCraftDomains = map[string]PromptCraftDomainInfo{
	"emotion_arc":      {ID: "emotion_arc", Label: "动态情绪弧线", Desc: "32 组逐秒微表情变化时间轴与编辑表演洞察"},
	"expression":       {ID: "expression", Label: "喜怒哀乐表情词典", Desc: "101 条中英对照微表情精准控词与肌肉描述"},
	"action_closeup":   {ID: "action_closeup", Label: "动作特写与双人互动", Desc: "12 组高张力场景动作特写及手部/姿态原子库"},
	"camera_movement":  {ID: "camera_movement", Label: "电影运镜与漫剧镜头", Desc: "经典推拉摇移、特效组合运镜及漫剧50条镜头模板"},
	"cinema_style":     {ID: "cinema_style", Label: "影视风格与分镜构图", Desc: "300 电影级影调质感、光影及分镜构图画面词"},
	"performance_rule": {ID: "performance_rule", Label: "FACS 肌肉与表演铁律", Desc: "FACS 面部动作编码、情绪驱动镜头与防穿帮负面约束"},
	"new_media_skill":  {ID: "new_media_skill", Label: "新媒体与短剧智能体技能", Desc: "爆款脚本、去 AI 味、违禁词审查与 Seedance 工作流"},
}

var craftDiskCache = struct {
	sync.RWMutex
	path  string
	mtime int64
	items []PromptCraftItem
}{}

// ResolvePromptCraftCatalogPath 查找磁盘上的 assets/catalog/prompt_craft_library.json。
func ResolvePromptCraftCatalogPath(d *Deps) string {
	candidates := make([]string, 0, 8)
	if d != nil && d.Config != nil && strings.TrimSpace(d.Config.AssetsDir) != "" {
		candidates = append(candidates, filepath.Join(d.Config.AssetsDir, "catalog", "prompt_craft_library.json"))
	}
	candidates = append(candidates,
		filepath.Join("assets", "catalog", "prompt_craft_library.json"),
		filepath.Join("..", "assets", "catalog", "prompt_craft_library.json"),
		filepath.Join("..", "..", "..", "assets", "catalog", "prompt_craft_library.json"),
		filepath.Join("..", "..", "..", "..", "assets", "catalog", "prompt_craft_library.json"),
		filepath.Join("..", "..", "..", "..", "..", "assets", "catalog", "prompt_craft_library.json"),
	)
	for _, p := range candidates {
		clean := filepath.Clean(p)
		if st, err := os.Stat(clean); err == nil && !st.IsDir() {
			return clean
		}
	}
	return ""
}

func loadPromptCraftFromDisk(d *Deps) []PromptCraftItem {
	p := ResolvePromptCraftCatalogPath(d)
	if p == "" {
		return nil
	}
	st, err := os.Stat(p)
	if err != nil {
		return nil
	}
	mtime := st.ModTime().UnixNano()
	craftDiskCache.RLock()
	if craftDiskCache.path == p && craftDiskCache.mtime == mtime && len(craftDiskCache.items) > 0 {
		out := append([]PromptCraftItem(nil), craftDiskCache.items...)
		craftDiskCache.RUnlock()
		return out
	}
	craftDiskCache.RUnlock()

	raw, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	var doc struct {
		Items []PromptCraftItem `json:"items"`
	}
	if json.Unmarshal(raw, &doc) != nil || len(doc.Items) == 0 {
		return nil
	}
	for i := range doc.Items {
		doc.Items[i].Enabled = true
		if doc.Items[i].ApplicableModules == nil {
			doc.Items[i].ApplicableModules = []string{}
		}
		if doc.Items[i].Tags == nil {
			doc.Items[i].Tags = []string{}
		}
		if doc.Items[i].Meta == nil {
			doc.Items[i].Meta = map[string]any{}
		}
	}
	craftDiskCache.Lock()
	craftDiskCache.path = p
	craftDiskCache.mtime = mtime
	craftDiskCache.items = doc.Items
	craftDiskCache.Unlock()
	return append([]PromptCraftItem(nil), doc.Items...)
}

// LoadPromptCraftItems 优先读取数据库 prompt_craft_items；表空或无库时回退至磁盘只读缓存。
func LoadPromptCraftItems(ctx context.Context, d *Deps, includeDisabled bool) []PromptCraftItem {
	if d != nil && d.DB != nil && d.DB.Pool != nil {
		rows, err := d.DB.Pool.Query(ctx, `
			SELECT id, COALESCE(workspace_id,''), domain, category, sub_category, title, summary,
			       prompt_zh, prompt_en, negative_prompt, applicable_modules, tags, meta, enabled, sort_order, created_at, updated_at
			FROM prompt_craft_items
			ORDER BY domain ASC, sort_order ASC, id ASC
		`)
		if err == nil {
			defer rows.Close()
			dbItems := make([]PromptCraftItem, 0, 256)
			for rows.Next() {
				var it PromptCraftItem
				var modsRaw, tagsRaw, metaRaw []byte
				var ca, ua time.Time
				if rows.Scan(&it.ID, &it.WorkspaceID, &it.Domain, &it.Category, &it.SubCategory, &it.Title, &it.Summary,
					&it.PromptZH, &it.PromptEN, &it.NegativePrompt, &modsRaw, &tagsRaw, &metaRaw, &it.Enabled, &it.SortOrder, &ca, &ua) == nil {
					_ = json.Unmarshal(modsRaw, &it.ApplicableModules)
					_ = json.Unmarshal(tagsRaw, &it.Tags)
					_ = json.Unmarshal(metaRaw, &it.Meta)
					if it.ApplicableModules == nil {
						it.ApplicableModules = []string{}
					}
					if it.Tags == nil {
						it.Tags = []string{}
					}
					if it.Meta == nil {
						it.Meta = map[string]any{}
					}
					it.CreatedAt, it.UpdatedAt = &ca, &ua
					if includeDisabled || it.Enabled {
						dbItems = append(dbItems, it)
					}
				}
			}
			if len(dbItems) > 0 {
				return dbItems
			}
		}
	}
	disk := loadPromptCraftFromDisk(d)
	sort.Slice(disk, func(i, j int) bool {
		if disk[i].Domain != disk[j].Domain {
			return disk[i].Domain < disk[j].Domain
		}
		if disk[i].SortOrder != disk[j].SortOrder {
			return disk[i].SortOrder < disk[j].SortOrder
		}
		return disk[i].ID < disk[j].ID
	})
	return disk
}
