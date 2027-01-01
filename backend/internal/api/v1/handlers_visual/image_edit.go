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

type imageEditReq struct {
	Prompt            string   `json:"prompt"`
	Channel           string   `json:"channel"`
	ReferenceAssetIDs []string `json:"reference_asset_ids"`
	ImagesBase64      []string `json:"images_base64"`
	Mask              string   `json:"mask"`
	MaskAssetID       string   `json:"mask_asset_id"`
	FeatherPX         *float64 `json:"feather_px"`
	MinMAD            *float64 `json:"min_mad"`
	PreserveOutside   *bool    `json:"preserve_outside"`
	N                 int      `json:"n"`
	Size              string   `json:"size"`
	AspectRatio       string   `json:"aspect_ratio"`
	Seed              *int64   `json:"seed"`
	NumInferenceSteps *int     `json:"num_inference_steps"`
	GuidanceScale     *float64 `json:"guidance_scale"`
	NegativePrompt    string   `json:"negative_prompt"`
	LoRAID            string   `json:"lora_id"`
	LoRAName          string   `json:"lora_name"`
	LoRAScale         *float64 `json:"lora_scale"`
	CraftItemIDs      []string `json:"craft_item_ids"`
	Sync              bool     `json:"sync"`
}

// loadRefAssetOrCharacter 加载参考图：优先查 media_assets，未命中时自动回退查 character_catalog（兼容 12 角色库直接跳转）。
func loadRefAssetOrCharacter(ctx context.Context, d *common.Deps, wsID, refID string) (srvor.FilePart, string, error) {
	if fp, _, err := loadAssetFilePart(ctx, d, wsID, refID); err == nil && len(fp.Data) > 0 {
		return fp, "", nil
	}
	if fp, desc, err := loadCharacterImageAndDesc(ctx, d, wsID, refID); err == nil && len(fp.Data) > 0 {
		return fp, desc, nil
	}
	return srvor.FilePart{}, "", fmt.Errorf("未找到工作空间内资产或角色参考图: %s", refID)
}

func handleImageEdit(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		var req imageEditReq
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		mentionRes := resolvePromptMentionsDetailed(r.Context(), d, claims.WorkspaceID, req.Prompt, nil)
		cleanPrompt, refs := mentionRes.CleanPrompt, mentionRes.Refs
		if cleanPrompt == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "编辑提示词 prompt 不能为空")
			return
		}

		// 聚合全部参考图：显式 asset_id（兼容角色库 ID）+ base64 + @character/@asset/@image 解析图，按 ID 去重并限制 1–9 张
		allParts := make([]srvor.FilePart, 0, len(req.ReferenceAssetIDs)+len(req.ImagesBase64)+len(mentionRes.Images))
		allMetas := make([]imageEditRefMeta, 0, len(req.ReferenceAssetIDs)+len(req.ImagesBase64)+len(mentionRes.Images))
		seenRefIDs := map[string]bool{}
		var extraCharDescs []string
		for _, aid := range req.ReferenceAssetIDs {
			aid = strings.TrimSpace(aid)
			if aid == "" || seenRefIDs[aid] {
				continue
			}
			seenRefIDs[aid] = true
			fp, desc, err := loadRefAssetOrCharacter(r.Context(), d, claims.WorkspaceID, aid)
			if err != nil {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
				return
			}
			meta := inspectEditRefMeta(r.Context(), d, claims.WorkspaceID, aid)
			meta.SlotIndex = len(allParts) + 1
			allParts = append(allParts, fp)
			allMetas = append(allMetas, meta)
			if desc != "" {
				extraCharDescs = append(extraCharDescs, desc)
			}
		}
		for idx, b64 := range req.ImagesBase64 {
			raw, err := decodeBase64Payload(b64)
			if err != nil || len(raw) == 0 {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, fmt.Sprintf("第 %d 张 Base64 参考图解码失败", idx+1))
				return
			}
			allParts = append(allParts, srvor.FilePart{Filename: fmt.Sprintf("upload_%d.png", idx+1), Data: raw})
			allMetas = append(allMetas, imageEditRefMeta{SlotIndex: len(allParts), Role: "subject"})
		}
		for _, m := range mentionRes.Images {
			if m.FilePart == nil || len(m.FilePart.Data) == 0 {
				continue
			}
			if m.ID != "" && seenRefIDs[m.ID] {
				continue
			}
			if m.ID != "" {
				seenRefIDs[m.ID] = true
			}
			meta := inspectEditRefMeta(r.Context(), d, claims.WorkspaceID, m.ID)
			meta.SlotIndex = len(allParts) + 1
			allParts = append(allParts, *m.FilePart)
			allMetas = append(allMetas, meta)
		}
		if len(extraCharDescs) > 0 && !hasAnyPoseRef(allMetas) {
			cleanPrompt = cleanPrompt + "，" + strings.Join(extraCharDescs, "；")
		}

		channel := strings.ToLower(strings.TrimSpace(req.Channel))
		if channel == "" || channel == "qwen_image_edit" || channel == "local" {
			channel = "srvor_local"
		}
		var extProv *srvor.ExternalProvider
		if channel == "image_std" || channel == "image_26" || channel == "image_async" {
			prov, found, pErr := loadExternalProvider(r.Context(), d, claims.WorkspaceID, channel)
			if pErr != nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, pErr.Error())
				return
			}
			if !found {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, fmt.Sprintf("尚未在 API 接入中配置并启用 %s 渠道", channel))
				return
			}
			extProv = prov
		}
		if extProv == nil && (len(allParts) == 0 || len(allParts) > 9) {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, fmt.Sprintf("参考图总数须为 1–9 张，当前为 %d 张", len(allParts)))
			return
		}
		if extProv != nil && len(allParts) > 9 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, fmt.Sprintf("参考图总数须不超过 9 张，当前为 %d 张", len(allParts)))
			return
		}

		if req.N == 0 {
			req.N = 1
		}
		if req.N < 1 || req.N > 5 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "编辑输出张数 n 必须为 1–5")
			return
		}

		loraKey := strings.TrimSpace(req.LoRAID)
		if loraKey == "" {
			loraKey = strings.TrimSpace(req.LoRAName)
		}
		var loraCfg *srvor.LoRAConfig
		if loraKey != "" && extProv == nil {
			var err error
			loraCfg, _, err = resolveLoRAConfig(d, loraKey, "i2i", req.LoRAScale)
			if err != nil {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
				return
			}
		}

		// Qwen-Image-Edit-2511 (:29105) 最多接收前 4 张参考图传 image 字段
		selectedParts := allParts
		selectedMetas := allMetas
		if len(selectedParts) > 4 {
			selectedParts = selectedParts[:4]
			selectedMetas = selectedMetas[:4]
		}
		maskBytes, mErr := resolveMaskBytes(r.Context(), d, claims.WorkspaceID, req.MaskAssetID, req.Mask)
		if mErr != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, mErr.Error())
			return
		}
		featherPX := 10.0
		if req.FeatherPX != nil {
			featherPX = *req.FeatherPX
		}
		minMAD := 2.5
		if req.MinMAD != nil {
			minMAD = *req.MinMAD
		}
		preserveOutside := true
		if req.PreserveOutside != nil {
			preserveOutside = *req.PreserveOutside
		}
		if len(maskBytes) > 0 {
			if channel == "image_async" {
				common.Error(w, http.StatusUnprocessableEntity, common.CodeBadRequest, "当前异步图片渠道未接入蒙版字段，请选择同步图片服务或使用本机 Qwen-Image-Edit")
				return
			}
			if len(allParts) == 0 {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "使用局部遮罩重绘必须提供第一张参考图")
				return
			}
			if _, _, vErr := validateImageEditMask(maskBytes, allParts[0].Data); vErr != nil {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, vErr.Error())
				return
			}
			if extProv == nil && preserveOutside && d.Media == nil {
				common.Error(w, http.StatusServiceUnavailable, common.CodeInternal, "媒体处理服务未初始化，无法执行局部遮罩预处理与合成")
				return
			}
		}

		size := strings.TrimSpace(req.Size)
		if len(maskBytes) > 0 && extProv == nil && len(allParts) > 0 {
			// 本地遮罩重绘忽略外层弹窗默认 aspect_ratio，严格保持第一张参考图原始宽高比
			if size == "" || strings.EqualFold(size, "auto") || !isSameAspectSize(size, allParts[0].Data) {
				size = computePreserveAspectSize(allParts[0].Data)
			}
		} else if size == "" && strings.TrimSpace(req.AspectRatio) != "" {
			size = aspectRatioToPixels(req.AspectRatio, "")
		}
		if size == "" {
			size = "auto"
		}

		engineName := "srvor_local"
		subMode := "i2i_qwen_edit"
		if len(maskBytes) > 0 && extProv == nil {
			subMode = "i2i_qwen_mask"
		}
		if extProv != nil {
			engineName = "cloud_api"
			subMode = "i2i_" + channel
		}
		task, err := createAsyncTask(r.Context(), d, &queue.Task{
			WorkspaceID:     claims.WorkspaceID,
			UserID:          claims.UserID,
			Module:          "image",
			SubMode:         subMode,
			Engine:          engineName,
			PricingKey:      "image",
			PricingQuantity: req.N,
			Title:           "图生图 · " + truncateRunes(cleanPrompt, 40),
			SegTotal:        req.N,
			Stage:           "排队等待多图参考编辑",
			ParamsSnapshot: map[string]any{
				"prompt": req.Prompt, "channel": channel, "reference_asset_ids": req.ReferenceAssetIDs,
				"ref_count": len(allParts), "model_ref_count": len(selectedParts),
				"has_mask": len(maskBytes) > 0, "mask_asset_id": req.MaskAssetID,
				"feather_px": featherPX, "preserve_outside": preserveOutside,
				"size": size, "aspect_ratio": req.AspectRatio, "n": req.N,
				"negative_prompt": req.NegativePrompt, "num_inference_steps": req.NumInferenceSteps,
				"guidance_scale": req.GuidanceScale, "lora_id": loraKey, "lora_scale": req.LoRAScale,
				"craft_item_ids": req.CraftItemIDs, "seed": req.Seed, "mentions": refs,
			},
		})
		if err != nil {
			common.WriteTaskCreateError(w, err)
			return
		}

		runFn := func(ctx context.Context) ([]*savedAsset, error) {
			return executeImageEditWithOptions(ctx, d, claims.WorkspaceID, claims.UserID, task.ID, req.Prompt, cleanPrompt, size, channel, req.N, req.Seed, req.NumInferenceSteps, req.GuidanceScale, req.NegativePrompt, loraKey, loraCfg, extProv, selectedParts, selectedMetas, len(allParts), refs, maskBytes, featherPX, minMAD, preserveOutside, false, req.CraftItemIDs)
		}

		if req.Sync {
			assets, err := runFn(r.Context())
			if err != nil {
				updateTaskProgress(r.Context(), d, claims.WorkspaceID, task.ID, queue.StatusFailed, 0, 0, req.N, "图像编辑失败", err.Error(), "", nil)
				var lowErr *lowChangeInpaintError
				if errors.As(err, &lowErr) {
					common.WriteJSON(w, http.StatusUnprocessableEntity, common.Envelope{
						Code:    common.CodeBadRequest,
						Message: lowErr.Error(),
						Data: map[string]any{
							"code":       "IMAGE_INPAINT_LOW_CHANGE",
							"low_change": true,
							"mad":        lowErr.MAD,
							"min_mad":    lowErr.MinMAD,
						},
					})
					return
				}
				common.Error(w, http.StatusBadGateway, common.CodeUpstream, err.Error())
				return
			}
			common.OK(w, map[string]any{"task_id": task.ID, "status": queue.StatusCompleted, "ref_total": len(allParts), "model_ref_used": len(selectedParts), "has_mask": len(maskBytes) > 0, "mentions": refs, "assets": assets})
			return
		}
		launchTaskRunner(d, claims.WorkspaceID, task.ID, 20*time.Minute, func(ctx context.Context) error {
			_, err := runFn(ctx)
			return err
		})
		common.OK(w, map[string]any{"task_id": task.ID, "status": task.Status, "ref_total": len(allParts), "model_ref_used": len(selectedParts), "has_mask": len(maskBytes) > 0, "mentions": refs})
	}
}

func executeImageEdit(
	ctx context.Context, d *common.Deps, wsID, userID, taskID, cleanPrompt, size, channel string,
	n int, baseSeed *int64, numSteps *int, guidance *float64, negPrompt, loraKey string,
	loraCfg *srvor.LoRAConfig, extProv *srvor.ExternalProvider, selectedParts []srvor.FilePart, totalRefs int, refs []mentionRef,
) ([]*savedAsset, error) {
	return executeImageEditWithMask(ctx, d, wsID, userID, taskID, cleanPrompt, size, channel, n, baseSeed, numSteps, guidance, negPrompt, loraKey, loraCfg, extProv, selectedParts, totalRefs, refs, nil, 6.0, 2.5, true)
}

func executeImageEditWithMask(
	ctx context.Context, d *common.Deps, wsID, userID, taskID, cleanPrompt, size, channel string,
	n int, baseSeed *int64, numSteps *int, guidance *float64, negPrompt, loraKey string,
	loraCfg *srvor.LoRAConfig, extProv *srvor.ExternalProvider, selectedParts []srvor.FilePart, totalRefs int, refs []mentionRef,
	maskBytes []byte, featherPX, minMAD float64, preserveOutside bool,
) ([]*savedAsset, error) {
	return executeImageEditWithMaskAndResume(ctx, d, wsID, userID, taskID, cleanPrompt, size, channel, n, baseSeed, numSteps, guidance, negPrompt, loraKey, loraCfg, extProv, selectedParts, totalRefs, refs, maskBytes, featherPX, minMAD, preserveOutside, false)
}

func executeImageEditWithMaskAndResume(
	ctx context.Context, d *common.Deps, wsID, userID, taskID, cleanPrompt, size, channel string,
	n int, baseSeed *int64, numSteps *int, guidance *float64, negPrompt, loraKey string,
	loraCfg *srvor.LoRAConfig, extProv *srvor.ExternalProvider, selectedParts []srvor.FilePart, totalRefs int, refs []mentionRef,
	maskBytes []byte, featherPX, minMAD float64, preserveOutside bool, resume bool,
) ([]*savedAsset, error) {
	return executeImageEditWithRolesAndResume(ctx, d, wsID, userID, taskID, "", cleanPrompt, size, channel, n, baseSeed, numSteps, guidance, negPrompt, loraKey, loraCfg, extProv, selectedParts, nil, totalRefs, refs, maskBytes, featherPX, minMAD, preserveOutside, resume)
}

func executeImageEditWithRolesAndResume(
	ctx context.Context, d *common.Deps, wsID, userID, taskID, rawPrompt, cleanPrompt, size, channel string,
	n int, baseSeed *int64, numSteps *int, guidance *float64, negPrompt, loraKey string,
	loraCfg *srvor.LoRAConfig, extProv *srvor.ExternalProvider, selectedParts []srvor.FilePart, selectedMetas []imageEditRefMeta, totalRefs int, refs []mentionRef,
	maskBytes []byte, featherPX, minMAD float64, preserveOutside bool, resume bool,
) ([]*savedAsset, error) {
	return executeImageEditWithOptions(ctx, d, wsID, userID, taskID, rawPrompt, cleanPrompt, size, channel, n, baseSeed, numSteps, guidance, negPrompt, loraKey, loraCfg, extProv, selectedParts, selectedMetas, totalRefs, refs, maskBytes, featherPX, minMAD, preserveOutside, resume, nil)
}

func executeImageEditWithOptions(
	ctx context.Context, d *common.Deps, wsID, userID, taskID, rawPrompt, cleanPrompt, size, channel string,
	n int, baseSeed *int64, numSteps *int, guidance *float64, negPrompt, loraKey string,
	loraCfg *srvor.LoRAConfig, extProv *srvor.ExternalProvider, selectedParts []srvor.FilePart, selectedMetas []imageEditRefMeta, totalRefs int, refs []mentionRef,
	maskBytes []byte, featherPX, minMAD float64, preserveOutside bool, resume bool, craftItemIDs []string,
) ([]*savedAsset, error) {
	assets := make([]*savedAsset, 0, n)
	if resume {
		if existing := loadExistingSavedAssets(ctx, d, wsID, taskID); len(existing) > 0 {
			assets = append(assets, existing...)
		}
	}
	if extProv != nil {
		stageMsg := fmt.Sprintf("外部图像渠道 (%s) 参考编辑推理中", channel)
		updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 10, len(assets), n, stageMsg, "", "", map[string]any{
			"assets": assets, "mentions": refs, "has_mask": len(maskBytes) > 0,
		})
	} else if len(assets) > 0 {
		updateTaskProgress(ctx, d, wsID, taskID, queue.StatusQueued, 10, len(assets), n, "已恢复已编辑图像，等待编辑推理槽位", "", "", map[string]any{
			"assets": assets, "mentions": refs, "has_mask": len(maskBytes) > 0,
		})
	}

	modelParts := selectedParts
	var inpaintSess *localInpaintSession
	if len(maskBytes) > 0 && extProv == nil {
		sess, sErr := newLocalInpaintSession(ctx, d, wsID, taskID, selectedParts[0], maskBytes, featherPX, minMAD)
		if sErr != nil {
			return nil, sErr
		}
		inpaintSess = sess
		defer inpaintSess.cleanup()
		copied := make([]srvor.FilePart, len(selectedParts))
		copy(copied, selectedParts)
		copied[0] = inpaintSess.preparedPart
		modelParts = copied
	}

	effectivePrompt := cleanPrompt
	effectiveNeg := negPrompt
	var exprPlan *expressionEditPlan
	hasPose := hasAnyPoseRef(selectedMetas)
	isPurePoseMannequin := hasPose && !hasSubjectRef(selectedMetas) && hasMannequinRef(selectedMetas)
	subjectTextForPose := ""
	if inpaintSess != nil && extProv == nil && len(maskBytes) > 0 {
		effectivePrompt = buildLocalizedEditPrompt(cleanPrompt, maskBytes)
	} else {
		if hasPose {
			updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 12, len(assets), n, "正在解析姿态参考图空间结构...", "", "", map[string]any{
				"assets": assets, "mentions": refs, "has_mask": false,
			})
			enrichPoseMetasWithVLM(ctx, d, wsID, selectedMetas, modelParts)
			effectivePrompt, effectiveNeg = buildRoleAwareImageEditPrompts(rawPrompt, cleanPrompt, negPrompt, selectedMetas, false)
			subjectTextForPose = extractTextSubjectFromPosePrompt(rawPrompt, cleanPrompt, selectedMetas)
		}
		exprPlan = detectExpressionEditPlan(ctx, d, rawPrompt, cleanPrompt, craftItemIDs)
		if exprPlan != nil {
			var srcExpr *sourceExpressionAnalysis
			if extProv == nil && !isPurePoseMannequin {
				var subjBytes []byte
				for idx, mp := range modelParts {
					if idx < len(selectedMetas) && (selectedMetas[idx].Role == "pose" || selectedMetas[idx].Role == "outfit") {
						continue
					}
					if len(mp.Data) > 0 {
						subjBytes = mp.Data
						break
					}
				}
				if len(subjBytes) > 0 {
					updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 15, len(assets), n, "正在分析原图表情特征...", "", "", map[string]any{
						"assets": assets, "mentions": refs, "has_mask": false,
					})
					srcExpr = analyzeSourceExpressionWithVLM(ctx, d, subjBytes)
				}
			}
			effectivePrompt, effectiveNeg = buildExpressionAwareImageEditPrompts(rawPrompt, effectivePrompt, effectiveNeg, selectedMetas, exprPlan, srcExpr, hasPose)
		} else if !hasPose && (genFilenameNoisePattern.MatchString(rawPrompt) || strings.Contains(rawPrompt, "@[")) {
			if sanitized := sanitizeImageEditUserPrompt(rawPrompt, effectivePrompt, selectedMetas); sanitized != "" {
				effectivePrompt = sanitized
			}
		}
	}

	if extProv == nil && numSteps == nil {
		defaultSteps := 28
		if len(modelParts) >= 3 {
			defaultSteps = 24
		}
		numSteps = &defaultSteps
	}

	for i := len(assets); i < n; i++ {
		var seedPtr *int64
		if baseSeed != nil {
			s := *baseSeed + int64(i)
			seedPtr = &s
		}
		imgStart := time.Now()
		var rawBytes []byte
		var err error
		exprVLMRetried, exprVLMIssue := false, ""
		poseVLMRetried, poseVLMIssue := false, ""
		usedPrompt, usedNeg := effectivePrompt, effectiveNeg
		editStage := fmt.Sprintf("正在生成第 %d/%d 张编辑图像", i+1, n)
		if len(maskBytes) > 0 {
			editStage = fmt.Sprintf("Qwen-Image-Edit-2511 局部遮罩重绘第 %d/%d 张", i+1, n)
		}
		editCtx := ctx
		if extProv == nil {
			editCtx = attachVisualInferQueueHook(ctx, d, wsID, taskID, queue.StatusRunning, 20+(i*70)/n, i+1, n, editStage)
		}
		if extProv != nil {
			rawBytes, err = callExternalImageWithMask(ctx, d, extProv, channel, effectivePrompt, size, selectedParts, maskBytes)
		} else {
			resp, rErr := d.SRVOR.EditQwenImage(editCtx, srvor.QwenEditRequest{
				Prompt:            effectivePrompt,
				Images:            modelParts,
				Size:              size,
				N:                 1,
				Seed:              seedPtr,
				NumInferenceSteps: numSteps,
				GuidanceScale:     guidance,
				NegativePrompt:    effectiveNeg,
				LoRA:              loraCfg,
			})
			if rErr != nil {
				err = rErr
			} else {
				rawBytes, err = extractFirstImageBytes(ctx, resp)
				if err == nil && inpaintSess != nil && preserveOutside {
					rawBytes, err = inpaintSess.compositeAndCheck(ctx, d, i, rawBytes)
				}
				if err == nil && len(maskBytes) == 0 && d != nil && d.SRVOR != nil {
					retryOnce := func(fixHead, extraNeg string) {
						retryPrompt := fixHead + effectivePrompt
						retryNeg := mergeUniquePromptClauses(effectiveNeg, extraNeg)
						var retrySeed *int64
						if seedPtr != nil {
							rs := *seedPtr + 1009
							retrySeed = &rs
						}
						if rResp, rrErr := d.SRVOR.EditQwenImage(editCtx, srvor.QwenEditRequest{
							Prompt:            retryPrompt,
							Images:            modelParts,
							Size:              size,
							N:                 1,
							Seed:              retrySeed,
							NumInferenceSteps: numSteps,
							GuidanceScale:     guidance,
							NegativePrompt:    retryNeg,
							LoRA:              loraCfg,
						}); rrErr == nil {
							if fixedBytes, fxErr := extractFirstImageBytes(ctx, rResp); fxErr == nil && len(fixedBytes) > 0 {
								rawBytes = fixedBytes
								usedPrompt = retryPrompt
								usedNeg = retryNeg
							}
						}
					}
					if isPurePoseMannequin {
						updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 18+((i+1)*70)/n, i+1, n, "正在核验白模是否已完整替换为目标人物...", "", "", map[string]any{"assets": assets, "mentions": refs})
						if okPose, issue, fixP, extNeg := verifyPoseMannequinReplacedWithVLM(ctx, d, rawBytes, subjectTextForPose, exprPlan); !okPose {
							poseVLMRetried, poseVLMIssue = true, issue
							updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 19+((i+1)*70)/n, i+1, n, fmt.Sprintf("检测到白模残留（%s），正在全彩重绘...", truncateRunes(issue, 24)), "", "", map[string]any{"assets": assets, "mentions": refs})
							retryOnce(fmt.Sprintf("【最高优先级纠错：%s】full-color realistic photo, completely repaint over white sketch mannequin, ", fixP), extNeg)
						}
					} else if exprPlan != nil {
						updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 18+((i+1)*70)/n, i+1, n, "正在核验成图表情准确度...", "", "", map[string]any{"assets": assets, "mentions": refs})
						if okExpr, issue, fixP, extNeg := verifyEditedExpressionWithVLM(ctx, d, rawBytes, exprPlan); !okExpr {
							exprVLMRetried, exprVLMIssue = true, issue
							updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 19+((i+1)*70)/n, i+1, n, fmt.Sprintf("检测到表情偏差（%s），正在强化五官约束自动重绘...", truncateRunes(issue, 24)), "", "", map[string]any{"assets": assets, "mentions": refs})
							retryOnce(fmt.Sprintf("【最高优先级表情纠错：%s】", fixP), extNeg)
						}
					}
				}
			}
		}
		imgEnd := time.Now()
		imgDurMs := max(int64(1), imgEnd.Sub(imgStart).Milliseconds())
		if err != nil {
			if errors.Is(err, context.Canceled) || queue.IsTransientInfraError(err.Error()) || (d != nil && d.Queue != nil && d.Queue.IsShuttingDown()) {
				return nil, err
			}
			if len(assets) > 0 {
				if d != nil && d.Points != nil {
					_, _ = d.Points.RefundPartialForTask(ctx, userID, wsID, taskID, n-len(assets), fmt.Sprintf("批量图生图部分失败退还 %d 张积分", n-len(assets)))
				}
				updateTaskProgress(ctx, d, wsID, taskID, queue.StatusCompleted, 100, len(assets), n,
					fmt.Sprintf("已编辑 %d/%d 张图像（其余 %d 张失败已退还积分）", len(assets), n, n-len(assets)), err.Error(), assets[0].ID, map[string]any{
						"assets": assets, "mentions": refs, "failed_count": n - len(assets),
					})
				return assets, nil
			}
			return nil, err
		}
		fname := fmt.Sprintf("edit_%s_%02d.png", taskID[len(taskID)-6:], i+1)
		assetMeta := map[string]any{
			"task_id": taskID, "prompt": cleanPrompt, "effective_prompt": usedPrompt, "effective_negative": usedNeg,
			"channel": channel, "ref_count": totalRefs, "lora": loraKey, "has_mask": len(maskBytes) > 0,
			"generation_started_at": imgStart, "generation_finished_at": imgEnd, "generation_duration_ms": imgDurMs,
		}
		if exprPlan != nil {
			assetMeta["expression_plan"] = exprPlan.TargetLabel
			assetMeta["expression_vlm_retried"] = exprVLMRetried
			if exprVLMIssue != "" {
				assetMeta["expression_vlm_issue"] = exprVLMIssue
			}
		}
		if isPurePoseMannequin {
			assetMeta["pose_vlm_retried"] = poseVLMRetried
			if poseVLMIssue != "" {
				assetMeta["pose_vlm_issue"] = poseVLMIssue
			}
		}
		saved, err := saveAndRegisterAsset(ctx, d, wsID, userID, "image", "gen_image", fname, "image/png", taskID, "i2i", rawBytes, assetMeta)
		if err == nil && saved != nil {
			saved.GenerationStartedAt = &imgStart
			saved.GenerationFinishedAt = &imgEnd
			saved.GenerationDurationMs = imgDurMs
		}
		if err != nil {
			if len(assets) > 0 {
				if d != nil && d.Points != nil {
					_, _ = d.Points.RefundPartialForTask(ctx, userID, wsID, taskID, n-len(assets), fmt.Sprintf("批量图生图入库失败退还 %d 张积分", n-len(assets)))
				}
				updateTaskProgress(ctx, d, wsID, taskID, queue.StatusCompleted, 100, len(assets), n,
					fmt.Sprintf("已编辑 %d/%d 张图像（其余 %d 张失败已退还积分）", len(assets), n, n-len(assets)), err.Error(), assets[0].ID, map[string]any{
						"assets": assets, "mentions": refs, "failed_count": n - len(assets),
					})
				return assets, nil
			}
			return nil, err
		}
		assets = append(assets, saved)
		updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 20+((i+1)*75)/n, i+1, n, fmt.Sprintf("已完成第 %d/%d 张编辑图", i+1, n), "", saved.ID, map[string]any{
			"assets": assets, "mentions": refs, "has_mask": len(maskBytes) > 0,
		})
	}
	firstID := ""
	if len(assets) > 0 {
		firstID = assets[0].ID
	}
	updateTaskProgress(ctx, d, wsID, taskID, queue.StatusCompleted, 100, n, n, "图像编辑完成", "", firstID, map[string]any{"assets": assets, "mentions": refs, "has_mask": len(maskBytes) > 0})
	return assets, nil
}
