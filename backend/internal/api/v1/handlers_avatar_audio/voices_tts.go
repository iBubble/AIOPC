package handlers_avatar_audio

import (
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/srvor"
)

// handleVoiceTTS POST /voices/tts：支持 voice_id+方言调 :29110/v1/voices/tts-clone，或零样本参考音频直调 :29111/v1/tts-dialect。
func (h *Handler) handleVoiceTTS(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	var text, voiceID, dialect, language, rate, outFmt, refAssetID string
	var autoPitch = true
	var autoTranslate = false
	var diffusionSteps = 12
	var speed = 1.0
	var refPart *srvor.FilePart

	if isMultipart(r) {
		fn, data, found, err := readUploadedFile(r, []string{"prompt_wav", "reference_audio", "audio", "file"}, 32<<20)
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			return
		}
		if found {
			refPart = &srvor.FilePart{Filename: fn, Data: data}
		}
		text = strings.TrimSpace(r.FormValue("text"))
		voiceID = strings.TrimSpace(r.FormValue("voice_id"))
		dialect = strings.TrimSpace(r.FormValue("dialect"))
		language = strings.TrimSpace(r.FormValue("language"))
		rate = strings.TrimSpace(r.FormValue("rate"))
		outFmt = strings.TrimSpace(r.FormValue("output_format"))
		refAssetID = strings.TrimSpace(r.FormValue("reference_asset_id"))
		if v := strings.TrimSpace(r.FormValue("auto_pitch")); v != "" {
			autoPitch, _ = strconv.ParseBool(v)
		}
		if v := strings.TrimSpace(r.FormValue("auto_translate")); v != "" {
			autoTranslate, _ = strconv.ParseBool(v)
		}
		if v, err := strconv.Atoi(strings.TrimSpace(r.FormValue("diffusion_steps"))); err == nil && v > 0 {
			diffusionSteps = v
		}
		if v, err := strconv.ParseFloat(strings.TrimSpace(r.FormValue("speed")), 64); err == nil && v > 0 {
			speed = v
		}
	} else {
		var req struct {
			Text             string  `json:"text"`
			VoiceID          string  `json:"voice_id"`
			Dialect          string  `json:"dialect"`
			Language         string  `json:"language"`
			AutoTranslate    bool    `json:"auto_translate"`
			Rate             string  `json:"rate"`
			OutputFormat     string  `json:"output_format"`
			AutoPitch        *bool   `json:"auto_pitch"`
			DiffusionSteps   int     `json:"diffusion_steps"`
			Speed            float64 `json:"speed"`
			ReferenceAssetID string  `json:"reference_asset_id"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体 JSON 格式非法")
			return
		}
		text, voiceID, dialect, language, rate, outFmt, refAssetID = strings.TrimSpace(req.Text), strings.TrimSpace(req.VoiceID),
			strings.TrimSpace(req.Dialect), strings.TrimSpace(req.Language), strings.TrimSpace(req.Rate), strings.TrimSpace(req.OutputFormat), strings.TrimSpace(req.ReferenceAssetID)
		autoTranslate = req.AutoTranslate
		if req.AutoPitch != nil {
			autoPitch = *req.AutoPitch
		}
		if req.DiffusionSteps > 0 {
			diffusionSteps = req.DiffusionSteps
		}
		if req.Speed > 0 {
			speed = req.Speed
		}
	}

	if text == "" {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请输入待合成文本（text）")
		return
	}
	if h.d == nil || h.d.SRVOR == nil {
		common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "语音合成服务客户端未就绪")
		return
	}
	if !common.PrecheckSyncPoints(w, r, h.d, claims, "voice_tts", 1) {
		return
	}
	translated := false
	if autoTranslate || (language != "" && strings.ToLower(language) != "zh" && strings.ToLower(language) != "zh-cn") {
		if tr, did, trErr := h.translateIfForeign(r.Context(), text, language); trErr == nil && tr != "" {
			text, translated = tr, did
		}
	}
	if dialect == "" {
		dialect = "standard"
	}
	if outFmt == "" {
		outFmt = "mp3"
	}
	if refPart == nil && refAssetID != "" {
		asset, err := h.loadAsset(r.Context(), claims.WorkspaceID, refAssetID)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, err.Error())
			return
		}
		b, err := os.ReadFile(asset.AbsPath)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "读取参考音频失败")
			return
		}
		refPart = &srvor.FilePart{Filename: asset.Filename, Data: b}
	}

	// 零样本参考音频 -> 直连 :29111/v1/tts-dialect (CosyVoice3)
	if refPart != nil {
		genStart := time.Now()
		res, err := h.d.SRVOR.CosyVoiceZeroShotDialect(r.Context(), text, dialect, speed, *refPart)
		genEnd := time.Now()
		genDurMs := max(int64(1), genEnd.Sub(genStart).Milliseconds())
		if err != nil || !res.IsBinary || len(res.BinaryData) == 0 {
			msg := "零样本方言合成失败"
			if err != nil {
				msg += ": " + err.Error()
			}
			common.Error(w, http.StatusBadGateway, common.CodeUpstream, msg)
			return
		}
		asset, err := h.saveMediaAsset(r.Context(), claims, "audio", "voice", "cosy_tts.wav", "audio/wav", res.BinaryData, map[string]any{
			"engine": "cosyvoice3_zero_shot", "dialect": dialect,
			"generation_started_at": genStart, "generation_finished_at": genEnd, "generation_duration_ms": genDurMs,
		})
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		_ = common.CommitSyncPoints(r.Context(), h.d, claims, "voice_tts", "零样本TTS", 1)
		common.OK(w, map[string]any{
			"asset_id": asset.ID, "audio_url": asset.PublicURL, "duration_sec": asset.DurationSec,
			"dialect": dialect, "engine": "cosyvoice3_zero_shot", "format": "wav",
			"started_at": genStart, "finished_at": genEnd, "generation_duration_ms": genDurMs,
		})
		return
	}

	// 已学习声纹/系统内置声纹 -> 调 :29110/v1/voices/tts-clone (application/x-www-form-urlencoded)
	remoteID, _, err := h.resolveRemoteVoiceID(r.Context(), claims.WorkspaceID, voiceID)
	if err != nil {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
		return
	}
	genStart := time.Now()
	res, err := h.d.SRVOR.TTSClone(r.Context(), text, remoteID, dialect, rate, outFmt, autoPitch, diffusionSteps)
	genEnd := time.Now()
	genDurMs := max(int64(1), genEnd.Sub(genStart).Milliseconds())
	if err != nil || !res.IsBinary || len(res.BinaryData) == 0 {
		msg := "调用 VoiceClone TTS 合成失败"
		if err != nil {
			msg += ": " + err.Error()
		}
		common.Error(w, http.StatusBadGateway, common.CodeUpstream, msg)
		return
	}
	ext := strings.TrimPrefix(strings.ToLower(outFmt), ".")
	asset, err := h.saveMediaAsset(r.Context(), claims, "audio", "voice", "tts_"+filepath.Base(remoteID)+"."+ext, mimeForAudioExt(ext), res.BinaryData, map[string]any{
		"engine": "srvor_voiceclone", "voice_id": voiceID, "remote_voice_id": remoteID, "dialect": dialect,
		"generation_started_at": genStart, "generation_finished_at": genEnd, "generation_duration_ms": genDurMs,
	})
	if err != nil {
		common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
		return
	}
	_ = common.CommitSyncPoints(r.Context(), h.d, claims, "voice_tts", voiceID, 1)
	common.OK(w, map[string]any{
		"asset_id": asset.ID, "audio_url": asset.PublicURL, "duration_sec": asset.DurationSec,
		"voice_id": voiceID, "remote_voice_id": remoteID, "dialect": dialect, "language": language,
		"final_text": text, "translated": translated, "format": ext,
		"engine": "srvor_voiceclone", "elapsed_ms": res.Headers["X-Voiceclone-Elapsed-Ms"],
		"started_at": genStart, "finished_at": genEnd, "generation_duration_ms": genDurMs,
	})
}
