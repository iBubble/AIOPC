package handlers_clip_ops

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
)

var builtinMediaWorkerTemplates = []map[string]any{
	{"id": "glass_star_orbit", "code": "glass_star_orbit", "name": "玻璃星轨口播", "category": "full_motion", "aspect_ratio": "16:9", "base_preset": "glass_star_orbit", "supports_rmbg": true, "description": "开场压头人物前景大字、4 阶段胶囊进度条、3D 椭圆虚线星轨与毛玻璃要点浮卡"},
	{"id": "talking_notes", "code": "talking_notes", "name": "口播笔记", "category": "full_motion", "aspect_ratio": "16:9", "base_preset": "talking_notes", "supports_rmbg": false, "description": "左上角双行主题标、左右交替编号毛玻璃笔记卡与黑底圆角条字幕"},
	{"id": "knowledge_blue_card", "code": "knowledge_blue_card", "name": "知识蓝卡", "category": "short_ops", "aspect_ratio": "9:16", "base_preset": "knowledge_blue_card", "supports_rmbg": false, "description": "清爽靛蓝知识标题卡片、重点关键词高亮与结构化步骤条"},
	{"id": "beauty_fast", "code": "beauty_fast", "name": "美妆快节奏", "category": "full_motion", "aspect_ratio": "16:9", "base_preset": "beauty_fast", "supports_rmbg": true, "description": "快节奏开场压头大字、环绕小窗与右侧毛玻璃勾选清单浮卡"},
	{"id": "minimal_subtitle", "code": "minimal_subtitle", "name": "极简字幕", "category": "basic_pack", "aspect_ratio": "9:16", "base_preset": "minimal_subtitle", "supports_rmbg": false, "description": "干净高对比无干扰双行硬字幕，适配口播与纪实画面"},
	{"id": "cinema_margin", "code": "cinema_margin", "name": "电影留白", "category": "basic_pack", "aspect_ratio": "16:9", "base_preset": "cinema_margin", "supports_rmbg": false, "description": "经典电影感上下遮幅留白与极简居中字幕"},
}

func canonicalTemplateKey(item map[string]any) string {
	id := strFromAny(item["id"])
	code := strFromAny(item["code"])
	if id != "" && !strings.HasPrefix(id, "tpl_") {
		return id
	}
	if code != "" && !strings.HasPrefix(strings.ToUpper(code), "TPL-") {
		return code
	}
	if id != "" {
		return id
	}
	return code
}

func loadMergedTalkingTemplates(ctx context.Context, d *common.Deps) []map[string]any {
	byKey := make(map[string]map[string]any)
	mergeItem := func(item map[string]any, source string) {
		key := canonicalTemplateKey(item)
		if key == "" {
			return
		}
		existing, ok := byKey[key]
		if !ok {
			cp := make(map[string]any, len(item)+2)
			for k, v := range item {
				cp[k] = v
			}
			cp["id"] = key
			if strFromAny(cp["code"]) == "" {
				cp["code"] = key
			}
			cp["source"] = source
			byKey[key] = cp
			return
		}
		for k, v := range item {
			if v == nil || k == "id" {
				continue
			}
			if s, isStr := v.(string); isStr && strings.TrimSpace(s) == "" {
				continue
			}
			existing[k] = v
		}
		existing["id"] = key
		existing["source"] = source
	}

	// 1. 内置 6 套基线模板（先写入，后续被更丰富配置覆写增强）
	for _, tpl := range builtinMediaWorkerTemplates {
		mergeItem(tpl, "media_worker_builtin")
	}

	// 2. 动态拉取 media-worker /internal/v1/templates 实时清单（短超时不阻塞）
	if d != nil && d.Config != nil && d.Config.MediaWorkerURL != "" {
		reqCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		if req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, d.Config.MediaWorkerURL+"/internal/v1/templates", nil); err == nil {
			req.Header.Set("X-Internal-Token", d.Config.InternalMediaToken)
			if resp, err := (&http.Client{Timeout: 2 * time.Second}).Do(req); err == nil {
				var mwResp struct {
					Templates []map[string]any `json:"templates"`
				}
				if json.NewDecoder(resp.Body).Decode(&mwResp) == nil {
					for _, t := range mwResp.Templates {
						mergeItem(t, "media_worker")
					}
				}
				_ = resp.Body.Close()
			}
		}
		cancel()
	}

	// 3. 数据库 talking_templates 表
	if d != nil && d.DB != nil && d.DB.Pool != nil {
		rows, err := d.DB.Pool.Query(ctx, `
			SELECT id, code, name, category, aspect_ratio, target_fps, preview_url, description, layout_spec, is_builtin
			FROM talking_templates ORDER BY created_at ASC
		`)
		if err == nil {
			for rows.Next() {
				var id, code, name, cat, ratio, prev, desc string
				var fps int
				var specRaw []byte
				var builtin bool
				if rows.Scan(&id, &code, &name, &cat, &ratio, &fps, &prev, &desc, &specRaw, &builtin) == nil {
					mergeItem(map[string]any{
						"id": id, "code": code, "name": name, "category": cat,
						"aspect_ratio": ratio, "target_fps": fps, "preview_url": prev,
						"description": desc, "layout_spec": unmarshalJSONOr(specRaw, map[string]any{}),
						"is_builtin": builtin,
					}, "database")
				}
			}
			rows.Close()
		}
	}

	// 4. 动态读取 assets/templates/talking_templates.json（由 template-forge 产出的 >=24 套模板）
	jsonPath := resolveAssetFilePath(d, "templates", "talking_templates.json")
	if raw, err := os.ReadFile(jsonPath); err == nil {
		var list []map[string]any
		if json.Unmarshal(raw, &list) != nil {
			var wrap struct {
				Templates []map[string]any `json:"templates"`
				Items     []map[string]any `json:"items"`
			}
			if json.Unmarshal(raw, &wrap) == nil {
				if len(wrap.Templates) > 0 {
					list = wrap.Templates
				} else {
					list = wrap.Items
				}
			}
		}
		for _, item := range list {
			mergeItem(item, "catalog_json")
		}
	}

	res := make([]map[string]any, 0, len(byKey))
	for _, v := range byKey {
		if strFromAny(v["base_preset"]) == "" {
			v["base_preset"] = resolveMediaWorkerPreset(strFromAny(v["id"]), strFromAny(v["category"]))
		}
		res = append(res, v)
	}
	sort.Slice(res, func(i, j int) bool {
		return strFromAny(res[i]["code"]) < strFromAny(res[j]["code"])
	})
	return res
}

// resolveMediaWorkerPreset 将任意扩展模板 ID 映射到 media-worker 支持的 6 大底层渲染引擎预设之一。
func resolveMediaWorkerPreset(templateID, category string) string {
	switch strings.TrimSpace(templateID) {
	case "glass_star_orbit", "talking_notes", "knowledge_blue_card", "beauty_fast", "minimal_subtitle", "cinema_margin":
		return strings.TrimSpace(templateID)
	}
	switch strings.TrimSpace(category) {
	case "full_motion":
		return "glass_star_orbit"
	case "live_talking", "talking_real":
		return "talking_notes"
	case "short_ops":
		return "knowledge_blue_card"
	case "basic_pack":
		return "minimal_subtitle"
	default:
		return "glass_star_orbit"
	}
}

func handleListClipTemplates(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cat := strings.TrimSpace(r.URL.Query().Get("category"))
		ratio := strings.TrimSpace(r.URL.Query().Get("aspect_ratio"))
		q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))

		all := loadMergedTalkingTemplates(r.Context(), d)
		filtered := make([]map[string]any, 0, len(all))
		catCounts := map[string]int{}
		for _, item := range all {
			c := strFromAny(item["category"])
			catCounts[c]++
			if cat != "" && c != cat {
				continue
			}
			if ratio != "" && strFromAny(item["aspect_ratio"]) != ratio {
				continue
			}
			if q != "" {
				hay := strings.ToLower(strFromAny(item["name"]) + " " + strFromAny(item["description"]) + " " + strFromAny(item["code"]))
				if !strings.Contains(hay, q) {
					continue
				}
			}
			filtered = append(filtered, item)
		}
		common.OK(w, map[string]any{
			"items":           filtered,
			"total":           len(filtered),
			"category_counts": catCounts,
		})
	}
}
