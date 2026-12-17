package handlers_visual

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
)

var memOrbitTasks = struct {
	sync.RWMutex
	items []map[string]any
}{}

// decodeProductImage 支持原生 PNG/JPEG/GIF 解码，遇到 WebP/AVIF/BMP 等格式自动经 media-worker 或本机 ffmpeg 转 PNG，彻底消除 WebP 400。
func decodeProductImage(ctx context.Context, d *common.Deps, srcBytes []byte, targetSize int) (image.Image, error) {
	if src, _, err := image.Decode(bytes.NewReader(srcBytes)); err == nil {
		return src, nil
	}
	tmpDir, err := os.MkdirTemp("", "opc_p360_img_*")
	if err != nil {
		return nil, fmt.Errorf("解码商品图失败: %w", err)
	}
	defer os.RemoveAll(tmpDir)
	inPath := filepath.Join(tmpDir, "input.img")
	outPath := filepath.Join(tmpDir, "converted.png")
	if err := os.WriteFile(inPath, srcBytes, 0o600); err != nil {
		return nil, err
	}
	if d != nil && d.Media != nil {
		mCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		_, mErr := d.Media.Thumbnail(mCtx, inPath, outPath, 0, max(targetSize, 1024))
		cancel()
		if mErr == nil {
			if pngBytes, rErr := os.ReadFile(outPath); rErr == nil {
				if img, _, dErr := image.Decode(bytes.NewReader(pngBytes)); dErr == nil {
					return img, nil
				}
			}
		}
	}
	if ffBin := resolveFFmpegBinary(); ffBin != "" {
		ffCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		cmd := exec.CommandContext(ffCtx, ffBin, "-hide_banner", "-loglevel", "error", "-y", "-i", inPath, "-frames:v", "1", outPath)
		runErr := cmd.Run()
		cancel()
		if runErr == nil {
			if pngBytes, rErr := os.ReadFile(outPath); rErr == nil {
				if img, _, dErr := image.Decode(bytes.NewReader(pngBytes)); dErr == nil {
					return img, nil
				}
			}
		}
	}
	return nil, fmt.Errorf("解码商品图失败（不支持的图像编码，请上传 PNG/JPG/WebP）")
}

// padImageToWhiteSquareWithDeps 将任意比例/透明底/WebP 商品图等比居中缩放至 targetSize×targetSize 纯白底正方形 PNG。
func padImageToWhiteSquareWithDeps(ctx context.Context, d *common.Deps, srcBytes []byte, targetSize int) ([]byte, error) {
	src, err := decodeProductImage(ctx, d, srcBytes, targetSize)
	if err != nil {
		return nil, err
	}
	return renderWhiteSquarePNG(src, targetSize)
}

// padImageToWhiteSquare 兼容无 Deps 场景（单测/背面图 PNG 补白）。
func padImageToWhiteSquare(srcBytes []byte, targetSize int) ([]byte, error) {
	src, _, err := image.Decode(bytes.NewReader(srcBytes))
	if err != nil {
		return nil, fmt.Errorf("解码商品图失败（仅支持 PNG/JPG/WebP）: %w", err)
	}
	return renderWhiteSquarePNG(src, targetSize)
}

func renderWhiteSquarePNG(src image.Image, targetSize int) ([]byte, error) {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	if sw <= 0 || sh <= 0 {
		return nil, fmt.Errorf("商品图尺寸非法")
	}
	// 预留 6% 白边防止 360° 旋转裁边
	inner := int(float64(targetSize) * 0.88)
	var nw, nh int
	if sw >= sh {
		nw = inner
		nh = max(1, (sh*inner)/sw)
	} else {
		nh = inner
		nw = max(1, (sw*inner)/sh)
	}
	dst := image.NewRGBA(image.Rect(0, 0, targetSize, targetSize))
	draw.Draw(dst, dst.Bounds(), &image.Uniform{C: color.White}, image.Point{}, draw.Src)

	ox := (targetSize - nw) / 2
	oy := (targetSize - nh) / 2
	// 面积平滑下采样并按标准预乘 alpha 公式合成至纯白画布，杜绝半透明边缘发黑
	scaleX := float64(sw) / float64(nw)
	scaleY := float64(sh) / float64(nh)
	for y := 0; y < nh; y++ {
		sy0 := sb.Min.Y + int(float64(y)*scaleY)
		sy1 := min(sb.Max.Y, max(sy0+1, sb.Min.Y+int(float64(y+1)*scaleY)))
		for x := 0; x < nw; x++ {
			sx0 := sb.Min.X + int(float64(x)*scaleX)
			sx1 := min(sb.Max.X, max(sx0+1, sb.Min.X+int(float64(x+1)*scaleX)))
			var sumR, sumG, sumB, sumA float64
			var cnt float64
			for py := sy0; py < sy1; py++ {
				for px := sx0; px < sx1; px++ {
					r, g, b, a := src.At(px, py).RGBA()
					sumR += float64(r) / 257.0
					sumG += float64(g) / 257.0
					sumB += float64(b) / 257.0
					sumA += float64(a) / 65535.0
					cnt++
				}
			}
			// Go Color.RGBA() 已返回预乘通道：out = pre_rgb + 255*(1-alpha)
			alpha := sumA / cnt
			fr := uint8(min(255.0, max(0.0, (sumR/cnt)+255.0*(1.0-alpha))))
			fg := uint8(min(255.0, max(0.0, (sumG/cnt)+255.0*(1.0-alpha))))
			fb := uint8(min(255.0, max(0.0, (sumB/cnt)+255.0*(1.0-alpha))))
			dst.SetRGBA(ox+x, oy+y, color.RGBA{R: fr, G: fg, B: fb, A: 255})
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, dst); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func handleProduct360Generate(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		var req struct {
			AssetID     string `json:"asset_id"`
			ProductName string `json:"product_name"`
			Steps       int    `json:"steps"`        // 4 | 8 | 28
			DurationSec int    `json:"duration_sec"` // 5..8
			OutputSize  int    `json:"output_size"`  // 512 | 768
			Lighting    string `json:"lighting"`     // studio_white | warm_luxury | cool_tech | natural_daylight
			Direction   string `json:"direction"`    // clockwise | counterclockwise
			Seed        *int64 `json:"seed"`
			Sync        bool   `json:"sync"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		if req.AssetID == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请上传并传入商品母图 asset_id")
			return
		}
		if req.Steps == 0 {
			req.Steps = 8
		}
		if req.Steps != 4 && req.Steps != 8 && req.Steps != 28 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "steps 仅支持 4（快速预览）、8（均衡）或 28（精绘）")
			return
		}
		if req.OutputSize == 0 {
			req.OutputSize = 512
		}
		if req.OutputSize != 512 && req.OutputSize != 768 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "output_size 仅支持 512 或 768 正方形输出")
			return
		}
		if req.DurationSec <= 0 {
			req.DurationSec = 5
		}
		if req.DurationSec < 5 || req.DurationSec > 8 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "360° 展示视频时长需在 5–8 秒之间")
			return
		}
		rawPart, _, err := loadAssetFilePart(r.Context(), d, claims.WorkspaceID, req.AssetID)
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			return
		}
		squarePNG, err := padImageToWhiteSquareWithDeps(r.Context(), d, rawPart.Data, req.OutputSize)
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			return
		}
		lighting := strings.TrimSpace(req.Lighting)
		direction := strings.TrimSpace(req.Direction)

		task, err := createAsyncTask(r.Context(), d, &queue.Task{
			WorkspaceID: claims.WorkspaceID,
			UserID:      claims.UserID,
			Module:      "orbit_360",
			SubMode:     fmt.Sprintf("orbit_%d_%dstep", req.OutputSize, req.Steps),
			Engine:      "srvor_local",
			Title:       fmt.Sprintf("360°商品展示 · %s (%d×%d)", req.ProductName, req.OutputSize, req.OutputSize),
			SegTotal:    3,
			Stage:       "已完成白底正方形补白，排队生成多视角与环绕短片",
			ParamsSnapshot: map[string]any{
				"asset_id": req.AssetID, "product_name": req.ProductName, "steps": req.Steps,
				"duration_sec": req.DurationSec, "output_size": req.OutputSize,
				"lighting": lighting, "direction": direction, "seed": req.Seed,
			},
		})
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}

		runFn := func(ctx context.Context) (*savedAsset, *savedAsset, error) {
			return executeProduct360(ctx, d, claims.WorkspaceID, claims.UserID, task.ID, req.ProductName, squarePNG, req.Steps, req.DurationSec, req.OutputSize, lighting, direction, req.Seed)
		}
		if req.Sync {
			videoAsset, backAsset, err := runFn(r.Context())
			if err != nil {
				updateTaskProgress(r.Context(), d, claims.WorkspaceID, task.ID, queue.StatusFailed, 0, 0, 3, "360°生成失败", err.Error(), "", nil)
				common.Error(w, http.StatusBadGateway, common.CodeUpstream, err.Error())
				return
			}
			common.OK(w, map[string]any{"task_id": task.ID, "status": queue.StatusCompleted, "video": videoAsset, "back_view_preview": backAsset})
			return
		}
		launchTaskRunner(d, claims.WorkspaceID, task.ID, 35*time.Minute, func(ctx context.Context) error {
			_, _, err := runFn(ctx)
			return err
		})
		common.OK(w, map[string]any{"task_id": task.ID, "status": task.Status, "output_size": req.OutputSize, "steps": req.Steps})
	}
}
