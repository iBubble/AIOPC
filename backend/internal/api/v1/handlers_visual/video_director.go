package handlers_visual

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
)

type directorCommonParams struct {
	CommonPrompt           string   `json:"common_prompt"`
	NegativePrompt         string   `json:"negative_prompt"`
	ImageAssetIDs          []string `json:"image_asset_ids"` // <= 9 张
	VideoAssetIDs          []string `json:"video_asset_ids"` // <= 3 个
	AudioAssetIDs          []string `json:"audio_asset_ids"` // <= 3 个
	AspectRatio            string   `json:"aspect_ratio"`
	ShortEdge              int      `json:"short_edge"`
	FPS                    int      `json:"fps"`
	SoundMode              string   `json:"sound_mode"`               // generate | mute | original
	SelfLift               bool     `json:"self_lift"`                // 二期推理引擎特性（待启用，当前 :29102 暂不修改采样器）
	SemanticBridge         float64  `json:"semantic_bridge"`          // 0..1 二期推理引擎特性（待启用）
	SemanticBridgeStrength *float64 `json:"semantic_bridge_strength"` // 0..1 新版别名（二期特性，待启用）
	FaceRefine             bool     `json:"face_refine"`
	AntiCrop               bool     `json:"anti_crop"`
	CleanVRAM              bool     `json:"clean_vram"`
	CFG                    *float64 `json:"cfg"` // 二期推理引擎特性（待启用）
	FlowShift              *float64 `json:"flow_shift"`
	AudioFlowShift         *float64 `json:"audio_flow_shift"`
	ContextFrames          *int     `json:"context_frames"` // 二期推理引擎特性（待启用）
	NumInferenceSteps      *int     `json:"num_inference_steps"`
	AntiLiquify            string   `json:"anti_liquify"`
	SamplerMode            string   `json:"sampler_mode"`
	ReferenceFitMode       string   `json:"reference_fit_mode"`
	TailClipInertia        bool     `json:"tail_clip_inertia"`
}

type directorSegmentInput struct {
	Index             int      `json:"index"`
	Enabled           *bool    `json:"enabled"`
	Run               *bool    `json:"run"`
	Selected          *bool    `json:"selected"`
	Mode              string   `json:"mode"` // t2v | i2v | fl2v | v2v | rv2v | r2v
	Prompt            string   `json:"prompt"`
	NegativePrompt    string   `json:"negative_prompt"`
	DurationSec       int      `json:"duration_sec"` // 严格 <= 10
	ReferenceAssetIDs []string `json:"reference_asset_ids"`
	VideoAssetIDs     []string `json:"video_asset_ids"`
	AudioAssetIDs     []string `json:"audio_asset_ids"`
	ChainLastFrame    bool     `json:"chain_last_frame"`
	Seed              *int64   `json:"seed"`
	LoRAID            string   `json:"lora_id"`
}

type directorSubmitReq struct {
	Title                  string                 `json:"title"`
	WorkflowID             string                 `json:"workflow_id"` // 默认 DIRECTOR_CINEMA_16，保留 DIRECTOR_CINEMA_21 | TURBO_8 | VIDEO_REPLICA | V8_STREAM_1080P | DIRECTOR_TESTED8 | DIRECTOR_COOPERATIVE8 向后兼容
	CommonParams           directorCommonParams   `json:"common_params"`
	Segments               []directorSegmentInput `json:"segments"`
	SelectedSegmentIndices []int                  `json:"selected_segment_indices"`
	ReuseTaskID            string                 `json:"reuse_task_id"`
	SaveAsPack             bool                   `json:"save_as_pack"`
	PackName               string                 `json:"pack_name"`
	PackDesc               string                 `json:"pack_description"`
	Sync                   bool                   `json:"sync"`
}

var allowedDirectorModes = map[string]string{
	"t2v": "t2va", "i2v": "fl2va", "fl2v": "fl2va",
	"v2v": "ref2va", "rv2v": "ref2va", "r2v": "ref2va",
}

var allowedDirectorWorkflows = map[string]struct {
	TurboMode string
	Steps     int
	ShortEdge int
}{
	"TURBO_8":               {TurboMode: "ref2v_turbo8", Steps: 9, ShortEdge: 768},
	"VIDEO_REPLICA":         {TurboMode: "ref2v_turbo8", Steps: 9, ShortEdge: 768},
	"V8_STREAM_1080P":       {TurboMode: "", Steps: 25, ShortEdge: 1080},
	"DIRECTOR_TESTED8":      {TurboMode: "ref2v_turbo8", Steps: 9, ShortEdge: 768},
	"DIRECTOR_COOPERATIVE8": {TurboMode: "ref2v_turbo8", Steps: 9, ShortEdge: 768},
	"DIRECTOR_CINEMA_16":    {TurboMode: "", Steps: 16, ShortEdge: 768},
	"DIRECTOR_CINEMA_21":    {TurboMode: "", Steps: 21, ShortEdge: 768},
}

func resolveDirectorSemanticBridge(cp directorCommonParams) float64 {
	if cp.SemanticBridgeStrength != nil {
		return *cp.SemanticBridgeStrength
	}
	return cp.SemanticBridge
}

func validateDirectorCommonParams(cp directorCommonParams) error {
	if len(cp.ImageAssetIDs) > 9 || len(cp.VideoAssetIDs) > 3 || len(cp.AudioAssetIDs) > 3 {
		return fmt.Errorf("公共参数上限为最多 9 张图、3 段视频、3 段音频")
	}
	sb := resolveDirectorSemanticBridge(cp)
	if sb < 0 || sb > 1 {
		return fmt.Errorf("semantic_bridge_strength 语义桥强度须在 0–1 之间")
	}
	if cp.ShortEdge != 0 && (cp.ShortEdge < 320 || cp.ShortEdge > 1080) {
		return fmt.Errorf("short_edge 须在 320–1080 之间")
	}
	if cp.CFG != nil && (*cp.CFG < 0 || *cp.CFG > 30) {
		return fmt.Errorf("cfg 须在 0–30 之间")
	}
	if cp.FlowShift != nil && *cp.FlowShift < 0 {
		return fmt.Errorf("flow_shift 不能为负数")
	}
	if cp.AudioFlowShift != nil && *cp.AudioFlowShift < 0 {
		return fmt.Errorf("audio_flow_shift 不能为负数")
	}
	if cp.ContextFrames != nil && *cp.ContextFrames < 0 {
		return fmt.Errorf("context_frames 不能为负数")
	}
	return nil
}

func resolveSelectedSegmentMask(active []directorSegmentInput, selectedIndices []int) (map[int]bool, int, error) {
	mask := make(map[int]bool, len(active))
	if len(selectedIndices) > 0 {
		zeroBased := false
		for _, idx := range selectedIndices {
			if idx == 0 {
				zeroBased = true
				break
			}
		}
		for _, idx := range selectedIndices {
			if zeroBased {
				if idx < 0 || idx >= len(active) {
					return nil, 0, fmt.Errorf("selected_segment_indices 包含无效分段下标 %d", idx)
				}
				mask[idx] = true
				continue
			}
			matched := false
			for pos, seg := range active {
				if seg.Index == idx {
					mask[pos] = true
					matched = true
					break
				}
			}
			if !matched && idx >= 1 && idx <= len(active) {
				mask[idx-1] = true
				matched = true
			}
			if !matched {
				return nil, 0, fmt.Errorf("selected_segment_indices 包含无效分段编号 %d", idx)
			}
		}
		return mask, len(mask), nil
	}
	hasPerSegFlag := false
	for _, seg := range active {
		if seg.Run != nil || seg.Selected != nil {
			hasPerSegFlag = true
			break
		}
	}
	if hasPerSegFlag {
		for pos, seg := range active {
			picked := true
			if seg.Run != nil {
				picked = *seg.Run
			} else if seg.Selected != nil {
				picked = *seg.Selected
			}
			if picked {
				mask[pos] = true
			}
		}
		if len(mask) == 0 {
			return nil, 0, fmt.Errorf("至少需要勾选 1 个要运行的导演分段")
		}
		return mask, len(mask), nil
	}
	for pos := range active {
		mask[pos] = true
	}
	return mask, len(active), nil
}

func buildDirectorMeta(cp directorCommonParams, defaultShortEdge int, selectedIndices []int, reuseTaskID string) map[string]any {
	shortEdge := cp.ShortEdge
	if shortEdge <= 0 {
		shortEdge = defaultShortEdge
	}
	meta := map[string]any{
		"short_edge":               shortEdge,
		"clean_vram":               cp.CleanVRAM,
		"semantic_bridge_strength": resolveDirectorSemanticBridge(cp),
		"face_refine":              cp.FaceRefine,
		"self_lift":                cp.SelfLift,
		"anti_crop":                cp.AntiCrop,
		"sound_mode":               cp.SoundMode,
		"tail_clip_inertia":        cp.TailClipInertia,
		"common_limits":            map[string]int{"images": 9, "videos": 3, "audios": 3},
	}
	if cp.CFG != nil {
		meta["cfg"] = *cp.CFG
	}
	if cp.FlowShift != nil {
		meta["flow_shift"] = *cp.FlowShift
	}
	if cp.AudioFlowShift != nil {
		meta["audio_flow_shift"] = *cp.AudioFlowShift
	}
	if cp.ContextFrames != nil {
		meta["context_frames"] = *cp.ContextFrames
	}
	if strings.TrimSpace(cp.AntiLiquify) != "" {
		meta["anti_liquify"] = strings.ToLower(strings.TrimSpace(cp.AntiLiquify))
	}
	if strings.TrimSpace(cp.SamplerMode) != "" {
		meta["sampler_mode"] = strings.TrimSpace(cp.SamplerMode)
	}
	fitMode := strings.TrimSpace(cp.ReferenceFitMode)
	if fitMode == "" && cp.AntiCrop {
		fitMode = videoRefFitOutpaint
	}
	meta["reference_fit_mode"] = normalizeVideoRefFitMode(fitMode)
	if len(selectedIndices) > 0 {
		meta["selected_segment_indices"] = selectedIndices
	}
	if strings.TrimSpace(reuseTaskID) != "" {
		meta["reuse_task_id"] = strings.TrimSpace(reuseTaskID)
	}
	// 诚实标注二期暂未由当前 :29102 推理管线消费的高级参数，避免前端误导用户
	var deferred []string
	if cp.SelfLift {
		deferred = append(deferred, "self_lift")
	}
	if resolveDirectorSemanticBridge(cp) > 0 {
		deferred = append(deferred, "semantic_bridge_strength")
	}
	if cp.ContextFrames != nil && *cp.ContextFrames > 0 {
		deferred = append(deferred, "context_frames")
	}
	if cp.CFG != nil && *cp.CFG > 0 {
		deferred = append(deferred, "cfg")
	}
	if len(deferred) > 0 {
		meta["phase2_deferred_features"] = deferred
	}
	return meta
}

func handleDirectorSubmit(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		var req directorSubmitReq
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		if err := validateDirectorCommonParams(req.CommonParams); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			return
		}
		wfID := strings.ToUpper(strings.TrimSpace(req.WorkflowID))
		if wfID == "" {
			wfID = "DIRECTOR_CINEMA_16"
		}
		wfSpec, okWF := allowedDirectorWorkflows[wfID]
		if !okWF {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "不支持的工作流方案，仅支持 TURBO_8/VIDEO_REPLICA/V8_STREAM_1080P/DIRECTOR_TESTED8/DIRECTOR_COOPERATIVE8/DIRECTOR_CINEMA_16/DIRECTOR_CINEMA_21")
			return
		}
		// 对齐 DIRECTOR_CINEMA_16 / DIRECTOR_CINEMA_21 精修契约（原生 res_multistep / flow_shift=12.0 / audio_flow_shift=3.0 / anti_liquify="max" / short_edge=768）
		if wfSpec.TurboMode == "" {
			if strings.TrimSpace(req.CommonParams.AntiLiquify) == "" {
				req.CommonParams.AntiLiquify = "max"
			}
			if strings.TrimSpace(req.CommonParams.SamplerMode) == "" {
				req.CommonParams.SamplerMode = "res_multistep"
			}
			if req.CommonParams.FlowShift == nil {
				fs := 12.0
				req.CommonParams.FlowShift = &fs
			}
			if req.CommonParams.AudioFlowShift == nil {
				afs := 3.0
				req.CommonParams.AudioFlowShift = &afs
			}
		}
		if req.SaveAsPack {
			if strings.TrimSpace(req.PackName) == "" || len([]rune(strings.TrimSpace(req.PackName))) > 120 {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "保存为导演包时 pack_name 不能为空且不超过 120 字")
				return
			}
		}

		active := make([]directorSegmentInput, 0, len(req.Segments))
		totalDur := 0
		for i, seg := range req.Segments {
			if seg.Enabled != nil && !*seg.Enabled {
				continue
			}
			mode := strings.ToLower(strings.TrimSpace(seg.Mode))
			if mode == "" {
				mode = "t2v"
			}
			if _, valid := allowedDirectorModes[mode]; !valid {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, fmt.Sprintf("第 %d 段 mode=%s 不合法（支持 t2v/i2v/fl2v/v2v/rv2v/r2v）", i+1, mode))
				return
			}
			if seg.DurationSec <= 0 {
				seg.DurationSec = 6
			}
			if seg.DurationSec > 10 {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, fmt.Sprintf("第 %d 段时长 %ds 超过本地导演台单段 <=10s 硬限制，请拆分后提交", i+1, seg.DurationSec))
				return
			}
			seg.Mode = mode
			if seg.Index <= 0 {
				seg.Index = len(active) + 1
			}
			active = append(active, seg)
			totalDur += seg.DurationSec
		}
		if len(active) == 0 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "至少需要勾选 1 个有效导演分段")
			return
		}

		runMask, runCount, err := resolveSelectedSegmentMask(active, req.SelectedSegmentIndices)
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			return
		}
		reuseTaskID := strings.TrimSpace(req.ReuseTaskID)
		var reusedSegments map[int]reusableDirectorSegment
		if runCount < len(active) {
			if reuseTaskID == "" {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "仅运行部分段落时必须提供 reuse_task_id 以复用其余已完成段落视频")
				return
			}
			reusedSegments, err = loadReusableDirectorSegments(r.Context(), d, claims.WorkspaceID, reuseTaskID)
			if err != nil {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
				return
			}
			for pos, seg := range active {
				if runMask[pos] {
					continue
				}
				if _, okSeg := findReusableSegment(reusedSegments, pos, seg); !okSeg {
					common.Error(w, http.StatusBadRequest, common.CodeBadRequest, fmt.Sprintf("原任务 %s 缺少第 %d 段的已完成视频资产，无法局部复用", reuseTaskID, pos+1))
					return
				}
			}
		}

		fps := req.CommonParams.FPS
		if fps <= 0 {
			fps = 24
		}
		directorMeta := buildDirectorMeta(req.CommonParams, wfSpec.ShortEdge, req.SelectedSegmentIndices, reuseTaskID)
		stageMsg := fmt.Sprintf("已提交 %d 段（共 %ds / %d 帧）", len(active), totalDur, totalDur*fps)
		if runCount < len(active) {
			stageMsg = fmt.Sprintf("局部重跑 %d/%d 段（复用 %d 段 · 共 %ds）", runCount, len(active), len(active)-runCount, totalDur)
		}
		task, err := createAsyncTask(r.Context(), d, &queue.Task{
			WorkspaceID:     claims.WorkspaceID,
			UserID:          claims.UserID,
			Module:          "video",
			SubMode:         "director_" + strings.ToLower(wfID),
			Engine:          "srvor_local",
			PricingKey:      "video_director",
			PricingQuantity: runCount,
			Title:           "导演台 · " + truncateRunes(req.Title, 36),
			SegTotal:        len(active),
			Stage:           stageMsg,
			ParamsSnapshot: map[string]any{
				"workflow_id": wfID, "common_params": req.CommonParams, "segments": active,
				"selected_segment_indices": req.SelectedSegmentIndices, "reuse_task_id": reuseTaskID,
				"director_meta": directorMeta,
			},
		})
		if err != nil {
			common.WriteTaskCreateError(w, err)
			return
		}

		var packID string
		if req.SaveAsPack {
			packID = saveDirectorPackRecord(r.Context(), d, claims.WorkspaceID, claims.UserID, wfID, req, active)
		}
		execOpts := directorExecOptions{
			SelectedSegmentIndices: req.SelectedSegmentIndices,
			ReuseTaskID:            reuseTaskID,
			RunMask:                runMask,
			ReusedSegments:         reusedSegments,
			DirectorMeta:           directorMeta,
		}
		runFn := func(ctx context.Context) (*savedAsset, []directorCompletedSegment, error) {
			return executeDirectorPipelineWithOptions(ctx, d, claims.WorkspaceID, claims.UserID, task.ID, wfID, wfSpec.TurboMode, wfSpec.Steps, wfSpec.ShortEdge, req.CommonParams, active, execOpts)
		}
		if req.Sync {
			asset, doneSegs, err := runFn(r.Context())
			if err != nil {
				updateTaskProgress(r.Context(), d, claims.WorkspaceID, task.ID, queue.StatusFailed, 0, 0, len(active), "导演台生成失败", err.Error(), "", nil)
				common.Error(w, http.StatusBadGateway, common.CodeUpstream, err.Error())
				return
			}
			common.OK(w, map[string]any{
				"task_id": task.ID, "status": queue.StatusCompleted, "pack_id": packID,
				"total_duration_sec": totalDur, "total_frames": totalDur * fps,
				"run_segments": runCount, "reused_segments": len(active) - runCount,
				"completed_segments": doneSegs, "director_meta": directorMeta, "asset": asset,
			})
			return
		}
		launchTaskRunner(d, claims.WorkspaceID, task.ID, scaledMultiSegmentTimeout(runCount, 20*time.Minute, 90*time.Minute, 12*time.Hour), func(ctx context.Context) error {
			_, _, err := runFn(ctx)
			return err
		})
		common.OK(w, map[string]any{
			"task_id": task.ID, "status": task.Status, "workflow_id": wfID,
			"submitted_segments": len(active), "run_segments": runCount, "reused_segments": len(active) - runCount,
			"total_duration_sec": totalDur, "total_frames": totalDur * fps, "pack_id": packID,
			"director_meta": directorMeta,
		})
	}
}
