package handlers_admin

import (
	"fmt"
	"strings"
)

// resMaterialScopeExpr 定义「用户素材库（原始上传与参考素材）」的 SQL 判定表达式（按 source_tag 短路，避免解压无关大 JSONB）。
const resMaterialScopeExpr = `(
	ma.source_tag IN ('upload','digital_human_temp','motion_source','ecommerce_master','chat_attachment')
	OR (
		ma.source_tag IN ('digital_human','voice')
		AND COALESCE(ma.meta->>'usage','') IN (
			'long_audio_portrait','long_audio_source','hd_fixed_main','hd_fixed_side','hd_fixed_audio',
			'text_avatar_portrait','text_avatar_temp_voice','faceless_source_video','faceless_dubbing_audio',
			'video_avatar_source','video_avatar_audio','avatar_custom_role','full_drive_public_avatar',
			'voice_clone_sample'
		)
	)
)`

// resCompactMediaMetaSQL 仅投影素材/成品判定与提示词所需轻字段，避免回传数 MB 剪辑/白模原始 meta。
const resCompactMediaMetaSQL = `CASE
	WHEN ma.source_tag IN ('clip_output','white_model') THEN jsonb_strip_nulls(jsonb_build_object(
		'generation_started_at', ma.meta->'generation_started_at',
		'generation_finished_at', ma.meta->'generation_finished_at',
		'generation_duration_ms', ma.meta->'generation_duration_ms'
	))
	ELSE jsonb_strip_nulls(jsonb_build_object(
		'usage', ma.meta->'usage',
		'prompt', ma.meta->'prompt',
		'prompt_zh', ma.meta->'prompt_zh',
		'text', ma.meta->'text',
		'script', ma.meta->'script',
		'description', ma.meta->'description',
		'negative_prompt', ma.meta->'negative_prompt',
		'sub_mode', ma.meta->'sub_mode',
		'mode', ma.meta->'mode',
		'op', ma.meta->'op',
		'dir_name', ma.meta->'dir_name',
		'actual_style', ma.meta->'actual_style',
		'instrumental', ma.meta->'instrumental',
		'slot_index', ma.meta->'slot_index',
		'title', ma.meta->'title',
		'generation_started_at', ma.meta->'generation_started_at',
		'generation_finished_at', ma.meta->'generation_finished_at',
		'generation_duration_ms', ma.meta->'generation_duration_ms'
	))
END`

// resCompactTaskParamsSQL 仅投影生成任务快照中的提示词与文案字段。
const resCompactTaskParamsSQL = `CASE
	WHEN gt.id IS NULL THEN '{}'::jsonb
	ELSE jsonb_strip_nulls(jsonb_build_object(
		'prompt', gt.params_snapshot->'prompt',
		'prompt_zh', gt.params_snapshot->'prompt_zh',
		'text', gt.params_snapshot->'text',
		'script', gt.params_snapshot->'script',
		'text_script', gt.params_snapshot->'text_script',
		'subtitle_text', gt.params_snapshot->'subtitle_text',
		'negative_prompt', gt.params_snapshot->'negative_prompt',
		'style', gt.params_snapshot->'style',
		'actual_style', gt.params_snapshot->'actual_style',
		'lyrics', gt.params_snapshot->'lyrics',
		'product_name', gt.params_snapshot->'product_name',
		'segments', gt.params_snapshot->'segments',
		'shots', gt.params_snapshot->'shots'
	))
END`

var resMaterialSourceTags = map[string]bool{
	"upload":             true,
	"digital_human_temp": true,
	"motion_source":      true,
	"ecommerce_master":   true,
	"chat_attachment":    true,
}

var resMaterialMetaUsages = map[string]bool{
	"long_audio_portrait":      true,
	"long_audio_source":        true,
	"hd_fixed_main":            true,
	"hd_fixed_side":            true,
	"hd_fixed_audio":           true,
	"text_avatar_portrait":     true,
	"text_avatar_temp_voice":   true,
	"faceless_source_video":    true,
	"faceless_dubbing_audio":   true,
	"video_avatar_source":      true,
	"video_avatar_audio":       true,
	"avatar_custom_role":       true,
	"full_drive_public_avatar": true,
	"voice_clone_sample":       true,
}

// resIsMaterialAsset 判断媒体记录归属于「素材库」还是「成品库」（与 resMaterialScopeExpr 严格一致）。
func resIsMaterialAsset(sourceTag string, meta map[string]any) bool {
	st := strings.TrimSpace(sourceTag)
	if resMaterialSourceTags[st] {
		return true
	}
	if (st == "digital_human" || st == "voice") && meta != nil {
		if resMaterialMetaUsages[resStr(meta["usage"])] {
			return true
		}
	}
	return false
}

// resBuildModuleFilterSQL 将前端筛选的来源模块代码转为安全的静态 SQL 条件。
func resBuildModuleFilterSQL(module string) string {
	switch strings.ToLower(strings.TrimSpace(module)) {
	case "image":
		return `(gt.module='image' OR (COALESCE(gt.module,'')='' AND ma.source_tag IN ('gen_image','grid_cell')))`
	case "ecommerce":
		return `(gt.module='ecommerce' OR ma.source_tag IN ('ecommerce','ecommerce_master'))`
	case "video":
		return `(gt.module IN ('video','director') OR (COALESCE(gt.module,'')='' AND ma.source_tag IN ('gen_video','director_seg')))`
	case "orbit_360":
		return `(gt.module='orbit_360' OR ma.source_tag IN ('orbit_360','orbit_360_ref'))`
	case "digital_human":
		return `(gt.module='digital_human' OR (COALESCE(gt.module,'')='' AND ma.source_tag IN ('digital_human','digital_human_temp')))`
	case "music":
		return `(gt.module='music' OR ma.source_tag='music')`
	case "voice":
		return `(gt.module='voice' OR ma.source_tag='voice')`
	case "upscale":
		return `(gt.module='upscale' OR ma.source_tag IN ('upscale_hd','upscale_pending','upscale_rejected','upscale_2k_compare'))`
	case "clip":
		return `(gt.module IN ('clip','short_ops') OR (COALESCE(gt.module,'')='' AND ma.source_tag='clip_output'))`
	case "analysis":
		return `(gt.module IN ('analysis','character_lib') OR ma.source_tag IN ('white_model','motion_white_model','motion_source'))`
	case "replica":
		return `(gt.module='replica' OR ma.source_tag='video_replica')`
	case "drama":
		return `(gt.module='drama')`
	case "upload":
		return `ma.source_tag='upload'`
	default:
		return ""
	}
}

var resModuleLabels = map[string]string{
	"image":         "图片生成",
	"ecommerce":     "电商制图",
	"video":         "视频生成",
	"orbit_360":     "360°商品展示",
	"digital_human": "数字人",
	"music":         "音乐创作",
	"voice":         "语音实验室",
	"upscale":       "视频高清处理",
	"clip":          "智能剪辑",
	"analysis":      "视频分析与白模",
	"replica":       "视频复刻",
	"drama":         "短剧复刻工坊",
	"upload":        "用户上传",
}

var resSubModeLabels = map[string]string{
	"t2i": "文生图", "t2i_srvor_local": "文生图", "i2i": "图生图编辑", "i2i_qwen_edit": "图生图编辑",
	"director": "全功能导演台", "director_seg": "导演台分镜", "grid_compose": "宫格分镜合成", "grid_cell": "宫格分镜拆格",
	"t2va": "文生视频", "fl2va": "首尾帧生视频", "ref2va": "多图参考视频",
	"text_avatar": "文字口播", "long_audio": "长音频分段", "video_avatar": "视频人物口播",
	"faceless": "不露脸配音", "hd_fixed": "高清固定镜头", "full_drive": "全驱数字人",
	"upscale_hd": "高清已验收", "upscale_pending": "待无水印验收", "upscale_rejected": "已驳回隔离",
	"separate_vocals": "人声分离", "short_ops": "短视频运营", "back_view": "背面参考生成",
}

// resClassifyMediaModule 综合任务模块、子模式与 source_tag 解析规范化来源功能名称。
func resClassifyMediaModule(sourceTag, categorySlot, taskModule, taskSubMode string, meta map[string]any) (string, string, string) {
	mod := strings.ToLower(strings.TrimSpace(taskModule))
	if mod == "director" {
		mod = "video"
	} else if mod == "short_ops" {
		mod = "clip"
	} else if mod == "character_lib" {
		mod = "analysis"
	}
	if mod == "" {
		switch strings.TrimSpace(sourceTag) {
		case "gen_image", "grid_cell":
			mod = "image"
		case "ecommerce", "ecommerce_master":
			mod = "ecommerce"
		case "gen_video", "director_seg":
			mod = "video"
		case "orbit_360", "orbit_360_ref":
			mod = "orbit_360"
		case "digital_human", "digital_human_temp":
			mod = "digital_human"
		case "music":
			mod = "music"
		case "voice":
			mod = "voice"
		case "upscale_hd", "upscale_pending", "upscale_rejected", "upscale_2k_compare":
			mod = "upscale"
		case "clip_output":
			mod = "clip"
		case "white_model", "motion_white_model", "motion_source":
			mod = "analysis"
		case "video_replica":
			mod = "replica"
		default:
			mod = "upload"
		}
	}
	label := resModuleLabels[mod]
	if label == "" {
		label = mod
	}
	sub := strings.TrimSpace(taskSubMode)
	if sub == "" {
		sub = strings.TrimSpace(categorySlot)
	}
	if sub == "" && meta != nil {
		sub = resFirstStr(meta, "sub_mode", "mode", "op", "dir_name", "usage")
	}
	subLabel := resSubModeLabels[sub]
	if subLabel == "" {
		switch {
		case mod == "upscale" && sourceTag != "":
			subLabel = resSubModeLabels[sourceTag]
		case mod == "music" && meta != nil && meta["instrumental"] == true:
			subLabel = "纯器乐"
		case mod == "voice" && strings.Contains(strings.ToLower(sub), "volc"):
			subLabel = "火山音色 V3"
		default:
			subLabel = sub
		}
	}
	return mod, label, subLabel
}

// resExtractOutputPrompt 按多模块快照与元数据优先级提取成品提示词及负向提示词。
func resExtractOutputPrompt(sourceTag, moduleCode, taskTitle string, meta, params map[string]any, ecomProduct, ecomSelling string, ecomSlots []map[string]any) (string, string) {
	neg := resFirstStr(meta, "negative_prompt")
	if neg == "" {
		neg = resFirstStr(params, "negative_prompt")
	}
	if moduleCode == "ecommerce" || sourceTag == "ecommerce" {
		if slotVal, ok := meta["slot_index"]; ok {
			var idx int
			switch v := slotVal.(type) {
			case float64:
				idx = int(v)
			case int:
				idx = v
			}
			for i, s := range ecomSlots {
				sIdx := i + 1
				if sv, ok := s["index"].(float64); ok {
					sIdx = int(sv)
				}
				if sIdx == idx {
					if p := resFirstStr(s, "prompt"); p != "" {
						return p, neg
					}
				}
			}
		}
		if ecomProduct != "" || ecomSelling != "" {
			return strings.TrimSpace(fmt.Sprintf("商品：%s %s", ecomProduct, ecomSelling)), neg
		}
	}
	if p := resFirstStr(meta, "prompt", "prompt_zh", "text", "script", "description"); p != "" {
		return p, neg
	}
	if p := resFirstStr(params, "prompt", "prompt_zh", "text", "script", "text_script", "subtitle_text"); p != "" {
		return p, neg
	}
	for _, listKey := range []string{"segments", "shots"} {
		if arr, ok := params[listKey].([]any); ok && len(arr) > 0 {
			parts := make([]string, 0, 6)
			for i, item := range arr {
				if i >= 6 {
					break
				}
				if m, ok := item.(map[string]any); ok {
					if sp := resFirstStr(m, "prompt", "text"); sp != "" {
						parts = append(parts, fmt.Sprintf("[分镜%d] %s", i+1, sp))
					}
				}
			}
			if len(parts) > 0 {
				return strings.Join(parts, "；"), neg
			}
		}
	}
	if moduleCode == "music" || sourceTag == "music" {
		style := resFirstStr(params, "style", "actual_style")
		if style == "" {
			style = resFirstStr(meta, "actual_style")
		}
		lyrics := resFirstStr(params, "lyrics")
		if style != "" || lyrics != "" {
			return strings.TrimSpace(strings.TrimSpace("曲风："+style) + " " + strings.TrimSpace("歌词："+lyrics)), neg
		}
	}
	if moduleCode == "orbit_360" || sourceTag == "orbit_360" {
		if pn := resFirstStr(params, "product_name"); pn != "" {
			return "360°环绕商品：" + pn, neg
		}
	}
	if t := strings.TrimSpace(taskTitle); t != "" {
		return t, neg
	}
	return resFirstStr(meta, "title"), neg
}
