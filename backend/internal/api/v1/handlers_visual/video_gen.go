package handlers_visual

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
)

type videoGenerateReq struct {
	Prompt            string   `json:"prompt"`
	Task              string   `json:"task"` // t2va | fl2va | ref2va (兼容 t2v | i2v | fl2v | r2v)
	Mode              string   `json:"mode"`
	DurationSec       int      `json:"duration_sec"`
	Duration          int      `json:"duration"`
	FPS               int      `json:"fps"`
	Width             int      `json:"width"`
	Height            int      `json:"height"`
	AspectRatio       string   `json:"aspect_ratio"`
	ShortEdge         int      `json:"short_edge"`
	NumInferenceSteps int      `json:"num_inference_steps"`
	FlowShift         float64  `json:"flow_shift"`
	AudioFlowShift    float64  `json:"audio_flow_shift"`
	SamplerMode       string   `json:"sampler_mode"`
	Seed              *int64   `json:"seed"`
	NegativePrompt    string   `json:"negative_prompt"`
	GenerateSound     *bool    `json:"generate_sound"`
	TurboMode         string   `json:"turbo_mode"` // "" | fl2v_turbo4 | ref2v_turbo8
	LoRAID            string   `json:"lora_id"`
	LoRAScale         *float64 `json:"lora_scale"`
	ReferenceAssetIDs []string `json:"reference_asset_ids"`
	ReferenceFitMode  string   `json:"reference_fit_mode"`
	AudioReferenceURL string   `json:"audio_reference_url"`
	Channel           string   `json:"channel"` // srvor_local | gateway_async | video_api
	UseGatewayAsync   bool     `json:"use_gateway_async"`
	Sync              bool     `json:"sync"`
}

func normalizeH3Task(rawTask, rawMode string, refCount int) (string, error) {
	t := strings.ToLower(strings.TrimSpace(rawTask))
	if t == "" {
		t = strings.ToLower(strings.TrimSpace(rawMode))
	}
	switch t {
	case "", "auto":
		if refCount == 0 {
			return "t2va", nil
		}
		if refCount <= 2 {
			return "fl2va", nil
		}
		return "ref2va", nil
	case "fast_t2v", "fast_t2va", "turbo_t2v":
		return "fast_t2v", nil
	case "t2va", "t2v":
		return "t2va", nil
	case "fl2va", "fl2v", "i2v", "i2va":
		return "fl2va", nil
	case "ref2va", "r2v", "ref2v":
		return "ref2va", nil
	default:
		return "", fmt.Errorf("不支持的视频生成模式: %s（支持 fast_t2v/t2va/fl2va/ref2va）", t)
	}
}

func resolveH3TurboAndSteps(h3Task, rawTurbo string, rawSteps int, hasCustomLoRA bool) (string, int) {
	norm := strings.ToLower(strings.TrimSpace(rawTurbo))
	explicitNoTurbo := false
	switch norm {
	case "fl2v_turbo4", "fl2v_4step", "turbo_4", "turbo4":
		norm = "fl2v_turbo4"
	case "fl2v_turbo8", "fl2v_8step", "h3-turbo8-fl2v-v12":
		norm = "fl2v_turbo8"
	case "ref2v_turbo8", "ref2v_8step", "turbo_8", "turbo8", "h3-turbo8-ref2v-v11":
		norm = "ref2v_turbo8"
	case "pika_4step", "fl2v_pika4", "h3-pika-flex-4step-lite":
		norm = "pika_4step"
	case "none", "off", "standard", "std", "std_21", "std_25", "std_28":
		explicitNoTurbo = true
		norm = ""
	}
	steps := rawSteps
	switch h3Task {
	case "fast_t2v":
		return "fl2v_turbo4", 5
	case "t2va":
		if norm != "" && steps > 0 && steps <= 9 {
			steps = 25
		}
		if steps <= 0 {
			steps = 25
		}
		return "", steps
	case "fl2va":
		if explicitNoTurbo || hasCustomLoRA || (norm == "" && steps > 9) {
			if steps <= 0 {
				steps = 25
			}
			return "", steps
		}
		// 显式选择 fl2v_turbo8 / fl2v_8step 或 8 步档时不再被劫持降级为 5 步 Turbo4
		if norm == "fl2v_turbo8" || norm == "ref2v_turbo8" {
			return "fl2v_turbo8", 9
		}
		if norm == "pika_4step" {
			return "pika_4step", 5
		}
		return "fl2v_turbo4", 5
	case "ref2va":
		if explicitNoTurbo || hasCustomLoRA || (norm == "" && steps > 9) {
			if steps <= 0 {
				steps = 25
			}
			return "", steps
		}
		return "ref2v_turbo8", 9
	default:
		return norm, steps
	}
}

func normalizeVideoShortEdge(h3Task string, shortEdge, width, height int) (int, error) {
	if width > 0 && height > 0 {
		return shortEdge, nil
	}
	if shortEdge < 0 || shortEdge > 1080 {
		return 0, fmt.Errorf("short_edge 须在 320–1080 之间（预览档推荐 512/544，标准档 768）")
	}
	if shortEdge > 0 && shortEdge < 320 {
		return 0, fmt.Errorf("short_edge=%d 过小，预览档至少支持 320（推荐 512/544）", shortEdge)
	}
	if shortEdge == 0 && h3Task == "fast_t2v" {
		return 544, nil
	}
	return shortEdge, nil
}

func handleVideoGenerate(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		var req videoGenerateReq
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		slots := &promptMentionSlots{ImageIDs: req.ReferenceAssetIDs}
		promptRes := resolvePromptMentionsDetailed(r.Context(), d, claims.WorkspaceID, req.Prompt, slots)
		cleanPrompt := promptRes.CleanPrompt
		if cleanPrompt == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "视频提示词 prompt 不能为空")
			return
		}
		refParts := make([]srvor.FilePart, 0, len(req.ReferenceAssetIDs)+len(promptRes.ImageParts))
		seenAssetIDs := map[string]bool{}
		var extraCharDescs []string
		for _, aid := range req.ReferenceAssetIDs {
			aid = strings.TrimSpace(aid)
			if aid == "" || seenAssetIDs[aid] {
				continue
			}
			// 接入 loadRefAssetOrCharacter，打通工作空间角色库直连视频参考
			fp, desc, err := loadRefAssetOrCharacter(r.Context(), d, claims.WorkspaceID, aid)
			if err != nil {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
				return
			}
			refParts = append(refParts, fp)
			seenAssetIDs[aid] = true
			if desc != "" && !strings.Contains(cleanPrompt, desc) {
				extraCharDescs = append(extraCharDescs, desc)
			}
		}
		for _, imgRef := range promptRes.Images {
			if imgRef.ID != "" && seenAssetIDs[imgRef.ID] {
				continue
			}
			if imgRef.FilePart != nil && len(imgRef.FilePart.Data) > 0 {
				refParts = append(refParts, *imgRef.FilePart)
				if imgRef.ID != "" {
					seenAssetIDs[imgRef.ID] = true
				}
			} else if imgRef.ID != "" {
				if fp, desc, err := loadRefAssetOrCharacter(r.Context(), d, claims.WorkspaceID, imgRef.ID); err == nil {
					refParts = append(refParts, fp)
					seenAssetIDs[imgRef.ID] = true
					if desc != "" && !strings.Contains(cleanPrompt, desc) {
						extraCharDescs = append(extraCharDescs, desc)
					}
				}
			}
		}
		if len(extraCharDescs) > 0 {
			cleanPrompt = cleanPrompt + " " + strings.Join(extraCharDescs, "；")
		}
		if len(refParts) > 9 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "多图参考视频最多支持 9 张参考图")
			return
		}

		h3Task, err := normalizeH3Task(req.Task, req.Mode, len(refParts))
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			return
		}
		if h3Task != "t2va" && h3Task != "fast_t2v" && len(refParts) == 0 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, fmt.Sprintf("%s 模式至少需要 1 张参考图", h3Task))
			return
		}
		dur := req.DurationSec
		if dur <= 0 {
			dur = req.Duration
		}
		if dur <= 0 {
			dur = 6
		}
		channel := strings.ToLower(strings.TrimSpace(req.Channel))
		if channel == "" {
			channel = "srvor_local"
		}
		if channel == "srvor_local" && dur > 10 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "本地 MiniMax-H3 单段视频时长上限为 10 秒")
			return
		}
		if h3Task == "fast_t2v" && channel == "video_api" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "fast_t2v 极速模式仅支持本机 Z-Image-Turbo + MiniMax-H3")
			return
		}
		shortEdge, err := normalizeVideoShortEdge(h3Task, req.ShortEdge, req.Width, req.Height)
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			return
		}

		// 按 task 默认推荐/补全对应 Turbo 步数与兼容性校准
		hasCustomLoRA := strings.TrimSpace(req.LoRAID) != ""
		effectiveTurbo, effectiveSteps := resolveH3TurboAndSteps(h3Task, req.TurboMode, req.NumInferenceSteps, hasCustomLoRA)

		var loraCfg *srvor.LoRAConfig
		if strings.TrimSpace(req.LoRAID) != "" && effectiveTurbo == "" {
			loraCfg, _, err = resolveLoRAConfig(d, req.LoRAID, "video", req.LoRAScale)
			if err != nil {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
				return
			}
		}

		var extProv *srvor.ExternalProvider
		if channel == "video_api" {
			prov, found, pErr := loadExternalProvider(r.Context(), d, claims.WorkspaceID, "video_api")
			if pErr != nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, pErr.Error())
				return
			}
			if !found {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "尚未配置外部视频 API 渠道 (video_api)")
				return
			}
			extProv = prov
		}

		samplerMode := strings.ToLower(strings.TrimSpace(req.SamplerMode))
		if samplerMode != "euler" && samplerMode != "res_multistep" {
			samplerMode = "res_multistep"
		}
		h3Req := srvor.H3VideoRequest{
			Prompt:            cleanPrompt,
			Task:              h3Task,
			Duration:          dur,
			FPS:               req.FPS,
			Width:             req.Width,
			Height:            req.Height,
			AspectRatio:       req.AspectRatio,
			ShortEdge:         shortEdge,
			NumInferenceSteps: effectiveSteps,
			FlowShift:         req.FlowShift,
			AudioFlowShift:    req.AudioFlowShift,
			SamplerMode:       samplerMode,
			Seed:              req.Seed,
			NegativePrompt:    req.NegativePrompt,
			GenerateSound:     req.GenerateSound,
			InputImages:       refParts,
			AudioReferenceURL: req.AudioReferenceURL,
			TurboMode:         effectiveTurbo,
			LoRA:              loraCfg,
		}
		engine := "srvor_local"
		if extProv != nil {
			engine = "cloud_api"
		}
		segTotal := 1
		initStage := "排队等待视频推理"
		if h3Task == "fast_t2v" {
			segTotal = 2
			initStage = "排队等待极速文生首帧与合成"
		}
		task, err := createAsyncTask(r.Context(), d, &queue.Task{
			WorkspaceID:     claims.WorkspaceID,
			UserID:          claims.UserID,
			Module:          "video",
			SubMode:         h3Task,
			Engine:          engine,
			PricingKey:      "video",
			PricingQuantity: 1,
			Title:           "视频生成 · " + truncateRunes(cleanPrompt, 42),
			SegTotal:        segTotal,
			Stage:           initStage,
			ParamsSnapshot: map[string]any{
				"prompt": req.Prompt, "task": h3Task, "duration_sec": dur, "channel": channel,
				"aspect_ratio": req.AspectRatio, "width": req.Width, "height": req.Height, "short_edge": shortEdge,
				"fps": req.FPS, "num_inference_steps": effectiveSteps, "sampler_mode": samplerMode,
				"flow_shift": req.FlowShift, "audio_flow_shift": req.AudioFlowShift,
				"negative_prompt": req.NegativePrompt, "generate_sound": req.GenerateSound, "seed": req.Seed,
				"turbo_mode": effectiveTurbo, "lora_id": req.LoRAID, "lora_scale": req.LoRAScale,
				"reference_asset_ids": req.ReferenceAssetIDs,
				"reference_fit_mode":  normalizeVideoRefFitMode(req.ReferenceFitMode),
				"audio_reference_url": req.AudioReferenceURL, "mentions": promptRes.Refs,
			},
		})
		if err != nil {
			common.WriteTaskCreateError(w, err)
			return
		}

		useGwAsync := req.UseGatewayAsync || channel == "gateway_async"
		fitMode := normalizeVideoRefFitMode(req.ReferenceFitMode)
		var fastKeyframe *savedAsset
		runFn := func(ctx context.Context) (*savedAsset, map[string]any, error) {
			if h3Task == "fast_t2v" {
				kf, asset, diag, runErr := runFastT2VVideoTaskWithFitMode(ctx, d, claims.WorkspaceID, claims.UserID, task.ID, h3Req, useGwAsync, "", fitMode)
				fastKeyframe = kf
				return asset, diag, runErr
			}
			return runSingleVideoTaskWithFitMode(ctx, d, claims.WorkspaceID, claims.UserID, task.ID, h3Req, extProv, useGwAsync, fitMode)
		}
		if req.Sync {
			asset, diag, err := runFn(r.Context())
			if err != nil {
				updateTaskProgress(r.Context(), d, claims.WorkspaceID, task.ID, queue.StatusFailed, 0, 0, segTotal, "视频生成失败", err.Error(), "", nil)
				common.Error(w, http.StatusBadGateway, common.CodeUpstream, err.Error())
				return
			}
			respData := map[string]any{
				"task_id": task.ID, "status": queue.StatusCompleted, "task_mode": h3Task,
				"short_edge": shortEdge, "turbo_mode": effectiveTurbo, "num_inference_steps": effectiveSteps,
				"asset": asset, "diagnostics": diag,
			}
			if fastKeyframe != nil {
				respData["keyframe_asset"] = fastKeyframe
				respData["keyframe_preview_url"] = fastKeyframe.SignedURL
			}
			common.OK(w, respData)
			return
		}
		launchTaskRunner(d, claims.WorkspaceID, task.ID, 35*time.Minute, func(ctx context.Context) error {
			_, _, err := runFn(ctx)
			return err
		})
		common.OK(w, map[string]any{
			"task_id": task.ID, "status": task.Status, "task_mode": h3Task,
			"duration_sec": dur, "short_edge": shortEdge,
			"turbo_mode": effectiveTurbo, "num_inference_steps": effectiveSteps,
		})
	}
}

// runFastT2VVideoTask 执行极速文生链路：Z-Image-Turbo 首帧生成与注册 -> SSE 推送预览 -> MiniMax-H3 fl2va+turbo4(5步) 合成。
func runFastT2VVideoTask(
	ctx context.Context, d *common.Deps, wsID, userID, taskID string,
	baseReq srvor.H3VideoRequest, useGatewayAsync bool,
) (*savedAsset, *savedAsset, map[string]any, error) {
	return runFastT2VVideoTaskWithKeyframe(ctx, d, wsID, userID, taskID, baseReq, useGatewayAsync, "")
}

func runFastT2VVideoTaskWithKeyframe(
	ctx context.Context, d *common.Deps, wsID, userID, taskID string,
	baseReq srvor.H3VideoRequest, useGatewayAsync bool, reuseKeyframeAssetID string,
) (*savedAsset, *savedAsset, map[string]any, error) {
	return runFastT2VVideoTaskWithFitMode(ctx, d, wsID, userID, taskID, baseReq, useGatewayAsync, reuseKeyframeAssetID, videoRefFitAuto)
}

func runFastT2VVideoTaskWithFitMode(
	ctx context.Context, d *common.Deps, wsID, userID, taskID string,
	baseReq srvor.H3VideoRequest, useGatewayAsync bool, reuseKeyframeAssetID, fitMode string,
) (*savedAsset, *savedAsset, map[string]any, error) {
	if d == nil || d.SRVOR == nil {
		return nil, nil, nil, fmt.Errorf("SRVOR 推理客户端未初始化")
	}
	shortID := taskID
	if len(shortID) > 6 {
		shortID = shortID[len(shortID)-6:]
	}
	aspectRatio := strings.TrimSpace(baseReq.AspectRatio)
	if aspectRatio == "" {
		aspectRatio = "16:9"
	}

	var kfAsset *savedAsset
	var kfBytes []byte
	if strings.TrimSpace(reuseKeyframeAssetID) != "" {
		if fp, _, rErr := loadAssetFilePart(ctx, d, wsID, reuseKeyframeAssetID); rErr == nil && len(fp.Data) > 0 {
			kfBytes = fp.Data
			kfAsset = &savedAsset{
				ID:        reuseKeyframeAssetID,
				AssetType: "image",
				Filename:  fp.Filename,
				SignedURL: fmt.Sprintf("/api/v1/assets/%s/download?inline=1", reuseKeyframeAssetID),
			}
		}
	}
	if kfAsset == nil {
		kfSize := aspectRatioToPixels(aspectRatio, "")
		kfCtx := attachVisualInferQueueHook(ctx, d, wsID, taskID, queue.StatusRunning, 10, 1, 2, "正在调用 Z-Image-Turbo 生成首帧")
		imgResp, err := d.SRVOR.GenerateZImage(kfCtx, srvor.ZImageRequest{
			Model:             "Z-Image-Turbo",
			Prompt:            baseReq.Prompt,
			N:                 1,
			Size:              kfSize,
			NumInferenceSteps: 9,
			GuidanceScale:     0.0,
			Seed:              baseReq.Seed,
			ResponseFormat:    "b64_json",
			OutputFormat:      "png",
		})
		if err != nil {
			return nil, nil, nil, fmt.Errorf("Z-Image-Turbo 生成首帧失败: %w", err)
		}
		var errParse error
		kfBytes, errParse = extractFirstImageBytes(ctx, imgResp)
		if errParse != nil {
			return nil, nil, nil, fmt.Errorf("解析首帧图像失败: %w", errParse)
		}
		kfAsset, err = saveAndRegisterAsset(ctx, d, wsID, userID, "image", "fast_t2v_keyframe",
			fmt.Sprintf("fast_t2v_%s_kf.png", shortID), "image/png", taskID, "keyframe", kfBytes, map[string]any{
				"task_id": taskID, "mode": "fast_t2v", "aspect_ratio": aspectRatio, "size": kfSize,
			})
		if err != nil {
			return nil, nil, nil, err
		}
	}

	kfResult := map[string]any{
		"stage_key":            "keyframe_ready",
		"keyframe_asset":       kfAsset,
		"keyframe_asset_id":    kfAsset.ID,
		"keyframe_preview_url": kfAsset.SignedURL,
		"first_frame_asset_id": kfAsset.ID,
		"first_frame_url":      kfAsset.SignedURL,
		"preview_url":          kfAsset.SignedURL,
		"short_edge":           baseReq.ShortEdge,
	}
	kfStage := "首帧已生成"
	if strings.TrimSpace(reuseKeyframeAssetID) != "" {
		kfStage = "已复用断点首帧"
	}
	updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 35, 1, 2, kfStage, "", "", kfResult)

	h3Req := baseReq
	h3Req.Task = "fl2va"
	h3Req.TurboMode = "fl2v_turbo4"
	h3Req.NumInferenceSteps = 5
	inputs := make([]srvor.FilePart, 0, 2)
	inputs = append(inputs, srvor.FilePart{Filename: kfAsset.Filename, Data: kfBytes})
	if len(baseReq.InputImages) > 0 {
		adaptedTail, _ := adaptVideoReferenceImages(ctx, d, "fl2va", fitMode, aspectRatio, baseReq.Width, baseReq.Height, baseReq.ShortEdge, []srvor.FilePart{baseReq.InputImages[0]}, nil, nil)
		inputs = append(inputs, adaptedTail[0])
	}
	h3Req.InputImages = inputs

	updateTaskProgress(ctx, d, wsID, taskID, queue.StatusQueued, 45, 2, 2, "首帧已生成 · 提交 MiniMax-H3 队列等待中", "", "", kfResult)

	var mp4Bytes []byte
	diag := map[string]any{}
	if useGatewayAsync && d.Config != nil && d.Config.SRVOR.GatewayURL != "" {
		b, meta, gErr := callSRVORGatewayVideoTask(ctx, d, wsID, taskID, h3Req)
		if gErr != nil {
			return kfAsset, nil, nil, gErr
		}
		mp4Bytes, diag = b, meta
	} else {
		hookCtx := attachH3QueueTimingHook(ctx, d, wsID, taskID, 50, 2, 2, "首帧已生成 · MiniMax-H3 极速合成视频中")
		res, vErr := d.SRVOR.GenerateH3VideoSync(hookCtx, h3Req)
		if vErr != nil {
			return kfAsset, nil, nil, vErr
		}
		mp4Bytes = res.MP4Bytes
		diag = map[string]any{
			"inference_time_s": res.InferenceTimeS,
			"peak_memory_mb":   res.PeakMemoryMB,
			"request_id":       res.RequestID,
		}
	}

	updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 90, 2, 2, "正在保存极速文生 MP4 成片", "", "", kfResult)
	fname := fmt.Sprintf("video_%s.mp4", shortID)
	asset, err := saveAndRegisterAsset(ctx, d, wsID, userID, "video", "gen_video", fname, "video/mp4", taskID, "fast_t2v", mp4Bytes, map[string]any{
		"task_id": taskID, "mode": "fast_t2v", "h3_task": "fl2va", "turbo_mode": "fl2v_turbo4",
		"duration": h3Req.Duration, "short_edge": h3Req.ShortEdge, "keyframe_asset_id": kfAsset.ID, "diagnostics": diag,
	})
	if err != nil {
		return kfAsset, nil, nil, err
	}
	finalPayload := map[string]any{
		"asset":                asset,
		"keyframe_asset":       kfAsset,
		"keyframe_asset_id":    kfAsset.ID,
		"keyframe_preview_url": kfAsset.SignedURL,
		"first_frame_url":      kfAsset.SignedURL,
		"fast_t2v":             true,
		"short_edge":           h3Req.ShortEdge,
		"turbo_mode":           "fl2v_turbo4",
		"num_inference_steps":  5,
		"diagnostics":          diag,
	}
	updateTaskProgress(ctx, d, wsID, taskID, queue.StatusCompleted, 100, 2, 2, "极速文生视频完成", "", asset.ID, finalPayload)
	return kfAsset, asset, diag, nil
}
