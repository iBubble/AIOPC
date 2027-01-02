package handlers_visual

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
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
	shotWriteCalls := 0
	env.onChat = func(_ int, req srvor.ChatRequest) (string, string, int) {
		shotWriteCalls++
		if shotWriteCalls == 1 {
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

func TestGridComposeAutoSFXAndBGMModes(t *testing.T) {
	env := newV2TestEnv(t, "ws_v2_grid_audio")
	defer env.closeFn()
	ctx := context.Background()

	type videoReq struct {
		Prompt        string
		GenerateSound string
	}
	var (
		mu         sync.Mutex
		videoReqs  []videoReq
		musicTasks []map[string]any
	)
	videoSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/videos/sync" {
			_ = r.ParseMultipartForm(16 << 20)
			mu.Lock()
			videoReqs = append(videoReqs, videoReq{
				Prompt:        r.FormValue("prompt"),
				GenerateSound: r.FormValue("generate_sound"),
			})
			mu.Unlock()
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("ftypisom-mock-mp4"))
			return
		}
		http.NotFound(w, r)
	}))
	defer videoSrv.Close()

	musicSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/music/plan":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"abc": "X:1\nM:4/4\nL:1/4\nV: Vocal\n\"C\"C D E F|\nV: Ins\n\"C\"G A B c|",
			})
		case "/v1/music/tasks":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			musicTasks = append(musicTasks, body)
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "mus_mock_1"})
		case "/v1/music/tasks/mus_mock_1":
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "completed"})
		case "/v1/music/tasks/mus_mock_1/content":
			w.Header().Set("Content-Type", "audio/wav")
			_, _ = w.Write([]byte("RIFF\x00\x00\x00\x00WAVEfmt mockwavdata"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer musicSrv.Close()

	cfg := env.deps.Config.SRVOR
	cfg.VideoURL = videoSrv.URL
	cfg.MusicURL = musicSrv.URL
	env.deps.Config.SRVOR = cfg
	env.deps.SRVOR = srvor.NewClient(cfg)

	env.onChat = func(_ int, _ srvor.ChatRequest) (string, string, int) {
		return `{"bgm_style_en":"upbeat tropical guitars and synth pulse, 128 BPM","bgm_mood_zh":"海滩活力冲刺纯音乐","shot_sfx":[{"index":1,"sfx":"Quick sandy footsteps and energetic ocean surf."}]}`, "stop", http.StatusOK
	}

	cellA, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "image", "grid_cell", "c1.png", "image/png", "", "", makeOpaqueRGBPNG(t, 64, 48), nil)
	cellB, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "image", "grid_cell", "c2.png", "image/png", "", "", makeOpaqueRGBPNG(t, 64, 48), nil)
	shotsPayload := []map[string]any{
		{"index": 1, "asset_id": cellA.ID, "title": "海滩起跑", "visual_prompt": "银发少女沙滩起跑", "prompt": "Sprinter launches off sand.", "duration_sec": 2},
		{"index": 2, "asset_id": cellB.ID, "title": "加速冲刺", "visual_prompt": "海边疾跑浪花飞溅", "prompt": "Fast side tracking sprint.", "duration_sec": 2},
	}

	// 场景 A：默认（不传 auto_sfx / auto_bgm）-> 全开（SFX + 纯器乐 YuE2 BGM + concat 混音）
	lastConcatCall := func() *v2MediaRecord {
		env.mu.Lock()
		defer env.mu.Unlock()
		for i := len(env.mCalls) - 1; i >= 0; i-- {
			if env.mCalls[i].Path == "/internal/v1/video/concat" {
				cp := env.mCalls[i]
				return &cp
			}
		}
		return nil
	}

	recA, _ := env.doJSON(t, http.MethodPost, "/api/v1/videos/grid-storyboard/compose", map[string]any{
		"title": "默认带音画成片", "brief": "@[image:ast_1|图1.png] 海滩百米赛跑冲刺", "shots": shotsPayload, "sync": true,
	})
	if recA.Code != http.StatusOK {
		t.Fatalf("场景A合成失败: %d %s", recA.Code, recA.Body.String())
	}
	env.mu.Lock()
	llmCnt := len(env.llmCalls)
	env.mu.Unlock()
	concatA := lastConcatCall()
	mu.Lock()
	vReqsA := append([]videoReq(nil), videoReqs...)
	mTasksA := append([]map[string]any(nil), musicTasks...)
	videoReqs = nil
	musicTasks = nil
	mu.Unlock()

	if llmCnt == 0 {
		t.Fatalf("场景A应调用 LLM 声音导演策划音效与 BGM")
	}
	if len(vReqsA) != 2 || vReqsA[0].GenerateSound != "true" || !strings.Contains(vReqsA[0].Prompt, "overall_soundscape:") || !strings.Contains(vReqsA[0].Prompt, "non_diegetic_music: N/A") {
		t.Fatalf("场景A H3 参数应开启 GenerateSound=true 并封装三段式声场: %+v", vReqsA)
	}
	if len(mTasksA) != 1 || mTasksA[0]["instrumental"] != true || mTasksA[0]["lyrics"] != "[Instrumental]" {
		t.Fatalf("场景A应并发调用 YuE2 纯器乐 BGM: %+v", mTasksA)
	}
	if concatA == nil || concatA.Body["mute"] != false || concatA.Body["audio_declick"] != true || concatA.Body["bgm_path"] == "" || toFloat(concatA.Body["bgm_volume"]) != 0.3 {
		t.Fatalf("场景A concat 参数应开启原声去爆音与 0.30 音量 BGM 混音: %+v", concatA)
	}

	// 场景 B：显式关闭 auto_sfx=false, auto_bgm=false -> 纯静音硬切且不调用 YuE2
	env.mu.Lock()
	env.mCalls = nil
	env.mu.Unlock()
	recB, _ := env.doJSON(t, http.MethodPost, "/api/v1/videos/grid-storyboard/compose", map[string]any{
		"title": "全关静音成片", "auto_sfx": false, "auto_bgm": false, "shots": shotsPayload, "sync": true,
	})
	if recB.Code != http.StatusOK {
		t.Fatalf("场景B合成失败: %d %s", recB.Code, recB.Body.String())
	}
	mu.Lock()
	vReqsB := append([]videoReq(nil), videoReqs...)
	mTasksB := append([]map[string]any(nil), musicTasks...)
	mu.Unlock()
	if len(vReqsB) != 2 || vReqsB[0].GenerateSound != "false" || strings.Contains(vReqsB[0].Prompt, "overall_soundscape:") {
		t.Fatalf("场景B关闭音效后不应开 GenerateSound 或封装声场: %+v", vReqsB)
	}
	if len(mTasksB) != 0 {
		t.Fatalf("场景B关闭 BGM 后不应调用 YuE2: %+v", mTasksB)
	}
	concatB := lastConcatCall()
	if concatB == nil || concatB.Body["mute"] != true || concatB.Body["bgm_path"] != nil {
		t.Fatalf("场景B全关应回退 mute=true 且无 bgm_path: %+v", concatB)
	}
}

func TestGridComposeContinuousChainQualityAndDynamicDurations(t *testing.T) {
	env := newV2TestEnv(t, "ws_v2_grid_chain_q")
	defer env.closeFn()
	ctx := context.Background()

	c1Bytes := makeOpaqueRGBPNG(t, 40, 24)
	c2Bytes := makeOpaqueRGBPNG(t, 44, 24)
	c3Bytes := makeOpaqueRGBPNG(t, 48, 24)
	c1, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "image", "grid_cell", "s1.png", "image/png", "", "", c1Bytes, nil)
	c2, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "image", "grid_cell", "s2.png", "image/png", "", "", c2Bytes, nil)
	c3, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "image", "grid_cell", "s3.png", "image/png", "", "", c3Bytes, nil)

	getLastConcat := func() *v2MediaRecord {
		env.mu.Lock()
		defer env.mu.Unlock()
		for i := len(env.mCalls) - 1; i >= 0; i-- {
			if env.mCalls[i].Path == "/internal/v1/video/concat" {
				cp := env.mCalls[i]
				return &cp
			}
		}
		return nil
	}

	// 1. cinema_max + 动态时长 [3,4,5]=12s + Shot1->2连续, Shot3独立切镜
	rec1, _ := env.doJSON(t, http.MethodPost, "/api/v1/videos/grid-storyboard/compose", map[string]any{
		"title": "一镜到底测试", "grid_count": 3, "template_duration_sec": 15, "generate_scope": "all",
		"aspect_ratio": "16:9", "quality_preset": "cinema_max", "short_edge": 768, "auto_sfx": false, "auto_bgm": false,
		"shots": []map[string]any{
			{"index": 1, "asset_id": c1.ID, "prompt": "Static wide shot, runner launches forward, camera remains still.", "duration_sec": 3, "chain_prev": false},
			{"index": 2, "asset_id": c2.ID, "prompt": "Smooth continuous sprint along golden sand.", "duration_sec": 4, "chain_prev": true},
			{"index": 3, "asset_id": c3.ID, "prompt": "Close-up celebration smile.", "duration_sec": 5, "chain_prev": false},
		},
		"sync": true,
	})
	if rec1.Code != http.StatusOK {
		t.Fatalf("动态时长与 cinema_max 连续合成失败: %d %s", rec1.Code, rec1.Body.String())
	}
	env.mu.Lock()
	h1 := append([]v2H3Record(nil), env.h3Calls...)
	env.h3Calls = nil
	env.mu.Unlock()
	if len(h1) != 3 {
		t.Fatalf("期望 3 次 H3 调用，实际 %d", len(h1))
	}
	if h1[0].RefCount != 2 || h1[0].Extra["frame_indices"] == nil || h1[0].Steps != 25 || h1[0].ShortEdge != 768 || h1[0].Extra["anti_liquify"] != "max" {
		t.Fatalf("Shot1 期望 2 图桥接 + 25步 max 稠密: %+v", h1[0])
	}
	if h1[1].RefCount != 1 || bytes.Equal(h1[1].FirstRef, c2Bytes) {
		t.Fatalf("Shot2 连续镜头必须使用 Shot1 提取尾帧作首帧而非 c2 原图: refCnt=%d sameAsC2=%v", h1[1].RefCount, bytes.Equal(h1[1].FirstRef, c2Bytes))
	}
	if h1[2].RefCount != 1 || !bytes.Equal(h1[2].FirstRef, c3Bytes) {
		t.Fatalf("Shot3 独立切镜应使用自身 c3 原图: refCnt=%d sameAsC3=%v", h1[2].RefCount, bytes.Equal(h1[2].FirstRef, c3Bytes))
	}
	cc1 := getLastConcat()
	if cc1 == nil || toInt(cc1.Body["crf"]) != 15 {
		t.Fatalf("cinema_max 期望 crf=15: %+v", cc1)
	}
	if tsf, _ := cc1.Body["trim_start_frames"].([]any); len(tsf) != 3 || toInt(tsf[0]) != 0 || toInt(tsf[1]) != 1 || toInt(tsf[2]) != 0 {
		t.Fatalf("trim_start_frames 期望 [0,1,0]: %+v", cc1.Body["trim_start_frames"])
	}
	if fm, _ := cc1.Body["fit_modes"].([]any); len(fm) != 3 || fm[0] != "speed" || fm[1] != "trim" || fm[2] != "trim" {
		t.Fatalf("fit_modes 期望 [speed,trim,trim]: %+v", cc1.Body["fit_modes"])
	}

	// 2. pika_fast (5s+4s 全连续 -> 精准锁定时长 fit_modes=[speed, trim], trim_durations=[5, 4])
	rec2, _ := env.doJSON(t, http.MethodPost, "/api/v1/videos/grid-storyboard/compose", map[string]any{
		"title": "Pika4步测试", "quality_preset": "pika_fast", "auto_sfx": false, "auto_bgm": false,
		"shots": []map[string]any{
			{"index": 1, "asset_id": c1.ID, "prompt": "Start sprint.", "duration_sec": 5, "chain_prev": false},
			{"index": 2, "asset_id": c2.ID, "prompt": "Continue forward.", "duration_sec": 4, "chain_prev": true},
		},
		"sync": true,
	})
	if rec2.Code != http.StatusOK {
		t.Fatalf("pika_fast 合成失败: %d %s", rec2.Code, rec2.Body.String())
	}
	env.mu.Lock()
	h2 := append([]v2H3Record(nil), env.h3Calls...)
	env.h3Calls = nil
	env.mu.Unlock()
	if len(h2) != 2 || h2[0].Steps != 5 || !strings.Contains(h2[0].LoRA, "h3-pika-flex-4step-lite") || h2[0].Extra["sampler_mode"] != "res_multistep" || h2[0].Extra["anti_liquify"] != "max" {
		t.Fatalf("pika_fast 参数异常: %+v", h2)
	}
	cc2 := getLastConcat()
	if cc2 == nil || toInt(cc2.Body["crf"]) != 16 || cc2.Body["fit_modes"].([]any)[0] != "speed" {
		t.Fatalf("pika_fast 连续>=4s 期望 crf=16 且 fit_modes[0]=speed 以锁定精确时长: %+v", cc2)
	}
	if td2, _ := cc2.Body["trim_durations"].([]any); len(td2) != 2 || toFloat(td2[0]) != 5 || toFloat(td2[1]) != 4 {
		t.Fatalf("pika_fast 期望 trim_durations=[5,4]: %+v", cc2.Body["trim_durations"])
	}
	negGuardZh := buildGridConsistencyNegativeGuard(ctx, env.deps, gridVisualLock{}, false)
	if !strings.Contains(negGuardZh, "水钻状汗珠") || !strings.Contains(negGuardZh, "面部白色颗粒点") {
		t.Fatalf("宫格生图负面词缺少防白点闪烁护栏: %s", negGuardZh)
	}

	// 3. turbo_8 -> 锁定 euler + anti_liquify=max 根治马赛克
	rec3, _ := env.doJSON(t, http.MethodPost, "/api/v1/videos/grid-storyboard/compose", map[string]any{
		"title": "Turbo8去马赛克", "quality_preset": "turbo_8", "auto_sfx": false, "auto_bgm": false,
		"shots": []map[string]any{
			{"index": 1, "asset_id": c1.ID, "prompt": "Run briskly.", "duration_sec": 4},
		},
		"sync": true,
	})
	if rec3.Code != http.StatusOK {
		t.Fatalf("turbo_8 合成失败: %d %s", rec3.Code, rec3.Body.String())
	}
	env.mu.Lock()
	h3 := append([]v2H3Record(nil), env.h3Calls...)
	env.mu.Unlock()
	if len(h3) != 1 || h3[0].Steps != 9 || !strings.Contains(h3[0].LoRA, "h3-turbo8-fl2v-v12") || h3[0].Extra["sampler_mode"] != "euler" || h3[0].Extra["anti_liquify"] != "max" {
		t.Fatalf("turbo_8 期望锁定 euler + anti_liquify=max 防马赛克: %+v", h3)
	}
}

func TestGridComposePartialRerunReusesSegmentsAndBGM(t *testing.T) {
	env := newV2TestEnv(t, "ws_v2_grid_partial")
	defer env.closeFn()
	ctx := context.Background()

	var (
		mu         sync.Mutex
		h3Calls    int
		musicCalls int
	)
	videoSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/videos/sync" {
			mu.Lock()
			h3Calls++
			mu.Unlock()
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("ftypisom-mock-mp4"))
			return
		}
		if r.URL.Path == "/v1/videos/extract-last-frame" {
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(makeOpaqueRGBPNG(t, 40, 24))
			return
		}
		http.NotFound(w, r)
	}))
	defer videoSrv.Close()

	musicSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/music/plan":
			_ = json.NewEncoder(w).Encode(map[string]any{"abc": "X:1\nM:4/4\nL:1/4\nV: Ins\n\"C\"G A B c|"})
		case "/v1/music/tasks":
			mu.Lock()
			musicCalls++
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "mus_partial_1"})
		case "/v1/music/tasks/mus_partial_1":
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "completed"})
		case "/v1/music/tasks/mus_partial_1/content":
			w.Header().Set("Content-Type", "audio/wav")
			_, _ = w.Write([]byte("RIFF\x00\x00\x00\x00WAVEfmt mockwav"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer musicSrv.Close()

	cfg := env.deps.Config.SRVOR
	cfg.VideoURL = videoSrv.URL
	cfg.MusicURL = musicSrv.URL
	env.deps.Config.SRVOR = cfg
	env.deps.SRVOR = srvor.NewClient(cfg)
	env.onChat = func(_ int, _ srvor.ChatRequest) (string, string, int) {
		return `{"bgm_style_en":"upbeat beach score, 124 BPM","bgm_mood_zh":"阳光海滩","shot_sfx":[{"index":1,"sfx":"Footsteps on sand."}]}`, "stop", http.StatusOK
	}

	cBytes := makeOpaqueRGBPNG(t, 40, 24)
	cells := make([]*savedAsset, 4)
	for i := 0; i < 4; i++ {
		cells[i], _ = saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "image", "grid_cell", "cell.png", "image/png", "", "", cBytes, nil)
	}
	shots := []map[string]any{
		{"index": 1, "asset_id": cells[0].ID, "prompt": "Shot 1 start", "duration_sec": 4, "chain_prev": false},
		{"index": 2, "asset_id": cells[1].ID, "prompt": "Shot 2 sprint", "duration_sec": 4, "chain_prev": true},
		{"index": 3, "asset_id": cells[2].ID, "prompt": "Shot 3 rush", "duration_sec": 4, "chain_prev": true},
		{"index": 4, "asset_id": cells[3].ID, "prompt": "Shot 4 finish", "duration_sec": 4, "chain_prev": true},
	}

	rec1, env1 := env.doJSON(t, http.MethodPost, "/api/v1/videos/grid-storyboard/compose", map[string]any{
		"title": "首次4段", "auto_sfx": true, "auto_bgm": true, "shots": shots, "sync": true,
	})
	if rec1.Code != http.StatusOK {
		t.Fatalf("首次合成失败: %d %s", rec1.Code, rec1.Body.String())
	}
	t1ID := env1.Data.(map[string]any)["task_id"].(string)
	mu.Lock()
	if h3Calls != 4 || musicCalls != 1 {
		mu.Unlock()
		t.Fatalf("首次合成期望 4 次 H3 和 1 次 BGM，实际 h3=%d music=%d", h3Calls, musicCalls)
	}
	h3Calls, musicCalls = 0, 0
	mu.Unlock()

	rec2, _ := env.doJSON(t, http.MethodPost, "/api/v1/videos/grid-storyboard/compose", map[string]any{
		"title": "局部重跑3_4段", "reuse_task_id": t1ID, "rerun_indices": []int{3, 4},
		"auto_sfx": true, "auto_bgm": true, "shots": shots, "sync": true,
	})
	if rec2.Code != http.StatusOK {
		t.Fatalf("局部重跑失败: %d %s", rec2.Code, rec2.Body.String())
	}
	mu.Lock()
	gotH3, gotMus := h3Calls, musicCalls
	mu.Unlock()
	if gotH3 != 2 {
		t.Fatalf("局部重跑 [3,4] 期望仅调用 2 次 H3（复用 1,2），实际 %d 次", gotH3)
	}
	if gotMus != 0 {
		t.Fatalf("局部重跑应复用原任务 BGM 而不重复生成，实际 YuE2 调用 %d 次", gotMus)
	}
}

func TestGridTaskSegmentRegenerateAndRestitch(t *testing.T) {
	env := newV2TestEnv(t, "ws_v2_seg_restitch")
	defer env.closeFn()
	ctx := context.Background()

	var (
		mu        sync.Mutex
		h3Prompts []string
		h3Frames  []int
	)
	videoSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/videos/sync":
			_ = r.ParseMultipartForm(16 << 20)
			mu.Lock()
			h3Prompts = append(h3Prompts, r.FormValue("prompt"))
			imgCount := 0
			if r.MultipartForm != nil {
				imgCount = len(r.MultipartForm.File["input_references"])
			}
			h3Frames = append(h3Frames, imgCount)
			mu.Unlock()
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("ftypisom-mock-mp4"))
		case "/v1/videos/extract-last-frame":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(makeOpaqueRGBPNG(t, 40, 24))
		default:
			http.NotFound(w, r)
		}
	}))
	defer videoSrv.Close()

	musicSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/music/plan":
			_ = json.NewEncoder(w).Encode(map[string]any{"abc": "X:1\nM:4/4\nL:1/4\nV: Ins\n\"C\"G A B c|"})
		case "/v1/music/tasks":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "mus_seg_1"})
		case "/v1/music/tasks/mus_seg_1":
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "completed"})
		case "/v1/music/tasks/mus_seg_1/content":
			w.Header().Set("Content-Type", "audio/wav")
			_, _ = w.Write([]byte("RIFF\x00\x00\x00\x00WAVEfmt mockwav"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer musicSrv.Close()

	cfg := env.deps.Config.SRVOR
	cfg.VideoURL = videoSrv.URL
	cfg.MusicURL = musicSrv.URL
	env.deps.Config.SRVOR = cfg
	env.deps.SRVOR = srvor.NewClient(cfg)

	cBytes := makeOpaqueRGBPNG(t, 40, 24)
	cells := make([]*savedAsset, 3)
	for i := 0; i < 3; i++ {
		cells[i], _ = saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "image", "grid_cell", "c.png", "image/png", "", "", cBytes, nil)
	}
	shots := []map[string]any{
		{"index": 1, "asset_id": cells[0].ID, "prompt": "Shot 1", "duration_sec": 4, "chain_prev": false},
		{"index": 2, "asset_id": cells[1].ID, "prompt": "Shot 2 old", "duration_sec": 4, "chain_prev": true},
		{"index": 3, "asset_id": cells[2].ID, "prompt": "Shot 3", "duration_sec": 4, "chain_prev": true},
	}
	rec0, env0 := env.doJSON(t, http.MethodPost, "/api/v1/videos/grid-storyboard/compose", map[string]any{
		"title": "分段修改测试", "auto_sfx": true, "auto_bgm": true, "shots": shots, "sync": true,
	})
	if rec0.Code != http.StatusOK {
		t.Fatalf("初始3段成片失败: %d %s", rec0.Code, rec0.Body.String())
	}
	taskID := env0.Data.(map[string]any)["task_id"].(string)
	oldOutID := env0.Data.(map[string]any)["asset"].(map[string]any)["id"].(string)
	beforeSegs := extractCompletedSegmentMap(loadTaskResultPayload(ctx, env.deps, env.wsID, taskID))

	mu.Lock()
	h3Prompts, h3Frames = nil, nil
	mu.Unlock()
	env.mu.Lock()
	env.mCalls = nil
	env.mu.Unlock()

	recRegen, envRegen := env.doJSON(t, http.MethodPost, "/api/v1/videos/grid-storyboard/tasks/"+taskID+"/segments/2/regenerate", map[string]any{
		"prompt": "Shot 2 crystal clear smile", "duration_sec": 5, "sync": true,
	})
	if recRegen.Code != http.StatusOK {
		t.Fatalf("单段重生成失败: %d %s", recRegen.Code, recRegen.Body.String())
	}
	if nr, _ := envRegen.Data.(map[string]any)["needs_restitch"].(bool); !nr {
		t.Fatalf("单段重生成后期望 needs_restitch=true: %+v", envRegen.Data)
	}
	mu.Lock()
	if len(h3Prompts) != 1 || !strings.Contains(h3Prompts[0], "Shot 2 crystal clear smile") || h3Frames[0] != 2 {
		mu.Unlock()
		t.Fatalf("单段重生成期望 1 次双帧连续 H3 调用并含新提示词，实际 prompts=%v frames=%v", h3Prompts, h3Frames)
	}
	mu.Unlock()
	afterSegs := extractCompletedSegmentMap(loadTaskResultPayload(ctx, env.deps, env.wsID, taskID))
	if afterSegs[1]["asset_id"] != beforeSegs[1]["asset_id"] || afterSegs[3]["asset_id"] != beforeSegs[3]["asset_id"] || afterSegs[2]["asset_id"] == beforeSegs[2]["asset_id"] {
		t.Fatalf("期望仅第2段资产变化，第1/3段复用: before=%+v after=%+v", beforeSegs, afterSegs)
	}

	recSt, envSt := env.doJSON(t, http.MethodPost, "/api/v1/videos/grid-storyboard/tasks/"+taskID+"/restitch", map[string]any{})
	if recSt.Code != http.StatusOK {
		t.Fatalf("重新成片失败: %d %s", recSt.Code, recSt.Body.String())
	}
	stData := envSt.Data.(map[string]any)
	if stData["output_asset_id"] == oldOutID || stData["needs_restitch"] != false {
		t.Fatalf("重新成片后期望产生新成片资产且 needs_restitch=false: %+v", stData)
	}
	env.mu.Lock()
	var concats []v2MediaRecord
	for _, mc := range env.mCalls {
		if mc.Path == "/internal/v1/video/concat" {
			concats = append(concats, mc)
		}
	}
	env.mu.Unlock()
	if len(concats) != 1 {
		t.Fatalf("重新成片期望调用 1 次 ConcatVideo，实际 %d", len(concats))
	}
	cc := concats[0].Body
	durs := cc["trim_durations"].([]any)
	if toFloat(durs[0]) != 4 || toFloat(durs[1]) != 5 || toFloat(durs[2]) != 4 || cc["bgm_path"] == nil {
		t.Fatalf("重新成片期望保留新时长 [4,5,4] 并复用原 bgm_path: %+v", cc)
	}
}

func TestResolveGridQualitySettings16And21DualPresets(t *testing.T) {
	// 1. 默认空值与显式 cinema_16：16 步全稠密均衡，即使误传 balanced 也锁定 anti_liquify=max
	for _, qp := range []string{"", "cinema_16"} {
		preset, turbo, steps, flowShift, sampler, antiLiq, se, crf := resolveGridQualitySettings(gridComposeQualityOptions{
			QualityPreset: qp,
			ShortEdge:     768,
			AntiLiquify:   "balanced",
			CRF:           16,
		})
		if preset != "cinema_16" || turbo != "" || steps != 16 || flowShift != 12.0 || sampler != "res_multistep" || antiLiq != "max" || se != 768 || crf != 16 {
			t.Fatalf("preset=%q 解析异常: got=(%q,%q,%d,%.1f,%q,%q,%d,%d)", qp, preset, turbo, steps, flowShift, sampler, antiLiq, se, crf)
		}
	}

	// 2. 显式 cinema_21：保留 21 步极致档，默认 max，显式 balanced 时尊重兼容
	p21, t21, st21, fs21, sm21, al21, se21, crf21 := resolveGridQualitySettings(gridComposeQualityOptions{
		QualityPreset: "cinema_21",
	})
	if p21 != "cinema_21" || t21 != "" || st21 != 21 || fs21 != 12.0 || sm21 != "res_multistep" || al21 != "max" || se21 != 768 || crf21 != 16 {
		t.Fatalf("cinema_21 默认解析异常: (%q,%q,%d,%.1f,%q,%q,%d,%d)", p21, t21, st21, fs21, sm21, al21, se21, crf21)
	}
	p21b, _, st21b, _, _, al21b, _, _ := resolveGridQualitySettings(gridComposeQualityOptions{
		QualityPreset: "cinema_21",
		AntiLiquify:   "balanced",
	})
	if p21b != "cinema_21" || st21b != 21 || al21b != "balanced" {
		t.Fatalf("cinema_21 balanced 兼容异常: (%q,%d,%q)", p21b, st21b, al21b)
	}
}
