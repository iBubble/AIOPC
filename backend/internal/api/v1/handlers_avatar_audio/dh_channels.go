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
	ChannelType  string         `json:"channel_type"` // main | relay
	DisplayName  string         `json:"display_name"`
	BaseURL      string         `json:"base_url"`
	HasAPIKey    bool           `json:"has_api_key"`
	APIKeyMasked string         `json:"api_key_masked"`
	IsDefault    bool           `json:"is_default"`
	ExtraConfig  map[string]any `json:"extra_config,omitempty"`
}

type channelSecret struct {
	ChannelType string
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
		"notice":         "未配置外部全驱密钥时，提交任务将自动优雅路由至 KUNGONG 本地全驱管线",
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
		BaseURL     string         `json:"base_url"`
		APIKey      string         `json:"api_key"` // 留空保留数据库原有密文
		IsDefault   bool           `json:"is_default"`
		ExtraConfig map[string]any `json:"extra_config"`
	}
	var rawBody struct {
		ChannelType string         `json:"channel_type"`
		BaseURL     string         `json:"base_url"`
		APIKey      string         `json:"api_key"`
		IsDefault   bool           `json:"is_default"`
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
			ChannelType: rawBody.ChannelType, BaseURL: rawBody.BaseURL,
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
		ct := strings.ToLower(strings.TrimSpace(in.ChannelType))
		if ct != "main" && ct != "relay" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "channel_type 仅支持 main（主站）或 relay（中转站）")
			return
		}
		baseURL := strings.TrimRight(strings.TrimSpace(in.BaseURL), "/")
		if baseURL == "" {
			if ct == "main" {
				baseURL = defaultAvatarMainURL
			} else {
				baseURL = defaultAvatarRelayURL
			}
		}

		var existEnc, existMask string
		if h.hasDB() {
			_ = h.d.DB.Pool.QueryRow(ctx, `
				SELECT COALESCE(api_key_encrypted,''), COALESCE(api_key_masked,'')
				FROM avatar_channel_configs WHERE workspace_id=$1 AND channel_type=$2
			`, claims.WorkspaceID, ct).Scan(&existEnc, &existMask)
		}
		newEnc, newMask, err := h.d.Cipher.ResolveSecretUpdate(in.APIKey, existEnc, existMask)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "AES-256-GCM 加密渠道密钥失败: "+err.Error())
			return
		}
		extraBytes, _ := json.Marshal(nonNilMap(in.ExtraConfig))
		if h.hasDB() {
			if in.IsDefault {
				_, _ = h.d.DB.Pool.Exec(ctx, `UPDATE avatar_channel_configs SET is_default=FALSE WHERE workspace_id=$1`, claims.WorkspaceID)
			}
			_, err = h.d.DB.Pool.Exec(ctx, `
				INSERT INTO avatar_channel_configs(id, workspace_id, channel_type, base_url, api_key_encrypted, api_key_masked, is_default, extra_config)
				VALUES($1,$2,$3,$4,$5,$6,$7,$8::jsonb)
				ON CONFLICT (workspace_id, channel_type)
				DO UPDATE SET base_url=EXCLUDED.base_url, api_key_encrypted=EXCLUDED.api_key_encrypted,
				              api_key_masked=EXCLUDED.api_key_masked, is_default=EXCLUDED.is_default,
				              extra_config=EXCLUDED.extra_config, updated_at=NOW()
			`, "ch_"+uuid.NewString()[:12], claims.WorkspaceID, ct, baseURL, newEnc, newMask, in.IsDefault, string(extraBytes))
			if err != nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, "保存全驱渠道配置失败: "+err.Error())
				return
			}
		}
		saved = append(saved, channelDTO{
			ChannelType: ct, DisplayName: channelDisplayName(ct), BaseURL: baseURL,
			HasAPIKey: newEnc != "", APIKeyMasked: newMask, IsDefault: in.IsDefault, ExtraConfig: in.ExtraConfig,
		})
	}

	if h.hasDB() {
		saved = h.listMaskedChannels(ctx, claims.WorkspaceID)
	}
	common.OK(w, map[string]any{"channels": saved, "saved": true})
}

func (h *Handler) listMaskedChannels(ctx context.Context, wsID string) []channelDTO {
	byType := map[string]channelDTO{
		"main":  {ChannelType: "main", DisplayName: "全驱主站", BaseURL: defaultAvatarMainURL, IsDefault: true},
		"relay": {ChannelType: "relay", DisplayName: "全驱中转站", BaseURL: defaultAvatarRelayURL},
	}
	if h.hasDB() {
		rows, err := h.d.DB.Pool.Query(ctx, `
			SELECT channel_type, base_url, api_key_encrypted <> '', api_key_masked, is_default, extra_config
			FROM avatar_channel_configs WHERE workspace_id=$1
		`, wsID)
		if err == nil {
			defer rows.Close()
			for rows.Next() {
				var ct, base, masked string
				var hasKey, isDef bool
				var extraRaw []byte
				if err := rows.Scan(&ct, &base, &hasKey, &masked, &isDef, &extraRaw); err != nil {
					continue
				}
				var extra map[string]any
				_ = json.Unmarshal(extraRaw, &extra)
				byType[ct] = channelDTO{
					ChannelType: ct, DisplayName: channelDisplayName(ct), BaseURL: base,
					HasAPIKey: hasKey, APIKeyMasked: masked, IsDefault: isDef, ExtraConfig: extra,
				}
			}
		}
	}
	return []channelDTO{byType["main"], byType["relay"]}
}

func (h *Handler) resolveActiveExternalChannel(ctx context.Context, wsID, preferred string) (*channelSecret, bool) {
	if !h.hasDB() || h.d.Cipher == nil || strings.EqualFold(preferred, "local") {
		return nil, false
	}
	order := []string{"main", "relay"}
	if preferred == "relay" {
		order = []string{"relay", "main"}
	}
	for _, ct := range order {
		var base, enc string
		var isDef bool
		err := h.d.DB.Pool.QueryRow(ctx, `
			SELECT base_url, api_key_encrypted, is_default FROM avatar_channel_configs
			WHERE workspace_id=$1 AND channel_type=$2 AND api_key_encrypted <> ''
		`, wsID, ct).Scan(&base, &enc, &isDef)
		if err != nil || enc == "" {
			continue
		}
		plain, err := h.d.Cipher.Decrypt(enc)
		if err == nil && strings.TrimSpace(plain) != "" {
			return &channelSecret{ChannelType: ct, BaseURL: strings.TrimRight(base, "/"), APIKey: strings.TrimSpace(plain), IsDefault: isDef}, true
		}
	}
	return nil, false
}

func channelDisplayName(ct string) string {
	if ct == "relay" {
		return "全驱中转站"
	}
	return "全驱主站"
}
