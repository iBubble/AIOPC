package handlers_visual

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
)

func registerVisualRetryHandlers(d *common.Deps) {
	if d == nil || d.Queue == nil {
		return
	}
	d.Queue.RegisterRetryHandler("orbit_360", func(task *queue.Task) error {
		return retryProduct360Task(d, task)
	})
	d.Queue.RegisterRetryHandler("image", func(task *queue.Task) error {
		return retryImageTask(d, task)
	})
	d.Queue.RegisterRetryHandler("video", func(task *queue.Task) error {
		return retryVideoTask(d, task)
	})
	d.Queue.RegisterRetryHandler("upscale", func(task *queue.Task) error {
		return retryUpscaleTask(d, task)
	})
	d.Queue.RegisterRetryHandler("ecommerce", func(task *queue.Task) error {
		return retryEcommerceTask(d, task)
	})
}

func retryProduct360Task(d *common.Deps, task *queue.Task) error {
	var snap struct {
		AssetID     string `json:"asset_id"`
		ProductName string `json:"product_name"`
		Steps       int    `json:"steps"`
		DurationSec int    `json:"duration_sec"`
		OutputSize  int    `json:"output_size"`
		Lighting    string `json:"lighting"`
		Direction   string `json:"direction"`
		Seed        *int64 `json:"seed"`
	}
	raw, _ := json.Marshal(task.ParamsSnapshot)
	_ = json.Unmarshal(raw, &snap)
	if snap.AssetID == "" {
		return fmt.Errorf("缺少商品母图 asset_id，无法重跑 360° 展示")
	}
	if snap.Steps != 4 && snap.Steps != 8 && snap.Steps != 28 {
		snap.Steps = 8
	}
	if snap.OutputSize != 512 && snap.OutputSize != 768 {
		snap.OutputSize = 512
	}
	if snap.DurationSec < 5 || snap.DurationSec > 8 {
		snap.DurationSec = 5
	}
	loadCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	rawPart, _, err := loadAssetFilePart(loadCtx, d, task.WorkspaceID, snap.AssetID)
	if err != nil {
		return fmt.Errorf("加载商品母图失败: %w", err)
	}
	squarePNG, err := padImageToWhiteSquareWithDeps(loadCtx, d, rawPart.Data, snap.OutputSize)
	if err != nil {
		return err
	}
	launchTaskRunner(d, task.WorkspaceID, task.ID, 35*time.Minute, func(ctx context.Context) error {
		_, _, err := executeProduct360(ctx, d, task.WorkspaceID, task.UserID, task.ID, snap.ProductName, squarePNG, snap.Steps, snap.DurationSec, snap.OutputSize, snap.Lighting, snap.Direction, snap.Seed)
		return err
	})
	return nil
}

func retryImageTask(d *common.Deps, task *queue.Task) error {
	if strings.HasPrefix(task.SubMode, "i2i_") {
		return retryImageEditTask(d, task)
	}
	var snap struct {
		Prompt    string   `json:"prompt"`
		N         int      `json:"n"`
		Size      string   `json:"size"`
		Channel   string   `json:"channel"`
		LoRAID    string   `json:"lora_id"`
		LoRAScale *float64 `json:"lora_scale"`
		Seed      *int64   `json:"seed"`
	}
	raw, _ := json.Marshal(task.ParamsSnapshot)
	_ = json.Unmarshal(raw, &snap)
	if strings.TrimSpace(snap.Prompt) == "" {
		return fmt.Errorf("缺少提示词快照，请使用「复用参数」重新提交")
	}
	if snap.N <= 0 {
		snap.N = 1
	}
	if snap.Size == "" {
		snap.Size = "1024x1024"
	}
	if snap.Channel == "" {
		snap.Channel = "srvor_local"
	}
	pCtx, pCancel := context.WithTimeout(context.Background(), 5*time.Second)
	cleanPrompt, _, _ := resolvePromptMentions(pCtx, d, task.WorkspaceID, snap.Prompt)
	var loraCfg *srvor.LoRAConfig
	if snap.LoRAID != "" {
		loraCfg, _, _ = resolveLoRAConfig(d, snap.LoRAID, "t2i", snap.LoRAScale)
	}
	var extProv *srvor.ExternalProvider
	if snap.Channel == "image_std" || snap.Channel == "image_26" || snap.Channel == "image_async" {
		prov, found, err := loadExternalProvider(pCtx, d, task.WorkspaceID, snap.Channel)
		if err != nil || !found {
			pCancel()
			return fmt.Errorf("外部图像渠道 %s 未就绪", snap.Channel)
		}
		extProv = prov
	}
	pCancel()
	launchTaskRunner(d, task.WorkspaceID, task.ID, 15*time.Minute, func(ctx context.Context) error {
		_, err := executeImageGenerate(ctx, d, task.WorkspaceID, task.UserID, task.ID, cleanPrompt, snap.Size, snap.Channel, snap.N, snap.Seed, loraCfg, extProv)
		return err
	})
	return nil
}

func retryVideoTask(d *common.Deps, task *queue.Task) error {
	if task.SubMode == "grid_storyboard_compose" {
		return retryGridComposeTask(d, task)
	}
	if strings.HasPrefix(task.SubMode, "director_") {
		return retryDirectorTask(d, task)
	}
	var snap videoGenerateReq
	raw, _ := json.Marshal(task.ParamsSnapshot)
	_ = json.Unmarshal(raw, &snap)
	if strings.TrimSpace(snap.Prompt) == "" {
		return fmt.Errorf("缺少视频提示词快照，请使用「复用参数」重新提交")
	}
	h3Task := strings.ToLower(strings.TrimSpace(snap.Task))
	if h3Task == "" {
		h3Task = task.SubMode
	}
	if h3Task != "t2va" && h3Task != "fl2va" && h3Task != "ref2va" {
		return fmt.Errorf("该视频子模式(%s)暂不支持原地重跑，请复用参数重新提交", task.SubMode)
	}
	loadCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cleanPrompt, _, mentionParts := resolvePromptMentions(loadCtx, d, task.WorkspaceID, snap.Prompt)
	refParts := make([]srvor.FilePart, 0, len(snap.ReferenceAssetIDs)+len(mentionParts))
	for _, rid := range snap.ReferenceAssetIDs {
		if p, _, err := loadAssetFilePart(loadCtx, d, task.WorkspaceID, rid); err == nil {
			refParts = append(refParts, p)
		}
	}
	refParts = append(refParts, mentionParts...)
	var loraCfg *srvor.LoRAConfig
	if snap.LoRAID != "" && snap.TurboMode == "" {
		loraCfg, _, _ = resolveLoRAConfig(d, snap.LoRAID, "video", snap.LoRAScale)
	}
	var extProv *srvor.ExternalProvider
	if snap.Channel == "video_api" {
		if prov, found, err := loadExternalProvider(loadCtx, d, task.WorkspaceID, "video_api"); err == nil && found {
			extProv = prov
		}
	}
	h3Req := srvor.H3VideoRequest{
		Prompt: cleanPrompt, Task: h3Task, Duration: snap.DurationSec, FPS: snap.FPS,
		Width: snap.Width, Height: snap.Height, AspectRatio: snap.AspectRatio, ShortEdge: snap.ShortEdge,
		NumInferenceSteps: snap.NumInferenceSteps, FlowShift: snap.FlowShift, AudioFlowShift: snap.AudioFlowShift,
		SamplerMode: snap.SamplerMode, Seed: snap.Seed, NegativePrompt: snap.NegativePrompt,
		GenerateSound: snap.GenerateSound, InputImages: refParts, AudioReferenceURL: snap.AudioReferenceURL,
		TurboMode: snap.TurboMode, LoRA: loraCfg,
	}
	launchTaskRunner(d, task.WorkspaceID, task.ID, 35*time.Minute, func(ctx context.Context) error {
		_, _, err := runSingleVideoTask(ctx, d, task.WorkspaceID, task.UserID, task.ID, h3Req, extProv, snap.Channel == "gateway_async")
		return err
	})
	return nil
}

func retryUpscaleTask(d *common.Deps, task *queue.Task) error {
	var snap struct {
		AssetID          string `json:"asset_id"`
		TargetResolution string `json:"target_resolution"`
		KeyframeEnhance  bool   `json:"keyframe_enhance"`
		KeepFPS          *bool  `json:"keep_fps"`
	}
	raw, _ := json.Marshal(task.ParamsSnapshot)
	_ = json.Unmarshal(raw, &snap)
	if snap.AssetID == "" {
		return fmt.Errorf("缺少源视频 asset_id，无法重跑高清处理")
	}
	res := strings.ToLower(strings.TrimSpace(snap.TargetResolution))
	if res != "720p" && res != "1080p" && res != "4k" {
		res = "1080p"
	}
	loadCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	srcAbs, _, _, err := resolveAssetRecord(loadCtx, d, task.WorkspaceID, snap.AssetID)
	if err != nil {
		return err
	}
	launchTaskRunner(d, task.WorkspaceID, task.ID, 40*time.Minute, func(ctx context.Context) error {
		updateTaskProgress(ctx, d, task.WorkspaceID, task.ID, queue.StatusRunning, 20, 1, 2,
			fmt.Sprintf("正在重跑视频超分增强至 %s", strings.ToUpper(res)), "", "", nil)
		outRel := filepath.Join("assets", sanitizeForRel(task.WorkspaceID), "upscale_pending", fmt.Sprintf("hd_%s_%s.mp4", res, task.ID[len(task.ID)-6:]))
		outAbs, err := d.Storage.SafePath(outRel)
		if err != nil {
			return err
		}
		keepFPS := true
		if snap.KeepFPS != nil {
			keepFPS = *snap.KeepFPS
		}
		upRes, err := d.Media.Upscale(ctx, map[string]any{
			"input_path": srcAbs, "output_path": outAbs, "target_resolution": res, "keyframe_enhance": snap.KeyframeEnhance, "keep_fps": keepFPS,
		})
		if err != nil {
			return fmt.Errorf("视频高清增强失败: %w", err)
		}
		hdAsset, err := registerExistingFileAsset(ctx, d, task.WorkspaceID, task.UserID, "video", "upscale_pending",
			filepath.Base(outAbs), "video/mp4", task.ID, res, outRel, outAbs, 0, "", map[string]any{
				"task_id": task.ID, "target_resolution": res, "watermark_confirmed": false, "upscale_meta": upRes,
			})
		if err != nil {
			return err
		}
		var compareAsset *savedAsset
		if snap.KeyframeEnhance && d.SRVOR != nil {
			updateTaskProgress(ctx, d, task.WorkspaceID, task.ID, queue.StatusRunning, 80, 2, 2, "正在抽取关键帧进行 Qwen 2K 无损超分对比", "", hdAsset.ID, nil)
			compareAsset = runKeyframe2KCompare(ctx, d, task.WorkspaceID, task.UserID, task.ID, srcAbs)
		}
		resMap := map[string]any{
			"preview_asset": hdAsset, "keyframe_2k_compare": compareAsset, "target_resolution": res,
			"requires_confirmation": true, "upscale_detail": upRes,
		}
		if compareAsset != nil {
			resMap["keyframe_2k_url"] = fmt.Sprintf("/api/v1/assets/%s/download?inline=1", compareAsset.ID)
		}
		updateTaskProgress(ctx, d, task.WorkspaceID, task.ID, queue.StatusPendingReview, 100, 2, 2,
			"高清增强已完成，请播放预览并确认无水印以解锁正式下载", "", hdAsset.ID, resMap)
		return nil
	})
	return nil
}
