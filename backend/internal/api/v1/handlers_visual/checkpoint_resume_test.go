package handlers_visual

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/ai-opc/opc-server/internal/sse"
)

func TestVisualAndCharacterLibRetryHandlersRegistered(t *testing.T) {
	env := newV2TestEnv(t, "ws_chk_reg")
	defer env.closeFn()
	for _, mod := range []string{"orbit_360", "image", "video", "upscale", "ecommerce", "character_lib"} {
		if !env.deps.Queue.HasRetryHandler(mod) {
			t.Fatalf("模块 %q 未注册断点重试处理器", mod)
		}
	}
}

func TestImageGenerateTransientFaultPreservesPartialSSECheckpoints(t *testing.T) {
	env := newV2TestEnv(t, "ws_chk_img")
	defer env.closeFn()

	sampleB64 := base64.StdEncoding.EncodeToString(makeOpaqueRGBPNG(t, 64, 48))
	callIdx := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/images/generations" {
			callIdx++
			if callIdx >= 3 {
				http.Error(w, "HTTP 503 Service Unavailable", http.StatusServiceUnavailable)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"output_format": "png",
				"data":          []map[string]any{{"b64_json": sampleB64}},
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodGet, "/api/v1/events/stream", nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		defer close(done)
		env.deps.SSE.ServeHTTP(rec, req, sse.WorkspaceChannel("ws_chk_img"))
	}()
	time.Sleep(25 * time.Millisecond)

	badCfg := env.deps.Config.SRVOR
	badCfg.T2IURL = srv.URL
	badCfg.GatewayURL = ""
	env.deps.SRVOR = srvor.NewClient(badCfg)

	_, err := executeImageGenerateWithResume(context.Background(), env.deps, "ws_chk_img", "u_1", "tsk_img_ckpt_1", "山海神兽图鉴", "1024x1024", "srvor_local", 3, nil, nil, nil, false)
	time.Sleep(25 * time.Millisecond)
	cancel()
	<-done

	if err == nil || !queue.IsTransientInfraError(err.Error()) {
		t.Fatalf("第 3 张遇到 503 时应返回可自动恢复故障错误，实际 err=%v", err)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"已完成第 2/3 张图像"`) {
		t.Fatalf("SSE 应记录第 2 张完成断点，实际: %s", body)
	}
}

func TestEcommerceResumeIndicesAndRegenerateRoute(t *testing.T) {
	retryTrue := true
	retryFalse := false
	proj := &ecommerceProjectView{
		ID:          "ecp_test_ckpt",
		WorkspaceID: "ws_chk_ecom",
		Status:      "partial_completed",
		Slots: []ecommerceSlot{
			{Index: 1, SlotKey: "main_1", Status: queue.StatusCompleted, AssetID: "ast_done"},
			{Index: 2, SlotKey: "main_2", Status: queue.StatusRunning},
			{Index: 3, SlotKey: "main_3", Status: queue.StatusFailed, Retryable: &retryTrue},
			{Index: 4, SlotKey: "main_4", Status: queue.StatusFailed, Retryable: &retryFalse},
		},
	}
	indices, nonRetry := collectEcommerceResumeIndices(proj)
	if nonRetry != 1 || len(indices) != 2 || indices[0] != 1 || indices[1] != 2 {
		t.Fatalf("中断态应纳入孤儿 running(1) 与可重试 failed(2) 并保留 completed(0): indices=%v nonRetry=%d", indices, nonRetry)
	}

	env := newV2TestEnv(t, "ws_chk_ecom")
	defer env.closeFn()
	masterAst, err := saveAndRegisterAsset(context.Background(), env.deps, "ws_chk_ecom", "u_1", "image", "upload", "master.png", "image/png", "", "master", makeOpaqueRGBPNG(t, 64, 64), nil)
	if err != nil {
		t.Fatalf("注册母图失败: %v", err)
	}
	proj.MasterAssetID = masterAst.ID
	memEcomStore.Lock()
	memEcomStore.items[proj.ID] = proj
	memEcomStore.Unlock()

	recRetry, envRetry := env.doJSON(t, http.MethodPost, "/api/v1/ecommerce/projects/"+proj.ID+"/retry-failed", nil)
	if recRetry.Code != http.StatusOK || envRetry.Code != 0 {
		t.Fatalf("POST retry-failed 失败: http=%d body=%s", recRetry.Code, recRetry.Body.String())
	}
	time.Sleep(80 * time.Millisecond)

	recRegen, envRegen := env.doJSON(t, http.MethodPost, "/api/v1/ecommerce/projects/"+proj.ID+"/regenerate", nil)
	if recRegen.Code != http.StatusOK || envRegen.Code != 0 {
		t.Fatalf("POST regenerate 失败: http=%d body=%s", recRegen.Code, recRegen.Body.String())
	}
	time.Sleep(80 * time.Millisecond)
}

func TestScaledMultiSegmentTimeout(t *testing.T) {
	cases := []struct {
		units int
		per   time.Duration
		minT  time.Duration
		maxT  time.Duration
		want  time.Duration
	}{
		{0, 20 * time.Minute, 90 * time.Minute, 12 * time.Hour, 90 * time.Minute},
		{1, 20 * time.Minute, 90 * time.Minute, 12 * time.Hour, 90 * time.Minute},
		{5, 20 * time.Minute, 90 * time.Minute, 12 * time.Hour, 100 * time.Minute},
		{25, 20 * time.Minute, 90 * time.Minute, 12 * time.Hour, 500 * time.Minute},
		{100, 20 * time.Minute, 90 * time.Minute, 12 * time.Hour, 12 * time.Hour},
		{10, 5 * time.Minute, 30 * time.Minute, 0, 50 * time.Minute},
	}
	for _, tc := range cases {
		if got := scaledMultiSegmentTimeout(tc.units, tc.per, tc.minT, tc.maxT); got != tc.want {
			t.Fatalf("scaledMultiSegmentTimeout(%d, %v, %v, %v) = %v, want %v", tc.units, tc.per, tc.minT, tc.maxT, got, tc.want)
		}
	}
}

func TestDirectorResumeSkipsCompletedAndExtractsLastFrameOnlyBeforePending(t *testing.T) {
	env := newV2TestEnv(t, "ws_chk_dir")
	defer env.closeFn()
	ctx := context.Background()
	taskID := "tsk_dir_ckpt_1"

	seg1, err := saveAndRegisterAsset(ctx, env.deps, env.wsID, "u_1", "video", "director_seg", "dir_chk_seg01.mp4", "video/mp4", taskID, "segment", []byte("ftypisom-seg1"), nil)
	if err != nil {
		t.Fatalf("注册第 1 段资产失败: %v", err)
	}
	seg2, err := saveAndRegisterAsset(ctx, env.deps, env.wsID, "u_1", "video", "director_seg", "dir_chk_seg02.mp4", "video/mp4", taskID, "segment", []byte("ftypisom-seg2"), nil)
	if err != nil {
		t.Fatalf("注册第 2 段资产失败: %v", err)
	}
	segEmpty, err := saveAndRegisterAsset(ctx, env.deps, env.wsID, "u_1", "video", "director_seg", "dir_chk_seg03_broken.mp4", "video/mp4", taskID, "segment", []byte("x"), nil)
	if err != nil {
		t.Fatalf("注册第 3 段损坏占位失败: %v", err)
	}
	if tErr := os.Truncate(segEmpty.AbsPath, 0); tErr != nil {
		t.Fatalf("截断空文件失败: %v", tErr)
	}
	refImg, err := saveAndRegisterAsset(ctx, env.deps, env.wsID, "u_1", "image", "upload", "anchor.png", "image/png", "", "", makeOpaqueRGBPNG(t, 48, 48), nil)
	if err != nil {
		t.Fatalf("注册参考图失败: %v", err)
	}

	recordMemDirectorSegment(env.wsID, taskID, reusableDirectorSegment{SegIndex: 1, AssetID: seg1.ID, AbsPath: seg1.AbsPath, Filename: seg1.Filename})
	recordMemDirectorSegment(env.wsID, taskID, reusableDirectorSegment{SegIndex: 2, AssetID: seg2.ID, AbsPath: seg2.AbsPath, Filename: seg2.Filename})
	recordMemDirectorSegment(env.wsID, taskID, reusableDirectorSegment{SegIndex: 3, AssetID: segEmpty.ID, AbsPath: segEmpty.AbsPath, Filename: segEmpty.Filename})

	reused, err := loadReusableDirectorSegments(ctx, env.deps, env.wsID, taskID)
	if err != nil {
		t.Fatalf("加载可复用导演分段失败: %v", err)
	}
	if len(reused) != 2 || reused[1].AssetID != seg1.ID || reused[2].AssetID != seg2.ID {
		t.Fatalf("应仅复用非空且落盘存在的第 1~2 段，实际: %+v", reused)
	}

	var mu sync.Mutex
	var h3Count int
	var lastFrameFiles []string
	samplePNG := makeOpaqueRGBPNG(t, 64, 48)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/videos/sync":
			mu.Lock()
			h3Count++
			mu.Unlock()
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("ftypisom-mock-resumed-seg"))
		case "/v1/media/last-frame":
			_ = r.ParseMultipartForm(16 << 20)
			fname := ""
			if files := r.MultipartForm.File["video"]; len(files) > 0 {
				fname = files[0].Filename
			}
			mu.Lock()
			lastFrameFiles = append(lastFrameFiles, fname)
			mu.Unlock()
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(samplePNG)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cfg := env.deps.Config.SRVOR
	cfg.VideoURL = srv.URL
	cfg.SubtitleURL = srv.URL
	cfg.GatewayURL = ""
	env.deps.SRVOR = srvor.NewClient(cfg)

	segs := []directorSegmentInput{
		{Index: 1, Mode: "i2v", DurationSec: 4, Prompt: "镜头 1", ChainLastFrame: true},
		{Index: 2, Mode: "i2v", DurationSec: 4, Prompt: "镜头 2", ChainLastFrame: true},
		{Index: 3, Mode: "i2v", DurationSec: 4, Prompt: "镜头 3", ChainLastFrame: true},
		{Index: 4, Mode: "i2v", DurationSec: 4, Prompt: "镜头 4", ChainLastFrame: true},
	}
	runMask := map[int]bool{-1: true}
	for i, seg := range segs {
		if _, hit := findReusableSegment(reused, i, seg); !hit {
			runMask[i] = true
		}
	}

	finalAsset, doneSegs, err := executeDirectorPipelineWithOptions(
		ctx, env.deps, env.wsID, "u_1", taskID, "DIRECTOR_TESTED8", "ref2v_turbo8", 9, 768,
		directorCommonParams{ImageAssetIDs: []string{refImg.ID}, AspectRatio: "16:9", FPS: 24},
		segs, directorExecOptions{RunMask: runMask, ReusedSegments: reused},
	)
	if err != nil || finalAsset == nil || len(doneSegs) != 4 {
		t.Fatalf("断点续跑导演管线失败: err=%v asset=%+v done=%d", err, finalAsset, len(doneSegs))
	}
	mu.Lock()
	gotH3 := h3Count
	gotLF := append([]string(nil), lastFrameFiles...)
	mu.Unlock()
	if gotH3 != 2 {
		t.Fatalf("断点续跑仅应新渲染第 3~4 段(2次 H3)，实际 %d 次", gotH3)
	}
	if len(gotLF) != 2 || gotLF[0] != seg2.Filename || !strings.Contains(gotLF[1], "seg03") {
		t.Fatalf("复用第 1~2 段时只应在进入第 3 段前抽取第 2 段尾帧，实际尾帧调用序列: %v", gotLF)
	}
	if !doneSegs[0].Reused || !doneSegs[1].Reused || doneSegs[2].Reused || doneSegs[3].Reused {
		t.Fatalf("分段复用标记错误: %+v", doneSegs)
	}
}

func TestDirectorI2VIndependentKeyframesNoFrameIndicesAndFACSGuards(t *testing.T) {
	env := newV2TestEnv(t, "ws_chk_i2v_fix")
	defer env.closeFn()
	ctx := context.Background()

	var refs []string
	for i := 1; i <= 3; i++ {
		a, err := saveAndRegisterAsset(ctx, env.deps, env.wsID, "u_1", "image", "grid_storyboard_cell", "shot.png", "image/png", "", "", makeOpaqueRGBPNG(t, 48, 48), nil)
		if err != nil {
			t.Fatalf("注册首帧 #%d 失败: %v", i, err)
		}
		refs = append(refs, a.ID)
	}

	type h3CallCapture struct {
		SingleRef bool
		MultiRef  int
		Steps     string
		Prompt    string
		NegPrompt string
		Extra     map[string]any
	}
	var mu sync.Mutex
	var calls []h3CallCapture
	var lastFrameCalls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/videos/sync":
			_ = r.ParseMultipartForm(16 << 20)
			var ex map[string]any
			_ = json.Unmarshal([]byte(r.FormValue("extra_params")), &ex)
			mu.Lock()
			calls = append(calls, h3CallCapture{
				SingleRef: len(r.MultipartForm.File["input_reference"]) == 1,
				MultiRef:  len(r.MultipartForm.File["input_references"]),
				Steps:     r.FormValue("num_inference_steps"),
				Prompt:    r.FormValue("prompt"),
				NegPrompt: r.FormValue("negative_prompt"),
				Extra:     ex,
			})
			mu.Unlock()
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("ftypisom-mock-seg"))
		case "/v1/media/last-frame":
			mu.Lock()
			lastFrameCalls++
			mu.Unlock()
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(makeOpaqueRGBPNG(t, 48, 48))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cfg := env.deps.Config.SRVOR
	cfg.VideoURL = srv.URL
	cfg.SubtitleURL = srv.URL
	cfg.GatewayURL = ""
	env.deps.SRVOR = srvor.NewClient(cfg)

	segs := []directorSegmentInput{
		{Index: 1, Mode: "i2v", DurationSec: 4, Prompt: "Wide shot panning across misty town.", ReferenceAssetIDs: []string{refs[0]}, ChainLastFrame: true},
		{Index: 2, Mode: "i2v", DurationSec: 4, Prompt: "Close-up of letter with wax seal.", ReferenceAssetIDs: []string{refs[1]}, ChainLastFrame: true},
		{Index: 3, Mode: "i2v", DurationSec: 4, Prompt: "Medium shot on covered boat.", ReferenceAssetIDs: []string{refs[2]}, ChainLastFrame: true},
	}
	_, done, err := executeDirectorPipelineWithOptions(
		ctx, env.deps, env.wsID, "u_1", "tsk_i2v_fix", "DIRECTOR_TESTED8", "ref2v_turbo8", 9, 768,
		directorCommonParams{AspectRatio: "16:9", FPS: 24, SoundMode: "ambient"},
		segs, directorExecOptions{},
	)
	if err != nil || len(done) != 3 {
		t.Fatalf("i2v 独立首帧管线执行失败: err=%v done=%d", err, len(done))
	}
	mu.Lock()
	defer mu.Unlock()
	if lastFrameCalls != 0 {
		t.Fatalf("每段已有独立首帧图时禁止抽取尾帧，实际 ExtractLastFrame=%d", lastFrameCalls)
	}
	if len(calls) != 3 {
		t.Fatalf("期望 3 次 H3 调用，实际 %d", len(calls))
	}
	for i, c := range calls {
		if !c.SingleRef || c.MultiRef != 0 || c.Extra["frame_indices"] != nil {
			t.Fatalf("第 %d 段不得拼成 2 图或触发 frame_indices:[0,-1]: %+v", i+1, c)
		}
		if c.Steps != "9" || c.Extra["anti_liquify"] != "balanced" {
			t.Fatalf("第 %d 段期望 steps=9(v1.2 8步) 与 anti_liquify=balanced: steps=%s extra=%+v", i+1, c.Steps, c.Extra)
		}
		if !strings.Contains(c.Prompt, "non_diegetic_music: N/A") || !strings.Contains(c.NegPrompt, "facial distortion") || !strings.Contains(c.NegPrompt, "gibberish speech") {
			t.Fatalf("第 %d 段未自动封装无对白防乱码声场协议或 FACS 防畸变负向约束: prompt=%q neg=%q", i+1, c.Prompt, c.NegPrompt)
		}
	}
}

func TestGridAtmosphereExtractionAndPureEnvDetection(t *testing.T) {
	bible := "主角为短发干练女记者，着卡其风衣与深色牛仔裤，神情冷峻专注。场景涵盖江南青石板街、老茶馆。光线从清晨冷调阴雨过渡至黄昏暖金逆光，色彩以青灰水墨基调为主，营造悬疑电影质感。"
	atmo := extractAtmosphereStyleOnly(bible)
	if strings.Contains(atmo, "女记者") || strings.Contains(atmo, "卡其风衣") || strings.Contains(atmo, "牛仔裤") {
		t.Fatalf("extractAtmosphereStyleOnly 必须剥离人物外貌穿搭句，实际: %q", atmo)
	}
	if !strings.Contains(atmo, "黄昏暖金逆光") || !strings.Contains(atmo, "青灰水墨基调") {
		t.Fatalf("extractAtmosphereStyleOnly 应保留光影色调描述，实际: %q", atmo)
	}
	if pureChar := extractAtmosphereStyleOnly("主角为短发女记者，穿风衣和牛仔裤。"); pureChar != "" {
		t.Fatalf("纯人物设定应过滤为空串，实际: %q", pureChar)
	}

	pureShot := gridStoryboardShotMeta{
		Title: "镜22 夕阳破云", ShotSize: "大远景",
		VisualPrompt: "大远景仰拍天空，厚重云层被夕阳撕开一道口子，金色光芒洒向江面",
		MotionPrompt: "High angle wide shot of clouds breaking for golden sunset light.",
	}
	if !shotIsPureEnvironmentOrProp(pureShot) {
		t.Fatalf("纯天空夕阳空镜应判定为 pure env: %+v", pureShot)
	}
	charShot := gridStoryboardShotMeta{
		Title: "镜21 回望确认", ShotSize: "近景",
		VisualPrompt: "女记者坐在船头回头望向岸边，神情警觉",
		MotionPrompt: "Close-up of the reporter sitting on the boat bow looking back.",
	}
	if shotIsPureEnvironmentOrProp(charShot) {
		t.Fatalf("船头回望人物特写不应误判为纯空镜: %+v", charShot)
	}
}

func TestDirectorFL2VChainTailAndCinema21NoDowngrade(t *testing.T) {
	env := newV2TestEnv(t, "ws_chk_dir_fl2v_chain")
	defer env.closeFn()
	ctx := context.Background()

	refA, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "u_1", "image", "grid_storyboard_cell", "s1.png", "image/png", "", "", makeOpaqueRGBPNG(t, 48, 48), nil)
	refB, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "u_1", "image", "grid_storyboard_cell", "s2.png", "image/png", "", "", makeOpaqueRGBPNG(t, 48, 48), nil)

	var mu sync.Mutex
	var stepsGot []string
	var tasksGot []string
	var refCounts []int
	var lfCalls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/videos/sync":
			_ = r.ParseMultipartForm(16 << 20)
			var ex map[string]any
			_ = json.Unmarshal([]byte(r.FormValue("extra_params")), &ex)
			mu.Lock()
			stepsGot = append(stepsGot, r.FormValue("num_inference_steps"))
			tasksGot = append(tasksGot, firstNonEmptyStr(ex, "task"))
			refCounts = append(refCounts, len(r.MultipartForm.File["input_reference"])+len(r.MultipartForm.File["input_references"]))
			mu.Unlock()
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("ftypisom-mock-seg"))
		case "/v1/media/last-frame":
			mu.Lock()
			lfCalls++
			mu.Unlock()
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(makeOpaqueRGBPNG(t, 48, 48))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cfg := env.deps.Config.SRVOR
	cfg.VideoURL = srv.URL
	cfg.SubtitleURL = srv.URL
	cfg.GatewayURL = ""
	env.deps.SRVOR = srvor.NewClient(cfg)

	staleLowSteps := 9
	segs := []directorSegmentInput{
		{Index: 1, Mode: "fl2v", DurationSec: 4, Prompt: "First continuous shot.", ReferenceAssetIDs: []string{refA.ID, refB.ID}, ChainLastFrame: false},
		{Index: 2, Mode: "fl2v", DurationSec: 4, Prompt: "Tail continuous shot.", ChainLastFrame: true},
	}
	wf := allowedDirectorWorkflows["DIRECTOR_CINEMA_21"]
	_, done, err := executeDirectorPipelineWithOptions(
		ctx, env.deps, env.wsID, "u_1", "tsk_fl2v_tail", "DIRECTOR_CINEMA_21", wf.TurboMode, wf.Steps, wf.ShortEdge,
		directorCommonParams{AspectRatio: "16:9", FPS: 24, SoundMode: "ambient", NumInferenceSteps: &staleLowSteps},
		segs, directorExecOptions{},
	)
	if err != nil || len(done) != 2 {
		t.Fatalf("导演台 DIRECTOR_CINEMA_21 fl2v 尾链执行失败: err=%v done=%d", err, len(done))
	}
	mu.Lock()
	defer mu.Unlock()
	if lfCalls != 1 || len(stepsGot) != 2 || stepsGot[0] != "21" || stepsGot[1] != "21" {
		t.Fatalf("DIRECTOR_CINEMA_21 必须抽取1次尾帧且保持 21 步不降级: lf=%d steps=%v", lfCalls, stepsGot)
	}
	if tasksGot[1] != "fl2va" || refCounts[1] != 1 {
		t.Fatalf("fl2v 连续链尾段应复用上段尾帧继续 fl2va(1图) 而非退化 t2va: tasks=%v refs=%v", tasksGot, refCounts)
	}
	env.mu.Lock()
	defer env.mu.Unlock()
	var concatCall *v2MediaRecord
	for i := len(env.mCalls) - 1; i >= 0; i-- {
		if env.mCalls[i].Path == "/internal/v1/video/concat" {
			cp := env.mCalls[i]
			concatCall = &cp
			break
		}
	}
	if concatCall == nil || toInt(concatCall.Body["crf"]) != 16 {
		t.Fatalf("导演台拼接应使用 crf=16 高清编码: %+v", concatCall)
	}
	tsf, _ := concatCall.Body["trim_start_frames"].([]any)
	if len(tsf) != 2 || toInt(tsf[0]) != 0 || toInt(tsf[1]) != 1 {
		t.Fatalf("导演台连续链拼接期望 trim_start_frames=[0,1]，实际: %+v", concatCall.Body["trim_start_frames"])
	}
}
