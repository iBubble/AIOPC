package security

import (
	"net/http"
	"strings"
)

// RoleInfo 描述返回给前端及鉴权上下文的精简角色元数据。
type RoleInfo struct {
	ID   string `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

// PermissionDef 描述系统内置细粒度后台权限点定义。
type PermissionDef struct {
	Code        string `json:"code"`
	Module      string `json:"module"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Kind        string `json:"kind"`
	SortOrder   int    `json:"sort_order"`
}

var builtinPermissions = []PermissionDef{
	{Code: "admin:access", Module: "overview", Name: "进入管理后台", Description: "允许访问企业级管理后台入口", Kind: "menu", SortOrder: 10},
	{Code: "admin:overview:view", Module: "overview", Name: "查看后台总览", Description: "查看平台核心运营指标与趋势报表", Kind: "menu", SortOrder: 20},
	{Code: "admin:audit:view", Module: "overview", Name: "查看操作审计", Description: "查看管理后台管理员操作审计日志", Kind: "action", SortOrder: 30},
	{Code: "admin:users:view", Module: "users", Name: "查看用户列表", Description: "查看全平台注册用户、空间与积分概况", Kind: "menu", SortOrder: 40},
	{Code: "admin:users:manage", Module: "users", Name: "管理用户与角色", Description: "启用/禁用用户、分配角色及调整空间配额", Kind: "action", SortOrder: 50},
	{Code: "admin:roles:view", Module: "roles", Name: "查看角色权限", Description: "查看内置与自定义角色及权限树", Kind: "menu", SortOrder: 60},
	{Code: "admin:roles:manage", Module: "roles", Name: "管理角色权限", Description: "创建/编辑角色并分配细粒度权限点", Kind: "action", SortOrder: 70},
	{Code: "admin:points:view", Module: "points", Name: "查看积分账本", Description: "查看全站积分流水与模块计费规则", Kind: "menu", SortOrder: 80},
	{Code: "admin:points:manage", Module: "points", Name: "管理积分与调账", Description: "配置积分开关、模块定价及人工增减积分", Kind: "action", SortOrder: 90},
	{Code: "admin:cards:manage", Module: "points", Name: "管理会员卡密", Description: "批量生成、导出与作废会员积分卡密", Kind: "action", SortOrder: 100},
	{Code: "admin:settings:view", Module: "settings", Name: "查看系统设置", Description: "查看品牌白标、注册策略、导航开关与安全设置", Kind: "menu", SortOrder: 110},
	{Code: "admin:settings:manage", Module: "settings", Name: "修改系统设置", Description: "保存品牌白标、注册策略、限流及导航显示开关", Kind: "action", SortOrder: 120},
	{Code: "admin:models:view", Module: "models", Name: "查看大模型通道", Description: "查看全局大模型通道、全驱渠道与本地节点配置", Kind: "menu", SortOrder: 130},
	{Code: "admin:models:manage", Module: "models", Name: "管理大模型通道", Description: "配置全局默认外部模型通道与用户覆写策略", Kind: "action", SortOrder: 140},
	{Code: "admin:prompts:view", Module: "prompts", Name: "查看提示词库", Description: "查看大师提示词模板、导演脚本与示范包", Kind: "menu", SortOrder: 150},
	{Code: "admin:prompts:manage", Module: "prompts", Name: "管理提示词库", Description: "新增、编辑或删除大师提示词与导演脚本模板", Kind: "action", SortOrder: 160},
	{Code: "admin:assets:view", Module: "assets", Name: "查看公共素材库", Description: "查看角色库、动作模板、共享音色与口播模板", Kind: "menu", SortOrder: 170},
	{Code: "admin:assets:manage", Module: "assets", Name: "管理公共素材库", Description: "维护公共素材资产、主播形象、动作及口播模板", Kind: "action", SortOrder: 180},
	{Code: "admin:system:view", Module: "system", Name: "查看系统中心", Description: "查看算力遥测、NPU 状态、工作流与插件目录", Kind: "menu", SortOrder: 190},
	{Code: "admin:system:manage", Module: "system", Name: "管理系统中心", Description: "执行系统中心维护、缓存清理与高级诊断操作", Kind: "action", SortOrder: 200},
}

// BuiltinPermissions 返回全量 41 个系统内置权限点定义副本（含 20 项后台权限与 21 项前台菜单权限）。
func BuiltinPermissions() []PermissionDef {
	out := make([]PermissionDef, 0, len(builtinPermissions)+len(builtinFrontMenuPermissions))
	out = append(out, builtinPermissions...)
	out = append(out, builtinFrontMenuPermissions...)
	return out
}

// BuiltinPermissionCodes 返回全量 41 个系统内置权限码列表。
func BuiltinPermissionCodes() []string {
	total := len(builtinPermissions) + len(builtinFrontMenuPermissions)
	out := make([]string, 0, total)
	for _, p := range builtinPermissions {
		out = append(out, p.Code)
	}
	for _, p := range builtinFrontMenuPermissions {
		out = append(out, p.Code)
	}
	return out
}

// HasAdminAccess 判断权限集合是否具备进入管理后台的能力。
func HasAdminAccess(perms []string) bool {
	for _, p := range perms {
		if p == "admin:access" || strings.HasPrefix(p, "admin:") {
			return true
		}
	}
	return false
}

// RequirePermission 基于细粒度 RBAC 校验登录用户是否同时具备全部指定权限码。
func RequirePermission(rbac *RBACService, permCodes ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, ok := ClaimsFromContext(r.Context())
			if !ok {
				writeAuthError(w, http.StatusUnauthorized, 40101, "未认证请求，请先登录")
				return
			}
			if rbac == nil {
				if !strings.EqualFold(strings.TrimSpace(claims.Role), "admin") {
					writeAuthError(w, http.StatusForbidden, 40301, "权限不足，该操作仅限管理员执行")
					return
				}
				next.ServeHTTP(w, r)
				return
			}
			_, perms, err := rbac.GetUserRolesAndPermissions(r.Context(), claims.UserID, claims.Role)
			if err != nil {
				writeAuthError(w, http.StatusInternalServerError, 50001, "校验用户权限失败")
				return
			}
			if len(permCodes) == 0 {
				if !HasAdminAccess(perms) {
					writeAuthError(w, http.StatusForbidden, 40301, "权限不足，无权访问管理后台")
					return
				}
				next.ServeHTTP(w, r)
				return
			}
			permSet := make(map[string]struct{}, len(perms))
			for _, p := range perms {
				permSet[p] = struct{}{}
			}
			for _, need := range permCodes {
				if _, has := permSet[need]; !has {
					writeAuthError(w, http.StatusForbidden, 40301, "权限不足，缺少所需操作权限: "+need)
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}
