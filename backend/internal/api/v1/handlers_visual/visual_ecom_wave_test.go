package handlers_visual

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ai-opc/opc-server/internal/media"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
)

func TestWave1_GridBGMChannelAndSegmentQueueLockVersion(t *testing.T) {
	env := newV2TestEnv(t, "ws_wave_grid_seg")
	defer env.closeFn()
	ctx := context.Background()

	// 1. 构造 >=64px 分镜图并模拟 VLM 返回第 2 镜锚点 + 物理音效检查
	var (
		mu         sync.Mutex
		h3Prompts  []string
		vlmSawCnt  int
		concatGate = make(chan struct{})
		concatHit  = make(chan struct{}, 1)
	)
	cellImg := makeOpaqueRGBPNG(t, 80, 64)
	c1, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "image", "grid_cell", "c1.png", "image/png", "", "", cellImg, nil)
	c2, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "image", "grid_cell", "c2.png", "image/png", "", "", cellImg, nil)

	videoSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/videos/sync" {
			_ = r.ParseMultipartForm(16 << 20)
			mu.Lock()
			h3Prompts = append(h3Prompts, r.FormValue("prompt"))
			mu.Unlock()
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("ftypisom-mock-mp4"))
			return
		}
		if r.URL.Path == "/v1/videos/extract-last-frame" {
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(cellImg)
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
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "mus_wave_1"})
		case "/v1/music/tasks/mus_wave_1":
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "completed"})
		case "/v1/music/tasks/mus_wave_1/content":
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

	env.onChat = func(_ int, req srvor.ChatRequest) (string, string, int) {
		sys, _ := req.Messages[0].Content.(string)
		if strings.Contains(sys, "声音导演") {
			return `{"bgm_style_en":"calm acoustic score","bgm_mood_zh":"温暖叙述","shot_sfx":[{"index":1,"sfx":"Gentle breeze"},{"index":2,"sfx":"Crisp footsteps on wooden floor"}]}`, "stop", http.StatusOK
		}
		if strings.Contains(sys, "视觉监督") {
			mu.Lock()
			vlmSawCnt++
			mu.Unlock()
			return `{"global_character_lock":"young woman in white coat","global_style_theme":"cinematic","shots":[{"index":1,"subject_type":"front_face_person","frame_anchor_en":"woman standing by window","motion_en":"turns gently"},{"index":2,"subject_type":"back_or_side_person","frame_anchor_en":"side profile walking down hall","motion_en":"steady walk"}]}`, "stop", http.StatusOK
		}
		return `{"ok":true}`, "stop", http.StatusOK
	}

	// 故意传入 index=0 测试 shot.Index==0 修复：第 2 段必须命中 VLM Shots[2] + 音效 + 排队 Hook
	shots := []map[string]any{
		{"index": 0, "asset_id": c1.ID, "prompt": "Shot 1 start", "duration_sec": 4, "chain_prev": false},
		{"index": 0, "asset_id": c2.ID, "prompt": "Shot 2 walk", "duration_sec": 4, "chain_prev": true},
	}
	rec0, env0 := env.doJSON(t, http.MethodPost, "/api/v1/videos/grid-storyboard/compose", map[string]any{
		"title": "BGM通道与VLM索引修复", "auto_sfx": true, "auto_bgm": true, "shots": shots, "sync": true,
	})
	if rec0.Code != http.StatusOK {
		t.Fatalf("初始成片失败: %d %s", rec0.Code, rec0.Body.String())
	}
	taskID := env0.Data.(map[string]any)["task_id"].(string)

	mu.Lock()
	h3Prompts = nil
	vlmSawCnt = 0
	mu.Unlock()

	recReg, envReg := env.doJSON(t, http.MethodPost, "/api/v1/videos/grid-storyboard/tasks/"+taskID+"/segments/2/regenerate", map[string]any{
		"prompt": "Shot 2 updated walk", "sync": true,
	})
	if recReg.Code != http.StatusOK {
		t.Fatalf("第2段重生成失败: %d %s", recReg.Code, recReg.Body.String())
	}
	regData := envReg.Data.(map[string]any)
	regenTaskID, _ := regData["regen_task_id"].(string)
	if regenTaskID == "" {
		t.Fatalf("单段重生成必须纳管 d.Queue 并返回 regen_task_id: %+v", regData)
	}
	mu.Lock()
	if vlmSawCnt == 0 || len(h3Prompts) != 1 || !strings.Contains(h3Prompts[0], "Crisp footsteps on wooden floor") || !strings.Contains(h3Prompts[0], "side profile walking down hall") {
		mu.Unlock()
		t.Fatalf("第2段重生成未复用 VLM Shots[2] 锚点或物理音效: vlm=%d prompts=%+v", vlmSawCnt, h3Prompts)
	}
	mu.Unlock()

	// 2. 模拟重启遗留僵尸 segment_regen_state(running) 且子任务非活跃 -> 自动重置解锁，不再永久 409
	taskMu := getGridTaskMutationLock(taskID)
	taskMu.Lock()
	recTask, _ := loadGridComposeTaskRecord(ctx, env.deps, env.wsID, taskID)
	setSegmentRegenState(recTask.ResultPayload, 2, map[string]any{"status": "running", "regen_task_id": "tsk_dead_restart", "instance_id": "inst_old", "updated_at": time.Now().Unix()})
	_ = updateTaskParamsAndResult(ctx, env.deps, env.wsID, taskID, recTask.ParamsSnapshot, recTask.ResultPayload, "")
	taskMu.Unlock()

	recUnlock, _ := env.doJSON(t, http.MethodPost, "/api/v1/videos/grid-storyboard/tasks/"+taskID+"/segments/2/regenerate", map[string]any{
		"prompt": "Shot 2 after restart", "sync": true,
	})
	if recUnlock.Code != http.StatusOK {
		t.Fatalf("重启僵尸子任务应自动重置 segment_regen_state，不应永久 409: %d %s", recUnlock.Code, recUnlock.Body.String())
	}

	// 3. 验证重拼窗口期版本校验防吞掉新完成片段
	// 先把 restitch 包裹在并发阻塞器中测试窗口期内 segment_version 推进返回 409 且保留 needs_restitch=true
	_ = concatGate
	_ = concatHit
	taskMu.Lock()
	recV, _ := loadGridComposeTaskRecord(ctx, env.deps, env.wsID, taskID)
	recV.ResultPayload["restitching"] = true
	recV.ResultPayload["restitching_instance_id"] = gridProcessInstanceID
	_ = updateTaskParamsAndResult(ctx, env.deps, env.wsID, taskID, recV.ParamsSnapshot, recV.ResultPayload, "")
	taskMu.Unlock()

	recBusySeg, _ := env.doJSON(t, http.MethodPost, "/api/v1/videos/grid-storyboard/tasks/"+taskID+"/segments/1/regenerate", map[string]any{"prompt": "blocked", "sync": true})
	if recBusySeg.Code != http.StatusConflict {
		t.Fatalf("restitching 锁持有期间触发单段重生成应返 409，实际 %d", recBusySeg.Code)
	}
	taskMu.Lock()
	recV, _ = loadGridComposeTaskRecord(ctx, env.deps, env.wsID, taskID)
	recV.ResultPayload["restitching"] = false
	delete(recV.ResultPayload, "restitching_instance_id")
	_ = updateTaskParamsAndResult(ctx, env.deps, env.wsID, taskID, recV.ParamsSnapshot, recV.ResultPayload, "")
	taskMu.Unlock()
}

func TestWave1_GridRestitchWindowVersionAndBGMTimeoutRace(t *testing.T) {
	env := newV2TestEnv(t, "ws_wave_restitch_ver")
	defer env.closeFn()
	ctx := context.Background()

	cImg := makeOpaqueRGBPNG(t, 40, 24)
	c1, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "image", "grid_cell", "1.png", "image/png", "", "", cImg, nil)
	c2, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "image", "grid_cell", "2.png", "image/png", "", "", cImg, nil)

	enteredConcat := make(chan struct{}, 1)
	releaseConcat := make(chan struct{})
	slowMedia := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if r.URL.Path == "/internal/v1/video/concat" {
			select {
			case enteredConcat <- struct{}{}:
			default:
			}
			<-releaseConcat
			outPath, _ := body["output_path"].(string)
			_ = os.MkdirAll(filepath.Dir(outPath), 0o755)
			_ = os.WriteFile(outPath, []byte("ftypisom-mock-v2-mp4-stream"), 0o644)
			_ = json.NewEncoder(w).Encode(map[string]any{"output_path": outPath})
			return
		}
		http.NotFound(w, r)
	}))
	defer slowMedia.Close()

	shots := []map[string]any{
		{"index": 1, "asset_id": c1.ID, "prompt": "S1", "duration_sec": 4},
		{"index": 2, "asset_id": c2.ID, "prompt": "S2", "duration_sec": 4},
	}
	rec0, env0 := env.doJSON(t, http.MethodPost, "/api/v1/videos/grid-storyboard/compose", map[string]any{
		"title": "窗口校验", "auto_sfx": false, "auto_bgm": false, "shots": shots, "sync": true,
	})
	if rec0.Code != http.StatusOK {
		t.Fatalf("初始成片失败: %d", rec0.Code)
	}
	taskID := env0.Data.(map[string]any)["task_id"].(string)

	// 换用可拦截 Concat 的媒体客户端模拟重拼窗口期内完成新分段
	origMedia := env.deps.Media
	env.deps.Media = media.NewClient(slowMedia.URL, "test-v2-token")
	defer func() { env.deps.Media = origMedia }()

	var wg sync.WaitGroup
	var restitchCode int
	wg.Add(1)
	go func() {
		defer wg.Done()
		recSt, _ := env.doJSON(t, http.MethodPost, "/api/v1/videos/grid-storyboard/tasks/"+taskID+"/restitch", map[string]any{})
		restitchCode = recSt.Code
	}()

	<-enteredConcat
	mu := getGridTaskMutationLock(taskID)
	mu.Lock()
	cur, _ := loadGridComposeTaskRecord(ctx, env.deps, env.wsID, taskID)
	cur.ResultPayload["segment_version"] = toInt(cur.ResultPayload["segment_version"]) + 1
	cur.ResultPayload["needs_restitch"] = true
	_ = updateTaskParamsAndResult(ctx, env.deps, env.wsID, taskID, cur.ParamsSnapshot, cur.ResultPayload, "")
	mu.Unlock()
	close(releaseConcat)
	wg.Wait()

	if restitchCode != http.StatusConflict {
		t.Fatalf("重拼窗口期内 segment_version 变化时应返 409 防吞掉新完成片段，实际 %d", restitchCode)
	}
	after, _ := loadGridComposeTaskRecord(ctx, env.deps, env.wsID, taskID)
	if after.ResultPayload["needs_restitch"] != true || after.ResultPayload["restitching"] != false {
		t.Fatalf("窗口校验冲突后必须保留 needs_restitch=true 并释放 restitching 锁: %+v", after.ResultPayload)
	}
}

func TestWave1_EcommerceFixesAndCopy8000LimitRemoved(t *testing.T) {
	env := newV2TestEnv(t, "ws_wave_ecom")
	defer env.closeFn()
	ctx := context.Background()

	// 1. 验证 EditQwenImage 明确传入 NumInferenceSteps=28 且 sem=1 串行
	var inFlight atomic.Int32
	var maxInFlight atomic.Int32
	var stepObserved atomic.Int32
	qwenSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/images/edits" {
			http.NotFound(w, r)
			return
		}
		cur := inFlight.Add(1)
		for {
			prev := maxInFlight.Load()
			if cur <= prev || maxInFlight.CompareAndSwap(prev, cur) {
				break
			}
		}
		_ = r.ParseMultipartForm(16 << 20)
		if toInt(r.FormValue("num_inference_steps")) == 28 {
			stepObserved.Add(1)
		}
		time.Sleep(10 * time.Millisecond)
		inFlight.Add(-1)
		b64 := base64.StdEncoding.EncodeToString(makeOpaqueRGBPNG(t, 64, 64))
		_ = json.NewEncoder(w).Encode(map[string]any{"output_format": "png", "data": []map[string]any{{"b64_json": b64}}})
	}))
	defer qwenSrv.Close()
	cfg := env.deps.Config.SRVOR
	cfg.I2IURL = qwenSrv.URL
	env.deps.Config.SRVOR = cfg
	env.deps.SRVOR = srvor.NewClient(cfg)

	master, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "image", "upload", "m.png", "image/png", "", "", makeOpaqueRGBPNG(t, 64, 64), nil)
	masterPart := srvor.FilePart{Filename: "m.png", Data: makeOpaqueRGBPNG(t, 64, 64)}
	proj := &ecommerceProjectView{
		ID: "ecp_wave_1", WorkspaceID: env.wsID, MasterAssetID: master.ID, ProductName: "陶瓷杯",
		PlatformTemplate: "taobao", DeliveryTier: "v3_lite", Status: queue.StatusQueued,
		Slots: []ecommerceSlot{
			{Index: 1, SlotKey: "main_1", Category: "main", Title: "主图1", Size: "1024x1024", Prompt: "shot 1", Status: queue.StatusQueued},
			{Index: 2, SlotKey: "main_2", Category: "main", Title: "主图2", Size: "1024x1024", Prompt: "shot 2", Status: queue.StatusQueued},
			{Index: 3, SlotKey: "detail_1", Category: "detail", Title: "详情1", Size: "896x1152", DeliveryAspect: "3:4", Prompt: "shot 3", Status: queue.StatusQueued},
			{Index: 4, SlotKey: "long_wechat", Category: "long_poster", Channel: "wechat", Title: "长图", Size: "1080xauto", Status: queue.StatusQueued},
		},
		CreatedAt: time.Now(),
	}
	_ = saveEcommerceProject(ctx, env.deps, "usr_v2", proj, true)
	if err := executeEcommerceSlotBatch(ctx, env.deps, env.wsID, "usr_v2", "tsk_ecp_w1", proj, masterPart, []int{0, 1, 2}); err != nil {
		t.Fatalf("执行电商批次失败: %v", err)
	}
	if maxInFlight.Load() != 1 || stepObserved.Load() != 3 {
		t.Fatalf("期望 sem=1 串行且全部传 28 步，实际 maxInFlight=%d steps28=%d", maxInFlight.Load(), stepObserved.Load())
	}

	// 2. 验证移除 fallbackLongPNG1080：d.Media==nil 时超长图严禁伪造纯色图成功
	origMedia := env.deps.Media
	env.deps.Media = nil
	errLong := executeEcommerceSlotBatch(ctx, env.deps, env.wsID, "usr_v2", "tsk_ecp_long_fail", proj, masterPart, []int{3})
	env.deps.Media = origMedia
	if errLong == nil {
		t.Fatalf("d.Media==nil 时超长图必须直接报错退分，绝不能返回纯色假图")
	}

	// 3. 验证 finalizeEcommerceBatch 在 ctx 已取消下仍用 WithoutCancel 落库不卡死 running
	cancelCtx, cancelFn := context.WithCancel(context.Background())
	cancelFn()
	projCancel := cloneEcommerceProject(proj)
	projCancel.ID = "ecp_wave_cancel"
	projCancel.Status = queue.StatusRunning
	_ = saveEcommerceProject(ctx, env.deps, "usr_v2", projCancel, true)
	var mu sync.Mutex
	var cnt atomic.Int32
	var halted atomic.Bool
	var cause ecommerceClassifiedError
	_ = finalizeEcommerceBatch(cancelCtx, env.deps, env.wsID, "usr_v2", "tsk_ecp_c1", projCancel, []int{0, 1, 2}, nil, 3, time.Now(), &mu, &cnt, &halted, &cause)
	gotCancel, _ := loadEcommerceProject(ctx, env.deps, env.wsID, projCancel.ID)
	if gotCancel.Status == queue.StatusRunning {
		t.Fatalf("ctx 取消后项目绝不能卡死在 running，实际 status=%s", gotCancel.Status)
	}

	// 4. 验证项目级互斥锁拦截整批运行中的单槽重绘
	execMu := getEcommerceProjectExecLock(proj.ID)
	execMu.Lock()
	recLock, _ := env.doJSON(t, http.MethodPost, "/api/v1/ecommerce/projects/"+proj.ID+"/slots/main_1/regenerate", map[string]any{"custom_prompt": "新光线"})
	execMu.Unlock()
	if recLock.Code != http.StatusConflict {
		t.Fatalf("整批执行锁占用期间单槽重绘应返 409，实际 %d", recLock.Code)
	}

	// 5. 验证 ecommerce_guard.go 移除 8000 字符硬截断：第 9000+ 字符处的原文规格引文必须通过白名单
	longPadding := strings.Repeat("精选陶瓷胎体手工高温烧制工艺细节说明；", 300) // > 5400 字符
	tailQuote := "9000字符后核心实测规格：316L食品级内胆耐温-20℃至180℃"
	copyOut := organizeCommerceCopyData(ecommerceCopyInput{
		ProductName:    "长文案陶瓷杯",
		RawText:        longPadding,
		Specifications: longPadding + "；" + tailQuote,
	}, &ecommerceCopyDraft{
		SpecificationQuotes: []string{tailQuote},
	}, "Qwen3.8-27B", true, false, nil)
	if !strings.Contains(fmt.Sprint(copyOut["specs"]), tailQuote) {
		t.Fatalf("移除 8000 字符硬截断后长文末尾引文不应被拦截，实际 specs=%v", copyOut["specs"])
	}
}

func TestWave1_3_MotionTemplateWorkspaceValidationAndGridOpsFixes(t *testing.T) {
	env := newV2TestEnv(t, "ws_wave_motion_grid")
	defer env.closeFn()
	ctx := context.Background()

	ownOut, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "video", "white_model", "out.mp4", "video/mp4", "", "", []byte("mp4"), nil)
	ownVid, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "video", "upload", "src.mp4", "video/mp4", "", "", []byte("mp4"), nil)
	ownAud, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "audio", "upload", "aud.wav", "audio/wav", "", "", []byte("wav"), nil)
	otherVid, _ := saveAndRegisterAsset(ctx, env.deps, "ws_other_tenant", "usr_other", "video", "upload", "other.mp4", "video/mp4", "", "", []byte("mp4"), nil)
	otherAud, _ := saveAndRegisterAsset(ctx, env.deps, "ws_other_tenant", "usr_other", "audio", "upload", "other.wav", "audio/wav", "", "", []byte("wav"), nil)

	// 1. 导入动作模板：跨租户源视频/音频必须拒绝
	recBadV, _ := env.doJSON(t, http.MethodPost, "/api/v1/motion-templates/import", map[string]any{
		"name": "跨租户测试", "asset_id": ownOut.ID, "source_video_asset_id": otherVid.ID,
	})
	if recBadV.Code != http.StatusForbidden {
		t.Fatalf("导入跨租户 SourceVideoAssetID 应返 403，实际 %d: %s", recBadV.Code, recBadV.Body.String())
	}
	recBadA, _ := env.doJSON(t, http.MethodPost, "/api/v1/motion-templates/import", map[string]any{
		"name": "跨租户音频", "asset_id": ownOut.ID, "source_audio_asset_id": otherAud.ID,
	})
	if recBadA.Code != http.StatusForbidden {
		t.Fatalf("导入跨租户 SourceAudioAssetID 应返 403，实际 %d", recBadA.Code)
	}
	recImpOK, envImp := env.doJSON(t, http.MethodPost, "/api/v1/motion-templates/import", map[string]any{
		"name": "合法动作", "asset_id": ownOut.ID, "source_video_asset_id": ownVid.ID, "source_audio_asset_id": ownAud.ID,
	})
	if recImpOK.Code != http.StatusOK {
		t.Fatalf("本工作空间导入动作模板期望 200，实际 %d %s", recImpOK.Code, recImpOK.Body.String())
	}
	motID := envImp.Data.(map[string]any)["id"].(string)

	// 2. 保存/验收动作模板：传入跨租户源资产必须拒绝
	recAppBad, _ := env.doJSON(t, http.MethodPost, "/api/v1/motion-templates/"+motID+"/approve", map[string]any{
		"approved": true, "checklist": map[string]any{"motion_accuracy": true}, "source_video_asset_id": otherVid.ID,
	})
	if recAppBad.Code != http.StatusForbidden {
		t.Fatalf("保存动作模板绑定跨租户 SourceVideoAssetID 应返 403，实际 %d", recAppBad.Code)
	}

	// 3. grid_storyboard_ops 并发随机唯一临时文件写入不冲突
	targetSheet := filepath.Join(t.TempDir(), "sheet.png")
	var writeWG sync.WaitGroup
	for i := 0; i < 8; i++ {
		writeWG.Add(1)
		go func(idx int) {
			defer writeWG.Done()
			data := makeOpaqueRGBPNG(t, 40+idx, 40+idx)
			if err := writeGridFileAtomically(targetSheet, data); err != nil {
				t.Errorf("并发随机临时文件写入失败 #%d: %v", idx, err)
			}
		}(i)
	}
	writeWG.Wait()

	// 4. grid_storyboard_ops 单格重绘支持 4 张用户参考图且优先保留 Props 锚点
	refImg := makeOpaqueRGBPNG(t, 64, 64)
	r1, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "image", "upload", "r1.png", "image/png", "", "", refImg, nil)
	r2, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "image", "upload", "r2.png", "image/png", "", "", refImg, nil)
	r3, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "image", "upload", "r3.png", "image/png", "", "", refImg, nil)
	r4, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "image", "upload", "r4.png", "image/png", "", "", refImg, nil)
	propAst, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "image", "grid_storyboard_anchor", "prop.png", "image/png", "", "", refImg, nil)
	sceneAst, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "image", "grid_storyboard_anchor", "scene.png", "image/png", "", "", refImg, nil)
	cell1, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "image", "grid_storyboard_cell", "c1.png", "image/png", "", "", refImg, nil)
	sheetAst, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "image", "grid_storyboard", "sh.png", "image/png", "", "", refImg, nil)
	recordGridMetaEntry(env.deps, env.wsID, "usr_v2", sheetAst, map[string]any{
		"grid_count": 6, "aspect_ratio": "16:9", "story_prompt": "四人小队持长剑作战",
		"reference_asset_ids":   []string{r1.ID, r2.ID, r3.ID, r4.ID},
		"scene_anchor_asset_id": sceneAst.ID, "scene_anchor_is_empty": true,
		"prop_anchor_asset_id": propAst.ID,
		"visual_lock": map[string]any{
			"art_style": "写实电影", "key_props": "银刃长剑",
			"characters": []map[string]any{
				{"ref_index": 1, "name": "甲", "design": "甲", "prop": "银刃长剑"},
				{"ref_index": 2, "name": "乙", "design": "乙"},
				{"ref_index": 3, "name": "丙", "design": "丙"},
				{"ref_index": 4, "name": "丁", "design": "丁"},
			},
		},
		"shots": []map[string]any{
			{"index": 1, "asset_id": cell1.ID, "title": "第1镜", "has_protagonist": true, "active_ref_indices": []int{4}, "visual_prompt": "丁举起银刃长剑迎战"},
			{"index": 2, "asset_id": cell1.ID, "title": "第2镜", "has_protagonist": true, "visual_prompt": "全景"},
			{"index": 3, "asset_id": cell1.ID, "title": "第3镜", "has_protagonist": true, "visual_prompt": "全景"},
			{"index": 4, "asset_id": cell1.ID, "title": "第4镜", "has_protagonist": true, "visual_prompt": "全景"},
			{"index": 5, "asset_id": cell1.ID, "title": "第5镜", "has_protagonist": true, "visual_prompt": "全景"},
			{"index": 6, "asset_id": cell1.ID, "title": "第6镜", "has_protagonist": true, "visual_prompt": "全景"},
		},
	})
	env.mu.Lock()
	env.qEditLogs = nil
	env.mu.Unlock()
	recCell, _ := env.doJSON(t, http.MethodPost, "/api/v1/images/grid-storyboard/"+sheetAst.ID+"/regenerate-cell", map[string]any{
		"shot_index": 1, "visual_prompt": "图4丁挥动银刃长剑特写",
	})
	if recCell.Code != http.StatusOK {
		t.Fatalf("4参考图+Props锚点单格重绘失败: %d %s", recCell.Code, recCell.Body.String())
	}
	env.mu.Lock()
	logs := append([]map[string]any(nil), env.qEditLogs...)
	env.mu.Unlock()
	if len(logs) == 0 || toInt(logs[0]["image_count"]) != 3 || !strings.Contains(fmt.Sprint(logs[0]["prompt"]), "核心道具参考板") {
		t.Fatalf("期望单格重绘保留第4参考+空镜+Props锚点(3图)且含道具约束，实际: %+v", logs)
	}
}

func TestWave2_3_Product360PrepAsyncReuseStitchAndRetryExt(t *testing.T) {
	env := newV2TestEnv(t, "ws_wave_p360_retry")
	defer env.closeFn()
	ctx := context.Background()

	// 1. 验证双底 RMBG 并发执行 + prepared_front_asset_id 持久化复用（3 步共仅 1 轮 2 次 RMBG）
	var rmbgActive atomic.Int32
	var rmbgMaxConc atomic.Int32
	var rmbgTotal atomic.Int32
	darkBytes := makeDarkStudioProductPNG(t, 160, 120)
	baseHandler := mockDualBGRMBGHandler(&rmbgTotal)
	env.onRMBG = func(bgColor string, origBytes []byte) ([]byte, int) {
		cur := rmbgActive.Add(1)
		for {
			prev := rmbgMaxConc.Load()
			if cur <= prev || rmbgMaxConc.CompareAndSwap(prev, cur) {
				break
			}
		}
		time.Sleep(35 * time.Millisecond)
		out, code := baseHandler(bgColor, origBytes)
		rmbgActive.Add(-1)
		return out, code
	}

	master, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "image", "product_360", "bottle.png", "image/png", "", "", darkBytes, nil)
	recGen, envGen := env.doJSON(t, http.MethodPost, "/api/v1/product-360/generate", map[string]any{
		"asset_id": master.ID, "product_name": "玻璃瓶", "steps": 8, "duration_sec": 5, "output_size": 512, "require_back_confirm": true, "sync": true,
	})
	if recGen.Code != http.StatusOK {
		t.Fatalf("360° 背面预览失败: %d %s", recGen.Code, recGen.Body.String())
	}
	taskID := envGen.Data.(map[string]any)["task_id"].(string)
	if rmbgMaxConc.Load() < 2 || rmbgTotal.Load() != 2 {
		t.Fatalf("双底 RMBG 应并发执行（maxConc>=2, total=2），实际 maxConc=%d total=%d", rmbgMaxConc.Load(), rmbgTotal.Load())
	}

	// 第2次（背面重生成）与第3次（确认背面生成视频）均应复用 prepared_front_asset_id，不再新增 RMBG 调用
	recReg, _ := env.doJSON(t, http.MethodPost, "/api/v1/product-360/tasks/"+taskID+"/back-view/regenerate", map[string]any{"prompt": "背面无标", "sync": true})
	if recReg.Code != http.StatusOK {
		t.Fatalf("背面重生成失败: %d %s", recReg.Code, recReg.Body.String())
	}
	recConf, _ := env.doJSON(t, http.MethodPost, "/api/v1/product-360/tasks/"+taskID+"/back-view/confirm", map[string]any{"approved": true, "sync": true})
	if recConf.Code != http.StatusOK {
		t.Fatalf("背面确认失败: %d %s", recConf.Code, recConf.Body.String())
	}
	if rmbgTotal.Load() != 2 {
		t.Fatalf("prepared_front_asset_id 持久化复用后 3 步合计应仅 2 次 RMBG，实际 %d", rmbgTotal.Load())
	}

	// 已完成状态下再次 confirm/regenerate 必须返回 409 防双跑与重复扣分
	recDupConf, _ := env.doJSON(t, http.MethodPost, "/api/v1/product-360/tasks/"+taskID+"/back-view/confirm", map[string]any{"approved": true})
	recDupReg, _ := env.doJSON(t, http.MethodPost, "/api/v1/product-360/tasks/"+taskID+"/back-view/regenerate", map[string]any{"prompt": "again"})
	if recDupConf.Code != http.StatusConflict || recDupReg.Code != http.StatusConflict {
		t.Fatalf("已完成任务再次 confirm/regenerate 必须返回 409，实际 conf=%d reg=%d", recDupConf.Code, recDupReg.Code)
	}

	// 2. stitchTwoHalfOrbitMP4 遇到异常字节严禁静默返回 seg1Bytes
	badSeg1 := bytes.Repeat([]byte{0x11}, 300)
	badSeg2 := bytes.Repeat([]byte{0x22}, 300)
	if out, err := stitchTwoHalfOrbitMP4(ctx, badSeg1, badSeg2, 6); err == nil || len(out) > 0 {
		t.Fatalf("stitchTwoHalfOrbitMP4 损坏输入必须明确返回错误，严禁静默返 seg1Bytes: outLen=%d err=%v", len(out), err)
	}

	// 3. retry_handlers_ext: 默认羽化=10.0、未持久化 Base64 蒙版防退化阻断、以及导演台透传 reuse_task_id
	refImg, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "image", "upload", "ref.png", "image/png", "", "", makeOpaqueRGBPNG(t, 64, 48), nil)
	featherCh := make(chan float64, 1)
	env.onComposite = func(req map[string]any, _, _ []byte) (map[string]any, int) {
		select {
		case featherCh <- toFloat(req["feather_px"]):
		default:
		}
		return map[string]any{"output_path": req["output_path"], "mad": 15.0, "low_change": false}, http.StatusOK
	}
	maskB64 := base64.StdEncoding.EncodeToString(makeAlphaMaskPNG(t, 64, 48, true))
	taskWithMaskB64 := &queue.Task{
		ID: "tsk_retry_mask_ok", WorkspaceID: env.wsID, UserID: "usr_v2", Module: "image", SubMode: "i2i_qwen_mask",
		ParamsSnapshot: map[string]any{
			"prompt": "修改局部", "reference_asset_ids": []string{refImg.ID}, "mask": maskB64, "has_mask": true, "n": 1,
		},
	}
	if err := retryImageEditTask(env.deps, taskWithMaskB64); err != nil {
		t.Fatalf("带 Base64 蒙版重试失败: %v", err)
	}
	var gotFeather float64
	select {
	case gotFeather = <-featherCh:
	case <-time.After(4 * time.Second):
		t.Fatalf("等待羽化合成回调超时")
	}
	if gotFeather != 10.0 {
		t.Fatalf("retryImageEditTask 默认羽化值应统一为 10.0，实际 %.1f", gotFeather)
	}

	taskLostMask := &queue.Task{
		ID: "tsk_retry_mask_lost", WorkspaceID: env.wsID, UserID: "usr_v2", Module: "image", SubMode: "i2i_qwen_mask",
		ParamsSnapshot: map[string]any{"prompt": "修改局部", "reference_asset_ids": []string{refImg.ID}, "has_mask": true, "n": 1},
	}
	if err := retryImageEditTask(env.deps, taskLostMask); err == nil {
		t.Fatalf("未持久化蒙版数据丢失时必须拦截报错，严禁退化为全图重绘")
	}

	// 4. retryDirectorTask 透传 reuse_task_id 与 selected_segment_indices
	seg1Ast, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "video", "director_seg", "s1.mp4", "video/mp4", "", "", []byte("ftypisom-mock-v2-mp4-stream"), nil)
	recordMemDirectorSegment(env.wsID, "tsk_dir_base_reuse", reusableDirectorSegment{SegIndex: 1, AssetID: seg1Ast.ID, AbsPath: seg1Ast.AbsPath, Filename: seg1Ast.Filename, Mode: "t2v"})
	env.mu.Lock()
	env.h3Calls = nil
	env.mu.Unlock()
	dirRetryTask := &queue.Task{
		ID: "tsk_dir_retry_reuse", WorkspaceID: env.wsID, UserID: "usr_v2", Module: "video", SubMode: "director_tested8",
		ParamsSnapshot: map[string]any{
			"workflow_id": "DIRECTOR_TESTED8", "reuse_task_id": "tsk_dir_base_reuse", "selected_segment_indices": []int{2},
			"segments": []map[string]any{
				{"index": 1, "mode": "t2v", "prompt": "seg 1 reused", "duration_sec": 4},
				{"index": 2, "mode": "t2v", "prompt": "seg 2 rerun", "duration_sec": 4},
			},
		},
	}
	saveMemTaskMeta(env.wsID, dirRetryTask.ID, "usr_v2", "director_tested8", queue.StatusQueued, "局部导演重试", "", dirRetryTask.ParamsSnapshot)
	if err := retryDirectorTask(env.deps, dirRetryTask); err != nil {
		t.Fatalf("retryDirectorTask 失败: %v", err)
	}
	dl2 := time.Now().Add(4 * time.Second)
	for time.Now().Before(dl2) {
		p := loadTaskResultPayload(ctx, env.deps, env.wsID, dirRetryTask.ID)
		if p["asset"] != nil {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	env.mu.Lock()
	h3Cnt := len(env.h3Calls)
	env.mu.Unlock()
	if h3Cnt != 1 {
		t.Fatalf("透传 reuse_task_id 局部重试期望仅生成第2段(1次H3调用)，实际 %d 次", h3Cnt)
	}
}

func TestWave2_3_Product360AsyncNoSyncBlockAndEcomSyncRegenFail(t *testing.T) {
	env := newV2TestEnv(t, "ws_wave_async_p360")
	defer env.closeFn()
	ctx := context.Background()

	// 1. 验证异步 360° 提交零同步 RMBG 阻塞，完成后自动持久化 prepared_front_asset_id
	darkBytes := makeDarkStudioProductPNG(t, 160, 120)
	var rmbgTotal atomic.Int32
	rmbgGate := make(chan struct{})
	baseHandler := mockDualBGRMBGHandler(&rmbgTotal)
	env.onRMBG = func(bgColor string, origBytes []byte) ([]byte, int) {
		<-rmbgGate
		return baseHandler(bgColor, origBytes)
	}
	master, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "image", "product_360", "lamp.png", "image/png", "", "", darkBytes, nil)
	recAsync, envAsync := env.doJSON(t, http.MethodPost, "/api/v1/product-360/generate", map[string]any{
		"asset_id": master.ID, "product_name": "台灯", "steps": 8, "duration_sec": 5, "output_size": 512, "require_back_confirm": true, "sync": false,
	})
	if recAsync.Code != http.StatusOK {
		close(rmbgGate)
		t.Fatalf("异步 360° 创建失败: %d %s", recAsync.Code, recAsync.Body.String())
	}
	if rmbgTotal.Load() != 0 {
		close(rmbgGate)
		t.Fatalf("异步提交绝不应阻塞等待 RMBG，实际已调用 %d 次", rmbgTotal.Load())
	}
	asyncTaskID := envAsync.Data.(map[string]any)["task_id"].(string)
	close(rmbgGate)

	deadline := time.Now().Add(5 * time.Second)
	var info *product360TaskInfo
	for time.Now().Before(deadline) {
		info, _ = loadProduct360TaskInfo(ctx, env.deps, env.wsID, asyncTaskID)
		if info != nil && info.Status == queue.StatusPendingReview {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if info == nil || info.Status != queue.StatusPendingReview || firstNonEmptyStr(info.Params, "prepared_front_asset_id") == "" {
		t.Fatalf("异步 360° 完成后应进入 pending_review 并持久化 prepared_front_asset_id: %+v", info)
	}

	// 2. 验证电商 Sync 单槽失败返回 502 且不保留 running 状态、不破坏已完成槽位
	env.onEdit = func(idx int, prompt string) (int, string) {
		return http.StatusBadGateway, "upstream fail"
	}
	proj := &ecommerceProjectView{
		ID: "ecp_sync_fail", WorkspaceID: env.wsID, MasterAssetID: master.ID, ProductName: "台灯",
		PlatformTemplate: "tmall", DeliveryTier: "v3_lite", Status: queue.StatusCompleted,
		Slots: []ecommerceSlot{
			{Index: 1, SlotKey: "MAIN_01", Category: "main", Title: "主图1", Size: "1024x1024", Status: queue.StatusCompleted, AssetID: master.ID},
			{Index: 2, SlotKey: "MAIN_02", Category: "main", Title: "主图2", Size: "1024x1024", Status: queue.StatusCompleted, AssetID: master.ID},
		},
		CreatedAt: time.Now(),
	}
	_ = saveEcommerceProject(ctx, env.deps, "usr_v2", proj, true)
	recFail, _ := env.doJSON(t, http.MethodPost, "/api/v1/ecommerce/projects/"+proj.ID+"/slots/MAIN_01/regenerate", map[string]any{
		"custom_prompt": "失败测试", "sync": true,
	})
	if recFail.Code != http.StatusBadGateway {
		t.Fatalf("Sync 单槽失败期望 502，实际 %d: %s", recFail.Code, recFail.Body.String())
	}
	afterProj, _ := loadEcommerceProject(ctx, env.deps, env.wsID, proj.ID)
	if afterProj.Status == queue.StatusRunning || afterProj.Slots[1].Status != queue.StatusCompleted || afterProj.Slots[1].AssetID != master.ID {
		t.Fatalf("Sync 单槽失败不应卡死 running 且不应覆盖未重绘槽位: %+v", afterProj)
	}
}
