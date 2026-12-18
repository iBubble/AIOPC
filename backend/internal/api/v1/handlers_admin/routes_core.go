package handlers_admin

import (
	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/go-chi/chi/v5"
)

type coreAdminBackend struct {
	audit    coreAuditStore
	overview coreOverviewStore
	users    coreUserStore
	roles    coreRoleStore
	points   corePointsStore
	settings coreSettingsStore
}

// registerCoreAdminRoutes 注册总览审计、用户、角色权限、积分卡密与系统设置后台路由。
func registerCoreAdminRoutes(r chi.Router, d *common.Deps) {
	coreRegisterRoutesWithBackend(r, d, coreAdminBackend{
		audit:    coreNewAuditStore(d),
		overview: coreNewOverviewStore(d),
		users:    coreNewUserStore(d),
		roles:    coreNewRoleStore(d),
		points:   coreNewPointsStore(d),
		settings: coreNewSettingsStore(d),
	})
}

func coreRegisterRoutesWithBackend(r chi.Router, d *common.Deps, b coreAdminBackend) {
	var rbac *security.RBACService
	if d != nil {
		rbac = d.RBAC
	}

	// 总览与操作审计
	r.With(security.RequirePermission(rbac, "admin:overview:view")).Get("/overview", coreHandleAdminOverview(d, b.overview))
	r.With(security.RequirePermission(rbac, "admin:audit:view")).Get("/audit-logs", coreHandleAdminAuditLogs(b.audit))

	// 用户管理
	r.With(security.RequirePermission(rbac, "admin:users:view")).Get("/users", coreHandleAdminUsersList(b.users))
	r.With(security.RequirePermission(rbac, "admin:users:manage")).Post("/users", coreHandleAdminUserCreate(d, b.users, b.audit))
	r.With(security.RequirePermission(rbac, "admin:users:manage")).Patch("/users/{id}", coreHandleAdminUserUpdate(d, b.users, b.audit))
	r.With(security.RequirePermission(rbac, "admin:users:manage")).Post("/users/{id}/reset-password", coreHandleAdminUserResetPassword(d, b.users, b.audit))
	r.With(security.RequirePermission(rbac, "admin:users:manage")).Post("/users/{id}/kick", coreHandleAdminUserKick(d, b.users, b.audit))

	// 角色与权限管理
	r.With(security.RequirePermission(rbac, "admin:roles:view")).Get("/permissions", coreHandleAdminPermissionsList(b.roles))
	r.With(security.RequirePermission(rbac, "admin:roles:view")).Get("/roles", coreHandleAdminRolesList(b.roles))
	r.With(security.RequirePermission(rbac, "admin:roles:manage")).Post("/roles", coreHandleAdminRoleCreate(d, b.roles, b.audit))
	r.With(security.RequirePermission(rbac, "admin:roles:manage")).Put("/roles/{id}", coreHandleAdminRoleUpdate(d, b.roles, b.audit))
	r.With(security.RequirePermission(rbac, "admin:roles:manage")).Delete("/roles/{id}", coreHandleAdminRoleDelete(d, b.roles, b.audit))

	// 积分账户、流水、定价与卡密
	r.With(security.RequirePermission(rbac, "admin:points:view")).Get("/points/users", coreHandleAdminPointsUsers(b.points))
	r.With(security.RequirePermission(rbac, "admin:points:manage")).Post("/points/adjust", coreHandleAdminPointsAdjust(b.points, b.audit))
	r.With(security.RequirePermission(rbac, "admin:points:view")).Get("/points/ledger", coreHandleAdminPointsLedger(b.points))
	r.With(security.RequirePermission(rbac, "admin:points:view")).Get("/points/pricing", coreHandleAdminPointsPricingGet(b.points))
	r.With(security.RequirePermission(rbac, "admin:points:manage")).Put("/points/pricing", coreHandleAdminPointsPricingUpdate(b.points, b.audit))
	r.With(security.RequirePermission(rbac, "admin:points:view")).Get("/cards", coreHandleAdminCardsList(b.points))
	r.With(security.RequirePermission(rbac, "admin:cards:manage")).Post("/cards/batch", coreHandleAdminCardsBatch(b.points, b.audit))
	r.With(security.RequirePermission(rbac, "admin:cards:manage")).Post("/cards/{id}/revoke", coreHandleAdminCardRevoke(b.points, b.audit))

	// 系统设置
	r.With(security.RequirePermission(rbac, "admin:settings:view")).Get("/settings", coreHandleAdminSettingsGet(d, b.settings))
	r.With(security.RequirePermission(rbac, "admin:settings:manage")).Put("/settings", coreHandleAdminSettingsUpdate(d, b.settings, b.audit))
}
