package handlers_visual

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
)

type memHDRecord struct {
	TaskID            string
	WorkspaceID       string
	Status            string
	OutputAssetID     string
	OutputRelPath     string
	OutputFilename    string
	TargetResolution  string
	WatermarkFree     bool
	ReviewNote        string
	KeyframeCompareID string
}

var memHDStore = struct {
	sync.RWMutex
	items map[string]*memHDRecord
}{items: map[string]*memHDRecord{}}

func handleVideoHDUpscale(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		var req struct {
			AssetID          string `json:"asset_id"`
			TargetResolution string `json:"target_resolution"` // 720p | 1080p | 4k
			Resolution       string `json:"resolution"`
			DenoiseStrength  string `json:"denoise_strength"`
			SharpenParams    string `json:"sharpen_params"`
			CRF              int    `json:"crf"`
			KeyframeEnhance  bool   `json:"keyframe_enhance"`
			KeepFPS          *bool  `json:"keep_fps"`
			ConfirmUpscale   bool   `json:"confirm_upscale"`
			Sync             bool   `json:"sync"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		if !req.ConfirmUpscale {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请先勾选同意分辨率放大确认后再提交超分任务")
			return
		}
		keepFPS := true
		if req.KeepFPS != nil {
			keepFPS = *req.KeepFPS
		}
		res := strings.ToLower(strings.TrimSpace(req.TargetResolution))
		if res == "" {
			res = strings.ToLower(strings.TrimSpace(req.Resolution))
		}
		if res == "" {
			res = "1080p"
		}
		if res != "720p" && res != "1080p" && res != "4k" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "target_resolution 仅支持 720p / 1080p / 4k")
			return
		}
		srcAbs, srcName, _, err := resolveAssetRecord(r.Context(), d, claims.WorkspaceID, req.AssetID)
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			return
		}

		task, err := createAsyncTask(r.Context(), d, &queue.Task{
			WorkspaceID:     claims.WorkspaceID,
			UserID:          claims.UserID,
			Module:          "upscale",
			SubMode:         res,
			Engine:          "media_worker",
			PricingKey:      "upscale",
			PricingQuantity: 1,
			Title:           fmt.Sprintf("视频高清处理 (%s) · %s", strings.ToUpper(res), srcName),
			SegTotal:        2,
			Stage:           "排队执行视频超分增强",
			ParamsSnapshot: map[string]any{
				"asset_id": req.AssetID, "target_resolution": res, "keyframe_enhance": req.KeyframeEnhance,
				"keep_fps": keepFPS, "confirm_upscale": true,
			},
		})
		if err != nil {
			common.WriteTaskCreateError(w, err)
			return
		}

		runFn := func(ctx context.Context) (map[string]any, error) {
			updateTaskProgress(ctx, d, claims.WorkspaceID, task.ID, queue.StatusRunning, 20, 1, 2,
				fmt.Sprintf("正在通过 media-worker 增强至 %s (Lanczos+hqdn3d+unsharp)", strings.ToUpper(res)), "", "", nil)
			outRel := filepath.Join("assets", sanitizeForRel(claims.WorkspaceID), "upscale_pending", fmt.Sprintf("hd_%s_%s.mp4", res, task.ID[len(task.ID)-6:]))
			outAbs, err := d.Storage.SafePath(outRel)
			if err != nil {
				return nil, err
			}
			upReq := map[string]any{
				"input_path":        srcAbs,
				"output_path":       outAbs,
				"target_resolution": res,
				"keyframe_enhance":  req.KeyframeEnhance,
				"keep_fps":          keepFPS,
			}
			if req.DenoiseStrength != "" {
				upReq["denoise_strength"] = req.DenoiseStrength
			}
			if req.SharpenParams != "" {
				upReq["sharpen_params"] = req.SharpenParams
			}
			if req.CRF > 0 {
				upReq["crf"] = req.CRF
			}
			upRes, err := d.Media.Upscale(ctx, upReq)
			if err != nil {
				return nil, fmt.Errorf("视频高清增强失败: %w", err)
			}

			// 注册为待验收资产（人工确认无水印后方转为 upscale_hd 并解锁正式下载）
			hdAsset, err := registerExistingFileAsset(ctx, d, claims.WorkspaceID, claims.UserID, "video", "upscale_pending",
				filepath.Base(outAbs), "video/mp4", task.ID, res, outRel, outAbs, 0, "", map[string]any{
					"task_id": task.ID, "target_resolution": res, "watermark_confirmed": false, "upscale_meta": upRes,
				})
			if err != nil {
				return nil, err
			}

			var compareAsset *savedAsset
			if req.KeyframeEnhance && d.SRVOR != nil {
				updateTaskProgress(ctx, d, claims.WorkspaceID, task.ID, queue.StatusRunning, 80, 2, 2, "正在抽取关键帧进行 Qwen 2K 无损超分对比", "", hdAsset.ID, nil)
				compareAsset = runKeyframe2KCompare(ctx, d, claims.WorkspaceID, claims.UserID, task.ID, srcAbs)
			}

			result := map[string]any{
				"preview_asset":         hdAsset,
				"preview_url":           fmt.Sprintf("/api/v1/assets/%s/download?inline=1&preview_task=%s", hdAsset.ID, task.ID),
				"keyframe_2k_compare":   compareAsset,
				"target_resolution":     res,
				"requires_confirmation": true,
				"upscale_detail":        upRes,
			}
			if compareAsset != nil {
				result["keyframe_2k_url"] = fmt.Sprintf("/api/v1/assets/%s/download?inline=1", compareAsset.ID)
			}
			memHDStore.Lock()
			cmpID := ""
			if compareAsset != nil {
				cmpID = compareAsset.ID
			}
			memHDStore.items[task.ID] = &memHDRecord{
				TaskID: task.ID, WorkspaceID: claims.WorkspaceID, Status: queue.StatusPendingReview,
				OutputAssetID: hdAsset.ID, OutputRelPath: hdAsset.StoragePath, OutputFilename: hdAsset.Filename,
				TargetResolution: res, KeyframeCompareID: cmpID,
			}
			memHDStore.Unlock()

			// 强制置为 pending_review，等待人工回放确认无水印
			updateTaskProgress(ctx, d, claims.WorkspaceID, task.ID, queue.StatusPendingReview, 100, 2, 2,
				"高清增强已完成，请播放预览并确认无水印以解锁正式下载", "", hdAsset.ID, result)
			return result, nil
		}

		if req.Sync {
			result, err := runFn(r.Context())
			if err != nil {
				updateTaskProgress(r.Context(), d, claims.WorkspaceID, task.ID, queue.StatusFailed, 0, 0, 2, "高清增强失败", err.Error(), "", nil)
				common.Error(w, http.StatusBadGateway, common.CodeUpstream, err.Error())
				return
			}
			common.OK(w, map[string]any{"task_id": task.ID, "status": queue.StatusPendingReview, "result": result})
			return
		}
		launchTaskRunner(d, claims.WorkspaceID, task.ID, 40*time.Minute, func(ctx context.Context) error {
			_, err := runFn(ctx)
			return err
		})
		common.OK(w, map[string]any{"task_id": task.ID, "status": task.Status, "target_resolution": res})
	}
}
