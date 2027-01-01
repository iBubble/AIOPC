package handlers_visual

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/ai-opc/opc-server/internal/srvor"
)

func makeDarkStudioProductPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if x >= w/4 && x < 3*w/4 && y >= h/4 && y < 3*h/4 {
				img.SetRGBA(x, y, color.RGBA{R: 210, G: 150, B: 45, A: 255})
			} else {
				img.SetRGBA(x, y, color.RGBA{R: 8, G: 8, B: 8, A: 255})
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("构造黑底商品图失败: %v", err)
	}
	return buf.Bytes()
}

func makeAlphaCutoutProductPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := h / 4; y < 3*h/4; y++ {
		for x := w / 5; x < 4*w/5; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 40, G: 120, B: 220, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("构造透明底商品图失败: %v", err)
	}
	return buf.Bytes()
}

func mockDualBGRMBGHandler(calls *atomic.Int32) func(bgColor string, origBytes []byte) ([]byte, int) {
	return func(bgColor string, origBytes []byte) ([]byte, int) {
		calls.Add(1)
		src, _, err := image.Decode(bytes.NewReader(origBytes))
		if err != nil {
			return nil, http.StatusBadRequest
		}
		bg := color.RGBA{R: 0, G: 0, B: 0, A: 255}
		if strings.EqualFold(strings.TrimSpace(bgColor), "#FFFFFF") {
			bg = color.RGBA{R: 255, G: 255, B: 255, A: 255}
		}
		b := src.Bounds()
		w, h := b.Dx(), b.Dy()
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				if x >= w/4 && x < 3*w/4 && y >= h/4 && y < 3*h/4 {
					c := color.NRGBAModel.Convert(src.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
					dst.SetRGBA(x, y, color.RGBA{R: c.R, G: c.G, B: c.B, A: 255})
				} else {
					dst.SetRGBA(x, y, bg)
				}
			}
		}
		var out bytes.Buffer
		_ = png.Encode(&out, dst)
		return out.Bytes(), http.StatusOK
	}
}

func decodePNGPixel(t *testing.T, pngBytes []byte, x, y int) (int, int, color.RGBA) {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatalf("解码 PNG 失败: %v", err)
	}
	b := img.Bounds()
	c := color.RGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.RGBA)
	return b.Dx(), b.Dy(), c
}

func TestProduct360Prep_RMBGAndFallbackAndAlpha(t *testing.T) {
	env := newV2TestEnv(t, "ws_p360_prep")
	defer env.closeFn()
	darkSrc := makeDarkStudioProductPNG(t, 320, 180)
	var rmbgCalls atomic.Int32
	env.onRMBG = mockDualBGRMBGHandler(&rmbgCalls)

	// 1. 黑底 16:9 走 RMBG 去背 -> 纯白 / 暖灰 / 黑金画布，且无黑框残留
	for _, tc := range []struct {
		lighting string
		want     color.RGBA
	}{
		{"studio_white", color.RGBA{255, 255, 255, 255}},
		{"warm_gray", color.RGBA{239, 236, 230, 255}},
		{"obsidian_luxury", color.RGBA{20, 22, 26, 255}},
	} {
		outPNG, err := prepareProduct360Canvas(context.Background(), env.deps, darkSrc, 512, tc.lighting)
		if err != nil {
			t.Fatalf("prepareProduct360Canvas(%s) 失败: %v", tc.lighting, err)
		}
		w, h, corner := decodePNGPixel(t, outPNG, 4, 4)
		_, _, center := decodePNGPixel(t, outPNG, 256, 256)
		_, _, marginPt := decodePNGPixel(t, outPNG, 35, 256)
		if w != 512 || h != 512 || corner != tc.want || marginPt != tc.want {
			t.Fatalf("%s 展台底色/安全边距异常: %dx%d corner=%v margin=%v want=%v", tc.lighting, w, h, corner, marginPt, tc.want)
		}
		if center.R < 150 || center.G < 100 {
			t.Fatalf("%s 中心前景主体丢失: center=%v", tc.lighting, center)
		}
	}

	// 2. RMBG 不可用时，黑底图自适应延展为黑底正方形（绝不白底贴黑矩形卡）
	env.onRMBG = func(_ string, _ []byte) ([]byte, int) { return nil, http.StatusServiceUnavailable }
	fbPNG, err := prepareProduct360Canvas(context.Background(), env.deps, darkSrc, 512, "studio_white")
	if err != nil {
		t.Fatalf("RMBG 降级失败: %v", err)
	}
	_, _, fbCorner := decodePNGPixel(t, fbPNG, 4, 4)
	if fbCorner.R > 25 || fbCorner.G > 25 || fbCorner.B > 25 {
		t.Fatalf("RMBG 降级黑底图四角应延展黑色，实际为 %v", fbCorner)
	}

	// 3. 自带有效透明通道 PNG 直接跳过 RMBG，紧致裁剪合成
	rmbgCalls.Store(0)
	env.onRMBG = mockDualBGRMBGHandler(&rmbgCalls)
	alphaSrc := makeAlphaCutoutProductPNG(t, 240, 160)
	alphaOut, err := prepareProduct360Canvas(context.Background(), env.deps, alphaSrc, 512, "studio_white")
	if err != nil {
		t.Fatalf("透明图处理失败: %v", err)
	}
	if rmbgCalls.Load() != 0 {
		t.Fatalf("自带 Alpha 图不应调用 RMBG，实际调用 %d 次", rmbgCalls.Load())
	}
	_, _, aCorner := decodePNGPixel(t, alphaOut, 4, 4)
	_, _, aCenter := decodePNGPixel(t, alphaOut, 256, 256)
	if aCorner != (color.RGBA{255, 255, 255, 255}) || aCenter.B < 180 {
		t.Fatalf("透明图合成异常: corner=%v center=%v", aCorner, aCenter)
	}

	// 4. ensureExactSquarePNG 对等尺寸图不加白框套娃
	fullGold := image.NewRGBA(image.Rect(0, 0, 512, 512))
	for y := 0; y < 512; y++ {
		for x := 0; x < 512; x++ {
			fullGold.SetRGBA(x, y, color.RGBA{20, 22, 26, 255})
		}
	}
	var fgBuf bytes.Buffer
	_ = png.Encode(&fgBuf, fullGold)
	normOut, err := ensureExactSquarePNG(context.Background(), env.deps, fgBuf.Bytes(), 512, color.RGBA{255, 255, 255, 255})
	if err != nil {
		t.Fatalf("ensureExactSquarePNG 失败: %v", err)
	}
	_, _, normCorner := decodePNGPixel(t, normOut, 2, 2)
	if normCorner != (color.RGBA{20, 22, 26, 255}) {
		t.Fatalf("背面图发生二次白框套娃: corner=%v", normCorner)
	}
}

func TestProduct360Fix_StepModesPromptAndBackConfirm(t *testing.T) {
	env := newV2TestEnv(t, "ws_p360_fix")
	defer env.closeFn()
	var rmbgCalls atomic.Int32
	env.onRMBG = mockDualBGRMBGHandler(&rmbgCalls)

	darkBytes := makeDarkStudioProductPNG(t, 320, 180)
	master, err := saveAndRegisterAsset(context.Background(), env.deps, env.wsID, "usr_v2",
		"image", "product_360", "car.png", "image/png", "", "", darkBytes, nil)
	if err != nil {
		t.Fatalf("写入测试商品图失败: %v", err)
	}

	// 1. 4/8/28 步常规单图直出均走 fl2va + 无 bullet-time + 带 NegativePrompt + 无多余背面图请求
	for _, tc := range []struct {
		steps       int
		lighting    string
		wantLoRA    string
		wantStep    int
		wantSampler string
	}{
		{4, "studio_white", "h3-turbo4-v12", 5, ""},
		{8, "studio_white", "", 16, "res_multistep"},
		{28, "obsidian_luxury", "", 28, "res_multistep"},
	} {
		env.mu.Lock()
		env.h3Calls = nil
		env.qEdCalls = 0
		env.mu.Unlock()

		rec, _ := env.doJSON(t, http.MethodPost, "/api/v1/product-360/generate", map[string]any{
			"asset_id": master.ID, "product_name": "金属跑车", "steps": tc.steps,
			"duration_sec": 6, "output_size": 512, "lighting": tc.lighting, "direction": "clockwise", "sync": true,
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("steps=%d 生成失败: %d %s", tc.steps, rec.Code, rec.Body.String())
		}
		env.mu.Lock()
		h3Calls := append([]v2H3Record(nil), env.h3Calls...)
		qCalls := env.qEdCalls
		env.mu.Unlock()
		if qCalls != 0 || len(h3Calls) != 1 {
			t.Fatalf("steps=%d 期望 qEdCalls=0 且 h3Calls=1，实际 qEd=%d h3=%d", tc.steps, qCalls, len(h3Calls))
		}
		call := h3Calls[0]
		if call.Task != "fl2va" || call.RefCount != 2 || call.Steps != tc.wantStep {
			t.Fatalf("steps=%d H3 参数异常: task=%s refs=%d steps=%d", tc.steps, call.Task, call.RefCount, call.Steps)
		}
		if tc.wantLoRA == "" && call.LoRA != "" {
			t.Fatalf("steps=%d 不应挂载 LoRA，实际: %s", tc.steps, call.LoRA)
		}
		if tc.wantLoRA != "" && !strings.Contains(call.LoRA, tc.wantLoRA) {
			t.Fatalf("steps=%d 期望 LoRA=%s，实际=%s", tc.steps, tc.wantLoRA, call.LoRA)
		}
		if tc.wantSampler != "" && firstNonEmptyStr(call.Extra, "sampler_mode") != tc.wantSampler {
			t.Fatalf("steps=%d 期望 sampler_mode=%s，实际=%v", tc.steps, tc.wantSampler, call.Extra["sampler_mode"])
		}
		lowP := strings.ToLower(call.Prompt)
		if strings.Contains(lowP, "bullet-time") || !strings.Contains(lowP, "vertical y-axis") || !strings.Contains(lowP, "zero camera roll") ||
			!strings.Contains(lowP, "unidirectional 360-degree") || !strings.Contains(lowP, "without ever reversing") {
			t.Fatalf("steps=%d Prompt 约束异常: %s", tc.steps, call.Prompt)
		}
		if !strings.Contains(call.NegativePrompt, "reversing rotation") || !strings.Contains(call.NegativePrompt, "pendulum oscillation") ||
			!strings.Contains(call.NegativePrompt, "2D planar image rotation") || !strings.Contains(call.NegativePrompt, "camera roll") {
			t.Fatalf("steps=%d NegativePrompt 缺失: %s", tc.steps, call.NegativePrompt)
		}
		if tc.lighting == "obsidian_luxury" {
			if strings.Contains(lowP, "cool-blue") || !strings.Contains(lowP, "obsidian") || !strings.Contains(lowP, "warm gold") {
				t.Fatalf("obsidian_luxury 光影描述错误: %s", call.Prompt)
			}
			_, _, c := decodePNGPixel(t, call.FirstRef, 4, 4)
			if c != (color.RGBA{20, 22, 26, 255}) {
				t.Fatalf("obsidian_luxury 输入首帧底色期望 #14161A，实际 %v", c)
			}
		}
	}

	// 2. require_back_confirm=true 校验 <sks> 提示词及确认后两段 fl2va 拼接
	env.mu.Lock()
	env.h3Calls = nil
	env.qEdCalls = 0
	env.qEditLogs = nil
	env.mu.Unlock()
	recPend, envPend := env.doJSON(t, http.MethodPost, "/api/v1/product-360/generate", map[string]any{
		"asset_id": master.ID, "product_name": "金属跑车", "steps": 8,
		"duration_sec": 6, "output_size": 512, "require_back_confirm": true, "sync": true,
	})
	if recPend.Code != http.StatusOK || envPend.Data.(map[string]any)["status"] != "pending_review" {
		t.Fatalf("require_back_confirm 失败: %d %s", recPend.Code, recPend.Body.String())
	}
	env.mu.Lock()
	qLogs := append([]map[string]any(nil), env.qEditLogs...)
	env.mu.Unlock()
	if len(qLogs) != 1 || !strings.Contains(qLogs[0]["prompt"].(string), "<sks> back view eye-level shot medium shot") {
		t.Fatalf("背面预测图缺少 <sks> 触发词: %+v", qLogs)
	}
	tID := envPend.Data.(map[string]any)["task_id"].(string)
	recConf, envConf := env.doJSON(t, http.MethodPost, "/api/v1/product-360/tasks/"+tID+"/back-view/confirm", map[string]any{"approved": true, "sync": true})
	if recConf.Code != http.StatusOK || envConf.Data.(map[string]any)["status"] != "completed" {
		t.Fatalf("背面确认完成失败: %d %s", recConf.Code, recConf.Body.String())
	}
	env.mu.Lock()
	twoSegCalls := append([]v2H3Record(nil), env.h3Calls...)
	env.mu.Unlock()
	if len(twoSegCalls) != 2 || twoSegCalls[0].Task != "fl2va" || twoSegCalls[1].Task != "fl2va" {
		t.Fatalf("背面确认后期望触发两段 fl2va 拼接，实际: %+v", twoSegCalls)
	}
	// 避免 unused import
	_ = srvor.FilePart{}
}
