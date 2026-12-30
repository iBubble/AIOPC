package handlers_core

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ai-opc/opc-server/internal/points"
	"github.com/ai-opc/opc-server/internal/security"
)

func TestBootstrapRBACMeAndProvidersPolicy(t *testing.T) {
	bootstrapCacheMu.Lock()
	bootstrapCacheVal = nil
	bootstrapCacheMu.Unlock()

	r, deps, sm := newTestRouter(t, "")
	deps.RBAC = security.NewRBACService(nil, nil)
	deps.Points = points.NewService(nil)

	// 1. /public/bootstrap 返回注册策略、模型覆写策略、计费总开关与默认折叠导航开关
	bReq := httptest.NewRequest(http.MethodGet, "/api/v1/public/bootstrap", nil)
	bRec := httptest.NewRecorder()
	r.ServeHTTP(bRec, bReq)
	if bRec.Code != http.StatusOK {
		t.Fatalf("/public/bootstrap 期望 200，实际 %d: %s", bRec.Code, bRec.Body.String())
	}
	var bootEnv struct {
		Code int `json:"code"`
		Data struct {
			AllowRegistration         bool            `json:"allow_registration"`
			RequireSMSVerify          bool            `json:"require_sms_verify"`
			AllowUserProviderOverride bool            `json:"allow_user_provider_override"`
			PointsBillingEnabled      bool            `json:"points_billing_enabled"`
			NavSwitches               map[string]bool `json:"nav_switches"`
			PointsPricing             map[string]struct {
				ModuleKey  string `json:"module_key"`
				CostPoints int64  `json:"cost_points"`
			} `json:"points_pricing"`
		} `json:"data"`
	}
	if err := json.Unmarshal(bRec.Body.Bytes(), &bootEnv); err != nil || bootEnv.Code != 0 {
		t.Fatalf("解析 bootstrap 失败: %s", bRec.Body.String())
	}
	if !bootEnv.Data.AllowRegistration || !bootEnv.Data.RequireSMSVerify || !bootEnv.Data.AllowUserProviderOverride || bootEnv.Data.PointsBillingEnabled {
		t.Fatalf("bootstrap 策略默认值不符合预期: %+v", bootEnv.Data)
	}
	if len(bootEnv.Data.PointsPricing) < 35 || bootEnv.Data.PointsPricing["image"].CostPoints != 5 {
		t.Fatalf("bootstrap points_pricing 异常: len=%d image=%+v", len(bootEnv.Data.PointsPricing), bootEnv.Data.PointsPricing["image"])
	}
	for _, slug := range []string{"prompt-library", "api-config", "system-center"} {
		val, exists := bootEnv.Data.NavSwitches[slug]
		if !exists || val {
			t.Fatalf("nav_switches[%s] 默认期望显式为 false，实际 exists=%v val=%v", slug, exists, val)
		}
	}

	// 2. /auth/me 为 admin 与 creator 返回结构化 roles / permissions / can_access_admin
	adminTok := issueTestToken(t, sm, "usr_adm", "ws_adm", "admin")
	creatorTok := issueTestToken(t, sm, "usr_crt", "ws_crt", "creator")

	admReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	admReq.Header.Set("Authorization", "Bearer "+adminTok)
	admRec := httptest.NewRecorder()
	r.ServeHTTP(admRec, admReq)
	if admRec.Code != http.StatusOK {
		t.Fatalf("admin GET /auth/me 期望 200，实际 %d", admRec.Code)
	}
	var meAdm struct {
		Data struct {
			Roles          []security.RoleInfo `json:"roles"`
			Permissions    []string            `json:"permissions"`
			CanAccessAdmin bool                `json:"can_access_admin"`
			Status         string              `json:"status"`
		} `json:"data"`
	}
	_ = json.Unmarshal(admRec.Body.Bytes(), &meAdm)
	if !meAdm.Data.CanAccessAdmin || len(meAdm.Data.Permissions) != 41 || len(meAdm.Data.Roles) == 0 || meAdm.Data.Roles[0].Code != "super_admin" {
		t.Fatalf("admin /auth/me RBAC 字段异常: %+v", meAdm.Data)
	}

	crtReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	crtReq.Header.Set("Authorization", "Bearer "+creatorTok)
	crtRec := httptest.NewRecorder()
	r.ServeHTTP(crtRec, crtReq)
	var meCrt struct {
		Data struct {
			Roles          []security.RoleInfo `json:"roles"`
			Permissions    []string            `json:"permissions"`
			CanAccessAdmin bool                `json:"can_access_admin"`
		} `json:"data"`
	}
	_ = json.Unmarshal(crtRec.Body.Bytes(), &meCrt)
	if meCrt.Data.CanAccessAdmin || len(meCrt.Data.Permissions) != 18 || len(meCrt.Data.Roles) == 0 || meCrt.Data.Roles[0].Code != "creator" {
		t.Fatalf("creator /auth/me RBAC 字段异常: %+v", meCrt.Data)
	}

	// 2.1 前台菜单纵深防御：creator 访问未授权的 /system/telemetry 返回 40301，访问默认授权的 /chat/presets 返回 200
	sysCrtReq := httptest.NewRequest(http.MethodGet, "/api/v1/system/telemetry", nil)
	sysCrtReq.Header.Set("Authorization", "Bearer "+creatorTok)
	sysCrtRec := httptest.NewRecorder()
	r.ServeHTTP(sysCrtRec, sysCrtReq)
	if sysCrtRec.Code != http.StatusForbidden || !strings.Contains(sysCrtRec.Body.String(), "40301") {
		t.Fatalf("creator 访问受限前台路由 /system/telemetry 期望 40301，实际 %d %s", sysCrtRec.Code, sysCrtRec.Body.String())
	}
	chatCrtReq := httptest.NewRequest(http.MethodGet, "/api/v1/chat/presets", nil)
	chatCrtReq.Header.Set("Authorization", "Bearer "+creatorTok)
	chatCrtRec := httptest.NewRecorder()
	r.ServeHTTP(chatCrtRec, chatCrtReq)
	if chatCrtRec.Code != http.StatusOK {
		t.Fatalf("creator 访问已授权前台路由 /chat/presets 期望 200，实际 %d %s", chatCrtRec.Code, chatCrtRec.Body.String())
	}

	// 3. GET /providers 返回 allow_user_override
	pReq := httptest.NewRequest(http.MethodGet, "/api/v1/providers", nil)
	pReq.Header.Set("Authorization", "Bearer "+creatorTok)
	pRec := httptest.NewRecorder()
	r.ServeHTTP(pRec, pReq)
	if pRec.Code != http.StatusOK || !strings.Contains(pRec.Body.String(), `"allow_user_override":true`) {
		t.Fatalf("GET /providers 未返回 allow_user_override: %d %s", pRec.Code, pRec.Body.String())
	}

	// 4. PUT /system/settings 由 RequirePermission 保护：creator 返回 40301，admin 放行至业务校验(503)
	sCrtReq := httptest.NewRequest(http.MethodPut, "/api/v1/system/settings", strings.NewReader(`{"brand_name":"x"}`))
	sCrtReq.Header.Set("Authorization", "Bearer "+creatorTok)
	sCrtRec := httptest.NewRecorder()
	r.ServeHTTP(sCrtRec, sCrtReq)
	if sCrtRec.Code != http.StatusForbidden || !strings.Contains(sCrtRec.Body.String(), "40301") {
		t.Fatalf("creator 调用 PUT /system/settings 期望 40301，实际 %d %s", sCrtRec.Code, sCrtRec.Body.String())
	}

	sAdmReq := httptest.NewRequest(http.MethodPut, "/api/v1/system/settings", strings.NewReader(`{"brand_name":"x"}`))
	sAdmReq.Header.Set("Authorization", "Bearer "+adminTok)
	sAdmRec := httptest.NewRecorder()
	r.ServeHTTP(sAdmRec, sAdmReq)
	if sAdmRec.Code != http.StatusServiceUnavailable {
		t.Fatalf("admin 通过 RBAC 校验后无库应到达 handler 返回 503，实际 %d %s", sAdmRec.Code, sAdmRec.Body.String())
	}
}
