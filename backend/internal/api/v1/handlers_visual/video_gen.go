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
	case "t2va", "t2v":
		return "t2va", nil
	case "fl2va", "fl2v", "i2v", "i2va":
		return "fl2va", nil
	case "ref2va", "r2v", "ref2v":
		return "ref2va", nil
	default:
		return "", fmt.Errorf("不支持的视频生成模式: %s（支持 t2va/fl2va/ref2va）", t)
	}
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
		cleanPrompt, refs, mentionParts := resolvePromptMentions(r.Context(), d, claims.WorkspaceID, req.Prompt)
		if cleanPrompt == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "视频提示词 prompt 不能为空")
			return
		}
		refParts := make([]srvor.FilePart, 0, len(req.ReferenceAssetIDs)+len(mentionParts))
		for _, aid := range req.ReferenceAssetIDs {
			fp, _, err := loadAssetFilePart(r.Context(), d, claims.WorkspaceID, aid)
			if err != nil {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
				return
			}
			refParts = append(refParts, fp)
		}
		refParts = append(refParts, mentionParts...)
		if len(refParts) > 9 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "多图参考视频最多支持 9 张参考图")
			return
		}

		h3Task, err := normalizeH3Task(req.Task, req.Mode, len(refParts))
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			return
		}
		if h3Task != "t2va" && len(refParts) == 0 {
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

		// 校准 Turbo LoRA 与 task 模式的实测兼容性：fl2v_turbo4 仅适用 fl2va (steps=5)，ref2v_turbo8 仅适用 ref2va (steps=9)，t2va 不挂载 Turbo LoRA
		effectiveTurbo := strings.TrimSpace(req.TurboMode)
		effectiveSteps := req.NumInferenceSteps
		switch h3Task {
		case "t2va":
			if effectiveTurbo != "" {
				effectiveTurbo = ""
				if effectiveSteps > 0 && effectiveSteps <= 9 {
					effectiveSteps = 25
				}
			}
		case "fl2va":
			if effectiveTurbo == "ref2v_turbo8" {
				effectiveTurbo = "fl2v_turbo4"
				effectiveSteps = 5
			} else if effectiveTurbo == "fl2v_turbo4" && (effectiveSteps <= 0 || effectiveSteps == 4) {
				effectiveSteps = 5
			}
		case "ref2va":
			if effectiveTurbo == "fl2v_turbo4" {
				effectiveTurbo = "ref2v_turbo8"
				effectiveSteps = 9
			} else if effectiveTurbo == "ref2v_turbo8" && (effectiveSteps <= 0 || effectiveSteps == 8) {
				effectiveSteps = 9
			}
		}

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
			ShortEdge:         req.ShortEdge,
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
		task, err := createAsyncTask(r.Context(), d, &queue.Task{
			WorkspaceID: claims.WorkspaceID,
			UserID:      claims.UserID,
			Module:      "video",
			SubMode:     h3Task,
			Engine:      engine,
			Title:       "视频生成 · " + truncateRunes(cleanPrompt, 42),
			SegTotal:    1,
			Stage:       "排队等待视频推理",
			ParamsSnapshot: map[string]any{
				"prompt": req.Prompt, "task": h3Task, "duration_sec": dur, "channel": channel,
				"aspect_ratio": req.AspectRatio, "width": req.Width, "height": req.Height, "short_edge": req.ShortEdge,
				"fps": req.FPS, "num_inference_steps": effectiveSteps, "sampler_mode": samplerMode,
				"flow_shift": req.FlowShift, "audio_flow_shift": req.AudioFlowShift,
				"negative_prompt": req.NegativePrompt, "generate_sound": req.GenerateSound, "seed": req.Seed,
				"turbo_mode": effectiveTurbo, "lora_id": req.LoRAID, "lora_scale": req.LoRAScale,
				"reference_asset_ids": req.ReferenceAssetIDs,
				"audio_reference_url": req.AudioReferenceURL, "mentions": refs,
			},
		})
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}

		useGwAsync := req.UseGatewayAsync || channel == "gateway_async"
		runFn := func(ctx context.Context) (*savedAsset, map[string]any, error) {
			return runSingleVideoTask(ctx, d, claims.WorkspaceID, claims.UserID, task.ID, h3Req, extProv, useGwAsync)
		}
		if req.Sync {
			asset, diag, err := runFn(r.Context())
			if err != nil {
				updateTaskProgress(r.Context(), d, claims.WorkspaceID, task.ID, queue.StatusFailed, 0, 0, 1, "视频生成失败", err.Error(), "", nil)
				common.Error(w, http.StatusBadGateway, common.CodeUpstream, err.Error())
				return
			}
			common.OK(w, map[string]any{"task_id": task.ID, "status": queue.StatusCompleted, "asset": asset, "diagnostics": diag})
			return
		}
		launchTaskRunner(d, claims.WorkspaceID, task.ID, 35*time.Minute, func(ctx context.Context) error {
			_, _, err := runFn(ctx)
			return err
		})
		common.OK(w, map[string]any{"task_id": task.ID, "status": task.Status, "task_mode": h3Task, "duration_sec": dur})
	}
}
