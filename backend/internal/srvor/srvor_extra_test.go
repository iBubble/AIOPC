package srvor

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ai-opc/opc-server/internal/config"
)

func TestQwenImageEditMultiImageAnd2KLoRA(t *testing.T) {
	var imageCount int
	var loraField string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(8 << 20); err != nil {
			t.Fatalf("multipart 解析失败: %v", err)
		}
		imageCount = len(r.MultipartForm.File["image"])
		loraField = r.FormValue("lora")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"b64_json":"aW1n"}],"output_format":"png"}`))
	}))
	defer srv.Close()

	cli := NewClient(config.SRVORConfig{I2IURL: srv.URL})
	res, err := cli.UpscaleImage2K(context.Background(), FilePart{Filename: "src.png", Data: []byte("png")}, "")
	if err != nil || len(res.Data) != 1 || imageCount != 1 {
		t.Fatalf("UpscaleImage2K 失败: err=%v images=%d", err, imageCount)
	}
	if !strings.Contains(loraField, "qwen2511-upscale-2k") {
		t.Fatalf("未注入 2K 超分 LoRA: %s", loraField)
	}

	// 验证超过 4 图被拒绝
	_, err = cli.EditQwenImage(context.Background(), QwenEditRequest{
		Prompt: "test",
		Images: make([]FilePart, 5),
	})
	if err == nil {
		t.Fatalf("超过 4 张图应返回校验错误")
	}
}

func TestVoiceCloneFormEncodedAndYuE2Tasks(t *testing.T) {
	var gotCT, gotDialect string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/voices/tts-clone":
			gotCT = r.Header.Get("Content-Type")
			_ = r.ParseForm()
			gotDialect = r.FormValue("tts_dialect")
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write([]byte("MP3_AUDIO"))
		case "/v1/music/tasks":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"mus_01","status":"queued"}`))
		}
	}))
	defer srv.Close()

	cli := NewClient(config.SRVORConfig{VoiceCloneURL: srv.URL, MusicURL: srv.URL})
	audioRes, err := cli.TTSClone(context.Background(), "欢迎来到 OPC工作站", "vc_01", "sichuan", "+0%", "mp3", true, 12)
	if err != nil || !audioRes.IsBinary || string(audioRes.BinaryData) != "MP3_AUDIO" {
		t.Fatalf("TTSClone 失败: res=%+v err=%v", audioRes, err)
	}
	if !strings.Contains(gotCT, "application/x-www-form-urlencoded") || gotDialect != "sichuan" {
		t.Fatalf("VoiceClone 表单编码或方言错误: ct=%s dialect=%s", gotCT, gotDialect)
	}

	taskRes, err := cli.CreateMusicTask(context.Background(), map[string]any{"style": "pop", "lyrics": "[Chorus] Hi"})
	if err != nil || taskRes["id"] != "mus_01" {
		t.Fatalf("YuE2 异步任务创建失败: res=%+v err=%v", taskRes, err)
	}
}

func TestHealthSnapshotConcurrentSpeed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 模拟每个服务 150ms 延迟，10 个节点若串行需 1500ms，并发应 < 700ms
		time.Sleep(150 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	cli := NewClient(config.SRVORConfig{
		GatewayURL: srv.URL, LLMURL: srv.URL, T2IURL: srv.URL, I2IURL: srv.URL,
		VideoURL: srv.URL, MusicURL: srv.URL, VoiceCloneURL: srv.URL,
		CosyVoiceURL: srv.URL, SubtitleURL: srv.URL, LipsyncURL: srv.URL,
		AvatarEngineURL: srv.URL,
	})
	start := time.Now()
	snap := cli.HealthSnapshot(context.Background())
	elapsed := time.Since(start)
	if snap["online_count"] != 11 || snap["total_count"] != 11 {
		t.Fatalf("并发探活节点统计异常: %+v", snap)
	}
	if svcs, ok := snap["services"].(map[string]any); !ok {
		t.Fatalf("缺少 services 字段")
	} else if ae, ok := svcs["avatar_engine"].(map[string]any); !ok || ae["name"] != "Wan2.2-S2V-14B 全身数字人引擎" || ae["online"] != true {
		t.Fatalf("avatar_engine 探活节点信息异常: %+v", svcs["avatar_engine"])
	}
	if elapsed >= 700*time.Millisecond {
		t.Fatalf("探活耗时 %v 过长，疑似未并发执行", elapsed)
	}
}

func TestExternalResponsesURLDedupAndDeleteVoiceError(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"detail":"voice not found"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"output_text":"ok"}`))
	}))
	defer srv.Close()

	cli := NewClient(config.SRVORConfig{VoiceCloneURL: srv.URL})
	err := cli.ExternalChatStream(context.Background(), ExternalProvider{
		BaseURL:  srv.URL + "/v1",
		Protocol: "responses",
		ModelID:  "gpt-4.1",
	}, ChatRequest{Messages: []ChatMessage{{Role: "user", Content: "hi"}}}, func(d ChatStreamDelta) error {
		return nil
	})
	if err != nil {
		t.Fatalf("ExternalChatStream responses 调用失败: %v", err)
	}
	if gotPath != "/v1/responses" {
		t.Fatalf("BaseURL 含 /v1 时 responses 路径错拼: got=%s want=/v1/responses", gotPath)
	}

	if _, err := cli.DeleteVoice(context.Background(), "vc_missing"); err == nil {
		t.Fatalf("DeleteVoice 上游 404 时必须返回非 nil 错误")
	}
}

func TestProcessLipsyncMuxesVocalsViaReplaceAudio(t *testing.T) {
	var replaceCalled bool
	var replaceAudioBytes int
	failReplace := false

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/process":
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("SILENT_LIPSYNC_MP4"))
		case "/v1/media/replace-audio":
			replaceCalled = true
			if failReplace {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"detail":"ffmpeg mux failed"}`))
				return
			}
			_ = r.ParseMultipartForm(8 << 20)
			if files := r.MultipartForm.File["audio"]; len(files) > 0 {
				f, _ := files[0].Open()
				var buf [64]byte
				n, _ := f.Read(buf[:])
				_ = f.Close()
				replaceAudioBytes = n
			}
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("MUXED_WITH_AUDIO_MP4"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	cli := NewClient(config.SRVORConfig{LipsyncURL: srv.URL, SubtitleURL: srv.URL})
	// 传 Reader 型 vocals 验证不会因二次读取变空
	vocals := &FilePart{Filename: "voice.wav", Reader: strings.NewReader("RIFF_VOCALS_DATA")}
	res, err := cli.ProcessLipsync(context.Background(), FilePart{Filename: "base.mp4", Data: []byte("vid")}, vocals, "strong", 0, true)
	if err != nil {
		t.Fatalf("ProcessLipsync 混音失败: %v", err)
	}
	if !replaceCalled || replaceAudioBytes != len("RIFF_VOCALS_DATA") || string(res.BinaryData) != "MUXED_WITH_AUDIO_MP4" {
		t.Fatalf("未按预期混回音轨: called=%v audioLen=%d data=%q", replaceCalled, replaceAudioBytes, string(res.BinaryData))
	}
	if res.Headers["X-Audio-Muxed"] != "true" {
		t.Fatalf("缺少 X-Audio-Muxed 标记头: %+v", res.Headers)
	}

	// ReplaceAudio 异常时必须返回错误，严禁静默吞错
	failReplace = true
	if _, err := cli.ProcessLipsync(context.Background(), FilePart{Filename: "base.mp4", Data: []byte("vid")}, &FilePart{Filename: "v.wav", Data: []byte("wav")}, "strong", 0, false); err == nil {
		t.Fatalf("ReplaceAudio 返回 500 时 ProcessLipsync 必须报错")
	}
}

func TestMiniMaxH3FL2VTurbo4ForcedParams(t *testing.T) {
	var gotSteps, gotFlowShift string
	var gotExtra map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseMultipartForm(8 << 20)
		gotSteps = r.FormValue("num_inference_steps")
		gotFlowShift = r.FormValue("flow_shift")
		gotExtra = nil
		_ = json.Unmarshal([]byte(r.FormValue("extra_params")), &gotExtra)
		w.Header().Set("Content-Type", "video/mp4")
		_, _ = w.Write([]byte("TURBO4_MP4"))
	}))
	defer srv.Close()

	cli := NewClient(config.SRVORConfig{VideoURL: srv.URL})
	// 验证传入 steps=4（旧错误值）与 steps=0（默认）均强制归一化为 5 / flow_shift=6 / audio_flow_shift=3 且省略 sampler_mode
	for _, inSteps := range []int{0, 4} {
		_, err := cli.GenerateH3VideoSync(context.Background(), H3VideoRequest{
			Prompt:            "espresso pouring in slow motion",
			Task:              "fl2va",
			TurboMode:         "fl2v_turbo4",
			NumInferenceSteps: inSteps,
			InputImages:       []FilePart{{Filename: "first.png", Data: []byte("img")}},
		})
		if err != nil {
			t.Fatalf("fl2v_turbo4(steps=%d) 调用失败: %v", inSteps, err)
		}
		if gotSteps != "5" || gotFlowShift != "6" || gotExtra["audio_flow_shift"] != float64(3) {
			t.Fatalf("fl2v_turbo4(steps=%d) 参数不符契约: steps=%s flow_shift=%s extra=%+v", inSteps, gotSteps, gotFlowShift, gotExtra)
		}
		if gotExtra["sampler_mode"] != "res_multistep" {
			t.Fatalf("PEFT fl2v_turbo4 必须使用实测最优采样器 res_multistep: %+v", gotExtra)
		}
	}
}

func TestMiniMaxH3NonTurboSamplerFPSDurationAndShortEdgeContract(t *testing.T) {
	var gotFPS, gotSteps, gotFlowShift, gotW, gotH, gotShortEdge string
	var gotExtra map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseMultipartForm(8 << 20)
		gotFPS = r.FormValue("fps")
		gotSteps = r.FormValue("num_inference_steps")
		gotFlowShift = r.FormValue("flow_shift")
		gotW = r.FormValue("width")
		gotH = r.FormValue("height")
		gotShortEdge = r.FormValue("short_edge")
		gotExtra = nil
		_ = json.Unmarshal([]byte(r.FormValue("extra_params")), &gotExtra)
		w.Header().Set("Content-Type", "video/mp4")
		_, _ = w.Write([]byte("H3_OK_MP4"))
	}))
	defer srv.Close()

	cli := NewClient(config.SRVORConfig{VideoURL: srv.URL})

	// 1. 非 Turbo 传入非法 'default' sampler_mode、fps=30、duration=2、short_edge=540 必须全部归一合规
	_, err := cli.GenerateH3VideoSync(context.Background(), H3VideoRequest{
		Prompt:            "360 studio turntable orbit",
		Task:              "fl2va",
		Duration:          2,
		FPS:               30,
		AspectRatio:       "16:9",
		ShortEdge:         540,
		NumInferenceSteps: 8,
		SamplerMode:       "default",
		InputImages:       []FilePart{{Filename: "f.png", Data: []byte("img")}},
	})
	if err != nil {
		t.Fatalf("非 Turbo H3 调用失败: %v", err)
	}
	if gotFPS != "24" || gotSteps != "8" || gotFlowShift != "12" {
		t.Fatalf("非 Turbo 默认参数异常: fps=%s steps=%s shift=%s", gotFPS, gotSteps, gotFlowShift)
	}
	if gotExtra["sampler_mode"] != "res_multistep" || gotExtra["duration"] != float64(4) || gotExtra["audio_flow_shift"] != float64(3) {
		t.Fatalf("非 Turbo extra_params 归一化异常: %+v", gotExtra)
	}
	if gotShortEdge != "" || gotW != "960" || gotH != "544" {
		t.Fatalf("非 768 short_edge 应换算为 32 对齐显式宽高 960x544: w=%s h=%s short_edge=%s", gotW, gotH, gotShortEdge)
	}

	// 2. 显式 euler 保留，fl2v_turbo4 传入 steps=9（跨段切换）也强制锁定 steps=5
	_, err = cli.GenerateH3VideoSync(context.Background(), H3VideoRequest{
		Prompt:            "next shot",
		Task:              "fl2va",
		TurboMode:         "fl2v_turbo4",
		NumInferenceSteps: 9,
		InputImages:       []FilePart{{Filename: "f.png", Data: []byte("img")}},
	})
	if err != nil || gotSteps != "5" {
		t.Fatalf("fl2v_turbo4 传入 steps=9 必须强制矫正为 5: err=%v steps=%s", err, gotSteps)
	}
}

func TestPlanMusicEndpoint(t *testing.T) {
	var gotPath string
	var gotPayload map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&gotPayload)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":  "pln_test_01",
			"abc": "X:1\nM:4/4\nL:1/32\nV: Vocal\nV: Ins\nK:G\nV: Vocal\n\"G\"z32|\nV: Ins\nd8e8g8a8|",
		})
	}))
	defer srv.Close()

	cli := NewClient(config.SRVORConfig{MusicURL: srv.URL})
	res, err := cli.PlanMusic(context.Background(), map[string]any{
		"style":  "instrumental, guzheng, 120 BPM",
		"lyrics": "[Instrumental]",
	})
	if err != nil {
		t.Fatalf("PlanMusic 调用失败: %v", err)
	}
	if gotPath != "/v1/music/plan" || gotPayload["model"] != "YuE2-3B" || gotPayload["cot"] != "full" {
		t.Fatalf("PlanMusic 请求参数异常: path=%s payload=%+v", gotPath, gotPayload)
	}
	if res["id"] != "pln_test_01" || !strings.Contains(res["abc"].(string), "V: Vocal") {
		t.Fatalf("PlanMusic 响应解析异常: %+v", res)
	}
}

func TestGenerateLivingAvatarAndHealth(t *testing.T) {
	var gotFields map[string]string
	var gotImageName, gotAudioName, gotPoseName string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/healthz":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":true,"device":"npu:0","engines":{"wan22_s2v":{"ready":true,"loaded":true,"mode":"wan22_s2v_lightx2v_6step"},"ditto_fullhead":{"ready":true,"loaded":true}},"busy":false}`))
		case "/v1/avatar/generate":
			if err := r.ParseMultipartForm(8 << 20); err != nil {
				t.Errorf("解析 multipart 失败: %v", err)
			}
			gotFields = map[string]string{
				"engine":     r.FormValue("engine"),
				"prompt":     r.FormValue("prompt"),
				"framing":    r.FormValue("framing"),
				"fps":        r.FormValue("fps"),
				"resolution": r.FormValue("resolution"),
				"num_steps":  r.FormValue("num_steps"),
				"seed":       r.FormValue("seed"),
				"emo":        r.FormValue("emo"),
			}
			if _, hdr, err := r.FormFile("image"); err == nil {
				gotImageName = hdr.Filename
			}
			if _, hdr, err := r.FormFile("audio"); err == nil {
				gotAudioName = hdr.Filename
			}
			if _, hdr, err := r.FormFile("pose_video"); err == nil {
				gotPoseName = hdr.Filename
			}
			w.Header().Set("Content-Type", "video/mp4")
			w.Header().Set("X-Avatar-Engine", gotFields["engine"])
			w.Header().Set("X-Avatar-Elapsed-Ms", "98500")
			w.Header().Set("X-Avatar-Duration", "5.0")
			_, _ = w.Write([]byte("ftypisom-living-avatar-mp4"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	cli := NewClient(config.SRVORConfig{AvatarEngineURL: srv.URL})
	health, err := cli.AvatarEngineHealth(context.Background())
	if err != nil || health["ok"] != true {
		t.Fatalf("AvatarEngineHealth 探活失败: health=%+v err=%v", health, err)
	}

	seed := int64(42)
	res, err := cli.GenerateLivingAvatar(context.Background(), AvatarGenerateRequest{
		Image:     FilePart{Filename: "host.png", Data: []byte("png-bytes")},
		Audio:     FilePart{Filename: "speech.wav", Data: []byte("wav-bytes")},
		PoseVideo: &FilePart{Filename: "pose.mp4", Data: []byte("mp4-bytes")},
		Framing:   "full_body",
		Prompt:    "natural hand gestures, clean studio background",
		Seed:      &seed,
	})
	if err != nil {
		t.Fatalf("GenerateLivingAvatar 失败: %v", err)
	}
	if !res.IsBinary || string(res.BinaryData) != "ftypisom-living-avatar-mp4" {
		t.Fatalf("期望返回二进制 MP4，实际: isBin=%v len=%d", res.IsBinary, len(res.BinaryData))
	}
	if gotImageName != "host.png" || gotAudioName != "speech.wav" || gotPoseName != "pose.mp4" {
		t.Fatalf("multipart 文件名异常: img=%q audio=%q pose=%q", gotImageName, gotAudioName, gotPoseName)
	}
	if gotFields["engine"] != "wan22_s2v" || gotFields["framing"] != "full_body" || gotFields["fps"] != "16" ||
		gotFields["resolution"] != "480p" || gotFields["num_steps"] != "6" || gotFields["seed"] != "42" || gotFields["emo"] != "4" {
		t.Fatalf("multipart 表单参数异常: %+v", gotFields)
	}
	if res.Headers["X-Avatar-Engine"] != "wan22_s2v" || res.Headers["X-Avatar-Elapsed-Ms"] != "98500" || res.Headers["X-Avatar-Duration"] != "5.0" {
		t.Fatalf("响应头未正确解码: %+v", res.Headers)
	}
}

func TestExtractSubtitlesNormalizesAutoLangs(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/subtitles/extract" {
			http.NotFound(w, r)
			return
		}
		if err := r.ParseMultipartForm(4 << 20); err != nil {
			t.Fatalf("解析 multipart 失败: %v", err)
		}
		seen = append(seen, r.FormValue("langs"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"language":"en","segments":[]}`))
	}))
	defer srv.Close()

	cli := NewClient(config.SRVORConfig{SubtitleURL: srv.URL})
	media := FilePart{Filename: "speech.wav", Data: []byte("wav")}
	for _, in := range []string{"auto", "", "en,fr"} {
		if _, err := cli.ExtractSubtitles(context.Background(), media, in, "", true); err != nil {
			t.Fatalf("ExtractSubtitles(%q) 失败: %v", in, err)
		}
	}
	want := []string{"zh,en", "zh", "en"}
	if len(seen) != len(want) {
		t.Fatalf("收到请求数异常: got=%v want=%v", seen, want)
	}
	for i := range want {
		if seen[i] != want[i] {
			t.Fatalf("第 %d 次 langs=%q, 期望 %q (all=%v)", i, seen[i], want[i], seen)
		}
	}
}
