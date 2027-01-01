package handlers_visual

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/config"
	"github.com/ai-opc/opc-server/internal/srvor"
)

func TestImageEditExpressionColdSmirkDiffCheckAndCache(t *testing.T) {
	resetExpressionVLMCacheForTest()
	defer resetExpressionVLMCacheForTest()

	env := newV2TestEnv(t, "ws_expr_cold_smirk")
	defer env.closeFn()
	env.deps.Config.AssetsDir = "../../../../../assets"

	subjSaved, err := saveAndRegisterAsset(
		context.Background(), env.deps, env.wsID, "usr_expr_test",
		"image", "upload", "Gemini_Generated_Image_o65rumo65rumo(6).png", "image/png", "", "image_ref",
		makeOpaqueRGBPNG(t, 64, 64), nil,
	)
	if err != nil {
		t.Fatalf("创建主体测试图失败: %v", err)
	}

	sampleB64 := base64.StdEncoding.EncodeToString(makeOpaqueRGBPNG(t, 64, 64))
	var vlmSourceCalls, vlmVerifyCalls atomic.Int32
	var mu sync.Mutex
	editCalls := []map[string]string{}

	mockSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/chat/completions":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			raw, _ := json.Marshal(body)
			if strings.Contains(string(raw), "当前五官表情") {
				vlmSourceCalls.Add(1)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"choices": []map[string]any{{"message": map[string]any{
						"content": `{"current_expression":"灿烂露齿微笑","mouth_state":"露齿大笑","eye_state":"弯眼带笑","has_smile":true,"teeth_visible":true}`,
					}}},
				})
				return
			}
			c := vlmVerifyCalls.Add(1)
			if c == 1 {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"choices": []map[string]any{{"message": map[string]any{
						"content": `{"ok":false,"detected_expression":"露齿甜美微笑","issue":"依然露出牙齿微笑","fix_prompt":"彻底闭紧双唇不露牙齿，抹平苹果肌，仅单侧嘴角极轻微冷笑上勾","extra_negative":"甜美露齿笑"}`,
					}}},
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []map[string]any{{"message": map[string]any{
					"content": `{"ok":true,"detected_expression":"冷笑","issue":"","fix_prompt":"","extra_negative":""}`,
				}}},
			})
		case "/v1/images/edits":
			_ = r.ParseMultipartForm(32 << 20)
			mu.Lock()
			editCalls = append(editCalls, map[string]string{
				"prompt":          r.FormValue("prompt"),
				"negative_prompt": r.FormValue("negative_prompt"),
			})
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"output_format": "png",
				"data":          []map[string]any{{"b64_json": sampleB64}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockSrv.Close()
	env.deps.SRVOR = srvor.NewClient(config.SRVORConfig{I2IURL: mockSrv.URL, LLMURL: mockSrv.URL})

	reqBody := map[string]any{
		"prompt":              "@[image:" + subjSaved.ID + "|图1·Gemini_Generated_Image_o65rumo65rumo(6).png] 冷笑，愤世嫉俗的笑容，毫无幽默感的笑，令人不寒而栗的注视",
		"reference_asset_ids": []string{subjSaved.ID},
		"aspect_ratio":        "3:4",
		"n":                   1,
		"sync":                true,
	}
	rec1, resp1 := env.doJSON(t, http.MethodPost, "/api/v1/images/edit", reqBody)
	if rec1.Code != http.StatusOK || resp1.Code != 0 {
		t.Fatalf("首次冷笑编辑失败: code=%d body=%s", rec1.Code, rec1.Body.String())
	}
	rec2, resp2 := env.doJSON(t, http.MethodPost, "/api/v1/images/edit", reqBody)
	if rec2.Code != http.StatusOK || resp2.Code != 0 {
		t.Fatalf("二次冷笑编辑失败: code=%d body=%s", rec2.Code, rec2.Body.String())
	}

	if vlmSourceCalls.Load() != 1 || vlmVerifyCalls.Load() != 2 {
		t.Fatalf("期望原图表情读图 1 次(二次命中缓存) + 成图校验 2 次，实际 source=%d verify=%d", vlmSourceCalls.Load(), vlmVerifyCalls.Load())
	}
	mu.Lock()
	defer mu.Unlock()
	if len(editCalls) != 3 {
		t.Fatalf("期望第 1 轮触发自检重绘(2 次) + 第 2 轮校验通过(1 次)=共 3 次编辑，实际 %d", len(editCalls))
	}
	p0, neg0 := editCalls[0]["prompt"], editCalls[0]["negative_prompt"]
	for _, bad := range []string{"Gemini_Generated_Image", ".png", "愤世嫉俗的笑容", "毫无幽默感的笑"} {
		if strings.Contains(p0, bad) {
			t.Fatalf("提示词应去除乱码文件名与旧冲突文学短语 %q，实际: %s", bad, p0)
		}
	}
	for _, want := range []string{"【面部表情精修】", "【原图表情差分修正】", "彻底消除原图露出的牙齿", "【目标五官肌肉形态】", "【身份与画面锁死】"} {
		if !strings.Contains(p0, want) {
			t.Fatalf("期望提示词包含 %q，实际: %s", want, p0)
		}
	}
	if !strings.Contains(neg0, "露齿大笑") || !strings.Contains(neg0, "灿烂微笑") {
		t.Fatalf("期望负向词包含露齿大笑/灿烂微笑排除，实际: %s", neg0)
	}
	if !strings.Contains(editCalls[1]["prompt"], "【最高优先级表情纠错：") || !strings.Contains(editCalls[1]["negative_prompt"], "甜美露齿笑") {
		t.Fatalf("纠错重绘轮应带上最高优先级表情纠错与额外负向词，实际 prompt=%s neg=%s", editCalls[1]["prompt"], editCalls[1]["negative_prompt"])
	}
}


func TestImageEditExpressionVLMFailDegradesAndCraftIDsWithPose(t *testing.T) {
	common.ResetReferenceGalleryMemForTest()
	defer common.ResetReferenceGalleryMemForTest()
	resetPoseVLMAnatomyCacheForTest()
	defer resetPoseVLMAnatomyCacheForTest()
	resetExpressionVLMCacheForTest()
	defer resetExpressionVLMCacheForTest()
	t.Setenv("OPC_REFERENCE_GALLERY_DIR", t.TempDir())

	env := newV2TestEnv(t, "ws_expr_fail_and_pose")
	defer env.closeFn()
	env.deps.Config.AssetsDir = "../../../../../assets"
	subjID, poseID := setupPoseTestGalleryAndAssets(t, env)

	sampleB64 := base64.StdEncoding.EncodeToString(makeOpaqueRGBPNG(t, 64, 64))
	var gotPrompt, gotNeg string
	mockSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/chat/completions":
			http.Error(w, "vlm timeout", http.StatusInternalServerError)
		case "/v1/images/edits":
			_ = r.ParseMultipartForm(32 << 20)
			gotPrompt = r.FormValue("prompt")
			gotNeg = r.FormValue("negative_prompt")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"output_format": "png",
				"data":          []map[string]any{{"b64_json": sampleB64}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockSrv.Close()
	env.deps.SRVOR = srvor.NewClient(config.SRVORConfig{I2IURL: mockSrv.URL, LLMURL: mockSrv.URL})

	rec, resp := env.doJSON(t, http.MethodPost, "/api/v1/images/edit", map[string]any{
		"prompt":              "@[image:" + subjID + "|图1·主体.png] 摆出@[character:" + poseID + "|图2·俯卧・抬腿 · 正面] 并带傲然神情",
		"reference_asset_ids": []string{subjID, poseID},
		"craft_item_ids":      []string{"craft_expr_068"},
		"n":                   1,
		"sync":                true,
	})
	if rec.Code != http.StatusOK || resp.Code != 0 {
		t.Fatalf("VLM 异常时应优雅降级放行，实际 code=%d body=%s", rec.Code, rec.Body.String())
	}
	for _, want := range []string{"【多图角色分工】", "【严禁白模融合】", "【面部表情精修】", "轻蔑", "【目标五官肌肉形态】"} {
		if !strings.Contains(gotPrompt, want) {
			t.Fatalf("复合编辑应包含 %q，实际: %s", want, gotPrompt)
		}
	}
	if !strings.Contains(gotNeg, "露齿大笑") || !strings.Contains(gotNeg, "白色人偶") {
		t.Fatalf("复合负向词应合并表情与防白模约束，实际: %s", gotNeg)
	}
}
