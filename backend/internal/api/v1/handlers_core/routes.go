package handlers_core

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/points"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/ai-opc/opc-server/internal/sse"
	"github.com/go-chi/chi/v5"
)

// RegisterRoutes 注册核心包（认证/会员/空间/API接入/素材库/系统中心/AI助手/SSE/任务/上传）全部路由。
func RegisterRoutes(r chi.Router, d *common.Deps) {
	// 免鉴权引导与认证接口
	r.Get("/public/bootstrap", handlePublicBootstrap(d))
	r.Get("/auth/sms/captcha", handleGetRegisterSMSCaptcha(d))
	r.Post("/auth/sms/send", handleSendRegisterSMS(d))
	r.Post("/auth/register", handleRegister(d))
	r.Post("/auth/login", handleLogin(d))
	r.Post("/auth/password/reset", handleResetPasswordBySMS(d))
	r.Get("/member/wechat-bind/callback", handleWechatBindCallback(d))

	// 需鉴权路由组
	r.Group(func(pr chi.Router) {
		pr.Use(security.AuthMiddleware(d.Sessions))

		// 认证与会员中心 (模块 21)
		pr.Post("/auth/logout", handleLogout(d))
		pr.Get("/auth/me", handleMe(d))
		pr.Patch("/member/profile", handleMemberProfileUpdate(d))
		pr.Post("/member/password", handleMemberPasswordChange(d))
		pr.Get("/member/overview", handleMemberOverview(d))
		pr.Get("/member/points-ledger", handleMemberPointsLedger(d))
		pr.Get("/member/plans", handleMemberPlans(d))
		pr.Post("/member/redeem", handleMemberRedeem(d))
		pr.Get("/member/wechat-bind-qr", handleWechatBindQR(d))
		pr.Post("/member/wechat-bind", handleWechatBindConfirm(d))
		pr.Post("/member/wechat-unbind", handleWechatUnbind(d))
		pr.Post("/member/wechat-sync-nickname", handleWechatSyncNickname(d))
		pr.Post("/member/wechat-refresh", handleWechatRefresh(d))

		// 全局 SSE 推流与统一任务状态机
		pr.Get("/events/stream", func(w http.ResponseWriter, r *http.Request) {
			claims, _ := security.ClaimsFromContext(r.Context())
			d.SSE.ServeHTTP(w, r, sse.WorkspaceChannel(claims.WorkspaceID))
		})
		pr.Get("/tasks/{id}/stream", func(w http.ResponseWriter, r *http.Request) {
			claims, _ := security.ClaimsFromContext(r.Context())
			taskID := chi.URLParam(r, "id")
			ok, err := d.Queue.BelongsToWorkspace(r.Context(), claims.WorkspaceID, taskID)
			if err != nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, "校验任务归属失败")
				return
			}
			if !ok {
				common.Error(w, http.StatusForbidden, common.CodeForbidden, "无权订阅该任务的事件流或任务不存在")
				return
			}
			d.SSE.ServeHTTP(w, r, sse.TaskChannel(taskID))
		})
		pr.Get("/tasks", handleTasksList(d))
		pr.Get("/tasks/{id}", handleTaskDetail(d))
		pr.Delete("/tasks/{id}", handleTaskDelete(d))
		pr.Post("/tasks/{id}/cancel", handleTaskCancel(d))
		pr.Post("/tasks/{id}/retry", handleTaskRetry(d))
		pr.Post("/tasks/{id}/review", handleTaskReview(d))
		pr.Get("/tasks/{id}/reuse", handleTaskReuse(d))

		// 10MB 分片上传与小文件直传
		pr.Post("/uploads/init", handleUploadInit(d))
		pr.Put("/uploads/{upload_id}/chunks/{index}", handleUploadChunk(d))
		pr.Post("/uploads/{upload_id}/complete", handleUploadComplete(d))
		pr.Post("/uploads/direct", handleUploadDirect(d))

		// API 接入配置 (模块 14)
		pr.Get("/providers", handleProvidersList(d))
		pr.Group(func(ap chi.Router) {
			ap.Use(common.RequireAnyPermission(d, "menu:api-config", "admin:models:view", "admin:models:manage"))
			ap.Put("/providers/{card_type}", handleProviderUpsert(d))
			ap.Post("/providers/{card_type}/test", handleProviderTest(d))
			ap.Post("/providers/{card_type}/models", handleProviderModels(d))
			ap.Get("/providers/local-reference", handleLocalAPIReference(d))
		})

		// 统一素材库 (模块 13)
		pr.Get("/assets", handleAssetsList(d))
		pr.Get("/assets/stats", handleAssetsStats(d))
		pr.Get("/assets/{id}", handleAssetDetail(d))
		pr.Get("/assets/{id}/signed-url", handleAssetSignedURL(d))
		pr.Get("/assets/{id}/download", handleAssetDownload(d))
		pr.Head("/assets/{id}/download", handleAssetDownload(d))
		pr.Post("/assets/batch-zip", handleAssetsBatchZIP(d))
		pr.Post("/assets/batch-delete", handleAssetsBatchDelete(d))
		pr.Delete("/assets/{id}", handleAssetDelete(d))

		// 系统中心 (模块 20)
		pr.Group(func(sp chi.Router) {
			sp.Use(common.RequireAnyPermission(d, "menu:system-center", "admin:system:view"))
			sp.Get("/system/telemetry", handleTelemetry(d))
			sp.Get("/system/telemetry/stream", handleTelemetryStream(d))
			sp.Get("/system/workflows", handleSystemWorkflows(d))
			sp.Get("/system/plugins", handleSystemPlugins(d))
			sp.Get("/system/version", handleSystemVersion(d))
			sp.Get("/system/matrix", handleSystemMatrix(d))
		})
		pr.With(security.RequirePermission(d.RBAC, "admin:settings:manage")).Put("/system/settings", handleSystemSettingsUpdate(d))

		// 统一素材库血缘查询 (v2.0.0)
		pr.Get("/assets/{id}/lineage", handleAssetLineage(d))

		// AI 智能助手 (模块 01)
		pr.Group(func(cp chi.Router) {
			cp.Use(common.RequireAnyPermission(d, "menu:ai-assistant"))
			cp.Get("/chat/presets", handleChatPresets(d))
			cp.Get("/chat/sessions", handleChatSessionsList(d))
			cp.Post("/chat/sessions", handleChatSessionCreate(d))
			cp.Delete("/chat/sessions/{id}", handleChatSessionDelete(d))
			cp.Get("/chat/sessions/{id}/messages", handleChatMessagesList(d))
			cp.Get("/chat/sessions/{id}/export", handleChatSessionExport(d))
			cp.Post("/chat/sessions/{id}/completions", handleChatCompletions(d))
			cp.Post("/chat/messages/{id}/retry", handleChatMessageRetry(d))
		})
	})
}

var (
	bootstrapCacheMu  sync.RWMutex
	bootstrapCacheAt  time.Time
	bootstrapCacheVal map[string]any
)

func handlePublicBootstrap(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		brand := map[string]string{
			"brand_name":     d.Config.BrandName,
			"brand_subtitle": d.Config.BrandSubtitle,
			"copyright_text": d.Config.CopyrightText,
		}
		navSwitches := map[string]bool{
			"prompt-library": false,
			"api-config":     false,
			"system-center":  false,
		}
		allowRegistration := true
		allowUserProviderOverride := common.AllowUserProviderOverride(r.Context(), d)
		pointsBillingEnabled := false
		if d.Points != nil {
			pointsBillingEnabled = d.Points.IsBillingEnabled(r.Context())
		}
		if d.DB != nil && d.DB.Pool != nil {
			var raw []byte
			if err := d.DB.Pool.QueryRow(r.Context(), `SELECT value FROM system_settings WHERE key='branding'`).Scan(&raw); err == nil {
				_ = json.Unmarshal(raw, &brand)
			}
			if ct := strings.ToUpper(brand["copyright_text"]); ct == "" || strings.Contains(ct, "SRVOR") || strings.Contains(ct, "POWERED BY") {
				brand["copyright_text"] = "© 2026 OPC工作站 · 全模态 AI 创作平台"
			}
			var navRaw []byte
			if err := d.DB.Pool.QueryRow(r.Context(), `SELECT value FROM system_settings WHERE key='nav_switches'`).Scan(&navRaw); err == nil {
				_ = json.Unmarshal(navRaw, &navSwitches)
			}
			var regRaw []byte
			if err := d.DB.Pool.QueryRow(r.Context(), `SELECT value FROM system_settings WHERE key='registration_policy'`).Scan(&regRaw); err == nil {
				regPolicy := struct {
					AllowRegistration bool `json:"allow_registration"`
				}{AllowRegistration: true}
				if json.Unmarshal(regRaw, &regPolicy) == nil {
					allowRegistration = regPolicy.AllowRegistration
				}
			}
			if d.Points == nil {
				var pbRaw []byte
				if err := d.DB.Pool.QueryRow(r.Context(), `SELECT value FROM system_settings WHERE key='points_billing'`).Scan(&pbRaw); err == nil {
					var pb struct {
						Enabled bool `json:"enabled"`
					}
					if json.Unmarshal(pbRaw, &pb) == nil {
						pointsBillingEnabled = pb.Enabled
					}
				}
			}
		}

		computeStatus := cachedBootstrapComputeStatus(r.Context(), d)
		pricingMap := make(map[string]points.PricingRule, 40)
		var rules []points.PricingRule
		if d.Points != nil {
			rules, _ = d.Points.ListPricingRules(r.Context())
		}
		if len(rules) == 0 {
			rules = points.BuiltinPricingRules()
		}
		for _, rule := range rules {
			pricingMap[rule.ModuleKey] = rule
		}
		common.OK(w, map[string]any{
			"brand_name":                   brand["brand_name"],
			"brand_subtitle":               brand["brand_subtitle"],
			"copyright_text":               brand["copyright_text"],
			"version":                      d.Config.AppVersion,
			"app_version":                  d.Config.AppVersion,
			"capabilities_version":         "v2.0.0",
			"local_first":                  true,
			"npu_slots":                    "NPU 2-7",
			"nav_switches":                 navSwitches,
			"allow_registration":           allowRegistration,
			"require_sms_verify":           true,
			"allow_user_provider_override": allowUserProviderOverride,
			"points_billing_enabled":       pointsBillingEnabled,
			"points_pricing":               pricingMap,
			"compute_status":               computeStatus,
		})
	}
}

func cachedBootstrapComputeStatus(ctx context.Context, d *common.Deps) map[string]any {
	bootstrapCacheMu.RLock()
	if bootstrapCacheVal != nil && time.Since(bootstrapCacheAt) < 5*time.Second {
		cp := bootstrapCacheVal
		bootstrapCacheMu.RUnlock()
		return cp
	}
	bootstrapCacheMu.RUnlock()

	probeCtx, cancel := context.WithTimeout(ctx, 1200*time.Millisecond)
	defer cancel()
	snap := probeSRVORNodes(probeCtx, d.Config.SRVOR)
	onlineModels, _ := snap["online_count"].(int)
	totalModels, _ := snap["total_count"].(int)
	gatewayOK := false
	if services, ok := snap["services"].(map[string]any); ok {
		if gw, ok := services["gateway"].(map[string]any); ok {
			gatewayOK, _ = gw["online"].(bool)
		}
	}
	label := fmt.Sprintf("本地开发环境 · 在线模型 %d/%d", onlineModels, totalModels)
	if onlineModels > 0 {
		label = fmt.Sprintf("本地算力在线 (%d/%d 模型就绪)", onlineModels, totalModels)
	}
	val := map[string]any{
		"online":        onlineModels > 0,
		"label":         label,
		"npu_count":     6,
		"active_models": onlineModels,
		"total_models":  totalModels,
		"gateway_ok":    gatewayOK,
	}
	bootstrapCacheMu.Lock()
	bootstrapCacheVal = val
	bootstrapCacheAt = time.Now()
	bootstrapCacheMu.Unlock()
	return val
}
