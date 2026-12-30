package handlers_avatar_audio

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/srvor"
)

// handleAudioSTT POST /audio/stt：接收浏览器 F1 悬浮球或页内录音（WebM/WAV/MP3），必要转码后调 :29196/v1/subtitles/extract 返回中文识别文本。
func (h *Handler) handleAudioSTT(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	startAt := time.Now()
	var filename, langs, prompt, audioAssetID string
	var rawBytes []byte

	if isMultipart(r) {
		fn, data, found, err := readUploadedFile(r, []string{"file", "audio", "video"}, 50<<20)
		if err != nil {
			status, code := http.StatusBadRequest, common.CodeBadRequest
			if isPayloadTooLargeErr(err) {
				status, code = http.StatusRequestEntityTooLarge, common.CodePayloadTooBig
			}
			common.Error(w, status, code, err.Error())
			return
		}
		if found {
			filename, rawBytes = fn, data
		}
		langs = strings.TrimSpace(r.FormValue("language"))
		if langs == "" {
			langs = strings.TrimSpace(r.FormValue("langs"))
		}
		prompt = strings.TrimSpace(r.FormValue("prompt"))
		audioAssetID = strings.TrimSpace(r.FormValue("audio_asset_id"))
	} else {
		var req struct {
			AudioAssetID string `json:"audio_asset_id"`
			Language     string `json:"language"`
			Langs        string `json:"langs"`
			Prompt       string `json:"prompt"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式非法")
			return
		}
		audioAssetID = strings.TrimSpace(req.AudioAssetID)
		langs = defaultStr(req.Language, req.Langs)
		prompt = strings.TrimSpace(req.Prompt)
	}

	if len(rawBytes) == 0 && audioAssetID != "" {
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
		filename, rawBytes = a.Filename, b
	}
	if len(rawBytes) == 0 {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请上传录音音频文件（支持 WebM/WAV/MP3）")
		return
	}
	if langs == "" {
		langs = "zh"
	}
	if filename == "" {
		filename = "voice-input.webm"
	}
	if !common.PrecheckSyncPoints(w, r, h.d, claims, "audio_stt", 1) {
		return
	}

	// 若为浏览器 WebM/OGG 等压缩容器且媒体侧车在线，先无损转 16kHz 单声道标准 WAV 提升 Whisper 识别准确度
	sendFilename, sendBytes := filename, rawBytes
	ext := strings.ToLower(filepath.Ext(filename))
	if ext != ".wav" && h.d != nil && h.d.Media != nil {
		if wavBytes, ok := h.transcodeToPCM16WAV(r.Context(), filename, rawBytes); ok {
			sendFilename, sendBytes = "stt_input.wav", wavBytes
		}
	}

	res, err := h.d.SRVOR.ExtractSubtitles(r.Context(), srvor.FilePart{Filename: sendFilename, Data: sendBytes}, langs, prompt, true)
	if err != nil {
		common.Error(w, http.StatusBadGateway, common.CodeUpstream, "调用 Faster-Whisper 中文语音识别失败: "+err.Error())
		return
	}
	text := extractCleanSTTText(res)
	elapsedMS := toInt(res["elapsed_ms"])
	if elapsedMS <= 0 {
		elapsedMS = int(time.Since(startAt).Milliseconds())
	}
	_ = common.CommitSyncPoints(r.Context(), h.d, claims, "audio_stt", filename, 1)

	common.OK(w, map[string]any{
		"text":       text,
		"transcript": text,
		"status":     defaultStr(toString(res["status"]), "ok"),
		"language":   langs,
		"duration_s": toFloat(res["duration_s"]),
		"elapsed_ms": elapsedMS,
		"cues":       res["cues"],
	})
}

// transcodeToPCM16WAV 借助 media-worker audio/segment 将浏览器 WebM/MP3 录音转为 16kHz 单声道 WAV。
func (h *Handler) transcodeToPCM16WAV(ctx context.Context, filename string, data []byte) ([]byte, bool) {
	workDir, err := h.allocTempWorkDir("stt")
	if err != nil {
		return nil, false
	}
	defer os.RemoveAll(workDir)
	inPath := filepath.Join(workDir, filepath.Base(filename))
	if err := os.WriteFile(inPath, data, 0o600); err != nil {
		return nil, false
	}
	outDir := filepath.Join(workDir, "wav")
	tCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	segRes, err := h.d.Media.SegmentAudio(tCtx, map[string]any{
		"input_path": inPath, "output_dir": outDir,
		"segment_sec": 600.0, "mode": "fixed", "sample_rate": 16000, "channels": 1,
	})
	if err != nil {
		return nil, false
	}
	segs, ok := segRes["segments"].([]any)
	if !ok || len(segs) == 0 {
		return nil, false
	}
	first, ok := segs[0].(map[string]any)
	if !ok {
		return nil, false
	}
	wavPath := toString(first["path"])
	if wavPath == "" {
		return nil, false
	}
	wavBytes, err := os.ReadFile(wavPath)
	if err != nil || len(wavBytes) == 0 {
		return nil, false
	}
	return wavBytes, true
}

// extractCleanSTTText 从 :29196/v1/subtitles/extract 响应中提取干净无时间轴标记的连续口语文本。
func extractCleanSTTText(res map[string]any) string {
	if cues, ok := res["cues"].([]any); ok && len(cues) > 0 {
		parts := make([]string, 0, len(cues))
		for _, item := range cues {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			line := strings.TrimSpace(toString(m["text"]))
			if line != "" {
				parts = append(parts, line)
			}
		}
		if len(parts) > 0 {
			return strings.TrimSpace(strings.Join(parts, " "))
		}
	}
	if p := strings.TrimSpace(toString(res["preview"])); p != "" {
		return p
	}
	return strings.TrimSpace(toString(res["text"]))
}
