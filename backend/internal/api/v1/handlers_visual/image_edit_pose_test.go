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

func setupPoseTestGalleryAndAssets(t *testing.T, env *v2TestEnv) (subjectAssetID, poseAssetID string) {
	t.Helper()
	posePNG := makeOpaqueRGBPNG(t, 64, 48)
	poseMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(posePNG)
	}))
	t.Cleanup(poseMock.Close)
	setRefGalleryOriginForTest("https://ai-pose-gallery.pages.dev", poseMock.URL)
	t.Cleanup(func() { setRefGalleryOriginForTest("https://ai-pose-gallery.pages.dev", "") })

	recSave, envSave := env.doJSON(t, http.MethodPost, "/api/v1/characters/gallery/save", map[string]any{
		"id": "pose:full_single_P051", "angle": "front", "save_as_asset": true,
	})
	if recSave.Code != http.StatusOK {
		t.Fatalf("保存参考姿势失败: code=%d body=%s", recSave.Code, recSave.Body.String())
	}
	sd := envSave.Data.(map[string]any)
	poseAssetID, _ = sd["asset_id"].(string)
	if poseAssetID == "" {
		t.Fatalf("保存姿势未返回 asset_id: %+v", sd)
	}

	subjSaved, err := saveAndRegisterAsset(
		context.Background(), env.deps, env.wsID, "usr_pose_test",
		"image", "upload", "Gemini_Generated_Image_raw (1).png", "image/png", "", "image_ref",
		makeOpaqueRGBPNG(t, 48, 64), nil,
	)
	if err != nil {
		t.Fatalf("保存主体测试图失败: %v", err)
	}
	return subjSaved.ID, poseAssetID
}

func TestLoadCharacterImageAndDescMatchesByAssetID(t *testing.T) {
	common.ResetReferenceGalleryMemForTest()
	defer common.ResetReferenceGalleryMemForTest()
	t.Setenv("OPC_REFERENCE_GALLERY_DIR", t.TempDir())

	env := newV2TestEnv(t, "ws_pose_asset_lookup")
	defer env.closeFn()

	_, poseAssetID := setupPoseTestGalleryAndAssets(t, env)
	fp, desc, err := loadCharacterImageAndDesc(context.Background(), env.deps, env.wsID, poseAssetID)
	if err != nil || len(fp.Data) == 0 {
		t.Fatalf("期望按 asset_id=%s 反查 character_catalog 成功，实际 err=%v len=%d", poseAssetID, err, len(fp.Data))
	}
	if !strings.Contains(desc, "俯卧・抬腿") {
		t.Fatalf("期望返回对应姿势描述，实际: %q", desc)
	}
}

func TestImageEditWithPoseCallsVLMOnceCachesAndBuildsRolePrompt(t *testing.T) {
	common.ResetReferenceGalleryMemForTest()
	defer common.ResetReferenceGalleryMemForTest()
	resetPoseVLMAnatomyCacheForTest()
	defer resetPoseVLMAnatomyCacheForTest()
	t.Setenv("OPC_REFERENCE_GALLERY_DIR", t.TempDir())

	env := newV2TestEnv(t, "ws_pose_vlm_cache")
	defer env.closeFn()
	subjID, poseID := setupPoseTestGalleryAndAssets(t, env)

	sampleB64 := base64.StdEncoding.EncodeToString(makeOpaqueRGBPNG(t, 64, 64))
	var vlmCalls atomic.Int32
	var vlmHasImg atomic.Bool
	var mu sync.Mutex
	editCalls := []map[string]string{}

	mockSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/chat/completions":
			vlmCalls.Add(1)
			var reqBody map[string]any
			_ = json.NewDecoder(r.Body).Decode(&reqBody)
			if raw, _ := json.Marshal(reqBody); strings.Contains(string(raw), "data:image/") {
				vlmHasImg.Store(true)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []map[string]any{{
					"message": map[string]any{
						"content": "正面平视视角，人物俯卧于暗色平面，双肘撑地抬起上半身，头肩正面朝向镜头，双膝弯曲小腿向上轻抬并位于躯干后景遮挡之后。",
					},
				}},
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

	body := map[string]any{
		"prompt":              "@[image:" + subjID + "|图1·Gemini_Generated_Image_raw (1).png] 做出@[character:" + poseID + "|图2·俯卧・抬腿 · 正面] 姿势",
		"reference_asset_ids": []string{subjID, poseID},
		"aspect_ratio":        "3:4",
		"n":                   1,
		"sync":                true,
	}
	rec1, resp1 := env.doJSON(t, http.MethodPost, "/api/v1/images/edit", body)
	if rec1.Code != http.StatusOK || resp1.Code != 0 {
		t.Fatalf("首次带姿势编辑失败: code=%d body=%s", rec1.Code, rec1.Body.String())
	}
	rec2, resp2 := env.doJSON(t, http.MethodPost, "/api/v1/images/edit", body)
	if rec2.Code != http.StatusOK || resp2.Code != 0 {
		t.Fatalf("二次带姿势编辑失败: code=%d body=%s", rec2.Code, rec2.Body.String())
	}

	if vlmCalls.Load() != 1 || !vlmHasImg.Load() {
		t.Fatalf("期望 VLM 首次携带图片调用 1 次且二次命中缓存不再调用，实际 calls=%d hasImg=%v", vlmCalls.Load(), vlmHasImg.Load())
	}
	mu.Lock()
	defer mu.Unlock()
	if len(editCalls) != 2 {
		t.Fatalf("期望调用 2 次图像编辑，实际 %d", len(editCalls))
	}
	gotPrompt := editCalls[0]["prompt"]
	gotNeg := editCalls[0]["negative_prompt"]
	if strings.Contains(gotPrompt, "Gemini_Generated_Image_raw") || strings.Contains(gotPrompt, ".png") {
		t.Fatalf("送入模型的提示词应清洗掉冗长文件名，实际: %s", gotPrompt)
	}
	for _, want := range []string{"【多图角色分工】", "【严禁白模融合】", "图1中的人物", "图2", "双肘撑地抬起上半身", "【用户补充要求】"} {
		if !strings.Contains(gotPrompt, want) {
			t.Fatalf("期望编辑提示词包含 %q，实际: %s", want, gotPrompt)
		}
	}
	if !strings.Contains(gotNeg, "白色人偶") || !strings.Contains(gotNeg, "多余肢体") {
		t.Fatalf("期望自动合并解剖与去白模负向词，实际: %s", gotNeg)
	}
}

func TestImageEditPoseVLMFailureGracefullyDegrades(t *testing.T) {
	common.ResetReferenceGalleryMemForTest()
	defer common.ResetReferenceGalleryMemForTest()
	resetPoseVLMAnatomyCacheForTest()
	defer resetPoseVLMAnatomyCacheForTest()
	t.Setenv("OPC_REFERENCE_GALLERY_DIR", t.TempDir())

	env := newV2TestEnv(t, "ws_pose_vlm_fail")
	defer env.closeFn()
	subjID, poseID := setupPoseTestGalleryAndAssets(t, env)

	sampleB64 := base64.StdEncoding.EncodeToString(makeOpaqueRGBPNG(t, 64, 64))
	var gotPrompt string
	mockSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/chat/completions":
			http.Error(w, "vlm unavailable", http.StatusInternalServerError)
		case "/v1/images/edits":
			_ = r.ParseMultipartForm(32 << 20)
			gotPrompt = r.FormValue("prompt")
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
		"prompt":              "@[image:" + subjID + "|图1·主体.png] 做出@[character:" + poseID + "|图2·俯卧・抬腿 · 正面] 姿势",
		"reference_asset_ids": []string{subjID, poseID},
		"n":                   1,
		"sync":                true,
	})
	if rec.Code != http.StatusOK || resp.Code != 0 {
		t.Fatalf("VLM 失败时应优雅降级继续完成编辑，实际 code=%d body=%s", rec.Code, rec.Body.String())
	}
	for _, want := range []string{"【多图角色分工】", "【严禁白模融合】", "俯卧・抬腿"} {
		if !strings.Contains(gotPrompt, want) {
			t.Fatalf("降级后仍应包含 %q，实际: %s", want, gotPrompt)
		}
	}
}


func TestImageEditSinglePoseMannequinWithTextSubjectAndVLMRetry(t *testing.T) {
	common.ResetReferenceGalleryMemForTest()
	defer common.ResetReferenceGalleryMemForTest()
	resetPoseVLMAnatomyCacheForTest()
	defer resetPoseVLMAnatomyCacheForTest()
	t.Setenv("OPC_REFERENCE_GALLERY_DIR", t.TempDir())

	env := newV2TestEnv(t, "ws_single_pose_text_subject")
	defer env.closeFn()
	_, poseID := setupPoseTestGalleryAndAssets(t, env)

	sampleB64 := base64.StdEncoding.EncodeToString(makeOpaqueRGBPNG(t, 64, 64))
	var vlmPoseCalls, vlmCheckCalls atomic.Int32
	var mu sync.Mutex
	editPrompts := []string{}
	editNegs := []string{}

	mockSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/chat/completions":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			raw, _ := json.Marshal(body)
			if strings.Contains(string(raw), "三维空间姿态") {
				vlmPoseCalls.Add(1)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"choices": []map[string]any{{"message": map[string]any{
						"content": "正面站立视角，人物扭腰向侧方微转，双臂向左右水平展开，重心落于单腿，另一腿轻抬微屈。",
					}}},
				})
				return
			}
			vlmCheckCalls.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []map[string]any{{"message": map[string]any{
					"content": `{"ok":false,"issue":"成图仍残留黑白线稿人偶","fix_prompt":"彻底清除白色关节人偶与黑白线稿，按穿着校服的真实亚洲中学生全彩重绘","extra_negative":"铅笔素描线条"}`,
				}}},
			})
		case "/v1/images/edits":
			_ = r.ParseMultipartForm(32 << 20)
			mu.Lock()
			editPrompts = append(editPrompts, r.FormValue("prompt"))
			editNegs = append(editNegs, r.FormValue("negative_prompt"))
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

	rec, resp := env.doJSON(t, http.MethodPost, "/api/v1/images/edit", map[string]any{
		"prompt":              "一个中学生@[character:" + poseID + "|图1·扭身・站姿展臂・正面]",
		"reference_asset_ids": []string{poseID},
		"aspect_ratio":        "3:4",
		"n":                   1,
		"sync":                true,
	})
	if rec.Code != http.StatusOK || resp.Code != 0 {
		t.Fatalf("单白模姿态转真人编辑失败: code=%d body=%s", rec.Code, rec.Body.String())
	}
	if vlmPoseCalls.Load() != 1 || vlmCheckCalls.Load() != 1 {
		t.Fatalf("期望调用 VLM 姿态解译 1 次 + 防白模自检 1 次，实际 pose=%d check=%d", vlmPoseCalls.Load(), vlmCheckCalls.Load())
	}
	mu.Lock()
	defer mu.Unlock()
	if len(editPrompts) != 2 {
		t.Fatalf("期望 VLM 检出线稿残留后自动触发 1 次重绘（共 2 次 EditQwenImage），实际 %d 次", len(editPrompts))
	}
	for _, want := range []string{"【白模姿态转真人写实重绘】", "一个中学生", "【彻底清除白模与线稿】", "双臂向左右水平展开"} {
		if !strings.Contains(editPrompts[0], want) {
			t.Fatalf("首轮指令缺少 %q，实际: %s", want, editPrompts[0])
		}
	}
	if !strings.Contains(editPrompts[1], "【最高优先级纠错：") || !strings.Contains(editPrompts[1], "full-color realistic photo") {
		t.Fatalf("重绘轮应注入最高优先级纠错指令，实际: %s", editPrompts[1])
	}
	if !strings.Contains(editNegs[1], "黑白线稿") || !strings.Contains(editNegs[1], "铅笔素描线条") {
		t.Fatalf("重绘轮应包含去线稿与额外纠错负向词，实际: %s", editNegs[1])
	}
}
