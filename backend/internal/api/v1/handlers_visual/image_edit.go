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

type imageEditReq struct {
	Prompt            string   `json:"prompt"`
	ReferenceAssetIDs []string `json:"reference_asset_ids"`
	ImagesBase64      []string `json:"images_base64"`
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
	Sync              bool     `json:"sync"`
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
		cleanPrompt, refs, mentionParts := resolvePromptMentions(r.Context(), d, claims.WorkspaceID, req.Prompt)
		if cleanPrompt == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "编辑提示词 prompt 不能为空")
			return
		}

		// 聚合全部参考图：显式 asset_id + base64 + @character/@asset 解析图，严格限制 1–9 张
		allParts := make([]srvor.FilePart, 0, len(req.ReferenceAssetIDs)+len(req.ImagesBase64)+len(mentionParts))
		for _, aid := range req.ReferenceAssetIDs {
			fp, _, err := loadAssetFilePart(r.Context(), d, claims.WorkspaceID, aid)
			if err != nil {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
				return
			}
			allParts = append(allParts, fp)
		}
		for idx, b64 := range req.ImagesBase64 {
			raw, err := decodeBase64Payload(b64)
			if err != nil || len(raw) == 0 {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, fmt.Sprintf("第 %d 张 Base64 参考图解码失败", idx+1))
				return
			}
			allParts = append(allParts, srvor.FilePart{Filename: fmt.Sprintf("upload_%d.png", idx+1), Data: raw})
		}
		allParts = append(allParts, mentionParts...)
		if len(allParts) == 0 || len(allParts) > 9 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, fmt.Sprintf("参考图总数须为 1–9 张，当前为 %d 张", len(allParts)))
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
		if loraKey != "" {
			var err error
			loraCfg, _, err = resolveLoRAConfig(d, loraKey, "i2i", req.LoRAScale)
			if err != nil {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
				return
			}
		}

		// Qwen-Image-Edit-2511 (:29105) 最多接收前 4 张参考图传 image 字段
		selectedParts := allParts
		if len(selectedParts) > 4 {
			selectedParts = selectedParts[:4]
		}
		size := strings.TrimSpace(req.Size)
		if size == "" && strings.TrimSpace(req.AspectRatio) != "" {
			size = aspectRatioToPixels(req.AspectRatio, "")
		}
		if size == "" {
			size = "auto"
		}

		task, err := createAsyncTask(r.Context(), d, &queue.Task{
			WorkspaceID: claims.WorkspaceID,
			UserID:      claims.UserID,
			Module:      "image",
			SubMode:     "i2i_qwen_edit",
			Engine:      "srvor_local",
			Title:       "图生图 · " + truncateRunes(cleanPrompt, 40),
			SegTotal:    req.N,
			Stage:       "排队等待多图参考编辑",
			ParamsSnapshot: map[string]any{
				"prompt": req.Prompt, "ref_count": len(allParts), "model_ref_count": len(selectedParts),
				"size": size, "n": req.N, "lora_id": loraKey, "mentions": refs,
			},
		})
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}

		runFn := func(ctx context.Context) ([]*savedAsset, error) {
			assets := make([]*savedAsset, 0, req.N)
			updateTaskProgress(ctx, d, claims.WorkspaceID, task.ID, queue.StatusRunning, 10, 0, req.N, "Qwen-Image-Edit-2511 推理中", "", "", nil)
			for i := 0; i < req.N; i++ {
				var seedPtr *int64
				if req.Seed != nil {
					s := *req.Seed + int64(i)
					seedPtr = &s
				}
				resp, err := d.SRVOR.EditQwenImage(ctx, srvor.QwenEditRequest{
					Prompt:            cleanPrompt,
					Images:            selectedParts,
					Size:              size,
					N:                 1,
					Seed:              seedPtr,
					NumInferenceSteps: req.NumInferenceSteps,
					GuidanceScale:     req.GuidanceScale,
					NegativePrompt:    req.NegativePrompt,
					LoRA:              loraCfg,
				})
				if err != nil {
					return nil, err
				}
				rawBytes, err := extractFirstImageBytes(ctx, resp)
				if err != nil {
					return nil, err
				}
				fname := fmt.Sprintf("edit_%s_%02d.png", task.ID[len(task.ID)-6:], i+1)
				saved, err := saveAndRegisterAsset(ctx, d, claims.WorkspaceID, claims.UserID, "image", "gen_image", fname, "image/png", task.ID, "i2i", rawBytes, map[string]any{
					"task_id": task.ID, "prompt": cleanPrompt, "ref_count": len(allParts), "lora": loraKey,
				})
				if err != nil {
					return nil, err
				}
				assets = append(assets, saved)
				updateTaskProgress(ctx, d, claims.WorkspaceID, task.ID, queue.StatusRunning, 20+((i+1)*75)/req.N, i+1, req.N, fmt.Sprintf("已完成第 %d/%d 张编辑图", i+1, req.N), "", saved.ID, nil)
			}
			firstID := ""
			if len(assets) > 0 {
				firstID = assets[0].ID
			}
			updateTaskProgress(ctx, d, claims.WorkspaceID, task.ID, queue.StatusCompleted, 100, req.N, req.N, "图像编辑完成", "", firstID, map[string]any{"assets": assets, "mentions": refs})
			return assets, nil
		}

		if req.Sync {
			assets, err := runFn(r.Context())
			if err != nil {
				updateTaskProgress(r.Context(), d, claims.WorkspaceID, task.ID, queue.StatusFailed, 0, 0, req.N, "图像编辑失败", err.Error(), "", nil)
				common.Error(w, http.StatusBadGateway, common.CodeUpstream, err.Error())
				return
			}
			common.OK(w, map[string]any{"task_id": task.ID, "status": queue.StatusCompleted, "ref_total": len(allParts), "model_ref_used": len(selectedParts), "mentions": refs, "assets": assets})
			return
		}
		launchTaskRunner(d, claims.WorkspaceID, task.ID, 20*time.Minute, func(ctx context.Context) error {
			_, err := runFn(ctx)
			return err
		})
		common.OK(w, map[string]any{"task_id": task.ID, "status": task.Status, "ref_total": len(allParts), "model_ref_used": len(selectedParts), "mentions": refs})
	}
}
