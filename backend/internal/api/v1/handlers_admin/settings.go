package handlers_admin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/jackc/pgx/v5/pgxpool"
)

type coreBrandingSettings struct {
	BrandName     string `json:"brand_name"`
	BrandSubtitle string `json:"brand_subtitle"`
	CopyrightText string `json:"copyright_text"`
	LogoURL       string `json:"logo_url,omitempty"`
}

type coreRegistrationPolicy struct {
	AllowRegistration     bool   `json:"allow_registration"`
	RequireInviteCode     bool   `json:"require_invite_code"`
	DefaultRegisterPoints int64  `json:"default_register_points"`
	DefaultStorageQuotaGB int64  `json:"default_storage_quota_gb"`
	DefaultRoleCode       string `json:"default_role_code"`
}

type coreRateLimitsConfig struct {
	APIRPM                    int `json:"api_rpm"`
	UploadMaxMB               int `json:"upload_max_mb"`
	MaxConcurrentTasksPerUser int `json:"max_concurrent_tasks_per_user"`
	ChatMaxAttachments        int `json:"chat_max_attachments"`
}

type coreSecurityPolicy struct {
	PasswordMinLength         int  `json:"password_min_length"`
	PasswordMaxLength         int  `json:"password_max_length"`
	SessionTTLHours           int  `json:"session_ttl_hours"`
	KickOnPasswordChange      bool `json:"kick_on_password_change"`
	AllowUserProviderOverride bool `json:"allow_user_provider_override"`
}

type corePointsBillingConfig struct {
	Enabled bool `json:"enabled"`
}

type coreLlmPolicyConfig struct {
	AllowUserOverride  bool   `json:"allow_user_override"`
	DefaultRouteMode   string `json:"default_route_mode"`
	FallbackToSrvor    bool   `json:"fallback_to_srvor"`
	AuditPromptEnabled bool   `json:"audit_prompt_enabled"`
}

type coreSystemSettingsPayload struct {
	Branding           coreBrandingSettings            `json:"branding"`
	RegistrationPolicy coreRegistrationPolicy          `json:"registration_policy"`
	RateLimits         coreRateLimitsConfig            `json:"rate_limits"`
	NavSwitches        map[string]bool                 `json:"nav_switches"`
	SecurityPolicy     coreSecurityPolicy              `json:"security_policy"`
	PointsBilling      corePointsBillingConfig         `json:"points_billing"`
	LlmPolicy          coreLlmPolicyConfig             `json:"llm_policy"`
	ReferenceGallery   common.ReferenceGallerySettings `json:"reference_gallery"`
}

type coreSettingsStore interface {
	LoadRawSettings(ctx context.Context, keys []string) (map[string]json.RawMessage, error)
	SaveRawSettings(ctx context.Context, updates map[string]coreSettingEntry) error
}

type coreSettingEntry struct {
	Value       json.RawMessage
	Description string
}

type corePgSettingsStore struct {
	pool *pgxpool.Pool
}

func coreNewSettingsStore(d *common.Deps) coreSettingsStore {
	if d == nil || d.DB == nil || d.DB.Pool == nil {
		return nil
	}
	return &corePgSettingsStore{pool: d.DB.Pool}
}

func coreDefaultSettingsPayload(d *common.Deps) coreSystemSettingsPayload {
	brandName := "OPC工作站"
	brandSub := "新媒体 Agent 智能创作平台"
	copyright := "© 2026 OPC工作站 · 全模态 AI 创作平台"
	if d != nil && d.Config != nil {
		if coreStr(d.Config.BrandName) != "" {
			brandName = d.Config.BrandName
		}
		if coreStr(d.Config.BrandSubtitle) != "" {
			brandSub = d.Config.BrandSubtitle
		}
		if coreStr(d.Config.CopyrightText) != "" {
			copyright = d.Config.CopyrightText
		}
	}
	return coreSystemSettingsPayload{
		Branding: coreBrandingSettings{
			BrandName:     brandName,
			BrandSubtitle: brandSub,
			CopyrightText: copyright,
		},
		RegistrationPolicy: coreRegistrationPolicy{
			AllowRegistration:     true,
			DefaultRegisterPoints: 1000,
			DefaultStorageQuotaGB: 100,
			DefaultRoleCode:       "creator",
		},
		RateLimits: coreRateLimitsConfig{
			APIRPM:                    120,
			UploadMaxMB:               2048,
			MaxConcurrentTasksPerUser: 5,
			ChatMaxAttachments:        8,
		},
		NavSwitches: map[string]bool{
			"prompt-library": false,
			"api-config":     false,
			"system-center":  false,
		},
		SecurityPolicy: coreSecurityPolicy{
			PasswordMinLength:         12,
			PasswordMaxLength:         128,
			SessionTTLHours:           168,
			KickOnPasswordChange:      true,
			AllowUserProviderOverride: true,
		},
		PointsBilling: corePointsBillingConfig{Enabled: false},
		LlmPolicy: coreLlmPolicyConfig{
			AllowUserOverride: true,
			DefaultRouteMode:  "user_first",
			FallbackToSrvor:   true,
		},
		ReferenceGallery: common.DefaultReferenceGallerySettings(),
	}
}

var coreSettingKeys = []string{
	"branding", "registration_policy", "rate_limits",
	"nav_switches", "security_policy", "points_billing", "llm_policy", "reference_gallery",
}

func (s *corePgSettingsStore) LoadRawSettings(ctx context.Context, keys []string) (map[string]json.RawMessage, error) {
	rows, err := s.pool.Query(ctx, `SELECT key, value FROM system_settings WHERE key = ANY($1)`, keys)
	if err != nil {
		return nil, fmt.Errorf("读取系统配置失败: %w", err)
	}
	defer rows.Close()
	out := make(map[string]json.RawMessage, len(keys))
	for rows.Next() {
		var k string
		var raw []byte
		if err := rows.Scan(&k, &raw); err != nil {
			return nil, err
		}
		out[k] = json.RawMessage(raw)
	}
	return out, rows.Err()
}

func (s *corePgSettingsStore) SaveRawSettings(ctx context.Context, updates map[string]coreSettingEntry) error {
	if len(updates) == 0 {
		return nil
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("开启更新系统设置事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for key, entry := range updates {
		if _, err := tx.Exec(ctx, `
			INSERT INTO system_settings(key, value, description, updated_at)
			VALUES($1, $2::jsonb, $3, NOW())
			ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value, updated_at=NOW()
		`, key, string(entry.Value), entry.Description); err != nil {
			return fmt.Errorf("保存系统设置 %s 失败: %w", key, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("提交系统设置事务失败: %w", err)
	}
	return nil
}

func coreLoadMergedSettings(ctx context.Context, d *common.Deps, store coreSettingsStore) (coreSystemSettingsPayload, error) {
	res := coreDefaultSettingsPayload(d)
	if store == nil {
		return res, nil
	}
	rawMap, err := store.LoadRawSettings(ctx, coreSettingKeys)
	if err != nil {
		return res, err
	}
	if raw, ok := rawMap["branding"]; ok && len(raw) > 0 {
		_ = json.Unmarshal(raw, &res.Branding)
	}
	if raw, ok := rawMap["registration_policy"]; ok && len(raw) > 0 {
		_ = json.Unmarshal(raw, &res.RegistrationPolicy)
	}
	if raw, ok := rawMap["rate_limits"]; ok && len(raw) > 0 {
		_ = json.Unmarshal(raw, &res.RateLimits)
	}
	if raw, ok := rawMap["nav_switches"]; ok && len(raw) > 0 {
		_ = json.Unmarshal(raw, &res.NavSwitches)
	}
	if raw, ok := rawMap["security_policy"]; ok && len(raw) > 0 {
		_ = json.Unmarshal(raw, &res.SecurityPolicy)
	}
	if raw, ok := rawMap["points_billing"]; ok && len(raw) > 0 {
		_ = json.Unmarshal(raw, &res.PointsBilling)
	}
	if raw, ok := rawMap["llm_policy"]; ok && len(raw) > 0 {
		_ = json.Unmarshal(raw, &res.LlmPolicy)
	}
	if raw, ok := rawMap["reference_gallery"]; ok && len(raw) > 0 {
		_ = json.Unmarshal(raw, &res.ReferenceGallery)
	}
	// 以 llm_policy.allow_user_override 为权威锚点回填安全策略显隐字段
	res.SecurityPolicy.AllowUserProviderOverride = res.LlmPolicy.AllowUserOverride
	return res, nil
}

func handleAdminSettingsGet(d *common.Deps) http.HandlerFunc {
	return coreHandleAdminSettingsGet(d, coreNewSettingsStore(d))
}

func coreHandleAdminSettingsGet(d *common.Deps, store coreSettingsStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		payload, err := coreLoadMergedSettings(r.Context(), d, store)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		common.OK(w, payload)
	}
}

func handleAdminSettingsUpdate(d *common.Deps) http.HandlerFunc {
	return coreHandleAdminSettingsUpdate(d, coreNewSettingsStore(d), coreNewAuditStore(d))
}

func coreApplySettingsPatch(cur *coreSystemSettingsPayload, req map[string]json.RawMessage) (map[string]coreSettingEntry, []string, string) {
	updates := make(map[string]coreSettingEntry, 7)
	changed := make([]string, 0, 7)
	addUpdate := func(key string, val any, desc string) {
		b, _ := json.Marshal(val)
		updates[key] = coreSettingEntry{Value: b, Description: desc}
		changed = append(changed, key)
	}

	if raw, ok := req["branding"]; ok {
		if err := json.Unmarshal(raw, &cur.Branding); err != nil {
			return nil, nil, "branding 配置格式错误"
		}
		cur.Branding.BrandName = coreStr(cur.Branding.BrandName)
		cur.Branding.BrandSubtitle = coreStr(cur.Branding.BrandSubtitle)
		cur.Branding.CopyrightText = coreStr(cur.Branding.CopyrightText)
		if cur.Branding.BrandName == "" {
			return nil, nil, "平台品牌名称不能为空"
		}
		addUpdate("branding", cur.Branding, "动态品牌名称、副标题与版权文案")
	}
	if raw, ok := req["registration_policy"]; ok {
		if err := json.Unmarshal(raw, &cur.RegistrationPolicy); err != nil {
			return nil, nil, "registration_policy 配置格式错误"
		}
		if cur.RegistrationPolicy.DefaultRegisterPoints < 0 || cur.RegistrationPolicy.DefaultStorageQuotaGB < 0 {
			return nil, nil, "默认赠送积分与存储配额不能为负数"
		}
		addUpdate("registration_policy", cur.RegistrationPolicy, "新用户注册开关与默认赠送积分/存储配额策略")
	}
	if raw, ok := req["rate_limits"]; ok {
		if err := json.Unmarshal(raw, &cur.RateLimits); err != nil {
			return nil, nil, "rate_limits 配置格式错误"
		}
		if cur.RateLimits.APIRPM < 0 || cur.RateLimits.UploadMaxMB < 0 ||
			cur.RateLimits.MaxConcurrentTasksPerUser < 0 || cur.RateLimits.ChatMaxAttachments < 0 {
			return nil, nil, "限流与并发参数不能为负数"
		}
		addUpdate("rate_limits", cur.RateLimits, "全局请求限流与并发队列策略")
	}
	if raw, ok := req["nav_switches"]; ok {
		var navPatch map[string]bool
		if err := json.Unmarshal(raw, &navPatch); err != nil {
			return nil, nil, "nav_switches 配置格式错误"
		}
		if cur.NavSwitches == nil {
			cur.NavSwitches = map[string]bool{}
		}
		for k, v := range navPatch {
			cur.NavSwitches[k] = v
		}
		addUpdate("nav_switches", cur.NavSwitches, "前台导航模块动态开关")
	}
	if raw, ok := req["points_billing"]; ok {
		if err := json.Unmarshal(raw, &cur.PointsBilling); err != nil {
			return nil, nil, "points_billing 配置格式错误"
		}
		addUpdate("points_billing", cur.PointsBilling, "积分扣费总开关")
	}
	if raw, ok := req["reference_gallery"]; ok {
		if err := json.Unmarshal(raw, &cur.ReferenceGallery); err != nil {
			return nil, nil, "reference_gallery 配置格式错误"
		}
		addUpdate("reference_gallery", cur.ReferenceGallery, "4,070 角色参考图库全局开关与敏感过滤策略")
	}
	return updates, changed, ""
}

func coreApplyPolicyPatch(cur *coreSystemSettingsPayload, req map[string]json.RawMessage, updates map[string]coreSettingEntry, changed []string) ([]string, string) {
	var secOverride *bool
	var llmOverride *bool
	secChanged := false
	llmChanged := false

	if raw, ok := req["security_policy"]; ok {
		if err := json.Unmarshal(raw, &cur.SecurityPolicy); err != nil {
			return nil, "security_policy 配置格式错误"
		}
		if cur.SecurityPolicy.PasswordMinLength < 8 || cur.SecurityPolicy.PasswordMaxLength < cur.SecurityPolicy.PasswordMinLength {
			return nil, "密码最小长度须不少于 8 位且不超过最大长度"
		}
		var secProbe struct {
			AllowUserProviderOverride *bool `json:"allow_user_provider_override"`
		}
		_ = json.Unmarshal(raw, &secProbe)
		secOverride = secProbe.AllowUserProviderOverride
		secChanged = true
	}
	if raw, ok := req["llm_policy"]; ok {
		if err := json.Unmarshal(raw, &cur.LlmPolicy); err != nil {
			return nil, "llm_policy 配置格式错误"
		}
		var llmProbe struct {
			AllowUserOverride *bool `json:"allow_user_override"`
		}
		_ = json.Unmarshal(raw, &llmProbe)
		llmOverride = llmProbe.AllowUserOverride
		llmChanged = true
	}

	// 同步 security_policy.allow_user_provider_override 与 llm_policy.allow_user_override
	if llmOverride != nil {
		cur.SecurityPolicy.AllowUserProviderOverride = *llmOverride
	} else if secOverride != nil {
		cur.LlmPolicy.AllowUserOverride = *secOverride
		llmChanged = true
	}

	if secChanged {
		b, _ := json.Marshal(cur.SecurityPolicy)
		updates["security_policy"] = coreSettingEntry{Value: b, Description: "全局安全与密码策略"}
		changed = append(changed, "security_policy")
	}
	if llmChanged {
		b, _ := json.Marshal(cur.LlmPolicy)
		updates["llm_policy"] = coreSettingEntry{Value: b, Description: "大模型通道覆盖与路由策略"}
		changed = append(changed, "llm_policy")
	}
	return changed, ""
}

func coreHandleAdminSettingsUpdate(d *common.Deps, store coreSettingsStore, audit coreAuditStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req map[string]json.RawMessage
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		if store == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		cur, err := coreLoadMergedSettings(r.Context(), d, store)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		updates, changed, errMsg := coreApplySettingsPatch(&cur, req)
		if errMsg != "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, errMsg)
			return
		}
		changed, errMsg = coreApplyPolicyPatch(&cur, req, updates, changed)
		if errMsg != "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, errMsg)
			return
		}
		if len(updates) == 0 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请至少提供一项需要更新的系统配置")
			return
		}
		if err := store.SaveRawSettings(r.Context(), updates); err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		if _, hasRG := updates[common.SettingKeyReferenceGallery]; hasRG && (d == nil || d.DB == nil || d.DB.Pool == nil) {
			common.SaveReferenceGallerySettingsMem(cur.ReferenceGallery)
		}
		coreRecordAuditWithStore(r.Context(), audit, r, "settings.update", "system_settings", "global",
			"更新系统全局配置",
			map[string]any{"updated_keys": changed},
		)
		common.OK(w, cur)
	}
}
