package handlers_visual

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/go-chi/chi/v5"
)

type directorScriptsCatalogFile struct {
	SchemaVersion     string           `json:"schema_version"`
	LocalDirectorNote string           `json:"local_director_note"`
	Summary           map[string]any   `json:"summary"`
	Scripts           []map[string]any `json:"scripts"`
}

type directorAdProfile struct {
	ID             string   `json:"id"`
	Title          string   `json:"title"`
	Category       string   `json:"category"`
	Summary        string   `json:"summary"`
	BeatStrategy   string   `json:"beatStrategy"`
	ShotLanguage   string   `json:"shotLanguage"`
	CameraLanguage string   `json:"cameraLanguage"`
	SoundEdit      string   `json:"soundEdit"`
	ClaimPolicy    string   `json:"claimPolicy"`
	SourceIDs      []string `json:"sourceIds"`
	LegacyIDs      []string `json:"legacyIds,omitempty"`
}

type directorProdTemplate struct {
	ID                       string         `json:"id"`
	Title                    string         `json:"title"`
	Category                 string         `json:"category"`
	DefaultCreativeProfileID string         `json:"defaultCreativeProfileId,omitempty"`
	Purpose                  string         `json:"purpose"`
	Summary                  string         `json:"summary"`
	Tags                     []string       `json:"tags"`
	DefaultSpec              map[string]any `json:"defaultSpec"`
	DirectingStrategy        string         `json:"directingStrategy"`
	RequiredInputs           []string       `json:"requiredInputs"`
	MasterPrompt             string         `json:"masterPrompt"`
	QualityChecks            []string       `json:"qualityChecks"`
}

type directorLibraryV2File struct {
	Schema             string                 `json:"schema"`
	UpdatedAt          string                 `json:"updatedAt"`
	Title              string                 `json:"title"`
	Counts             map[string]int         `json:"counts"`
	Principles         []string               `json:"principles"`
	AdProfiles         []directorAdProfile    `json:"adProfiles"`
	Templates          []directorProdTemplate `json:"templates"`
	Works              []map[string]any       `json:"works"`
	ReferenceTemplates []map[string]any       `json:"referenceTemplates"`
	ResearchSources    []map[string]any       `json:"researchSources"`
}

var builtinPrinciples5 = []string{
	"先确定观众要理解或感受到的变化，再决定摄影机。",
	"先建立来源台账、资产圣经和关键帧，再编写逐段模型提示词。",
	"每个生成段使用一个精确时长；生成时长与最终剪辑时长分别记录。",
	"连续镜头必须交接人物、服装、道具、轴线、光向、环境和声音状态。",
	"公开案例只提炼通用方法；受限资产、提示词、参数、种子和工作流不进入生成包。",
}

var directorProdTemplateAliases = map[string]string{
	"brand_manifesto_30s":   "enterprise-brand-film",
	"ecom_hero_15s":         "minimal-product-ad",
	"hook_punch_8s":         "global-feature-product-film",
	"twist_drama_20s":       "thai-emotional-ad",
	"tech_launch_30s":       "global-feature-product-film",
	"ip_talking_20s":        "narrative-short",
	"guofeng_aesthetic_20s": "stylized-3d-short",
	"micro_film_60s":        "narrative-short",
}

var directorAdProfileExtraAliases = map[string]string{
	"pain_reversal":    "thai-comic-contrast",
	"visual_spectacle": "product-visible-proof",
	"social_proof":     "brand-human-mechanism",
	"emotional_arc":    "thai-emotional-turn",
}

// 15 套原厂时长分类模板兜底（8s/10s/15s/20s/30s 各 3 套，与说明书 P56 对齐）
var builtinDurationTemplates15 = []map[string]any{
	{"id": "tpl_08s_coffee", "bucket_sec": 8, "segments": 1, "segment_sec": 8, "category": "单品特写", "title": "手冲咖啡｜第一滴萃取", "aspect_ratio": "9:16", "h3_mode": "t2va", "summary": "8秒单镜头，聚焦细流注水、蒸汽升腾与咖啡液滴落玻璃壶。"},
	{"id": "tpl_08s_sneaker", "bucket_sec": 8, "segments": 1, "segment_sec": 8, "category": "潮品展示", "title": "跑鞋落地｜缓震回弹", "aspect_ratio": "9:16", "h3_mode": "fl2va", "summary": "8秒高速慢动作落地瞬间与霓虹街景起跑推进。"},
	{"id": "tpl_08s_tea", "bucket_sec": 8, "segments": 1, "segment_sec": 8, "category": "东方美学", "title": "青瓷茶盏｜茶汤入杯", "aspect_ratio": "16:9", "h3_mode": "t2va", "summary": "8秒静谧窗光下茶汤倾注青瓷，茶雾袅袅。"},
	{"id": "tpl_10s_perfume", "bucket_sec": 10, "segments": 1, "segment_sec": 10, "category": "香氛广告", "title": "晨露香水｜微雾散射", "aspect_ratio": "9:16", "h3_mode": "fl2va", "summary": "10秒微距水雾喷洒穿透晨光，瓶身稳态英雄帧定格 2 秒。"},
	{"id": "tpl_10s_watch", "bucket_sec": 10, "segments": 1, "segment_sec": 10, "category": "工业精工", "title": "机械表盘｜秒针跃动", "aspect_ratio": "16:9", "h3_mode": "t2va", "summary": "10秒蓝宝石镜面金属拉丝扫光与机械摆轮特写。"},
	{"id": "tpl_10s_desk", "bucket_sec": 10, "segments": 1, "segment_sec": 10, "category": "效率空间", "title": "桌面开机｜一盏灵感灯", "aspect_ratio": "16:9", "h3_mode": "t2va", "summary": "10秒夜晚书桌台灯渐亮与显示器工作台唤醒。"},
	{"id": "tpl_15s_candle", "bucket_sec": 15, "segments": 1, "segment_sec": 15, "local_split_note": "本地导演台单段<=10s，建议拆为 5s+10s", "category": "家居氛围", "title": "白瓷香氛｜点燃夜色", "aspect_ratio": "16:9", "h3_mode": "fl2va", "summary": "15秒开盖、火柴点燃与房间暖光渐次扩散。"},
	{"id": "tpl_15s_bakery", "bucket_sec": 15, "segments": 1, "segment_sec": 15, "local_split_note": "本地导演台单段<=10s，建议拆为 5s+10s", "category": "美食探店", "title": "可颂出炉｜酥皮撕裂声", "aspect_ratio": "9:16", "h3_mode": "t2va", "summary": "15秒烤箱开启、热气涌出与金黄酥皮掰开特写。"},
	{"id": "tpl_15s_tech", "bucket_sec": 15, "segments": 1, "segment_sec": 15, "local_split_note": "本地导演台单段<=10s，建议拆为 5s+10s", "category": "数码新品", "title": "降噪耳机｜世界瞬间安静", "aspect_ratio": "9:16", "h3_mode": "ref2va", "summary": "15秒喧嚣地铁戴上耳机后音效骤降为纯净声场。"},
	{"id": "tpl_20s_flower_shop", "bucket_sec": 20, "segments": 2, "segment_sec": 10, "category": "小店日常", "title": "花店｜一枝小庆祝", "aspect_ratio": "9:16", "h3_mode": "fl2va", "summary": "20秒，2×10秒：先折好包花纸，再用圆贴固定，围绕一支向日葵完成赠礼准备。"},
	{"id": "tpl_20s_rainy_bookstore", "bucket_sec": 20, "segments": 2, "segment_sec": 10, "category": "空间氛围", "title": "雨天书店｜留一盏阅读灯", "aspect_ratio": "16:9", "h3_mode": "t2va", "summary": "20秒，2×10秒：店员放好一本书再打开台灯，为雨天读书角建立视觉中心。"},
	{"id": "tpl_20s_personal_studio", "bucket_sec": 20, "segments": 2, "segment_sec": 10, "category": "创作过程", "title": "个人工作室｜把画挂上墙", "aspect_ratio": "9:16", "h3_mode": "fl2va", "summary": "20秒，2×10秒：创作者将画框挂上挂钩后松手后退，空墙变为展陈。"},
	{"id": "tpl_30s_artisan", "bucket_sec": 30, "segments": 3, "segment_sec": 10, "category": "匠心故事", "title": "皮具手作｜一针一线的温度", "aspect_ratio": "9:16", "h3_mode": "ref2va", "summary": "30秒 3×10秒：裁皮、蜡线缝制、抛光打磨与成品交付。"},
	{"id": "tpl_30s_fitness", "bucket_sec": 30, "segments": 3, "segment_sec": 10, "category": "运动激励", "title": "清晨五点｜跑过城市天桥", "aspect_ratio": "9:16", "h3_mode": "t2va", "summary": "30秒 3×10秒：系鞋带出门、迎晨雾奔跑、天桥迎光定格。"},
	{"id": "tpl_30s_brand_proof", "bucket_sec": 30, "segments": 3, "segment_sec": 10, "category": "产品实证", "title": "防水冲锋衣｜暴雨实测三部曲", "aspect_ratio": "16:9", "h3_mode": "fl2va", "summary": "30秒 3×10秒：面料微观展示、倾盆雨滴滚落、山顶从容全景。"},
}

func loadDirectorScriptsFile(d *common.Deps) (*directorScriptsCatalogFile, error) {
	path := filepath.Join(resolveAssetsRoot(d), "catalog", "director_scripts.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cat directorScriptsCatalogFile
	if err := json.Unmarshal(raw, &cat); err != nil {
		return nil, err
	}
	return &cat, nil
}

func loadDirectorLibraryV2(d *common.Deps) (*directorLibraryV2File, error) {
	assetsRoot := resolveAssetsRoot(d)
	for _, name := range []string{"director_library_v2.json", "director-library.json"} {
		raw, err := os.ReadFile(filepath.Join(assetsRoot, "catalog", name))
		if err != nil {
			continue
		}
		var lib directorLibraryV2File
		if err := json.Unmarshal(raw, &lib); err == nil && len(lib.Templates) > 0 {
			return &lib, nil
		}
	}
	return nil, errors.New("未找到 director_library_v2.json")
}

func resolveDirectorAdProfile(d *common.Deps, lib *directorLibraryV2File, idOrAlias string) directorAdProfile {
	key := strings.TrimSpace(idOrAlias)
	low := strings.ToLower(key)
	if mapped, ok := h3AdProfileAlias[low]; ok {
		key = mapped
	} else if mapped, ok := directorAdProfileExtraAliases[low]; ok {
		key = mapped
	}
	if lib != nil && len(lib.AdProfiles) > 0 {
		for _, p := range lib.AdProfiles {
			if strings.EqualFold(p.ID, key) || (key != "" && p.Title == key) {
				return p
			}
			for _, leg := range p.LegacyIDs {
				if strings.EqualFold(leg, idOrAlias) {
					return p
				}
			}
		}
		for _, p := range lib.AdProfiles {
			if p.ID == "general-director" {
				return p
			}
		}
		return lib.AdProfiles[0]
	}
	if h3p := ResolveH3AdProfile(d, key); h3p != nil {
		return directorAdProfile{
			ID: h3p.ID, Title: h3p.Title, Category: h3p.Category, Summary: h3p.Summary,
			BeatStrategy: h3p.BeatStrategy, ShotLanguage: h3p.ShotLanguage,
			CameraLanguage: h3p.CameraLanguage, SoundEdit: h3p.SoundEdit,
			ClaimPolicy: h3p.ClaimPolicy, SourceIDs: h3p.SourceIDs,
		}
	}
	return directorAdProfile{ID: "general-director", Title: "通用导演写作", Category: "通用"}
}

func resolveDirectorProdTemplate(lib *directorLibraryV2File, idOrAlias string) *directorProdTemplate {
	if lib == nil || len(lib.Templates) == 0 {
		return nil
	}
	key := strings.TrimSpace(idOrAlias)
	if mapped, ok := directorProdTemplateAliases[strings.ToLower(key)]; ok {
		key = mapped
	}
	for i := range lib.Templates {
		if strings.EqualFold(lib.Templates[i].ID, key) || (key != "" && lib.Templates[i].Title == key) {
			cp := lib.Templates[i]
			return &cp
		}
	}
	return nil
}

func enrichAdProfiles(profiles []directorAdProfile) []map[string]any {
	out := make([]map[string]any, 0, len(profiles))
	for _, p := range profiles {
		out = append(out, map[string]any{
			"id": p.ID, "title": p.Title, "name": p.Title, "label": p.Title,
			"category": p.Category, "summary": p.Summary, "tagline": p.Summary, "desc": p.Summary,
			"rhythm": p.BeatStrategy, "beatStrategy": p.BeatStrategy,
			"shotLanguage": p.ShotLanguage, "cameraLanguage": p.CameraLanguage,
			"soundEdit": p.SoundEdit, "claimPolicy": p.ClaimPolicy,
			"sourceIds": p.SourceIDs, "legacyIds": p.LegacyIDs,
		})
	}
	return out
}

func enrichProdTemplates(tpls []directorProdTemplate) []map[string]any {
	out := make([]map[string]any, 0, len(tpls))
	for _, t := range tpls {
		out = append(out, map[string]any{
			"id": t.ID, "title": t.Title, "label": t.Title, "category": t.Category,
			"defaultCreativeProfileId": t.DefaultCreativeProfileID,
			"purpose":                  t.Purpose, "summary": t.Summary, "tags": t.Tags,
			"defaultSpec":       t.DefaultSpec,
			"duration":          toInt(t.DefaultSpec["totalDuration"]),
			"seg":               toInt(t.DefaultSpec["segmentDuration"]),
			"ratio":             firstNonEmptyStr(t.DefaultSpec, "aspectRatio"),
			"mode":              firstNonEmptyStr(t.DefaultSpec, "mode"),
			"directingStrategy": t.DirectingStrategy,
			"requiredInputs":    t.RequiredInputs,
			"masterPrompt":      t.MasterPrompt,
			"qualityChecks":     t.QualityChecks,
		})
	}
	return out
}

func cloneDirectorMap(src map[string]any) map[string]any {
	dst := make(map[string]any, len(src)+10)
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func enrichReferenceTemplates(items []map[string]any) []map[string]any {
	out := make([]map[string]any, 0, len(items))
	for _, raw := range items {
		it := cloneDirectorMap(raw)
		spec, _ := raw["spec"].(map[string]any)
		totalDur := toInt(spec["totalDuration"])
		segDur := toInt(spec["segmentDuration"])
		ratio := firstNonEmptyStr(spec, "aspectRatio")
		mode := strings.ToLower(firstNonEmptyStr(spec, "mode"))
		if mode == "" {
			mode = "t2va"
		}
		segs, _ := raw["segments"].([]any)
		it["bucket_sec"] = totalDur
		it["segment_sec"] = segDur
		it["segments_count"] = len(segs)
		it["aspect_ratio"] = ratio
		it["h3_mode"] = mode
		if segDur > 10 {
			it["local_split_note"] = "本地导演台单段<=10s，建议拆为 5s+10s"
		}
		out = append(out, it)
	}
	return out
}

func enrichResearchSources(items []map[string]any) []map[string]any {
	out := make([]map[string]any, 0, len(items))
	for _, raw := range items {
		it := cloneDirectorMap(raw)
		it["name"] = firstNonEmptyStr(raw, "title", "id")
		it["type"] = firstNonEmptyStr(raw, "resourceType", "status")
		it["desc"] = firstNonEmptyStr(raw, "studiedPattern", "application")
		out = append(out, it)
	}
	return out
}

func resolveWorkCoverPath(d *common.Deps, idx int) string {
	fname := fmt.Sprintf("work_%02d.png", idx+1)
	if d != nil && d.Config != nil && strings.TrimSpace(d.Config.OutputDir) != "" {
		if _, err := os.Stat(filepath.Join(d.Config.OutputDir, "director_works", fname)); err == nil {
			return "/output/director_works/" + fname
		}
	}
	root := resolveProjectRoot(d)
	if _, err := os.Stat(filepath.Join(root, "output", "director_works", fname)); err == nil {
		return "/output/director_works/" + fname
	}
	return ""
}

func enrichBenchmarkWorks(d *common.Deps, items []map[string]any) []map[string]any {
	out := make([]map[string]any, 0, len(items))
	for i, raw := range items {
		it := cloneDirectorMap(raw)
		spec, _ := raw["spec"].(map[string]any)
		cover, _ := raw["cover"].(map[string]any)
		segs, _ := raw["segments"].([]any)
		methodList, _ := raw["method"].([]any)
		qcList, _ := raw["qc"].([]any)
		totalSec := toInt(spec["totalDuration"])
		ratio := firstNonEmptyStr(spec, "aspectRatio")
		if ratio == "" {
			ratio = "16:9"
		}
		if cp := resolveWorkCoverPath(d, i); cp != "" {
			it["cover_image"] = cp
		}
		it["eyebrow"] = firstNonEmptyStr(cover, "eyebrow")
		it["badge"] = firstNonEmptyStr(raw, "category")
		it["total_sec"] = totalSec
		it["duration"] = fmt.Sprintf("%ds", totalSec)
		it["aspect_ratio"] = ratio
		it["segments_count"] = len(segs)
		it["highlight"] = firstNonEmptyStr(raw, "creativeThesis", "summary")
		it["structure"] = fmt.Sprintf("%d 段 · %s · %ds", len(segs), ratio, totalSec)
		it["takeaways"] = qcList
		// 补全 5 大教学区块（学了什么/如何改拍/来源出处/建议顺序/逐段包）
		adaptTips, _ := raw["customizationTips"].([]any)
		if len(adaptTips) == 0 {
			derived := make([]string, 0, len(methodList)+1)
			for _, m := range methodList {
				if mm, ok := m.(map[string]any); ok {
					if t, deliv := firstNonEmptyStr(mm, "title"), firstNonEmptyStr(mm, "deliverable"); t != "" && deliv != "" {
						derived = append(derived, t+"："+deliv)
					}
				}
			}
			derived = append(derived, "改拍提示：替换 assetBible 中的品牌/产品/角色设定，保留每段 entryState → exitState 物理交接与后期叠加文字安全区。")
			it["customizationTips"] = derived
		}
		it["teaching_sections"] = map[string]any{
			"learned":          map[string]any{"creative_thesis": raw["creativeThesis"], "method": raw["method"], "learning_sources": raw["learningSources"], "qc": raw["qc"]},
			"adapt_guide":      it["customizationTips"],
			"sources":          raw["sourceLedger"],
			"generation_order": raw["generationOrder"],
			"segment_packs":    raw["segments"],
		}
		out = append(out, it)
	}
	return out
}

func buildCatalogMetaFields(d *common.Deps) map[string]any {
	principles := builtinPrinciples5
	adProfiles := enrichAdProfiles(func() []directorAdProfile {
		out := make([]directorAdProfile, 0, len(builtinH3AdProfiles))
		for _, p := range builtinH3AdProfiles {
			out = append(out, directorAdProfile{
				ID: p.ID, Title: p.Title, Category: p.Category, Summary: p.Summary,
				BeatStrategy: p.BeatStrategy, ShotLanguage: p.ShotLanguage,
				CameraLanguage: p.CameraLanguage, SoundEdit: p.SoundEdit,
				ClaimPolicy: p.ClaimPolicy, SourceIDs: p.SourceIDs,
			})
		}
		return out
	}())
	prodTemplates := []map[string]any{}
	refTemplates := builtinDurationTemplates15
	researchSources := []map[string]any{}

	if lib, err := loadDirectorLibraryV2(d); err == nil {
		if len(lib.Principles) > 0 {
			principles = lib.Principles
		}
		if len(lib.AdProfiles) > 0 {
			adProfiles = enrichAdProfiles(lib.AdProfiles)
		}
		if len(lib.Templates) > 0 {
			prodTemplates = enrichProdTemplates(lib.Templates)
		}
		if len(lib.ReferenceTemplates) > 0 {
			refTemplates = enrichReferenceTemplates(lib.ReferenceTemplates)
		}
		if len(lib.ResearchSources) > 0 {
			researchSources = enrichResearchSources(lib.ResearchSources)
		}
	}
	return map[string]any{
		"principles":           principles,
		"ad_profiles":          adProfiles,
		"creative_strategies":  adProfiles,
		"production_templates": prodTemplates,
		"templates":            prodTemplates,
		"reference_templates":  refTemplates,
		"duration_templates":   refTemplates,
		"research_sources":     researchSources,
	}
}

func handleDirectorTemplates(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		catFilter := strings.TrimSpace(r.URL.Query().Get("category"))
		modeFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("h3_mode")))
		durFilter, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("duration_s")))
		q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))

		scripts := make([]map[string]any, 0)
		var summary map[string]any
		localNote := "所有脚本分段单段时长均 <= 10 秒，可直接一键送入本地全功能导演台"
		if cat, err := loadDirectorScriptsFile(d); err == nil {
			summary = cat.Summary
			if cat.LocalDirectorNote != "" {
				localNote = cat.LocalDirectorNote
			}
			for _, sc := range cat.Scripts {
				if catFilter != "" && firstNonEmptyStr(sc, "category") != catFilter {
					continue
				}
				if modeFilter != "" && strings.ToLower(firstNonEmptyStr(sc, "h3_mode")) != modeFilter {
					continue
				}
				if durFilter > 0 && toInt(sc["duration_s"]) != durFilter {
					continue
				}
				if q != "" && !strings.Contains(strings.ToLower(firstNonEmptyStr(sc, "title", "category", "hook_strategy")), q) {
					continue
				}
				scripts = append(scripts, sc)
			}
		}
		meta := buildCatalogMetaFields(d)
		meta["scripts"] = scripts
		meta["scripts_total"] = len(scripts)
		meta["duration_buckets"] = []int{8, 10, 15, 20, 30}
		meta["local_director_note"] = localNote
		meta["summary"] = summary
		common.OK(w, meta)
	}
}

func loadDirectorWorksFromCatalog(d *common.Deps) []map[string]any {
	path := filepath.Join(resolveAssetsRoot(d), "catalog", "director_works.json")
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) == 0 {
		return nil
	}
	var items []map[string]any
	if err := json.Unmarshal(raw, &items); err != nil {
		var wrapper struct {
			Works []map[string]any `json:"works"`
			Items []map[string]any `json:"items"`
		}
		if json.Unmarshal(raw, &wrapper) != nil {
			return nil
		}
		items = wrapper.Works
		if len(items) == 0 {
			items = wrapper.Items
		}
	}
	for _, it := range items {
		if cover := firstNonEmptyStr(it, "cover_image", "cover_url", "thumbnail_url", "image_path"); cover != "" {
			if !strings.HasPrefix(cover, "/") && !strings.HasPrefix(cover, "http://") && !strings.HasPrefix(cover, "https://") {
				if strings.HasPrefix(cover, "output/") {
					cover = "/" + cover
				} else {
					cover = "/output/" + strings.TrimLeft(cover, "/")
				}
			}
			it["cover_image"] = cover
		}
	}
	return items
}

func handleDirectorWorks(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		meta := buildCatalogMetaFields(d)
		var works []map[string]any
		if lib, err := loadDirectorLibraryV2(d); err == nil && len(lib.Works) > 0 {
			works = enrichBenchmarkWorks(d, lib.Works)
		}
		if len(works) == 0 {
			works = loadDirectorWorksFromCatalog(d)
		}
		openResources, _ := meta["research_sources"].([]map[string]any)
		if len(openResources) == 0 {
			openResources = []map[string]any{
				{"name": "MiniMax-H3 视频提示词语法指南", "type": "提示词方法论", "desc": "强调单段单动作目标、物理因果、环境拟音与 1-2s 英雄帧稳态留白"},
				{"name": "OpenTimelineIO (OTIO)", "type": "开放时间线标准", "url": "https://github.com/AcademySoftwareFoundation/OpenTimelineIO", "license": "Apache-2.0"},
				{"name": "FFmpeg 开源音视频工程管线", "type": "后期渲染", "url": "https://ffmpeg.org/", "license": "LGPL/GPL"},
			}
		}
		meta["works"] = works
		meta["writing_method"] = "核心结构：先定来源台账与资产圣经（人物/场景/道具/视觉/声音五锁定）-> 再拆 ≤10s 因果段落（每段明确入口/出口状态与 0.000 连续镜头表）-> 同步编译并校验中英文 MiniMax-H3 音画提示词。"
		meta["open_resources"] = openResources
		meta["resources"] = openResources
		common.OK(w, meta)
	}
}

func convertV2EntryToScriptRecord(entry map[string]any, kind string) *directorScriptRecord {
	spec, _ := entry["spec"].(map[string]any)
	bible, _ := entry["assetBible"].(map[string]any)
	rawSegs, _ := entry["segments"].([]any)
	segs := make([]map[string]any, 0, len(rawSegs))
	for i, rs := range rawSegs {
		if m, ok := rs.(map[string]any); ok {
			seg := cloneDirectorMap(m)
			seg["index"] = i + 1
			if seg["duration_s"] == nil {
				seg["duration_s"] = toInt(m["duration"])
			}
			if firstNonEmptyStr(seg, "prompt_en") == "" {
				seg["prompt_en"] = firstNonEmptyStr(m, "videoPrompt", "keyframePrompt")
			}
			if firstNonEmptyStr(seg, "prompt_zh") == "" {
				seg["prompt_zh"] = firstNonEmptyStr(m, "purpose")
			}
			segs = append(segs, seg)
		}
	}
	var ledger []DirectorSourceLedgerItem
	if rawLedger, ok := entry["sourceLedger"].([]any); ok {
		for _, rl := range rawLedger {
			if m, ok := rl.(map[string]any); ok {
				ledger = append(ledger, DirectorSourceLedgerItem{
					ID: firstNonEmptyStr(m, "id"), Role: firstNonEmptyStr(m, "role"),
					Origin: firstNonEmptyStr(m, "origin"), Status: firstNonEmptyStr(m, "status"),
					AllowedUse: firstNonEmptyStr(m, "allowedUse", "allowed_use"), Risk: firstNonEmptyStr(m, "risk"),
				})
			}
		}
	}
	var qcList []string
	if rawQC, ok := entry["qc"].([]any); ok {
		for _, q := range rawQC {
			if s, ok := q.(string); ok && strings.TrimSpace(s) != "" {
				qcList = append(qcList, s)
			}
		}
	}
	h3ModeRaw := strings.ToLower(firstNonEmptyStr(spec, "mode"))
	h3Mode := H3ModeT2VA
	switch {
	case strings.Contains(h3ModeRaw, "ref2va"):
		h3Mode = H3ModeRef2VA
	case strings.Contains(h3ModeRaw, "fl2va"):
		h3Mode = H3ModeFL2VA
	case strings.Contains(h3ModeRaw, "l2va"):
		h3Mode = H3ModeL2VA
	case strings.Contains(h3ModeRaw, "i2va"):
		h3Mode = H3ModeI2VA
	}
	return &directorScriptRecord{
		ID:                 firstNonEmptyStr(entry, "id"),
		ScriptKind:         kind,
		Title:              firstNonEmptyStr(entry, "title"),
		Category:           firstNonEmptyStr(entry, "category"),
		TotalDurationSec:   toInt(spec["totalDuration"]),
		SegmentDurationSec: toInt(spec["segmentDuration"]),
		AspectRatio:        firstNonEmptyStr(spec, "aspectRatio"),
		H3Mode:             h3Mode,
		HookStrategy:       firstNonEmptyStr(entry, "creativeThesis", "summary"),
		CreativeThesis:     firstNonEmptyStr(entry, "creativeThesis"),
		GenerationOrder:    toStringSlice(entry["generationOrder"]),
		AssetBible:         bible,
		Segments:           segs,
		QualityChecks:      qcList,
		SourceLedger:       ledger,
	}
}

func findDirectorScriptByID(ctx context.Context, d *common.Deps, wsID, id string) (*directorScriptRecord, error) {
	if !hasDB(d) {
		memDirectorScripts.RLock()
		rec, ok := memDirectorScripts.items[id]
		memDirectorScripts.RUnlock()
		if ok && (rec.WorkspaceID == wsID || rec.WorkspaceID == "") {
			return rec, nil
		}
	} else {
		var rec directorScriptRecord
		var bibleRaw, segsRaw, qcRaw, ledgerRaw, valRaw []byte
		err := d.DB.Pool.QueryRow(ctx, `
			SELECT id, script_kind, title, category, production_template, creative_strategy,
			       total_duration_sec, segment_duration_sec, aspect_ratio, h3_mode, hook_strategy,
			       asset_bible, segments, raw_markdown,
			       COALESCE(quality_checks, '[]'::jsonb), COALESCE(source_ledger, '[]'::jsonb),
			       COALESCE(validation_report, '{}'::jsonb), created_at
			FROM director_scripts WHERE id=$1 AND (workspace_id IS NULL OR workspace_id=$2)
		`, id, wsID).Scan(&rec.ID, &rec.ScriptKind, &rec.Title, &rec.Category, &rec.ProductionTemplate, &rec.CreativeStrategy,
			&rec.TotalDurationSec, &rec.SegmentDurationSec, &rec.AspectRatio, &rec.H3Mode, &rec.HookStrategy,
			&bibleRaw, &segsRaw, &rec.RawMarkdown, &qcRaw, &ledgerRaw, &valRaw, &rec.CreatedAt)
		if err == nil {
			_ = json.Unmarshal(bibleRaw, &rec.AssetBible)
			_ = json.Unmarshal(segsRaw, &rec.Segments)
			decodeDirectorScriptExtraCols(&rec, qcRaw, ledgerRaw, valRaw)
			hydrateDirectorRecordFromRaw(&rec)
			return &rec, nil
		}
	}
	if cat, err := loadDirectorScriptsFile(d); err == nil {
		for _, sc := range cat.Scripts {
			if firstNonEmptyStr(sc, "id") == id {
				bible, _ := sc["asset_bible"].(map[string]any)
				rawSegs, _ := sc["segments"].([]any)
				segs := make([]map[string]any, 0, len(rawSegs))
				for _, rs := range rawSegs {
					if m, ok := rs.(map[string]any); ok {
						segs = append(segs, m)
					}
				}
				return &directorScriptRecord{
					ID: id, ScriptKind: "template", Title: firstNonEmptyStr(sc, "title"),
					Category: firstNonEmptyStr(sc, "category"), TotalDurationSec: toInt(sc["duration_s"]),
					SegmentDurationSec: toInt(sc["segment_duration_s"]), AspectRatio: firstNonEmptyStr(sc, "aspect_ratio"),
					H3Mode: firstNonEmptyStr(sc, "h3_mode"), HookStrategy: firstNonEmptyStr(sc, "hook_strategy"),
					AssetBible: bible, Segments: segs,
				}, nil
			}
		}
	}
	if lib, err := loadDirectorLibraryV2(d); err == nil {
		for _, w := range lib.Works {
			if firstNonEmptyStr(w, "id") == id {
				return convertV2EntryToScriptRecord(w, "benchmark_work"), nil
			}
		}
		for _, rt := range lib.ReferenceTemplates {
			if firstNonEmptyStr(rt, "id") == id {
				return convertV2EntryToScriptRecord(rt, "template"), nil
			}
		}
	}
	return nil, errors.New("未找到分镜脚本")
}

func isBuiltinDirectorScriptID(d *common.Deps, id string) bool {
	if cat, err := loadDirectorScriptsFile(d); err == nil {
		for _, sc := range cat.Scripts {
			if firstNonEmptyStr(sc, "id") == id {
				return true
			}
		}
	}
	for _, tpl := range builtinDurationTemplates15 {
		if firstNonEmptyStr(tpl, "id") == id {
			return true
		}
	}
	if lib, err := loadDirectorLibraryV2(d); err == nil {
		for _, w := range lib.Works {
			if firstNonEmptyStr(w, "id") == id {
				return true
			}
		}
		for _, rt := range lib.ReferenceTemplates {
			if firstNonEmptyStr(rt, "id") == id {
				return true
			}
		}
		for _, t := range lib.Templates {
			if t.ID == id {
				return true
			}
		}
	}
	return false
}

func handleDeleteDirectorScript(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		id := strings.TrimSpace(chi.URLParam(r, "id"))
		if id == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "分镜脚本 ID 不能为空")
			return
		}
		if !hasDB(d) {
			memDirectorScripts.Lock()
			rec, exists := memDirectorScripts.items[id]
			if !exists {
				memDirectorScripts.Unlock()
				if isBuiltinDirectorScriptID(d, id) {
					common.Error(w, http.StatusForbidden, common.CodeForbidden, "平台预置分镜模板不允许删除")
					return
				}
				common.Error(w, http.StatusNotFound, common.CodeNotFound, "分镜脚本不存在")
				return
			}
			if rec.WorkspaceID == "" {
				memDirectorScripts.Unlock()
				common.Error(w, http.StatusForbidden, common.CodeForbidden, "平台预置分镜模板不允许删除")
				return
			}
			if rec.WorkspaceID != claims.WorkspaceID {
				memDirectorScripts.Unlock()
				common.Error(w, http.StatusNotFound, common.CodeNotFound, "分镜脚本不存在或无权删除")
				return
			}
			delete(memDirectorScripts.items, id)
			memDirectorScripts.Unlock()
			common.OK(w, map[string]any{"deleted": true, "id": id})
			return
		}
		var ownerWS string
		err := d.DB.Pool.QueryRow(r.Context(), `SELECT COALESCE(workspace_id, '') FROM director_scripts WHERE id=$1`, id).Scan(&ownerWS)
		if err != nil {
			if isBuiltinDirectorScriptID(d, id) {
				common.Error(w, http.StatusForbidden, common.CodeForbidden, "平台预置分镜模板不允许删除")
				return
			}
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "分镜脚本不存在")
			return
		}
		if ownerWS == "" {
			common.Error(w, http.StatusForbidden, common.CodeForbidden, "平台预置分镜模板不允许删除")
			return
		}
		if ownerWS != claims.WorkspaceID {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "分镜脚本不存在或无权删除")
			return
		}
		tag, err := d.DB.Pool.Exec(r.Context(), `DELETE FROM director_scripts WHERE id=$1 AND workspace_id=$2`, id, claims.WorkspaceID)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "删除分镜脚本失败")
			return
		}
		if tag.RowsAffected() == 0 {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "分镜脚本不存在或已被删除")
			return
		}
		common.OK(w, map[string]any{"deleted": true, "id": id})
	}
}
