package handlers_admin

import (
	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/go-chi/chi/v5"
)

// RegisterRoutes 注册企业级管理后台全部接口路由，统一应用登录态与 admin:access 门禁后挂载核心域与资源域路由。
func RegisterRoutes(r chi.Router, d *common.Deps) {
	var sm *security.SessionManager
	var rbac *security.RBACService
	if d != nil {
		sm = d.Sessions
		rbac = d.RBAC
	}
	r.Route("/admin", func(ar chi.Router) {
		ar.Use(security.AuthMiddleware(sm))
		ar.Use(security.RequirePermission(rbac, "admin:access"))
		registerCoreAdminRoutes(ar, d)
		registerResourceAdminRoutes(ar, d)
	})
}
