package handlers_avatar_audio

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/security"
)

type longAudioReq struct {
	ImageAssetID      string  `json:"image_asset_id"`
	AvatarID          string  `json:"avatar_id"`
	RoleID            string  `json:"role_id"`
	AudioAssetID      string  `json:"audio_asset_id"`
	PerformanceStyle  string  `json:"performance_style"` // calm | passionate
	FixedCamera       bool    `json:"fixed_camera"`
	Quality           string  `json:"quality"` // balanced | detail
	PerformancePrompt string  `json:"performance_prompt"`
	SegmentSec        float64 `json:"segment_sec"`
	AspectRatio       string  `json:"aspect_ratio"`
	DriverEngine      string  `json:"driver_engine"` // wan22_s2v (默认) | ditto_fullhead
	Resolution        string  `json:"resolution"`    // 480p (默认) | 512p | 720p
	Framing           string  `json:"framing"`       // full_body | half_body | portrait
	MotionTemplateID  string  `json:"motion_template_id"`
}

// handleLongAudio POST /digital-human/long-audio：模式 2 长音频数字人（切段 -> 逐段动作与口型驱动 + SSE 分段进度 -> 无痕拼接保留原声）。
func (h *Handler) handleLongAudio(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	var req longAudioReq
	var imgAbsPath, audioAbsPath string
	var imgBytes []byte

	if isMultipart(r) {
		if fn, data, found, err := readUploadedFile(r, []string{"image", "portrait"}, maxPortraitBytes); err != nil {
			status, code := http.StatusBadRequest, common.CodeBadRequest
			if isPayloadTooLargeErr(err) {
				status, code = http.StatusRequestEntityTooLarge, common.CodePayloadTooBig
			}
			common.Error(w, status, code, err.Error())
			return
		} else if found {
			a, err := h.saveMediaAsset(r.Context(), claims, "image", "digital_human", fn, "image/png", data, map[string]any{"usage": "long_audio_portrait"})
			if err != nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
				return
			}
			req.ImageAssetID, imgAbsPath, imgBytes = a.ID, a.AbsPath, data
		}
		if afn, adata, afound, aerr := readUploadedFile(r, []string{"audio", "file"}, maxAudioBytes); aerr != nil {
			status, code := http.StatusBadRequest, common.CodeBadRequest
			if isPayloadTooLargeErr(aerr) {
				status, code = http.StatusRequestEntityTooLarge, common.CodePayloadTooBig
			}
			common.Error(w, status, code, aerr.Error())
			return
		} else if afound {
			a, err := h.saveMediaAsset(r.Context(), claims, "audio", "digital_human", afn, mimeForAudioExt(filepath.Ext(afn)), adata, map[string]any{"usage": "long_audio_source"})
			if err != nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
				return
			}
			req.AudioAssetID, audioAbsPath = a.ID, a.AbsPath
		}
		req.AvatarID = strings.TrimSpace(r.FormValue("avatar_id"))
		req.RoleID = strings.TrimSpace(r.FormValue("role_id"))
		req.PerformanceStyle = strings.TrimSpace(r.FormValue("performance_style"))
		req.FixedCamera, _ = strconv.ParseBool(strings.TrimSpace(r.FormValue("fixed_camera")))
		req.Quality = strings.TrimSpace(r.FormValue("quality"))
		req.PerformancePrompt = strings.TrimSpace(r.FormValue("performance_prompt"))
		req.AspectRatio = strings.TrimSpace(r.FormValue("aspect_ratio"))
		req.DriverEngine = strings.TrimSpace(r.FormValue("driver_engine"))
		req.Resolution = strings.TrimSpace(r.FormValue("resolution"))
		req.Framing = strings.TrimSpace(r.FormValue("framing"))
		req.MotionTemplateID = strings.TrimSpace(r.FormValue("motion_template_id"))
		if v, err := strconv.ParseFloat(strings.TrimSpace(r.FormValue("segment_sec")), 64); err == nil && v > 0 {
			req.SegmentSec = v
		}
	} else {
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体 JSON 格式非法")
			return
		}
	}

	if imgAbsPath == "" {
		var err error
		_, imgAbsPath, imgBytes, err = h.resolveAvatarImage(r.Context(), claims.WorkspaceID, req.ImageAssetID, req.AvatarID, req.RoleID)
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			return
		}
	}
	if audioAbsPath == "" {
		if req.AudioAssetID == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请上传完整录音（≤150MB）或传入 audio_asset_id")
			return
		}
		a, err := h.loadAsset(r.Context(), claims.WorkspaceID, req.AudioAssetID)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, err.Error())
			return
		}
		if a.FileSize > maxAudioBytes {
			common.Error(w, http.StatusRequestEntityTooLarge, common.CodePayloadTooBig, "录音文件大小超过 150MB 上限")
			return
		}
		audioAbsPath = a.AbsPath
	}

	if req.SegmentSec <= 0 {
		req.SegmentSec = 7.0
	}
	if req.SegmentSec < 3.0 || req.SegmentSec > 15.0 {
		req.SegmentSec = 7.0
	}
	lipsyncMode := "strong"
	if strings.EqualFold(req.Quality, "balanced") || strings.EqualFold(req.Quality, "fast") {
		lipsyncMode = "light"
	}
	req.DriverEngine = normalizeLivingAvatarEngine(req.DriverEngine)
	if req.DriverEngine == livingEngineH3Ref2VA {
		req.DriverEngine = livingEngineWan22S2V
	}
	req.Resolution = normalizeLivingGenRes(req.Resolution, "480p")
	req.Framing = normalizeLivingFraming(req.Framing, "", h.resolveAvatarFraming(r.Context(), req.AvatarID))
	wDim, hDim := 0, 0
	if req.AspectRatio != "" {
		wDim, hDim = aspectToDims(req.AspectRatio)
	}

	engLabel := livingAvatarEngineLabel(req.DriverEngine)
	snapshot := map[string]any{
		"image_asset_id": req.ImageAssetID, "avatar_id": req.AvatarID, "role_id": req.RoleID,
		"audio_asset_id": req.AudioAssetID, "performance_style": defaultStr(req.PerformanceStyle, "calm"),
		"performance_prompt": req.PerformancePrompt, "aspect_ratio": req.AspectRatio,
		"fixed_camera": req.FixedCamera, "quality": defaultStr(req.Quality, "detail"),
		"lipsync_mode": lipsyncMode, "segment_sec": req.SegmentSec,
		"framing": req.Framing, "motion_template_id": req.MotionTemplateID,
		"driver_engine": req.DriverEngine, "engine_label": engLabel, "resolution": req.Resolution,
	}
	task, err := h.createTaskRecord(r.Context(), &queue.Task{
		WorkspaceID: claims.WorkspaceID, UserID: claims.UserID,
		Module: "digital_human", SubMode: "long_audio", Engine: "srvor_local",
		PricingKey: "digital_human", PricingQuantity: 1,
		Title: "长音频分段口播数字人", Status: queue.StatusQueued,
		Stage: "已进入长音频分段数字人队列", ParamsSnapshot: snapshot,
	})
	if err != nil {
		common.WriteTaskCreateError(w, err)
		return
	}

	go h.runLongAudioTaskWorker(claims, task.ID, req, imgAbsPath, imgBytes, audioAbsPath, lipsyncMode, wDim, hDim)

	common.OK(w, map[string]any{
		"task_id": task.ID, "status": task.Status, "lipsync_mode": lipsyncMode,
		"driver_engine": req.DriverEngine, "engine_label": engLabel, "resolution": req.Resolution,
		"segment_sec": req.SegmentSec, "params_snapshot": snapshot,
	})
}

func (h *Handler) runLongAudioTaskWorker(
	claims *security.Claims, taskID string, req longAudioReq,
	imgAbsPath string, imgBytes []byte, audioAbsPath, lipsyncMode string, wDim, hDim int,
) {
	h.runLongAudioTaskWorkerWithResume(claims, taskID, req, imgAbsPath, imgBytes, audioAbsPath, lipsyncMode, wDim, hDim, false)
}

func (h *Handler) runLongAudioTaskWorkerWithResume(
	claims *security.Claims, taskID string, req longAudioReq,
	imgAbsPath string, imgBytes []byte, audioAbsPath, lipsyncMode string, wDim, hDim int, resume bool,
) {
	defer h.recoverWorkerPanic(claims.WorkspaceID, taskID, "长音频数字人")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Hour)
	if h.d != nil && h.d.Queue != nil {
		h.d.Queue.RegisterWorkspaceCancel(claims.WorkspaceID, taskID, cancel)
		defer h.d.Queue.UnregisterCancel(taskID)
	}
	defer cancel()
	driverEng := normalizeLivingAvatarEngine(req.DriverEngine)
	if driverEng == livingEngineH3Ref2VA {
		driverEng = livingEngineWan22S2V
	}
	framing := normalizeLivingFraming(req.Framing, "", h.resolveAvatarFraming(ctx, req.AvatarID))
	asset, segTotal, effEng, runErr := h.runLivingAvatarLongPipeline(ctx, claims, taskID, longAudioPipelineOpts{
		ImagePath: imgAbsPath, ImageBytes: imgBytes, AudioPath: audioAbsPath,
		SegmentSec: req.SegmentSec, PerformanceStyle: req.PerformanceStyle,
		PerformancePrompt: req.PerformancePrompt, FixedCamera: req.FixedCamera,
		LipsyncMode: lipsyncMode, Width: wDim, Height: hDim, FPS: 16.0,
		Framing: framing, MotionTemplateID: req.MotionTemplateID,
		DriverEngine: driverEng, Resolution: normalizeLivingGenRes(req.Resolution, "480p"),
		EngineLabel: livingAvatarEngineLabel(driverEng), Resume: resume,
	})
	if runErr != nil {
		if h.d != nil && h.d.Queue != nil && h.d.Queue.IsShuttingDown() {
			return
		}
		status := queue.StatusFailed
		if errors.Is(ctx.Err(), context.Canceled) {
			status = queue.StatusCancelled
		}
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, status, 0, 0, segTotal, "长音频数字人任务中止", runErr.Error(), "", nil)
		return
	}
	h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusCompleted, 100, segTotal, segTotal, "长音频数字人合成完成（100% 保留原声）", "", asset.ID, map[string]any{
		"asset_id": asset.ID, "video_url": asset.PublicURL, "seg_total": segTotal,
		"driver_engine": effEng, "engine_label": livingAvatarEngineLabel(effEng),
		"duration_sec": asset.DurationSec, "original_audio_preserved": true,
	})
}
