package handlers_core

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type providerCardMeta struct {
	CardType        string
	DisplayName     string
	Description     string
	DefaultProtocol string
	LocalModel      string
	Category        string
}

var providerCatalog = []providerCardMeta{
	{"super_agent", "超级智能体 LLM / VLM", "AI 智能助手与全局通用推理通道（默认本地 Qwen3.8-27B）", "chat_completions", "qwen3.8-27b", "llm"},
	{"image_std", "智能图片标准通道", "文生图与图像编辑兼容 OpenAI Image 通道（默认 Z-Image-Turbo）", "openai_image", "Z-Image-Turbo", "image"},
	{"image_26", "Image 2.6 商业生图", "高质量商业设计图与广告海报外部通道（默认回退本地 Qwen-Edit）", "openai_image", "Qwen-Image-Edit-2511", "image"},
	{"image_async", "GPT Image 异步生图", "高分辨率异步任务制图像生成通道（支持批量队列）", "async_task", "Z-Image-Turbo", "image"},
	{"video_api", "外部视频生成 API", "云端文生/图生视频扩展通道（默认直连 MiniMax-H3）", "async_task", "MiniMax-H3", "video"},
	{"director_m4", "导演分镜 MiniMax-M4", "影视导演分镜写作与结构化策划模型（默认回退 Qwen3.8/DeepSeek）", "chat_completions", "qwen3.8-27b", "director"},
	{"volc_tts_v3", "火山豆包语音 V3", "云端多语种与情感播报参考音色合成（默认回退本地 VoiceClone）", "async_task", "srvor-voiceclone", "audio"},
	{"kf_llm", "微信客服大脑 LLM", "企业微信智能客服自动回复推理模型（默认本地 Qwen3.8-27B）", "chat_completions", "qwen3.8-27b", "kf"},
}

func findProviderMeta(cardType string) (providerCardMeta, bool) {
	for _, m := range providerCatalog {
		if m.CardType == cardType {
			return m, true
		}
	}
	return providerCardMeta{}, false
}

func handleProvidersList(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, _ := security.ClaimsFromContext(r.Context())
		saved := map[string]map[string]any{}

		if d.DB != nil && d.DB.Pool != nil {
			rows, err := d.DB.Pool.Query(r.Context(), `
				SELECT card_type, display_name, base_url, model_id, protocol,
				       (api_key_encrypted <> '') AS has_api_key, api_key_masked,
				       enabled, extra_config, updated_at
				FROM provider_configs WHERE workspace_id=$1
			`, claims.WorkspaceID)
			if err == nil {
				defer rows.Close()
				for rows.Next() {
					var ct, name, baseURL, modelID, proto, masked string
					var hasKey, enabled bool
					var extraRaw []byte
					var updatedAt time.Time
					if rows.Scan(&ct, &name, &baseURL, &modelID, &proto, &hasKey, &masked, &enabled, &extraRaw, &updatedAt) == nil {
						extra := map[string]any{}
						_ = json.Unmarshal(extraRaw, &extra)
						saved[ct] = map[string]any{
							"card_type": ct, "display_name": name, "base_url": baseURL,
							"model_id": modelID, "protocol": proto,
							"has_api_key": hasKey, "api_key_masked": masked,
							"enabled": enabled, "extra_config": extra, "updated_at": updatedAt,
						}
					}
				}
			}
		}

		items := make([]map[string]any, 0, len(providerCatalog))
		for _, meta := range providerCatalog {
			item := map[string]any{
				"card_type":      meta.CardType,
				"display_name":   meta.DisplayName,
				"description":    meta.Description,
				"category":       meta.Category,
				"base_url":       "",
				"model_id":       meta.LocalModel,
				"protocol":       meta.DefaultProtocol,
				"has_api_key":    false,
				"api_key_masked": "",
				"enabled":        true,
				"local_fallback": defaultLocalEndpoint(d, meta.CardType),
				"extra_config":   map[string]any{},
			}
			if row, ok := saved[meta.CardType]; ok {
				for k, v := range row {
					if k == "display_name" && v == "" {
						continue
					}
					item[k] = v
				}
			}
			items = append(items, item)
		}
		allowOverride := common.AllowUserProviderOverride(r.Context(), d)
		common.OK(w, map[string]any{
			"items":               items,
			"total":               len(items),
			"allow_user_override": allowOverride,
		})
	}
}

func handleProviderUpsert(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, _ := security.ClaimsFromContext(r.Context())
		if !common.AllowUserProviderOverride(r.Context(), d) {
			canManage := false
			if d.RBAC != nil {
				canManage, _ = d.RBAC.HasPermission(r.Context(), claims.UserID, claims.Role, "admin:models:manage")
			} else {
				canManage = strings.EqualFold(claims.Role, "admin")
			}
			if !canManage {
				common.Error(w, http.StatusForbidden, common.CodeForbidden, "管理员已关闭工作空间自定义大模型覆盖，无权修改该配置")
				return
			}
		}
		if d.DB == nil || d.DB.Pool == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		if d.Cipher == nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "服务端加密组件未初始化")
			return
		}
		cardType := strings.TrimSpace(chi.URLParam(r, "card_type"))
		meta, ok := findProviderMeta(cardType)
		if !ok {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "不支持的 API 配置卡片类型: "+cardType)
			return
		}
		var req struct {
			DisplayName string         `json:"display_name"`
			BaseURL     string         `json:"base_url"`
			ModelID     string         `json:"model_id"`
			Protocol    string         `json:"protocol"`
			APIKey      string         `json:"api_key"`
			ClearAPIKey bool           `json:"clear_api_key"`
			Enabled     *bool          `json:"enabled"`
			ExtraConfig map[string]any `json:"extra_config"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}

		var existingEnc, existingMasked string
		var existingExtraRaw []byte
		_ = d.DB.Pool.QueryRow(r.Context(), `
			SELECT api_key_encrypted, api_key_masked, extra_config FROM provider_configs
			WHERE workspace_id=$1 AND card_type=$2
		`, claims.WorkspaceID, cardType).Scan(&existingEnc, &existingMasked, &existingExtraRaw)

		var finalEnc, finalMasked string
		var err error
		if req.ClearAPIKey {
			finalEnc, finalMasked = "", ""
		} else {
			finalEnc, finalMasked, err = d.Cipher.ResolveSecretUpdate(req.APIKey, existingEnc, existingMasked)
			if err != nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, "加密 API Key 失败")
				return
			}
		}

		displayName := strings.TrimSpace(req.DisplayName)
		if displayName == "" {
			displayName = meta.DisplayName
		}
		protocol := strings.TrimSpace(req.Protocol)
		if protocol == "" {
			protocol = meta.DefaultProtocol
		}
		enabled := true
		if req.Enabled != nil {
			enabled = *req.Enabled
		}
		extra := map[string]any{}
		if len(existingExtraRaw) > 0 {
			_ = json.Unmarshal(existingExtraRaw, &extra)
		}
		for k, v := range req.ExtraConfig {
			extra[k] = v
		}
		if extra == nil {
			extra = map[string]any{}
		}
		extraJSON, _ := json.Marshal(extra)

		_, err = d.DB.Pool.Exec(r.Context(), `
			INSERT INTO provider_configs(id, workspace_id, card_type, display_name, base_url, model_id, protocol, api_key_encrypted, api_key_masked, enabled, extra_config)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11::jsonb)
			ON CONFLICT (workspace_id, card_type) DO UPDATE SET
				display_name = EXCLUDED.display_name,
				base_url = EXCLUDED.base_url,
				model_id = EXCLUDED.model_id,
				protocol = EXCLUDED.protocol,
				api_key_encrypted = EXCLUDED.api_key_encrypted,
				api_key_masked = EXCLUDED.api_key_masked,
				enabled = EXCLUDED.enabled,
				extra_config = EXCLUDED.extra_config,
				updated_at = NOW()
		`, "prv_"+uuid.NewString()[:12], claims.WorkspaceID, cardType, displayName,
			strings.TrimRight(strings.TrimSpace(req.BaseURL), "/"),
			strings.TrimSpace(req.ModelID), protocol, finalEnc, finalMasked, enabled, string(extraJSON))
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "保存 API 配置失败")
			return
		}
		common.OK(w, map[string]any{
			"card_type":      cardType,
			"display_name":   displayName,
			"base_url":       strings.TrimRight(strings.TrimSpace(req.BaseURL), "/"),
			"model_id":       strings.TrimSpace(req.ModelID),
			"protocol":       protocol,
			"has_api_key":    finalEnc != "",
			"api_key_masked": finalMasked,
			"enabled":        enabled,
			"extra_config":   extra,
		})
	}
}
