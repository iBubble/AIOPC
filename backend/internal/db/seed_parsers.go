package db

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// ParseSeedSlice 支持解析顶层数组，或对象中按候选键名（如 items / scripts / poses / templates）提取数组。
func ParseSeedSlice(raw []byte, wrapperKeys ...string) ([]map[string]any, error) {
	var arr []map[string]any
	if err := json.Unmarshal(raw, &arr); err == nil {
		return arr, nil
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, err
	}
	for _, k := range wrapperKeys {
		if field, ok := obj[k]; ok && len(field) > 0 {
			var sub []map[string]any
			if err := json.Unmarshal(field, &sub); err == nil && len(sub) > 0 {
				return sub, nil
			}
		}
	}
	// 兜底兼容按分类嵌套的对象（如 prompt_library.json 的 categories: {t2i:[...], ...}）
	if catRaw, ok := obj["categories"]; ok && len(catRaw) > 0 {
		var catMap map[string][]map[string]any
		if err := json.Unmarshal(catRaw, &catMap); err == nil {
			var flat []map[string]any
			for mod, list := range catMap {
				for _, it := range list {
					if _, hasMod := it["modality"]; !hasMod {
						it["modality"] = mod
					}
					flat = append(flat, it)
				}
			}
			if len(flat) > 0 {
				return flat, nil
			}
		}
	}
	return nil, fmt.Errorf("未在 JSON 中找到合法的数组字段 %v", wrapperKeys)
}

// ParsePromptLibraryFile 解析大师提示词库（兼容顶层 items / prompts / categories，且兼容对象型 recommended_lora）。
func ParsePromptLibraryFile(filePath string) ([]map[string]any, error) {
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}
	return ParseSeedSlice(raw, "items", "prompts")
}

// ParsePromptCraftFile 解析结构化表演与运镜技法库（顶层 items 键）。
func ParsePromptCraftFile(filePath string) ([]map[string]any, error) {
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}
	return ParseSeedSlice(raw, "items")
}

// ParsePoseStructuresFile 解析人体姿势结构库（顶层 poses 键）。
func ParsePoseStructuresFile(filePath string) ([]map[string]any, error) {
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}
	return ParseSeedSlice(raw, "poses", "items")
}

// ParseDirectorScriptsFile 解析导演分镜脚本库（顶层 scripts 键）。
func ParseDirectorScriptsFile(filePath string) ([]map[string]any, error) {
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}
	return ParseSeedSlice(raw, "scripts", "items")
}

// ParseTalkingTemplatesFile 解析口播模板总库（顶层 templates 键）。
func ParseTalkingTemplatesFile(filePath string) ([]map[string]any, error) {
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}
	return ParseSeedSlice(raw, "templates", "items")
}

// ParseMotionTemplatesFile 解析公共动作视频模板库（兼容 templates / items / 数组）。
func ParseMotionTemplatesFile(filePath string) ([]map[string]any, error) {
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}
	return ParseSeedSlice(raw, "templates", "items")
}

// ParseDirectorPacksFile 解析公共示范导演包库（兼容 packs / items / 数组）。
func ParseDirectorPacksFile(filePath string) ([]map[string]any, error) {
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}
	return ParseSeedSlice(raw, "packs", "items")
}

// ParseCharacterFile 解析角色/主播/服装/姿态实图清单，并统计附带的 multiview_demo 图片数量。
func ParseCharacterFile(filePath string) (items []map[string]any, multiviewCount int, err error) {
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return nil, 0, err
	}
	items, err = ParseSeedSlice(raw, "items")
	if err != nil {
		return nil, 0, err
	}
	// 统计 portraits.json 中的 multiview_demo 多视角与换装实图数
	var obj map[string]any
	if json.Unmarshal(raw, &obj) == nil {
		if mv, ok := obj["multiview_demo"].(map[string]any); ok {
			multiviewCount = countImagePathsRecursive(mv)
		}
	}
	return items, multiviewCount, nil
}

func countImagePathsRecursive(v any) int {
	switch cur := v.(type) {
	case map[string]any:
		n := 0
		for k, val := range cur {
			if (k == "image_path" || k == "base_image" || k == "source_image") && isNonEmptyString(val) {
				n++
			} else {
				n += countImagePathsRecursive(val)
			}
		}
		return n
	case []any:
		n := 0
		for _, elem := range cur {
			n += countImagePathsRecursive(elem)
		}
		return n
	default:
		return 0
	}
}

func isNonEmptyString(v any) bool {
	s, ok := v.(string)
	return ok && s != ""
}

// ExtractLoRAName 兼容 string 与对象 {"name":"...","scale":...,"local_path":"..."} 提取推荐 LoRA 名称。
func ExtractLoRAName(item map[string]any) string {
	v, ok := item["recommended_lora"]
	if !ok || v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	if m, ok := v.(map[string]any); ok {
		return strField(m, "name", "")
	}
	return ""
}

// ExtractPromptTexts 提取提示词中英文正文本，兼容无 prompt_zh 但包含 style/lyrics 的音乐条目。
func ExtractPromptTexts(item map[string]any) (promptZH, promptEN string) {
	promptZH = strings.TrimSpace(strField(item, "prompt_zh", strField(item, "prompt", "")))
	promptEN = strings.TrimSpace(strField(item, "prompt_en", ""))
	style := strings.TrimSpace(strField(item, "style", ""))
	lyrics := strings.TrimSpace(strField(item, "lyrics", ""))

	if promptZH == "" {
		switch {
		case style != "" && lyrics != "":
			promptZH = "【曲风】" + style + "\n\n" + lyrics
		case lyrics != "":
			promptZH = lyrics
		case style != "":
			promptZH = style
		case promptEN != "":
			promptZH = promptEN
		default:
			promptZH = strings.TrimSpace(strField(item, "title", ""))
		}
	}
	if promptEN == "" && style != "" {
		promptEN = style
	}
	return promptZH, promptEN
}
