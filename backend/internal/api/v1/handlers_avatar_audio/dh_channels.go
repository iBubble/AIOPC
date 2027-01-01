package handlers_avatar_audio

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/google/uuid"
)

const (
	defaultAvatarMainURL  = "https://a.apivip.vip"
	defaultAvatarRelayURL = "https://api.cnsora2.com"
)

type channelDTO struct {
	ChannelType        string         `json:"channel_type"` // main | relay
	DisplayName        string         `json:"display_name"`
	Protocol           string         `json:"protocol"` // chuangxiang_v2 | legacy_avatar
	SupportedProtocols []string       `json:"supported_protocols,omitempty"`
	BaseURL            string         `json:"base_url"`
	HasAPIKey          bool           `json:"has_api_key"`
	APIKeyMasked       string         `json:"api_key_masked"`
	HasTTSAPIKey       bool           `json:"has_tts_api_key"`
	TTSAPIKeyMasked    string         `json:"tts_api_key_masked,omitempty"`
	TTSBaseURL         string         `json:"tts_base_url,omitempty"`
	IsDefault          bool           `json:"is_default"`
	ExtraConfig        map[string]any `json:"extra_config,omitempty"`
}

type channelSecret struct {
	ChannelType string
	Protocol    string
	BaseURL     string
	APIKey      string
	TTSBaseURL  string
	TTSAPIKey   string
	IsDefault   bool
}

func (c *channelSecret) effectiveTTSAuth() (baseURL, apiKey string) {
	if c == nil {
		return "", ""
	}
	baseURL = defaultStr(strings.TrimRight(strings.TrimSpace(c.TTSBaseURL), "/"), strings.TrimRight(strings.TrimSpace(c.BaseURL), "/"))
	apiKey = defaultStr(strings.TrimSpace(c.TTSAPIKey), strings.TrimSpace(c.APIKey))
	return baseURL, apiKey
}

func sanitizeChannelExtraForDTO(extra map[string]any) (map[string]any, bool, string, string) {
	out := make(map[string]any, len(extra)+4)
	for k, v := range extra {
		switch k {
		case "tts_api_key_encrypted", "tts_api_key", "voice_api_key", "api_key", "api_key_encrypted":
			continue
		}
		out[k] = v
	}
	hasTTS := strings.TrimSpace(toString(extra["tts_api_key_encrypted"])) != ""
	ttsMask := strings.TrimSpace(toString(extra["tts_api_key_masked"]))
	ttsBase := strings.TrimRight(strings.TrimSpace(toString(extra["tts_base_url"])), "/")
	out["has_tts_api_key"] = hasTTS
	if ttsMask != "" {
		out["tts_api_key_masked"] = ttsMask
	} else {
		delete(out, "tts_api_key_masked")
	}
	if ttsBase != "" {
		out["tts_base_url"] = ttsBase
	}
	return out, hasTTS, ttsMask, ttsBase
}

// handleGetChannels GET /digital-human/channels：查询云端主通道/云端扩展通道脱敏配置，严禁返回任何明文密钥。
func (h *Handler) handleGetChannels(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	channels := h.listMaskedChannels(r.Context(), claims.WorkspaceID)
	common.OK(w, map[string]any{
		"channels":       channels,
		"local_fallback": true,
		"notice":         "未配置云端主通道/云端扩展通道密钥时，提交任务将自动优雅路由至本地全驱管线",
	})
}

// handlePutChannels PUT /digital-human/channels：保存云端主通道/云端扩展通道独立配置，强制 AES-256-GCM 加密且留空保原值。
func (h *Handler) handlePutChannels(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	if h.d == nil || h.d.Cipher == nil {
		common.Error(w, http.StatusInternalServerError, common.CodeInternal, "服务端 AES-256-GCM 加密器未初始化")
		return
	}
	type channelInput struct {
		ChannelType string         `json:"channel_type"` // main | relay
		Protocol    string         `json:"protocol"`     // chuangxiang_v2 | legacy_avatar
		BaseURL     string         `json:"base_url"`
		APIKey      string         `json:"api_key"` // 留空保留数据库原有密文
		TTSBaseURL  string         `json:"tts_base_url"`
		TTSAPIKey   string         `json:"tts_api_key"`   // 云端扩展通道可选配音与声纹独立密钥，留空保原值
		ClearTTSKey bool           `json:"clear_tts_key"` // 显式清除独立配音与声纹密钥
		IsDefault   *bool          `json:"is_default"`
		ExtraConfig map[string]any `json:"extra_config"`
	}
	var rawBody struct {
		ChannelType string         `json:"channel_type"`
		Protocol    string         `json:"protocol"`
		BaseURL     string         `json:"base_url"`
		APIKey      string         `json:"api_key"`
		TTSBaseURL  string         `json:"tts_base_url"`
		TTSAPIKey   string         `json:"tts_api_key"`
		ClearTTSKey bool           `json:"clear_tts_key"`
		IsDefault   *bool          `json:"is_default"`
		ExtraConfig map[string]any `json:"extra_config"`
		Channels    []channelInput `json:"channels"`
	}
	if err := common.DecodeJSON(r, &rawBody); err != nil {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体 JSON 格式非法")
		return
	}
	inputs := rawBody.Channels
	if len(inputs) == 0 && strings.TrimSpace(rawBody.ChannelType) != "" {
		inputs = []channelInput{{
			ChannelType: rawBody.ChannelType, Protocol: rawBody.Protocol, BaseURL: rawBody.BaseURL,
			APIKey: rawBody.APIKey, TTSBaseURL: rawBody.TTSBaseURL, TTSAPIKey: rawBody.TTSAPIKey,
			ClearTTSKey: rawBody.ClearTTSKey, IsDefault: rawBody.IsDefault, ExtraConfig: rawBody.ExtraConfig,
		}}
	}
	if len(inputs) == 0 {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请提供至少一个通道配置（main 云端主通道 或 relay 云端扩展通道）")
		return
	}

	ctx := r.Context()
	saved := make([]channelDTO, 0, len(inputs))
	for _, in := range inputs {
		ct := normalizeAvatarChannelType(in.ChannelType)
		if ct != "main" && ct != "relay" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "channel_type 仅支持 main（云端主通道）或 relay（云端扩展通道）")
			return
		}
		if strings.ContainsAny(strings.TrimSpace(in.APIKey), " \t\r\n") {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "API Key 不能包含空白字符")
			return
		}
		rawTTSKey := strings.TrimSpace(defaultStr(in.TTSAPIKey, defaultStr(toString(in.ExtraConfig["tts_api_key"]), toString(in.ExtraConfig["voice_api_key"]))))
		if strings.ContainsAny(rawTTSKey, " \t\r\n") {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "配音与声纹独立密钥不能包含空白字符")
			return
		}
		baseURL := strings.TrimRight(strings.TrimSpace(in.BaseURL), "/")
		if baseURL == "" {
			if ct == "main" {
				baseURL = defaultAvatarMainURL
			} else {
				baseURL = defaultAvatarRelayURL
			}
		} else if !isPublicExternalURL(baseURL, false) {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "通道 BaseURL 必须为公网可访问的 HTTP/HTTPS 地址且不含账密（禁止内网/回环/元数据地址）")
			return
		}
		rawTTSBase := strings.TrimRight(strings.TrimSpace(defaultStr(in.TTSBaseURL, toString(in.ExtraConfig["tts_base_url"]))), "/")
		if rawTTSBase != "" && !isPublicExternalURL(rawTTSBase, false) {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "配音与声纹独立网关 BaseURL 必须为公网可访问的 HTTP/HTTPS 地址且不含账密")
			return
		}

		var existEnc, existMask string
		var existDefault bool
		var existExtraRaw []byte
		if h.hasDB() {
			_ = h.d.DB.Pool.QueryRow(ctx, `
				SELECT COALESCE(api_key_encrypted,''), COALESCE(api_key_masked,''), COALESCE(is_default, FALSE), COALESCE(extra_config,'{}'::jsonb)
				FROM avatar_channel_configs WHERE workspace_id=$1 AND channel_type=$2
			`, claims.WorkspaceID, ct).Scan(&existEnc, &existMask, &existDefault, &existExtraRaw)
		}
		isDefVal := existDefault
		if in.IsDefault != nil {
			isDefVal = *in.IsDefault
		}
		newEnc, newMask, err := h.d.Cipher.ResolveSecretUpdate(in.APIKey, existEnc, existMask)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "AES-256-GCM 加密通道密钥失败: "+err.Error())
			return
		}
		extra := map[string]any{}
		if len(existExtraRaw) > 0 {
			_ = json.Unmarshal(existExtraRaw, &extra)
		}
		existTTSEnc := toString(extra["tts_api_key_encrypted"])
		existTTSMask := toString(extra["tts_api_key_masked"])
		for k, v := range in.ExtraConfig {
			switch k {
			case "tts_api_key", "voice_api_key", "tts_api_key_encrypted", "tts_api_key_masked", "has_tts_api_key":
				continue
			}
			extra[k] = v
		}
		if in.ClearTTSKey {
			delete(extra, "tts_api_key_encrypted")
			delete(extra, "tts_api_key_masked")
		} else {
			newTTSEnc, newTTSMask, ttsErr := h.d.Cipher.ResolveSecretUpdate(rawTTSKey, existTTSEnc, existTTSMask)
			if ttsErr != nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, "AES-256-GCM 加密独立配音密钥失败: "+ttsErr.Error())
				return
			}
			if newTTSEnc != "" {
				extra["tts_api_key_encrypted"] = newTTSEnc
				extra["tts_api_key_masked"] = newTTSMask
			}
		}
		if rawTTSBase != "" {
			extra["tts_base_url"] = rawTTSBase
		}
		proto := normalizeAvatarChannelProtocol(defaultStr(in.Protocol, toString(extra["protocol"])))
		extra["protocol"] = proto
		extraBytes, _ := json.Marshal(nonNilMap(extra))
		if h.hasDB() {
			if isDefVal {
				_, _ = h.d.DB.Pool.Exec(ctx, `UPDATE avatar_channel_configs SET is_default=FALSE WHERE workspace_id=$1 AND channel_type<>$2`, claims.WorkspaceID, ct)
			}
			_, err = h.d.DB.Pool.Exec(ctx, `
				INSERT INTO avatar_channel_configs(id, workspace_id, channel_type, base_url, api_key_encrypted, api_key_masked, is_default, extra_config)
				VALUES($1,$2,$3,$4,$5,$6,$7,$8::jsonb)
				ON CONFLICT (workspace_id, channel_type)
				DO UPDATE SET base_url=EXCLUDED.base_url, api_key_encrypted=EXCLUDED.api_key_encrypted,
				              api_key_masked=EXCLUDED.api_key_masked, is_default=EXCLUDED.is_default,
				              extra_config=EXCLUDED.extra_config, updated_at=NOW()
			`, "ch_"+uuid.NewString()[:12], claims.WorkspaceID, ct, baseURL, newEnc, newMask, isDefVal, string(extraBytes))
			if err != nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, "保存全驱通道配置失败: "+err.Error())
				return
			}
		}
		safeExtra, hasTTS, ttsMask, ttsBase := sanitizeChannelExtraForDTO(extra)
		saved = append(saved, channelDTO{
			ChannelType: ct, DisplayName: channelDisplayName(ct), Protocol: proto,
			SupportedProtocols: []string{"chuangxiang_v2", "legacy_avatar"},
			BaseURL:            baseURL, HasAPIKey: newEnc != "", APIKeyMasked: newMask,
			HasTTSAPIKey: hasTTS, TTSAPIKeyMasked: ttsMask, TTSBaseURL: ttsBase,
			IsDefault: isDefVal, ExtraConfig: safeExtra,
		})
	}

	if h.hasDB() {
		saved = h.listMaskedChannels(ctx, claims.WorkspaceID)
	}
	common.OK(w, map[string]any{"channels": saved, "saved": true})
}

func (h *Handler) listMaskedChannels(ctx context.Context, wsID string) []channelDTO {
	byType := map[string]channelDTO{
		"main": {
			ChannelType: "main", DisplayName: "云端主通道", Protocol: "chuangxiang_v2",
			SupportedProtocols: []string{"chuangxiang_v2", "legacy_avatar"},
			BaseURL:            defaultAvatarMainURL, IsDefault: true,
		},
		"relay": {
			ChannelType: "relay", DisplayName: "云端扩展通道", Protocol: "chuangxiang_v2",
			SupportedProtocols: []string{"chuangxiang_v2", "legacy_avatar"},
			BaseURL:            defaultAvatarRelayURL,
		},
	}
	if h.hasDB() {
		rows, err := h.d.DB.Pool.Query(ctx, `
			SELECT channel_type, base_url, api_key_encrypted <> '', api_key_masked, is_default, extra_config
			FROM avatar_channel_configs WHERE workspace_id=$1
		`, wsID)
		if err == nil {
			defer rows.Close()
			anyDefaultInDB := false
			loadedTypes := map[string]bool{}
			for rows.Next() {
				var ct, base, masked string
				var hasKey, isDef bool
				var extraRaw []byte
				if err := rows.Scan(&ct, &base, &hasKey, &masked, &isDef, &extraRaw); err != nil {
					continue
				}
				var extra map[string]any
				_ = json.Unmarshal(extraRaw, &extra)
				proto := normalizeAvatarChannelProtocol(toString(extra["protocol"]))
				safeExtra, hasTTS, ttsMask, ttsBase := sanitizeChannelExtraForDTO(extra)
				byType[ct] = channelDTO{
					ChannelType: ct, DisplayName: channelDisplayName(ct), Protocol: proto,
					SupportedProtocols: []string{"chuangxiang_v2", "legacy_avatar"},
					BaseURL:            base, HasAPIKey: hasKey, APIKeyMasked: masked,
					HasTTSAPIKey: hasTTS, TTSAPIKeyMasked: ttsMask, TTSBaseURL: ttsBase,
					IsDefault: isDef, ExtraConfig: safeExtra,
				}
				loadedTypes[ct] = true
				if isDef {
					anyDefaultInDB = true
				}
			}
			// 若数据库中已将某一通道设为默认，则取消未入库默认项的占位 is_default 标志，避免出现双默认
			if anyDefaultInDB {
				for ct, dto := range byType {
					if !loadedTypes[ct] && dto.IsDefault {
						dto.IsDefault = false
						byType[ct] = dto
					}
				}
			}
		}
	}
	return []channelDTO{byType["main"], byType["relay"]}
}

func (h *Handler) resolveActiveExternalChannel(ctx context.Context, wsID, preferred string) (*channelSecret, bool) {
	if h == nil || h.d == nil {
		return nil, false
	}
	pref := normalizeAvatarChannelType(preferred)
	ch, ok := common.ResolveAvatarChannel(ctx, h.d, wsID, pref)
	if !ok || ch == nil {
		return nil, false
	}
	proto := "chuangxiang_v2"
	var ttsBase, ttsKey string
	if h.hasDB() {
		var extraRaw []byte
		if err := h.d.DB.Pool.QueryRow(ctx, `
			SELECT COALESCE(extra_config,'{}'::jsonb) FROM avatar_channel_configs WHERE workspace_id=$1 AND channel_type=$2
		`, wsID, ch.ChannelType).Scan(&extraRaw); err == nil {
			var extra map[string]any
			if json.Unmarshal(extraRaw, &extra) == nil {
				proto = normalizeAvatarChannelProtocol(toString(extra["protocol"]))
				ttsBase = strings.TrimRight(strings.TrimSpace(toString(extra["tts_base_url"])), "/")
				if encTTS := strings.TrimSpace(toString(extra["tts_api_key_encrypted"])); encTTS != "" && h.d.Cipher != nil {
					if plainTTS, dErr := h.d.Cipher.Decrypt(encTTS); dErr == nil {
						ttsKey = strings.TrimSpace(plainTTS)
					}
				}
			}
		}
	}
	return &channelSecret{
		ChannelType: ch.ChannelType,
		Protocol:    proto,
		BaseURL:     ch.BaseURL,
		APIKey:      ch.APIKey,
		TTSBaseURL:  ttsBase,
		TTSAPIKey:   ttsKey,
		IsDefault:   ch.IsDefault,
	}, true
}

func normalizeAvatarChannelType(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "apivip", "main":
		return "main"
	case "cnsora", "cnsora2", "relay":
		return "relay"
	case "auto":
		return "auto"
	case "local":
		return "local"
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

func normalizeAvatarChannelProtocol(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "legacy", "legacy_avatar", "avatar_v1":
		return "legacy_avatar"
	default:
		return "chuangxiang_v2"
	}
}

func channelDisplayName(ct string) string {
	if ct == "relay" {
		return "云端扩展通道"
	}
	return "云端主通道"
}
