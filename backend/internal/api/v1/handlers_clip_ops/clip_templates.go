package handlers_clip_ops

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/media"
	"github.com/go-chi/chi/v5"
)

var builtinMediaWorkerTemplates = []map[string]any{
	{"id": "glass_star_orbit", "code": "glass_star_orbit", "name": "玻璃星轨口播", "category": "full_motion", "aspect_ratio": "16:9", "base_preset": "glass_star_orbit", "supports_rmbg": true, "description": "开场压头人物前景大字、4 阶段胶囊进度条、3D 椭圆虚线星轨与毛玻璃要点浮卡"},
	{"id": "talking_notes", "code": "talking_notes", "name": "口播笔记", "category": "full_motion", "aspect_ratio": "16:9", "base_preset": "talking_notes", "supports_rmbg": false, "description": "左上角双行主题标、左右交替编号毛玻璃笔记卡与黑底圆角条字幕"},
	{"id": "knowledge_blue_card", "code": "knowledge_blue_card", "name": "知识蓝卡", "category": "short_ops", "aspect_ratio": "9:16", "base_preset": "knowledge_blue_card", "supports_rmbg": false, "description": "清爽靛蓝知识标题卡片、重点关键词高亮与结构化步骤条"},
	{"id": "beauty_fast", "code": "beauty_fast", "name": "美妆快节奏", "category": "full_motion", "aspect_ratio": "16:9", "base_preset": "beauty_fast", "supports_rmbg": true, "description": "快节奏开场压头大字、环绕小窗与右侧毛玻璃勾选清单浮卡"},
	{"id": "minimal_subtitle", "code": "minimal_subtitle", "name": "极简字幕", "category": "basic_pack", "aspect_ratio": "9:16", "base_preset": "minimal_subtitle", "supports_rmbg": false, "description": "干净高对比无干扰双行硬字幕，适配口播与纪实画面"},
	{"id": "cinema_margin", "code": "cinema_margin", "name": "电影留白", "category": "basic_pack", "aspect_ratio": "16:9", "base_preset": "cinema_margin", "supports_rmbg": false, "description": "经典电影感上下遮幅留白与极简居中字幕"},
}

type originalTemplateDef struct {
	ID, Name, Category, Family, Renderer, Pack string
	Scene                                      int
	BasePreset, AspectRatio, Description       string
	AccentHex, SecondaryHex, InkHex, BgHex     string
	SupportsRMBG                               bool
	Aliases                                    []string
}

var originalTemplateDefs = []originalTemplateDef{
	{"glass-orbit-presenter", "玻璃星轨口播", "full_motion", "glass_orbit", "glass-orbit", "glass-orbit-presenter", 0, "glass_star_orbit", "16:9", "人物居中，玻璃卡片绕行，后半段展示重点。", "#FFA3C0", "#FFE0D6", "#FFFFFF", "#161218", true, []string{"glass_orbit_presenter", "glass_star_orbit", "glass-orbit"}},
	{"stage-performance", "纵深舞台", "adu_scene", "adu_scene", "adu-scene", "stage-performance", 0, "talking_notes", "16:9", "阿杜原生场景 · 人物窗口横移，为分项卡片和连线让位。", "#2462EA", "#5B8CFF", "#0A0A0A", "#F7F7F5", false, []string{"stage_performance"}},
	{"editorial-performance", "杂志分屏", "adu_scene", "adu_scene", "adu-scene", "editorial-performance", 0, "talking_notes", "16:9", "阿杜原生场景 · 人物与文字分栏，依次展开内容目录。", "#2462EA", "#5B8CFF", "#0A0A0A", "#F7F7F5", false, []string{"editorial_performance"}},
	{"kinetic-performance", "节拍字效舞台", "adu_scene", "adu_scene", "adu-scene", "kinetic-performance", 0, "beauty_fast", "16:9", "阿杜原生场景 · 标题分拍入场，人物窗口缩为圆形。", "#2462EA", "#5B8CFF", "#0A0A0A", "#F7F7F5", false, []string{"kinetic_performance"}},
	{"paper-balance", "纸面天平", "adu_scene", "adu_scene", "adu-scene", "paper-balance", 0, "knowledge_blue_card", "16:9", "阿杜原生场景 · 用天平的运动对照两个概念。", "#2FD3B4", "#F6E7A6", "#16181A", "#F4F2EC", false, []string{"paper_balance"}},
	{"classic-performance", "原片节奏", "adu_scene", "adu_scene", "adu-scene", "classic-performance", 0, "talking_notes", "16:9", "阿杜原生场景 · 以大字开场，逐层展开内容卡。", "#2462EA", "#5B8CFF", "#0A0A0A", "#F7F7F5", false, []string{"classic_performance"}},
	{"paper-ball-performance", "纸面聚合", "adu_scene", "adu_scene", "adu-scene", "paper-ball-performance", 0, "knowledge_blue_card", "16:9", "阿杜原生场景 · 多张素材卡收拢为网络，最后聚焦主题。", "#232C29", "#D3CDC0", "#17191A", "#F1EFE9", false, []string{"paper_ball_performance"}},
	{"stage-breakdown", "三步拆解舞台", "adu_scene", "adu_scene", "adu-scene", "stage-performance", 2, "knowledge_blue_card", "16:9", "阿杜原生场景 · 三个要点分开演示，再汇入结论卡。", "#2462EA", "#5B8CFF", "#0A0A0A", "#F7F7F5", false, []string{"stage_breakdown"}},
	{"editorial-notebook", "图解手记", "adu_scene", "adu_scene", "adu-scene", "editorial-performance", 2, "talking_notes", "16:9", "阿杜原生场景 · 把口播拆成三栏笔记，收成一页摘要。", "#2462EA", "#5B8CFF", "#0A0A0A", "#F7F7F5", false, []string{"editorial_notebook"}},
	{"paper-calendar", "纸页日历", "adu_scene", "adu_scene", "adu-scene", "paper-ball-performance", 1, "knowledge_blue_card", "16:9", "阿杜原生场景 · 从日历翻页展开话题标签，再汇成一页。", "#232C29", "#D3CDC0", "#17191A", "#F1EFE9", false, []string{"paper_calendar"}},
	{"kinetic-focus", "镜头聚焦", "adu_scene", "adu_scene", "adu-scene", "kinetic-performance", 1, "beauty_fast", "16:9", "阿杜原生场景 · 素材窗口切换到局部聚焦，关键词按节拍出现。", "#2462EA", "#5B8CFF", "#0A0A0A", "#F7F7F5", false, []string{"kinetic_focus"}},
	{"continuous-container", "观点收纳盒", "adu_scene", "adu_scene", "adu-scene", "continuous-performance", 0, "knowledge_blue_card", "16:9", "阿杜原生场景 · 概念卡片连续变形，最后收进同一个内容容器。", "#2462EA", "#5B8CFF", "#0A0A0A", "#F7F7F5", false, []string{"continuous_container"}},
	{"podcast-wave", "播客声波", "infographic", "infographic", "source-scene", "podcast-wave", 0, "glass_star_orbit", "16:9", "Remotion Audiogram · 官方模板适配。原声驱动金色波形，人物与标题分栏。", "#FFBD70", "#70BDFF", "#F0F5F9", "#141D28", false, []string{"podcast_wave"}},
	{"podcast-spectrum", "播客频谱", "infographic", "infographic", "source-scene", "podcast-spectrum", 0, "glass_star_orbit", "16:9", "Remotion Audiogram · 官方模板适配。按声音频段绘制紫色动态频谱，适合访谈和播客。", "#E6A4E7", "#E7A4E6", "#F0F5F9", "#211A2E", false, []string{"podcast_spectrum"}},
	{"presenter-flow", "制作流程图", "infographic", "infographic", "source-scene", "presenter-flow", 0, "knowledge_blue_card", "16:9", "Motion Canvas 缓动 · 自制流程图场景源码。按口播段落提取关键词，连接步骤卡片。", "#5A7111", "#D9E5D5", "#333921", "#F4F2E9", false, []string{"presenter_flow"}},
	{"presenter-numbers", "数字拆解", "infographic", "infographic", "source-scene", "presenter-numbers", 0, "knowledge_blue_card", "16:9", "ManimGL · 自制 CutMap 场景源码。提取口播中的数值逐段展示，无数字时展开讲述要点。", "#BCCB76", "#514747", "#F0F5F9", "#1E2728", false, []string{"presenter_numbers"}},
	{"liquid-prism", "液态玻璃 · 棱镜卡", "liquid_glass", "liquid_glass", "source-scene", "liquid-prism", 0, "glass_star_orbit", "16:9", "iOS 风格自制场景 · Liquid Glass React 原版折射组件。浮动标题卡与人物分栏。", "#38BDF8", "#E0F2FE", "#FFFFFF", "#101828", true, []string{"liquid_prism"}},
	{"liquid-dock", "液态玻璃 · 悬浮胶囊", "liquid_glass", "liquid_glass", "source-scene", "liquid-dock", 0, "minimal_subtitle", "16:9", "iOS 风格自制场景 · Liquid Glass React 原版折射组件。全画幅人物，下方胶囊随口播换字。", "#38BDF8", "#BAE6FD", "#FFFFFF", "#0F172A", false, []string{"liquid_dock"}},
	{"translate-zh", "多语言译中", "translate", "translate_zh", "translate-zh", "translate-zh", 0, "minimal_subtitle", "auto", "自动识别英语、日语、韩语、粤语和普通话，使用本机大模型翻译为简体字幕，保留原声和画幅。", "#38BDF8", "#F8FAFC", "#FFFFFF", "#0A0E16", false, []string{"translate_zh"}},
}

var customToOfficialAlias = map[string]string{
	"glass_star_orbit":       "glass-orbit-presenter",
	"talking_notes":          "editorial-performance",
	"knowledge_blue_card":    "stage-breakdown",
	"beauty_fast":            "kinetic-performance",
	"minimal_subtitle":       "classic-performance",
	"cinema_margin":          "paper-balance",
	"tech_pulse_ring":        "kinetic-focus",
	"finance_data_vision":    "presenter-numbers",
	"neo_chinese_ink":        "paper-calendar",
	"dual_debate_split":      "paper-balance",
	"podcast_wave_card":      "podcast-wave",
	"hero_depth_title":       "glass-orbit-presenter",
	"three_step_capsule":     "stage-breakdown",
	"interview_qa":           "stage-performance",
	"startup_highlight_bar":  "continuous-container",
	"booklist_immersive":     "editorial-notebook",
	"bilingual_caption":      "translate-zh",
	"warm_vlog_diary":        "classic-performance",
	"legal_biz_lower_third":  "editorial-performance",
	"ecommerce_countdown":    "kinetic-performance",
	"vertical_quote_card":    "liquid-prism",
	"vertical_breaking_news": "kinetic-focus",
	"vertical_review_card":   "liquid-dock",
	"vertical_numbered_tips": "stage-breakdown",
}

func hexToRGBA255(hex string) []int {
	s := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(s) != 6 {
		return []int{255, 255, 255, 255}
	}
	r, err1 := strconv.ParseInt(s[0:2], 16, 32)
	g, err2 := strconv.ParseInt(s[2:4], 16, 32)
	b, err3 := strconv.ParseInt(s[4:6], 16, 32)
	if err1 != nil || err2 != nil || err3 != nil {
		return []int{255, 255, 255, 255}
	}
	return []int{int(r), int(g), int(b), 255}
}

func normalizePublicOutputPath(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "/") {
		return s
	}
	if strings.HasPrefix(s, "output/") {
		return "/" + s
	}
	return "/output/" + strings.TrimLeft(s, "/")
}

func buildOriginalTemplateMap(idx int, d originalTemplateDef) map[string]any {
	vURL := fmt.Sprintf("/output/templates/previews_v2/%s@1.0.0-a.mp4", d.ID)
	hURL := fmt.Sprintf("/output/templates/previews_v2/%s@1.0.0-b.mp4", d.ID)
	coverA := fmt.Sprintf("/output/templates/previews_v2/%s@1.0.0-a.jpg", d.ID)
	coverB := fmt.Sprintf("/output/templates/previews_v2/%s@1.0.0-b.jpg", d.ID)
	labels := map[string]string{"a": "口播一 · 竖幅原片", "b": "口播二 · 横幅原片"}
	if d.ID == "translate-zh" {
		labels = map[string]string{"a": "英语口播 · 片段一", "b": "英语口播 · 片段二"}
	}
	bgRGBA := hexToRGBA255(d.BgHex)
	bgRGBA[3] = 204
	palette := map[string]any{
		"accent":        hexToRGBA255(d.AccentHex),
		"secondary":     hexToRGBA255(d.SecondaryHex),
		"text":          hexToRGBA255(d.InkHex),
		"card_bg":       bgRGBA,
		"accent_hex":    d.AccentHex,
		"secondary_hex": d.SecondaryHex,
		"ink_hex":       d.InkHex,
		"bg_hex":        d.BgHex,
	}
	renderSpec := map[string]any{
		"template_id":   d.ID,
		"base_preset":   d.BasePreset,
		"renderer":      d.Renderer,
		"pack":          d.Pack,
		"scene":         d.Scene,
		"layout_mode":   d.ID,
		"supports_rmbg": d.SupportsRMBG,
		"translate_zh":  d.ID == "translate-zh",
		"palette":       palette,
	}
	return map[string]any{
		"id":                     d.ID,
		"code":                   d.ID,
		"name":                   d.Name,
		"category":               d.Category,
		"family":                 d.Family,
		"template_group":         "official",
		"is_official":            true,
		"is_builtin":             true,
		"aspect_ratio":           d.AspectRatio,
		"target_fps":             24,
		"base_preset":            d.BasePreset,
		"supports_rmbg":          d.SupportsRMBG,
		"description":            d.Description,
		"renderer":               d.Renderer,
		"pack":                   d.Pack,
		"scene":                  d.Scene,
		"palette":                palette,
		"render_spec":            renderSpec,
		"aliases":                append([]string(nil), d.Aliases...),
		"preview_vertical_url":   vURL,
		"preview_horizontal_url": hURL,
		"cover_url":              coverA,
		"cover_horizontal_url":   coverB,
		"preview_url":            coverA,
		"preview_image":          coverA,
		"demo_url":               vURL,
		"demo_video":             vURL,
		"preview_labels":         labels,
		"sort_order":             idx + 1,
	}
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

func enrichTemplateMetadata(v map[string]any, officialByID map[string]map[string]any) {
	id := strFromAny(v["id"])
	cat := strFromAny(v["category"])
	bp := strFromAny(v["base_preset"])
	if bp == "" {
		bp = resolveMediaWorkerPreset(id, cat)
		v["base_preset"] = bp
	}
	for _, k := range []string{"preview_image", "preview_url", "demo_video", "demo_url", "cover_url", "preview_vertical_url", "preview_horizontal_url"} {
		if s := strFromAny(v[k]); s != "" {
			v[k] = normalizePublicOutputPath(s)
		}
	}
	if spec, ok := v["render_spec"].(map[string]any); ok {
		if v["palette"] == nil && spec["palette"] != nil {
			v["palette"] = spec["palette"]
		}
	} else if lspec, ok := v["layout_spec"].(map[string]any); ok && len(lspec) > 0 {
		if rs, ok := lspec["render_spec"].(map[string]any); ok {
			v["render_spec"] = rs
			if v["palette"] == nil && rs["palette"] != nil {
				v["palette"] = rs["palette"]
			}
		}
	}
	if v["is_official"] == true {
		return
	}
	v["is_official"] = false
	if strFromAny(v["template_group"]) == "" {
		v["template_group"] = "custom"
	}
	if strFromAny(v["family"]) == "" {
		v["family"] = cat
	}
	mapped := customToOfficialAlias[id]
	if mapped == "" {
		mapped = customToOfficialAlias[bp]
	}
	if mapped == "" {
		mapped = "glass-orbit-presenter"
	}
	ref := officialByID[mapped]
	if strFromAny(v["renderer"]) == "" {
		v["renderer"] = strFromAny(ref["renderer"])
	}
	if strFromAny(v["pack"]) == "" {
		v["pack"] = strFromAny(ref["pack"])
	}
	if v["scene"] == nil {
		v["scene"] = intFromAny(ref["scene"])
	}
	if v["palette"] == nil {
		v["palette"] = ref["palette"]
	}
	if v["render_spec"] == nil {
		v["render_spec"] = map[string]any{
			"template_id": id, "base_preset": bp, "renderer": v["renderer"],
			"pack": v["pack"], "scene": v["scene"], "palette": v["palette"],
		}
	}
	if strFromAny(v["cover_url"]) == "" {
		if p := strFromAny(v["preview_image"]); p != "" {
			v["cover_url"] = p
		} else {
			v["cover_url"] = strFromAny(ref["cover_url"])
		}
	}
	if strFromAny(v["preview_vertical_url"]) == "" {
		if dv := strFromAny(v["demo_video"]); dv != "" {
			v["preview_vertical_url"] = dv
		} else {
			v["preview_vertical_url"] = strFromAny(ref["preview_vertical_url"])
		}
	}
	if strFromAny(v["preview_horizontal_url"]) == "" {
		v["preview_horizontal_url"] = strFromAny(ref["preview_horizontal_url"])
	}
	if v["aliases"] == nil {
		aliases := []string{mapped}
		if code := strFromAny(v["code"]); code != "" && code != id {
			aliases = append(aliases, code)
		}
		v["aliases"] = aliases
	}
}

func loadMergedTalkingTemplates(ctx context.Context, d *common.Deps) []map[string]any {
	byKey := make(map[string]map[string]any)
	officialByID := make(map[string]map[string]any, len(originalTemplateDefs))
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
		if existing["is_official"] == true && source == "media_worker" {
			if r := strFromAny(item["renderer"]); r != "" {
				existing["media_worker_renderer"] = r
			}
			existing["media_worker_synced"] = true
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

	// 1. 原版 19 套口播模板体系（glass-orbit-presenter + 11 阿杜 + 4 信息图 + 2 液态玻璃 + translate-zh）
	for i, def := range originalTemplateDefs {
		m := buildOriginalTemplateMap(i, def)
		officialByID[def.ID] = m
		mergeItem(m, "official_19")
	}
	// 2. 内置 6 套基线模板（保持向后兼容去重）
	for _, tpl := range builtinMediaWorkerTemplates {
		mergeItem(tpl, "media_worker_builtin")
	}
	// 3. 动态拉取 media-worker /internal/v1/templates 实时清单
	var mwClient *media.Client
	if d != nil && d.Media != nil {
		mwClient = d.Media
	} else if d != nil && d.Config != nil && d.Config.MediaWorkerURL != "" {
		mwClient = media.NewClient(d.Config.MediaWorkerURL, d.Config.InternalMediaToken)
	}
	if mwClient != nil {
		if mwList, err := mwClient.FetchTalkingTemplates(ctx); err == nil {
			for _, t := range mwList {
				mergeItem(t, "media_worker")
			}
		}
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
		enrichTemplateMetadata(v, officialByID)
		res = append(res, v)
	}
	sort.Slice(res, func(i, j int) bool {
		offI, _ := res[i]["is_official"].(bool)
		offJ, _ := res[j]["is_official"].(bool)
		if offI != offJ {
			return offI
		}
		if offI && offJ {
			return intFromAny(res[i]["sort_order"]) < intFromAny(res[j]["sort_order"])
		}
		return strFromAny(res[i]["code"]) < strFromAny(res[j]["code"])
	})
	return res
}

// resolveMediaWorkerPreset 将任意扩展或原版模板 ID 映射到兼容的 6 大基础渲染引擎预设之一。
func resolveMediaWorkerPreset(templateID, category string) string {
	tid := strings.TrimSpace(templateID)
	for _, def := range originalTemplateDefs {
		if def.ID == tid || strings.ReplaceAll(def.ID, "-", "_") == tid {
			return def.BasePreset
		}
	}
	switch tid {
	case "glass_star_orbit", "talking_notes", "knowledge_blue_card", "beauty_fast", "minimal_subtitle", "cinema_margin":
		return tid
	}
	switch strings.TrimSpace(category) {
	case "full_motion":
		return "glass_star_orbit"
	case "live_talking", "talking_real", "adu_scene":
		return "talking_notes"
	case "short_ops", "infographic":
		return "knowledge_blue_card"
	case "basic_pack", "translate", "liquid_glass":
		return "minimal_subtitle"
	default:
		return "glass_star_orbit"
	}
}

type resolvedTalkingTemplate struct {
	TemplateID    string
	Name          string
	BasePreset    string
	Renderer      string
	Pack          string
	Scene         int
	Palette       map[string]any
	RenderSpec    map[string]any
	SupportsRMBG  bool
	IsTranslateZH bool
	Raw           map[string]any
}

func findTalkingTemplateByQuery(all []map[string]any, rawQuery string) map[string]any {
	q := strings.TrimSpace(rawQuery)
	if q == "" {
		q = "glass-orbit-presenter"
	}
	lowerQ := strings.ToLower(q)
	normQ := strings.ReplaceAll(lowerQ, "_", "-")
	for _, item := range all {
		id := strings.ToLower(strFromAny(item["id"]))
		code := strings.ToLower(strFromAny(item["code"]))
		name := strings.ToLower(strFromAny(item["name"]))
		if id == lowerQ || code == lowerQ || name == lowerQ || strings.ReplaceAll(id, "_", "-") == normQ {
			return item
		}
	}
	for _, item := range all {
		switch rawAliases := item["aliases"].(type) {
		case []string:
			for _, a := range rawAliases {
				if strings.ToLower(strings.TrimSpace(a)) == lowerQ {
					return item
				}
			}
		case []any:
			for _, a := range rawAliases {
				if strings.ToLower(strFromAny(a)) == lowerQ {
					return item
				}
			}
		}
	}
	if mapped := customToOfficialAlias[lowerQ]; mapped != "" {
		for _, item := range all {
			if strFromAny(item["id"]) == mapped {
				return item
			}
		}
	}
	return nil
}

func resolveTalkingTemplateSpec(ctx context.Context, d *common.Deps, rawID string) resolvedTalkingTemplate {
	all := loadMergedTalkingTemplates(ctx, d)
	tpl := findTalkingTemplateByQuery(all, rawID)
	if tpl == nil && len(all) > 0 {
		tpl = all[0]
	}
	id := strFromAny(tpl["id"])
	if id == "" {
		id = "glass-orbit-presenter"
	}
	palette, _ := tpl["palette"].(map[string]any)
	spec, _ := tpl["render_spec"].(map[string]any)
	supportsRMBG, _ := tpl["supports_rmbg"].(bool)
	renderer := strFromAny(tpl["renderer"])
	return resolvedTalkingTemplate{
		TemplateID:    id,
		Name:          strFromAny(tpl["name"]),
		BasePreset:    resolveMediaWorkerPreset(strFromAny(tpl["base_preset"]), strFromAny(tpl["category"])),
		Renderer:      renderer,
		Pack:          strFromAny(tpl["pack"]),
		Scene:         intFromAny(tpl["scene"]),
		Palette:       palette,
		RenderSpec:    spec,
		SupportsRMBG:  supportsRMBG,
		IsTranslateZH: id == "translate-zh" || renderer == "translate-zh",
		Raw:           tpl,
	}
}

func handleListClipTemplates(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cat := strings.TrimSpace(r.URL.Query().Get("category"))
		group := strings.TrimSpace(r.URL.Query().Get("group"))
		family := strings.TrimSpace(r.URL.Query().Get("family"))
		ratio := strings.TrimSpace(r.URL.Query().Get("aspect_ratio"))
		q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))

		all := loadMergedTalkingTemplates(r.Context(), d)
		filtered := make([]map[string]any, 0, len(all))
		catCounts := map[string]int{}
		groupCounts := map[string]int{}
		for _, item := range all {
			c := strFromAny(item["category"])
			g := strFromAny(item["template_group"])
			catCounts[c]++
			groupCounts[g]++
			if cat != "" && c != cat {
				continue
			}
			if group != "" && g != group {
				continue
			}
			if family != "" && strFromAny(item["family"]) != family {
				continue
			}
			if ratio != "" && strFromAny(item["aspect_ratio"]) != ratio {
				continue
			}
			if q != "" {
				hay := strings.ToLower(strFromAny(item["name"]) + " " + strFromAny(item["description"]) + " " + strFromAny(item["code"]) + " " + strFromAny(item["id"]))
				if !strings.Contains(hay, q) {
					continue
				}
			}
			filtered = append(filtered, item)
		}
		common.OK(w, map[string]any{
			"items":           filtered,
			"total":           len(filtered),
			"official_count":  groupCounts["official"],
			"custom_count":    groupCounts["custom"],
			"category_counts": catCounts,
			"group_counts":    groupCounts,
			"aliases":         customToOfficialAlias,
		})
	}
}

// HandleGetClipTemplate 查询单套口播模板（支持真实 ID、别名、code 或中文名）。
func HandleGetClipTemplate(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rawID := strings.TrimSpace(chi.URLParam(r, "id"))
		all := loadMergedTalkingTemplates(r.Context(), d)
		tpl := findTalkingTemplateByQuery(all, rawID)
		if tpl == nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "口播动效模板不存在")
			return
		}
		common.OK(w, tpl)
	}
}

// HandlePreviewClipTemplate 返回指定口播模板的双画幅样片地址与封面信息（支持 ?variant=a|b / ?orientation=vertical|horizontal / ?redirect=1）。
func HandlePreviewClipTemplate(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rawID := strings.TrimSpace(chi.URLParam(r, "id"))
		all := loadMergedTalkingTemplates(r.Context(), d)
		tpl := findTalkingTemplateByQuery(all, rawID)
		if tpl == nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "口播动效模板不存在")
			return
		}
		variant := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("variant")))
		orient := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("orientation")))
		isHorizontal := variant == "b" || orient == "horizontal" || orient == "16:9"
		selectedVideo := strFromAny(tpl["preview_vertical_url"])
		selectedCover := strFromAny(tpl["cover_url"])
		if isHorizontal {
			if hv := strFromAny(tpl["preview_horizontal_url"]); hv != "" {
				selectedVideo = hv
			}
			if hc := strFromAny(tpl["cover_horizontal_url"]); hc != "" {
				selectedCover = hc
			}
		}
		if r.URL.Query().Get("redirect") == "1" && selectedVideo != "" {
			http.Redirect(w, r, selectedVideo, http.StatusFound)
			return
		}
		common.OK(w, map[string]any{
			"id":                     tpl["id"],
			"name":                   tpl["name"],
			"variant":                map[bool]string{true: "b", false: "a"}[isHorizontal],
			"preview_vertical_url":   tpl["preview_vertical_url"],
			"preview_horizontal_url": tpl["preview_horizontal_url"],
			"cover_url":              tpl["cover_url"],
			"selected_video_url":     selectedVideo,
			"selected_cover_url":     selectedCover,
			"preview_labels":         tpl["preview_labels"],
			"template":               tpl,
		})
	}
}
