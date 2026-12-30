package db

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/ai-opc/opc-server/internal/points"
	"github.com/ai-opc/opc-server/internal/security"
)

func (d *Database) seedAdminRBACAndPolicies(ctx context.Context) error {
	if d == nil || d.Pool == nil {
		return nil
	}
	if err := d.seedRolesAndPermissions(ctx); err != nil {
		return fmt.Errorf("播种角色与权限失败: %w", err)
	}
	if err := d.backfillUserRoles(ctx); err != nil {
		return fmt.Errorf("存量用户补齐角色映射失败: %w", err)
	}
	if err := d.seedPointsPricingRules(ctx); err != nil {
		return fmt.Errorf("播种积分定价规则失败: %w", err)
	}
	if err := d.seedDefaultPolicies(ctx); err != nil {
		return fmt.Errorf("播种系统默认策略失败: %w", err)
	}
	return nil
}

func (d *Database) seedRolesAndPermissions(ctx context.Context) error {
	roles := []struct {
		id, code, name, desc string
	}{
		{"role_super_admin", "super_admin", "超级管理员", "拥有系统全部后台管理、配置与操作审计权限"},
		{"role_ops_admin", "ops_admin", "运营管理员", "负责用户管理、积分计费、卡密核销与系统运营配置"},
		{"role_asset_admin", "asset_admin", "资产管理员", "负责大模型通道、大师提示词库与公共素材资产维护"},
		{"role_creator", "creator", "创作者", "默认前台创作工作台用户角色"},
	}
	for _, r := range roles {
		if _, err := d.Pool.Exec(ctx, `
			INSERT INTO roles(id, code, name, description, is_system, status)
			VALUES($1, $2, $3, $4, TRUE, 'active')
			ON CONFLICT (code) DO NOTHING
		`, r.id, r.code, r.name, r.desc); err != nil {
			return err
		}
	}

	perms := security.BuiltinPermissions()
	for _, p := range perms {
		if _, err := d.Pool.Exec(ctx, `
			INSERT INTO permissions(code, module, name, description, kind, sort_order)
			VALUES($1, $2, $3, $4, $5, $6)
			ON CONFLICT (code) DO UPDATE SET
				module = EXCLUDED.module,
				name = EXCLUDED.name,
				description = EXCLUDED.description,
				kind = EXCLUDED.kind,
				sort_order = EXCLUDED.sort_order
		`, p.Code, p.Module, p.Name, p.Description, p.Kind, p.SortOrder); err != nil {
			return err
		}
	}

	// 清理已下线的前台菜单权限点（利用外键 ON DELETE CASCADE 自动清理角色残留授权）
	if _, err := d.Pool.Exec(ctx, `DELETE FROM permissions WHERE code = 'menu:showcase'`); err != nil {
		return err
	}

	// super_admin 始终确保具备全部内置权限点
	for _, p := range perms {
		if _, err := d.Pool.Exec(ctx, `
			INSERT INTO role_permissions(role_id, permission_code)
			SELECT r.id, $1 FROM roles r WHERE r.code='super_admin'
			ON CONFLICT DO NOTHING
		`, p.Code); err != nil {
			return err
		}
	}

	rolePermDefaults := map[string][]string{
		"ops_admin": {
			"admin:access", "admin:overview:view", "admin:audit:view",
			"admin:users:view", "admin:users:manage",
			"admin:points:view", "admin:points:manage", "admin:cards:manage",
			"admin:settings:view", "admin:settings:manage",
			"admin:system:view",
		},
		"asset_admin": {
			"admin:access", "admin:overview:view",
			"admin:models:view", "admin:models:manage",
			"admin:prompts:view", "admin:prompts:manage",
			"admin:assets:view", "admin:assets:manage",
		},
	}
	for roleCode, codes := range rolePermDefaults {
		var existingCnt int
		if err := d.Pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM role_permissions rp
			JOIN roles r ON r.id = rp.role_id
			WHERE r.code = $1
		`, roleCode).Scan(&existingCnt); err == nil && existingCnt > 0 {
			continue
		}
		for _, permCode := range codes {
			if _, err := d.Pool.Exec(ctx, `
				INSERT INTO role_permissions(role_id, permission_code)
				SELECT r.id, $2 FROM roles r WHERE r.code=$1
				ON CONFLICT DO NOTHING
			`, roleCode, permCode); err != nil {
				return err
			}
		}
	}

	// 一次性初始化默认前台菜单权限：仅当角色尚未配置任何 menu:% 权限且未播种过时执行，避免覆写管理员手工配置
	var frontMenuSeeded bool
	if err := d.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM system_settings WHERE key='rbac_front_menu_seeded_v1')`).Scan(&frontMenuSeeded); err != nil {
		return err
	}
	if !frontMenuSeeded {
		defaultFrontMenus := security.DefaultCreatorFrontMenuPermissions()
		for _, roleCode := range []string{"creator", "ops_admin", "asset_admin"} {
			var menuCnt int
			if err := d.Pool.QueryRow(ctx, `
				SELECT COUNT(*) FROM role_permissions rp
				JOIN roles r ON r.id = rp.role_id
				WHERE r.code = $1 AND rp.permission_code LIKE 'menu:%'
			`, roleCode).Scan(&menuCnt); err == nil && menuCnt > 0 {
				continue
			}
			for _, permCode := range defaultFrontMenus {
				if _, err := d.Pool.Exec(ctx, `
					INSERT INTO role_permissions(role_id, permission_code)
					SELECT r.id, $2 FROM roles r WHERE r.code=$1
					ON CONFLICT DO NOTHING
				`, roleCode, permCode); err != nil {
					return err
				}
			}
		}
		if _, err := d.Pool.Exec(ctx, `
			INSERT INTO system_settings(key, value, description)
			VALUES('rbac_front_menu_seeded_v1', '{"seeded":true}'::jsonb, '前台菜单默认权限一次性初始化标记')
			ON CONFLICT (key) DO NOTHING
		`); err != nil {
			return err
		}
	}
	return nil
}

func (d *Database) backfillUserRoles(ctx context.Context) error {
	if _, err := d.Pool.Exec(ctx, `
		INSERT INTO user_roles(user_id, role_id)
		SELECT u.id, r.id
		FROM users u
		JOIN roles r ON r.code = 'super_admin'
		WHERE LOWER(u.role) = 'admin'
		  AND NOT EXISTS (SELECT 1 FROM user_roles ur WHERE ur.user_id = u.id)
		ON CONFLICT DO NOTHING
	`); err != nil {
		return err
	}
	if _, err := d.Pool.Exec(ctx, `
		INSERT INTO user_roles(user_id, role_id)
		SELECT u.id, r.id
		FROM users u
		JOIN roles r ON r.code = 'creator'
		WHERE LOWER(u.role) <> 'admin'
		  AND NOT EXISTS (SELECT 1 FROM user_roles ur WHERE ur.user_id = u.id)
		ON CONFLICT DO NOTHING
	`); err != nil {
		return err
	}
	return nil
}

func (d *Database) seedPointsPricingRules(ctx context.Context) error {
	for _, r := range points.BuiltinPricingRules() {
		if _, err := d.Pool.Exec(ctx, `
			INSERT INTO points_pricing_rules(module_key, display_name, category, cost_points, unit_desc, enabled, description)
			VALUES($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (module_key) DO NOTHING
		`, r.ModuleKey, r.DisplayName, r.Category, r.CostPoints, r.UnitDesc, r.Enabled, r.Description); err != nil {
			return err
		}
	}
	return nil
}

func (d *Database) seedDefaultPolicies(ctx context.Context) error {
	defaults := []struct {
		key  string
		desc string
		val  any
	}{
		{
			key:  "points_billing",
			desc: "积分扣费总开关（默认开启，支持后台一键关闭切换限免）",
			val:  map[string]any{"enabled": true},
		},
		{
			key:  "llm_policy",
			desc: "大模型通道覆盖策略（是否允许前台用户私有覆盖全局默认模型）",
			val:  map[string]any{"allow_user_override": true},
		},
		{
			key:  "registration_policy",
			desc: "新用户注册开关与默认赠送积分/存储配额策略",
			val:  map[string]any{"allow_registration": true, "default_register_points": 1000, "default_storage_quota_gb": 100},
		},
		{
			key:  "nav_switches",
			desc: "前台侧边栏受控模块显隐开关（提示词库/API接入/系统中心默认收归后台）",
			val:  map[string]bool{"prompt-library": false, "api-config": false, "system-center": false},
		},
	}
	for _, item := range defaults {
		raw, err := json.Marshal(item.val)
		if err != nil {
			return err
		}
		if _, err := d.Pool.Exec(ctx, `
			INSERT INTO system_settings(key, value, description)
			VALUES($1, $2::jsonb, $3)
			ON CONFLICT (key) DO NOTHING
		`, item.key, string(raw), item.desc); err != nil {
			return err
		}
	}
	return nil
}
