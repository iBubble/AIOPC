package db

import (
	"os"
	"path/filepath"
	"strings"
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
	musicCount := 0
	for _, p := range prompts {
		if ExtractLoRAName(p) != "" {
			loraExtracted++
		}
		if strField(p, "sub_category", strField(p, "category", "")) == "" {
			t.Fatalf("提示词缺少分类字段: %+v", p["id"])
		}
		zh, en := ExtractPromptTexts(p)
		if zh == "" {
			t.Fatalf("提示词 %v 经 ExtractPromptTexts 提取后 prompt_zh 仍为空", p["id"])
		}
		if strField(p, "modality", "") == "music" {
			musicCount++
			if en == "" {
				t.Fatalf("音乐提示词 %v 经 ExtractPromptTexts 提取后 prompt_en(style) 为空", p["id"])
			}
		}
	}
	if musicCount < 11 {
		t.Fatalf("期望至少 11 条 music 音乐提示词，实际 %d", musicCount)
	}
	if loraExtracted == 0 {
		t.Fatalf("未能从对象型 recommended_lora 中提取任何 LoRA 名称")
	}

	// 3. 人体姿态结构 >= 44 种且全部具备棚拍高清实图 image_path（或兜底 svg_path）
	poses, err := ParsePoseStructuresFile(filepath.Join(assetsRoot, "catalog", "pose_structures.json"))
	if err != nil || len(poses) < 44 {
		t.Fatalf("解析 pose_structures.json 失败: count=%d err=%v", len(poses), err)
	}
	visualCount := 0
	for _, p := range poses {
		if strField(p, "image_path", "") != "" || strField(p, "svg_path", "") != "" {
			visualCount++
		}
	}
	if visualCount < 44 {
		t.Fatalf("期望全部 >=44 条姿态均具备 image_path 棚拍实图，实际 %d", visualCount)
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

	// 5. 口播模板总库（若已生成则校验 >= 24 套且无历史旧名称残留）
	tplFile := filepath.Join(assetsRoot, "templates", "talking_templates.json")
	if _, err := os.Stat(tplFile); err == nil {
		tpls, err := ParseTalkingTemplatesFile(tplFile)
		if err != nil || len(tpls) < 24 {
			t.Fatalf("解析 talking_templates.json 失败: count=%d err=%v", len(tpls), err)
		}
		var foundGlass bool
		for _, tpl := range tpls {
			if strField(tpl, "id", "") == "glass_star_orbit" {
				foundGlass = true
				name := strField(tpl, "name", "")
				sampleTitle := strField(tpl, "sample_title", "")
				if name != "流光环绕口播" || strings.Contains(name, "玻璃星轨") || strings.Contains(sampleTitle, "玻璃星轨") {
					t.Fatalf("glass_star_orbit 文案未完成清洗: name=%q sample_title=%q", name, sampleTitle)
				}
			}
		}
		if !foundGlass {
			t.Fatalf("talking_templates.json 缺少 glass_star_orbit 条目")
		}
	}

	// 6. 验证真实盘上 motion_templates.json (12 条 = 6 白模 + 6 深度) 与 director_packs.json (6 套示范包) 及 director_works.json (8 套)
	if got := normalizeSeedOutputURL("output/motion_templates/wm_01.mp4"); got != "/output/motion_templates/wm_01.mp4" {
		t.Fatalf("normalizeSeedOutputURL 异常: %q", got)
	}
	mtFile := filepath.Join(assetsRoot, "catalog", "motion_templates.json")
	mts, err := ParseMotionTemplatesFile(mtFile)
	if err != nil || len(mts) != 12 {
		t.Fatalf("解析真实 motion_templates.json 期望 12 条，实际 count=%d err=%v", len(mts), err)
	}
	wmCnt, depthCnt := 0, 0
	for _, mt := range mts {
		tp := strField(mt, "template_type", strField(mt, "kind", ""))
		if tp == "white_model" {
			wmCnt++
		} else if tp == "depth" {
			depthCnt++
		}
		if strField(mt, "video_path", "") == "" || strField(mt, "thumbnail_path", "") == "" {
			t.Fatalf("动作模板 %v 缺少 video_path 或 thumbnail_path", mt["id"])
		}
	}
	if wmCnt != 6 || depthCnt != 6 {
		t.Fatalf("motion_templates.json 期望 6 白模 + 6 深度，实际 wm=%d depth=%d", wmCnt, depthCnt)
	}

	dpFile := filepath.Join(assetsRoot, "catalog", "director_packs.json")
	dps, err := ParseDirectorPacksFile(dpFile)
	if err != nil || len(dps) != 6 {
		t.Fatalf("解析真实 director_packs.json 期望 6 套，实际 count=%d err=%v", len(dps), err)
	}
	for _, dp := range dps {
		if strField(dp, "name", "") == "" || strField(dp, "workflow_id", "") == "" {
			t.Fatalf("示范导演包 %v 缺少 name 或 workflow_id", dp["id"])
		}
	}

	dwRaw, err := os.ReadFile(filepath.Join(assetsRoot, "catalog", "director_works.json"))
	if err != nil {
		t.Fatalf("读取真实 director_works.json 失败: %v", err)
	}
	dws, err := ParseSeedSlice(dwRaw, "works", "items")
	if err != nil || len(dws) != 8 {
		t.Fatalf("解析真实 director_works.json 期望 8 套，实际 count=%d err=%v", len(dws), err)
	}
	for _, dw := range dws {
		if strField(dw, "cover_image", "") == "" || strField(dw, "linked_script_id", "") == "" {
			t.Fatalf("标杆作品 %v 缺少 cover_image 或 linked_script_id", dw["id"])
		}
	}

	// 7. 验证真实盘上 prompt_craft_library.json >= 500 条且覆盖全部 7 大技能域
	craftFile := filepath.Join(assetsRoot, "catalog", "prompt_craft_library.json")
	craftItems, err := ParsePromptCraftFile(craftFile)
	if err != nil || len(craftItems) < 500 {
		t.Fatalf("解析 prompt_craft_library.json 失败: count=%d err=%v", len(craftItems), err)
	}
	seenDomains := map[string]int{}
	for _, ci := range craftItems {
		dom := strField(ci, "domain", "")
		if dom == "" || strField(ci, "title", "") == "" {
			t.Fatalf("技法条目缺少 domain 或 title: %+v", ci["id"])
		}
		seenDomains[dom]++
	}
	for _, reqDom := range []string{"emotion_arc", "expression", "action_closeup", "camera_movement", "cinema_style", "performance_rule", "new_media_skill"} {
		if seenDomains[reqDom] == 0 {
			t.Fatalf("prompt_craft_library.json 缺少技能域 %s", reqDom)
		}
	}
	if seenDomains["expression"] != 101 {
		t.Fatalf("期望 expression 域恰好 101 条，实际 %d", seenDomains["expression"])
	}
	for _, ci := range craftItems {
		if strField(ci, "domain", "") != "expression" {
			continue
		}
		if strField(ci, "negative_prompt", "") == "表情自然克制，无五官崩坏或过度夸张变形" || strField(ci, "negative_prompt", "") == "" {
			t.Fatalf("表情 %v 仍使用无效或空 negative_prompt", ci["id"])
		}
		meta, _ := ci["meta"].(map[string]any)
		if rev, _ := meta["catalog_revision"].(string); rev != "expr_facs_v2" {
			t.Fatalf("表情 %v 缺少 expr_facs_v2 升级标记", ci["id"])
		}
		if vis, _ := meta["visual_edit_zh"].(string); strings.TrimSpace(vis) == "" {
			t.Fatalf("表情 %v 缺少 meta.visual_edit_zh", ci["id"])
		}
		if strField(ci, "id", "") == "craft_expr_101" && strings.Contains(strField(ci, "summary", ""), "这一部分解决") {
			t.Fatalf("craft_expr_101 summary 仍含脏后缀")
		}
	}
}
