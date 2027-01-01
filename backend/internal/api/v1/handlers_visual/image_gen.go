package handlers_visual

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
)

type imageGenerateReq struct {
	Prompt         string   `json:"prompt"`
	NegativePrompt string   `json:"negative_prompt"`
	N              int      `json:"n"`
	AspectRatio    string   `json:"aspect_ratio"`
	Size           string   `json:"size"`
	Seed           *int64   `json:"seed"`
	LoRAID         string   `json:"lora_id"`
	LoRAName       string   `json:"lora_name"`
	LoRAScale      *float64 `json:"lora_scale"`
	Channel        string   `json:"channel"` // srvor_local | h3_image_4k | image_std | image_26 | image_async
	Sync           bool     `json:"sync"`
}

func handleImageGenerate(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		var req imageGenerateReq
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		mentionRes := resolvePromptMentionsDetailed(r.Context(), d, claims.WorkspaceID, req.Prompt, nil)
		cleanPrompt, refs, mentionParts := mentionRes.CleanPrompt, mentionRes.Refs, mentionRes.ImageParts
		if cleanPrompt == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "prompt 提示词不能为空")
			return
		}
		if req.N == 0 {
			req.N = 1
		}
		if req.N < 1 || req.N > 5 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "单次批量生成张数 n 必须为 1–5")
			return
		}
		channel := strings.ToLower(strings.TrimSpace(req.Channel))
		if channel == "" || channel == "z_image_turbo" || channel == "local" {
			channel = "srvor_local"
		}
		size := aspectRatioToPixels(req.AspectRatio, req.Size)

		loraKey := strings.TrimSpace(req.LoRAID)
		if loraKey == "" {
			loraKey = strings.TrimSpace(req.LoRAName)
		}
		var loraCfg *srvor.LoRAConfig
		if loraKey != "" && channel == "srvor_local" {
			var err error
			loraCfg, _, err = resolveLoRAConfig(d, loraKey, "t2i", req.LoRAScale)
			if err != nil {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
				return
			}
		}

		var extProv *srvor.ExternalProvider
		if channel == "image_std" || channel == "image_26" || channel == "image_async" {
			prov, found, err := loadExternalProvider(r.Context(), d, claims.WorkspaceID, channel)
			if err != nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
				return
			}
			if !found {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, fmt.Sprintf("尚未在 API 接入中配置并启用 %s 渠道", channel))
				return
			}
			extProv = prov
		}

		engineName := "srvor_local"
		if extProv != nil {
			engineName = "cloud_api"
		}
		// 当文生图提示词包含 @[character:...] / @[asset:...] 且成功加载了参考图字节时，自动路由至图生图引擎保留人物/素材一致性
		useRefEdit := len(mentionParts) > 0 && (channel == "srvor_local" || extProv != nil)
		selectedParts := mentionParts
		selectedMetas := make([]imageEditRefMeta, 0, min(4, len(mentionRes.Images)))
		for _, m := range mentionRes.Images {
			if m.FilePart == nil || len(m.FilePart.Data) == 0 {
				continue
			}
			meta := inspectEditRefMeta(r.Context(), d, claims.WorkspaceID, m.ID)
			meta.SlotIndex = len(selectedMetas) + 1
			selectedMetas = append(selectedMetas, meta)
			if len(selectedMetas) >= 4 {
				break
			}
		}
		if len(selectedParts) > 4 {
			selectedParts = selectedParts[:4]
		}
		subMode := "t2i_" + channel
		if useRefEdit {
			if extProv != nil {
				subMode = "i2i_" + channel
			} else {
				subMode = "i2i_qwen_edit"
				if loraKey != "" {
					loraCfg, _, _ = resolveLoRAConfig(d, loraKey, "i2i", req.LoRAScale)
				}
			}
		}
		task, err := createAsyncTask(r.Context(), d, &queue.Task{
			WorkspaceID:     claims.WorkspaceID,
			UserID:          claims.UserID,
			Module:          "image",
			SubMode:         subMode,
			Engine:          engineName,
			PricingKey:      "image",
			PricingQuantity: req.N,
			Title:           truncateRunes(cleanPrompt, 48),
			SegTotal:        req.N,
			Stage:           "排队等待图像推理",
			ParamsSnapshot: map[string]any{
				"prompt": req.Prompt, "negative_prompt": req.NegativePrompt, "n": req.N, "size": size,
				"aspect_ratio": req.AspectRatio, "channel": channel,
				"lora_id": loraKey, "lora_scale": req.LoRAScale, "seed": req.Seed, "mentions": refs,
			},
		})
		if err != nil {
			common.WriteTaskCreateError(w, err)
			return
		}

		runFn := func(ctx context.Context) ([]*savedAsset, error) {
			if useRefEdit {
				return executeImageEditWithOptions(ctx, d, claims.WorkspaceID, claims.UserID, task.ID, req.Prompt, cleanPrompt, size, channel, req.N, req.Seed, nil, nil, req.NegativePrompt, loraKey, loraCfg, extProv, selectedParts, selectedMetas, len(mentionParts), refs, nil, 6.0, 2.5, true, false, nil)
			}
			t2iPrompt := enhanceT2IExpressionPrompt(ctx, d, cleanPrompt)
			return executeImageGenerate(ctx, d, claims.WorkspaceID, claims.UserID, task.ID, t2iPrompt, size, channel, req.N, req.Seed, loraCfg, extProv)
		}
		if req.Sync {
			assets, err := runFn(r.Context())
			if err != nil {
				updateTaskProgress(r.Context(), d, claims.WorkspaceID, task.ID, queue.StatusFailed, 0, 0, req.N, "文生图失败", err.Error(), "", nil)
				common.Error(w, http.StatusBadGateway, common.CodeUpstream, err.Error())
				return
			}
			common.OK(w, map[string]any{"task_id": task.ID, "status": queue.StatusCompleted, "size": size, "channel": channel, "assets": assets})
			return
		}

		launchTaskRunner(d, claims.WorkspaceID, task.ID, 15*time.Minute, func(ctx context.Context) error {
			_, err := runFn(ctx)
			return err
		})
		common.OK(w, map[string]any{
			"task_id": task.ID, "status": task.Status, "size": size,
			"channel": channel, "n": req.N,
		})
	}
}

func executeImageGenerate(
	ctx context.Context, d *common.Deps, wsID, userID, taskID, prompt, size, channel string,
	n int, baseSeed *int64, loraCfg *srvor.LoRAConfig, extProv *srvor.ExternalProvider,
) ([]*savedAsset, error) {
	return executeImageGenerateWithResume(ctx, d, wsID, userID, taskID, prompt, size, channel, n, baseSeed, loraCfg, extProv, false)
}

func executeImageGenerateWithResume(
	ctx context.Context, d *common.Deps, wsID, userID, taskID, prompt, size, channel string,
	n int, baseSeed *int64, loraCfg *srvor.LoRAConfig, extProv *srvor.ExternalProvider, resume bool,
) ([]*savedAsset, error) {
	assets := make([]*savedAsset, 0, n)
	if resume {
		if existing := loadExistingSavedAssets(ctx, d, wsID, taskID); len(existing) > 0 {
			assets = append(assets, existing...)
		}
	}
	if extProv != nil {
		updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 5, len(assets), n, "开始图像推理", "", "", map[string]any{
			"assets": assets, "size": size, "channel": channel,
		})
	} else if len(assets) > 0 {
		updateTaskProgress(ctx, d, wsID, taskID, queue.StatusQueued, 5, len(assets), n, "已恢复已生成图像，等待图像推理槽位", "", "", map[string]any{
			"assets": assets, "size": size, "channel": channel,
		})
	}

	for i := len(assets); i < n; i++ {
		var seedPtr *int64
		if baseSeed != nil {
			s := *baseSeed + int64(i)
			seedPtr = &s
		}
		stage := fmt.Sprintf("正在生成第 %d/%d 张图像", i+1, n)
		inferCtx := ctx
		if extProv != nil {
			updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 10+(i*80)/n, i+1, n, stage, "", "", map[string]any{
				"assets": assets, "size": size, "channel": channel,
			})
		} else {
			inferCtx = attachVisualInferQueueHook(ctx, d, wsID, taskID, queue.StatusRunning, 10+(i*80)/n, i+1, n, stage)
		}

		imgStart := time.Now()
		rawBytes, err := generateSingleImage(inferCtx, d, prompt, size, channel, seedPtr, loraCfg, extProv)
		imgEnd := time.Now()
		imgDurMs := max(int64(1), imgEnd.Sub(imgStart).Milliseconds())
		if err != nil {
			if errors.Is(err, context.Canceled) || queue.IsTransientInfraError(err.Error()) || (d != nil && d.Queue != nil && d.Queue.IsShuttingDown()) {
				return nil, err
			}
			if len(assets) > 0 {
				if d != nil && d.Points != nil {
					_, _ = d.Points.RefundPartialForTask(ctx, userID, wsID, taskID, n-len(assets), fmt.Sprintf("批量文生图部分失败退还 %d 张积分", n-len(assets)))
				}
				updateTaskProgress(ctx, d, wsID, taskID, queue.StatusCompleted, 100, len(assets), n,
					fmt.Sprintf("已生成 %d/%d 张图像（其余 %d 张失败已退还积分）", len(assets), n, n-len(assets)), err.Error(), assets[0].ID, map[string]any{
						"assets": assets, "size": size, "channel": channel, "failed_count": n - len(assets),
					})
				return assets, nil
			}
			return nil, err
		}
		fname := fmt.Sprintf("img_%s_%02d.png", taskID[len(taskID)-6:], i+1)
		saved, err := saveAndRegisterAsset(ctx, d, wsID, userID, "image", "gen_image", fname, "image/png", taskID, "t2i", rawBytes, map[string]any{
			"task_id": taskID, "channel": channel, "size": size, "prompt": prompt, "index": i + 1,
			"generation_started_at": imgStart, "generation_finished_at": imgEnd, "generation_duration_ms": imgDurMs,
		})
		if err == nil && saved != nil {
			saved.GenerationStartedAt = &imgStart
			saved.GenerationFinishedAt = &imgEnd
			saved.GenerationDurationMs = imgDurMs
		}
		if err != nil {
			if len(assets) > 0 {
				if d != nil && d.Points != nil {
					_, _ = d.Points.RefundPartialForTask(ctx, userID, wsID, taskID, n-len(assets), fmt.Sprintf("批量文生图入库失败退还 %d 张积分", n-len(assets)))
				}
				updateTaskProgress(ctx, d, wsID, taskID, queue.StatusCompleted, 100, len(assets), n,
					fmt.Sprintf("已生成 %d/%d 张图像（其余 %d 张失败已退还积分）", len(assets), n, n-len(assets)), err.Error(), assets[0].ID, map[string]any{
						"assets": assets, "size": size, "channel": channel, "failed_count": n - len(assets),
					})
				return assets, nil
			}
			return nil, err
		}
		assets = append(assets, saved)
		updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 10+((i+1)*80)/n, i+1, n, fmt.Sprintf("已完成第 %d/%d 张图像", i+1, n), "", saved.ID, map[string]any{
			"assets": assets, "size": size, "channel": channel,
		})
	}
	firstID := ""
	if len(assets) > 0 {
		firstID = assets[0].ID
	}
	updateTaskProgress(ctx, d, wsID, taskID, queue.StatusCompleted, 100, n, n, "图像生成完成", "", firstID, map[string]any{
		"assets": assets, "size": size, "channel": channel,
	})
	return assets, nil
}
