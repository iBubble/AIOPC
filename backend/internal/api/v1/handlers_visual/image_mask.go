package handlers_visual

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/srvor"
)

var pngSignature = []byte{137, 80, 78, 71, 13, 10, 26, 10}

// resolveMaskBytes 兼容 mask_asset_id 与 DataURL/Base64 格式的 PNG 遮罩输入。
func resolveMaskBytes(ctx context.Context, d *common.Deps, wsID, maskAssetID, maskInput string) ([]byte, error) {
	if strings.TrimSpace(maskAssetID) != "" {
		fp, _, err := loadAssetFilePart(ctx, d, wsID, maskAssetID)
		if err != nil {
			return nil, fmt.Errorf("加载蒙版资产失败: %w", err)
		}
		if len(fp.Data) > 15*1024*1024 {
			return nil, errors.New("蒙版 PNG 体积超过 15MB 上限")
		}
		return fp.Data, nil
	}
	trimmed := strings.TrimSpace(maskInput)
	if trimmed == "" {
		return nil, nil
	}
	if len(trimmed) > 15*1024*1024 {
		return nil, errors.New("蒙版 PNG 编码数据超过 15MB 上限")
	}
	if strings.HasPrefix(trimmed, "data:") && !strings.HasPrefix(strings.ToLower(trimmed), "data:image/png;base64,") {
		return nil, errors.New("蒙版必须是有效的 PNG (data:image/png;base64,...)")
	}
	decoded, err := decodeBase64Payload(trimmed)
	if err != nil || len(decoded) == 0 {
		return nil, errors.New("蒙版 PNG Base64 解码失败")
	}
	return decoded, nil
}

// inspectPNGHeader 读取 PNG IHDR 头中的宽高与 colorType（4=灰度+Alpha, 6=RGBA）。
func inspectPNGHeader(raw []byte) (width int, height int, colorType byte, err error) {
	if len(raw) < 33 || !bytes.Equal(raw[:8], pngSignature) || string(raw[12:16]) != "IHDR" {
		return 0, 0, 0, errors.New("PNG 文件头无效")
	}
	w := binary.BigEndian.Uint32(raw[16:20])
	h := binary.BigEndian.Uint32(raw[20:24])
	if w == 0 || h == 0 || w > 8192 || h > 8192 {
		return 0, 0, 0, errors.New("PNG 尺寸无效（须为 1–8192）")
	}
	return int(w), int(h), raw[25], nil
}

func decodeImageDimensionsBytes(raw []byte) (int, int, error) {
	if len(raw) >= 33 && bytes.Equal(raw[:8], pngSignature) {
		w, h, _, err := inspectPNGHeader(raw)
		if err != nil {
			return 0, 0, err
		}
		return w, h, nil
	}
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(raw)); err == nil && cfg.Width > 0 && cfg.Height > 0 {
		if cfg.Width > 8192 || cfg.Height > 8192 {
			return 0, 0, errors.New("参考图尺寸超出 8192 上限")
		}
		return cfg.Width, cfg.Height, nil
	}
	if len(raw) >= 30 && string(raw[:4]) == "RIFF" && string(raw[8:12]) == "WEBP" {
		if w, h, ok := parseWebPDimensionsBytes(raw); ok {
			if w > 8192 || h > 8192 {
				return 0, 0, errors.New("参考图尺寸超出 8192 上限")
			}
			return w, h, nil
		}
	}
	return 0, 0, errors.New("第一张参考图不是有效的 PNG/JPEG/WebP 图像")
}

func parseWebPDimensionsBytes(b []byte) (int, int, bool) {
	if len(b) < 30 {
		return 0, 0, false
	}
	switch string(b[12:16]) {
	case "VP8X":
		w := 1 + (int(b[24]) | int(b[25])<<8 | int(b[26])<<16)
		h := 1 + (int(b[27]) | int(b[28])<<8 | int(b[29])<<16)
		return w, h, w > 0 && h > 0
	case "VP8L":
		if b[20] != 0x2f {
			return 0, 0, false
		}
		bits := binary.LittleEndian.Uint32(b[21:25])
		return int(bits&0x3fff) + 1, int((bits>>14)&0x3fff) + 1, true
	case "VP8 ":
		if b[23] != 0x9d || b[24] != 0x01 || b[25] != 0x2a {
			return 0, 0, false
		}
		return int(binary.LittleEndian.Uint16(b[26:28]) & 0x3fff), int(binary.LittleEndian.Uint16(b[28:30]) & 0x3fff), true
	default:
		return 0, 0, false
	}
}

// validateImageEditMask 对标原版 image-edit-mask.cjs 校验 PNG Alpha 通道、有效选区、<=8192 及与首张参考图同尺寸。
func validateImageEditMask(maskRaw, firstRefRaw []byte) (int, int, error) {
	if len(maskRaw) == 0 {
		return 0, 0, nil
	}
	if len(firstRefRaw) == 0 {
		return 0, 0, errors.New("使用局部遮罩重绘必须提供第一张参考图")
	}
	mw, mh, colorType, err := inspectPNGHeader(maskRaw)
	if err != nil {
		return 0, 0, err
	}
	if colorType != 4 && colorType != 6 {
		return 0, 0, errors.New("蒙版 PNG 必须包含 alpha 通道")
	}
	img, err := png.Decode(bytes.NewReader(maskRaw))
	if err != nil {
		return 0, 0, fmt.Errorf("蒙版 PNG 内容损坏无法解码: %w", err)
	}
	if !hasVisibleMaskAlpha(img) {
		return 0, 0, errors.New("蒙版未包含任何有效涂抹区域（alpha > 0）")
	}
	rw, rh, err := decodeImageDimensionsBytes(firstRefRaw)
	if err != nil {
		return 0, 0, err
	}
	if mw != rw || mh != rh {
		return 0, 0, fmt.Errorf("蒙版尺寸 (%dx%d) 必须与第一张参考图尺寸 (%dx%d) 一致", mw, mh, rw, rh)
	}
	return mw, mh, nil
}

func hasVisibleMaskAlpha(img image.Image) bool {
	bounds := img.Bounds()
	switch src := img.(type) {
	case *image.NRGBA:
		for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
			rowOff := (y - src.Rect.Min.Y) * src.Stride
			for x := 0; x < bounds.Dx(); x++ {
				if src.Pix[rowOff+x*4+3] > 0 {
					return true
				}
			}
		}
		return false
	case *image.RGBA:
		for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
			rowOff := (y - src.Rect.Min.Y) * src.Stride
			for x := 0; x < bounds.Dx(); x++ {
				if src.Pix[rowOff+x*4+3] > 0 {
					return true
				}
			}
		}
		return false
	default:
		for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
			for x := bounds.Min.X; x < bounds.Max.X; x++ {
				if _, _, _, a := img.At(x, y).RGBA(); a > 0 {
					return true
				}
			}
		}
		return false
	}
}

// computeMaskBoundingBox 解析 PNG Alpha 遮罩，返回全部 alpha > 0 有效像素的归一化外接框 [0,1]。
func computeMaskBoundingBox(maskRaw []byte) (x0, y0, x1, y1 float64, ok bool) {
	if len(maskRaw) == 0 {
		return 0, 0, 0, 0, false
	}
	img, err := png.Decode(bytes.NewReader(maskRaw))
	if err != nil {
		return 0, 0, 0, 0, false
	}
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 {
		return 0, 0, 0, 0, false
	}
	minX, minY, maxX, maxY := w, h, -1, -1
	updateBounds := func(px, py int) {
		if px < minX {
			minX = px
		}
		if px > maxX {
			maxX = px
		}
		if py < minY {
			minY = py
		}
		if py > maxY {
			maxY = py
		}
	}
	switch src := img.(type) {
	case *image.NRGBA:
		for py := 0; py < h; py++ {
			rowOff := (bounds.Min.Y + py - src.Rect.Min.Y) * src.Stride
			for px := 0; px < w; px++ {
				if src.Pix[rowOff+(bounds.Min.X+px-src.Rect.Min.X)*4+3] > 0 {
					updateBounds(px, py)
				}
			}
		}
	case *image.RGBA:
		for py := 0; py < h; py++ {
			rowOff := (bounds.Min.Y + py - src.Rect.Min.Y) * src.Stride
			for px := 0; px < w; px++ {
				if src.Pix[rowOff+(bounds.Min.X+px-src.Rect.Min.X)*4+3] > 0 {
					updateBounds(px, py)
				}
			}
		}
	default:
		for py := 0; py < h; py++ {
			for px := 0; px < w; px++ {
				if _, _, _, a := img.At(bounds.Min.X+px, bounds.Min.Y+py).RGBA(); a > 0 {
					updateBounds(px, py)
				}
			}
		}
	}
	if maxX < minX || maxY < minY {
		return 0, 0, 0, 0, false
	}
	return float64(minX) / float64(w), float64(minY) / float64(h), float64(maxX+1) / float64(w), float64(maxY+1) / float64(h), true
}

// buildLocalizedEditPrompt 根据遮罩选区自动构建精确定位与周边锁死指令，避免局部重绘扩散或产生灰块。
func buildLocalizedEditPrompt(cleanPrompt string, maskRaw []byte) string {
	trimmed := strings.TrimSpace(cleanPrompt)
	if trimmed == "" || strings.Contains(trimmed, "仅精确修改图中指定局部区域") {
		return trimmed
	}
	x0, y0, x1, y1, ok := computeMaskBoundingBox(maskRaw)
	if !ok {
		return trimmed
	}
	clampPct := func(v float64) int {
		p := int(math.Round(v * 100.0))
		if p < 0 {
			return 0
		}
		if p > 100 {
			return 100
		}
		return p
	}
	px0, px1 := clampPct(x0), clampPct(x1)
	py0, py1 := clampPct(y0), clampPct(y1)
	return fmt.Sprintf("仅精确修改图中指定局部区域（约位于画面左起 %d%%–%d%%、顶起 %d%%–%d%% 范围）：%s。严格保持画面其余所有区域的主体、背景、构图视角、光影色调和物体位置与原图完全一致，边缘自然无缝衔接。", px0, px1, py0, py1, trimmed)
}

// computePreserveAspectSize 读取参考图精确宽高比并做 32 像素对齐，避免局部重绘被外层默认画幅压扁拉伸。
func computePreserveAspectSize(origRaw []byte) string {
	rw, rh, err := decodeImageDimensionsBytes(origRaw)
	if err != nil || rw <= 0 || rh <= 0 {
		return "auto"
	}
	maxSide := rw
	if rh > maxSide {
		maxSide = rh
	}
	scale := 1.0
	if maxSide < 1024 {
		scale = 1024.0 / float64(maxSide)
	} else if maxSide > 1536 {
		scale = 1536.0 / float64(maxSide)
	}
	align32 := func(v float64) int {
		n := int(math.Round(v/32.0)) * 32
		if n < 256 {
			return 256
		}
		if n > 1536 {
			return 1536
		}
		return n
	}
	return fmt.Sprintf("%dx%d", align32(float64(rw)*scale), align32(float64(rh)*scale))
}

func isSameAspectSize(explicitSize string, origRaw []byte) bool {
	parts := strings.Split(strings.ToLower(strings.TrimSpace(explicitSize)), "x")
	if len(parts) != 2 {
		return false
	}
	var ew, eh int
	if _, err := fmt.Sscanf(parts[0], "%d", &ew); err != nil || ew <= 0 {
		return false
	}
	if _, err := fmt.Sscanf(parts[1], "%d", &eh); err != nil || eh <= 0 {
		return false
	}
	rw, rh, err := decodeImageDimensionsBytes(origRaw)
	if err != nil || rw <= 0 || rh <= 0 {
		return true
	}
	ratioDiff := math.Abs(float64(ew)/float64(eh) - float64(rw)/float64(rh))
	return ratioDiff <= 0.08
}

// lowChangeInpaintError 表示局部重绘在遮罩区域内变化率过低（MAD < min_mad），被安全拦截。
type lowChangeInpaintError struct {
	MAD    float64
	MinMAD float64
}

func (e *lowChangeInpaintError) Error() string {
	return fmt.Sprintf("局部重绘模型未有效修改遮罩区域（low_change=true, mad=%.2f < %.2f），请调整修改指令或扩大涂抹区域后重试", e.MAD, e.MinMAD)
}

type localInpaintSession struct {
	tmpDir       string
	origPath     string
	maskPath     string
	preparedPart srvor.FilePart
	featherPX    float64
	minMAD       float64
}

func newLocalInpaintSession(
	ctx context.Context, d *common.Deps, wsID, taskID string,
	firstRef srvor.FilePart, maskBytes []byte, featherPX, minMAD float64,
) (*localInpaintSession, error) {
	if d == nil || d.Media == nil {
		return nil, errors.New("媒体侧车未初始化，无法执行局部遮罩预处理")
	}
	var tmpDir string
	var err error
	if d.Storage != nil {
		tmpDir, err = d.Storage.SafePath(filepath.Join("tmp_inpaint", sanitizeForRel(wsID), sanitizeForRel(taskID)))
		if err == nil {
			err = os.MkdirAll(tmpDir, 0o755)
		}
	}
	if tmpDir == "" || err != nil {
		tmpDir, err = os.MkdirTemp("", "opc_inpaint_*")
		if err != nil {
			return nil, fmt.Errorf("创建局部重绘临时目录失败: %w", err)
		}
	}
	origPath := filepath.Join(tmpDir, "original.png")
	maskPath := filepath.Join(tmpDir, "mask.png")
	if err := os.WriteFile(origPath, firstRef.Data, 0o600); err != nil {
		_ = os.RemoveAll(tmpDir)
		return nil, err
	}
	if err := os.WriteFile(maskPath, maskBytes, 0o600); err != nil {
		_ = os.RemoveAll(tmpDir)
		return nil, err
	}
	// Qwen-Image-Edit-2511 属自然语言指令编辑模型，不再先对原图涂灰掩码避免模型把灰块当实体绘制；
	// 完整无损原图直接送入模型重绘，随后仍通过 /internal/v1/media/inpaint-composite 严格保原图周边像素与羽化融合。
	origName := firstRef.Filename
	if strings.TrimSpace(origName) == "" {
		origName = "original.png"
	}
	if featherPX < 0 || featherPX > 64 {
		featherPX = 10.0
	}
	if minMAD <= 0 {
		minMAD = 2.5
	}
	return &localInpaintSession{
		tmpDir:       tmpDir,
		origPath:     origPath,
		maskPath:     maskPath,
		preparedPart: srvor.FilePart{Filename: origName, Data: firstRef.Data},
		featherPX:    featherPX,
		minMAD:       minMAD,
	}, nil
}

func (s *localInpaintSession) cleanup() {
	if s != nil && s.tmpDir != "" {
		_ = os.RemoveAll(s.tmpDir)
	}
}

func (s *localInpaintSession) compositeAndCheck(ctx context.Context, d *common.Deps, idx int, editedBytes []byte) ([]byte, error) {
	editedPath := filepath.Join(s.tmpDir, fmt.Sprintf("edited_%02d.png", idx+1))
	outPath := filepath.Join(s.tmpDir, fmt.Sprintf("composited_%02d.png", idx+1))
	if err := os.WriteFile(editedPath, editedBytes, 0o600); err != nil {
		return nil, err
	}
	res, err := d.Media.InpaintComposite(ctx, map[string]any{
		"original_path": s.origPath,
		"edited_path":   editedPath,
		"mask_path":     s.maskPath,
		"output_path":   outPath,
		"feather_px":    s.featherPX,
		"min_mad":       s.minMAD,
	})
	if err != nil {
		return nil, fmt.Errorf("局部重绘羽化合成失败: %w", err)
	}
	if lowChg, _ := res["low_change"].(bool); lowChg {
		return nil, &lowChangeInpaintError{MAD: toFloat(res["mad"]), MinMAD: s.minMAD}
	}
	finalBytes, err := os.ReadFile(outPath)
	if err != nil || len(finalBytes) == 0 {
		return nil, fmt.Errorf("读取羽化合成成片失败: %w", err)
	}
	return finalBytes, nil
}
