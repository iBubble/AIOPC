package handlers_visual

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/ai-opc/opc-server/internal/srvor"
)

func TestDirectorTimelineNormalizationAndCatalogV2(t *testing.T) {
	// 1. 段内 0.000 连续覆盖正常通过
	okShots := []DirectorShot{
		{StartS: 0, EndS: 4.25, NarrativePurpose: "建立"},
		{StartS: 4.25, EndS: 10.0, NarrativePurpose: "转折"},
	}
	norm, shifted, err := NormalizeShotTimeline(okShots, 10, "SEG-01", 0)
	if err != nil || shifted || norm[0].ID != "SEG-01-SHOT-01" || norm[1].EndTimecode != "00:10.000" {
		t.Fatalf("正常 0.000 覆盖校验异常: shifted=%v err=%v norm=%+v", shifted, err, norm)
	}

	// 2. 整段累计时间偏移（第 2 段从 10.000 起算至 20.000）自动减 editStart 归零修正
	cumShots := []DirectorShot{
		{StartS: 10.0, EndS: 13.5, NarrativePurpose: "中景进入"},
		{StartS: 13.5, EndS: 20.0, NarrativePurpose: "英雄帧定格"},
	}
	normCum, shiftedCum, err := NormalizeShotTimeline(cumShots, 10, "SEG-02", 10.0)
	if err != nil || !shiftedCum || normCum[0].StartS != 0 || normCum[1].EndS != 10 {
		t.Fatalf("累计时间偏移归零修正失败: shifted=%v err=%v norm=%+v", shiftedCum, err, normCum)
	}

	// 3. 断档时间轴必须拒绝
	gapShots := []DirectorShot{{StartS: 0, EndS: 4}, {StartS: 5, EndS: 10}}
	if _, _, err := NormalizeShotTimeline(gapShots, 10, "SEG-01", 0); err == nil {
		t.Fatalf("断档镜头时间轴应报错")
	}

	// 4. ValidateAndNormalizeDirectorRecord 校验 story_beats 数量一致、source_ledger 隔离与 H3 修复
	rec := &directorScriptRecord{
		Title: "测试校验", H3Mode: H3ModeT2VA,
		StoryBeats: []any{map[string]any{"beat": "b1"}},
		Segments: []map[string]any{
			{
				"shots":        cumShots,
				"video_prompt": "integrated_multimodal_description: [Shot 1] Opening.\n\noverall_soundscape: rain\n\n[Shot 2] At 00:05.000, close-up.\n\nnon_diegetic_music: N/A",
			},
			{"shots": okShots, "video_prompt": "integrated_multimodal_description: [Shot 1] End.\n\noverall_soundscape: wind\n\nnon_diegetic_music: N/A"},
		},
	}
	ledger := []DirectorSourceLedgerItem{{ID: "SRC-1", Role: "ref", Origin: "case", Status: "study-only"}}
	rep := ValidateAndNormalizeDirectorRecord(rec, 2, 10, H3ModeT2VA, "brief", []string{"无文字水印"}, ledger)
	if rep.Valid || rep.StoryBeatsMatched {
		t.Fatalf("story_beats 数量不匹配 (1 vs 2) 不得判 Valid")
	}
	if len(rep.Warnings) == 0 || !strings.Contains(rep.Warnings[0], "study-only") {
		t.Fatalf("study-only 来源必须触发警告隔离: %+v", rep.Warnings)
	}

	// 5. 验证目录接口下发 5 原则 / 9 策略（7套商业+2套微表情与运镜） / 9 母版 / 8 标杆作品(5教学区) / 15 模板 / 49 来源
	env := newV2TestEnv(t, "ws_v2_dir_cat")
	defer env.closeFn()
	recT, envT := env.doJSON(t, http.MethodGet, "/api/v1/director/templates", nil)
	if recT.Code != http.StatusOK {
		t.Fatalf("GET /director/templates 失败: %d %s", recT.Code, recT.Body.String())
	}
	tData := envT.Data.(map[string]any)
	if len(tData["principles"].([]any)) != 5 || len(tData["ad_profiles"].([]any)) < 9 ||
		len(tData["production_templates"].([]any)) != 9 || len(tData["reference_templates"].([]any)) < 15 ||
		len(tData["research_sources"].([]any)) < 49 {
		t.Fatalf("目录数量未达标: principles=%d profiles=%d templates=%d refs=%d sources=%d",
			len(tData["principles"].([]any)), len(tData["ad_profiles"].([]any)),
			len(tData["production_templates"].([]any)), len(tData["reference_templates"].([]any)),
			len(tData["research_sources"].([]any)))
	}
	recW, envW := env.doJSON(t, http.MethodGet, "/api/v1/director/works", nil)
	if recW.Code != http.StatusOK {
		t.Fatalf("GET /director/works 失败: %d %s", recW.Code, recW.Body.String())
	}
	works := envW.Data.(map[string]any)["works"].([]any)
	if len(works) != 8 {
		t.Fatalf("标杆作品期望 8 套，实际 %d", len(works))
	}
	ts, _ := works[0].(map[string]any)["teaching_sections"].(map[string]any)
	for _, k := range []string{"learned", "adapt_guide", "sources", "generation_order", "segment_packs"} {
		if _, ok := ts[k]; !ok {
			t.Fatalf("标杆作品缺少教学区块 %s", k)
		}
	}
}

func TestDirectorGenerateTruncationAndRepairLoop(t *testing.T) {
	env := newV2TestEnv(t, "ws_v2_dir_gen")
	defer env.closeFn()

	makeValidPrompt := func(label string) string {
		return "integrated_multimodal_description: [Shot 1] " + label + " enters cleanly.\n\n[Shot 2] At 00:05.000, calm hero hold.\n\noverall_soundscape: Studio ambience.\n\nnon_diegetic_music: Minimalist synth."
	}
	goodResp, _ := json.Marshal(map[string]any{
		"title":           "智能耳机价值片",
		"creative_thesis": "以声音反差证明主动降噪",
		"hook_strategy":   "前2秒喧嚣地铁骤然静音",
		"story_beats": []map[string]any{
			{"segment_id": "SEG-01", "start_s": 0, "end_s": 10, "beat": "喧嚣引入", "goal": "建立噪音困局"},
			{"segment_id": "SEG-02", "start_s": 10, "end_s": 20, "beat": "佩戴静音", "goal": "实证降噪效果"},
		},
		"asset_bible": map[string]any{"characters": "通勤青年", "scenes": "地铁车厢"},
		"segments": []map[string]any{
			{
				"index": 1, "id": "SEG-01", "duration_s": 10,
				"shots":        []map[string]any{{"start_s": 0, "end_s": 5, "action": "entry"}, {"start_s": 5, "end_s": 10, "action": "reach"}},
				"video_prompt": makeValidPrompt("Commuter"),
			},
			{
				"index": 2, "id": "SEG-02", "duration_s": 10,
				// 故意使用累计偏移 10..15 / 15..20 验证 NormalizeShotTimeline 自动归零修正
				"shots":        []map[string]any{{"start_s": 10, "end_s": 15, "action": "wear"}, {"start_s": 15, "end_s": 20, "action": "calm"}},
				"video_prompt": makeValidPrompt("Hero"),
			},
		},
		"quality_checks": []string{"禁止杜撰分贝数字"},
	})
	badFirstResp, _ := json.Marshal(map[string]any{
		"title": "残缺首版",
		"story_beats": []map[string]any{
			{"segment_id": "SEG-01", "start_s": 0, "end_s": 10, "beat": "仅一段"},
		},
		"segments": []map[string]any{
			{"index": 1, "duration_s": 10, "shots": []map[string]any{{"start_s": 0, "end_s": 10}}, "video_prompt": makeValidPrompt("OnlyOne")},
		},
	})

	// 第 0 次返回 finish_reason="length" 触发 max_tokens 翻倍重试；第 1 次返回残缺首版触发二次自修；第 2 次返回带累计偏移的完整版
	env.onChat = func(idx int, req srvor.ChatRequest) (string, string, int) {
		switch idx {
		case 0:
			return `{"partial":`, "length", http.StatusOK
		case 1:
			return string(badFirstResp), "stop", http.StatusOK
		default:
			return string(goodResp), "stop", http.StatusOK
		}
	}
	rec, envResp := env.doJSON(t, http.MethodPost, "/api/v1/director/generate", map[string]any{
		"title":               "降噪耳机 20 秒大片",
		"creative_brief":      "地铁通勤戴上耳机瞬间进入纯净音乐空间",
		"creative_strategy":   "sensory_feature_metaphor",
		"production_template": "minimal-product-ad",
		"total_duration_sec":  20,
		"segment_duration_s":  10,
		"h3_mode":             "t2va",
		"strict_validation":   true,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /director/generate 二次自修后期望 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	data := envResp.Data.(map[string]any)
	vr := data["validation_report"].(map[string]any)
	if vr["valid"] != true || vr["truncation_retried"] != true || vr["repair_attempted"] != true || vr["repair_succeeded"] != true || vr["timeline_normalized"] != true {
		t.Fatalf("导演校验报告字段不符合预期: %+v", vr)
	}
	if data["creative_strategy"] != "sensory-feature-metaphor" {
		t.Fatalf("策略旧别名应归一化为 sensory-feature-metaphor，实际 %v", data["creative_strategy"])
	}
	env.mu.Lock()
	calls := append([]srvor.ChatRequest(nil), env.llmCalls...)
	env.mu.Unlock()
	if len(calls) != 3 || calls[1].MaxTokens <= calls[0].MaxTokens {
		t.Fatalf("期望 3 次 LLM 调用且截断后翻倍 max_tokens，实际 calls=%d", len(calls))
	}
	sysMsg, _ := calls[0].Messages[0].Content.(string)
	if !strings.Contains(sysMsg, "功能感官可视化") || !strings.Contains(sysMsg, "极简产品广告") {
		t.Fatalf("系统提示词未注入选中策略或母版正文: %s", sysMsg)
	}

	// strict_validation=true 时若二次仍失败必须返回 422
	env.onChat = func(idx int, req srvor.ChatRequest) (string, string, int) {
		return string(badFirstResp), "stop", http.StatusOK
	}
	recStrict, _ := env.doJSON(t, http.MethodPost, "/api/v1/director/generate", map[string]any{
		"title": "严格失败测试", "creative_brief": "两段必须一致", "total_duration_sec": 20, "strict_validation": true,
	})
	if recStrict.Code != http.StatusUnprocessableEntity {
		t.Fatalf("strict_validation 失败期望 422，实际 %d: %s", recStrict.Code, recStrict.Body.String())
	}
}
