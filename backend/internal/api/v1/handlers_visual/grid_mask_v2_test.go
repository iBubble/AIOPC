package handlers_visual

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/ai-opc/opc-server/internal/srvor"
)

func TestGridSplitBadgeComposeAndStoryboardPollutionV2(t *testing.T) {
	env := newV2TestEnv(t, "ws_v2_grid")
	defer env.closeFn()
	ctx := context.Background()

	gridImg, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "image", "upload", "grid.png", "image/png", "", "", makeOpaqueRGBPNG(t, 128, 96), nil)

	// 1. 宫格拆格：trim_percent=10 + remove_corner_badge=true 必须走 /internal/v1/media/grid-split
	recSplit, envSplit := env.doJSON(t, http.MethodPost, "/api/v1/videos/grid-storyboard/split", map[string]any{
		"asset_id": gridImg.ID, "grid_count": 9, "trim_percent": 10, "remove_corner_badge": true,
	})
	if recSplit.Code != http.StatusOK {
		t.Fatalf("宫格高级拆格失败: %d %s", recSplit.Code, recSplit.Body.String())
	}
	sd := envSplit.Data.(map[string]any)
	if toFloat(sd["trim_percent"]) != 0.1 || sd["remove_corner_badge"] != true || toInt(sd["badges_removed_count"]) != 9 {
		t.Fatalf("拆格返回字段异常: %+v", sd)
	}
	env.mu.Lock()
	lastMedia := env.mCalls[len(env.mCalls)-1]
	env.mu.Unlock()
	if lastMedia.Path != "/internal/v1/media/grid-split" || lastMedia.Body["remove_corner_badge"] != true {
		t.Fatalf("未调用 /internal/v1/media/grid-split: %+v", lastMedia)
	}

	// 2. 宫格合成范围校验：all 禁止 excluded 且时长匹配模板；kept 允许删镜与 skip_ai
	cells := sd["cells"].([]any)
	shotList := make([]map[string]any, 0, 6)
	for i := 0; i < 6; i++ {
		cid := cells[i].(map[string]any)["asset_id"].(string)
		st := "active"
		if i == 1 {
			st = "skip_ai"
		} else if i == 5 {
			st = "excluded"
		}
		shotList = append(shotList, map[string]any{"index": i + 1, "asset_id": cid, "status": st, "duration_sec": 2, "prompt": "slow pan right"})
	}
	if recAllFail, _ := env.doJSON(t, http.MethodPost, "/api/v1/videos/grid-storyboard/compose", map[string]any{
		"title": "全片禁删拦截", "grid_count": 6, "generate_scope": "all", "shots": shotList,
	}); recAllFail.Code != http.StatusBadRequest {
		t.Fatalf("generate_scope=all 含 excluded 期望 400，实际 %d", recAllFail.Code)
	}
	if recKeptOK, _ := env.doJSON(t, http.MethodPost, "/api/v1/videos/grid-storyboard/compose", map[string]any{
		"title": "保留镜头成片", "grid_count": 6, "generate_scope": "kept", "shots": shotList, "sync": true,
	}); recKeptOK.Code != http.StatusOK {
		t.Fatalf("generate_scope=kept 删镜+skip_ai 合成失败: %d %s", recKeptOK.Code, recKeptOK.Body.String())
	}

	// 3. 看图写词污染校验：首轮含 [Shot 1]/overall_soundscape/换行/时间码 -> 二轮自修放行（允许引号内时间）
	cell1ID := cells[0].(map[string]any)["asset_id"].(string)
	cell2ID := cells[1].(map[string]any)["asset_id"].(string)
	env.onChat = func(idx int, req srvor.ChatRequest) (string, string, int) {
		if idx == 0 {
			return `{"shots":[{"index":1,"action":"[Shot 1] At 00:02, bad\noverall_soundscape: rain"},{"index":2,"action":"normal push in"}]}`, "stop", http.StatusOK
		}
		return `{"shots":[{"index":1,"action":"Medium shot of the barista pouring hot water cleanly with gentle steam rising."},{"index":2,"action":"Close-up of the smart display reading \"09:30\" as fingers lift the cup smoothly."}]}`, "stop", http.StatusOK
	}
	recShots, envShots := env.doJSON(t, http.MethodPost, "/api/v1/director/storyboard-shots", map[string]any{
		"brief": "极简咖啡广告",
		"shots": []map[string]any{{"index": 1, "duration": 1, "asset_id": cell1ID}, {"index": 2, "duration": 2, "asset_id": cell2ID}},
	})
	if recShots.Code != http.StatusOK || len(envShots.Data.(map[string]any)["shots"].([]any)) != 2 {
		t.Fatalf("宫格看图写词二轮修复后应 200，实际 %d: %s", recShots.Code, recShots.Body.String())
	}

	// 二轮仍污染必须 422 且返回 allow_single_retry + failed_indices=[2]
	env.onChat = func(idx int, req srvor.ChatRequest) (string, string, int) {
		return `{"shots":[{"index":1,"action":"Clean single shot motion holding steady."},{"index":2,"action":"Bad cut At 00:01 with\nnewline"}]}`, "stop", http.StatusOK
	}
	recPollute, envPollute := env.doJSON(t, http.MethodPost, "/api/v1/director/storyboard-shots", map[string]any{
		"shots": []map[string]any{{"index": 1, "duration": 1, "asset_id": cell1ID}, {"index": 2, "duration": 2, "asset_id": cell2ID}},
	})
	if recPollute.Code != http.StatusUnprocessableEntity {
		t.Fatalf("二次仍污染期望 422，实际 %d: %s", recPollute.Code, recPollute.Body.String())
	}
	pData := envPollute.Data.(map[string]any)
	if pData["allow_single_retry"] != true || len(pData["failed_indices"].([]any)) != 1 || toInt(pData["failed_indices"].([]any)[0]) != 2 {
		t.Fatalf("422 单镜重试标记异常: %+v", pData)
	}
}

func TestImageRepairPlanReviewAndMaskAlphaV2(t *testing.T) {
	env := newV2TestEnv(t, "ws_v2_mask")
	defer env.closeFn()
	ctx := context.Background()

	origPNG := makeOpaqueRGBPNG(t, 64, 48)
	origAsset, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "image", "upload", "orig.png", "image/png", "", "", origPNG, nil)

	// 1. 局部修图 AI 诊断（800 字截断与越界 region 400）& 解剖复审（pass/fail/uncertain）
	longPlan, _ := json.Marshal(map[string]string{"instruction": strings.Repeat("修", 850)})
	env.onChat = func(idx int, req srvor.ChatRequest) (string, string, int) {
		return string(longPlan), "stop", http.StatusOK
	}
	recPlan, envPlan := env.doJSON(t, http.MethodPost, "/api/v1/director/image-repair-plan", map[string]any{
		"asset_id": origAsset.ID, "instruction": "移除右下多余手指",
		"region": map[string]any{"x": 0.1, "y": 0.2, "width": 0.3, "height": 0.4},
	})
	if recPlan.Code != http.StatusOK {
		t.Fatalf("image-repair-plan 失败: %d %s", recPlan.Code, recPlan.Body.String())
	}
	if utf8.RuneCountInString(envPlan.Data.(map[string]any)["instruction"].(string)) > 800 {
		t.Fatalf("修图诊断指令超过 800 字限制")
	}
	if recBadReg, _ := env.doJSON(t, http.MethodPost, "/api/v1/director/image-repair-plan", map[string]any{
		"asset_id": origAsset.ID, "region": map[string]any{"x": 0.8, "y": 0.1, "width": 0.5, "height": 0.2},
	}); recBadReg.Code != http.StatusBadRequest {
		t.Fatalf("越界 region 期望 400，实际 %d", recBadReg.Code)
	}
	env.onChat = func(idx int, req srvor.ChatRequest) (string, string, int) {
		return `{"decision":"pass","reason":"左臂准确连接左肩，五指数量正常"}`, "stop", http.StatusOK
	}
	recRev, envRev := env.doJSON(t, http.MethodPost, "/api/v1/director/image-repair-review", map[string]any{
		"before_asset_id": origAsset.ID, "after_asset_id": origAsset.ID, "instruction": "修复左手",
	})
	if recRev.Code != http.StatusOK || envRev.Data.(map[string]any)["decision"] != "pass" {
		t.Fatalf("image-repair-review 失败: %d %s", recRev.Code, recRev.Body.String())
	}

	// 2. Mask PNG Alpha 检验：无 Alpha、全透明 Alpha=0、尺寸不一致、>8192
	noAlphaB64 := "data:image/png;base64," + base64.StdEncoding.EncodeToString(makeOpaqueRGBPNG(t, 64, 48))
	emptyAlphaB64 := "data:image/png;base64," + base64.StdEncoding.EncodeToString(makeAlphaMaskPNG(t, 64, 48, false))
	wrongSizeB64 := "data:image/png;base64," + base64.StdEncoding.EncodeToString(makeAlphaMaskPNG(t, 32, 32, true))
	goodMaskB64 := "data:image/png;base64," + base64.StdEncoding.EncodeToString(makeAlphaMaskPNG(t, 64, 48, true))

	for _, tc := range []struct {
		name string
		mask string
		want string
	}{
		{"无Alpha", noAlphaB64, "alpha"},
		{"全透明", emptyAlphaB64, "alpha > 0"},
		{"尺寸不一致", wrongSizeB64, "一致"},
	} {
		recBad, envBad := env.doJSON(t, http.MethodPost, "/api/v1/images/edit", map[string]any{
			"prompt": "修补区域", "reference_asset_ids": []string{origAsset.ID}, "mask": tc.mask, "sync": true,
		})
		if recBad.Code != http.StatusBadRequest || !strings.Contains(envBad.Message, tc.want) {
			t.Fatalf("Mask 校验(%s)期望 400 含 %q，实际 %d: %s", tc.name, tc.want, recBad.Code, recBad.Body.String())
		}
	}
	oversizedHdr := append([]byte{}, pngSignature...)
	ihdr := make([]byte, 25)
	copy(ihdr[4:8], "IHDR")
	binary.BigEndian.PutUint32(ihdr[8:12], 8193)
	binary.BigEndian.PutUint32(ihdr[12:16], 64)
	ihdr[17] = 6
	oversizedHdr = append(oversizedHdr, ihdr...)
	if _, _, err := validateImageEditMask(oversizedHdr, origPNG); err == nil || !strings.Contains(err.Error(), "8192") {
		t.Fatalf("超过 8192 的 Mask 必须报错，实际: %v", err)
	}

	// 3. 本地 Qwen-Edit 局部重绘全链路：无损原图+精确定位提示词+原比例锁定 -> inpaint-composite；再测 low_change 拦截
	env.mu.Lock()
	env.mCalls = nil
	env.qEditLogs = nil
	env.mu.Unlock()
	recOK, envOK := env.doJSON(t, http.MethodPost, "/api/v1/images/edit", map[string]any{
		"prompt": "将涂抹区域改为玻璃咖啡杯", "reference_asset_ids": []string{origAsset.ID}, "mask": goodMaskB64, "aspect_ratio": "1:1", "sync": true,
	})
	if recOK.Code != http.StatusOK || envOK.Data.(map[string]any)["has_mask"] != true {
		t.Fatalf("本地 Mask 局部重绘失败: %d %s", recOK.Code, recOK.Body.String())
	}
	env.mu.Lock()
	mPaths := make([]string, 0, len(env.mCalls))
	for _, mc := range env.mCalls {
		mPaths = append(mPaths, mc.Path)
	}
	qLogs := append([]map[string]any(nil), env.qEditLogs...)
	env.mu.Unlock()
	if strings.Join(mPaths, ",") != "/internal/v1/media/inpaint-composite" {
		t.Fatalf("本地局部重绘应保持无损原图直连并仅调用 inpaint-composite，实际调用: %v", mPaths)
	}
	if len(qLogs) != 1 || qLogs[0]["size"] != "1024x768" {
		t.Fatalf("局部重绘应忽略外层 1:1 锁定原图 4:3 (1024x768)，实际请求: %+v", qLogs)
	}
	if qPrompt, _ := qLogs[0]["prompt"].(string); !strings.Contains(qPrompt, "仅精确修改图中指定局部区域") || !strings.Contains(qPrompt, "玻璃咖啡杯") {
		t.Fatalf("局部重绘提示词未注入遮罩边界坐标约束: %q", qPrompt)
	}

	env.onComposite = func(req map[string]any, origBytes, editedBytes []byte) (map[string]any, int) {
		return map[string]any{"output_path": req["output_path"], "mad": 0.9, "low_change": true}, http.StatusOK
	}
	recLow, envLow := env.doJSON(t, http.MethodPost, "/api/v1/images/edit", map[string]any{
		"prompt": "几乎不动", "reference_asset_ids": []string{origAsset.ID}, "mask": goodMaskB64, "sync": true,
	})
	if recLow.Code != http.StatusUnprocessableEntity {
		t.Fatalf("low_change 拦截期望 422，实际 %d: %s", recLow.Code, recLow.Body.String())
	}
	lowData := envLow.Data.(map[string]any)
	if lowData["code"] != "IMAGE_INPAINT_LOW_CHANGE" || lowData["low_change"] != true {
		t.Fatalf("low_change 返回结构异常: %+v", lowData)
	}

	// 4. 外部渠道 multipart /images/edits 透传 image[] 与 mask，且 image_async 拒绝 mask
	var gotImgs, gotMasks int
	extSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/images/edits" || r.ParseMultipartForm(16<<20) != nil {
			http.Error(w, "bad path or multipart", http.StatusBadRequest)
			return
		}
		gotImgs = len(r.MultipartForm.File["image[]"])
		gotMasks = len(r.MultipartForm.File["mask"])
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{{"b64_json": base64.StdEncoding.EncodeToString(origPNG)}}})
	}))
	defer extSrv.Close()
	prov := &srvor.ExternalProvider{BaseURL: extSrv.URL, APIKey: "sk-test", ModelID: "gpt-image-2.6-flare"}
	maskRaw := makeAlphaMaskPNG(t, 64, 48, true)
	outBytes, err := callExternalImageWithMask(ctx, env.deps, prov, "image_std", "fix hand", "1024x1024", []srvor.FilePart{{Filename: "r.png", Data: origPNG}}, maskRaw)
	if err != nil || len(outBytes) == 0 || gotImgs != 1 || gotMasks != 1 {
		t.Fatalf("外部渠道 multipart /images/edits 透传失败: err=%v imgs=%d masks=%d", err, gotImgs, gotMasks)
	}
	if _, err := callExternalImageWithMask(ctx, env.deps, prov, "image_async", "fix hand", "1024x1024", []srvor.FilePart{{Filename: "r.png", Data: origPNG}}, maskRaw); err == nil {
		t.Fatalf("image_async 传入 mask 必须拒绝")
	}
}
