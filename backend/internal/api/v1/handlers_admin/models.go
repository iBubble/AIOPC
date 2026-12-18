package handlers_admin

import (
	"net/http"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type resProviderUpsertReq struct {
	CardType       string         `json:"card_type"`
	DisplayName    string         `json:"display_name"`
	ProviderVendor string         `json:"provider_vendor"`
	BaseURL        string         `json:"base_url"`
	ModelID        string         `json:"model_id"`
	Protocol       string         `json:"protocol"`
	APIKey         string         `json:"api_key"`
	ClearAPIKey    bool           `json:"clear_api_key"`
	IsDefault      *bool          `json:"is_default"`
	Enabled        *bool          `json:"enabled"`
	Priority       *int           `json:"priority"`
	ExtraConfig    map[string]any `json:"extra_config"`
}

func resHandleGetModelPolicy(d *common.Deps, store resProviderStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		policy := resDefaultPolicy()
		if store != nil {
			if loaded, err := store.GetPolicy(r.Context()); err == nil {
				policy = loaded
			}
		}
		var nodes []resSrvorNodeItem
		if d != nil && d.Config != nil {
			nodes = resProbeSRVORNodes(r.Context(), &d.Config.SRVOR)
		} else {
			nodes = []resSrvorNodeItem{}
		}
		common.OK(w, map[string]any{
			"policy":               policy,
			"allow_user_override":  policy.AllowUserOverride,
			"default_route_mode":   policy.DefaultRouteMode,
			"fallback_to_srvor":    policy.FallbackToSRVOR,
			"audit_prompt_enabled": policy.AuditPromptEnabled,
			"updated_at":           policy.UpdatedAt,
			"srvor_nodes":          nodes,
			"card_types":           resProviderCatalog,
		})
	}
}

func resHandleUpdateModelPolicy(d *common.Deps, store resProviderStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			AllowUserOverride  *bool   `json:"allow_user_override"`
			DefaultRouteMode   *string `json:"default_route_mode"`
			FallbackToSRVOR    *bool   `json:"fallback_to_srvor"`
			AuditPromptEnabled *bool   `json:"audit_prompt_enabled"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		if req.DefaultRouteMode != nil {
			mode := strings.TrimSpace(*req.DefaultRouteMode)
			if mode != "user_first" && mode != "global_first" && mode != "srvor_only" {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "default_route_mode 仅支持 user_first / global_first / srvor_only")
				return
			}
		}
		if store == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接，当前处于只读降级模式")
			return
		}
		cur, err := store.GetPolicy(r.Context())
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "读取当前模型策略失败")
			return
		}
		if req.AllowUserOverride != nil {
			cur.AllowUserOverride = *req.AllowUserOverride
		}
		if req.DefaultRouteMode != nil {
			cur.DefaultRouteMode = strings.TrimSpace(*req.DefaultRouteMode)
		}
		if req.FallbackToSRVOR != nil {
			cur.FallbackToSRVOR = *req.FallbackToSRVOR
		}
		if req.AuditPromptEnabled != nil {
			cur.AuditPromptEnabled = *req.AuditPromptEnabled
		}
		cur.UpdatedAt = time.Now().Format(time.RFC3339)

		if err := store.SavePolicy(r.Context(), cur); err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "保存模型路由策略失败")
			return
		}
		resRecordAudit(r.Context(), d, r, "models.policy.update", "system_setting", "llm_policy", "更新大模型路由策略", map[string]any{
			"allow_user_override":  cur.AllowUserOverride,
			"default_route_mode":   cur.DefaultRouteMode,
			"fallback_to_srvor":    cur.FallbackToSRVOR,
			"audit_prompt_enabled": cur.AuditPromptEnabled,
		})
		common.OK(w, cur)
	}
}

func resHandleListModelProviders(_ *common.Deps, store resProviderStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cardType := strings.TrimSpace(r.URL.Query().Get("card_type"))
		if store == nil {
			common.OK(w, map[string]any{"items": []resProviderRecord{}, "total": 0, "card_types": resProviderCatalog})
			return
		}
		items, err := store.ListProviders(r.Context(), cardType)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询全局模型渠道失败")
			return
		}
		common.OK(w, map[string]any{"items": items, "total": len(items), "card_types": resProviderCatalog})
	}
}

func resHandleCreateModelProvider(d *common.Deps, store resProviderStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req resProviderUpsertReq
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		ct := strings.TrimSpace(req.CardType)
		meta, ok := resFindProviderMeta(ct)
		if !ok {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "不支持的渠道卡片类型 card_type: "+ct)
			return
		}
		disp := strings.TrimSpace(req.DisplayName)
		if disp == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "渠道显示名称 display_name 不能为空")
			return
		}
		if store == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接，当前处于只读降级模式")
			return
		}

		var encKey, masked string
		if trimmedKey := strings.TrimSpace(req.APIKey); trimmedKey != "" {
			if d == nil || d.Cipher == nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, "服务端加密组件未初始化")
				return
			}
			var err error
			encKey, err = d.Cipher.Encrypt(trimmedKey)
			if err != nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, "加密 API Key 失败")
				return
			}
			masked = security.MaskAPIKey(trimmedKey)
		}

		vendor := strings.TrimSpace(req.ProviderVendor)
		if vendor == "" {
			vendor = "openai_compatible"
		}
		proto := strings.TrimSpace(req.Protocol)
		if proto == "" {
			proto = meta.DefaultProtocol
		}
		enabled := true
		if req.Enabled != nil {
			enabled = *req.Enabled
		}
		isDefault := false
		if req.IsDefault != nil {
			isDefault = *req.IsDefault
		}
		priority := 100
		if req.Priority != nil {
			priority = *req.Priority
		}
		extra := req.ExtraConfig
		if extra == nil {
			extra = map[string]any{}
		}
		now := time.Now()
		rec := &resProviderRecord{
			ID: "sysprv_" + uuid.NewString()[:12], CardType: ct, DisplayName: disp,
			ProviderVendor: vendor, BaseURL: strings.TrimRight(strings.TrimSpace(req.BaseURL), "/"),
			ModelID: strings.TrimSpace(req.ModelID), Protocol: proto,
			APIKeyEncrypted: encKey, HasAPIKey: encKey != "", APIKeyMasked: masked,
			IsDefault: isDefault, Enabled: enabled, Priority: priority,
			ExtraConfig: extra, CreatedAt: now, UpdatedAt: now,
		}
		if err := store.CreateProvider(r.Context(), rec); err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "新增全局模型渠道失败")
			return
		}
		resRecordAudit(r.Context(), d, r, "models.provider.create", "system_model_provider", rec.ID, "新增模型渠道: "+rec.DisplayName, map[string]any{
			"card_type": rec.CardType, "provider_vendor": rec.ProviderVendor, "is_default": rec.IsDefault, "has_api_key": rec.HasAPIKey,
		})
		common.OK(w, rec)
	}
}

type resProviderUpdateReq struct {
	CardType       *string        `json:"card_type"`
	DisplayName    *string        `json:"display_name"`
	ProviderVendor *string        `json:"provider_vendor"`
	BaseURL        *string        `json:"base_url"`
	ModelID        *string        `json:"model_id"`
	Protocol       *string        `json:"protocol"`
	APIKey         string         `json:"api_key"`
	ClearAPIKey    bool           `json:"clear_api_key"`
	IsDefault      *bool          `json:"is_default"`
	Enabled        *bool          `json:"enabled"`
	Priority       *int           `json:"priority"`
	ExtraConfig    map[string]any `json:"extra_config"`
}

func resHandleUpdateModelProvider(d *common.Deps, store resProviderStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(chi.URLParam(r, "id"))
		if id == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少模型渠道 ID")
			return
		}
		var req resProviderUpdateReq
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		if req.CardType != nil {
			ct := strings.TrimSpace(*req.CardType)
			if _, ok := resFindProviderMeta(ct); !ok {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "不支持的渠道卡片类型 card_type: "+ct)
				return
			}
		}
		if req.DisplayName != nil && strings.TrimSpace(*req.DisplayName) == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "渠道显示名称 display_name 不能为空")
			return
		}
		if store == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接，当前处于只读降级模式")
			return
		}
		rec, err := store.GetProvider(r.Context(), id)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "模型渠道不存在")
			return
		}
		if req.CardType != nil {
			rec.CardType = strings.TrimSpace(*req.CardType)
		}
		if req.DisplayName != nil {
			rec.DisplayName = strings.TrimSpace(*req.DisplayName)
		}
		if req.ProviderVendor != nil && strings.TrimSpace(*req.ProviderVendor) != "" {
			rec.ProviderVendor = strings.TrimSpace(*req.ProviderVendor)
		}
		if req.BaseURL != nil {
			rec.BaseURL = strings.TrimRight(strings.TrimSpace(*req.BaseURL), "/")
		}
		if req.ModelID != nil {
			rec.ModelID = strings.TrimSpace(*req.ModelID)
		}
		if req.Protocol != nil && strings.TrimSpace(*req.Protocol) != "" {
			rec.Protocol = strings.TrimSpace(*req.Protocol)
		}
		if req.ClearAPIKey {
			rec.APIKeyEncrypted = ""
			rec.APIKeyMasked = ""
		} else if strings.TrimSpace(req.APIKey) != "" {
			if d == nil || d.Cipher == nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, "服务端加密组件未初始化")
				return
			}
			enc, masked, rErr := d.Cipher.ResolveSecretUpdate(req.APIKey, rec.APIKeyEncrypted, rec.APIKeyMasked)
			if rErr != nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, "加密 API Key 失败")
				return
			}
			rec.APIKeyEncrypted = enc
			rec.APIKeyMasked = masked
		}
		rec.HasAPIKey = rec.APIKeyEncrypted != ""
		if req.IsDefault != nil {
			rec.IsDefault = *req.IsDefault
		}
		if req.Enabled != nil {
			rec.Enabled = *req.Enabled
		}
		if req.Priority != nil {
			rec.Priority = *req.Priority
		}
		if req.ExtraConfig != nil {
			if rec.ExtraConfig == nil {
				rec.ExtraConfig = map[string]any{}
			}
			for k, v := range req.ExtraConfig {
				rec.ExtraConfig[k] = v
			}
		}
		rec.UpdatedAt = time.Now()
		if err := store.UpdateProvider(r.Context(), rec); err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "更新模型渠道失败")
			return
		}
		resRecordAudit(r.Context(), d, r, "models.provider.update", "system_model_provider", rec.ID, "更新模型渠道: "+rec.DisplayName, map[string]any{
			"card_type": rec.CardType, "is_default": rec.IsDefault, "enabled": rec.Enabled, "has_api_key": rec.HasAPIKey,
		})
		common.OK(w, rec)
	}
}

func resHandleDeleteModelProvider(d *common.Deps, store resProviderStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(chi.URLParam(r, "id"))
		if id == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少模型渠道 ID")
			return
		}
		if store == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接，当前处于只读降级模式")
			return
		}
		deleted, err := store.DeleteProvider(r.Context(), id)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "删除模型渠道失败")
			return
		}
		if !deleted {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "模型渠道不存在")
			return
		}
		resRecordAudit(r.Context(), d, r, "models.provider.delete", "system_model_provider", id, "删除模型渠道: "+id, nil)
		common.OK(w, map[string]any{"deleted": true, "id": id})
	}
}
