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
	"testing"

	"github.com/ai-opc/opc-server/internal/config"
)

func TestWaveC_SRVOR_Ref2VA_ValidationTokensAndSingleLoRA(t *testing.T) {
	if len(TestedH3PEFTLoRAs) < 11 {
		t.Fatalf("TestedH3PEFTLoRAs 期望至少 11 个已测 PEFT LoRA，实际 %d", len(TestedH3PEFTLoRAs))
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
