package srvor

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ai-opc/opc-server/internal/config"
)

func TestWaveC_SRVOR_Ref2VA_ValidationTokensAndSingleLoRA(t *testing.T) {
	if len(TestedH3PEFTLoRAs) != 11 {
		t.Fatalf("TestedH3PEFTLoRAs 期望精确 11 个宿主机实存 PEFT LoRA，实际 %d", len(TestedH3PEFTLoRAs))
	}
	for _, id := range TestedH3PEFTLoRAs {
		if id == "h3-camera-orbit" || id == "h3-cinematic-grade" {
			t.Fatalf("TestedH3PEFTLoRAs 严禁包含远端缺失目录: %s", id)
		}
	}
	if cfg := ResolveH3LoRAConfig("h3-dance-motion", 0.85); cfg == nil ||
		cfg.LocalPath != DefaultH3LoRADir+"/h3-dance-motion" || cfg.Scale != 0.85 {
		t.Fatalf("ResolveH3LoRAConfig 自定义路径解析异常: %+v", cfg)
	}
	if cfg := ResolveH3LoRAConfig("turbo8", 0); cfg == nil || cfg.LocalPath != TurboRef2V8StepPath || cfg.Scale != 1.0 {
		t.Fatalf("ResolveH3LoRAConfig turbo8 异常: %+v", cfg)
	}

	if err := ValidateH3RefInputs(make([]FilePart, 10), nil, nil); err == nil {
		t.Fatalf("超过 9 张参考图应被拒绝")
	}
	if err := ValidateH3RefInputs(nil, make([]FilePart, 4), nil); err == nil {
		t.Fatalf("超过 3 段参考视频应被拒绝")
	}
	if err := ValidateH3RefInputs(nil, nil, make([]FilePart, 4)); err == nil {
		t.Fatalf("超过 3 段参考音频应被拒绝")
	}
	if err := ValidateH3RefInputs(make([]FilePart, 7), make([]FilePart, 3), make([]FilePart, 3)); err == nil {
		t.Fatalf("总数超过 12 应被拒绝")
	}
	if err := ValidateH3RefInputs(nil, []FilePart{{Filename: "bad.avi", Data: []byte("x")}}, nil); err == nil {
		t.Fatalf("非 MP4/MOV 参考视频格式应被拒绝")
	}
	tooBigVid := make([]byte, (50<<20)+1)
	if err := ValidateH3RefInputs(nil, []FilePart{{Filename: "big.mp4", Data: tooBigVid}}, nil); err == nil {
		t.Fatalf("超过 50MB 参考视频应被拒绝")
	}

	tokPrompt := InjectRefPromptTokens("主角起舞", 2, 1, 1)
	if tokPrompt != "<Picture 1><Picture 2><Video 1><Audio 1> 主角起舞" {
		t.Fatalf("InjectRefPromptTokens 注入异常: %q", tokPrompt)
	}
	if idem := InjectRefPromptTokens("<picture 1><video 1> 保持节奏", 2, 1, 0); idem != "<Picture 2> <picture 1><video 1> 保持节奏" {
		t.Fatalf("InjectRefPromptTokens 大小写去重异常: %q", idem)
	}
}

func TestWaveC_SRVOR_GenerateH3VideoSync_Ref2VA_Contract(t *testing.T) {
	var gotForm map[string]string
	var gotFiles map[string]int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(32 << 20); err != nil {
			t.Fatalf("解析 multipart 失败: %v", err)
		}
		gotForm = map[string]string{}
		for k, vs := range r.MultipartForm.Value {
			if len(vs) > 0 {
				gotForm[k] = vs[0]
			}
		}
		gotFiles = map[string]int{}
		for k, fs := range r.MultipartForm.File {
			gotFiles[k] = len(fs)
		}
		w.Header().Set("Content-Type", "video/mp4")
		_, _ = w.Write([]byte("FAKE_H3_REF2VA_MP4"))
	}))
	defer srv.Close()

	cli := NewClient(config.SRVORConfig{VideoURL: srv.URL})
	startSec := 1.5
	genSound := false
	res, err := cli.GenerateH3VideoSync(context.Background(), H3VideoRequest{
		Prompt:           "角色按照白模舞蹈动作",
		Task:             "ref2va",
		Duration:         6,
		AspectRatio:      "9:16",
		ShortEdge:        512,
		TurboMode:        "ref2v_turbo8",
		StartTimeSeconds: &startSec,
		AntiLiquify:      "max",
		Target:           "white_model",
		GenerateSound:    &genSound,
		InputImages:      []FilePart{{Filename: "role.png", Data: []byte("png")}, {Filename: "pose.png", Data: []byte("png2")}},
		InputVideos:      []FilePart{{Filename: "motion.mp4", Data: []byte("mp4")}},
		InputAudios:      []FilePart{{Filename: "bgm.wav", Data: []byte("wav")}},
		LoRA:             ResolveH3LoRAConfig("h3-dance-motion", 0.9),
	})
	if err != nil || string(res.MP4Bytes) != "FAKE_H3_REF2VA_MP4" {
		t.Fatalf("GenerateH3VideoSync ref2va 失败: err=%v", err)
	}
	for _, forbidden := range []string{"images", "loras", "AddGuide", "TST", "subject_reference", "input_reference"} {
		if gotFiles[forbidden] > 0 || gotForm[forbidden] != "" {
			t.Fatalf(":29102 严禁发送非法字段 %s (files=%+v form=%+v)", forbidden, gotFiles, gotForm)
		}
	}
	if gotFiles["input_references"] != 4 {
		t.Fatalf("多参考 Ref2VA 期望 4 个 input_references 分片，实际 %+v", gotFiles)
	}
	if !strings.HasPrefix(gotForm["prompt"], "<Picture 1><Picture 2><Video 1><Audio 1> ") {
		t.Fatalf("prompt 未自动注入规范标记: %q", gotForm["prompt"])
	}
	var loraObj LoRAConfig
	if err := json.Unmarshal([]byte(gotForm["lora"]), &loraObj); err != nil || loraObj.Name != "h3-dance-motion" || loraObj.LocalPath != DefaultH3LoRADir+"/h3-dance-motion" {
		t.Fatalf("单路 lora JSON 对象异常: %q err=%v", gotForm["lora"], err)
	}
	var extra map[string]any
	_ = json.Unmarshal([]byte(gotForm["extra_params"]), &extra)
	if extra["task"] != "ref2va" || extra["anti_liquify"] != "max" || extra["target"] != "white_model" || extra["start_time_seconds"] != 1.5 {
		t.Fatalf("extra_params 契约缺失: %+v", extra)
	}
	if gotForm["width"] == "" || gotForm["height"] == "" {
		t.Fatalf("short_edge=512 应自动换算显式 32 对齐宽高: %+v", gotForm)
	}
}

func TestWaveC_SRVOR_UpscaleImage2K_AlignedSizeAndFallback(t *testing.T) {
	var buf512 bytes.Buffer
	_ = png.Encode(&buf512, image.NewRGBA(image.Rect(0, 0, 512, 704)))
	var buf1080 bytes.Buffer
	_ = png.Encode(&buf1080, image.NewRGBA(image.Rect(0, 0, 1920, 1080)))

	if s := calcUpscaleAlignedSize(buf512.Bytes(), 2048); s != "1504x2048" {
		t.Fatalf("512x704 2K 对齐尺寸期望 1504x2048，实际 %s", s)
	}
	if s := calcUpscaleAlignedSize(buf1080.Bytes(), 2048); s != "2048x1152" {
		t.Fatalf("1920x1080 2K 对齐尺寸期望 2048x1152，实际 %s", s)
	}
	if s := calcUpscaleAlignedSize([]byte("not-an-image"), 2048); s != "2048x2048" {
		t.Fatalf("不可解码图像应回退 2048x2048，实际 %s", s)
	}

	var sizes []string
	failFirst := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/images/edits" {
			http.NotFound(w, r)
			return
		}
		_ = r.ParseMultipartForm(16 << 20)
		sizes = append(sizes, r.FormValue("size"))
		if failFirst && len(sizes) == 1 {
			http.Error(w, "oom on 2048", http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"output_format": "png",
			"data":          []map[string]any{{"b64_json": "aGVsbG8="}},
		})
	}))
	defer srv.Close()

	cli := NewClient(config.SRVORConfig{I2IURL: srv.URL})
	res, err := cli.UpscaleImage2K(context.Background(), FilePart{Filename: "in.png", Data: buf512.Bytes()}, "")
	if err != nil || len(res.Data) != 1 || len(sizes) != 2 || sizes[0] != "1504x2048" || sizes[1] != "1120x1536" {
		t.Fatalf("2048 超分失败降档 1536 重试异常: err=%v sizes=%v", err, sizes)
	}

	sizes = nil
	failFirst = false
	res2, err2 := cli.UpscaleImage2K(context.Background(), FilePart{Filename: "in.png", Data: buf512.Bytes()}, "2K精修")
	if err2 != nil || len(res2.Data) != 1 || len(sizes) != 1 || sizes[0] != "1504x2048" {
		t.Fatalf("2K 正常路径尺寸异常: err=%v sizes=%v", err2, sizes)
	}
}

func TestWaveC_SRVOR_FL2VTurbo8AndV12Paths(t *testing.T) {
	if strings.HasSuffix(TurboFL2V4StepPath, ".safetensors") || strings.HasSuffix(TurboFL2V8StepPath, ".safetensors") || strings.HasSuffix(TurboRef2V8StepPath, ".safetensors") {
		t.Fatalf("Turbo 权重必须使用 PEFT 目录封装而非受限单文件 .safetensors: 4step=%s 8step=%s ref2v=%s", TurboFL2V4StepPath, TurboFL2V8StepPath, TurboRef2V8StepPath)
	}
	if !strings.Contains(TurboFL2V4StepPath, "h3-turbo4-v12") || !strings.Contains(TurboFL2V8StepPath, "h3-turbo8-fl2v-v12") || !strings.Contains(TurboRef2V8StepPath, "h3-turbo8-ref2v-v11") {
		t.Fatalf("Turbo 权重路径应指向已实测 PEFT 目录: 4step=%s 8step=%s ref2v=%s", TurboFL2V4StepPath, TurboFL2V8StepPath, TurboRef2V8StepPath)
	}
	if cfg := ResolveH3LoRAConfig("fl2v_turbo8", 0); cfg == nil || cfg.LocalPath != TurboFL2V8StepPath || cfg.Name != "h3-turbo8-fl2v-v12" || cfg.Scale != 1.0 {
		t.Fatalf("ResolveH3LoRAConfig fl2v_turbo8 解析异常: %+v", cfg)
	}

	var gotSteps, gotShift, gotLoRA string
	var gotExtra map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseMultipartForm(8 << 20)
		gotSteps = r.FormValue("num_inference_steps")
		gotShift = r.FormValue("flow_shift")
		gotLoRA = r.FormValue("lora")
		gotExtra = nil
		_ = json.Unmarshal([]byte(r.FormValue("extra_params")), &gotExtra)
		w.Header().Set("Content-Type", "video/mp4")
		_, _ = w.Write([]byte("OK_MP4"))
	}))
	defer srv.Close()

	cli := NewClient(config.SRVORConfig{VideoURL: srv.URL})
	for _, tm := range []string{"fl2v_turbo8", "ref2v_turbo8"} {
		_, err := cli.GenerateH3VideoSync(context.Background(), H3VideoRequest{
			Prompt:      "steady dolly shot",
			Task:        "fl2va",
			TurboMode:   tm,
			AntiLiquify: "balanced",
			InputImages: []FilePart{{Filename: "first.png", Data: []byte("img")}},
		})
		if err != nil {
			t.Fatalf("fl2va(%s) 调用失败: %v", tm, err)
		}
		if gotSteps != "9" || gotShift != "6" || !strings.Contains(gotLoRA, "h3-turbo8-fl2v-v12") || !strings.Contains(gotLoRA, `"scale":1`) {
			t.Fatalf("fl2va(%s) 期望使用 h3-turbo8-fl2v-v12(steps=9,shift=6,scale=1)，实际 steps=%s shift=%s lora=%s", tm, gotSteps, gotShift, gotLoRA)
		}
		if gotExtra["sampler_mode"] != "euler" {
			t.Fatalf("PEFT Turbo 8 步应透传推荐采样器 euler: %+v", gotExtra)
		}
		if gotExtra["anti_liquify"] != "balanced" {
			t.Fatalf("未透传 anti_liquify=balanced: %+v", gotExtra)
		}
	}

	// 验证显式传入旧 safetensors 单文件路径时自动纠偏至 PEFT 目录
	_, err := cli.GenerateH3VideoSync(context.Background(), H3VideoRequest{
		Prompt:      "legacy safetensors path rewrite",
		Task:        "fl2va",
		LoRA:        &LoRAConfig{Name: "turbo4", LocalPath: "/mnt/data/srvor/weights/Minimax-h3-Turbo/minimax_h3_fl2v_turbo_4step_v1.2_768p_bf16.safetensors"},
		InputImages: []FilePart{{Filename: "first.png", Data: []byte("img")}},
	})
	if err != nil {
		t.Fatalf("legacy path 测试失败: %v", err)
	}
	if strings.Contains(gotLoRA, ".safetensors") || !strings.Contains(gotLoRA, TurboFL2V4StepPath) || gotSteps != "5" {
		t.Fatalf("旧 v1.2 safetensors 单文件路径未自动纠偏为 h3-turbo4-v12 PEFT 目录: steps=%s lora=%s", gotSteps, gotLoRA)
	}

	// 验证外层误传 res_multistep 给 fl2v_turbo8 时强制锁定 euler，以及 pika_4step 绑定 h3-pika-flex-4step-lite
	_, err = cli.GenerateH3VideoSync(context.Background(), H3VideoRequest{
		Prompt:      "lock euler for turbo8",
		Task:        "fl2va",
		TurboMode:   "fl2v_turbo8",
		SamplerMode: "res_multistep",
		InputImages: []FilePart{{Filename: "first.png", Data: []byte("img")}},
	})
	if err != nil || gotExtra["sampler_mode"] != "euler" {
		t.Fatalf("fl2v_turbo8 传入 res_multistep 时必须强制锁定 euler: err=%v extra=%+v", err, gotExtra)
	}
	if cfg := ResolveH3LoRAConfig("pika_4step", 0); cfg == nil || cfg.LocalPath != TurboPika4StepPath || cfg.Name != "h3-pika-flex-4step-lite" {
		t.Fatalf("ResolveH3LoRAConfig pika_4step 解析异常: %+v", cfg)
	}
	_, err = cli.GenerateH3VideoSync(context.Background(), H3VideoRequest{
		Prompt:      "pika 4step crisp",
		Task:        "fl2va",
		TurboMode:   "pika_4step",
		AntiLiquify: "max",
		InputImages: []FilePart{{Filename: "first.png", Data: []byte("img")}},
	})
	if err != nil || gotSteps != "5" || gotShift != "6" || !strings.Contains(gotLoRA, "h3-pika-flex-4step-lite") || gotExtra["sampler_mode"] != "res_multistep" || gotExtra["anti_liquify"] != "max" {
		t.Fatalf("pika_4step 参数异常: err=%v steps=%s shift=%s lora=%s extra=%+v", err, gotSteps, gotShift, gotLoRA, gotExtra)
	}
}

func TestGenerateH3VideoAsyncPollAndDownload(t *testing.T) {
	origInterval := h3AsyncPollInterval
	h3AsyncPollInterval = 10 * time.Millisecond
	defer func() { h3AsyncPollInterval = origInterval }()

	// 1. 异步提交 -> queued -> in_progress -> completed -> /content 拉取，支持 60+ 分钟排队不超时
	pollCount := 0
	asyncSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/videos":
			_ = r.ParseMultipartForm(4 << 20)
			if r.FormValue("prompt") == "" {
				http.Error(w, "missing prompt", http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "video_gen_ok", "status": "queued"})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/videos/video_gen_ok":
			pollCount++
			if pollCount == 1 {
				_ = json.NewEncoder(w).Encode(map[string]any{"id": "video_gen_ok", "status": "in_progress"})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": "video_gen_ok", "status": "completed", "inference_time_s": 123.45, "peak_memory_mb": 26500.5,
			})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/videos/video_gen_ok/content":
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("ASYNC_MP4_OK"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer asyncSrv.Close()

	cli := NewClient(config.SRVORConfig{VideoURL: asyncSrv.URL})
	res, err := cli.GenerateH3VideoSync(context.Background(), H3VideoRequest{
		Prompt: "ocean beach sprint", Task: "t2va", Duration: 4,
	})
	if err != nil {
		t.Fatalf("异步轮询拉取失败: %v", err)
	}
	if string(res.MP4Bytes) != "ASYNC_MP4_OK" || res.RequestID != "video_gen_ok" || res.InferenceTimeS != "123.45" || res.PeakMemoryMB != "26500.5" {
		t.Fatalf("异步响应字段不匹配: %+v", res)
	}

	// 2. failed 状态对象 error.message 解析
	failSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/videos":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "video_gen_bad", "status": "queued"})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/videos/video_gen_bad":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": "video_gen_bad", "status": "failed", "error": map[string]any{"message": "oom on worker"},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer failSrv.Close()

	failCli := NewClient(config.SRVORConfig{VideoURL: failSrv.URL})
	if _, err := failCli.GenerateH3VideoSync(context.Background(), H3VideoRequest{Prompt: "x", Task: "t2va"}); err == nil || !strings.Contains(err.Error(), "oom on worker") {
		t.Fatalf("期望返回异步失败详情 oom on worker，实际 %v", err)
	}

	// 3. 当远端返回 404 不支持 /v1/videos 时自动回退 /v1/videos/sync
	fbSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/videos/sync" {
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("SYNC_FALLBACK_OK"))
			return
		}
		http.NotFound(w, r)
	}))
	defer fbSrv.Close()

	fbCli := NewClient(config.SRVORConfig{VideoURL: fbSrv.URL})
	fbRes, err := fbCli.GenerateH3VideoSync(context.Background(), H3VideoRequest{Prompt: "fallback", Task: "t2va"})
	if err != nil || string(fbRes.MP4Bytes) != "SYNC_FALLBACK_OK" {
		t.Fatalf("404 回退 /v1/videos/sync 失败: err=%v res=%+v", err, fbRes)
	}
}

func TestWithH3StatusHookAsyncQueueSequence(t *testing.T) {
	origInterval := h3AsyncPollInterval
	h3AsyncPollInterval = 10 * time.Millisecond
	defer func() { h3AsyncPollInterval = origInterval }()

	pollIdx := 0
	asyncSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/videos":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "video_hook_ok", "status": "queued"})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/videos/video_hook_ok":
			pollIdx++
			switch pollIdx {
			case 1:
				_ = json.NewEncoder(w).Encode(map[string]any{"id": "video_hook_ok", "status": "queued"})
			case 2:
				_ = json.NewEncoder(w).Encode(map[string]any{"id": "video_hook_ok", "status": "in_progress"})
			default:
				_ = json.NewEncoder(w).Encode(map[string]any{"id": "video_hook_ok", "status": "completed"})
			}
		case r.Method == http.MethodGet && r.URL.Path == "/v1/videos/video_hook_ok/content":
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("HOOK_MP4_OK"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer asyncSrv.Close()

	var got []string
	cli := NewClient(config.SRVORConfig{VideoURL: asyncSrv.URL})
	ctx := WithH3StatusHook(context.Background(), func(status string) {
		got = append(got, status)
	})
	res, err := cli.GenerateH3VideoSync(ctx, H3VideoRequest{Prompt: "queue hook test", Task: "t2va", Duration: 4})
	if err != nil || string(res.MP4Bytes) != "HOOK_MP4_OK" {
		t.Fatalf("异步队列回调测试失败: err=%v res=%+v", err, res)
	}
	want := []string{"queued", "in_progress", "completed"}
	if len(got) != len(want) {
		t.Fatalf("状态回调去重序期望 %v，实际 %v", want, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("第 %d 次状态回调期望 %q，实际 %q (全部=%v)", i, want[i], got[i], got)
		}
	}

	// 回落同步 /v1/videos/sync 时应回调 running
	syncSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/videos/sync" {
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("SYNC_HOOK_OK"))
			return
		}
		http.NotFound(w, r)
	}))
	defer syncSrv.Close()

	var syncGot []string
	syncCli := NewClient(config.SRVORConfig{VideoURL: syncSrv.URL})
	syncCtx := WithH3StatusHook(context.Background(), func(status string) {
		syncGot = append(syncGot, status)
	})
	if _, err := syncCli.GenerateH3VideoSync(syncCtx, H3VideoRequest{Prompt: "sync fallback", Task: "t2va"}); err != nil {
		t.Fatalf("sync fallback 失败: %v", err)
	}
	if len(syncGot) != 1 || syncGot[0] != "running" {
		t.Fatalf("同步兜底期望回调 [running]，实际 %v", syncGot)
	}
}

func TestGenerateH3VideoAsyncContentErrorAndCancelRelease(t *testing.T) {
	origInterval := h3AsyncPollInterval
	h3AsyncPollInterval = 10 * time.Millisecond
	defer func() { h3AsyncPollInterval = origInterval }()

	// 1. /content 返回 404 JSON 时禁止把错误 JSON 写入 MP4
	badContentSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/videos":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "vid_err_dl", "status": "completed"})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/videos/vid_err_dl/content":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"detail":"video artifact expired"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer badContentSrv.Close()

	cli := NewClient(config.SRVORConfig{VideoURL: badContentSrv.URL})
	res, err := cli.GenerateH3VideoSync(context.Background(), H3VideoRequest{Prompt: "test 404 content", Task: "t2va"})
	if err == nil || !strings.Contains(err.Error(), "HTTP 404") || res != nil {
		t.Fatalf("下载 /content 返回 404 时应报错且绝不返回 MP4: res=%+v err=%v", res, err)
	}

	// 2. 轮询期间 ctx 取消时应尝试调用上游取消端点释放 NPU
	var mu sync.Mutex
	var cancelMethods []string
	cancelSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/videos":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "vid_cancel_1", "status": "queued"})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/videos/vid_cancel_1":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "vid_cancel_1", "status": "in_progress"})
		case r.Method == http.MethodDelete && r.URL.Path == "/v1/videos/vid_cancel_1":
			mu.Lock()
			cancelMethods = append(cancelMethods, r.Method+" "+r.URL.Path)
			mu.Unlock()
			w.WriteHeader(http.StatusNotFound) // 触发 /cancel 兜底
		case r.Method == http.MethodPost && r.URL.Path == "/v1/videos/vid_cancel_1/cancel":
			mu.Lock()
			cancelMethods = append(cancelMethods, r.Method+" "+r.URL.Path)
			mu.Unlock()
			w.WriteHeader(http.StatusOK)
		default:
			http.NotFound(w, r)
		}
	}))
	defer cancelSrv.Close()

	cancelCli := NewClient(config.SRVORConfig{VideoURL: cancelSrv.URL})
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Millisecond)
	defer cancel()
	_, cErr := cancelCli.GenerateH3VideoSync(ctx, H3VideoRequest{Prompt: "test cancel", Task: "t2va"})
	if cErr == nil {
		t.Fatalf("期望 ctx 取消退出并返回错误")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(cancelMethods) != 2 || cancelMethods[0] != "DELETE /v1/videos/vid_cancel_1" || cancelMethods[1] != "POST /v1/videos/vid_cancel_1/cancel" {
		t.Fatalf("轮询取消后未按预期向上游发送取消请求: %v", cancelMethods)
	}
}

func TestGenerateH3VideoSyncOptionalInferenceParams(t *testing.T) {
	var gotForm map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseMultipartForm(8 << 20)
		gotForm = map[string]string{}
		for k, vs := range r.MultipartForm.Value {
			if len(vs) > 0 {
				gotForm[k] = vs[0]
			}
		}
		w.Header().Set("Content-Type", "video/mp4")
		_, _ = w.Write([]byte("OPT_MP4"))
	}))
	defer srv.Close()

	cli := NewClient(config.SRVORConfig{VideoURL: srv.URL})
	// 未注入时不发送任何预留字段
	if _, err := cli.GenerateH3VideoSync(context.Background(), H3VideoRequest{Prompt: "baseline", Task: "t2va"}); err != nil {
		t.Fatalf("baseline 失败: %v", err)
	}
	for _, k := range []string{"guidance_scale", "boundary_ratio", "enable_frame_interpolation"} {
		if _, exists := gotForm[k]; exists {
			t.Fatalf("未设置可选参数时不应发送 %s", k)
		}
	}

	// 通过 Context 预留接口按需透传
	gs, br := 1.5, 0.5
	fi := true
	ctx := WithH3OptionalParams(context.Background(), H3OptionalInferenceParams{
		GuidanceScale:            &gs,
		BoundaryRatio:            &br,
		EnableFrameInterpolation: &fi,
	})
	if _, err := cli.GenerateH3VideoSync(ctx, H3VideoRequest{Prompt: "with opts", Task: "t2va"}); err != nil {
		t.Fatalf("with opts 失败: %v", err)
	}
	if gotForm["guidance_scale"] != "1.5" || gotForm["boundary_ratio"] != "0.5" || gotForm["enable_frame_interpolation"] != "true" {
		t.Fatalf("可选参数透传不完整: %+v", gotForm)
	}
}
