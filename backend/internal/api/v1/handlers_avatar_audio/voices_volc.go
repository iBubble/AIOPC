package handlers_avatar_audio

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/google/uuid"
)

// handleVolcCatalog GET /voices/volc-catalog：内置火山豆包 V3 官方音色检索目录（多维过滤 + 密钥就绪状态）。
func (h *Handler) handleVolcCatalog(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	items := filterVolcCatalog(q.Get("q"), q.Get("dialect"), q.Get("use_case"), q.Get("tts_version"))
	_, appID, baseURL, hasKey, masked := h.loadVolcProviderConfig(r.Context(), claims.WorkspaceID)

	common.OK(w, map[string]any{
		"items":          items,
		"total":          len(items),
		"configured":     hasKey,
		"has_app_id":     appID != "",
		"api_key_masked": masked,
		"base_url":       baseURL,
		"tts_versions":   []string{"2.0", "1.0"},
	})
}

// loadVolcProviderConfig 从 provider_configs 读取并解密当前工作空间的火山豆包 V3 凭据（含 extra_config.app_id）。
func (h *Handler) loadVolcProviderConfig(ctx context.Context, wsID string) (apiKey, appID, baseURL string, configured bool, masked string) {
	baseURL = "https://openspeech.bytedance.com/api/v3/tts/unidirectional"
	if !h.hasDB() {
		return "", "", baseURL, false, ""
	}
	var encKey, mask, urlStr string
	var extraRaw []byte
	err := h.d.DB.Pool.QueryRow(ctx, `
		SELECT COALESCE(base_url,''), COALESCE(api_key_encrypted,''), COALESCE(api_key_masked,''), COALESCE(extra_config, '{}'::jsonb)
		FROM provider_configs WHERE workspace_id=$1 AND card_type='volc_tts_v3' AND enabled=TRUE
	`, wsID).Scan(&urlStr, &encKey, &mask, &extraRaw)
	if err != nil {
		return "", "", baseURL, false, ""
	}
	if strings.TrimSpace(urlStr) != "" {
		baseURL = strings.TrimSpace(urlStr)
	}
	var extra map[string]any
	if len(extraRaw) > 0 && json.Unmarshal(extraRaw, &extra) == nil {
		appID = defaultStr(toString(extra["app_id"]), toString(extra["appid"]))
	}
	if encKey != "" && h.d.Cipher != nil {
		if plain, dErr := h.d.Cipher.Decrypt(encKey); dErr == nil && strings.TrimSpace(plain) != "" {
			return strings.TrimSpace(plain), appID, baseURL, true, mask
		}
	}
	return "", appID, baseURL, false, mask
}

// handleVolcSynthesize POST /voices/volc-synthesize：若配置了 volc_tts_v3 Key 则真实调豆包 V3 合成入库（支持 NDJSON 分块流）；无 Key 时严格返回 HTTP 400 拒绝假成功。
func (h *Handler) handleVolcSynthesize(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	var req struct {
		SpeakerID     string `json:"speaker_id"`
		VoiceName     string `json:"voice_name"`
		Text          string `json:"text"`
		TTSVersion    string `json:"tts_version"` // 2.0 | 1.0
		Version       string `json:"version"`     // 前端别名兼容
		Dialect       string `json:"dialect"`
		AppID         string `json:"app_id"`
		APIKey        string `json:"api_key"` // 可选单次临时覆盖
		BaseURL       string `json:"base_url"`
		SaveToShared  *bool  `json:"save_to_shared"`
		SaveToLibrary *bool  `json:"save_to_library"` // 前端别名兼容
		FallbackLocal bool   `json:"fallback_local"`
	}
	if err := common.DecodeJSON(r, &req); err != nil {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体 JSON 格式非法")
		return
	}
	req.SpeakerID = strings.TrimSpace(req.SpeakerID)
	req.Text = strings.TrimSpace(req.Text)
	if req.SpeakerID == "" {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请选择目录音色或输入自定义 speaker_id")
		return
	}
	if req.Text == "" || utf8.RuneCountInString(req.Text) > 200 {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "参考合成短句不能为空且不超过 200 字")
		return
	}
	req.TTSVersion = defaultStr(req.TTSVersion, req.Version)
	if req.TTSVersion == "" {
		req.TTSVersion = "2.0"
	}
	saveShared := true
	if req.SaveToShared != nil {
		saveShared = *req.SaveToShared
	} else if req.SaveToLibrary != nil {
		saveShared = *req.SaveToLibrary
	}

	apiKey, cfgAppID, baseURL, hasKey, _ := h.loadVolcProviderConfig(r.Context(), claims.WorkspaceID)
	if strings.TrimSpace(req.APIKey) != "" {
		apiKey, hasKey = strings.TrimSpace(req.APIKey), true
	}
	if strings.TrimSpace(req.BaseURL) != "" {
		baseURL = strings.TrimSpace(req.BaseURL)
	}
	appID := defaultStr(req.AppID, cfgAppID)

	// 未配置火山豆包 Key：严禁返 HTTP 200 欺骗前端绿标成功！除非显式传入 fallback_local=true，否则严格返 HTTP 400。
	if !hasKey {
		if !req.FallbackLocal {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "尚未配置火山豆包 V3 API Key（volc_tts_v3），请先前往「API 接入 → 火山豆包云音色 V3」完成密钥配置")
			return
		}
		synth, err := h.synthesizeVoiceAudio(r.Context(), claims, synthAudioParams{
			VoiceSource: "system", Dialect: req.Dialect, Text: req.Text, OutputFormat: "mp3",
		})
		if err != nil {
			common.Error(w, http.StatusBadGateway, common.CodeUpstream, "本地降级试听合成失败: "+err.Error())
			return
		}
		common.OK(w, map[string]any{
			"engine": "srvor_local_fallback", "needs_config": true, "speaker_id": req.SpeakerID,
			"asset_id": synth.Asset.ID, "audio_url": synth.Asset.PublicURL, "duration_sec": synth.Asset.DurationSec,
			"message": "未检测到火山豆包 V3 密钥，已通过本地语音引擎生成降级试听音频",
		})
		return
	}

	// 已配置火山豆包 V3 Key：严格按火山 V3 单向流式协议发送（含 X-Api-App-Id）并按行解析 NDJSON 分块流拼接音频字节
	resourceID := "volc.service_type.10029"
	if req.TTSVersion == "1.0" {
		resourceID = "volc.tts_default"
	}
	payload := map[string]any{
		"user": map[string]any{"uid": claims.UserID},
		"req_params": map[string]any{
			"text": req.Text, "speaker": req.SpeakerID,
			"audio_params": map[string]any{"format": "mp3", "sample_rate": 24000},
		},
	}
	audioBytes, err := h.callVolcV3Unidirectional(r.Context(), baseURL, apiKey, appID, resourceID, payload)
	if err != nil {
		common.Error(w, http.StatusBadGateway, common.CodeUpstream, "调用火山豆包 V3 合成失败: "+err.Error())
		return
	}

	voiceName := strings.TrimSpace(req.VoiceName)
	if voiceName == "" {
		voiceName = "豆包_" + req.SpeakerID
	}
	asset, err := h.saveMediaAsset(r.Context(), claims, "audio", "voice", "volc_"+req.SpeakerID+".mp3", "audio/mpeg", audioBytes, map[string]any{
		"provider": "volc_tts_v3", "speaker_id": req.SpeakerID, "tts_version": req.TTSVersion,
	})
	if err != nil {
		common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
		return
	}

	profileID := ""
	if saveShared {
		remoteVoiceID := ""
		if h.d.SRVOR != nil {
			lCtx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
			if learned, lErr := h.d.SRVOR.LearnVoice(lCtx, srvor.FilePart{Filename: asset.Filename, Data: audioBytes}, voiceName); lErr == nil {
				remoteVoiceID = extractVoiceIDFromLearn(learned)
			}
			cancel()
		}
		profileID = "vp_" + uuid.NewString()[:12]
		if h.hasDB() {
			metaJSON, _ := json.Marshal(map[string]any{"speaker_id": req.SpeakerID, "tts_version": req.TTSVersion})
			_, _ = h.d.DB.Pool.Exec(r.Context(), `
				INSERT INTO voice_profiles(id, workspace_id, name, source, dialect, language, remote_voice_id, sample_asset_id, sample_path, duration_sec, authorized_confirmed, clone_status, meta)
				VALUES($1,$2,$3,'volc_v3',$4,'zh',$5,$6,$7,$8,TRUE,'ready',$9::jsonb)
			`, profileID, claims.WorkspaceID, voiceName, defaultStr(req.Dialect, "standard"), remoteVoiceID, asset.ID, asset.StoragePath, asset.DurationSec, string(metaJSON))
		}
	}

	common.OK(w, map[string]any{
		"engine": "volc_tts_v3", "speaker_id": req.SpeakerID, "tts_version": req.TTSVersion,
		"asset_id": asset.ID, "audio_url": asset.PublicURL, "duration_sec": asset.DurationSec,
		"voice_profile_id": profileID, "saved_to_shared": saveShared,
		"message": fmt.Sprintf("已通过火山豆包 V3 (%s) 合成参考音频", req.TTSVersion),
	})
}

// callVolcV3Unidirectional 直调火山豆包 V3 单向流式接口，携带 X-Api-App-Id 并按行解析 NDJSON 分块流拼接完整音频字节。
func (h *Handler) callVolcV3Unidirectional(ctx context.Context, endpoint, apiKey, appID, resourceID string, payload map[string]any) ([]byte, error) {
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Api-Access-Key", apiKey)
	req.Header.Set("X-Api-Resource-Id", resourceID)
	req.Header.Set("X-Api-Request-Id", uuid.NewString())
	if strings.TrimSpace(appID) != "" {
		req.Header.Set("X-Api-App-Id", strings.TrimSpace(appID))
	}
	resp, err := h.extHTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("上游返回 HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	// 若上游直接返回原始音频二进制流（audio/*）
	if strings.HasPrefix(strings.ToLower(resp.Header.Get("Content-Type")), "audio/") && len(raw) > 0 {
		return raw, nil
	}
	return parseVolcV3AudioBody(raw)
}

// parseVolcV3AudioBody 兼容单对象 JSON 与多行 NDJSON 分块流，按行拼接全部有效帧的 Base64 音频字节。
func parseVolcV3AudioBody(raw []byte) ([]byte, error) {
	var out bytes.Buffer
	var firstErrMsg string
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "data:") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			if line == "" || line == "[DONE]" {
				continue
			}
		}
		var frame map[string]any
		if err := json.Unmarshal([]byte(line), &frame); err != nil {
			continue
		}
		code := toInt(frame["code"])
		if code != 0 && code != 20000000 {
			if msg := defaultStr(toString(frame["message"]), toString(frame["error"])); msg != "" && firstErrMsg == "" {
				firstErrMsg = fmt.Sprintf("code=%d: %s", code, msg)
			}
		}
		b64 := defaultStr(toString(frame["data"]), toString(frame["audio"]))
		if b64 == "" {
			continue
		}
		decoded, decErr := base64.StdEncoding.DecodeString(b64)
		if decErr == nil && len(decoded) > 0 {
			out.Write(decoded)
		}
	}
	if out.Len() == 0 {
		if firstErrMsg != "" {
			return nil, errors.New("火山豆包 V3 合成报错: " + firstErrMsg)
		}
		return nil, errors.New("火山豆包 V3 返回音频数据为空或解码失败")
	}
	return out.Bytes(), nil
}

func defaultStr(s, fb string) string {
	if strings.TrimSpace(s) == "" {
		return fb
	}
	return strings.TrimSpace(s)
}
