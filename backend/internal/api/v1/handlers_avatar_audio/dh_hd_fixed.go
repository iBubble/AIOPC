package handlers_avatar_audio

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
)

type hdFixedReq struct {
	MainImageAssetID       string `json:"main_image_asset_id"`
	SideImageAssetID       string `json:"side_image_asset_id"`
	AuxFaceAssetID         string `json:"aux_face_asset_id"`
	AvatarID               string `json:"avatar_id"`
	AudioAssetID           string `json:"audio_asset_id"`
	Script                 string `json:"script"`
	Language               string `json:"language"`
	VoiceSource            string `json:"voice_source"`
	VoiceID                string `json:"voice_id"`
	TempAudioAssetID       string `json:"temp_audio_asset_id"`
	Dialect                string `json:"dialect"`
	ExpressionStyle        string `json:"expression_style"`
	PerformancePrompt      string `json:"performance_prompt"`
	SamplingMode           string `json:"sampling_mode"` // spatial_tile | full_stream | full_frame | full_offload
	AspectRatio            string `json:"aspect_ratio"`  // 默认 2:3 (576x864)
	DriverEngine           string `json:"driver_engine"` // wan22_s2v (默认) | ditto_fullhead | h3_ref2va
	Resolution             string `json:"resolution"`    // 默认 720p (480p 生成 + 可选超分)
	Framing                string `json:"framing"`       // full_body | half_body | portrait
	MotionTemplateID       string `json:"motion_template_id"`
	AutoDurationMatch24FPS *bool  `json:"auto_duration_match_24fps"`
	DurationSec            int    `json:"duration_sec"`
	Seed                   *int64 `json:"seed"`
}

// handleHDFixed POST /digital-human/hd-fixed：模式 5 高清固定镜头·试用（主图+可选侧脸图 + 3-12s 音频 24fps 帧数对齐 + H3 fl2va + Ditto）。
func (h *Handler) handleHDFixed(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	var req hdFixedReq
	var mainFilename, mainAbsPath, sideFilename string
	var mainBytes, sideBytes []byte
	var audioAsset *assetInfo

	if isMultipart(r) {
		if fn, data, found, err := readUploadedFile(r, []string{"main_image", "image", "portrait"}, maxPortraitBytes); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			return
		} else if found {
			a, err := h.saveMediaAsset(r.Context(), claims, "image", "digital_human", fn, "image/png", data, map[string]any{"usage": "hd_fixed_main"})
			if err != nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
				return
			}
			req.MainImageAssetID, mainFilename, mainAbsPath, mainBytes = a.ID, fn, a.AbsPath, data
		}
		if sfn, sdata, sfound, serr := readUploadedFile(r, []string{"side_image", "aux_face", "aux_face_image", "aux_image"}, maxPortraitBytes); serr != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, serr.Error())
			return
		} else if sfound {
			sa, saErr := h.saveMediaAsset(r.Context(), claims, "image", "digital_human", sfn, "image/png", sdata, map[string]any{"usage": "hd_fixed_side"})
			if saErr != nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, saErr.Error())
				return
			}
			req.SideImageAssetID, req.AuxFaceAssetID, sideFilename, sideBytes = sa.ID, sa.ID, sfn, sdata
		}
		if afn, adata, afound, aerr := readUploadedFile(r, []string{"audio"}, maxShortAudio); aerr != nil {
			status, code := http.StatusBadRequest, common.CodeBadRequest
			if isPayloadTooLargeErr(aerr) {
				status, code = http.StatusRequestEntityTooLarge, common.CodePayloadTooBig
			}
			common.Error(w, status, code, aerr.Error())
			return
		} else if afound {
			a, err := h.saveMediaAsset(r.Context(), claims, "audio", "digital_human", afn, mimeForAudioExt(filepath.Ext(afn)), adata, map[string]any{"usage": "hd_fixed_audio"})
			if err != nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
				return
			}
			audioAsset, req.AudioAssetID = a, a.ID
		}
		req.AvatarID = strings.TrimSpace(r.FormValue("avatar_id"))
		req.MainImageAssetID = defaultStr(req.MainImageAssetID, r.FormValue("main_image_asset_id"))
		req.SideImageAssetID = defaultStr(req.SideImageAssetID, r.FormValue("side_image_asset_id"))
		req.AuxFaceAssetID = defaultStr(req.AuxFaceAssetID, r.FormValue("aux_face_asset_id"))
		req.AudioAssetID = defaultStr(req.AudioAssetID, r.FormValue("audio_asset_id"))
		req.Script = strings.TrimSpace(r.FormValue("script"))
		req.Language = strings.TrimSpace(r.FormValue("language"))
		req.VoiceSource = strings.TrimSpace(r.FormValue("voice_source"))
		req.VoiceID = strings.TrimSpace(r.FormValue("voice_id"))
		req.TempAudioAssetID = strings.TrimSpace(r.FormValue("temp_audio_asset_id"))
		req.Dialect = strings.TrimSpace(r.FormValue("dialect"))
		req.ExpressionStyle = strings.TrimSpace(r.FormValue("expression_style"))
		req.PerformancePrompt = strings.TrimSpace(r.FormValue("performance_prompt"))
		req.SamplingMode = strings.TrimSpace(r.FormValue("sampling_mode"))
		req.AspectRatio = strings.TrimSpace(r.FormValue("aspect_ratio"))
		req.DriverEngine = strings.TrimSpace(r.FormValue("driver_engine"))
		req.Resolution = strings.TrimSpace(r.FormValue("resolution"))
		req.Framing = strings.TrimSpace(r.FormValue("framing"))
		req.MotionTemplateID = strings.TrimSpace(r.FormValue("motion_template_id"))
		if v := strings.TrimSpace(r.FormValue("auto_duration_match_24fps")); v != "" {
			if b, err := strconv.ParseBool(v); err == nil {
				req.AutoDurationMatch24FPS = &b
			}
		}
		if v, err := strconv.Atoi(strings.TrimSpace(r.FormValue("duration_sec"))); err == nil && v > 0 {
			req.DurationSec = v
		}
		if v, err := strconv.ParseInt(strings.TrimSpace(r.FormValue("seed")), 10, 64); err == nil {
			req.Seed = &v
		}
	} else {
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体 JSON 格式非法")
			return
		}
	}

	if len(mainBytes) == 0 {
		var err error
		mainFilename, mainAbsPath, mainBytes, err = h.resolveAvatarImage(r.Context(), claims.WorkspaceID, req.MainImageAssetID, req.AvatarID, "")
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			return
		}
	}
	req.SideImageAssetID = defaultStr(req.SideImageAssetID, req.AuxFaceAssetID)
	req.AuxFaceAssetID = req.SideImageAssetID
	if len(sideBytes) == 0 && req.SideImageAssetID != "" {
		sa, err := h.loadAsset(r.Context(), claims.WorkspaceID, req.SideImageAssetID)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "未找到辅助侧脸参考图: "+err.Error())
			return
		}
		if b, rErr := os.ReadFile(sa.AbsPath); rErr == nil {
			sideFilename, sideBytes = sa.Filename, b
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
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请提供 3–12 秒口播音频或填写待合成台词")
		return
	}

	autoMatch24 := true
	if req.AutoDurationMatch24FPS != nil {
		autoMatch24 = *req.AutoDurationMatch24FPS
	}
	var audioDur float64
	if audioAsset != nil {
		audioDur = audioAsset.DurationSec
		if audioDur <= 0 {
			audioDur = h.probeDurationSec(r.Context(), audioAsset.AbsPath, nil)
		}
		if audioDur > 0 && (audioDur < 3.0 || audioDur > 12.05) {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, fmt.Sprintf("高清固定镜头音频时长为 %.1f 秒，必须在 3–12 秒范围内", audioDur))
			return
		}
	} else {
		_, audioDur = recommendDurationByChars(req.Script, req.Language)
		if audioDur < 3.0 {
			audioDur = 3.0
		}
		if audioDur > 12.0 {
			audioDur = 12.0
		}
	}
	if !autoMatch24 && req.DurationSec > 0 {
		if req.DurationSec < 3 || req.DurationSec > 12 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "高清固定镜头自定义时长必须在 3–12 秒范围内")
			return
		}
		audioDur = float64(req.DurationSec)
	}
	alignedFrames, alignedSec := alignFrames24FPS(audioDur)

	if req.SamplingMode == "" {
		req.SamplingMode = "spatial_tile"
	}
	if req.AspectRatio == "" {
		req.AspectRatio = "2:3"
	}
	req.DriverEngine = normalizeLivingAvatarEngine(req.DriverEngine)
	req.Resolution = normalizeLivingGenRes(req.Resolution, "720p")
	req.Framing = normalizeLivingFraming(req.Framing, "upper_body", h.resolveAvatarFraming(r.Context(), req.AvatarID))
	wDim, hDim := aspectToDims(req.AspectRatio)

	snapshot := map[string]any{
		"main_image_asset_id": req.MainImageAssetID, "side_image_asset_id": req.SideImageAssetID,
		"aux_face_asset_id": req.AuxFaceAssetID, "has_aux_face": len(sideBytes) > 0,
		"avatar_id": req.AvatarID, "audio_asset_id": req.AudioAssetID, "script": req.Script,
		"language": defaultStr(req.Language, "zh"), "voice_source": req.VoiceSource, "voice_id": req.VoiceID, "temp_audio_asset_id": req.TempAudioAssetID, "dialect": req.Dialect,
		"expression_style": req.ExpressionStyle, "performance_prompt": req.PerformancePrompt, "sampling_mode": req.SamplingMode,
		"framing": req.Framing, "motion_template_id": req.MotionTemplateID,
		"driver_engine": req.DriverEngine, "engine_label": livingAvatarEngineLabel(req.DriverEngine),
		"resolution": req.Resolution, "aspect_ratio": req.AspectRatio, "width": wDim, "height": hDim,
		"fps": 24, "aligned_frames": alignedFrames, "aligned_duration_sec": alignedSec,
		"auto_duration_match_24fps": autoMatch24,
	}
	if req.Seed != nil {
		snapshot["seed"] = *req.Seed
	}
	task, err := h.createTaskRecord(r.Context(), &queue.Task{
		WorkspaceID: claims.WorkspaceID, UserID: claims.UserID,
		Module: "digital_human", SubMode: "hd_fixed", Engine: "srvor_local",
		PricingKey: "digital_human", PricingQuantity: 1,
		Title: "高清固定镜头数字人", Status: queue.StatusQueued,
		Stage: "已进入高清固定镜头生成队列", ParamsSnapshot: snapshot,
	})
	if err != nil {
		common.WriteTaskCreateError(w, err)
		return
	}

	go h.runHDFixedWorker(claims, task.ID, req, mainFilename, mainAbsPath, mainBytes, sideFilename, sideBytes, audioAsset, alignedFrames, alignedSec, wDim, hDim)

	common.OK(w, map[string]any{
		"task_id": task.ID, "status": task.Status, "fps": 24,
		"aligned_frames": alignedFrames, "aligned_duration_sec": alignedSec,
		"auto_duration_match_24fps": autoMatch24,
		"aux_face_asset_id":         req.AuxFaceAssetID, "has_aux_face": len(sideBytes) > 0,
		"width": wDim, "height": hDim, "sampling_mode": req.SamplingMode,
		"params_snapshot": snapshot,
	})
}
