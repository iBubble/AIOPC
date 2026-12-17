package srvor

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ai-opc/opc-server/internal/config"
)

func TestZImageTurboAutoDefaults(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/images/generations" {
			t.Fatalf("意外路径: %s", r.URL.Path)
		}
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"b64_json":"aGVsbG8="}],"output_format":"png"}`))
	}))
	defer srv.Close()

	cli := NewClient(config.SRVORConfig{T2IURL: srv.URL})
	res, err := cli.GenerateZImage(context.Background(), ZImageRequest{
		Prompt:        "国风极简陶瓷茶具特写",
		GuidanceScale: 7.5, // 必须强制修正为 0.0
	})
	if err != nil || len(res.Data) != 1 {
		t.Fatalf("GenerateZImage 失败: %v", err)
	}
	if gotBody["num_inference_steps"] != float64(9) || gotBody["guidance_scale"] != float64(0) {
		t.Fatalf("Z-Image-Turbo 未自动补齐 9 步 / 0.0 引导: %+v", gotBody)
	}
}

func TestMiniMaxH3ReferenceFieldDistinctionAndBinaryStream(t *testing.T) {
	var lastFieldNames []string
	var lastExtra map[string]any
	var lastSteps, lastFlowShift string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(16 << 20); err != nil {
			t.Fatalf("解析 multipart 失败: %v", err)
		}
		lastFieldNames = nil
		for k, files := range r.MultipartForm.File {
			for range files {
				lastFieldNames = append(lastFieldNames, k)
			}
		}
		lastSteps = r.FormValue("num_inference_steps")
		lastFlowShift = r.FormValue("flow_shift")
		lastExtra = nil
		_ = json.Unmarshal([]byte(r.FormValue("extra_params")), &lastExtra)
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("X-Inference-Time-S", "12.5")
		_, _ = w.Write([]byte("FAKE_MP4_STREAM"))
	}))
	defer srv.Close()

	cli := NewClient(config.SRVORConfig{VideoURL: srv.URL})

	// 场景 1：单图 ref2va + Turbo 8 步 -> 必须用 input_reference（单数）、不含 sampler_mode，且强制 steps=9 / flow_shift=6 / audio_flow_shift=3
	res1, err := cli.GenerateH3VideoSync(context.Background(), H3VideoRequest{
		Prompt:            "cinematic portrait talking",
		Task:              "ref2va",
		NumInferenceSteps: 8, // 即使调用方误传 8 也必须自动矫正为 9 sigma 点
		TurboMode:         "ref2v_turbo8",
		InputImages:       []FilePart{{Filename: "p1.png", Data: []byte("img1")}},
	})
	if err != nil || string(res1.MP4Bytes) != "FAKE_MP4_STREAM" || res1.InferenceTimeS != "12.5" {
		t.Fatalf("单图 H3 调用异常: res=%+v err=%v", res1, err)
	}
	if len(lastFieldNames) != 1 || lastFieldNames[0] != "input_reference" {
		t.Fatalf("单图必须传 input_reference，实际: %v", lastFieldNames)
	}
	if _, hasSampler := lastExtra["sampler_mode"]; hasSampler {
		t.Fatalf("Turbo 模式必须省略 sampler_mode: %+v", lastExtra)
	}
	if lastSteps != "9" || lastFlowShift != "6" || lastExtra["audio_flow_shift"] != float64(3) {
		t.Fatalf("ref2v_turbo8 必须强制 steps=9, flow_shift=6, audio_flow_shift=3，实际 steps=%s shift=%s extra=%+v", lastSteps, lastFlowShift, lastExtra)
	}

	// 场景 2：双图 fl2va 首尾帧 -> 必须用 input_references（复数）且含 frame_indices:[0,-1]
	_, err = cli.GenerateH3VideoSync(context.Background(), H3VideoRequest{
		Prompt: "smooth transition",
		Task:   "fl2va",
		InputImages: []FilePart{
			{Filename: "first.png", Data: []byte("img1")},
			{Filename: "last.png", Data: []byte("img2")},
		},
	})
	if err != nil {
		t.Fatalf("双图 fl2va 失败: %v", err)
	}
	if len(lastFieldNames) != 2 || lastFieldNames[0] != "input_references" || lastFieldNames[1] != "input_references" {
		t.Fatalf("双图必须重复传 input_references，实际: %v", lastFieldNames)
	}
	fi, ok := lastExtra["frame_indices"].([]any)
	if !ok || len(fi) != 2 || fi[0] != float64(0) || fi[1] != float64(-1) {
		t.Fatalf("fl2va 双图必须自动注入 frame_indices:[0,-1]，实际: %+v", lastExtra)
	}
}

func TestLipsyncContentTypeSplit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseMultipartForm(8 << 20)
		if r.FormValue("mode") == "strong" {
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("MP4_OK"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"skipped","reason":"no_face"}`))
	}))
	defer srv.Close()

	cli := NewClient(config.SRVORConfig{LipsyncURL: srv.URL})
	binRes, err := cli.ProcessLipsync(context.Background(), FilePart{Filename: "a.mp4", Data: []byte("v")}, nil, "strong", 0, false)
	if err != nil || !binRes.IsBinary || string(binRes.BinaryData) != "MP4_OK" {
		t.Fatalf("Lipsync strong 应解析为二进制 MP4: %+v err=%v", binRes, err)
	}
	jsonRes, err := cli.ProcessLipsync(context.Background(), FilePart{Filename: "a.mp4", Data: []byte("v")}, nil, "light", 0, false)
	if err != nil || jsonRes.IsBinary || jsonRes.JSONPayload["reason"] != "no_face" {
		t.Fatalf("Lipsync JSON 跳过响应解析异常: %+v err=%v", jsonRes, err)
	}
}

func TestChatCompletionsDisableThinkingInjectsTemplateKwargs(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"c1","choices":[{"index":0,"message":{"role":"assistant","content":"ok"}}]}`))
	}))
	defer srv.Close()

	cli := NewClient(config.SRVORConfig{LLMURL: srv.URL})
	_, err := cli.ChatCompletions(context.Background(), ChatRequest{
		Model:           "qwen3.8-27b",
		Messages:        []ChatMessage{{Role: "user", Content: "hi"}},
		DisableThinking: true,
	}, false)
	if err != nil {
		t.Fatalf("ChatCompletions 失败: %v", err)
	}
	kwargs, ok := gotBody["chat_template_kwargs"].(map[string]any)
	if !ok || kwargs["enable_thinking"] != false {
		t.Fatalf("DisableThinking=true 必须注入 chat_template_kwargs.enable_thinking=false，实际: %+v", gotBody)
	}
}
