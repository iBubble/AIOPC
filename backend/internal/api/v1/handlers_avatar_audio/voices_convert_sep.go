package handlers_avatar_audio

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/srvor"
)

// handleVoiceConvert POST /voices/convert：直连 :29110/v1/voices/convert 实现歌声与人声音色转换，并支持半音移调（pitch_shift / semitone_shift）。
func (h *Handler) handleVoiceConvert(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	var voiceID, outFmt, audioAssetID, filename string
	var separateBGM = true
	var diffusionSteps = 16
	var pitchShift float64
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
		psStr := defaultStr(r.FormValue("pitch_shift"), r.FormValue("semitone_shift"))
		if psStr != "" {
			if v, err := strconv.ParseFloat(psStr, 64); err == nil {
				pitchShift = v
			}
		}
	} else {
		var req struct {
			VoiceID        string   `json:"voice_id"`
			AudioAssetID   string   `json:"audio_asset_id"`
			OutputFormat   string   `json:"output_format"`
			SeparateBGM    *bool    `json:"separate_bgm"`
			DiffusionSteps int      `json:"diffusion_steps"`
			PitchShift     *float64 `json:"pitch_shift"`
			SemitoneShift  *float64 `json:"semitone_shift"`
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
		if req.PitchShift != nil {
			pitchShift = *req.PitchShift
		} else if req.SemitoneShift != nil {
			pitchShift = *req.SemitoneShift
		}
	}
	if pitchShift < -12 {
		pitchShift = -12
	}
	if pitchShift > 12 {
		pitchShift = 12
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
	if h.d == nil || h.d.SRVOR == nil {
		common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "变声服务客户端未就绪")
		return
	}
	if !common.PrecheckSyncPoints(w, r, h.d, claims, "voice_convert", 1) {
		return
	}
	genStart := time.Now()
	res, err := h.d.SRVOR.ConvertVoice(r.Context(), srvor.FilePart{Filename: filename, Data: songBytes}, remoteID, outFmt, separateBGM, diffusionSteps)
	if err != nil || !res.IsBinary || len(res.BinaryData) == 0 {
		msg := "人声/歌声变声服务调用失败"
		if err != nil {
			msg += ": " + err.Error()
		}
		common.Error(w, http.StatusBadGateway, common.CodeUpstream, msg)
		return
	}
	finalAudio := res.BinaryData
	pitchApplied := false
	if math.Abs(pitchShift) >= 0.01 {
		shifted, pErr := applyPitchShiftFFmpeg(r.Context(), finalAudio, outFmt, pitchShift)
		if pErr != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "应用半音移调失败: "+pErr.Error())
			return
		}
		finalAudio = shifted
		pitchApplied = true
	}
	genEnd := time.Now()
	genDurMs := max(int64(1), genEnd.Sub(genStart).Milliseconds())
	asset, err := h.saveMediaAsset(r.Context(), claims, "audio", "voice", "converted."+outFmt, mimeForAudioExt(outFmt), finalAudio, map[string]any{
		"op": "convert", "voice_id": voiceID, "remote_voice_id": remoteID,
		"separate_bgm": separateBGM, "pitch_shift": pitchShift, "pitch_shift_applied": pitchApplied,
		"generation_started_at": genStart, "generation_finished_at": genEnd, "generation_duration_ms": genDurMs,
	})
	if err != nil {
		common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
		return
	}
	_ = common.CommitSyncPoints(r.Context(), h.d, claims, "voice_convert", voiceID, 1)
	common.OK(w, map[string]any{
		"asset_id": asset.ID, "audio_url": asset.PublicURL, "duration_sec": asset.DurationSec,
		"voice_id": voiceID, "remote_voice_id": remoteID, "separate_bgm": separateBGM,
		"pitch_shift": pitchShift, "pitch_shift_applied": pitchApplied, "format": outFmt,
		"started_at": genStart, "finished_at": genEnd, "generation_duration_ms": genDurMs,
	})
}

// buildPitchShiftFilter 构造等时长半音移调 FFmpeg 滤镜链（asetrate 移调 + aresample 恢复采样率 + 级联 atempo 保持原速不变）。
func buildPitchShiftFilter(semitones float64, sampleRate int) string {
	if sampleRate <= 0 {
		sampleRate = 44100
	}
	factor := math.Pow(2.0, semitones/12.0)
	inv := 1.0 / factor
	atempoChain := []string{}
	rem := inv
	for rem > 2.0 {
		atempoChain = append(atempoChain, "atempo=2.0")
		rem /= 2.0
	}
	for rem < 0.5 {
		atempoChain = append(atempoChain, "atempo=0.5")
		rem /= 0.5
	}
	atempoChain = append(atempoChain, fmt.Sprintf("atempo=%.6f", rem))
	return fmt.Sprintf("asetrate=%.2f,aresample=%d,%s", float64(sampleRate)*factor, sampleRate, strings.Join(atempoChain, ","))
}

// applyPitchShiftFFmpeg 调用本机 FFmpeg 对变声音频执行真实半音移调，保持时长与输出格式不变。
func applyPitchShiftFFmpeg(ctx context.Context, audioBytes []byte, outFmt string, semitones float64) ([]byte, error) {
	ffmpegBin, err := exec.LookPath("ffmpeg")
	if err != nil {
		return nil, fmt.Errorf("未检测到 ffmpeg，无法执行 %.1f 半音移调", semitones)
	}
	tmpDir, err := os.MkdirTemp("", "opc-pitch-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)
	ext := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(outFmt)), ".")
	if ext == "" {
		ext = "mp3"
	}
	inPath := filepath.Join(tmpDir, "in."+ext)
	outPath := filepath.Join(tmpDir, "out."+ext)
	if err := os.WriteFile(inPath, audioBytes, 0o600); err != nil {
		return nil, err
	}
	af := buildPitchShiftFilter(semitones, 44100)
	args := []string{"-y", "-hide_banner", "-loglevel", "error", "-i", inPath, "-af", af, outPath}
	cmd := exec.CommandContext(ctx, ffmpegBin, args...)
	if out, runErr := cmd.CombinedOutput(); runErr != nil {
		return nil, fmt.Errorf("ffmpeg 半音移调失败: %v (%s)", runErr, strings.TrimSpace(string(out)))
	}
	return os.ReadFile(outPath)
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
	if h.d == nil || h.d.SRVOR == nil {
		common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "人声分离服务客户端未就绪")
		return
	}
	if !common.PrecheckSyncPoints(w, r, h.d, claims, "voice_separate", 1) {
		return
	}
	genStart := time.Now()
	res, err := h.d.SRVOR.SeparateVocals(r.Context(), srvor.FilePart{Filename: filename, Data: songBytes})
	genEnd := time.Now()
	genDurMs := max(int64(1), genEnd.Sub(genStart).Milliseconds())
	if err != nil || !res.IsBinary || len(res.BinaryData) == 0 {
		msg := "人声伴奏分离失败"
		if err != nil {
			msg += ": " + err.Error()
		}
		common.Error(w, http.StatusBadGateway, common.CodeUpstream, msg)
		return
	}
	asset, err := h.saveMediaAsset(r.Context(), claims, "audio", "voice", "vocals_only.wav", "audio/wav", res.BinaryData, map[string]any{
		"op": "separate_vocals", "generation_started_at": genStart, "generation_finished_at": genEnd, "generation_duration_ms": genDurMs,
	})
	if err != nil {
		common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
		return
	}
	_ = common.CommitSyncPoints(r.Context(), h.d, claims, "voice_separate", filename, 1)
	common.OK(w, map[string]any{
		"asset_id": asset.ID, "vocals_url": asset.PublicURL, "audio_url": asset.PublicURL,
		"duration_sec": asset.DurationSec, "format": "wav",
		"started_at": genStart, "finished_at": genEnd, "generation_duration_ms": genDurMs,
	})
}
