package handlers_avatar_audio

import (
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
)

type videoAvatarReq struct {
	VideoAssetID      string `json:"video_asset_id"`
	AudioAssetID      string `json:"audio_asset_id"`
	DriveMode         string `json:"drive_mode"` // video_motion | first_frame_segmented
	Script            string `json:"script"`
	VoiceSource       string `json:"voice_source"`
	VoiceID           string `json:"voice_id"`
	TempAudioAssetID  string `json:"temp_audio_asset_id"`
	Dialect           string `json:"dialect"`
	Language          string `json:"language"`
	LipsyncMode       string `json:"lipsync_mode"` // strong | light
	PerformanceStyle  string `json:"performance_style"`
	PerformancePrompt string `json:"performance_prompt"`
}

// handleVideoAvatar POST /digital-human/video-avatar：模式 3 视频人物口播（video_motion 原动作 ≤5s 或 first_frame_segmented 首帧长分段）。
func (h *Handler) handleVideoAvatar(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	var req videoAvatarReq
	var videoAsset, audioAsset *assetInfo

	if isMultipart(r) {
		if fn, data, found, err := readUploadedFile(r, []string{"video", "file"}, maxVideoBytes); err != nil {
			status, code := http.StatusBadRequest, common.CodeBadRequest
			if isPayloadTooLargeErr(err) {
				status, code = http.StatusRequestEntityTooLarge, common.CodePayloadTooBig
			}
			common.Error(w, status, code, err.Error())
			return
		} else if found {
			a, err := h.saveMediaAsset(r.Context(), claims, "video", "digital_human", fn, "video/mp4", data, map[string]any{"usage": "video_avatar_source"})
			if err != nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
				return
			}
			videoAsset, req.VideoAssetID = a, a.ID
		}
		if afn, adata, afound, aerr := readUploadedFile(r, []string{"audio"}, maxAudioBytes); aerr != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, aerr.Error())
			return
		} else if afound {
			a, err := h.saveMediaAsset(r.Context(), claims, "audio", "digital_human", afn, mimeForAudioExt(filepath.Ext(afn)), adata, map[string]any{"usage": "video_avatar_audio"})
			if err != nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
				return
			}
			audioAsset, req.AudioAssetID = a, a.ID
		}
		req.DriveMode = strings.TrimSpace(r.FormValue("drive_mode"))
		req.Script = strings.TrimSpace(r.FormValue("script"))
		req.VoiceSource = strings.TrimSpace(r.FormValue("voice_source"))
		req.VoiceID = strings.TrimSpace(r.FormValue("voice_id"))
		req.TempAudioAssetID = strings.TrimSpace(r.FormValue("temp_audio_asset_id"))
		req.Dialect = strings.TrimSpace(r.FormValue("dialect"))
		req.Language = strings.TrimSpace(r.FormValue("language"))
		req.LipsyncMode = strings.TrimSpace(r.FormValue("lipsync_mode"))
		req.PerformanceStyle = strings.TrimSpace(r.FormValue("performance_style"))
		req.PerformancePrompt = strings.TrimSpace(r.FormValue("performance_prompt"))
	} else {
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体 JSON 格式非法")
			return
		}
	}

	if videoAsset == nil {
		if req.VideoAssetID == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请上传人物原视频（≤150MB）或传入 video_asset_id")
			return
		}
		var err error
		videoAsset, err = h.loadAsset(r.Context(), claims.WorkspaceID, req.VideoAssetID)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, err.Error())
			return
		}
	}
	if audioAsset == nil && req.AudioAssetID != "" {
		var err error
		audioAsset, err = h.loadAsset(r.Context(), claims.WorkspaceID, req.AudioAssetID)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, err.Error())
			return
		}
	}
	if audioAsset == nil && strings.TrimSpace(req.Script) == "" {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请上传驱动配音或填写待合成口播文字（≤200 字）")
		return
	}
	if utf8.RuneCountInString(req.Script) > 200 {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "文字合成口播台词不能超过 200 字")
		return
	}

	if req.DriveMode == "" {
		req.DriveMode = "video_motion"
	}
	if req.DriveMode != "video_motion" && req.DriveMode != "first_frame_segmented" {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "drive_mode 仅支持 video_motion 或 first_frame_segmented")
		return
	}
	if req.LipsyncMode == "" {
		req.LipsyncMode = "strong"
	}

	// video_motion 模式同步校验：配音 ≤5s 且 原视频时长 ≥ 音频时长
	if req.DriveMode == "video_motion" && audioAsset != nil {
		aDur := audioAsset.DurationSec
		if aDur <= 0 {
			aDur = h.probeDurationSec(r.Context(), audioAsset.AbsPath, nil)
		}
		vDur := videoAsset.DurationSec
		if vDur <= 0 {
			vDur = h.probeDurationSec(r.Context(), videoAsset.AbsPath, nil)
		}
		if aDur > 5.05 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, fmt.Sprintf("原视频动作参考模式要求配音 ≤5 秒（当前 %.1f 秒），更长口播请切换 first_frame_segmented", aDur))
			return
		}
		if vDur > 0 && aDur > 0 && vDur+0.05 < aDur {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, fmt.Sprintf("原视频时长（%.1f 秒）必须不少于配音时长（%.1f 秒）", vDur, aDur))
			return
		}
	}

	snapshot := map[string]any{
		"video_asset_id": videoAsset.ID, "audio_asset_id": req.AudioAssetID,
		"drive_mode": req.DriveMode, "script": req.Script, "lipsync_mode": req.LipsyncMode,
		"voice_source": req.VoiceSource, "voice_id": req.VoiceID, "temp_audio_asset_id": req.TempAudioAssetID,
		"dialect": req.Dialect, "language": req.Language, "performance_style": req.PerformanceStyle,
		"performance_prompt": req.PerformancePrompt,
	}
	task, err := h.createTaskRecord(r.Context(), &queue.Task{
		WorkspaceID: claims.WorkspaceID, UserID: claims.UserID,
		Module: "digital_human", SubMode: "video_avatar_" + req.DriveMode, Engine: "srvor_local",
		PricingKey: "digital_human", PricingQuantity: 1,
		Title: "视频人物口播 · " + req.DriveMode, Status: queue.StatusQueued,
		Stage: "已进入视频人物口播队列", ParamsSnapshot: snapshot,
	})
	if err != nil {
		common.WriteTaskCreateError(w, err)
		return
	}

	go h.runVideoAvatarWorker(claims, task.ID, req, videoAsset, audioAsset)

	common.OK(w, map[string]any{
		"task_id": task.ID, "status": task.Status, "drive_mode": req.DriveMode, "params_snapshot": snapshot,
	})
}
