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
	IsDefault          bool           `json:"is_default"`
	ExtraConfig        map[string]any `json:"extra_config,omitempty"`
}

type channelSecret struct {
	ChannelType string
	Protocol    string
	BaseURL     string
	APIKey      string
	IsDefault   bool
}

// handleGetChannels GET /digital-human/channels：查询主站/中转站脱敏配置，严禁返回任何明文 API Key。
func (h *Handler) handleGetChannels(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	channels := h.listMaskedChannels(r.Context(), claims.WorkspaceID)
	common.OK(w, map[string]any{
		"channels":       channels,
		"local_fallback": true,
		"notice":         "未配置外部全驱密钥时，提交任务将自动优雅路由至本地全驱管线",
	})
}

// handlePutChannels PUT /digital-human/channels：保存主站/中转站独立配置，强制 AES-256-GCM 加密且留空保原值。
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
		IsDefault   *bool          `json:"is_default"`
		ExtraConfig map[string]any `json:"extra_config"`
	}
	var rawBody struct {
		ChannelType string         `json:"channel_type"`
		Protocol    string         `json:"protocol"`
		BaseURL     string         `json:"base_url"`
		APIKey      string         `json:"api_key"`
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
			APIKey: rawBody.APIKey, IsDefault: rawBody.IsDefault, ExtraConfig: rawBody.ExtraConfig,
		}}
	}
	if len(inputs) == 0 {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请提供至少一个渠道配置（main 或 relay）")
		return
	}

	ctx := r.Context()
	saved := make([]channelDTO, 0, len(inputs))
	for _, in := range inputs {
		ct := normalizeAvatarChannelType(in.ChannelType)
		if ct != "main" && ct != "relay" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "channel_type 仅支持 main（主站）或 relay（中转站）")
			return
		}
		if strings.ContainsAny(strings.TrimSpace(in.APIKey), " \t\r\n") {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "API Key 不能包含空白字符")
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
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "渠道 BaseURL 必须为公网可访问的 HTTP/HTTPS 地址且不含账密（禁止内网/回环/元数据地址）")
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
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "AES-256-GCM 加密渠道密钥失败: "+err.Error())
			return
		}
		extra := map[string]any{}
		if len(existExtraRaw) > 0 {
			_ = json.Unmarshal(existExtraRaw, &extra)
		}
		for k, v := range in.ExtraConfig {
			extra[k] = v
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
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, "保存全驱渠道配置失败: "+err.Error())
				return
			}
		}
		saved = append(saved, channelDTO{
			ChannelType: ct, DisplayName: channelDisplayName(ct), Protocol: proto,
			SupportedProtocols: []string{"chuangxiang_v2", "legacy_avatar"},
			BaseURL:            baseURL,
			HasAPIKey:          newEnc != "", APIKeyMasked: newMask, IsDefault: isDefVal, ExtraConfig: extra,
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
			ChannelType: "main", DisplayName: "全驱主站", Protocol: "chuangxiang_v2",
			SupportedProtocols: []string{"chuangxiang_v2", "legacy_avatar"},
			BaseURL:            defaultAvatarMainURL, IsDefault: true,
		},
		"relay": {
			ChannelType: "relay", DisplayName: "全驱中转站", Protocol: "chuangxiang_v2",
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
				byType[ct] = channelDTO{
					ChannelType: ct, DisplayName: channelDisplayName(ct), Protocol: proto,
					SupportedProtocols: []string{"chuangxiang_v2", "legacy_avatar"},
					BaseURL:            base,
					HasAPIKey:          hasKey, APIKeyMasked: masked, IsDefault: isDef, ExtraConfig: extra,
				}
				loadedTypes[ct] = true
				if isDef {
					anyDefaultInDB = true
				}
			}
			// 若数据库中已将某一渠道设为默认，则取消未入库默认项的占位 is_default 标志，避免出现双默认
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
	if h.hasDB() {
		var extraRaw []byte
		if err := h.d.DB.Pool.QueryRow(ctx, `
			SELECT COALESCE(extra_config,'{}'::jsonb) FROM avatar_channel_configs WHERE workspace_id=$1 AND channel_type=$2
		`, wsID, ch.ChannelType).Scan(&extraRaw); err == nil {
			var extra map[string]any
			if json.Unmarshal(extraRaw, &extra) == nil {
				proto = normalizeAvatarChannelProtocol(toString(extra["protocol"]))
			}
		}
	}
	return &channelSecret{
		ChannelType: ch.ChannelType,
		Protocol:    proto,
		BaseURL:     ch.BaseURL,
		APIKey:      ch.APIKey,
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
		return "全驱中转站"
	}
	return "全驱主站"
}
