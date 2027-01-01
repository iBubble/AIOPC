package handlers_visual

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/srvor"
)

const (
	videoRefFitAuto      = "auto"
	videoRefFitOutpaint  = "outpaint"
	videoRefFitSmartCrop = "smart_crop"
	videoRefFitNone      = "none"
)

type videoRefAdaptRecord struct {
	Index        int    `json:"index"`
	Strategy     string `json:"strategy"`
	OriginalSize string `json:"original_size"`
	AdaptedSize  string `json:"adapted_size"`
	TargetRatio  string `json:"target_ratio"`
}

type vlmSubjectFocusBox struct {
	X0     float64 `json:"x0"`
	Y0     float64 `json:"y0"`
	X1     float64 `json:"x1"`
	Y1     float64 `json:"y1"`
	FocusX float64 `json:"focus_x"`
	FocusY float64 `json:"focus_y"`
}

var (
	videoRefAdaptCache = struct {
		sync.RWMutex
		items map[string][]byte
	}{items: map[string][]byte{}}
	videoRefVLMFocusCache = struct {
		sync.RWMutex
		items map[string]vlmSubjectFocusBox
	}{items: map[string]vlmSubjectFocusBox{}}
)

func resetVideoRefAspectCacheForTest() {
	videoRefAdaptCache.Lock()
	videoRefAdaptCache.items = map[string][]byte{}
	videoRefAdaptCache.Unlock()
	videoRefVLMFocusCache.Lock()
	videoRefVLMFocusCache.items = map[string]vlmSubjectFocusBox{}
	videoRefVLMFocusCache.Unlock()
}

func normalizeVideoRefFitMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "auto", "smart":
		return videoRefFitAuto
	case "outpaint", "expand", "pad", "ai_outpaint":
		return videoRefFitOutpaint
	case "smart_crop", "crop", "vlm_crop":
		return videoRefFitSmartCrop
	case "none", "off", "keep", "original":
		return videoRefFitNone
	default:
		return videoRefFitAuto
	}
}

func alignDim32(v float64, minVal, maxVal int) int {
	n := int(math.Round(v/32.0)) * 32
	if n < minVal {
		return minVal
	}
	if maxVal > 0 && n > maxVal {
		return (maxVal / 32) * 32
	}
	return n
}

func resolveVideoTargetAspect(aspectRatio string, width, height, shortEdge int) (int, int, float64, string, bool) {
	if width > 0 && height > 0 {
		ratio := float64(width) / float64(height)
		if ratio < 0.25 || ratio > 4.0 {
			return 0, 0, 0, "", false
		}
		w, h := float64(width), float64(height)
		if area := w * h; area > 1344*768 {
			sc := math.Sqrt((1344.0 * 768.0) / area)
			w *= sc
			h *= sc
		}
		tw, th := alignDim32(w, 512, 1536), alignDim32(h, 512, 1536)
		return tw, th, ratio, fmt.Sprintf("%dx%d", tw, th), true
	}
	r := strings.ToLower(strings.TrimSpace(aspectRatio))
	if r == "adaptive" {
		return 0, 0, 0, "", false
	}
	if r == "" {
		r = "16:9"
	}
	switch r {
	case "16:9":
		return 1344, 768, 16.0 / 9.0, "16:9", true
	case "9:16":
		return 768, 1344, 9.0 / 16.0, "9:16", true
	case "1:1":
		return 1024, 1024, 1.0, "1:1", true
	case "4:3":
		return 1152, 896, 4.0 / 3.0, "4:3", true
	case "3:4":
		return 896, 1152, 3.0 / 4.0, "3:4", true
	case "21:9":
		return 1536, 640, 21.0 / 9.0, "21:9", true
	}
	parts := strings.Split(r, ":")
	if len(parts) != 2 {
		return 0, 0, 0, "", false
	}
	a, err1 := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	b, err2 := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if err1 != nil || err2 != nil || a <= 0 || b <= 0 {
		return 0, 0, 0, "", false
	}
	ratio := a / b
	if ratio < 0.25 || ratio > 4.0 {
		return 0, 0, 0, "", false
	}
	baseShort := 768.0
	if shortEdge >= 512 && shortEdge <= 1080 {
		baseShort = float64(shortEdge)
	}
	var w, h float64
	if ratio >= 1.0 {
		h = baseShort
		w = h * ratio
	} else {
		w = baseShort
		h = w / ratio
	}
	if area := w * h; area > 1344*768 {
		sc := math.Sqrt((1344.0 * 768.0) / area)
		w *= sc
		h *= sc
	}
	tw, th := alignDim32(w, 512, 1536), alignDim32(h, 512, 1536)
	return tw, th, ratio, r, true
}

func chooseRefAspectStrategy(mode string, srcW, srcH int, dstRatio float64) (string, float64) {
	if srcW <= 0 || srcH <= 0 || dstRatio <= 0 {
		return "unchanged", 1.0
	}
	srcRatio := float64(srcW) / float64(srcH)
	diff := srcRatio / dstRatio
	if diff < 1.0 {
		diff = 1.0 / diff
	}
	if mode == videoRefFitNone || diff <= 1.06 {
		return "unchanged", diff
	}
	if mode == videoRefFitOutpaint {
		return videoRefFitOutpaint, diff
	}
	if mode == videoRefFitSmartCrop {
		return videoRefFitSmartCrop, diff
	}
	if diff > 1.38 {
		return videoRefFitOutpaint, diff
	}
	return videoRefFitSmartCrop, diff
}

func resizeImageToRGBA(src image.Image, dstW, dstH int) *image.RGBA {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	srcRGBA := image.NewRGBA(image.Rect(0, 0, sw, sh))
	for y := 0; y < sh; y++ {
		for x := 0; x < sw; x++ {
			r, g, b, a := src.At(sb.Min.X+x, sb.Min.Y+y).RGBA()
			off := y*srcRGBA.Stride + x*4
			if a < 65535 {
				// 全透明与半透明像素统一合成到浅白底，彻底避免 a==0 落入黑底
				alpha := float64(a) / 65535.0
				rr := uint8(min(255, int(float64(r>>8)+255.0*(1.0-alpha))))
				gg := uint8(min(255, int(float64(g>>8)+255.0*(1.0-alpha))))
				bb := uint8(min(255, int(float64(b>>8)+255.0*(1.0-alpha))))
				srcRGBA.Pix[off], srcRGBA.Pix[off+1], srcRGBA.Pix[off+2], srcRGBA.Pix[off+3] = rr, gg, bb, 255
			} else {
				srcRGBA.Pix[off], srcRGBA.Pix[off+1], srcRGBA.Pix[off+2], srcRGBA.Pix[off+3] = uint8(r>>8), uint8(g>>8), uint8(b>>8), 255
			}
		}
	}
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	sxScale, syScale := float64(sw)/float64(dstW), float64(sh)/float64(dstH)
	for y := 0; y < dstH; y++ {
		fy := (float64(y)+0.5)*syScale - 0.5
		y0 := max(0, min(sh-1, int(math.Floor(fy))))
		y1 := max(0, min(sh-1, y0+1))
		wy := fy - float64(y0)
		if wy < 0 {
			wy = 0
		}
		for x := 0; x < dstW; x++ {
			fx := (float64(x)+0.5)*sxScale - 0.5
			x0 := max(0, min(sw-1, int(math.Floor(fx))))
			x1 := max(0, min(sw-1, x0+1))
			wx := fx - float64(x0)
			if wx < 0 {
				wx = 0
			}
			o00 := y0*srcRGBA.Stride + x0*4
			o10 := y0*srcRGBA.Stride + x1*4
			o01 := y1*srcRGBA.Stride + x0*4
			o11 := y1*srcRGBA.Stride + x1*4
			do := y*dst.Stride + x*4
			for c := 0; c < 3; c++ {
				top := float64(srcRGBA.Pix[o00+c])*(1-wx) + float64(srcRGBA.Pix[o10+c])*wx
				bot := float64(srcRGBA.Pix[o01+c])*(1-wx) + float64(srcRGBA.Pix[o11+c])*wx
				dst.Pix[do+c] = uint8(math.Round(top*(1-wy) + bot*wy))
			}
			dst.Pix[do+3] = 255
		}
	}
	return dst
}

func detectBandLumaStats(img image.Image, x0, y0, x1, y1, stepX, stepY int) (mean, stddev, highFreqGrad float64) {
	if x1 <= x0+2 || y1 <= y0+2 {
		return 0, 0, 0
	}
	lumaAt := func(x, y int) float64 {
		r, g, b, _ := img.At(x, y).RGBA()
		return (0.299*float64(r>>8) + 0.587*float64(g>>8) + 0.114*float64(b>>8))
	}
	var sum, sumSq, gradSum float64
	var cnt, gradCnt int
	for y := y0; y < y1; y += max(1, stepY) {
		for x := x0; x < x1; x += max(1, stepX) {
			v := lumaAt(x, y)
			sum += v
			sumSq += v * v
			cnt++
			if x > x0 && y > y0 {
				gx := math.Abs(v - lumaAt(x-1, y))
				gy := math.Abs(v - lumaAt(x, y-1))
				gradSum += (gx + gy) * 0.5
				gradCnt++
			}
		}
	}
	if cnt == 0 {
		return 0, 0, 0
	}
	mean = sum / float64(cnt)
	variance := max(0.0, sumSq/float64(cnt)-mean*mean)
	if gradCnt > 0 {
		highFreqGrad = gradSum / float64(gradCnt)
	}
	return mean, math.Sqrt(variance), highFreqGrad
}

// detectOutpaintBorderArtifact 检测扩图输出是否残留纯色信箱边或“中心清晰+接缝阶跃+外带糊状”拼贴缺陷。
func detectOutpaintBorderArtifact(img image.Image, srcRatio, dstRatio float64) (bool, string) {
	if img == nil || srcRatio <= 0 || dstRatio <= 0 {
		return false, ""
	}
	sb := img.Bounds()
	w, h := sb.Dx(), sb.Dy()
	if w < 128 || h < 128 {
		return false, ""
	}
	lumaAt := func(x, y int) float64 {
		r, g, b, _ := img.At(sb.Min.X+x, sb.Min.Y+y).RGBA()
		return 0.299*float64(r>>8) + 0.587*float64(g>>8) + 0.114*float64(b>>8)
	}
	sx, sy := max(1, w/64), max(1, h/64)
	if srcRatio > dstRatio*1.06 {
		band := int(math.Round((float64(h) - float64(h)*(dstRatio/srcRatio)) / 2.0))
		if band < 12 || band*2 >= h-24 {
			return false, ""
		}
		topM, topStd, topG := detectBandLumaStats(img, sb.Min.X, sb.Min.Y+1, sb.Max.X, sb.Min.Y+band-2, sx, 1)
		botM, botStd, botG := detectBandLumaStats(img, sb.Min.X, sb.Max.Y-band+2, sb.Max.X, sb.Max.Y-1, sx, 1)
		cenM, _, cenG := detectBandLumaStats(img, sb.Min.X, sb.Min.Y+band+6, sb.Max.X, sb.Max.Y-band-6, sx, max(1, (h-2*band)/40))
		if (topStd < 2.5 && math.Abs(topM-cenM) > 25) || (botStd < 2.5 && math.Abs(botM-cenM) > 25) {
			return true, "solid_letterbox_band"
		}
		maxJump := 0.0
		for _, seam := range []int{band, h - band} {
			for dy := -3; dy <= 3; dy++ {
				yy := seam + dy
				if yy <= 1 || yy >= h-1 {
					continue
				}
				var jSum float64
				var jCnt int
				for x := 0; x < w; x += sx {
					jSum += math.Abs(lumaAt(x, yy) - lumaAt(x, yy-1))
					jCnt++
				}
				if jCnt > 0 && jSum/float64(jCnt) > maxJump {
					maxJump = jSum / float64(jCnt)
				}
			}
		}
		outerG := (topG + botG) * 0.5
		if cenG >= 6.0 && maxJump >= max(16.0, outerG*3.0) && outerG <= cenG*0.48 {
			return true, "blurred_seam_band"
		}
	} else if dstRatio > srcRatio*1.06 {
		band := int(math.Round((float64(w) - float64(w)*(srcRatio/dstRatio)) / 2.0))
		if band < 12 || band*2 >= w-24 {
			return false, ""
		}
		leftM, leftStd, leftG := detectBandLumaStats(img, sb.Min.X+1, sb.Min.Y, sb.Min.X+band-2, sb.Max.Y, 1, sy)
		rightM, rightStd, rightG := detectBandLumaStats(img, sb.Max.X-band+2, sb.Min.Y, sb.Max.X-1, sb.Max.Y, 1, sy)
		cenM, _, cenG := detectBandLumaStats(img, sb.Min.X+band+6, sb.Min.Y, sb.Max.X-band-6, sb.Max.Y, max(1, (w-2*band)/40), sy)
		if (leftStd < 2.5 && math.Abs(leftM-cenM) > 25) || (rightStd < 2.5 && math.Abs(rightM-cenM) > 25) {
			return true, "solid_letterbox_band"
		}
		maxJump := 0.0
		for _, seam := range []int{band, w - band} {
			for dx := -3; dx <= 3; dx++ {
				xx := seam + dx
				if xx <= 1 || xx >= w-1 {
					continue
				}
				var jSum float64
				var jCnt int
				for y := 0; y < h; y += sy {
					jSum += math.Abs(lumaAt(xx, y) - lumaAt(xx-1, y))
					jCnt++
				}
				if jCnt > 0 && jSum/float64(jCnt) > maxJump {
					maxJump = jSum / float64(jCnt)
				}
			}
		}
		outerG := (leftG + rightG) * 0.5
		if cenG >= 6.0 && maxJump >= max(16.0, outerG*3.0) && outerG <= cenG*0.48 {
			return true, "blurred_seam_band"
		}
	}
	return false, ""
}

func outpaintImageToTargetAspect(ctx context.Context, d *common.Deps, srcImg image.Image, srcBytes []byte, outW, outH int, targetLabel string) ([]byte, int, int, error) {
	if d == nil || d.SRVOR == nil {
		return nil, 0, 0, errors.New("SRVOR 未初始化，无法执行 AI 智能扩图")
	}
	cacheKey := sha256HexShort(srcBytes) + ":outpaint:v2:" + fmt.Sprintf("%dx%d", outW, outH)
	videoRefAdaptCache.RLock()
	if cached, ok := videoRefAdaptCache.items[cacheKey]; ok && len(cached) > 0 {
		videoRefAdaptCache.RUnlock()
		if w, h, err := decodeImageDimensionsBytes(cached); err == nil {
			return append([]byte(nil), cached...), w, h, nil
		}
		return append([]byte(nil), cached...), outW, outH, nil
	}
	videoRefAdaptCache.RUnlock()

	sb := srcImg.Bounds()
	srcW, srcH := sb.Dx(), sb.Dy()
	if srcW <= 0 || srcH <= 0 || outW <= 0 || outH <= 0 {
		return nil, 0, 0, errors.New("参考图尺寸无效")
	}
	cleanSrcBytes := srcBytes
	ct := http.DetectContentType(cleanSrcBytes)
	if ct != "image/png" && ct != "image/jpeg" && ct != "image/webp" {
		var buf bytes.Buffer
		if err := png.Encode(&buf, resizeImageToRGBA(srcImg, srcW, srcH)); err == nil {
			cleanSrcBytes = buf.Bytes()
		}
	}
	srcRatio := float64(srcW) / float64(srcH)
	dstRatio := float64(outW) / float64(outH)
	dirDesc := "左右两侧横向"
	if srcRatio > dstRatio {
		dirDesc = "上下两侧纵向"
	}
	prompt := fmt.Sprintf("【无缝画幅扩图】以原图完整构图为核心，沿%s方向自然向外延展补全为完整满画幅的 %s 画面，无缝延续原有环境背景、光线、色彩与透视；严格保持原图媒介画风（黑白铅笔草图保持黑白铅笔线条，写实照片保持写实照片，严禁擅自上色或改变画风）及原有主体人物外貌、服装与物体比例完全不变，严禁拉伸压扁，严禁生成任何模糊边带、镜像虚化框、黑边、白边、画中画边框或拼接分界线。", dirDesc, targetLabel)
	neg := "模糊边带，镜像虚化边框，上下模糊条，左右模糊条，黑边，白边，信箱遮幅，拼贴分界线，硬边横线，相框，画中画，画面拉伸，人物压扁变形，擅自改变画风，重复分身"
	opSteps := 24
	resp, err := d.SRVOR.EditQwenImage(ctx, srvor.QwenEditRequest{
		Prompt:            prompt,
		Images:            []srvor.FilePart{{Filename: "ref_expand_clean.png", Data: cleanSrcBytes}},
		Size:              fmt.Sprintf("%dx%d", outW, outH),
		N:                 1,
		NumInferenceSteps: &opSteps,
		NegativePrompt:    neg,
	})
	if err != nil {
		return nil, 0, 0, err
	}
	outBytes, err := extractFirstImageBytes(ctx, resp)
	if err != nil || len(outBytes) == 0 {
		return nil, 0, 0, errors.New("AI 扩图未返回有效图像")
	}
	outImg, oErr := decodeProductImage(ctx, d, outBytes, max(outW, outH))
	if oErr == nil && outImg != nil {
		if bad, reason := detectOutpaintBorderArtifact(outImg, srcRatio, dstRatio); bad {
			return nil, 0, 0, fmt.Errorf("AI 扩图检出异常边带(%s)，自动降级主体感知裁剪", reason)
		}
	}
	aw, ah, dimErr := decodeImageDimensionsBytes(outBytes)
	if dimErr == nil && aw > 0 && ah > 0 {
		gotRatio := float64(aw) / float64(ah)
		diff := gotRatio / dstRatio
		if diff < 1.0 {
			diff = 1.0 / diff
		}
		if diff > 1.06 && oErr == nil && outImg != nil {
			if cropped, cw, ch, cErr := cropImageWithFocus(outImg, dstRatio, 0.5, 0.38, -1, 1536); cErr == nil && len(cropped) > 0 {
				outBytes, aw, ah = cropped, cw, ch
			}
		}
	} else {
		aw, ah = outW, outH
	}
	videoRefAdaptCache.Lock()
	if len(videoRefAdaptCache.items) >= 32 {
		videoRefAdaptCache.items = map[string][]byte{}
	}
	videoRefAdaptCache.items[cacheKey] = append([]byte(nil), outBytes...)
	videoRefAdaptCache.Unlock()
	return outBytes, aw, ah, nil
}

func detectSubjectFocusWithVLM(ctx context.Context, d *common.Deps, imgBytes []byte) (vlmSubjectFocusBox, bool) {
	if d == nil || d.SRVOR == nil || len(imgBytes) == 0 {
		return vlmSubjectFocusBox{}, false
	}
	key := sha256HexShort(imgBytes)
	videoRefVLMFocusCache.RLock()
	if hit, ok := videoRefVLMFocusCache.items[key]; ok {
		videoRefVLMFocusCache.RUnlock()
		return hit, true
	}
	videoRefVLMFocusCache.RUnlock()

	_, dataURL, encErr := EncodeImageForVLM(imgBytes, 512, 85)
	if encErr != nil || dataURL == "" {
		ct := http.DetectContentType(imgBytes)
		if ct != "image/png" && ct != "image/jpeg" && ct != "image/webp" {
			ct = "image/png"
		}
		dataURL = "data:" + ct + ";base64," + base64.StdEncoding.EncodeToString(imgBytes)
	}
	sys := "你是摄影构图与主体定位分析师。请定位图中最核心主体（若为人物，重点标出头部/肩部及以上区域，确保裁剪不切头）在 [0,1] 归一化坐标系下的包围盒与视觉焦点。" +
		"仅输出单行合法 JSON：{\"x0\":0.2,\"y0\":0.1,\"x1\":0.8,\"y1\":0.9,\"focus_x\":0.5,\"focus_y\":0.3}。"
	temp := 0.1
	vlmCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	resp, err := d.SRVOR.ChatCompletions(vlmCtx, srvor.ChatRequest{
		Messages: []srvor.ChatMessage{
			{Role: "system", Content: sys},
			{Role: "user", Content: buildGridPlanUserContent("请返回图中核心主体（优先保障人物头面部完整）的归一化坐标框与焦点。", []string{dataURL})},
		},
		Temperature:     &temp,
		MaxTokens:       160,
		DisableThinking: true,
	}, false)
	cancel()
	if err != nil {
		return vlmSubjectFocusBox{}, false
	}
	var box vlmSubjectFocusBox
	if json.Unmarshal([]byte(extractJSONObject(extractChatReplyText(resp))), &box) != nil {
		return vlmSubjectFocusBox{}, false
	}
	if box.FocusX <= 0 && box.FocusY <= 0 && box.X1 <= box.X0 {
		return vlmSubjectFocusBox{}, false
	}
	clamp01 := func(v float64) float64 { return max(0.0, min(1.0, v)) }
	box.X0, box.Y0, box.X1, box.Y1 = clamp01(box.X0), clamp01(box.Y0), clamp01(box.X1), clamp01(box.Y1)
	if box.FocusX <= 0 {
		box.FocusX = (box.X0 + box.X1) / 2.0
	}
	if box.FocusY <= 0 {
		box.FocusY = box.Y0 + (box.Y1-box.Y0)*0.28
	}
	box.FocusX, box.FocusY = clamp01(box.FocusX), clamp01(box.FocusY)

	videoRefVLMFocusCache.Lock()
	if len(videoRefVLMFocusCache.items) >= 64 {
		videoRefVLMFocusCache.items = map[string]vlmSubjectFocusBox{}
	}
	videoRefVLMFocusCache.items[key] = box
	videoRefVLMFocusCache.Unlock()
	return box, true
}

func cropImageWithFocus(src image.Image, dstRatio, focusX, focusY, topY float64, maxLong int) ([]byte, int, int, error) {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	if sw <= 0 || sh <= 0 || dstRatio <= 0 {
		return nil, 0, 0, errors.New("裁剪源图尺寸无效")
	}
	srcRatio := float64(sw) / float64(sh)
	var cropW, cropH int
	if srcRatio > dstRatio {
		cropH = sh
		cropW = max(1, min(sw, int(math.Round(float64(sh)*dstRatio))))
	} else {
		cropW = sw
		cropH = max(1, min(sh, int(math.Round(float64(sw)/dstRatio))))
	}
	ox := int(math.Round(focusX*float64(sw) - float64(cropW)/2.0))
	oy := int(math.Round(focusY*float64(sh) - float64(cropH)/2.0))
	if topY >= 0 && cropH < sh {
		// 优先保障主体顶部（如人像头顶）保留约 6% 呼吸空间
		safeTop := int(math.Round(max(0.0, topY-0.06) * float64(sh)))
		if oy > safeTop {
			oy = safeTop
		}
	}
	ox = max(0, min(sw-cropW, ox))
	oy = max(0, min(sh-cropH, oy))

	cropped := image.NewRGBA(image.Rect(0, 0, cropW, cropH))
	for y := 0; y < cropH; y++ {
		for x := 0; x < cropW; x++ {
			r, g, b, a := src.At(sb.Min.X+ox+x, sb.Min.Y+oy+y).RGBA()
			off := y*cropped.Stride + x*4
			if a < 65535 {
				// 全透明与半透明像素统一合成到浅白底，防止裁剪输出产生纯黑背景
				alpha := float64(a) / 65535.0
				cropped.Pix[off] = uint8(min(255, int(float64(r>>8)+255.0*(1.0-alpha))))
				cropped.Pix[off+1] = uint8(min(255, int(float64(g>>8)+255.0*(1.0-alpha))))
				cropped.Pix[off+2] = uint8(min(255, int(float64(b>>8)+255.0*(1.0-alpha))))
			} else {
				cropped.Pix[off], cropped.Pix[off+1], cropped.Pix[off+2] = uint8(r>>8), uint8(g>>8), uint8(b>>8)
			}
			cropped.Pix[off+3] = 255
		}
	}
	outW, outH := cropW, cropH
	if maxLong > 0 && max(outW, outH) > maxLong {
		sc := float64(maxLong) / float64(max(outW, outH))
		outW = alignDim32(float64(outW)*sc, 256, maxLong)
		outH = alignDim32(float64(outH)*sc, 256, maxLong)
		cropped = resizeImageToRGBA(cropped, outW, outH)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, cropped); err != nil {
		return nil, 0, 0, err
	}
	return buf.Bytes(), outW, outH, nil
}

func smartCropImageToTargetAspect(ctx context.Context, d *common.Deps, srcImg image.Image, srcBytes []byte, dstRatio float64) ([]byte, int, int, bool, error) {
	focusX, focusY, topY := 0.50, 0.28, -1.0
	usedVLM := false
	if box, ok := detectSubjectFocusWithVLM(ctx, d, srcBytes); ok {
		focusX, focusY, topY, usedVLM = box.FocusX, box.FocusY, box.Y0, true
	}
	b, w, h, err := cropImageWithFocus(srcImg, dstRatio, focusX, focusY, topY, 1536)
	return b, w, h, usedVLM, err
}

func adaptVideoReferenceImages(
	ctx context.Context, d *common.Deps, h3Task, fitMode, aspectRatio string, width, height, shortEdge int,
	parts []srvor.FilePart, skipIndex map[int]bool, onProgress func(msg string),
) ([]srvor.FilePart, []videoRefAdaptRecord) {
	mode := normalizeVideoRefFitMode(fitMode)
	if h3Task == "t2va" || len(parts) == 0 || mode == videoRefFitNone {
		return parts, nil
	}
	outW, outH, dstRatio, ratioLabel, ok := resolveVideoTargetAspect(aspectRatio, width, height, shortEdge)
	if !ok {
		return parts, nil
	}
	adapted := make([]srvor.FilePart, len(parts))
	copy(adapted, parts)
	var records []videoRefAdaptRecord

	for i, part := range parts {
		if len(part.Data) == 0 || (skipIndex != nil && skipIndex[i]) {
			continue
		}
		srcImg, decErr := decodeProductImage(ctx, d, part.Data, max(outW, outH))
		if decErr != nil {
			continue
		}
		sb := srcImg.Bounds()
		sw, sh := sb.Dx(), sb.Dy()
		if sw < 64 || sh < 64 {
			continue
		}
		strategy, diff := chooseRefAspectStrategy(mode, sw, sh, dstRatio)
		if h3Task == "ref2va" && mode == videoRefFitAuto && len(parts) > 1 && diff <= 1.60 {
			// 多主体图参考仅在明显跨方向(>1.60)或用户显式指定时改图，避免误裁多角色细节
			continue
		}
		if strategy == "unchanged" {
			records = append(records, videoRefAdaptRecord{
				Index: i + 1, Strategy: "unchanged",
				OriginalSize: fmt.Sprintf("%dx%d", sw, sh), AdaptedSize: fmt.Sprintf("%dx%d", sw, sh), TargetRatio: ratioLabel,
			})
			continue
		}

		var newBytes []byte
		var aw, ah int
		usedStrategy := strategy
		if strategy == videoRefFitOutpaint {
			if onProgress != nil {
				onProgress(fmt.Sprintf("检测到第 %d 张参考图与 %s 比例差异较大，正在 AI 智能扩图补全背景...", i+1, ratioLabel))
			}
			b, w, h, opErr := outpaintImageToTargetAspect(ctx, d, srcImg, part.Data, outW, outH, ratioLabel)
			if opErr == nil && len(b) > 0 {
				newBytes, aw, ah = b, w, h
			} else {
				usedStrategy = "smart_crop_fallback"
			}
		}
		if len(newBytes) == 0 {
			if onProgress != nil {
				onProgress(fmt.Sprintf("正在按 %s 对第 %d 张参考图执行主体感知智能裁剪...", ratioLabel, i+1))
			}
			b, w, h, _, cErr := smartCropImageToTargetAspect(ctx, d, srcImg, part.Data, dstRatio)
			if cErr != nil || len(b) == 0 {
				continue
			}
			newBytes, aw, ah = b, w, h
		}
		fname := strings.TrimSuffix(part.Filename, ".jpg")
		fname = strings.TrimSuffix(fname, ".jpeg")
		fname = strings.TrimSuffix(fname, ".webp")
		if fname == "" {
			fname = fmt.Sprintf("ref_%d", i+1)
		}
		if !strings.HasSuffix(strings.ToLower(fname), ".png") {
			fname += ".png"
		}
		adapted[i] = srvor.FilePart{Filename: fname, Data: newBytes}
		records = append(records, videoRefAdaptRecord{
			Index: i + 1, Strategy: usedStrategy,
			OriginalSize: fmt.Sprintf("%dx%d", sw, sh), AdaptedSize: fmt.Sprintf("%dx%d", aw, ah), TargetRatio: ratioLabel,
		})
	}
	return adapted, records
}
