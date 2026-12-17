package handlers_visual

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"net/http"
	"sync"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
)

var memOrbitTasks = struct {
	sync.RWMutex
	items []map[string]any
}{}

// padImageToWhiteSquare 将任意比例或带透明通道的商品图等比居中缩放至 targetSize×targetSize 纯白底正方形 PNG。
func padImageToWhiteSquare(srcBytes []byte, targetSize int) ([]byte, error) {
	src, _, err := image.Decode(bytes.NewReader(srcBytes))
	if err != nil {
		return nil, fmt.Errorf("解码商品图失败（仅支持 PNG/JPG）: %w", err)
	}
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
	// 双线性采样缩放并合成至纯白画布，透明区域自然铺白
	for y := 0; y < nh; y++ {
		sy := sb.Min.Y + (y*sh)/nh
		for x := 0; x < nw; x++ {
			sx := sb.Min.X + (x*sw)/nw
			r, g, b, a := src.At(sx, sy).RGBA()
			alpha := float64(a) / 65535.0
			fr := uint8((float64(r)/257.0)*alpha + 255.0*(1.0-alpha))
			fg := uint8((float64(g)/257.0)*alpha + 255.0*(1.0-alpha))
			fb := uint8((float64(b)/257.0)*alpha + 255.0*(1.0-alpha))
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
		squarePNG, err := padImageToWhiteSquare(rawPart.Data, req.OutputSize)
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			return
		}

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
				"duration_sec": req.DurationSec, "output_size": req.OutputSize, "seed": req.Seed,
			},
		})
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}

		runFn := func(ctx context.Context) (*savedAsset, *savedAsset, error) {
			return executeProduct360(ctx, d, claims.WorkspaceID, claims.UserID, task.ID, req.ProductName, squarePNG, req.Steps, req.DurationSec, req.OutputSize, req.Seed)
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
