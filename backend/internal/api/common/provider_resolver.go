package common

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ai-opc/opc-server/internal/srvor"
)

const (
	defaultVolcTTSV3URL   = "https://openspeech.bytedance.com/api/v3/tts/unidirectional"
	defaultAvatarMainURL  = "https://a.apivip.vip"
	defaultAvatarRelayURL = "https://api.cnsora2.com"
)

// ResolvedProvider 描述三级路由解析后的大模型或推理渠道结果。
type ResolvedProvider struct {
	External     srvor.ExternalProvider
	Source       string // user | system | local
	IsExternal   bool   // true 表示命中用户私有或后台全局外部通道
	ProviderID   string // 命中后台全局通道时的记录 ID
	DisplayName  string
	APIKeyMasked string
	ExtraConfig  map[string]any
}

// ResolvedAvatarChannel 描述三级路由解析后的全驱数字人云端渠道结果。
type ResolvedAvatarChannel struct {
	ChannelType string // main | relay
	BaseURL     string
	APIKey      string
	IsDefault   bool
	Source      string // user | system
}

// AllowUserProviderOverride 读取 system_settings.llm_policy.allow_user_override（默认 true）。
func AllowUserProviderOverride(ctx context.Context, d *Deps) bool {
	if d == nil || d.DB == nil || d.DB.Pool == nil {
		return true
	}
	var raw []byte
	if err := d.DB.Pool.QueryRow(ctx, `SELECT value FROM system_settings WHERE key='llm_policy'`).Scan(&raw); err != nil {
		return true
	}
	policy := struct {
		AllowUserOverride bool `json:"allow_user_override"`
	}{AllowUserOverride: true}
	if json.Unmarshal(raw, &policy) != nil {
		return true
	}
	return policy.AllowUserOverride
}

// DefaultLocalEndpoint 返回各模型卡片默认回落的本机 SRVOR 推理地址。
func DefaultLocalEndpoint(d *Deps, cardType string) string {
	if d == nil || d.Config == nil {
		return ""
	}
	switch cardType {
	case "super_agent", "director_m4", "kf_llm":
		return d.Config.SRVOR.LLMURL
	case "image_std", "image_async":
		return d.Config.SRVOR.T2IURL
	case "image_26":
		return d.Config.SRVOR.I2IURL
	case "video_api":
		return d.Config.SRVOR.VideoURL
	case "volc_tts_v3":
		return d.Config.SRVOR.VoiceCloneURL
	default:
		return d.Config.SRVOR.GatewayURL
	}
}

func buildResolvedProvider(d *Deps, source, id, cardType, displayName, baseURL, modelID, protocol, encKey, masked string, extraRaw []byte) (*ResolvedProvider, bool, error) {
	extra := map[string]any{}
	if len(extraRaw) > 0 {
		_ = json.Unmarshal(extraRaw, &extra)
	}
	apiKey := ""
	if encKey != "" && d != nil && d.Cipher != nil {
		dec, err := d.Cipher.Decrypt(encKey)
		if err != nil {
			return nil, false, fmt.Errorf("解密外部渠道 %s API Key 失败: %w", cardType, err)
		}
		apiKey = strings.TrimSpace(dec)
	}

	cleanBase := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if cardType == "volc_tts_v3" {
		if apiKey == "" {
			return nil, false, nil
		}
		if cleanBase == "" {
			cleanBase = defaultVolcTTSV3URL
		}
	} else if cardType == "super_agent" {
		openclawURL, _ := extra["openclaw_url"].(string)
		if cleanBase == "" && strings.TrimSpace(openclawURL) == "" {
			return nil, false, nil
		}
	} else if cleanBase == "" {
		return nil, false, nil
	}

	return &ResolvedProvider{
		External: srvor.ExternalProvider{
			CardType: cardType,
			BaseURL:  cleanBase,
			APIKey:   apiKey,
			ModelID:  strings.TrimSpace(modelID),
			Protocol: strings.TrimSpace(protocol),
		},
		Source:       source,
		IsExternal:   true,
		ProviderID:   id,
		DisplayName:  strings.TrimSpace(displayName),
		APIKeyMasked: strings.TrimSpace(masked),
		ExtraConfig:  extra,
	}, true, nil
}

// ResolveProvider 按三级优先级解析外部/全局/本地模型通道：
// 用户私有 provider_configs（受 llm_policy.allow_user_override 控制） > 后台全局默认 system_model_providers > 本机 SRVOR。
func ResolveProvider(ctx context.Context, d *Deps, workspaceID, cardType string) (*ResolvedProvider, error) {
	ct := strings.TrimSpace(cardType)
	localFallback := &ResolvedProvider{
		Source:     "local",
		IsExternal: false,
		External: srvor.ExternalProvider{
			CardType: ct,
			BaseURL:  strings.TrimRight(DefaultLocalEndpoint(d, ct), "/"),
		},
		ExtraConfig: map[string]any{},
	}
	if d == nil || d.DB == nil || d.DB.Pool == nil || ct == "" {
		return localFallback, nil
	}

	if AllowUserProviderOverride(ctx, d) && strings.TrimSpace(workspaceID) != "" {
		var disp, base, model, proto, encKey, masked string
		var extraRaw []byte
		err := d.DB.Pool.QueryRow(ctx, `
			SELECT COALESCE(display_name,''), COALESCE(base_url,''), COALESCE(model_id,''),
			       COALESCE(protocol,'chat_completions'), COALESCE(api_key_encrypted,''),
			       COALESCE(api_key_masked,''), COALESCE(extra_config,'{}'::jsonb)
			FROM provider_configs
			WHERE workspace_id=$1 AND card_type=$2 AND enabled=TRUE
		`, workspaceID, ct).Scan(&disp, &base, &model, &proto, &encKey, &masked, &extraRaw)
		if err == nil {
			res, ok, bErr := buildResolvedProvider(d, "user", "", ct, disp, base, model, proto, encKey, masked, extraRaw)
			if bErr != nil {
				return nil, bErr
			}
			if ok {
				return res, nil
			}
		}
	}

	rows, err := d.DB.Pool.Query(ctx, `
		SELECT id, COALESCE(display_name,''), COALESCE(base_url,''), COALESCE(model_id,''),
		       COALESCE(protocol,'chat_completions'), COALESCE(api_key_encrypted,''),
		       COALESCE(api_key_masked,''), COALESCE(extra_config,'{}'::jsonb)
		FROM system_model_providers
		WHERE card_type=$1 AND enabled=TRUE
		ORDER BY is_default DESC, priority ASC, updated_at DESC
	`, ct)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var id, disp, base, model, proto, encKey, masked string
			var extraRaw []byte
			if rows.Scan(&id, &disp, &base, &model, &proto, &encKey, &masked, &extraRaw) != nil {
				continue
			}
			res, ok, bErr := buildResolvedProvider(d, "system", id, ct, disp, base, model, proto, encKey, masked, extraRaw)
			if bErr != nil {
				return nil, bErr
			}
			if ok {
				return res, nil
			}
		}
	}
	return localFallback, nil
}

// ResolveAvatarChannel 按三级路由解析全驱数字人云端渠道（用户私有 avatar_channel_configs > 后台全局 system_model_providers > 本地回退）。
func ResolveAvatarChannel(ctx context.Context, d *Deps, workspaceID, preferredChannelType string) (*ResolvedAvatarChannel, bool) {
	pref := strings.ToLower(strings.TrimSpace(preferredChannelType))
	if d == nil || d.DB == nil || d.DB.Pool == nil || d.Cipher == nil || pref == "local" {
		return nil, false
	}

	if AllowUserProviderOverride(ctx, d) && strings.TrimSpace(workspaceID) != "" {
		query := `
			SELECT channel_type, base_url, api_key_encrypted, is_default
			FROM avatar_channel_configs
			WHERE workspace_id=$1 AND api_key_encrypted <> ''
			ORDER BY is_default DESC, updated_at DESC, CASE WHEN channel_type='main' THEN 0 ELSE 1 END
		`
		args := []any{workspaceID}
		if pref == "main" || pref == "relay" {
			query = `
				SELECT channel_type, base_url, api_key_encrypted, is_default
				FROM avatar_channel_configs
				WHERE workspace_id=$1 AND api_key_encrypted <> ''
				ORDER BY CASE WHEN channel_type=$2 THEN 0 ELSE 1 END, is_default DESC, updated_at DESC
			`
			args = []any{workspaceID, pref}
		}
		if rows, err := d.DB.Pool.Query(ctx, query, args...); err == nil {
			defer rows.Close()
			for rows.Next() {
				var ct, base, enc string
				var isDef bool
				if rows.Scan(&ct, &base, &enc, &isDef) != nil || enc == "" {
					continue
				}
				if plain, dErr := d.Cipher.Decrypt(enc); dErr == nil && strings.TrimSpace(plain) != "" {
					return &ResolvedAvatarChannel{
						ChannelType: ct, BaseURL: strings.TrimRight(strings.TrimSpace(base), "/"),
						APIKey: strings.TrimSpace(plain), IsDefault: isDef, Source: "user",
					}, true
				}
			}
		}
	}

	sysQuery := `
		SELECT card_type, COALESCE(base_url,''), api_key_encrypted, is_default
		FROM system_model_providers
		WHERE card_type IN ('avatar_main', 'avatar_relay') AND enabled=TRUE AND api_key_encrypted <> ''
		ORDER BY is_default DESC, priority ASC, updated_at DESC
	`
	var sysArgs []any
	if pref == "main" || pref == "relay" {
		sysQuery = `
			SELECT card_type, COALESCE(base_url,''), api_key_encrypted, is_default
			FROM system_model_providers
			WHERE card_type IN ('avatar_main', 'avatar_relay') AND enabled=TRUE AND api_key_encrypted <> ''
			ORDER BY CASE WHEN card_type=$1 THEN 0 ELSE 1 END, is_default DESC, priority ASC, updated_at DESC
		`
		sysArgs = []any{"avatar_" + pref}
	}
	if rows, err := d.DB.Pool.Query(ctx, sysQuery, sysArgs...); err == nil {
		defer rows.Close()
		for rows.Next() {
			var ct, base, enc string
			var isDef bool
			if rows.Scan(&ct, &base, &enc, &isDef) != nil || enc == "" {
				continue
			}
			plain, dErr := d.Cipher.Decrypt(enc)
			if dErr != nil || strings.TrimSpace(plain) == "" {
				continue
			}
			chType := "main"
			cleanBase := strings.TrimRight(strings.TrimSpace(base), "/")
			if ct == "avatar_relay" {
				chType = "relay"
				if cleanBase == "" {
					cleanBase = defaultAvatarRelayURL
				}
			} else if cleanBase == "" {
				cleanBase = defaultAvatarMainURL
			}
			return &ResolvedAvatarChannel{
				ChannelType: chType, BaseURL: cleanBase,
				APIKey: strings.TrimSpace(plain), IsDefault: isDef, Source: "system",
			}, true
		}
	}
	return nil, false
}
