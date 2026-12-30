package handlers_visual

import (
	"context"
	"encoding/base64"
	"net/http"
	"strings"
	"testing"

	"github.com/ai-opc/opc-server/internal/srvor"
)

func TestH3FiveModesValidationAndDeterministicRepair(t *testing.T) {
	// 1. 5 模式归一化与参考图张数严格校验（含 l2va）
	cases := []struct {
		raw      string
		expected string
		validCnt int
		badCnt   int
	}{
		{"t2v", H3ModeT2VA, 0, 10},
		{"i2va", H3ModeI2VA, 1, 2},
		{"fl2v", H3ModeFL2VA, 2, 1},
		{"l2v", H3ModeL2VA, 1, 0},
		{"r2v", H3ModeRef2VA, 3, 1},
	}
	for _, tc := range cases {
		if got := NormalizeH3Mode(tc.raw); got != tc.expected {
			t.Fatalf("NormalizeH3Mode(%q)=%q, 期望 %q", tc.raw, got, tc.expected)
		}
		if err := ValidateH3ReferenceCount(tc.expected, tc.validCnt); err != nil {
			t.Fatalf("模式 %s 合法图数 %d 校验失败: %v", tc.expected, tc.validCnt, err)
		}
		if err := ValidateH3ReferenceCount(tc.expected, tc.badCnt); err == nil {
			t.Fatalf("模式 %s 非法图数 %d 应当报错", tc.expected, tc.badCnt)
		}
	}

	// 2. 确定性自修：抽回误写入 sound/music 段的 [Shot N]、移除 Shot 1 时间戳、递增校准切点、补全 l2va 对齐首句
	brokenL2VA := "```text\nintegrated_multimodal_description: [Shot 1] At 00:00.000, a runner steps onto the wet bridge with <d>[Chinese] 我来了</d>.\n" +
		"overall_soundscape: Footsteps on wet asphalt.\n[Shot 2] At 00:12.000, slow push-in as she turns toward the final lamp.\n" +
		"non_diegetic_music: Subtle piano pulse.\n[Shot 3] At 00:02.000, hero hold at the railing.\n```"
	repaired := RepairH3RewriteOutput(brokenL2VA, H3ModeL2VA, 8, "桥上回眸")
	validated, err := ValidateH3Structure(repaired, H3ModeL2VA, 8)
	if err != nil {
		t.Fatalf("l2va 确定性自修后应通过强校验，实际错误: %v\n内容:\n%s", err, repaired)
	}
	sec := ParseH3StructuredSections(validated, H3ModeL2VA)
	if !strings.Contains(sec.AlignmentLine, "<Picture 1> (from [Shot 3]) aligns with the 8.00-second mark") {
		t.Fatalf("l2va 对齐首句错误: %q", sec.AlignmentLine)
	}
	if len(sec.Shots) != 3 || sec.Shots[0].Timestamp != "" || !(sec.Shots[1].AtSec < sec.Shots[2].AtSec && sec.Shots[2].AtSec < 8.0) {
		t.Fatalf("l2va 镜头时间归一化失败: %+v", sec.Shots)
	}
	if strings.Contains(sec.OverallSoundscape, "[Shot") || strings.Contains(sec.NonDiegeticMusic, "[Shot") {
		t.Fatalf("sound/music 中仍残留 [Shot N]: sound=%q music=%q", sec.OverallSoundscape, sec.NonDiegeticMusic)
	}
	if len(sec.DialogueTags) != 1 || sec.DialogueTags[0] != "<d>[Chinese] 我来了</d>" {
		t.Fatalf("原语言对白标签解析异常: %+v", sec.DialogueTags)
	}

	// 3. 验证 t2va / i2va / fl2va / ref2va 其余 4 种模式字段顺序、确定性修复与未闭合 <d> 拦截
	for _, mode := range []string{H3ModeT2VA, H3ModeI2VA, H3ModeFL2VA} {
		raw := "integrated_multimodal_description: [Shot 1] Opening frame holds.\n\noverall_soundscape: Wind.\n\n[Shot 2] 00:09.000 Push in gently.\n\nnon_diegetic_music: Warm cello."
		rep := RepairH3RewriteOutput(raw, mode, 8, "fallback")
		if _, err := ValidateH3Structure(rep, mode, 8); err != nil {
			t.Fatalf("模式 %s 确定性修复后校验失败: %v\n%s", mode, err, rep)
		}
	}
	refRaw := "subject_definitions: <Subject 1> courier.\nsummary: [Ref2VA] courier enters studio.\nretention_analysis: Hook 0-2s.\n" +
		"detailed_description: [Shot 1] At 00:00.000, courier enters.\noverall_soundscape: Doorbell.\n[Shot 2] At 00:15.000, hands over parcel.\nnon_diegetic_music: Light marimba."
	repRef := RepairH3RewriteOutput(refRaw, H3ModeRef2VA, 8, "courier")
	if _, err := ValidateH3Structure(repRef, H3ModeRef2VA, 8); err != nil {
		t.Fatalf("ref2va 确定性修复后校验失败: %v\n%s", err, repRef)
	}
	if _, err := ValidateH3Structure("integrated_multimodal_description: [Shot 1] Hi <d>[English] hello.\n\noverall_soundscape: room tone\n\nnon_diegetic_music: N/A", H3ModeT2VA, 6); err == nil {
		t.Fatalf("未闭合 <d> 对白标签必须校验失败")
	}
}

func TestH3PromptRewriteEndpointSelfRepairAndAdProfile(t *testing.T) {
	env := newV2TestEnv(t, "ws_v2_h3")
	defer env.closeFn()

	ctx := context.Background()
	refImg, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "image", "upload", "end.png", "image/png", "", "", makeOpaqueRGBPNG(t, 64, 48), nil)

	// 1. l2va 缺图必须被 400 拒绝
	recBadCnt, _ := env.doJSON(t, http.MethodPost, "/api/v1/prompts/h3-rewrite", map[string]any{
		"requirement": "尾帧定格产品", "mode": "l2va", "duration": 8,
	})
	if recBadCnt.Code != http.StatusBadRequest {
		t.Fatalf("l2va 缺图期望 400，实际 %d: %s", recBadCnt.Code, recBadCnt.Body.String())
	}

	// 2. l2va + 1图 + 旧别名广告策略 -> 首轮返回未闭合 <d> 触发 LLM 二次重写自修闭环
	env.onChat = func(idx int, req srvor.ChatRequest) (string, string, int) {
		if idx == 0 {
			return "integrated_multimodal_description: [Shot 1] Hero enters <d>[Chinese] 等我.\n\noverall_soundscape: rain\n\nnon_diegetic_music: piano", "stop", http.StatusOK
		}
		return "How the reference pictures align with the target video — <Picture 1> (from [Shot 2]) aligns with the 8.00-second mark of the target video.\n\n" +
			"integrated_multimodal_description: [Shot 1] Hero walks into the rain saying <d>[Chinese] 等我</d>.\n\n" +
			"[Shot 2] At 00:04.200, slow push-in reveals the warm storefront.\n\n" +
			"overall_soundscape: Raindrops and gentle footsteps.\n\nnon_diegetic_music: Warm acoustic piano.", "stop", http.StatusOK
	}
	recOK, envOK := env.doJSON(t, http.MethodPost, "/api/v1/prompts/h3-rewrite", map[string]any{
		"requirement":         "雨夜奔赴终点招牌",
		"mode":                "l2va",
		"duration":            8,
		"creative_profile_id": "thai_emotional_twist",
		"reference_asset_ids": []string{refImg.ID},
	})
	if recOK.Code != http.StatusOK {
		t.Fatalf("POST /prompts/h3-rewrite 失败: %d %s", recOK.Code, recOK.Body.String())
	}
	data := envOK.Data.(map[string]any)
	if data["mode"] != H3ModeL2VA || data["creative_profile_id"] != "thai-emotional-turn" {
		t.Fatalf("模式或广告策略映射异常: mode=%v profile=%v", data["mode"], data["creative_profile_id"])
	}
	rep := data["validation_report"].(map[string]any)
	if rep["valid"] != true || toInt(rep["repair_attempts"]) != 2 {
		t.Fatalf("期望二次自修通过 (repair_attempts=2): %+v", rep)
	}
	// 验证首轮携带策略正文与 VLM 图片、二轮携带报错信息
	env.mu.Lock()
	calls := append([]srvor.ChatRequest(nil), env.llmCalls...)
	env.mu.Unlock()
	if len(calls) != 2 {
		t.Fatalf("期望调用 LLM 2 次，实际 %d", len(calls))
	}
	assertImageURLDetail := func(msgContent any, wantCount int) {
		t.Helper()
		contentParts, ok := msgContent.([]any)
		if !ok {
			t.Fatalf("期望多模态 []any 内容，实际 %T", msgContent)
		}
		imgCount := 0
		for _, rawPart := range contentParts {
			part, _ := rawPart.(map[string]any)
			if part["type"] != "image_url" {
				continue
			}
			imgCount++
			imgObj, _ := part["image_url"].(map[string]any)
			detail, _ := imgObj["detail"].(string)
			if detail != "auto" {
				t.Fatalf("image_url.detail 期望为 auto，实际 %q", detail)
			}
		}
		if imgCount != wantCount {
			t.Fatalf("期望携带 %d 张 image_url 参考图，实际 %d 张", wantCount, imgCount)
		}
	}

	parts, okParts := calls[0].Messages[1].Content.([]any)
	if !okParts || len(parts) < 2 {
		t.Fatalf("VLM 多模态参考图未随 user message 发送: %T", calls[0].Messages[1].Content)
	}
	assertImageURLDetail(calls[0].Messages[1].Content, 1)
	firstPromptText, _ := parts[0].(map[string]any)["text"].(string)
	if !strings.Contains(firstPromptText, "泰式情感反转") {
		t.Fatalf("creative_profile_id 广告策略正文未注入指令: %s", firstPromptText)
	}
	retryParts, _ := calls[1].Messages[1].Content.([]any)
	retryText, _ := retryParts[0].(map[string]any)["text"].(string)
	if !strings.Contains(retryText, "未成对闭合") {
		t.Fatalf("二次自修提示词未附带具体报错信息: %s", retryText)
	}

	// 3. ref2va 二次自修仍缺字段时应返 422 且返回 validation_report，同时验证多图 detail 参数合法
	env.mu.Lock()
	env.llmCalls = nil
	env.mu.Unlock()
	env.onChat = func(idx int, req srvor.ChatRequest) (string, string, int) {
		return "only raw plain text without ref2va fields", "stop", http.StatusOK
	}
	b64 := "data:image/png;base64," + base64.StdEncoding.EncodeToString(makeOpaqueRGBPNG(t, 32, 32))
	recFail, _ := env.doJSON(t, http.MethodPost, "/api/v1/prompts/h3-rewrite", map[string]any{
		"requirement": "多图参考测试",
		"mode":        "ref2va",
		"duration":    8,
		"references":  []map[string]any{{"name": "A", "image": b64}, {"name": "B", "image": b64}},
	})
	if recFail.Code != http.StatusUnprocessableEntity {
		t.Fatalf("ref2va 结构持续失败期望 422，实际 %d %s", recFail.Code, recFail.Body.String())
	}
	env.mu.Lock()
	refCalls := append([]srvor.ChatRequest(nil), env.llmCalls...)
	env.mu.Unlock()
	if len(refCalls) < 1 {
		t.Fatalf("ref2va 首轮调用未被记录")
	}
	assertImageURLDetail(refCalls[0].Messages[1].Content, 2)
}

func TestH3PromptCraftGuidanceAndNewProfiles(t *testing.T) {
	env := newV2TestEnv(t, "ws_v2_craft")
	defer env.closeFn()

	env.onChat = func(idx int, req srvor.ChatRequest) (string, string, int) {
		return "integrated_multimodal_description: [Shot 1] Close-up in rain light as inner brow lifts slightly and throat swallows softly.\n\noverall_soundscape: Soft rain tapping on glass.\n\nnon_diegetic_music: Sparse solo cello.", "stop", http.StatusOK
	}

	rec, envResp := env.doJSON(t, http.MethodPost, "/api/v1/videos/ai-write", map[string]any{
		"idea":                "雨夜收到消息却强装镇定",
		"mode":                "t2va",
		"duration_sec":        8,
		"creative_profile_id": "micro-expression-drama",
		"emotion_arc_id":      "craft_arc_001",
		"camera_craft_id":     "craft_cam_001",
		"three_axis":          map[string]int{"pressure": 5, "amplitude": 2, "control": 5},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /videos/ai-write 失败: %d %s", rec.Code, rec.Body.String())
	}
	data := envResp.Data.(map[string]any)
	if data["creative_profile_id"] != "micro-expression-drama" {
		t.Fatalf("期望命中 micro-expression-drama，实际 %v", data["creative_profile_id"])
	}
	env.mu.Lock()
	calls := append([]srvor.ChatRequest(nil), env.llmCalls...)
	env.mu.Unlock()
	if len(calls) != 1 {
		t.Fatalf("期望调用 LLM 1 次，实际 %d", len(calls))
	}
	userPrompt, _ := calls[0].Messages[1].Content.(string)
	for _, needle := range []string{"真人感微表情表演", "Internal Pressure 5/5", "Selected Emotion Arc", "Selected Camera Craft"} {
		if !strings.Contains(userPrompt, needle) {
			t.Fatalf("AI 写作请求未注入 %q:\n%s", needle, userPrompt)
		}
	}
}
