package handlers_visual

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
)

// orbitLightingProfile 描述 360° 展台光影预设对应的真实画布底色与英文光影提示词。
type orbitLightingProfile struct {
	Key     string
	BgColor color.RGBA
	Prompt  string
}

func resolveOrbitLightingProfile(lighting string) orbitLightingProfile {
	switch normalizeOrbitLightingKey(lighting) {
	case "warm_gray":
		return orbitLightingProfile{
			Key:     "warm_gray",
			BgColor: color.RGBA{R: 239, G: 236, B: 230, A: 255},
			Prompt:  "warm gray seamless studio gradient backdrop with soft metallic and glass highlights and natural contact shadow",
		}
	case "obsidian_luxury":
		return orbitLightingProfile{
			Key:     "obsidian_luxury",
			BgColor: color.RGBA{R: 20, G: 22, B: 26, A: 255},
			Prompt:  "deep matte obsidian dark charcoal seamless studio backdrop with warm gold rim lighting and crisp specular edges",
		}
	case "cool_tech":
		return orbitLightingProfile{
			Key:     "cool_tech",
			BgColor: color.RGBA{R: 232, G: 237, B: 243, A: 255},
			Prompt:  "clean cool-silver seamless studio backdrop with crisp high-tech key and rim lighting",
		}
	case "soft_daylight":
		return orbitLightingProfile{
			Key:     "soft_daylight",
			BgColor: color.RGBA{R: 244, G: 245, B: 247, A: 255},
			Prompt:  "soft natural window daylight on clean seamless off-white studio surface with gentle contact shadow",
		}
	default:
		return orbitLightingProfile{
			Key:     "studio_white",
			BgColor: color.RGBA{R: 255, G: 255, B: 255, A: 255},
			Prompt:  "pure seamless commercial studio white backdrop with even softbox lighting and subtle ground contact shadow",
		}
	}
}

func normalizeOrbitLightingKey(lighting string) string {
	switch lightingTrimLower(lighting) {
	case "warm_gray", "warm_luxury", "warm", "luxury", "暖光奢华", "高级暖灰渐变":
		return "warm_gray"
	case "obsidian_luxury", "黑金轮廓光":
		return "obsidian_luxury"
	case "cool_tech", "cool", "tech", "科技冷光":
		return "cool_tech"
	case "soft_daylight", "natural_daylight", "natural", "daylight", "自然柔光", "自然柔窗漫射":
		return "soft_daylight"
	default:
		return "studio_white"
	}
}

func lightingTrimLower(s string) string {
	var b bytes.Buffer
	for _, r := range s {
		if r >= 'A' && r <= 'Z' {
			b.WriteRune(r + ('a' - 'A'))
		} else if r != ' ' && r != '\t' && r != '\n' && r != '\r' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// prepareProduct360Canvas 执行「透明通道保留 / RMBG-1.4 双底差分抠图 / 自适应延展降级」+ 紧致安全区构图。
func prepareProduct360Canvas(
	ctx context.Context,
	d *common.Deps,
	srcBytes []byte,
	targetSize int,
	lighting string,
) ([]byte, error) {
	src, err := decodeProductImage(ctx, d, srcBytes, targetSize)
	if err != nil {
		return nil, err
	}
	prof := resolveOrbitLightingProfile(lighting)
	if nrgba, ok := extractEffectiveAlphaNRGBA(src); ok {
		return renderCutoutToSquareCanvas(nrgba, targetSize, prof.BgColor)
	}
	if d != nil && d.SRVOR != nil {
		if cutout, ok := removeProductBackgroundDualBG(ctx, d, src); ok {
			return renderCutoutToSquareCanvas(cutout, targetSize, prof.BgColor)
		}
	}
	return renderAdaptivePadSquarePNG(src, targetSize, prof.BgColor)
}

func extractEffectiveAlphaNRGBA(src image.Image) (*image.NRGBA, bool) {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil, false
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	total := w * h
	transparentCount, fgCount := 0, 0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.NRGBAModel.Convert(src.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			if c.A < 240 {
				transparentCount++
			}
			if c.A > 24 {
				fgCount++
			}
			out.SetNRGBA(x, y, c)
		}
	}
	transRatio := float64(transparentCount) / float64(total)
	fgRatio := float64(fgCount) / float64(total)
	if transRatio >= 0.02 && fgRatio >= 0.02 && fgRatio <= 0.98 {
		return out, true
	}
	return nil, false
}

func removeProductBackgroundDualBG(ctx context.Context, d *common.Deps, src image.Image) (*image.NRGBA, bool) {
	pngBytes, err := encodeSourceForRMBG(src, 1536)
	if err != nil || len(pngBytes) == 0 {
		return nil, false
	}
	rmbgCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()

	type rmbgRes struct {
		res *srvor.BinaryOrJSONResult
		err error
	}
	chBlack := make(chan rmbgRes, 1)
	chWhite := make(chan rmbgRes, 1)
	// 并发调用黑/白双底 RMBG 推理，显著缩短去背等待耗时并保留双底差分 RGBA 精度
	go func() {
		res, e := d.SRVOR.RemoveBackground(rmbgCtx, srvor.FilePart{Filename: "product.png", Data: pngBytes}, "#000000")
		chBlack <- rmbgRes{res: res, err: e}
	}()
	go func() {
		res, e := d.SRVOR.RemoveBackground(rmbgCtx, srvor.FilePart{Filename: "product.png", Data: pngBytes}, "#FFFFFF")
		chWhite <- rmbgRes{res: res, err: e}
	}()

	rb := <-chBlack
	if rb.err != nil || rb.res == nil || !rb.res.IsBinary || len(rb.res.BinaryData) == 0 {
		cancel()
		return nil, false
	}
	rw := <-chWhite
	if rw.err != nil || rw.res == nil || !rw.res.IsBinary || len(rw.res.BinaryData) == 0 {
		return nil, false
	}
	imgBlack, _, err1 := image.Decode(bytes.NewReader(rb.res.BinaryData))
	imgWhite, _, err2 := image.Decode(bytes.NewReader(rw.res.BinaryData))
	if err1 != nil || err2 != nil {
		return nil, false
	}
	return extractRMBGCutoutNRGBA(imgBlack, imgWhite)
}

// ensurePreparedProduct360Front 在异步执行阶段复用或生成并持久化预处理后的正面展台图（prepared_front_asset_id），消除重复同步 RMBG 阻塞。
func ensurePreparedProduct360Front(
	ctx context.Context, d *common.Deps, wsID, userID, taskID, origAssetID string,
	outputSize int, lighting string,
) ([]byte, string, error) {
	normLight := normalizeOrbitLightingKey(lighting)
	if info, err := loadProduct360TaskInfo(ctx, d, wsID, taskID); err == nil && info != nil {
		prepID := firstNonEmptyStr(info.Params, "prepared_front_asset_id")
		prepLight := firstNonEmptyStr(info.Params, "prepared_front_lighting")
		prepSize := toInt(info.Params["prepared_front_size"])
		if prepID != "" && (prepSize == 0 || prepSize == outputSize) && (prepLight == "" || normalizeOrbitLightingKey(prepLight) == normLight) {
			if fp, _, lErr := loadAssetFilePart(ctx, d, wsID, prepID); lErr == nil && len(fp.Data) > 0 {
				return fp.Data, prepID, nil
			}
		}
	}
	if strings.TrimSpace(origAssetID) == "" {
		return nil, "", fmt.Errorf("缺少商品母图 asset_id，无法执行 360° 去背预处理")
	}
	updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 12, 1, 3, "正在执行并发双底去背与 78% 安全区展台构图", "", "", nil)
	rawPart, _, err := loadAssetFilePart(ctx, d, wsID, origAssetID)
	if err != nil {
		return nil, "", fmt.Errorf("加载原始商品图失败: %w", err)
	}
	squarePNG, err := prepareProduct360Canvas(ctx, d, rawPart.Data, outputSize, lighting)
	if err != nil {
		return nil, "", err
	}
	suffix := taskID
	if len(suffix) > 6 {
		suffix = suffix[len(suffix)-6:]
	}
	prepAsset, sErr := saveAndRegisterAsset(ctx, d, wsID, userID, "image", "orbit_360_prep",
		fmt.Sprintf("orbit_front_%s_%s_%d.png", suffix, normLight, outputSize), "image/png",
		taskID, "front_prep", squarePNG, map[string]any{
			"task_id": taskID, "role": "prepared_front", "lighting": normLight, "output_size": outputSize,
		})
	if sErr != nil || prepAsset == nil {
		return squarePNG, "", nil
	}
	updateProduct360TaskSnapshot(ctx, d, wsID, taskID, "", "", map[string]any{
		"prepared_front_asset_id": prepAsset.ID,
		"prepared_front_lighting": normLight,
		"prepared_front_size":     outputSize,
	})
	return squarePNG, prepAsset.ID, nil
}

func encodeSourceForRMBG(src image.Image, maxEdge int) ([]byte, error) {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 {
		return nil, fmt.Errorf("无效图像尺寸")
	}
	tw, th := sw, sh
	if maxEdge > 0 && (sw > maxEdge || sh > maxEdge) {
		if sw >= sh {
			tw = maxEdge
			th = max(1, (sh*maxEdge)/sw)
		} else {
			th = maxEdge
			tw = max(1, (sw*maxEdge)/sh)
		}
	}
	scaled := image.NewNRGBA(image.Rect(0, 0, tw, th))
	scaleX := float64(sw) / float64(tw)
	scaleY := float64(sh) / float64(th)
	for y := 0; y < th; y++ {
		sy := min(b.Max.Y-1, b.Min.Y+int(float64(y)*scaleY))
		for x := 0; x < tw; x++ {
			sx := min(b.Max.X-1, b.Min.X+int(float64(x)*scaleX))
			scaled.SetNRGBA(x, y, color.NRGBAModel.Convert(src.At(sx, sy)).(color.NRGBA))
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, scaled); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func extractRMBGCutoutNRGBA(imgBlack, imgWhite image.Image) (*image.NRGBA, bool) {
	bb := imgBlack.Bounds()
	wb := imgWhite.Bounds()
	w, h := bb.Dx(), bb.Dy()
	if w <= 0 || h <= 0 || wb.Dx() != w || wb.Dy() != h {
		return nil, false
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	fgCount := 0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			cb := color.NRGBAModel.Convert(imgBlack.At(bb.Min.X+x, bb.Min.Y+y)).(color.NRGBA)
			cw := color.NRGBAModel.Convert(imgWhite.At(wb.Min.X+x, wb.Min.Y+y)).(color.NRGBA)
			diff := (float64(cw.R) - float64(cb.R) + float64(cw.G) - float64(cb.G) + float64(cw.B) - float64(cb.B)) / (3.0 * 255.0)
			alpha := min(1.0, max(0.0, 1.0-diff))
			if alpha < 0.04 {
				out.SetNRGBA(x, y, color.NRGBA{0, 0, 0, 0})
				continue
			}
			aByte := uint8(min(255.0, max(0.0, math.Round(alpha*255.0))))
			if aByte > 24 {
				fgCount++
			}
			fr := uint8(min(255.0, max(0.0, math.Round(float64(cb.R)/alpha))))
			fg := uint8(min(255.0, max(0.0, math.Round(float64(cb.G)/alpha))))
			fb := uint8(min(255.0, max(0.0, math.Round(float64(cb.B)/alpha))))
			out.SetNRGBA(x, y, color.NRGBA{R: fr, G: fg, B: fb, A: aByte})
		}
	}
	fgRatio := float64(fgCount) / float64(w*h)
	if fgRatio < 0.02 || fgRatio > 0.96 {
		return nil, false
	}
	return out, true
}

func renderCutoutToSquareCanvas(fg *image.NRGBA, targetSize int, bg color.RGBA) ([]byte, error) {
	b := fg.Bounds()
	w, h := b.Dx(), b.Dy()
	minX, minY, maxX, maxY := w, h, -1, -1
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if fg.NRGBAAt(b.Min.X+x, b.Min.Y+y).A > 24 {
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
				if y < minY {
					minY = y
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}
	if maxX < minX || maxY < minY {
		return nil, fmt.Errorf("未检测到有效前景主体")
	}
	minX = max(0, minX-2)
	minY = max(0, minY-2)
	maxX = min(w-1, maxX+2)
	maxY = min(h-1, maxY+2)

	cropW := maxX - minX + 1
	cropH := maxY - minY + 1
	inner := max(1, int(math.Round(float64(targetSize)*0.78)))
	var nw, nh int
	if cropW >= cropH {
		nw = inner
		nh = max(1, (cropH*inner)/cropW)
	} else {
		nh = inner
		nw = max(1, (cropW*inner)/cropH)
	}
	dst := image.NewRGBA(image.Rect(0, 0, targetSize, targetSize))
	draw.Draw(dst, dst.Bounds(), &image.Uniform{C: bg}, image.Point{}, draw.Src)

	ox := (targetSize - nw) / 2
	oy := (targetSize - nh) / 2
	scaleX := float64(cropW) / float64(nw)
	scaleY := float64(cropH) / float64(nh)
	for y := 0; y < nh; y++ {
		for x := 0; x < nw; x++ {
			pr, pg, pb, alpha := sampleNRGBAPremul(fg, b.Min.X+minX, b.Min.Y+minY, cropW, cropH, x, y, scaleX, scaleY)
			fr := uint8(min(255.0, max(0.0, math.Round(pr+float64(bg.R)*(1.0-alpha)))))
			fgC := uint8(min(255.0, max(0.0, math.Round(pg+float64(bg.G)*(1.0-alpha)))))
			fb := uint8(min(255.0, max(0.0, math.Round(pb+float64(bg.B)*(1.0-alpha)))))
			dst.SetRGBA(ox+x, oy+y, color.RGBA{R: fr, G: fgC, B: fb, A: 255})
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, dst); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func sampleNRGBAPremul(fg *image.NRGBA, baseX, baseY, cropW, cropH, dstX, dstY int, scaleX, scaleY float64) (float64, float64, float64, float64) {
	if scaleX < 1.0 || scaleY < 1.0 {
		fx := min(float64(cropW-1), max(0.0, (float64(dstX)+0.5)*scaleX-0.5))
		fy := min(float64(cropH-1), max(0.0, (float64(dstY)+0.5)*scaleY-0.5))
		x0 := int(math.Floor(fx))
		y0 := int(math.Floor(fy))
		x1 := min(cropW-1, x0+1)
		y1 := min(cropH-1, y0+1)
		wx := fx - float64(x0)
		wy := fy - float64(y0)
		w00, w10, w01, w11 := (1-wx)*(1-wy), wx*(1-wy), (1-wx)*wy, wx*wy
		c00 := fg.NRGBAAt(baseX+x0, baseY+y0)
		c10 := fg.NRGBAAt(baseX+x1, baseY+y0)
		c01 := fg.NRGBAAt(baseX+x0, baseY+y1)
		c11 := fg.NRGBAAt(baseX+x1, baseY+y1)
		mixCh := func(ch00, a00, ch10, a10, ch01, a01, ch11, a11 uint8) float64 {
			return float64(ch00)*(float64(a00)/255.0)*w00 +
				float64(ch10)*(float64(a10)/255.0)*w10 +
				float64(ch01)*(float64(a01)/255.0)*w01 +
				float64(ch11)*(float64(a11)/255.0)*w11
		}
		pr := mixCh(c00.R, c00.A, c10.R, c10.A, c01.R, c01.A, c11.R, c11.A)
		pg := mixCh(c00.G, c00.A, c10.G, c10.A, c01.G, c01.A, c11.G, c11.A)
		pb := mixCh(c00.B, c00.A, c10.B, c10.A, c01.B, c01.A, c11.B, c11.A)
		pa := (float64(c00.A)*w00 + float64(c10.A)*w10 + float64(c01.A)*w01 + float64(c11.A)*w11) / 255.0
		return pr, pg, pb, pa
	}
	sx0 := int(float64(dstX) * scaleX)
	sx1 := min(cropW, max(sx0+1, int(float64(dstX+1)*scaleX)))
	sy0 := int(float64(dstY) * scaleY)
	sy1 := min(cropH, max(sy0+1, int(float64(dstY+1)*scaleY)))
	var sumR, sumG, sumB, sumA, cnt float64
	for py := sy0; py < sy1; py++ {
		for px := sx0; px < sx1; px++ {
			c := fg.NRGBAAt(baseX+px, baseY+py)
			a := float64(c.A) / 255.0
			sumR += float64(c.R) * a
			sumG += float64(c.G) * a
			sumB += float64(c.B) * a
			sumA += a
			cnt++
		}
	}
	return sumR / cnt, sumG / cnt, sumB / cnt, sumA / cnt
}

func renderAdaptivePadSquarePNG(src image.Image, targetSize int, fallbackBG color.RGBA) ([]byte, error) {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	if sw <= 0 || sh <= 0 {
		return nil, fmt.Errorf("商品图尺寸非法")
	}
	bg := fallbackBG
	if edgeBG, ok := sampleUniformBorderColor(src); ok {
		bg = edgeBG
	}
	return renderImageOnSquareCanvas(src, targetSize, bg, 0.88)
}

func sampleUniformBorderColor(src image.Image) (color.RGBA, bool) {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 4 || h < 4 {
		return color.RGBA{}, false
	}
	type samplePx struct{ r, g, b float64 }
	samples := make([]samplePx, 0, (w+h)*4)
	collect := func(x, y int) {
		c := color.NRGBAModel.Convert(src.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
		if c.A > 200 {
			samples = append(samples, samplePx{float64(c.R), float64(c.G), float64(c.B)})
		}
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if y < 2 || y >= h-2 || x < 2 || x >= w-2 {
				collect(x, y)
			}
		}
	}
	if len(samples) < 8 {
		return color.RGBA{}, false
	}
	var sumR, sumG, sumB float64
	for _, s := range samples {
		sumR += s.r
		sumG += s.g
		sumB += s.b
	}
	n := float64(len(samples))
	meanR, meanG, meanB := sumR/n, sumG/n, sumB/n
	var mad float64
	for _, s := range samples {
		mad += math.Abs(s.r-meanR) + math.Abs(s.g-meanG) + math.Abs(s.b-meanB)
	}
	mad /= 3.0 * n
	if mad > 28.0 {
		return color.RGBA{}, false
	}
	return color.RGBA{
		R: uint8(min(255.0, max(0.0, math.Round(meanR)))),
		G: uint8(min(255.0, max(0.0, math.Round(meanG)))),
		B: uint8(min(255.0, max(0.0, math.Round(meanB)))),
		A: 255,
	}, true
}

func renderImageOnSquareCanvas(src image.Image, targetSize int, bg color.RGBA, fillRatio float64) ([]byte, error) {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	nrgba := image.NewNRGBA(image.Rect(0, 0, sw, sh))
	for y := 0; y < sh; y++ {
		for x := 0; x < sw; x++ {
			nrgba.SetNRGBA(x, y, color.NRGBAModel.Convert(src.At(sb.Min.X+x, sb.Min.Y+y)).(color.NRGBA))
		}
	}
	inner := max(1, int(math.Round(float64(targetSize)*fillRatio)))
	var nw, nh int
	if sw >= sh {
		nw = inner
		nh = max(1, (sh*inner)/sw)
	} else {
		nh = inner
		nw = max(1, (sw*inner)/sh)
	}
	dst := image.NewRGBA(image.Rect(0, 0, targetSize, targetSize))
	draw.Draw(dst, dst.Bounds(), &image.Uniform{C: bg}, image.Point{}, draw.Src)
	ox := (targetSize - nw) / 2
	oy := (targetSize - nh) / 2
	scaleX := float64(sw) / float64(nw)
	scaleY := float64(sh) / float64(nh)
	for y := 0; y < nh; y++ {
		for x := 0; x < nw; x++ {
			pr, pg, pb, alpha := sampleNRGBAPremul(nrgba, 0, 0, sw, sh, x, y, scaleX, scaleY)
			fr := uint8(min(255.0, max(0.0, math.Round(pr+float64(bg.R)*(1.0-alpha)))))
			fgC := uint8(min(255.0, max(0.0, math.Round(pg+float64(bg.G)*(1.0-alpha)))))
			fb := uint8(min(255.0, max(0.0, math.Round(pb+float64(bg.B)*(1.0-alpha)))))
			dst.SetRGBA(ox+x, oy+y, color.RGBA{R: fr, G: fgC, B: fb, A: 255})
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, dst); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// ensureExactSquarePNG 确保 180° 背面预测图符合目标方形尺寸但不进行二次缩框套娃。
func ensureExactSquarePNG(ctx context.Context, d *common.Deps, imgBytes []byte, targetSize int, bg color.RGBA) ([]byte, error) {
	src, err := decodeProductImage(ctx, d, imgBytes, targetSize)
	if err != nil {
		return nil, err
	}
	b := src.Bounds()
	if b.Dx() == targetSize && b.Dy() == targetSize {
		var out bytes.Buffer
		if err := png.Encode(&out, src); err == nil {
			return out.Bytes(), nil
		}
		return imgBytes, nil
	}
	if edgeBG, ok := sampleUniformBorderColor(src); ok {
		bg = edgeBG
	}
	return renderImageOnSquareCanvas(src, targetSize, bg, 1.0)
}
