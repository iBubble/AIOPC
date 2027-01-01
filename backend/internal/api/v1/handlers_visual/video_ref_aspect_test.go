package handlers_visual

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/ai-opc/opc-server/internal/config"
	"github.com/ai-opc/opc-server/internal/srvor"
)

func makeGradientRectPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{
				R: uint8((x * 200) / max(1, w)),
				G: uint8((y * 200) / max(1, h)),
				B: 180,
				A: 255,
			})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("编码测试矩形 PNG 失败: %v", err)
	}
	return buf.Bytes()
}

func TestVideoRefAspectOutpaintFor3to4To16to9AndZeroCostSameRatio(t *testing.T) {
	resetVideoRefAspectCacheForTest()
	defer resetVideoRefAspectCacheForTest()

	env := newV2TestEnv(t, "ws_vid_aspect_outpaint")
	defer env.closeFn()

	outpainted169 := makeGradientRectPNG(t, 1344, 768)
	outpaintB64 := base64.StdEncoding.EncodeToString(outpainted169)
	var editCalls atomic.Int32
	var mu sync.Mutex
	var editSize, editPrompt, sentVideoRefSize string

	mockSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/images/edits":
			editCalls.Add(1)
			_ = r.ParseMultipartForm(32 << 20)
			mu.Lock()
			editSize = r.FormValue("size")
			editPrompt = r.FormValue("prompt")
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"output_format": "png",
				"data":          []map[string]any{{"b64_json": outpaintB64}},
			})
		case "/v1/videos", "/v1/videos/sync":
			_ = r.ParseMultipartForm(64 << 20)
			fh := r.MultipartForm.File["input_reference"]
			if len(fh) > 0 {
				f, _ := fh[0].Open()
				if f != nil {
					cfg, _, _ := image.DecodeConfig(f)
					_ = f.Close()
					mu.Lock()
					sentVideoRefSize = cfgSizeStr(cfg.Width, cfg.Height)
					mu.Unlock()
				}
			}
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("fake-mp4-data"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockSrv.Close()
	env.deps.SRVOR = srvor.NewClient(config.SRVORConfig{I2IURL: mockSrv.URL, VideoURL: mockSrv.URL})

	// 1. 3:4 竖图转 16:9 横屏：auto 应自动触发 AI 智能扩图
	portraitSaved, err := saveAndRegisterAsset(
		context.Background(), env.deps, env.wsID, "usr_vid_asp",
		"image", "upload", "portrait_3x4.png", "image/png", "", "video_frame",
		makeGradientRectPNG(t, 192, 256), nil,
	)
	if err != nil {
		t.Fatalf("保存 3:4 测试图失败: %v", err)
	}
	rec, resp := env.doJSON(t, http.MethodPost, "/api/v1/videos/generate", map[string]any{
		"task":                "fl2va",
		"prompt":              "海边女孩缓缓起身迎着海风微笑",
		"aspect_ratio":        "16:9",
		"reference_asset_ids": []string{portraitSaved.ID},
		"reference_fit_mode":  "auto",
		"sync":                true,
	})
	if rec.Code != http.StatusOK || resp.Code != 0 {
		t.Fatalf("3:4 转 16:9 视频生成失败: code=%d body=%s", rec.Code, rec.Body.String())
	}
	mu.Lock()
	gotEditSize, gotEditPrompt, gotVideoSize := editSize, editPrompt, sentVideoRefSize
	mu.Unlock()
	if editCalls.Load() != 1 || gotEditSize != "1344x768" || !strings.Contains(gotEditPrompt, "【无缝画幅扩图】") {
		t.Fatalf("期望调用 1 次 1344x768 智能扩图，实际 calls=%d size=%s prompt=%s", editCalls.Load(), gotEditSize, gotEditPrompt)
	}
	if gotVideoSize != "1344x768" {
		t.Fatalf("送入 MiniMax-H3 的首帧图应为 1344x768，实际: %s", gotVideoSize)
	}

	// 2. 同比例 16:9 图 + 16:9 目标：零耗时透传，不应调用扩图或 VLM
	landSaved, err := saveAndRegisterAsset(
		context.Background(), env.deps, env.wsID, "usr_vid_asp",
		"image", "upload", "land_16x9.png", "image/png", "", "video_frame",
		makeGradientRectPNG(t, 320, 180), nil,
	)
	if err != nil {
		t.Fatalf("保存 16:9 测试图失败: %v", err)
	}
	rec2, resp2 := env.doJSON(t, http.MethodPost, "/api/v1/videos/generate", map[string]any{
		"task":                "fl2va",
		"prompt":              "海风吹拂",
		"aspect_ratio":        "16:9",
		"reference_asset_ids": []string{landSaved.ID},
		"reference_fit_mode":  "auto",
		"sync":                true,
	})
	if rec2.Code != http.StatusOK || resp2.Code != 0 {
		t.Fatalf("16:9 同比例视频生成失败: code=%d body=%s", rec2.Code, rec2.Body.String())
	}
	if editCalls.Load() != 1 {
		t.Fatalf("同比例图像不应再次调用扩图，实际 calls=%d", editCalls.Load())
	}
}

func cfgSizeStr(w, h int) string {
	return fmtInt(w) + "x" + fmtInt(h)
}

func fmtInt(v int) string {
	return json.Number(strings.TrimSpace(string(mustJSONInt(v)))).String()
}

func mustJSONInt(v int) []byte {
	b, _ := json.Marshal(v)
	return b
}

func TestVideoRefAspectOutpaintFallbackAndVLMSmartCrop(t *testing.T) {
	resetVideoRefAspectCacheForTest()
	defer resetVideoRefAspectCacheForTest()

	env := newV2TestEnv(t, "ws_vid_aspect_crop")
	defer env.closeFn()

	var vlmCalls atomic.Int32
	var mu sync.Mutex
	var lastVideoRefW, lastVideoRefH int

	mockSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/images/edits":
			http.Error(w, "outpaint error", http.StatusInternalServerError)
		case "/v1/chat/completions":
			vlmCalls.Add(1)
			// 模拟 VLM 返回头部偏上区域 (y0=0.05..0.55)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []map[string]any{{"message": map[string]any{
					"content": `{"x0":0.25,"y0":0.05,"x1":0.75,"y1":0.55,"focus_x":0.50,"focus_y":0.20}`,
				}}},
			})
		case "/v1/videos", "/v1/videos/sync":
			_ = r.ParseMultipartForm(64 << 20)
			fh := r.MultipartForm.File["input_reference"]
			if len(fh) > 0 {
				f, _ := fh[0].Open()
				if f != nil {
					cfg, _, _ := image.DecodeConfig(f)
					_ = f.Close()
					mu.Lock()
					lastVideoRefW, lastVideoRefH = cfg.Width, cfg.Height
					mu.Unlock()
				}
			}
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("fake-mp4-crop"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockSrv.Close()
	env.deps.SRVOR = srvor.NewClient(config.SRVORConfig{I2IURL: mockSrv.URL, LLMURL: mockSrv.URL, VideoURL: mockSrv.URL})

	// 1. 3:4 竖图扩图失败时自动降级智能裁剪为精确 16:9，且不切掉头部
	portraitSaved, err := saveAndRegisterAsset(
		context.Background(), env.deps, env.wsID, "usr_vid_crop",
		"image", "upload", "p_fallback.png", "image/png", "", "video_frame",
		makeGradientRectPNG(t, 320, 480), nil,
	)
	if err != nil {
		t.Fatalf("保存测试图失败: %v", err)
	}
	rec1, resp1 := env.doJSON(t, http.MethodPost, "/api/v1/videos/generate", map[string]any{
		"task":                "fl2va",
		"prompt":              "海边漫步",
		"aspect_ratio":        "16:9",
		"reference_asset_ids": []string{portraitSaved.ID},
		"reference_fit_mode":  "auto",
		"sync":                true,
	})
	if rec1.Code != http.StatusOK || resp1.Code != 0 {
		t.Fatalf("扩图降级裁剪失败: code=%d body=%s", rec1.Code, rec1.Body.String())
	}
	mu.Lock()
	w1, h1 := lastVideoRefW, lastVideoRefH
	mu.Unlock()
	if w1 <= 0 || h1 <= 0 || float64(w1)/float64(h1) < 1.70 {
		t.Fatalf("降级裁剪后应得到 16:9 横图，实际 %dx%d", w1, h1)
	}

	// 2. 4:3 图转 16:9：auto 直接走 VLM 智能裁剪（ratioDiff=1.33<=1.38）
	saved43, err := saveAndRegisterAsset(
		context.Background(), env.deps, env.wsID, "usr_vid_crop",
		"image", "upload", "photo_43.png", "image/png", "", "video_frame",
		makeGradientRectPNG(t, 400, 300), nil,
	)
	if err != nil {
		t.Fatalf("保存 4:3 图失败: %v", err)
	}
	rec2, resp2 := env.doJSON(t, http.MethodPost, "/api/v1/videos/generate", map[string]any{
		"task":                "fl2va",
		"prompt":              "镜头微推进",
		"aspect_ratio":        "16:9",
		"reference_asset_ids": []string{saved43.ID},
		"reference_fit_mode":  "auto",
		"sync":                true,
	})
	if rec2.Code != http.StatusOK || resp2.Code != 0 {
		t.Fatalf("4:3 智能裁剪失败: code=%d body=%s", rec2.Code, rec2.Body.String())
	}
	if vlmCalls.Load() < 1 {
		t.Fatalf("期望调用 VLM 主体定位裁剪，实际 calls=%d", vlmCalls.Load())
	}
	mu.Lock()
	w2, h2 := lastVideoRefW, lastVideoRefH
	mu.Unlock()
	if w2 != 400 || h2 != 225 {
		t.Fatalf("400x300 4:3 图按 16:9 裁剪应得到 400x225，实际 %dx%d", w2, h2)
	}
}

func TestDirectorAntiCropMapsToOutpaint(t *testing.T) {
	resetVideoRefAspectCacheForTest()
	defer resetVideoRefAspectCacheForTest()

	env := newV2TestEnv(t, "ws_dir_anticrop")
	defer env.closeFn()

	outpaintB64 := base64.StdEncoding.EncodeToString(makeGradientRectPNG(t, 1344, 768))
	var editCalled atomic.Int32
	mockSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/images/edits":
			editCalled.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"output_format": "png",
				"data":          []map[string]any{{"b64_json": outpaintB64}},
			})
		case "/v1/videos", "/v1/videos/sync":
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("fake-dir-mp4"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockSrv.Close()
	env.deps.SRVOR = srvor.NewClient(config.SRVORConfig{I2IURL: mockSrv.URL, VideoURL: mockSrv.URL})

	saved43, _ := saveAndRegisterAsset(
		context.Background(), env.deps, env.wsID, "usr_dir",
		"image", "upload", "dir_43.png", "image/png", "", "video_frame",
		makeGradientRectPNG(t, 400, 300), nil,
	)
	rec, resp := env.doJSON(t, http.MethodPost, "/api/v1/videos/director/submit", map[string]any{
		"title":       "防裁切导演测试",
		"workflow_id": "DIRECTOR_TESTED8",
		"common_params": map[string]any{
			"aspect_ratio": "16:9",
			"anti_crop":    true,
			"sound_mode":   "mute",
		},
		"segments": []map[string]any{{
			"index":               1,
			"mode":                "i2v",
			"duration_sec":        4,
			"prompt":              "镜头平稳推近",
			"reference_asset_ids": []string{saved43.ID},
		}},
		"sync": true,
	})
	if rec.Code != http.StatusOK || resp.Code != 0 {
		t.Fatalf("导演台 AntiCrop 提交失败: code=%d body=%s", rec.Code, rec.Body.String())
	}
	if editCalled.Load() != 1 {
		t.Fatalf("AntiCrop=true 即使 4:3->16:9 轻微差也应强制走 outpaint 扩图，实际 editCalls=%d", editCalled.Load())
	}
}
