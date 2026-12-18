package db

import (
	"context"
	"encoding/json"
	"fmt"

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
	rules := []struct {
		key, name, category, unit, desc string
		cost                            int64
	}{
		{"image", "智能图片生成与编辑", "visual", "次", "文生图、图生图与商业视觉海报生成", 10},
		{"ecommerce", "电商一键套图", "visual", "套", "一图生整套电商主图/详情/规格图", 30},
		{"video", "AI 视频生成", "visual", "条", "音画同步文生/首尾帧/参考视频生成", 50},
		{"director", "AI 影视导演分镜", "visual", "套", "结构化影视分镜策划与脚本生成", 20},
		{"orbit_360", "360° 环绕立体", "visual", "套", "商品/角色 360 度环绕视角成片", 40},
		{"digital_human", "全驱数字人生成", "avatar_audio", "条", "全驱数字人与口播视频合成渲染", 60},
		{"music", "AI 音乐创作", "avatar_audio", "首", "纯音乐与人声歌曲生成合成", 20},
		{"upscale", "高清画质增强", "visual", "次", "720P/1080P/4K 视频超分增强", 25},
		{"analysis", "视频拆解与动作提取", "clip_ops", "次", "视频内容拆解与动作姿态结构提取", 15},
		{"replica", "爆款动作复刻", "clip_ops", "条", "爆款镜头复刻、白模驱动与人物替换", 45},
		{"clip", "智能剪辑与口播成片", "clip_ops", "条", "口播动效渲染与自动剪辑成片导出", 20},
		{"drama", "短剧复刻工坊", "clip_ops", "套", "短剧拆解分析与角色分镜重建", 30},
	}
	for _, r := range rules {
		if _, err := d.Pool.Exec(ctx, `
			INSERT INTO points_pricing_rules(module_key, display_name, category, cost_points, unit_desc, enabled, description)
			VALUES($1, $2, $3, $4, $5, TRUE, $6)
			ON CONFLICT (module_key) DO NOTHING
		`, r.key, r.name, r.category, r.cost, r.unit, r.desc); err != nil {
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
			desc: "积分扣费总开关（默认关闭以免影响无感开箱体验）",
			val:  map[string]any{"enabled": false},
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
