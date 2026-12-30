-- OPC工作站 Wave C (v1.9.3–v2.0.0) 智能剪辑多区间、版本修订、资产血缘与渠道高可用增量迁移脚本 (006_v2_clip_ranges_revisions.sql)
-- 设计原则：全幂等 (IF NOT EXISTS / ADD COLUMN IF NOT EXISTS)、零破坏存量列与数据、支持事务内重复执行

-- 1. 智能剪辑候选切片多区间与人脸追踪元数据扩展 (clip_candidates)
ALTER TABLE clip_candidates
    ADD COLUMN IF NOT EXISTS ranges_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN IF NOT EXISTS face_track_meta JSONB NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS review_notes TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS version_tag VARCHAR(32) NOT NULL DEFAULT 'v1';

-- 2. 智能剪辑工程扩展元数据与导出历史、审片版本差异摘要扩展 (clip_projects, clip_versions)
ALTER TABLE clip_projects
    ADD COLUMN IF NOT EXISTS project_meta JSONB NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS export_history JSONB NOT NULL DEFAULT '[]'::jsonb;

ALTER TABLE clip_versions
    ADD COLUMN IF NOT EXISTS diff_summary JSONB NOT NULL DEFAULT '{}'::jsonb;

-- 3. 分发复盘点击率、完播率、转化数与 AI 复盘诊断扩展 (publish_analytics)
ALTER TABLE publish_analytics
    ADD COLUMN IF NOT EXISTS ctr_rate DOUBLE PRECISION NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS completion_rate DOUBLE PRECISION NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS conversion_count INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS diagnosis_json JSONB NOT NULL DEFAULT '{}'::jsonb;

-- 4. 企业微信客服同步失败计数扩展与增量同步死信队列 (wechat_kf_channels, kf_sync_dead_letters)
ALTER TABLE wechat_kf_channels
    ADD COLUMN IF NOT EXISTS sync_error_count INTEGER NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS kf_sync_dead_letters (
    id VARCHAR(64) PRIMARY KEY,
    workspace_id VARCHAR(64) NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    channel_id VARCHAR(64) NOT NULL DEFAULT '',
    channel_type VARCHAR(32) NOT NULL DEFAULT 'wechat_kf',
    open_kfid VARCHAR(128) NOT NULL DEFAULT '',
    event_type VARCHAR(64) NOT NULL DEFAULT 'kf_sync_msg',
    external_msg_id TEXT NOT NULL DEFAULT '',
    payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    error_message TEXT NOT NULL DEFAULT '',
    retry_count INTEGER NOT NULL DEFAULT 0,
    max_retries INTEGER NOT NULL DEFAULT 5,
    status VARCHAR(24) NOT NULL DEFAULT 'pending', -- pending | retrying | resolved | exhausted
    next_retry_at TIMESTAMPTZ,
    last_retried_at TIMESTAMPTZ,
    resolved_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_kf_sync_dead_letters_ws_status
    ON kf_sync_dead_letters(workspace_id, status, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_kf_sync_dead_letters_retry
    ON kf_sync_dead_letters(status, next_retry_at ASC)
    WHERE status IN ('pending', 'retrying');

-- 5. 短视频矩阵社交账号 OAuth 续期调度与失败告警表 (social_token_refresh_jobs)
CREATE TABLE IF NOT EXISTS social_token_refresh_jobs (
    id VARCHAR(64) PRIMARY KEY,
    workspace_id VARCHAR(64) NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    account_id VARCHAR(64) NOT NULL REFERENCES social_accounts(id) ON DELETE CASCADE,
    platform VARCHAR(32) NOT NULL DEFAULT 'douyin',
    job_status VARCHAR(24) NOT NULL DEFAULT 'pending', -- pending | running | succeeded | failed | alert_triggered | skipped
    trigger_type VARCHAR(24) NOT NULL DEFAULT 'scheduled', -- scheduled | proactive | manual | retry
    scheduled_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    executed_at TIMESTAMPTZ,
    token_expires_at TIMESTAMPTZ,
    next_refresh_at TIMESTAMPTZ,
    attempt_count INTEGER NOT NULL DEFAULT 0,
    max_attempts INTEGER NOT NULL DEFAULT 3,
    error_code VARCHAR(64) NOT NULL DEFAULT '',
    error_message TEXT NOT NULL DEFAULT '',
    alert_sent BOOLEAN NOT NULL DEFAULT FALSE,
    alert_channel VARCHAR(32) NOT NULL DEFAULT '',
    alert_sent_at TIMESTAMPTZ,
    meta JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_social_token_refresh_jobs_ws_acct
    ON social_token_refresh_jobs(workspace_id, account_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_social_token_refresh_jobs_sched
    ON social_token_refresh_jobs(job_status, scheduled_at ASC);

-- 6. 导演包跨机快照修订历史表 (director_pack_revisions)
CREATE TABLE IF NOT EXISTS director_pack_revisions (
    id VARCHAR(64) PRIMARY KEY,
    pack_id VARCHAR(64) NOT NULL REFERENCES director_packs(id) ON DELETE CASCADE,
    workspace_id VARCHAR(64) NOT NULL DEFAULT '',
    revision_no INTEGER NOT NULL,
    schema_version VARCHAR(32) NOT NULL DEFAULT 'opc-director-pack-v2',
    checksum_sha256 VARCHAR(128) NOT NULL DEFAULT '',
    payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    changelog TEXT NOT NULL DEFAULT '',
    created_by VARCHAR(64) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (pack_id, revision_no)
);
CREATE INDEX IF NOT EXISTS idx_director_pack_revisions_ws_pack
    ON director_pack_revisions(workspace_id, pack_id, revision_no DESC);

-- 7. 多模态资产血缘关系边表与合规元数据扩展 (asset_lineage_edges, media_assets)
CREATE TABLE IF NOT EXISTS asset_lineage_edges (
    id VARCHAR(64) PRIMARY KEY,
    workspace_id VARCHAR(64) NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    parent_asset_id VARCHAR(64) NOT NULL,
    child_asset_id VARCHAR(64) NOT NULL,
    edge_type VARCHAR(64) NOT NULL DEFAULT 'derived_from',
    task_id VARCHAR(64) NOT NULL DEFAULT '',
    meta JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_asset_lineage_edges_ws_parent
    ON asset_lineage_edges(workspace_id, parent_asset_id);
CREATE INDEX IF NOT EXISTS idx_asset_lineage_edges_ws_child
    ON asset_lineage_edges(workspace_id, child_asset_id);
CREATE INDEX IF NOT EXISTS idx_asset_lineage_edges_ws_task
    ON asset_lineage_edges(workspace_id, task_id)
    WHERE task_id <> '';

ALTER TABLE media_assets
    ADD COLUMN IF NOT EXISTS compliance_meta JSONB NOT NULL DEFAULT '{}'::jsonb;

-- 8. 积分账本高频工作空间+时间+类型复合索引 (points_ledger)
CREATE INDEX IF NOT EXISTS idx_points_ledger_ws_created_type
    ON points_ledger(workspace_id, created_at DESC, change_type);
