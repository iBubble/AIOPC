package handlers_avatar_audio

import (
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/srvor"
)

// handleVoiceConvert POST /voices/convert：直连 :29110/v1/voices/convert 实现歌声与人声音色转换（可选保留伴奏）。
func (h *Handler) handleVoiceConvert(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	var voiceID, outFmt, audioAssetID, filename string
	var separateBGM = true
	var diffusionSteps = 16
	var songBytes []byte

	if isMultipart(r) {
		fn, data, found, err := readUploadedFile(r, []string{"song", "audio", "file"}, maxAudioBytes)
		if err != nil {
			status, code := http.StatusBadRequest, common.CodeBadRequest
			if isPayloadTooLargeErr(err) {
				status, code = http.StatusRequestEntityTooLarge, common.CodePayloadTooBig
			}
			common.Error(w, status, code, err.Error())
			return
		}
		if found {
			filename, songBytes = fn, data
		}
		voiceID = strings.TrimSpace(r.FormValue("voice_id"))
		outFmt = strings.TrimSpace(r.FormValue("output_format"))
		audioAssetID = strings.TrimSpace(r.FormValue("audio_asset_id"))
		if v := strings.TrimSpace(r.FormValue("separate_bgm")); v != "" {
			separateBGM, _ = strconv.ParseBool(v)
		}
		if v, err := strconv.Atoi(strings.TrimSpace(r.FormValue("diffusion_steps"))); err == nil && v > 0 {
			diffusionSteps = v
		}
	} else {
		var req struct {
			VoiceID        string `json:"voice_id"`
			AudioAssetID   string `json:"audio_asset_id"`
			OutputFormat   string `json:"output_format"`
			SeparateBGM    *bool  `json:"separate_bgm"`
			DiffusionSteps int    `json:"diffusion_steps"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体 JSON 格式非法")
			return
		}
		voiceID, outFmt, audioAssetID = strings.TrimSpace(req.VoiceID), strings.TrimSpace(req.OutputFormat), strings.TrimSpace(req.AudioAssetID)
		if req.SeparateBGM != nil {
			separateBGM = *req.SeparateBGM
		}
		if req.DiffusionSteps > 0 {
			diffusionSteps = req.DiffusionSteps
		}
	}

	if len(songBytes) == 0 && audioAssetID != "" {
		a, err := h.loadAsset(r.Context(), claims.WorkspaceID, audioAssetID)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, err.Error())
			return
		}
		b, err := os.ReadFile(a.AbsPath)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "读取音频资产失败")
			return
		}
		filename, songBytes = a.Filename, b
	}
	if len(songBytes) == 0 {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请上传源人声/歌曲音频或传入 audio_asset_id")
		return
	}
	if outFmt == "" {
		outFmt = "mp3"
	}
	remoteID, _, err := h.resolveRemoteVoiceID(r.Context(), claims.WorkspaceID, voiceID)
	if err != nil {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
		return
	}
	res, err := h.d.SRVOR.ConvertVoice(r.Context(), srvor.FilePart{Filename: filename, Data: songBytes}, remoteID, outFmt, separateBGM, diffusionSteps)
	if err != nil || !res.IsBinary || len(res.BinaryData) == 0 {
		msg := "人声/歌声变声服务调用失败"
		if err != nil {
			msg += ": " + err.Error()
		}
		common.Error(w, http.StatusBadGateway, common.CodeUpstream, msg)
		return
	}
	asset, err := h.saveMediaAsset(r.Context(), claims, "audio", "voice", "converted."+outFmt, mimeForAudioExt(outFmt), res.BinaryData, map[string]any{
		"op": "convert", "voice_id": voiceID, "remote_voice_id": remoteID, "separate_bgm": separateBGM,
	})
	if err != nil {
		common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
		return
	}
	common.OK(w, map[string]any{
		"asset_id": asset.ID, "audio_url": asset.PublicURL, "duration_sec": asset.DurationSec,
		"voice_id": voiceID, "remote_voice_id": remoteID, "separate_bgm": separateBGM, "format": outFmt,
	})
}

// handleVoiceSeparate POST /voices/separate：直连 :29110/v1/voices/separate-vocals 提取纯净人声 WAV 音轨。
func (h *Handler) handleVoiceSeparate(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	var filename, audioAssetID string
	var songBytes []byte

	if isMultipart(r) {
		fn, data, found, err := readUploadedFile(r, []string{"song", "audio", "file"}, maxAudioBytes)
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			return
		}
		if found {
			filename, songBytes = fn, data
		}
		audioAssetID = strings.TrimSpace(r.FormValue("audio_asset_id"))
	} else {
		var req struct {
			AudioAssetID string `json:"audio_asset_id"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体 JSON 格式非法")
			return
		}
		audioAssetID = strings.TrimSpace(req.AudioAssetID)
	}
	if len(songBytes) == 0 && audioAssetID != "" {
		a, err := h.loadAsset(r.Context(), claims.WorkspaceID, audioAssetID)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, err.Error())
			return
		}
		b, err := os.ReadFile(a.AbsPath)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "读取音频资产失败")
			return
		}
		filename, songBytes = a.Filename, b
	}
	if len(songBytes) == 0 {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请上传待分离的音频或提供 audio_asset_id")
		return
	}
	res, err := h.d.SRVOR.SeparateVocals(r.Context(), srvor.FilePart{Filename: filename, Data: songBytes})
	if err != nil || !res.IsBinary || len(res.BinaryData) == 0 {
		msg := "人声伴奏分离失败"
		if err != nil {
			msg += ": " + err.Error()
		}
		common.Error(w, http.StatusBadGateway, common.CodeUpstream, msg)
		return
	}
	asset, err := h.saveMediaAsset(r.Context(), claims, "audio", "voice", "vocals_only.wav", "audio/wav", res.BinaryData, map[string]any{"op": "separate_vocals"})
	if err != nil {
		common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
		return
	}
	common.OK(w, map[string]any{
		"asset_id": asset.ID, "vocals_url": asset.PublicURL, "audio_url": asset.PublicURL,
		"duration_sec": asset.DurationSec, "format": "wav",
	})
}
