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
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/google/uuid"
)

// allowInsecureVolcBaseURLForTest 仅允许测试钩子放行本地 httptest 回环地址（元数据地址 169.254.x 任何时候均禁止）。
var allowInsecureVolcBaseURLForTest atomic.Bool

// handleVolcCatalog GET /voices/volc-catalog：加载 assets/catalog/volc_voices_94.json 完整 94 项目录并输出双鉴权就绪状态。
func (h *Handler) handleVolcCatalog(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	assetsDir := ""
	if h != nil && h.d != nil && h.d.Config != nil {
		assetsDir = h.d.Config.AssetsDir
	}
	allItems, counts, resourceIDs := loadVolcVoicesCatalog(assetsDir)
	q := r.URL.Query()
	items := filterVolcCatalogItems(allItems, q.Get("q"), q.Get("dialect"), q.Get("use_case"), q.Get("tts_version"))
	_, appID, authMode, baseURL, hasKey, masked := h.loadVolcProviderConfig(r.Context(), claims.WorkspaceID)

	common.OK(w, map[string]any{
		"items":                items,
		"total":                len(items),
		"catalog_total":        len(allItems),
		"counts":               counts,
		"resource_ids":         resourceIDs,
		"configured":           hasKey,
		"has_app_id":           appID != "",
		"api_key_masked":       masked,
		"auth_mode":            authMode,
		"supported_auth_modes": []string{"x-api-key", "app_id_access_key"},
		"base_url":             baseURL,
		"tts_versions":         []string{"2.0", "1.0"},
	})
}

func normalizeVolcAuthMode(raw, appID string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "x-api-key", "api-key-v3", "api_key", "single":
		return "x-api-key"
	case "app_id_access_key", "access_key", "dual", "legacy":
		return "app_id_access_key"
	default:
		if strings.TrimSpace(appID) == "" {
			return "x-api-key"
		}
		return "app_id_access_key"
	}
}

// loadVolcProviderConfig 统一走三级路由解析工作空间或后台全局火山豆包 V3 凭据（兼容 x-api-key 与 X-Api-App-Id + X-Api-Access-Key 双模式）。
func (h *Handler) loadVolcProviderConfig(ctx context.Context, wsID string) (apiKey, appID, authMode, baseURL string, configured bool, masked string) {
	baseURL = "https://openspeech.bytedance.com/api/v3/tts/unidirectional"
	if h == nil || h.d == nil {
		return "", "", "unconfigured", baseURL, false, ""
	}
	resolved, err := common.ResolveProvider(ctx, h.d, wsID, "volc_tts_v3")
	if err != nil || resolved == nil || !resolved.IsExternal {
		return "", "", "unconfigured", baseURL, false, ""
	}
	if strings.TrimSpace(resolved.External.BaseURL) != "" {
		baseURL = strings.TrimSpace(resolved.External.BaseURL)
	}
	var cfgMode, extraKey string
	if resolved.ExtraConfig != nil {
		appID = defaultStr(toString(resolved.ExtraConfig["app_id"]), toString(resolved.ExtraConfig["appid"]))
		cfgMode = toString(resolved.ExtraConfig["auth_mode"])
		extraKey = defaultStr(toString(resolved.ExtraConfig["access_key"]), toString(resolved.ExtraConfig["x_api_key"]))
	}
	masked = resolved.APIKeyMasked
	key := defaultStr(strings.TrimSpace(resolved.External.APIKey), strings.TrimSpace(extraKey))
	if key != "" {
		return key, appID, normalizeVolcAuthMode(cfgMode, appID), baseURL, true, masked
	}
	return "", appID, "unconfigured", baseURL, false, masked
}

// handleVolcSynthesize POST /voices/volc-synthesize：若配置了 volc_tts_v3 Key 则真实调豆包 V3 合成入库（支持 NDJSON 分块流）；无 Key 时严格返回 HTTP 400 拒绝假成功。
func (h *Handler) handleVolcSynthesize(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	var req struct {
		VoiceID       string         `json:"voice_id"`
		SpeakerID     string         `json:"speaker_id"`
		VoiceType     string         `json:"voice_type"`
		ResourceID    string         `json:"resource_id"`
		VoiceName     string         `json:"voice_name"`
		Name          string         `json:"name"`
		Text          string         `json:"text"`
		TTSVersion    string         `json:"tts_version"` // 2.0 | 1.0
		Version       string         `json:"version"`     // 前端别名兼容
		Dialect       string         `json:"dialect"`
		AppID         string         `json:"app_id"`
		APIKey        string         `json:"api_key"`    // 兼容 x-api-key 单键或旧 access_key
		AccessKey     string         `json:"access_key"` // 兼容双鉴权 access_key
		AuthMode      string         `json:"auth_mode"`  // x-api-key | app_id_access_key
		BaseURL       string         `json:"base_url"`
		Additions     map[string]any `json:"additions"`
		SaveToShared  *bool          `json:"save_to_shared"`
		SaveToLibrary *bool          `json:"save_to_library"` // 前端别名兼容
		FallbackLocal bool           `json:"fallback_local"`
	}
	if err := common.DecodeJSON(r, &req); err != nil {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体 JSON 格式非法")
		return
	}
	rawSpeaker := defaultStr(strings.TrimSpace(req.SpeakerID), strings.TrimSpace(req.VoiceType))
	if rawSpeaker == "" {
		rawSpeaker = strings.TrimSpace(req.VoiceID)
	}
	req.SpeakerID = rawSpeaker
	req.Text = strings.TrimSpace(req.Text)
	if req.SpeakerID == "" {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请选择目录音色或输入自定义 speaker_id")
		return
	}
	if req.Text == "" || utf8.RuneCountInString(req.Text) > 600 {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "参考合成文本不能为空且不超过 600 字")
		return
	}
	assetsDir := ""
	if h != nil && h.d != nil && h.d.Config != nil {
		assetsDir = h.d.Config.AssetsDir
	}
	catalogItems, _, _ := loadVolcVoicesCatalog(assetsDir)
	preset, hasPreset := findVolcVoicePreset(catalogItems, req.VoiceID, req.SpeakerID)

	req.TTSVersion = strings.TrimPrefix(strings.ToUpper(defaultStr(req.TTSVersion, req.Version)), "TTS ")
	if req.TTSVersion == "" && hasPreset {
		req.TTSVersion = preset.TTSVersion
	}
	if req.TTSVersion == "" {
		if strings.TrimSpace(req.ResourceID) == "seed-tts-1.0" {
			req.TTSVersion = "1.0"
		} else {
			req.TTSVersion = "2.0"
		}
	}
	saveShared := true
	if req.SaveToShared != nil {
		saveShared = *req.SaveToShared
	} else if req.SaveToLibrary != nil {
		saveShared = *req.SaveToLibrary
	}

	apiKey, cfgAppID, cfgAuthMode, baseURL, hasKey, _ := h.loadVolcProviderConfig(r.Context(), claims.WorkspaceID)
	if overrideKey := defaultStr(strings.TrimSpace(req.APIKey), strings.TrimSpace(req.AccessKey)); overrideKey != "" {
		apiKey, hasKey = overrideKey, true
	}
	if strings.TrimSpace(req.BaseURL) != "" {
		baseURL = strings.TrimSpace(req.BaseURL)
	}
	if !isPublicExternalURL(baseURL, false) {
		if !allowInsecureVolcBaseURLForTest.Load() || isForbiddenMetadataURL(baseURL) {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "火山豆包 V3 base_url 必须为公网可访问的 HTTP/HTTPS 地址（禁止内网/回环/元数据地址）")
			return
		}
	}
	appID := defaultStr(req.AppID, cfgAppID)
	authMode := normalizeVolcAuthMode(defaultStr(req.AuthMode, cfgAuthMode), appID)

	// 未配置火山豆包 Key：严禁返 HTTP 200 欺骗前端绿标成功！除非显式传入 fallback_local=true，否则严格返 HTTP 400。
	if !hasKey {
		if !req.FallbackLocal {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "尚未配置火山豆包 V3 API Key（volc_tts_v3），请先前往「API 接入 → 火山豆包云音色 V3」完成密钥配置")
			return
		}
		if !common.PrecheckSyncPoints(w, r, h.d, claims, "voice_volc_tts", 1) {
			return
		}
		synth, err := h.synthesizeVoiceAudio(r.Context(), claims, synthAudioParams{
			VoiceSource: "system", Dialect: req.Dialect, Text: req.Text, OutputFormat: "mp3",
		})
		if err != nil {
			common.Error(w, http.StatusBadGateway, common.CodeUpstream, "本地降级试听合成失败: "+err.Error())
			return
		}
		_ = common.CommitSyncPoints(r.Context(), h.d, claims, "voice_volc_tts", req.SpeakerID, 1)
		common.OK(w, map[string]any{
			"engine": "srvor_local_fallback", "needs_config": true, "speaker_id": req.SpeakerID,
			"asset_id": synth.Asset.ID, "audio_url": synth.Asset.PublicURL, "duration_sec": synth.Asset.DurationSec,
			"message": "未检测到火山豆包 V3 密钥，已通过本地语音引擎生成降级试听音频",
		})
		return
	}
	if !common.PrecheckSyncPoints(w, r, h.d, claims, "voice_volc_tts", 1) {
		return
	}

	// 已配置火山豆包 V3 Key：按 94 目录条目解析 VoiceType/ResourceId/Additions 并兼容 x-api-key 与 X-Api-App-Id + X-Api-Access-Key 双鉴权模式
	speaker := strings.TrimSuffix(req.SpeakerID, "@sichuan")
	resourceID := strings.TrimSpace(req.ResourceID)
	additions := map[string]any{"disable_markdown_filter": true, "enable_latex_tn": false}
	if hasPreset {
		speaker = defaultStr(preset.VoiceType, speaker)
		if resourceID == "" {
			resourceID = preset.ResourceID
		}
		for k, v := range preset.Additions {
			additions[k] = v
		}
	}
	if resourceID == "" {
		if req.TTSVersion == "1.0" {
			resourceID = "seed-tts-1.0"
		} else {
			resourceID = "seed-tts-2.0"
		}
	}
	if strings.Contains(req.SpeakerID, "@sichuan") || strings.Contains(req.VoiceID, "@sichuan") || (strings.Contains(req.Dialect, "四川") && req.TTSVersion == "2.0") {
		if _, exists := additions["explicit_dialect"]; !exists {
			additions["explicit_dialect"] = "sichuan"
		}
	}
	for k, v := range req.Additions {
		additions[k] = v
	}
	addBytes, _ := json.Marshal(additions)
	payload := map[string]any{
		"user": map[string]any{"uid": claims.UserID},
		"req_params": map[string]any{
			"text":    req.Text,
			"speaker": speaker,
			"audio_params": map[string]any{
				"format": "mp3", "sample_rate": 24000, "speech_rate": 0, "loudness_rate": 0, "bit_rate": 64000,
			},
			"additions": string(addBytes),
		},
	}
	genStart := time.Now()
	audioBytes, err := h.callVolcV3Unidirectional(r.Context(), baseURL, apiKey, appID, authMode, resourceID, payload)
	genEnd := time.Now()
	genDurMs := max(int64(1), genEnd.Sub(genStart).Milliseconds())
	if err != nil {
		common.Error(w, http.StatusBadGateway, common.CodeUpstream, "调用火山豆包 V3 合成失败: "+err.Error())
		return
	}

	voiceName := defaultStr(strings.TrimSpace(req.VoiceName), strings.TrimSpace(req.Name))
	if voiceName == "" {
		if hasPreset && preset.Name != "" {
			voiceName = "豆包_" + preset.Name
		} else {
			voiceName = "豆包_" + speaker
		}
	}
	asset, err := h.saveMediaAsset(r.Context(), claims, "audio", "voice", "volc_"+speaker+".mp3", "audio/mpeg", audioBytes, map[string]any{
		"provider": "volc_tts_v3", "speaker_id": speaker, "voice_id": req.VoiceID,
		"resource_id": resourceID, "tts_version": req.TTSVersion, "auth_mode": authMode,
		"generation_started_at": genStart, "generation_finished_at": genEnd, "generation_duration_ms": genDurMs,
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
			metaJSON, _ := json.Marshal(map[string]any{
				"speaker_id": speaker, "voice_id": req.VoiceID, "resource_id": resourceID, "tts_version": req.TTSVersion,
			})
			_, _ = h.d.DB.Pool.Exec(r.Context(), `
				INSERT INTO voice_profiles(id, workspace_id, name, source, dialect, language, remote_voice_id, sample_asset_id, sample_path, duration_sec, authorized_confirmed, clone_status, meta)
				VALUES($1,$2,$3,'volc_v3',$4,'zh',$5,$6,$7,$8,TRUE,'ready',$9::jsonb)
			`, profileID, claims.WorkspaceID, voiceName, defaultStr(req.Dialect, "standard"), remoteVoiceID, asset.ID, asset.StoragePath, asset.DurationSec, string(metaJSON))
		}
	}

	_ = common.CommitSyncPoints(r.Context(), h.d, claims, "voice_volc_tts", speaker, 1)
	common.OK(w, map[string]any{
		"engine": "volc_tts_v3", "speaker_id": speaker, "voice_id": req.VoiceID,
		"resource_id": resourceID, "tts_version": req.TTSVersion, "auth_mode": authMode,
		"asset_id": asset.ID, "audio_url": asset.PublicURL, "duration_sec": asset.DurationSec,
		"voice_profile_id": profileID, "saved_to_shared": saveShared,
		"started_at": genStart, "finished_at": genEnd, "generation_duration_ms": genDurMs,
		"message": fmt.Sprintf("已通过火山豆包 V3 (%s · %s) 合成参考音频", req.TTSVersion, resourceID),
	})
}

// callVolcV3Unidirectional 直调火山豆包 V3 单向流式接口，兼容 x-api-key（新版单密钥）与 X-Api-App-Id + X-Api-Access-Key（双凭据）。
func (h *Handler) callVolcV3Unidirectional(ctx context.Context, endpoint, apiKey, appID, authMode, resourceID string, payload map[string]any) ([]byte, error) {
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Api-Resource-Id", resourceID)
	req.Header.Set("X-Api-Request-Id", uuid.NewString())
	if authMode == "x-api-key" || (authMode == "" && strings.TrimSpace(appID) == "") {
		req.Header.Set("x-api-key", apiKey)
		req.Header.Set("x-control-require-usage-tokens-return", "*")
	} else {
		req.Header.Set("X-Api-Access-Key", apiKey)
		if strings.TrimSpace(appID) != "" {
			req.Header.Set("X-Api-App-Id", strings.TrimSpace(appID))
		}
	}
	resp, err := h.extHTTP.Do(req)
	if err != nil {
		msg := redactChannelSecret(err.Error(), apiKey)
		msg = redactChannelSecret(msg, appID)
		return nil, errors.New(msg)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		detail := redactChannelSecret(strings.TrimSpace(string(raw)), apiKey)
		detail = redactChannelSecret(detail, appID)
		return nil, fmt.Errorf("上游返回 HTTP %d: %s", resp.StatusCode, detail)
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
