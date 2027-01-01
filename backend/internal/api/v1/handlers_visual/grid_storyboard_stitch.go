package handlers_visual

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"math"
	"regexp"
	"sort"
	"strings"
)

// gridLayoutSpec 返回 6/9/18/25 宫格标准行列布局、模板总时长与 2 秒重点长镜头编号。
func gridLayoutSpec(gridCount int) (cols, rows, defaultTotalSec int, longShots []int, ok bool) {
	switch gridCount {
	case 6:
		return 3, 2, 10, []int{1, 2, 4, 6}, true
	case 9:
		return 3, 3, 15, []int{1, 2, 4, 6, 7, 9}, true
	case 18:
		return 6, 3, 20, []int{3, 4}, true
	case 25:
		return 5, 5, 30, []int{1, 6, 11, 16, 25}, true
	default:
		return 0, 0, 0, nil, false
	}
}

// resolveCellSizeForGrid 根据宫格总数与目标画幅给出单格生成分辨率，兼顾高清画质与 18/25 格推理速度。
func resolveCellSizeForGrid(gridCount int, aspectRatio string) string {
	ratio := strings.TrimSpace(aspectRatio)
	if gridCount <= 9 {
		return aspectRatioToPixels(ratio, "")
	}
	switch ratio {
	case "16:9":
		return "1024x576"
	case "9:16":
		return "576x1024"
	case "4:3":
		return "896x672"
	case "3:4":
		return "672x896"
	case "21:9":
		return "1152x512"
	case "1:1", "":
		return "768x768"
	default:
		return "768x768"
	}
}

// resolveCellSizeForGridEdit 在 3~4 张参考图满载场景下将百万像素单格按原画幅缩放为高清轻量档，规避 DiT 20K Token 平方级耗时悬崖。
func resolveCellSizeForGridEdit(baseSize string, refCount int) string {
	if refCount < 3 {
		return baseSize
	}
	switch strings.TrimSpace(baseSize) {
	case "1344x768":
		return "1024x576"
	case "768x1344":
		return "576x1024"
	case "1024x1024":
		return "768x768"
	case "1152x896":
		return "896x672"
	case "896x1152":
		return "672x896"
	case "1536x640":
		return "1152x512"
	default:
		return baseSize
	}
}

func parseAspectRatioFloat(aspectRatio string) float64 {
	switch strings.TrimSpace(aspectRatio) {
	case "16:9":
		return 16.0 / 9.0
	case "9:16":
		return 9.0 / 16.0
	case "4:3":
		return 4.0 / 3.0
	case "3:4":
		return 3.0 / 4.0
	case "21:9":
		return 21.0 / 9.0
	default:
		return 1.0
	}
}

// resizeCoverBilinear 将任意来源图像按中心 cover 裁切并用双线性插值精确缩放至目标尺寸。
func resizeCoverBilinear(src image.Image, dstW, dstH int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	if sw <= 0 || sh <= 0 || dstW <= 0 || dstH <= 0 {
		return dst
	}
	srcRatio := float64(sw) / float64(sh)
	dstRatio := float64(dstW) / float64(dstH)
	cropX, cropY, cropW, cropH := 0.0, 0.0, float64(sw), float64(sh)
	if srcRatio > dstRatio {
		cropW = float64(sh) * dstRatio
		cropX = (float64(sw) - cropW) * 0.5
	} else if srcRatio < dstRatio {
		cropH = float64(sw) / dstRatio
		cropY = (float64(sh) - cropH) * 0.5
	}
	srcRGBA := image.NewRGBA(image.Rect(0, 0, sw, sh))
	draw.Draw(srcRGBA, srcRGBA.Bounds(), src, sb.Min, draw.Src)

	for dy := 0; dy < dstH; dy++ {
		sy := cropY + (float64(dy)+0.5)*cropH/float64(dstH) - 0.5
		y0 := int(math.Floor(sy))
		y1 := y0 + 1
		wy := sy - float64(y0)
		if y0 < 0 {
			y0, wy = 0, 0
		}
		if y1 >= sh {
			y1 = sh - 1
		}
		if y0 >= sh {
			y0 = sh - 1
		}
		for dx := 0; dx < dstW; dx++ {
			sx := cropX + (float64(dx)+0.5)*cropW/float64(dstW) - 0.5
			x0 := int(math.Floor(sx))
			x1 := x0 + 1
			wx := sx - float64(x0)
			if x0 < 0 {
				x0, wx = 0, 0
			}
			if x1 >= sw {
				x1 = sw - 1
			}
			if x0 >= sw {
				x0 = sw - 1
			}
			i00 := srcRGBA.PixOffset(x0, y0)
			i10 := srcRGBA.PixOffset(x1, y0)
			i01 := srcRGBA.PixOffset(x0, y1)
			i11 := srcRGBA.PixOffset(x1, y1)
			di := dst.PixOffset(dx, dy)
			for c := 0; c < 4; c++ {
				v00 := float64(srcRGBA.Pix[i00+c])
				v10 := float64(srcRGBA.Pix[i10+c])
				v01 := float64(srcRGBA.Pix[i01+c])
				v11 := float64(srcRGBA.Pix[i11+c])
				top := v00*(1-wx) + v10*wx
				bot := v01*(1-wx) + v11*wx
				val := math.Round(top*(1-wy) + bot*wy)
				if val < 0 {
					val = 0
				} else if val > 255 {
					val = 255
				}
				dst.Pix[di+c] = uint8(val)
			}
		}
	}
	return dst
}

// stitchGridStoryboardPNG 将已生成的 6/9/18/25 单格图像无缝或细分割线拼接为完整宫格分镜整图 PNG。
func stitchGridStoryboardPNG(cellBytes [][]byte, gridCount int, aspectRatio, layoutMode string) ([]byte, int, int, error) {
	cols, rows, _, _, ok := gridLayoutSpec(gridCount)
	if !ok {
		return nil, 0, 0, errors.New("仅支持 6 / 9 / 18 / 25 宫格拼接")
	}
	if len(cellBytes) == 0 {
		return nil, 0, 0, errors.New("缺少可供拼接的单格分镜图")
	}

	decoded := make([]image.Image, gridCount)
	cellW, cellH := 0, 0
	for i := 0; i < gridCount && i < len(cellBytes); i++ {
		if len(cellBytes[i]) == 0 {
			continue
		}
		img, _, err := image.Decode(bytes.NewReader(cellBytes[i]))
		if err != nil {
			continue
		}
		decoded[i] = img
		if cellW == 0 {
			b := img.Bounds()
			cellW, cellH = b.Dx(), b.Dy()
		}
	}
	if cellW <= 0 || cellH <= 0 {
		return nil, 0, 0, errors.New("所有单格分镜图均无法解码")
	}
	if strings.TrimSpace(aspectRatio) != "" {
		r := parseAspectRatioFloat(aspectRatio)
		cellH = int(math.Round(float64(cellW) / r))
		if cellH < 64 {
			cellH = 64
		}
	}

	// 限制整张拼图长边不超过 3840px，兼顾超清查看与拆格后端 <=8192 安全上限
	const maxSheetSide = 3840.0
	rawSheetW := float64(cols * cellW)
	rawSheetH := float64(rows * cellH)
	if maxSide := math.Max(rawSheetW, rawSheetH); maxSide > maxSheetSide {
		scale := maxSheetSide / maxSide
		cellW = int(math.Max(128, math.Floor(float64(cellW)*scale)))
		cellH = int(math.Max(96, math.Floor(float64(cellH)*scale)))
	}
	if cellW%2 != 0 {
		cellW++
	}
	if cellH%2 != 0 {
		cellH++
	}

	sheetW, sheetH := cols*cellW, rows*cellH
	sheet := image.NewRGBA(image.Rect(0, 0, sheetW, sheetH))
	draw.Draw(sheet, sheet.Bounds(), &image.Uniform{C: color.RGBA{18, 22, 30, 255}}, image.Point{}, draw.Src)

	for idx := 0; idx < gridCount; idx++ {
		src := decoded[idx]
		if src == nil {
			continue
		}
		r, c := idx/cols, idx%cols
		cellImg := resizeCoverBilinear(src, cellW, cellH)
		dstRect := image.Rect(c*cellW, r*cellH, (c+1)*cellW, (r+1)*cellH)
		draw.Draw(sheet, dstRect, cellImg, image.Point{}, draw.Src)
	}

	if strings.EqualFold(strings.TrimSpace(layoutMode), "annotated") {
		divCol := color.RGBA{51, 65, 85, 255}
		for c := 1; c < cols; c++ {
			x := c * cellW
			draw.Draw(sheet, image.Rect(x-1, 0, x+1, sheetH), &image.Uniform{C: divCol}, image.Point{}, draw.Src)
		}
		for r := 1; r < rows; r++ {
			y := r * cellH
			draw.Draw(sheet, image.Rect(0, y-1, sheetW, y+1), &image.Uniform{C: divCol}, image.Point{}, draw.Src)
		}
	}

	var out bytes.Buffer
	if err := png.Encode(&out, sheet); err != nil {
		return nil, 0, 0, err
	}
	return out.Bytes(), sheetW, sheetH, nil
}

var (
	gridName25Re = regexp.MustCompile(`(?i)(?:^|[^0-9])(25\s*宫格|25\s*grid|5\s*[x×\*]\s*5)(?:[^0-9]|$)`)
	gridName18Re = regexp.MustCompile(`(?i)(?:^|[^0-9])(18\s*宫格|18\s*grid|6\s*[x×\*]\s*3|3\s*[x×\*]\s*6)(?:[^0-9]|$)`)
	gridName9Re  = regexp.MustCompile(`(?i)(?:^|[^0-9])(9\s*宫格|9\s*grid|3\s*[x×\*]\s*3)(?:[^0-9]|$)`)
	gridName6Re  = regexp.MustCompile(`(?i)(?:^|[^0-9])(6\s*宫格|6\s*grid|3\s*[x×\*]\s*2|2\s*[x×\*]\s*3)(?:[^0-9]|$)`)
)

func imageToGrayGrid(img image.Image, maxSide int) ([][]float64, int, int, int, int) {
	b := img.Bounds()
	ow, oh := b.Dx(), b.Dy()
	w, h := ow, oh
	if m := max(ow, oh); m > maxSide && m > 0 {
		scale := float64(maxSide) / float64(m)
		w = max(24, int(math.Round(float64(ow)*scale)))
		h = max(24, int(math.Round(float64(oh)*scale)))
	}
	gray := make([][]float64, h)
	for y := 0; y < h; y++ {
		row := make([]float64, w)
		sy := b.Min.Y + y*oh/h
		for x := 0; x < w; x++ {
			sx := b.Min.X + x*ow/w
			r, g, bl, _ := img.At(sx, sy).RGBA()
			row[x] = (0.299*float64(r) + 0.587*float64(g) + 0.114*float64(bl)) / 257.0
		}
		gray[y] = row
	}
	return gray, w, h, ow, oh
}

func medianFloat64(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	cp := append([]float64(nil), vals...)
	sort.Float64s(cp)
	return cp[len(cp)/2]
}

func scoreAxisCuts(edges []float64, parts int) float64 {
	n := len(edges)
	if parts <= 1 || n < parts*3 {
		return 0
	}
	bg := medianFloat64(edges)
	denom := bg + 1.5
	sum, minV := 0.0, math.Inf(1)
	for k := 1; k < parts; k++ {
		pos := int(math.Round(float64(k*n) / float64(parts)))
		peak := 0.0
		for d := -2; d <= 2; d++ {
			idx := pos + d
			if idx >= 1 && idx < n && edges[idx] > peak {
				peak = edges[idx]
			}
		}
		snr := (peak - bg) / denom
		if snr < -0.5 {
			snr = -0.5
		}
		sum += snr
		if snr < minV {
			minV = snr
		}
	}
	avg := sum / float64(parts-1)
	return 0.55*avg + 0.45*minV
}

// detectGridCountFromImage 通过文件名正则 + 纯 Go 像素网格线周期能量与单格画幅先验，自动识别 6/9/18/25 宫格。
func detectGridCountFromImage(raw []byte, filename string) (int, float64, string) {
	fn := strings.TrimSpace(filename)
	switch {
	case gridName25Re.MatchString(fn):
		return 25, 0.92, "filename"
	case gridName18Re.MatchString(fn):
		return 18, 0.92, "filename"
	case gridName9Re.MatchString(fn):
		return 9, 0.92, "filename"
	case gridName6Re.MatchString(fn):
		return 6, 0.92, "filename"
	}
	if len(raw) == 0 {
		return 9, 0.40, "default"
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return 9, 0.40, "default"
	}
	gray, w, h, ow, oh := imageToGrayGrid(img, 360)
	colEdge := make([]float64, w)
	for x := 1; x < w; x++ {
		acc := 0.0
		for y := 0; y < h; y++ {
			acc += math.Abs(gray[y][x] - gray[y][x-1])
		}
		colEdge[x] = acc / float64(h)
	}
	rowEdge := make([]float64, h)
	for y := 1; y < h; y++ {
		acc := 0.0
		for x := 0; x < w; x++ {
			acc += math.Abs(gray[y][x] - gray[y-1][x])
		}
		rowEdge[y] = acc / float64(w)
	}

	stdRatios := []float64{16.0 / 9.0, 4.0 / 3.0, 1.0, 3.0 / 4.0, 9.0 / 16.0}
	bestCnt, bestScore, secondScore := 9, -1e9, -1e9
	for _, cnt := range []int{6, 9, 18, 25} {
		cols, rows, _, _, _ := gridLayoutSpec(cnt)
		vSc := scoreAxisCuts(colEdge, cols)
		hSc := scoreAxisCuts(rowEdge, rows)
		cellAspect := (float64(ow) / float64(cols)) / (float64(oh) / float64(rows))
		minDiff := math.Inf(1)
		for _, sr := range stdRatios {
			if diff := math.Abs(math.Log(cellAspect / sr)); diff < minDiff {
				minDiff = diff
			}
		}
		aspectScore := math.Max(-1.0, 1.0-minDiff*2.2)
		score := vSc + hSc + 0.45*aspectScore
		if score > bestScore {
			secondScore = bestScore
			bestScore = score
			bestCnt = cnt
		} else if score > secondScore {
			secondScore = score
		}
	}
	margin := math.Max(0, bestScore-secondScore)
	conf := math.Min(0.95, 0.56+margin*0.22)
	return bestCnt, math.Round(conf*100) / 100, "pixel_grid"
}
