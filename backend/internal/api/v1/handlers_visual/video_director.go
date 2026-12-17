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
	CommonPrompt   string   `json:"common_prompt"`
	NegativePrompt string   `json:"negative_prompt"`
	ImageAssetIDs  []string `json:"image_asset_ids"` // <= 9 张
	VideoAssetIDs  []string `json:"video_asset_ids"` // <= 3 个
	AudioAssetIDs  []string `json:"audio_asset_ids"` // <= 3 个
	AspectRatio    string   `json:"aspect_ratio"`
	ShortEdge      int      `json:"short_edge"`
	FPS            int      `json:"fps"`
	SoundMode      string   `json:"sound_mode"` // generate | mute | original
	SelfLift       bool     `json:"self_lift"`
	SemanticBridge float64  `json:"semantic_bridge"` // 0..1
	FaceRefine     bool     `json:"face_refine"`
	CleanVRAM      bool     `json:"clean_vram"`
}

type directorSegmentInput struct {
	Index             int      `json:"index"`
	Enabled           *bool    `json:"enabled"`
	Mode              string   `json:"mode"` // t2v | i2v | fl2v | v2v | rv2v | r2v
	Prompt            string   `json:"prompt"`
	DurationSec       int      `json:"duration_sec"` // 严格 <= 10
	ReferenceAssetIDs []string `json:"reference_asset_ids"`
	ChainLastFrame    bool     `json:"chain_last_frame"`
	Seed              *int64   `json:"seed"`
	LoRAID            string   `json:"lora_id"`
}

type directorSubmitReq struct {
	Title        string                 `json:"title"`
	WorkflowID   string                 `json:"workflow_id"` // TURBO_8 | VIDEO_REPLICA | V8_STREAM_1080P | DIRECTOR_TESTED8 | DIRECTOR_COOPERATIVE8
	CommonParams directorCommonParams   `json:"common_params"`
	Segments     []directorSegmentInput `json:"segments"`
	SaveAsPack   bool                   `json:"save_as_pack"`
	PackName     string                 `json:"pack_name"`
	PackDesc     string                 `json:"pack_description"`
	Sync         bool                   `json:"sync"`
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
		if len(req.CommonParams.ImageAssetIDs) > 9 || len(req.CommonParams.VideoAssetIDs) > 3 || len(req.CommonParams.AudioAssetIDs) > 3 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "公共参数上限为最多 9 张图、3 段视频、3 段音频")
			return
		}
		if req.CommonParams.SemanticBridge < 0 || req.CommonParams.SemanticBridge > 1 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "semantic_bridge 语义桥强度须在 0–1 之间")
			return
		}
		wfID := strings.ToUpper(strings.TrimSpace(req.WorkflowID))
		if wfID == "" {
			wfID = "DIRECTOR_TESTED8"
		}
		wfSpec, okWF := allowedDirectorWorkflows[wfID]
		if !okWF {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "不支持的工作流方案，仅支持 TURBO_8/VIDEO_REPLICA/V8_STREAM_1080P/DIRECTOR_TESTED8/DIRECTOR_COOPERATIVE8")
			return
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
				seg.Index = i + 1
			}
			active = append(active, seg)
			totalDur += seg.DurationSec
		}
		if len(active) == 0 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "至少需要勾选 1 个有效导演分段")
			return
		}

		fps := req.CommonParams.FPS
		if fps <= 0 {
			fps = 24
		}
		task, err := createAsyncTask(r.Context(), d, &queue.Task{
			WorkspaceID: claims.WorkspaceID,
			UserID:      claims.UserID,
			Module:      "video",
			SubMode:     "director_" + strings.ToLower(wfID),
			Engine:      "srvor_local",
			Title:       "导演台 · " + truncateRunes(req.Title, 36),
			SegTotal:    len(active),
			Stage:       fmt.Sprintf("已提交 %d 段（共 %ds / %d 帧）", len(active), totalDur, totalDur*fps),
			ParamsSnapshot: map[string]any{
				"workflow_id": wfID, "common_params": req.CommonParams, "segments": active,
			},
		})
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}

		var packID string
		if req.SaveAsPack {
			packID = saveDirectorPackRecord(r.Context(), d, claims.WorkspaceID, claims.UserID, wfID, req, active)
		}
		runFn := func(ctx context.Context) (*savedAsset, error) {
			return executeDirectorPipeline(ctx, d, claims.WorkspaceID, claims.UserID, task.ID, wfID, wfSpec.TurboMode, wfSpec.Steps, wfSpec.ShortEdge, req.CommonParams, active)
		}
		if req.Sync {
			asset, err := runFn(r.Context())
			if err != nil {
				updateTaskProgress(r.Context(), d, claims.WorkspaceID, task.ID, queue.StatusFailed, 0, 0, len(active), "导演台生成失败", err.Error(), "", nil)
				common.Error(w, http.StatusBadGateway, common.CodeUpstream, err.Error())
				return
			}
			common.OK(w, map[string]any{"task_id": task.ID, "status": queue.StatusCompleted, "pack_id": packID, "total_duration_sec": totalDur, "total_frames": totalDur * fps, "asset": asset})
			return
		}
		launchTaskRunner(d, claims.WorkspaceID, task.ID, 60*time.Minute, func(ctx context.Context) error {
			_, err := runFn(ctx)
			return err
		})
		common.OK(w, map[string]any{
			"task_id": task.ID, "status": task.Status, "workflow_id": wfID,
			"submitted_segments": len(active), "total_duration_sec": totalDur, "total_frames": totalDur * fps, "pack_id": packID,
		})
	}
}
