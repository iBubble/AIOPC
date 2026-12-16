package handlers_visual

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ai-opc/opc-server/internal/api/common"
)

type directorScriptsCatalogFile struct {
	SchemaVersion     string           `json:"schema_version"`
	LocalDirectorNote string           `json:"local_director_note"`
	Summary           map[string]any   `json:"summary"`
	Scripts           []map[string]any `json:"scripts"`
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

// 15 套原厂时长分类模板（8s/10s/15s/20s/30s 各 3 套，与说明书 P56 对齐）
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
		common.OK(w, map[string]any{
			"scripts":             scripts,
			"scripts_total":       len(scripts),
			"duration_templates":  builtinDurationTemplates15,
			"duration_buckets":    []int{8, 10, 15, 20, 30},
			"local_director_note": localNote,
			"summary":             summary,
		})
	}
}

func handleDirectorWorks(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		works := []map[string]any{
			{"id": "work_01", "eyebrow": "BRAND FILM · 4 × 10S", "badge": "企业宣传片", "title": "AI-OPC 创业谷｜从一个问题到协同生态", "total_sec": 40, "segments": 4, "aspect_ratio": "16:9", "summary": "40秒横屏概念宣传片，将平台能力拆解为痛点、机制、协作与品牌承诺四段。", "linked_script_id": "dir_001"},
			{"id": "work_02", "eyebrow": "NARRATIVE · 3 × 10S", "badge": "叙事短片", "title": "古籍修复师｜晨曦档案馆", "total_sec": 30, "segments": 3, "aspect_ratio": "9:16", "summary": "30秒竖屏无对白自然光短片，以翻页、晨光与推门三因果动作完成情绪转变。"},
			{"id": "work_03", "eyebrow": "PRODUCT · 3 × 10S", "badge": "产品广告", "title": "晨雾腕表｜极简新品发布", "total_sec": 30, "segments": 3, "aspect_ratio": "9:16", "summary": "30秒竖屏产品广告，以轮廓、材质、防水动作与佩戴结果完成四层产品实证。"},
			{"id": "work_04", "eyebrow": "PRODUCT · 1 × 10S", "badge": "产品广告", "title": "山雾手冲｜单段咖啡质感短片", "total_sec": 10, "segments": 1, "aspect_ratio": "9:16", "summary": "10秒单段竖屏案例，用一次注水、一缕香气升腾与稳定英雄帧完成完整表达。"},
			{"id": "work_05", "eyebrow": "LIFESTYLE · 1 × 15S", "badge": "产品广告", "title": "白瓷香氛｜15秒单段发布片", "total_sec": 15, "segments": 1, "aspect_ratio": "16:9", "summary": "15秒单段横屏案例（本地自动拆 5s+10s），通过开盖点燃与环境光影变化呈现家居氛围。"},
			{"id": "work_06", "eyebrow": "LOCAL BRAND · 3 × 10S", "badge": "企业宣传片", "title": "街角面包房｜清晨第一炉", "total_sec": 30, "segments": 3, "aspect_ratio": "9:16", "summary": "30秒本地生活品牌故事，从清晨揉面烘焙过渡到第一位推门而入的顾客。", "linked_script_id": "dir_002"},
			{"id": "work_07", "eyebrow": "CITY FILM · 4 × 10S", "badge": "城市文旅", "title": "姑苏晨雾｜园林与现代轨交交响", "total_sec": 40, "segments": 4, "aspect_ratio": "16:9", "summary": "40秒城市文旅片，以水墨清晨、评弹拟音、非遗手作到夜色CBD天际线完成古今转场。"},
			{"id": "work_08", "eyebrow": "EXPLAINER · 4 × 10S", "badge": "科普", "title": "光年之外｜一颗光子的旅程", "total_sec": 40, "segments": 4, "aspect_ratio": "16:9", "summary": "40秒科学可视化科普片，按提问钩子、物理机制具象化、宏观对比与结尾留白编排。"},
		}
		strategies := []map[string]any{
			{"id": "brand_global_value", "category": "品牌宣传", "name": "全球品牌价值片", "tagline": "把品牌能力接到人物目标或真实场景，用机制和结果证明承诺。", "rhythm": "现实问题 -> 具体机制介入 -> 可见结果 -> 核验承诺与后期 CTA"},
			{"id": "thai_emotional_twist", "category": "泰式广告", "name": "泰式情感反转", "tagline": "从普通人的小行动出发，以可见细节改变观众判断，再让品牌价值自然落地。", "rhythm": "建立初始判断 -> 重复细节行动 -> 新信息重估 -> 克制情绪回报"},
			{"id": "thai_comedy_twist", "category": "泰式广告", "name": "泰式喜剧反转", "tagline": "用言行、欲望与结果反差制造笑点，再自然回到产品价值。", "rhythm": "明确小欲望 -> 掩饰与升级 -> 视觉/表演揭露 -> 产品真实关联"},
			{"id": "product_visible_proof", "category": "产品宣传", "name": "产品可见实证", "tagline": "每段只证明一个真实卖点，用接触、状态变化与使用结果替代空泛形容词。", "rhythm": "锁定外观身份 -> 真实使用动作 -> 可见变化结果 -> 稳定英雄帧"},
		}
		openResources := []map[string]any{
			{"name": "MiniMax-H3 视频提示词语法指南", "type": "提示词方法论", "desc": "强调单段单动作目标、物理因果、环境拟音与 1-2s 英雄帧稳态留白"},
			{"name": "OpenTimelineIO (OTIO)", "type": "开放时间线标准", "url": "https://github.com/AcademySoftwareFoundation/OpenTimelineIO", "license": "Apache-2.0"},
			{"name": "FFmpeg 开源音视频工程管线", "type": "后期渲染", "url": "https://ffmpeg.org/", "license": "LGPL/GPL"},
		}
		common.OK(w, map[string]any{
			"works":               works,
			"creative_strategies": strategies,
			"writing_method":      "核心结构：先定资产圣经（人物/场景/道具/光线/声音五锁定）-> 再拆 <=10s 因果段落（每段明确起止状态与唯一动作变化）-> 同步生成中英文 H3 音画提示词。",
			"open_resources":      openResources,
		})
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
		var bibleRaw, segsRaw []byte
		err := d.DB.Pool.QueryRow(ctx, `
			SELECT id, script_kind, title, category, production_template, creative_strategy,
			       total_duration_sec, segment_duration_sec, aspect_ratio, h3_mode, hook_strategy,
			       asset_bible, segments, raw_markdown, created_at
			FROM director_scripts WHERE id=$1 AND (workspace_id IS NULL OR workspace_id=$2)
		`, id, wsID).Scan(&rec.ID, &rec.ScriptKind, &rec.Title, &rec.Category, &rec.ProductionTemplate, &rec.CreativeStrategy,
			&rec.TotalDurationSec, &rec.SegmentDurationSec, &rec.AspectRatio, &rec.H3Mode, &rec.HookStrategy,
			&bibleRaw, &segsRaw, &rec.RawMarkdown, &rec.CreatedAt)
		if err == nil {
			_ = json.Unmarshal(bibleRaw, &rec.AssetBible)
			_ = json.Unmarshal(segsRaw, &rec.Segments)
			return &rec, nil
		}
	}
	// 兜底查找内置 director_scripts.json 模板，支持直接导出送入导演台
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
	return nil, errors.New("未找到分镜脚本")
}
