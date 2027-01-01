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
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/ai-opc/opc-server/internal/config"
	"github.com/ai-opc/opc-server/internal/media"
	"github.com/ai-opc/opc-server/internal/srvor"
)

type capturedH3GridCall struct {
	Prompt         string
	NegativePrompt string
	AspectRatio    string
	RefW           int
	RefH           int
}

func makeTexturedRectPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := uint8(((x*37 + y*17) % 180) + 40)
			if x%9 < 2 || y%9 < 2 {
				v = 230
			}
			img.SetRGBA(x, y, color.RGBA{R: v, G: v, B: uint8(min(255, int(v)+12)), A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("编码纹理测试图失败: %v", err)
	}
	return buf.Bytes()
}

// makeBlurredBandArtifactPNG 构造模拟 Qwen 保留人工上下模糊边带+接缝阶跃的 1024x1024 瑕疵图。
func makeBlurredBandArtifactPNG(t *testing.T) []byte {
	t.Helper()
	const w, h = 512, 512
	band := 112 // ~16:9 嵌入 1:1 后的上下条带
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if y < band || y >= h-band {
				img.SetRGBA(x, y, color.RGBA{R: 175, G: 175, B: 175, A: 255})
				continue
			}
			v := uint8(45)
			if (x/6+y/6)%2 == 0 {
				v = 210
			}
			img.SetRGBA(x, y, color.RGBA{R: v, G: v, B: v, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("编码模糊边带测试图失败: %v", err)
	}
	return buf.Bytes()
}

func TestGridComposeAutoCorrectsWrong1to1AspectRatioForWideCells(t *testing.T) {
	resetVideoRefAspectCacheForTest()
	defer resetVideoRefAspectCacheForTest()

	env := newV2TestEnv(t, "ws_grid_ratio_fix")
	defer env.closeFn()
	ctx := context.Background()

	var (
		mu        sync.Mutex
		editCalls int
		h3Calls   []capturedH3GridCall
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/images/edits":
			mu.Lock()
			editCalls++
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"output_format": "png",
				"data":          []map[string]any{{"b64_json": base64.StdEncoding.EncodeToString(makeTexturedRectPNG(t, 1024, 1024))}},
			})
		case "/v1/videos/sync":
			_ = r.ParseMultipartForm(64 << 20)
			var cw, ch int
			if files := r.MultipartForm.File["input_reference"]; len(files) > 0 {
				if f, err := files[0].Open(); err == nil {
					if cfg, _, dErr := image.DecodeConfig(f); dErr == nil {
						cw, ch = cfg.Width, cfg.Height
					}
					_ = f.Close()
				}
			}
			mu.Lock()
			h3Calls = append(h3Calls, capturedH3GridCall{
				Prompt:         r.FormValue("prompt"),
				NegativePrompt: r.FormValue("negative_prompt"),
				AspectRatio:    r.FormValue("aspect_ratio"),
				RefW:           cw,
				RefH:           ch,
			})
			mu.Unlock()
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("ftypisom-mock-mp4"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	env.deps.SRVOR = srvor.NewClient(config.SRVORConfig{I2IURL: srv.URL, VideoURL: srv.URL})

	wideImg := makeTexturedRectPNG(t, 557, 314)
	c1, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_g", "image", "grid_cell", "c1.png", "image/png", "", "", wideImg, nil)
	c2, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_g", "image", "grid_cell", "c2.png", "image/png", "", "", wideImg, nil)
	c3, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_g", "image", "grid_cell", "c3.png", "image/png", "", "", wideImg, nil)
	// 1) 未显式改画幅误传 1:1：自动纠偏回 16:9，零扩图且 H3 拿到完整 557x314 宽幅首帧
	recAuto, _ := env.doJSON(t, http.MethodPost, "/api/v1/videos/grid-storyboard/compose", map[string]any{
		"title": "自动纠偏宽幅宫格", "aspect_ratio": "1:1", "aspect_ratio_explicit": false,
		"auto_sfx": false, "auto_bgm": false, "sync": true,
		"shots": []map[string]any{
			{"index": 1, "asset_id": c1.ID, "prompt": "打开设计图纸", "duration_sec": 4},
			{"index": 2, "asset_id": c2.ID, "prompt": "展示海边别墅设计", "duration_sec": 4},
			{"index": 3, "asset_id": c3.ID, "prompt": "放大电脑屏幕细节", "duration_sec": 4},
		},
	})
	if recAuto.Code != http.StatusOK {
		t.Fatalf("自动纠偏合成失败: %d %s", recAuto.Code, recAuto.Body.String())
	}
	mu.Lock()
	gotEditAuto := editCalls
	gotH3Auto := append([]capturedH3GridCall(nil), h3Calls...)
	h3Calls = nil
	mu.Unlock()
	if gotEditAuto != 0 {
		t.Fatalf("同比例 16:9 单格误传默认 1:1 时不应触发扩图，实际 editCalls=%d", gotEditAuto)
	}
	if len(gotH3Auto) != 3 || gotH3Auto[0].AspectRatio != "16:9" || gotH3Auto[0].RefW != 557 || gotH3Auto[0].RefH != 314 {
		t.Fatalf("期望自动纠偏为 16:9 且保留 557x314 首帧，实际: %+v", gotH3Auto)
	}

	// 2) 用户显式勾选 aspect_ratio_explicit=true 指定 1:1：尊重用户选择
	recExp, _ := env.doJSON(t, http.MethodPost, "/api/v1/videos/grid-storyboard/compose", map[string]any{
		"title": "显式1比1宫格", "aspect_ratio": "1:1", "aspect_ratio_explicit": true,
		"auto_sfx": false, "auto_bgm": false, "sync": true,
		"shots": []map[string]any{{"index": 1, "asset_id": c1.ID, "prompt": "展示草图", "duration_sec": 4}},
	})
	if recExp.Code != http.StatusOK {
		t.Fatalf("显式 1:1 合成失败: %d %s", recExp.Code, recExp.Body.String())
	}
	mu.Lock()
	gotH3Exp := append([]capturedH3GridCall(nil), h3Calls...)
	mu.Unlock()
	if len(gotH3Exp) != 1 || gotH3Exp[0].AspectRatio != "1:1" {
		t.Fatalf("显式指定 1:1 时应尊重用户选择，实际: %+v", gotH3Exp)
	}
}

func TestGridSplitReturnsDetectedAspectRatio(t *testing.T) {
	env := newV2TestEnv(t, "ws_grid_split_ratio")
	defer env.closeFn()
	ctx := context.Background()

	cellPNG := makeTexturedRectPNG(t, 557, 314)
	wideMedia := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		outDir, _ := body["output_dir"].(string)
		_ = os.MkdirAll(outDir, 0o755)
		frames := make([]map[string]any, 0, 9)
		for i := 1; i <= 9; i++ {
			fp := filepath.Join(outDir, "wide_cell_"+string(rune('0'+i))+".png")
			_ = os.WriteFile(fp, cellPNG, 0o644)
			frames = append(frames, map[string]any{
				"index": i, "row": (i - 1) / 3, "col": (i - 1) % 3, "path": fp,
				"width": 557, "height": 314, "badge_removed": true,
			})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"mode": "grid_split", "cols": 3, "rows": 3, "count": 9, "badges_removed_count": 9, "frames": frames,
		})
	}))
	defer wideMedia.Close()
	env.deps.Media = media.NewClient(wideMedia.URL, "test-v2-token")

	gridImg, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_sp", "image", "upload", "wide_grid.png", "image/png", "", "", makeTexturedRectPNG(t, 1672, 941), nil)
	rec, envRes := env.doJSON(t, http.MethodPost, "/api/v1/videos/grid-storyboard/split", map[string]any{
		"asset_id": gridImg.ID, "grid_count": 9, "remove_corner_badge": true,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("拆格接口失败: %d %s", rec.Code, rec.Body.String())
	}
	dMap := envRes.Data.(map[string]any)
	if dMap["aspect_ratio"] != "16:9" || toInt(dMap["cell_width"]) != 557 || toInt(dMap["cell_height"]) != 314 {
		t.Fatalf("拆格响应应自动返回单格 16:9 (557x314)，实际: %+v", dMap)
	}
}

func TestGridComposeNoFacePoisonOnArchAndBackViewShots(t *testing.T) {
	resetVideoRefAspectCacheForTest()
	defer resetVideoRefAspectCacheForTest()

	env := newV2TestEnv(t, "ws_grid_arch_guard")
	defer env.closeFn()
	ctx := context.Background()

	var (
		mu      sync.Mutex
		h3Calls []capturedH3GridCall
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/chat/completions":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []map[string]any{{"message": map[string]any{
					"content": `{"global_character_lock":"East Asian female architect with dark hair tied in a low bun wearing a cream shirt","global_style_theme":"Modern architectural villa design","shots":[{"index":1,"subject_type":"back_or_side_person","is_monochrome":false,"frame_anchor_en":"rear over-the-shoulder view of female architect at wooden desk looking at coastal villa monitor","motion_en":"camera holds steady from behind as she inspects the screen"},{"index":2,"subject_type":"architecture_or_object","is_monochrome":false,"frame_anchor_en":"architectural floorplan blueprints unrolling on wooden desk","motion_en":"hands unroll the crisp paper blueprints"},{"index":3,"subject_type":"hands_only","is_monochrome":false,"frame_anchor_en":"close-up of hands holding pencil along metal ruler on blueprint","motion_en":"pencil draws straight architectural line"},{"index":4,"subject_type":"architecture_or_object","is_monochrome":true,"frame_anchor_en":"black-and-white monochrome pencil sketch of modern coastal villa on paper","motion_en":"camera glides gently over monochrome architectural line drawing"},{"index":5,"subject_type":"architecture_or_object","is_monochrome":false,"frame_anchor_en":"silver compact workstation beside architectural wood model","motion_en":"camera tilts smoothly toward silver workstation"}]}`,
				}}},
			})
		case "/v1/videos/sync":
			_ = r.ParseMultipartForm(64 << 20)
			mu.Lock()
			h3Calls = append(h3Calls, capturedH3GridCall{
				Prompt:         r.FormValue("prompt"),
				NegativePrompt: r.FormValue("negative_prompt"),
				AspectRatio:    r.FormValue("aspect_ratio"),
			})
			mu.Unlock()
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("ftypisom-mock-mp4"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	env.deps.SRVOR = srvor.NewClient(config.SRVORConfig{LLMURL: srv.URL, VideoURL: srv.URL})

	frame := makeTexturedRectPNG(t, 557, 314)
	shots := make([]map[string]any, 0, 5)
	prompts := []string{
		"在电脑前使用ASUS RTX Spark进行海边别墅设计",
		"展开传统的设计图纸",
		"仔细在图纸上进行绘制",
		"完成了绘制的创意图",
		"镜头上移，转到ASUS RTX Spark设备上",
	}
	for i, p := range prompts {
		ast, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_arch", "image", "grid_cell", "s.png", "image/png", "", "", frame, nil)
		shots = append(shots, map[string]any{"index": i + 1, "asset_id": ast.ID, "prompt": p, "duration_sec": 3})
	}
	rec, _ := env.doJSON(t, http.MethodPost, "/api/v1/videos/grid-storyboard/compose", map[string]any{
		"title": "建筑设计9宫格复现", "aspect_ratio": "16:9", "face_refine": true,
		"auto_sfx": false, "auto_bgm": false, "shots": shots, "sync": true,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("建筑宫格合成失败: %d %s", rec.Code, rec.Body.String())
	}
	mu.Lock()
	got := append([]capturedH3GridCall(nil), h3Calls...)
	mu.Unlock()
	if len(got) != 5 {
		t.Fatalf("期望 5 次 H3 调用，实际 %d", len(got))
	}
	for i, call := range got {
		low := strings.ToLower(call.Prompt)
		if strings.Contains(low, "crisp facial details") || strings.Contains(low, "clear eyes") {
			t.Fatalf("第 %d 镜禁止再注入 crisp facial details / clear eyes 毒词: %s", i+1, call.Prompt)
		}
	}
	if !strings.Contains(got[0].Prompt, "East Asian female architect") || !strings.Contains(got[0].NegativePrompt, "sudden cut to front face close-up") {
		t.Fatalf("第 1 镜背影必须锁定东亚女建筑师外观并禁止切正面特写: prompt=%s neg=%s", got[0].Prompt, got[0].NegativePrompt)
	}
	if !strings.Contains(got[3].Prompt, "black-and-white monochrome pencil sketch") ||
		!strings.Contains(got[3].NegativePrompt, "portrait sketch") ||
		!strings.Contains(got[3].NegativePrompt, "drawn eyes") ||
		!strings.Contains(got[3].NegativePrompt, "colorized photograph") {
		t.Fatalf("第 4 镜黑白草图必须锁死黑白媒介并禁画人像素描/五官: prompt=%s neg=%s", got[3].Prompt, got[3].NegativePrompt)
	}
}

func TestGridComposeAllowsSafeFaceRefineOnFrontFaceShot(t *testing.T) {
	env := newV2TestEnv(t, "ws_grid_face_ok")
	defer env.closeFn()
	ctx := context.Background()

	var (
		mu   sync.Mutex
		last capturedH3GridCall
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/videos/sync" {
			_ = r.ParseMultipartForm(64 << 20)
			mu.Lock()
			last = capturedH3GridCall{Prompt: r.FormValue("prompt"), NegativePrompt: r.FormValue("negative_prompt")}
			mu.Unlock()
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("ftypisom-mock-mp4"))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	env.deps.SRVOR = srvor.NewClient(config.SRVORConfig{VideoURL: srv.URL})

	ast, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_f", "image", "grid_cell", "face.png", "image/png", "", "", makeTexturedRectPNG(t, 557, 314), nil)
	rec, _ := env.doJSON(t, http.MethodPost, "/api/v1/videos/grid-storyboard/compose", map[string]any{
		"title": "正脸人像精修", "aspect_ratio": "16:9", "face_refine": true,
		"auto_sfx": false, "auto_bgm": false, "sync": true,
		"shots": []map[string]any{{"index": 1, "asset_id": ast.ID, "prompt": "正面人脸特写，建筑师微笑看着镜头点头", "duration_sec": 4}},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("正脸精修合成失败: %d %s", rec.Code, rec.Body.String())
	}
	mu.Lock()
	got := last
	mu.Unlock()
	if !strings.Contains(got.Prompt, "preserve natural facial identity") || strings.Contains(strings.ToLower(got.Prompt), "clear eyes") {
		t.Fatalf("正面人脸镜头应使用安全五官保真词而非 clear eyes: %s", got.Prompt)
	}
}

func TestOutpaintUsesCleanSourceAndRejectsBlurredBandArtifact(t *testing.T) {
	resetVideoRefAspectCacheForTest()
	defer resetVideoRefAspectCacheForTest()

	env := newV2TestEnv(t, "ws_outpaint_artifact")
	defer env.closeFn()
	ctx := context.Background()

	badOutpaint := base64.StdEncoding.EncodeToString(makeBlurredBandArtifactPNG(t))
	var (
		mu                   sync.Mutex
		sentToEditW, sentToEditH int
		finalVideoRefW, finalVideoRefH int
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/images/edits":
			_ = r.ParseMultipartForm(32 << 20)
			if files := r.MultipartForm.File["image"]; len(files) > 0 {
				if f, err := files[0].Open(); err == nil {
					if cfg, _, dErr := image.DecodeConfig(f); dErr == nil {
						mu.Lock()
						sentToEditW, sentToEditH = cfg.Width, cfg.Height
						mu.Unlock()
					}
					_ = f.Close()
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"output_format": "png",
				"data":          []map[string]any{{"b64_json": badOutpaint}},
			})
		case "/v1/videos/sync":
			_ = r.ParseMultipartForm(64 << 20)
			if files := r.MultipartForm.File["input_reference"]; len(files) > 0 {
				if f, err := files[0].Open(); err == nil {
					if cfg, _, dErr := image.DecodeConfig(f); dErr == nil {
						mu.Lock()
						finalVideoRefW, finalVideoRefH = cfg.Width, cfg.Height
						mu.Unlock()
					}
					_ = f.Close()
				}
			}
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("ftypisom-mock-mp4"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	env.deps.SRVOR = srvor.NewClient(config.SRVORConfig{I2IURL: srv.URL, VideoURL: srv.URL})

	wideSaved, _ := saveAndRegisterAsset(
		ctx, env.deps, env.wsID, "usr_op", "image", "upload", "wide_src.png", "image/png", "", "video_frame",
		makeTexturedRectPNG(t, 480, 270), nil,
	)
	rec, _ := env.doJSON(t, http.MethodPost, "/api/v1/videos/generate", map[string]any{
		"task":                "fl2va",
		"prompt":              "镜头平稳推近建筑立面",
		"aspect_ratio":        "1:1",
		"reference_asset_ids": []string{wideSaved.ID},
		"reference_fit_mode":  "outpaint",
		"sync":                true,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("视频生成调用失败: %d %s", rec.Code, rec.Body.String())
	}
	mu.Lock()
	ew, eh, vw, vh := sentToEditW, sentToEditH, finalVideoRefW, finalVideoRefH
	mu.Unlock()
	if ew != 480 || eh != 270 {
		t.Fatalf("扩图送入 Qwen-Edit 必须是原图干净尺寸 480x270（禁传带模糊条带的 seedCanvas），实际 %dx%d", ew, eh)
	}
	if vw != 270 || vh != 270 {
		t.Fatalf("检出模糊边带硬线缺陷后应自动降级为主体居中裁剪 270x270，实际 %dx%d", vw, vh)
	}
}
