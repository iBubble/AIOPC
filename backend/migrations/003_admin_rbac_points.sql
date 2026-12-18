-- 管理后台 RBAC 权限、积分账本流水、全局大模型通道与操作审计迁移脚本 (003_admin_rbac_points.sql)

-- 1. 系统与自定义角色表
CREATE TABLE IF NOT EXISTS roles (
    id VARCHAR(64) PRIMARY KEY,
    code VARCHAR(64) NOT NULL UNIQUE,
    name VARCHAR(120) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    is_system BOOLEAN NOT NULL DEFAULT FALSE,
    status VARCHAR(24) NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 2. 细粒度权限点字典表
CREATE TABLE IF NOT EXISTS permissions (
    code VARCHAR(80) PRIMARY KEY,
    module VARCHAR(48) NOT NULL,
    name VARCHAR(120) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    kind VARCHAR(24) NOT NULL DEFAULT 'action',
    sort_order INT NOT NULL DEFAULT 0
);

-- 3. 角色-权限关联表
CREATE TABLE IF NOT EXISTS role_permissions (
    role_id VARCHAR(64) NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    permission_code VARCHAR(80) NOT NULL REFERENCES permissions(code) ON DELETE CASCADE,
    PRIMARY KEY (role_id, permission_code)
);

-- 4. 用户-角色关联表
CREATE TABLE IF NOT EXISTS user_roles (
    user_id VARCHAR(64) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role_id VARCHAR(64) NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, role_id)
);

-- 5. 积分账本流水表（支持任务预扣与失败/取消幂等退还）
CREATE TABLE IF NOT EXISTS points_ledger (
    id VARCHAR(64) PRIMARY KEY,
    user_id VARCHAR(64) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    workspace_id VARCHAR(64) NOT NULL DEFAULT '',
    change_type VARCHAR(32) NOT NULL,
    delta BIGINT NOT NULL,
    balance_after BIGINT NOT NULL,
    ref_type VARCHAR(48) NOT NULL DEFAULT '',
    ref_id VARCHAR(64) NOT NULL DEFAULT '',
    reason TEXT NOT NULL DEFAULT '',
    operator_user_id VARCHAR(64) NOT NULL DEFAULT '',
    meta JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_points_ledger_user_created ON points_ledger(user_id, created_at DESC);
CREATE UNIQUE INDEX IF NOT EXISTS uidx_points_ledger_task_idem
    ON points_ledger(ref_type, ref_id, change_type)
    WHERE ref_id <> '' AND change_type IN ('task_charge', 'task_refund');

-- 6. 功能模块积分定价规则表
CREATE TABLE IF NOT EXISTS points_pricing_rules (
    module_key VARCHAR(64) PRIMARY KEY,
    display_name VARCHAR(120) NOT NULL,
    category VARCHAR(48) NOT NULL,
    cost_points BIGINT NOT NULL DEFAULT 10,
    unit_desc VARCHAR(64) NOT NULL DEFAULT '次',
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    description TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 7. 后台全局大模型与全驱数字人通道配置表
CREATE TABLE IF NOT EXISTS system_model_providers (
    id VARCHAR(64) PRIMARY KEY,
    card_type VARCHAR(48) NOT NULL,
    display_name VARCHAR(120) NOT NULL,
    provider_vendor VARCHAR(64) NOT NULL DEFAULT 'openai_compatible',
    base_url TEXT NOT NULL DEFAULT '',
    model_id VARCHAR(128) NOT NULL DEFAULT '',
    protocol VARCHAR(32) NOT NULL DEFAULT 'chat_completions',
    api_key_encrypted TEXT NOT NULL DEFAULT '',
    api_key_masked VARCHAR(64) NOT NULL DEFAULT '',
    is_default BOOLEAN NOT NULL DEFAULT FALSE,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    priority INT NOT NULL DEFAULT 100,
    extra_config JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_sys_model_providers_route
    ON system_model_providers(card_type, enabled, is_default DESC, priority ASC);

-- 8. 管理后台操作审计日志表
CREATE TABLE IF NOT EXISTS admin_audit_logs (
    id VARCHAR(64) PRIMARY KEY,
    operator_user_id VARCHAR(64) NOT NULL,
    operator_username VARCHAR(64) NOT NULL,
    action VARCHAR(80) NOT NULL,
    resource_type VARCHAR(48) NOT NULL,
    resource_id VARCHAR(64) NOT NULL DEFAULT '',
    summary TEXT NOT NULL DEFAULT '',
    detail JSONB NOT NULL DEFAULT '{}'::jsonb,
    client_ip VARCHAR(64) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_admin_audit_logs_created ON admin_audit_logs(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_admin_audit_logs_res ON admin_audit_logs(resource_type, created_at DESC);
