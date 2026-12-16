package db

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSeedHelpersNoNullJSONAndDurationExtraction(t *testing.T) {
	if got := marshalJSONOrDefault(nil, "{}"); got != "{}" {
		t.Fatalf("nil map 期望 {}，实际 %s", got)
	}
	if got := marshalJSONOrDefault(nil, "[]"); got != "[]" {
		t.Fatalf("nil slice 期望 []，实际 %s", got)
	}
	var nilSlice []string
	if got := marshalJSONOrDefault(nilSlice, "[]"); got != "[]" {
		t.Fatalf("typed nil slice 期望 []，实际 %s", got)
	}

	item := map[string]any{"duration_s": float64(30), "segment_duration_s": float64(10)}
	if d := intField(item, []string{"total_duration_sec", "duration_s", "total_sec"}, 20); d != 30 {
		t.Fatalf("期望提取总时长 30，实际 %d", d)
	}
	if s := intField(item, []string{"segment_duration_sec", "segment_duration_s", "segment_sec"}, 8); s != 10 {
		t.Fatalf("期望提取单段时长 10，实际 %d", s)
	}
}

func TestParseRealDiskSeedAssets(t *testing.T) {
	assetsRoot := filepath.Join("..", "..", "..", "assets")
	if _, err := os.Stat(assetsRoot); err != nil {
		t.Skip("本地未发现 assets 目录，跳过真实资产解析验证")
	}

	// 1. 导演分镜脚本 >= 32 套且时长与非空 JSON 正常
	scripts, err := ParseDirectorScriptsFile(filepath.Join(assetsRoot, "catalog", "director_scripts.json"))
	if err != nil || len(scripts) < 32 {
		t.Fatalf("解析 director_scripts.json 失败: count=%d err=%v", len(scripts), err)
	}
	if dur := intField(scripts[0], []string{"total_duration_sec", "duration_s", "total_sec"}, 0); dur <= 0 {
		t.Fatalf("导演脚本首条未能提取时长: %+v", scripts[0])
	}

	// 2. 大师提示词 >= 88 条且对象型 recommended_lora 与 sub_category 正常提取
	prompts, err := ParsePromptLibraryFile(filepath.Join(assetsRoot, "catalog", "prompt_library.json"))
	if err != nil || len(prompts) < 88 {
		t.Fatalf("解析 prompt_library.json 失败: count=%d err=%v", len(prompts), err)
	}
	loraExtracted := 0
	for _, p := range prompts {
		if ExtractLoRAName(p) != "" {
			loraExtracted++
		}
		if strField(p, "sub_category", strField(p, "category", "")) == "" {
			t.Fatalf("提示词缺少分类字段: %+v", p["id"])
		}
	}
	if loraExtracted == 0 {
		t.Fatalf("未能从对象型 recommended_lora 中提取任何 LoRA 名称")
	}

	// 3. 人体姿态结构 >= 44 种且含 svg_path
	poses, err := ParsePoseStructuresFile(filepath.Join(assetsRoot, "catalog", "pose_structures.json"))
	if err != nil || len(poses) < 44 {
		t.Fatalf("解析 pose_structures.json 失败: count=%d err=%v", len(poses), err)
	}
	svgCount := 0
	for _, p := range poses {
		if strField(p, "svg_path", "") != "" {
			svgCount++
		}
	}
	if svgCount < 16 {
		t.Fatalf("期望至少 16 条带 svg_path 姿态，实际 %d", svgCount)
	}

	// 4. 4 份角色/主播/服装/姿态实图清单（合计 >= 48 张实图含 multiview_demo）
	totalImages := 0
	for _, f := range []string{"avatars.json", "portraits.json", "outfits.json", "poses.json"} {
		items, mv, err := ParseCharacterFile(filepath.Join(assetsRoot, "characters", f))
		if err != nil || len(items) == 0 {
			t.Fatalf("解析 characters/%s 失败: count=%d err=%v", f, len(items), err)
		}
		totalImages += len(items) + mv
	}
	if totalImages < 48 {
		t.Fatalf("角色/服装/姿态/主播/多视角实图总数期望 >= 48，实际 %d", totalImages)
	}

	// 5. 口播模板总库（若已生成则校验 >= 24 套）
	tplFile := filepath.Join(assetsRoot, "templates", "talking_templates.json")
	if _, err := os.Stat(tplFile); err == nil {
		tpls, err := ParseTalkingTemplatesFile(tplFile)
		if err != nil || len(tpls) < 24 {
			t.Fatalf("解析 talking_templates.json 失败: count=%d err=%v", len(tpls), err)
		}
	}
}
