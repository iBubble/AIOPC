package handlers_avatar_audio

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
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
	_, baseURL, hasKey, masked := h.loadVolcProviderConfig(r.Context(), claims.WorkspaceID)

	common.OK(w, map[string]any{
		"items":          items,
		"total":          len(items),
		"configured":     hasKey,
		"api_key_masked": masked,
		"base_url":       baseURL,
		"tts_versions":   []string{"2.0", "1.0"},
	})
}

// loadVolcProviderConfig 从 provider_configs 读取并解密当前工作空间的火山豆包 V3 凭据。
func (h *Handler) loadVolcProviderConfig(ctx context.Context, wsID string) (apiKey, baseURL string, configured bool, masked string) {
	baseURL = "https://openspeech.bytedance.com/api/v3/tts/unidirectional"
	if !h.hasDB() {
		return "", baseURL, false, ""
	}
	var encKey, mask, urlStr string
	err := h.d.DB.Pool.QueryRow(ctx, `
		SELECT COALESCE(base_url,''), COALESCE(api_key_encrypted,''), COALESCE(api_key_masked,'')
		FROM provider_configs WHERE workspace_id=$1 AND card_type='volc_tts_v3' AND enabled=TRUE
	`, wsID).Scan(&urlStr, &encKey, &mask)
	if err != nil {
		return "", baseURL, false, ""
	}
	if strings.TrimSpace(urlStr) != "" {
		baseURL = strings.TrimSpace(urlStr)
	}
	if encKey != "" && h.d.Cipher != nil {
		if plain, dErr := h.d.Cipher.Decrypt(encKey); dErr == nil && strings.TrimSpace(plain) != "" {
			return strings.TrimSpace(plain), baseURL, true, mask
		}
	}
	return "", baseURL, false, mask
}

// handleVolcSynthesize POST /voices/volc-synthesize：若配置了 volc_tts_v3 Key 则真实调豆包 V3 合成入库，否则提示配置或按需本地试听降级。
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
		Dialect       string `json:"dialect"`
		AppID         string `json:"app_id"`
		APIKey        string `json:"api_key"` // 可选单次临时覆盖
		SaveToShared  *bool  `json:"save_to_shared"`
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
	if req.TTSVersion == "" {
		req.TTSVersion = "2.0"
	}
	saveShared := req.SaveToShared == nil || *req.SaveToShared

	apiKey, baseURL, hasKey, _ := h.loadVolcProviderConfig(r.Context(), claims.WorkspaceID)
	if strings.TrimSpace(req.APIKey) != "" {
		apiKey, hasKey = strings.TrimSpace(req.APIKey), true
	}

	// 未配置火山豆包 Key：提示配置或允许本地 VoiceClone 试听降级
	if !hasKey {
		if !req.FallbackLocal {
			common.OK(w, map[string]any{
				"needs_config":    true,
				"configured":      false,
				"fallback_option": "可传入 fallback_local=true 使用本机 KUNGONG VoiceClone 试听降级，或前往「API 接入 → 火山豆包云音色 V3」配置密钥",
				"message":         "尚未配置火山豆包 V3 API Key（volc_tts_v3），请先完成配置或开启本地试听降级",
			})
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
			"message": "未检测到火山豆包 V3 密钥，已通过 KUNGONG 本地语音引擎生成降级试听音频",
		})
		return
	}

	// 已配置火山豆包 V3 Key：真实调用豆包 V3 HTTP API 合成参考音
	resourceID := "volc.service_type.10029"
	if req.TTSVersion == "1.0" {
		resourceID = "volc.tts_default"
	}
	headers := map[string]string{
		"X-Api-Access-Key":  apiKey,
		"X-Api-Resource-Id": resourceID,
		"X-Api-Request-Id":  uuid.NewString(),
	}
	if req.AppID != "" {
		headers["X-Api-App-Id"] = req.AppID
	}
	payload := map[string]any{
		"user": map[string]any{"uid": claims.UserID},
		"req_params": map[string]any{
			"text": req.Text, "speaker": req.SpeakerID,
			"audio_params": map[string]any{"format": "mp3", "sample_rate": 24000},
		},
	}
	respMap, err := h.d.SRVOR.ExternalJSONCall(r.Context(), http.MethodPost, baseURL, apiKey, headers, payload)
	if err != nil {
		common.Error(w, http.StatusBadGateway, common.CodeUpstream, "调用火山豆包 V3 合成失败: "+err.Error())
		return
	}
	audioB64 := toString(respMap["data"])
	if audioB64 == "" {
		audioB64 = toString(respMap["audio"])
	}
	audioBytes, err := base64.StdEncoding.DecodeString(audioB64)
	if err != nil || len(audioBytes) == 0 {
		common.Error(w, http.StatusBadGateway, common.CodeUpstream, "火山豆包 V3 返回音频数据为空或解码失败")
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

func defaultStr(s, fb string) string {
	if strings.TrimSpace(s) == "" {
		return fb
	}
	return strings.TrimSpace(s)
}
