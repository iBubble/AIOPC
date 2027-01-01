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

// craftCatalogSnapshot 保存已排序且预建索引的技法只读快照，避免重复全表扫描与反序列化。
type craftCatalogSnapshot struct {
	allSorted []PromptCraftItem
	enabled   []PromptCraftItem
	byID      map[string]PromptCraftItem
	hayLower  []string
	loadedAt  time.Time
}

func buildCraftCatalogSnapshot(items []PromptCraftItem) *craftCatalogSnapshot {
	sorted := append([]PromptCraftItem(nil), items...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Domain != sorted[j].Domain {
			return sorted[i].Domain < sorted[j].Domain
		}
		if sorted[i].SortOrder != sorted[j].SortOrder {
			return sorted[i].SortOrder < sorted[j].SortOrder
		}
		return sorted[i].ID < sorted[j].ID
	})
	enabled := make([]PromptCraftItem, 0, len(sorted))
	byID := make(map[string]PromptCraftItem, len(sorted))
	hayLower := make([]string, len(sorted))
	for i := range sorted {
		if sorted[i].ApplicableModules == nil {
			sorted[i].ApplicableModules = []string{}
		}
		if sorted[i].Tags == nil {
			sorted[i].Tags = []string{}
		}
		if sorted[i].Meta == nil {
			sorted[i].Meta = map[string]any{}
		}
		byID[sorted[i].ID] = sorted[i]
		if sorted[i].Enabled {
			enabled = append(enabled, sorted[i])
		}
		tagsRaw, _ := json.Marshal(sorted[i].Tags)
		hayLower[i] = strings.ToLower(
			sorted[i].Title + " " + sorted[i].Summary + " " +
				sorted[i].Category + " " + sorted[i].SubCategory + " " +
				sorted[i].PromptZH + " " + sorted[i].PromptEN + " " + string(tagsRaw),
		)
	}
	return &craftCatalogSnapshot{
		allSorted: sorted,
		enabled:   enabled,
		byID:      byID,
		hayLower:  hayLower,
		loadedAt:  time.Now(),
	}
}

const (
	craftDBCacheTTL    = 10 * time.Second
	craftDBCacheMaxCap = 64
)

var craftDiskCache = struct {
	sync.RWMutex
	path     string
	mtime    int64
	size     int64
	snapshot *craftCatalogSnapshot
}{}

var craftDBCache = struct {
	sync.RWMutex
	entries map[string]*craftCatalogSnapshot
	order   []string
}{
	entries: make(map[string]*craftCatalogSnapshot, 16),
}

// InvalidatePromptCraftCache 主动清理技法库数据库与磁盘快照缓存。
func InvalidatePromptCraftCache() {
	craftDiskCache.Lock()
	craftDiskCache.path = ""
	craftDiskCache.mtime = 0
	craftDiskCache.size = 0
	craftDiskCache.snapshot = nil
	craftDiskCache.Unlock()

	craftDBCache.Lock()
	craftDBCache.entries = make(map[string]*craftCatalogSnapshot, 16)
	craftDBCache.order = nil
	craftDBCache.Unlock()
}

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

func loadPromptCraftSnapshotFromDisk(d *Deps) *craftCatalogSnapshot {
	p := ResolvePromptCraftCatalogPath(d)
	if p == "" {
		return nil
	}
	st, err := os.Stat(p)
	if err != nil {
		return nil
	}
	mtime := st.ModTime().UnixNano()
	size := st.Size()
	craftDiskCache.RLock()
	if craftDiskCache.path == p && craftDiskCache.mtime == mtime && craftDiskCache.size == size && craftDiskCache.snapshot != nil {
		snap := craftDiskCache.snapshot
		craftDiskCache.RUnlock()
		return snap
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
	}
	snap := buildCraftCatalogSnapshot(doc.Items)
	craftDiskCache.Lock()
	craftDiskCache.path = p
	craftDiskCache.mtime = mtime
	craftDiskCache.size = size
	craftDiskCache.snapshot = snap
	craftDiskCache.Unlock()
	return snap
}

func loadPromptCraftFromDisk(d *Deps) []PromptCraftItem {
	snap := loadPromptCraftSnapshotFromDisk(d)
	if snap == nil {
		return nil
	}
	return append([]PromptCraftItem(nil), snap.allSorted...)
}

func storeCraftDBCache(wsKey string, snap *craftCatalogSnapshot) {
	craftDBCache.Lock()
	defer craftDBCache.Unlock()
	if _, exists := craftDBCache.entries[wsKey]; !exists {
		if len(craftDBCache.order) >= craftDBCacheMaxCap {
			evict := craftDBCache.order[0]
			craftDBCache.order = craftDBCache.order[1:]
			delete(craftDBCache.entries, evict)
		}
		craftDBCache.order = append(craftDBCache.order, wsKey)
	}
	craftDBCache.entries[wsKey] = snap
}

// loadPromptCraftSnapshotForWorkspace 加载带租户/公开可见过滤的只读快照，并发复用内存缓存消除重复全表/文件扫。
func loadPromptCraftSnapshotForWorkspace(ctx context.Context, d *Deps, workspaceID string) *craftCatalogSnapshot {
	ws := strings.TrimSpace(workspaceID)
	if d != nil && d.DB != nil && d.DB.Pool != nil {
		craftDBCache.RLock()
		if cached, ok := craftDBCache.entries[ws]; ok && cached != nil && time.Since(cached.loadedAt) < craftDBCacheTTL {
			craftDBCache.RUnlock()
			return cached
		}
		craftDBCache.RUnlock()

		baseCols := `SELECT id, COALESCE(workspace_id,''), domain, category, sub_category, title, summary,
			       prompt_zh, prompt_en, negative_prompt, applicable_modules, tags, meta, enabled, sort_order, created_at, updated_at
			FROM prompt_craft_items `
		var q string
		var args []any
		if ws == "" {
			q = baseCols + `WHERE (workspace_id IS NULL OR workspace_id='') ORDER BY domain ASC, sort_order ASC, id ASC`
		} else {
			q = baseCols + `WHERE (workspace_id IS NULL OR workspace_id='' OR workspace_id=$1) ORDER BY domain ASC, sort_order ASC, id ASC`
			args = []any{ws}
		}
		rows, err := d.DB.Pool.Query(ctx, q, args...)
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
					it.CreatedAt, it.UpdatedAt = &ca, &ua
					dbItems = append(dbItems, it)
				}
			}
			if len(dbItems) > 0 {
				snap := buildCraftCatalogSnapshot(dbItems)
				storeCraftDBCache(ws, snap)
				return snap
			}
		}
	}
	diskSnap := loadPromptCraftSnapshotFromDisk(d)
	if diskSnap == nil {
		return nil
	}
	hasPrivate := false
	for _, it := range diskSnap.allSorted {
		if strings.TrimSpace(it.WorkspaceID) != "" {
			hasPrivate = true
			break
		}
	}
	if !hasPrivate {
		return diskSnap
	}
	// 磁盘目录含私有租户条目时，按当前工作空间执行严格隔离过滤（仅保留公共或本空间条目）
	filtered := make([]PromptCraftItem, 0, len(diskSnap.allSorted))
	for _, it := range diskSnap.allSorted {
		tws := strings.TrimSpace(it.WorkspaceID)
		if tws == "" || (ws != "" && tws == ws) {
			filtered = append(filtered, it)
		}
	}
	return buildCraftCatalogSnapshot(filtered)
}

// LoadPromptCraftItemsForWorkspace 优先读取符合工作空间租户/公开可见过滤的数据库技法；表空或无库时回退至磁盘缓存。
func LoadPromptCraftItemsForWorkspace(ctx context.Context, d *Deps, workspaceID string, includeDisabled bool) []PromptCraftItem {
	snap := loadPromptCraftSnapshotForWorkspace(ctx, d, workspaceID)
	if snap == nil {
		return nil
	}
	if includeDisabled {
		return append([]PromptCraftItem(nil), snap.allSorted...)
	}
	return append([]PromptCraftItem(nil), snap.enabled...)
}

// LoadPromptCraftItems 读取全局公开可见技法（workspace_id 为空），表空或无库时回退至磁盘只读缓存。
func LoadPromptCraftItems(ctx context.Context, d *Deps, includeDisabled bool) []PromptCraftItem {
	return LoadPromptCraftItemsForWorkspace(ctx, d, "", includeDisabled)
}
