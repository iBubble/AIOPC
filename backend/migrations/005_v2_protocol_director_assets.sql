-- OPC工作站 v2.0 协议升级、AI 导演校验与多维资产扩容增量迁移脚本 (005_v2_protocol_director_assets.sql)
-- 设计原则：全幂等 (IF NOT EXISTS / ADD COLUMN IF NOT EXISTS)、零破坏存量数据、默认安全回填

-- 1. 企业微信客服渠道增量同步游标扩展 (wechat_kf_channels)
ALTER TABLE wechat_kf_channels
    ADD COLUMN IF NOT EXISTS sync_cursor TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS last_sync_at TIMESTAMPTZ;

-- 2. 企业微信客服消息幂等去重扩展 (kf_messages)
-- 补齐 workspace_id 以便构建工作空间+外部消息 ID 唯一索引，且默认为空串不破坏存量写入
ALTER TABLE kf_messages
    ADD COLUMN IF NOT EXISTS workspace_id VARCHAR(64) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS external_msg_id TEXT NOT NULL DEFAULT '';

-- 为历史存量消息回填所属工作空间（幂等仅更新 workspace_id 为空的记录）
UPDATE kf_messages AS m
SET workspace_id = c.workspace_id
FROM kf_conversations AS c
WHERE m.conversation_id = c.id
  AND m.workspace_id = '';

CREATE UNIQUE INDEX IF NOT EXISTS uidx_kf_messages_ws_external_msg
    ON kf_messages(workspace_id, external_msg_id)
    WHERE workspace_id <> '' AND external_msg_id <> '';

CREATE INDEX IF NOT EXISTS idx_kf_messages_ws_conv
    ON kf_messages(workspace_id, conversation_id, created_at ASC);

-- 3. 短视频矩阵账号 OAuth 生命周期与授权状态扩展 (social_accounts)
ALTER TABLE social_accounts
    ADD COLUMN IF NOT EXISTS oauth_scope TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS token_expires_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS refresh_expires_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS auth_status TEXT NOT NULL DEFAULT 'connected';

-- 4. 新建短视频发布防重账本表 (social_publish_ledger)
CREATE TABLE IF NOT EXISTS social_publish_ledger (
    id VARCHAR(64) PRIMARY KEY,
    workspace_id VARCHAR(64) NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    platform VARCHAR(32) NOT NULL DEFAULT '',
    account_id VARCHAR(64) NOT NULL DEFAULT '',
    content_sha256 VARCHAR(128) NOT NULL DEFAULT '',
    publish_task_id VARCHAR(64) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS uidx_social_publish_ledger_idem
    ON social_publish_ledger(workspace_id, platform, account_id, content_sha256)
    WHERE content_sha256 <> '';

CREATE INDEX IF NOT EXISTS idx_social_publish_ledger_ws_created
    ON social_publish_ledger(workspace_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_social_publish_ledger_task
    ON social_publish_ledger(publish_task_id)
    WHERE publish_task_id <> '';

-- 5. 电商制图项目幂等键与槽位覆写配置扩展 (ecommerce_projects)
ALTER TABLE ecommerce_projects
    ADD COLUMN IF NOT EXISTS product_sha256 TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS client_request_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS slot_overrides JSONB NOT NULL DEFAULT '{}'::jsonb;

CREATE UNIQUE INDEX IF NOT EXISTS uidx_ecommerce_projects_ws_client_req
    ON ecommerce_projects(workspace_id, client_request_id)
    WHERE client_request_id <> '';

CREATE INDEX IF NOT EXISTS idx_ecommerce_projects_ws_product_sha
    ON ecommerce_projects(workspace_id, product_sha256)
    WHERE product_sha256 <> '';

-- 6. AI 影视导演分镜质量检查、来源台账与校验报告字段扩展 (director_scripts)
ALTER TABLE director_scripts
    ADD COLUMN IF NOT EXISTS quality_checks JSONB NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN IF NOT EXISTS source_ledger JSONB NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN IF NOT EXISTS validation_report JSONB NOT NULL DEFAULT '{}'::jsonb;

-- 7. 角色资源库来源、多视角变体与合规标签扩展 (character_catalog)
ALTER TABLE character_catalog
    ADD COLUMN IF NOT EXISTS source_type TEXT NOT NULL DEFAULT 'local',
    ADD COLUMN IF NOT EXISTS angle_variants JSONB NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN IF NOT EXISTS color_tag TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS group_tag TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS nsfw_flag BOOLEAN NOT NULL DEFAULT FALSE;

CREATE INDEX IF NOT EXISTS idx_character_catalog_v2_tags
    ON character_catalog(kind, source_type, group_tag, color_tag);
