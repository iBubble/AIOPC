package handlers_visual

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/config"
	"github.com/ai-opc/opc-server/internal/media"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/ai-opc/opc-server/internal/sse"
	"github.com/ai-opc/opc-server/internal/storage"
)

func TestEncodeImageDataURLForVLMCompressesOversizedImage(t *testing.T) {
	raw := makeOpaqueRGBPNG(t, 1280, 720)
	dataURL := encodeImageDataURLForVLM(raw)
	if !strings.HasPrefix(dataURL, "data:image/jpeg;base64,") {
		t.Fatalf("期望 VLM 统一编码为 JPEG DataURL，实际前缀: %s", dataURL[:min(40, len(dataURL))])
	}
	b64 := strings.TrimPrefix(dataURL, "data:image/jpeg;base64,")
	decodedBytes, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		t.Fatalf("解码 Base64 失败: %v", err)
	}
	img, fmtName, err := image.Decode(bytes.NewReader(decodedBytes))
	if err != nil || fmtName != "jpeg" {
		t.Fatalf("期望 JPEG 缩图，实际 format=%s err=%v", fmtName, err)
	}
	if b := img.Bounds(); max(b.Dx(), b.Dy()) > 512 {
		t.Fatalf("长边应 <=512，实际 %dx%d", b.Dx(), b.Dy())
	}
	if fb := encodeImageDataURLForVLM([]byte("synthetic-bytes")); !strings.HasPrefix(fb, "data:image/png;base64,") {
		t.Fatalf("非图片字节应优雅退回 Base64 DataURL 兜底: %s", fb)
	}
}

func TestDirectorV3TailClipInertiaWiring(t *testing.T) {
	var mu sync.Mutex
	type h3Cap struct {
		Task      string
		Prompt    string
		RefNames  []string
		ExtraJSON string
	}
	var h3Caps []h3Cap
	var tailReqs []map[string]any
	mockActualTailDur := 2.2

	pngBytes := makeOpaqueRGBPNG(t, 96, 96)
	mp4Bytes := []byte("ftypisom-mock-mp4-video")

	srvorSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/videos/sync":
			_ = r.ParseMultipartForm(32 << 20)
			var extra map[string]any
			_ = json.Unmarshal([]byte(r.FormValue("extra_params")), &extra)
			var names []string
			for _, f := range r.MultipartForm.File["input_references"] {
				names = append(names, f.Filename)
			}
			for _, f := range r.MultipartForm.File["input_reference"] {
				names = append(names, f.Filename)
			}
			mu.Lock()
			h3Caps = append(h3Caps, h3Cap{
				Task:      firstNonEmptyStr(extra, "task"),
				Prompt:    r.FormValue("prompt"),
				RefNames:  names,
				ExtraJSON: r.FormValue("extra_params"),
			})
			mu.Unlock()
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write(mp4Bytes)
		case "/v1/media/last-frame":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pngBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srvorSrv.Close()

	mediaSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		switch r.URL.Path {
		case "/internal/v1/video/extract-tail-clip":
			outPath, _ := body["output_path"].(string)
			_ = os.MkdirAll(filepath.Dir(outPath), 0o755)
			_ = os.WriteFile(outPath, []byte("ftypisom-mock-tail-2.2s"), 0o644)
			mu.Lock()
			tailReqs = append(tailReqs, body)
			dur := mockActualTailDur
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"output_path": outPath, "actual_duration_sec": dur})
		case "/internal/v1/video/concat":
			outPath, _ := body["output_path"].(string)
			_ = os.MkdirAll(filepath.Dir(outPath), 0o755)
			_ = os.WriteFile(outPath, mp4Bytes, 0o644)
			_ = json.NewEncoder(w).Encode(map[string]any{"output_path": outPath})
		default:
			http.NotFound(w, r)
		}
	}))
	defer mediaSrv.Close()

	store, _ := storage.NewLocalStore(t.TempDir(), "https://opc.liukun.com", "test-secret")
	cfg := &config.Config{SRVOR: config.SRVORConfig{VideoURL: srvorSrv.URL, SubtitleURL: srvorSrv.URL}}
	d := &common.Deps{
		Config: cfg, SRVOR: srvor.NewClient(cfg.SRVOR),
		Storage: store, Media: media.NewClient(mediaSrv.URL, "tok"),
		Queue: queue.NewManager(nil, sse.NewBroker(nil)),
	}
	cp := directorCommonParams{
		CommonPrompt: "woman in red silk dress, warm golden rim light", AspectRatio: "16:9",
		SoundMode: "mute", TailClipInertia: true,
	}
	segs := []directorSegmentInput{
		{Index: 1, Mode: "t2v", Prompt: "She turns around and picks up the cup", DurationSec: 4},
		{Index: 2, Mode: "i2v", Prompt: "From the opening pose, she slowly raises the cup", DurationSec: 4, ChainLastFrame: true},
	}
	_, doneSegs, err := executeDirectorPipelineWithOptions(
		context.Background(), d, "ws_v3", "usr_v3", "tsk_v3_on", "DIRECTOR_CINEMA_21", "", 21, 768, cp, segs, directorExecOptions{},
	)
	if err != nil {
		t.Fatalf("V3 导演台执行失败: %v", err)
	}
	if len(tailReqs) != 1 || tailReqs[0]["tail_sec"] != float64(2.2) {
		t.Fatalf("期望调用 1 次 extract-tail-clip (2.2s)，实际: %+v", tailReqs)
	}
	if len(h3Caps) != 2 || h3Caps[1].Task != "ref2va" {
		t.Fatalf("期望第 2 段升级为 ref2va，实际: %+v", h3Caps)
	}
	joinedRefs := strings.Join(h3Caps[1].RefNames, ",")
	if !strings.Contains(joinedRefs, "lastframe_01.png") || !strings.Contains(joinedRefs, "tailclip_01.mp4") {
		t.Fatalf("第 2 段应同时附带尾帧 PNG 与尾片 MP4，实际附件: %v", h3Caps[1].RefNames)
	}
	if !strings.Contains(h3Caps[1].Prompt, "<Picture 1>") || !strings.Contains(h3Caps[1].Prompt, "<Video 1>") || !strings.Contains(h3Caps[1].Prompt, "Established state:") {
		t.Fatalf("第 2 段提示词应含 <Picture 1>/<Video 1> 与 Established state，实际: %s", h3Caps[1].Prompt)
	}
	if b, _ := doneSegs[1].Meta["used_tail_clip_inertia"].(bool); !b {
		t.Fatalf("第 2 段元数据应标记 used_tail_clip_inertia=true: %+v", doneSegs[1].Meta)
	}

	// 验证尾片实际时长 < 2.0s 时安全降级为静态尾帧 fl2va，绝不传入 :29102 触发 HTTP 500
	mu.Lock()
	h3Caps = nil
	tailReqs = nil
	mockActualTailDur = 1.5
	mu.Unlock()
	_, doneFallback, err := executeDirectorPipelineWithOptions(
		context.Background(), d, "ws_v3", "usr_v3", "tsk_v3_fb", "DIRECTOR_CINEMA_21", "", 21, 768, cp, segs, directorExecOptions{},
	)
	if err != nil {
		t.Fatalf("V3 尾片 <2.0s 降级场景执行失败: %v", err)
	}
	if len(h3Caps) != 2 || h3Caps[1].Task != "fl2va" {
		t.Fatalf("尾片 <2.0s 时第 2 段应安全降级为 fl2va，实际: %+v", h3Caps)
	}
	fbRefs := strings.Join(h3Caps[1].RefNames, ",")
	if strings.Contains(fbRefs, "tailclip_01.mp4") || !strings.Contains(fbRefs, "lastframe_01.png") {
		t.Fatalf("降级场景应仅附带静态尾帧且不附带 <2s 尾片 MP4，实际: %v", h3Caps[1].RefNames)
	}
	if b, _ := doneFallback[1].Meta["used_tail_clip_inertia"].(bool); b {
		t.Fatalf("降级场景 used_tail_clip_inertia 应为 false: %+v", doneFallback[1].Meta)
	}
	_ = io.Discard
	_ = color.White
}

func TestGridComposeContinuousSegmentsAppliesContinuityPolicy(t *testing.T) {
	env := newV2TestEnv(t, "ws_grid_v1")
	defer env.closeFn()
	env.onChat = func(idx int, req srvor.ChatRequest) (string, string, int) {
		return `{"global_character_lock":"woman in red silk dress","global_style_theme":"warm golden rim light","shots":[]}`, "stop", http.StatusOK
	}
	img1, err := saveAndRegisterAsset(context.Background(), env.deps, env.wsID, "usr_v2", "image", "grid_cell",
		"c1.png", "image/png", "g1", "cell1", makeOpaqueRGBPNG(t, 128, 72), nil)
	if err != nil {
		t.Fatalf("保存图片 1 失败: %v", err)
	}
	img2, err := saveAndRegisterAsset(context.Background(), env.deps, env.wsID, "usr_v2", "image", "grid_cell",
		"c2.png", "image/png", "g1", "cell2", makeOpaqueRGBPNG(t, 128, 72), nil)
	if err != nil {
		t.Fatalf("保存图片 2 失败: %v", err)
	}

	shots := []gridShotItem{
		{Index: 1, AssetID: img1.ID, Prompt: "From the opening pose, she turns around and picks up the porcelain cup", DurationSec: 4},
		{Index: 2, AssetID: img2.ID, Prompt: "From the initial frame, she raises the teacup calmly", DurationSec: 4, ChainPrev: true},
	}
	_, err = executeGridComposeWithReuse(
		context.Background(), env.deps, env.wsID, "usr_v2", "tsk_grid_v1", "16:9", 24, shots, false, "", nil,
		gridComposeAudioOptions{AutoSFX: false, AutoBGM: false},
		gridComposeQualityOptions{QualityPreset: "cinema_21", ShortEdge: 768, AntiLiquify: "max", FaceRefine: false, CRF: 16},
	)
	if err != nil {
		t.Fatalf("宫格连续拼接失败: %v", err)
	}
	if len(env.h3Calls) != 2 {
		t.Fatalf("期望调用 2 次 H3 视频生成，实际 %d", len(env.h3Calls))
	}
	p2 := env.h3Calls[1].Prompt
	if !strings.Contains(p2, "(Visual continuity locks:") || !strings.Contains(p2, "Established state:") {
		t.Fatalf("第 2 段连续拼接应注入 V1 视觉锁与既定背景态，实际: %s", p2)
	}
	if strings.Contains(strings.ToLower(p2), "opening pose") || strings.Contains(strings.ToLower(p2), "initial frame") {
		t.Fatalf("第 2 段连续拼接应剥离重启词，实际: %s", p2)
	}
}

func TestGridSingleSegmentRegenAppliesContinuityPolicy(t *testing.T) {
	env := newV2TestEnv(t, "ws_grid_seg_v1")
	defer env.closeFn()
	env.onChat = func(idx int, req srvor.ChatRequest) (string, string, int) {
		return `{"global_character_lock":"woman in red silk dress","global_style_theme":"warm golden rim light","shots":[]}`, "stop", http.StatusOK
	}
	img1, _ := saveAndRegisterAsset(context.Background(), env.deps, env.wsID, "usr_v2", "image", "grid_cell",
		"s1.png", "image/png", "g2", "cell1", makeOpaqueRGBPNG(t, 128, 72), nil)
	img2, _ := saveAndRegisterAsset(context.Background(), env.deps, env.wsID, "usr_v2", "image", "grid_cell",
		"s2.png", "image/png", "g2", "cell2", makeOpaqueRGBPNG(t, 128, 72), nil)
	prevClip, _ := saveAndRegisterAsset(context.Background(), env.deps, env.wsID, "usr_v2", "video", "grid_clip_seg",
		"prev_seg1.mp4", "video/mp4", "tsk_seg_v1", "shot_01", []byte("ftypisom-mock-v2-mp4"), nil)

	shots := []gridShotItem{
		{Index: 1, AssetID: img1.ID, Prompt: "From the opening pose, she turns around and picks up the porcelain cup", DurationSec: 4},
		{Index: 2, AssetID: img2.ID, Prompt: "From the initial frame, she raises the teacup calmly", DurationSec: 4, ChainPrev: true},
	}
	params := map[string]any{"aspect_ratio": "16:9", "auto_sfx": false, "face_refine": false}
	res := map[string]any{
		"completed_segments": []any{map[string]any{"seg_index": 1, "asset_id": prevClip.ID}},
	}
	if _, err := synthesizeGridSingleSegmentWithHook(
		context.Background(), env.deps, env.wsID, "usr_v2", "tsk_seg_v1", "tsk_seg_v1", 2, shots, params, res,
	); err != nil {
		t.Fatalf("单段重生成连续分镜失败: %v", err)
	}
	if len(env.h3Calls) != 1 {
		t.Fatalf("期望调用 1 次 H3 视频生成，实际 %d", len(env.h3Calls))
	}
	p := env.h3Calls[0].Prompt
	if !strings.Contains(p, "(Visual continuity locks:") || !strings.Contains(p, "Established state:") {
		t.Fatalf("单段重生成连续分镜应注入 V1 视觉锁与既定背景态，实际: %s", p)
	}
	if strings.Contains(strings.ToLower(p), "opening pose") || strings.Contains(strings.ToLower(p), "initial frame") {
		t.Fatalf("单段重生成连续分镜应剥离重启词，实际: %s", p)
	}
}
