-- AI-OPC 创业谷 Web 平台 PostgreSQL 16 全量初始化迁移脚本 (001_init.sql)
-- 涵盖全部 21 个一级功能模块及创作者空间共 33+ 张核心业务表

CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- 迁移版本记录表
CREATE TABLE IF NOT EXISTS schema_migrations (
    version VARCHAR(64) PRIMARY KEY,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 1. 用户账号表 (模块 21: 会员中心 / 创作者空间)
CREATE TABLE IF NOT EXISTS users (
    id VARCHAR(64) PRIMARY KEY,
    username VARCHAR(64) NOT NULL UNIQUE,
    nickname VARCHAR(80) NOT NULL DEFAULT '',
    email VARCHAR(128) NOT NULL DEFAULT '',
    phone VARCHAR(32) NOT NULL DEFAULT '',
    avatar_url TEXT NOT NULL DEFAULT '',
    password_hash TEXT NOT NULL,
    role VARCHAR(24) NOT NULL DEFAULT 'creator', -- admin | creator
    status VARCHAR(24) NOT NULL DEFAULT 'active', -- active | disabled
    wechat_openid VARCHAR(128) NOT NULL DEFAULT '',
    wechat_unionid VARCHAR(128) NOT NULL DEFAULT '',
    wechat_nickname VARCHAR(80) NOT NULL DEFAULT '',
    session_version INTEGER NOT NULL DEFAULT 1,
    last_login_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 2. 创作者工作空间表 (多租户数据强隔离锚点)
CREATE TABLE IF NOT EXISTS workspaces (
    id VARCHAR(64) PRIMARY KEY,
    owner_user_id VARCHAR(64) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name VARCHAR(120) NOT NULL,
    storage_quota_bytes BIGINT NOT NULL DEFAULT 107374182400, -- 默认 100GB
    storage_used_bytes BIGINT NOT NULL DEFAULT 0,
    settings JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_workspaces_owner ON workspaces(owner_user_id);

-- 3. 登录会话审计表 (支持改密踢出全端历史会话)
CREATE TABLE IF NOT EXISTS sessions (
    id VARCHAR(64) PRIMARY KEY,
    user_id VARCHAR(64) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    workspace_id VARCHAR(64) NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    token_jti VARCHAR(64) NOT NULL UNIQUE,
    session_version INTEGER NOT NULL DEFAULT 1,
    client_ip VARCHAR(64) NOT NULL DEFAULT '',
    user_agent TEXT NOT NULL DEFAULT '',
    revoked BOOLEAN NOT NULL DEFAULT FALSE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_sessions_user ON sessions(user_id, revoked);

-- 4. 会员权益与积分账户表
CREATE TABLE IF NOT EXISTS memberships (
    id VARCHAR(64) PRIMARY KEY,
    user_id VARCHAR(64) NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    tier VARCHAR(32) NOT NULL DEFAULT 'free', -- free | pro | studio | enterprise
    points_balance BIGINT NOT NULL DEFAULT 1000,
    points_total_used BIGINT NOT NULL DEFAULT 0,
    valid_until TIMESTAMPTZ,
    benefits JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 5. 会员卡密与核销记录表
CREATE TABLE IF NOT EXISTS activation_codes (
    id VARCHAR(64) PRIMARY KEY,
    code VARCHAR(64) NOT NULL UNIQUE,
    tier VARCHAR(32) NOT NULL DEFAULT 'pro',
    duration_days INTEGER NOT NULL DEFAULT 30,
    bonus_points BIGINT NOT NULL DEFAULT 0,
    status VARCHAR(24) NOT NULL DEFAULT 'unused', -- unused | redeemed | revoked
    redeemed_by VARCHAR(64) REFERENCES users(id) ON DELETE SET NULL,
    redeemed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 6. 外部大模型与 API 接入配置表 (模块 14: AES-256-GCM 密文持久化)
CREATE TABLE IF NOT EXISTS provider_configs (
    id VARCHAR(64) PRIMARY KEY,
    workspace_id VARCHAR(64) NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    card_type VARCHAR(48) NOT NULL, -- super_agent | image_std | image_26 | image_async | video_api | director_m4 | volc_tts_v3 | kf_llm
    display_name VARCHAR(120) NOT NULL DEFAULT '',
    base_url TEXT NOT NULL DEFAULT '',
    model_id VARCHAR(128) NOT NULL DEFAULT '',
    protocol VARCHAR(32) NOT NULL DEFAULT 'chat_completions', -- chat_completions | responses | openai_image | async_task
    api_key_encrypted TEXT NOT NULL DEFAULT '',
    api_key_masked VARCHAR(64) NOT NULL DEFAULT '',
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    extra_config JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, card_type)
);

-- 7. 全驱数字人云端渠道配置表 (模块 08: 主站 a.apivip.vip / 中转站 api.cnsora2.com)
CREATE TABLE IF NOT EXISTS avatar_channel_configs (
    id VARCHAR(64) PRIMARY KEY,
    workspace_id VARCHAR(64) NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    channel_type VARCHAR(32) NOT NULL, -- main | relay
    base_url TEXT NOT NULL,
    api_key_encrypted TEXT NOT NULL DEFAULT '',
    api_key_masked VARCHAR(64) NOT NULL DEFAULT '',
    is_default BOOLEAN NOT NULL DEFAULT FALSE,
    extra_config JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, channel_type)
);

-- 8. 统一媒体资产表 (模块 13: 素材库 / 跨模块 @ 引用 / HMAC 临时直链)
CREATE TABLE IF NOT EXISTS media_assets (
    id VARCHAR(64) PRIMARY KEY,
    workspace_id VARCHAR(64) NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id VARCHAR(64) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    asset_type VARCHAR(24) NOT NULL, -- video | image | audio | subtitle | archive
    source_tag VARCHAR(48) NOT NULL DEFAULT 'upload', -- upload | gen_image | gen_video | digital_human | upscale_hd | clip_output | ecommerce | music | voice
    filename VARCHAR(255) NOT NULL,
    mime_type VARCHAR(128) NOT NULL DEFAULT 'application/octet-stream',
    file_size BIGINT NOT NULL DEFAULT 0,
    storage_path TEXT NOT NULL,
    thumbnail_path TEXT NOT NULL DEFAULT '',
    width INTEGER NOT NULL DEFAULT 0,
    height INTEGER NOT NULL DEFAULT 0,
    duration_sec DOUBLE PRECISION NOT NULL DEFAULT 0,
    fps DOUBLE PRECISION NOT NULL DEFAULT 0,
    project_id VARCHAR(64) NOT NULL DEFAULT '',
    category_slot VARCHAR(64) NOT NULL DEFAULT '',
    checksum_sha256 VARCHAR(128) NOT NULL DEFAULT '',
    meta JSONB NOT NULL DEFAULT '{}'::jsonb,
    deleted_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_media_assets_ws_type ON media_assets(workspace_id, asset_type, source_tag) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_media_assets_project ON media_assets(workspace_id, project_id) WHERE project_id <> '';

-- 9. 电商制图项目表 (模块 03: 一图生整套 11/15/25 张)
CREATE TABLE IF NOT EXISTS ecommerce_projects (
    id VARCHAR(64) PRIMARY KEY,
    workspace_id VARCHAR(64) NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id VARCHAR(64) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    master_asset_id VARCHAR(64) REFERENCES media_assets(id) ON DELETE SET NULL,
    product_name VARCHAR(200) NOT NULL,
    platform_template VARCHAR(48) NOT NULL DEFAULT 'universal', -- universal | taobao | tmall | jd | pdd | douyin | kuaishou | channels
    delivery_tier VARCHAR(32) NOT NULL DEFAULT 'v2_standard', -- v3_lite(11) | v2_standard(15) | v1_flagship(25)
    core_selling_points TEXT NOT NULL DEFAULT '',
    target_audience TEXT NOT NULL DEFAULT '',
    style_notes TEXT NOT NULL DEFAULT '',
    copy_intro TEXT NOT NULL DEFAULT '',
    copy_detail TEXT NOT NULL DEFAULT '',
    copy_specs TEXT NOT NULL DEFAULT '',
    status VARCHAR(32) NOT NULL DEFAULT 'queued',
    slots JSONB NOT NULL DEFAULT '[]'::jsonb, -- 四分类子图清单及单张任务状态
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_ecom_ws ON ecommerce_projects(workspace_id, created_at DESC);

-- 10. 角色资源库表 (模块 12: 姿态库 / 服饰库 / 人像库)
CREATE TABLE IF NOT EXISTS character_catalog (
    id VARCHAR(64) PRIMARY KEY,
    workspace_id VARCHAR(64), -- NULL 表示全局公共种子资产
    kind VARCHAR(24) NOT NULL, -- pose | outfit | portrait
    code VARCHAR(48) NOT NULL DEFAULT '',
    name VARCHAR(120) NOT NULL,
    category VARCHAR(64) NOT NULL DEFAULT '',
    view_angle VARCHAR(32) NOT NULL DEFAULT '', -- 姿态: 正面/斜侧/侧面/俯视/仰视
    color_tone VARCHAR(32) NOT NULL DEFAULT '', -- 服饰: 色系
    region VARCHAR(48) NOT NULL DEFAULT '', -- 人像: 分区
    hairstyle VARCHAR(48) NOT NULL DEFAULT '', -- 人像: 发型
    gender VARCHAR(24) NOT NULL DEFAULT '',
    image_path TEXT NOT NULL DEFAULT '',
    svg_path TEXT NOT NULL DEFAULT '',
    prompt_zh TEXT NOT NULL DEFAULT '',
    prompt_en TEXT NOT NULL DEFAULT '',
    tags JSONB NOT NULL DEFAULT '[]'::jsonb,
    meta JSONB NOT NULL DEFAULT '{}'::jsonb,
    is_public BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_char_catalog_kind ON character_catalog(kind, is_public);

-- 11. 全驱数字人自定义角色表 (模块 08: AVATAR STUDIO 公共与我的角色)
CREATE TABLE IF NOT EXISTS avatar_custom_roles (
    id VARCHAR(64) PRIMARY KEY,
    workspace_id VARCHAR(64), -- NULL 表示平台内置公共主播形象
    name VARCHAR(120) NOT NULL,
    scene_desc TEXT NOT NULL DEFAULT '',
    asset_id VARCHAR(64) REFERENCES media_assets(id) ON DELETE SET NULL,
    image_path TEXT NOT NULL DEFAULT '',
    public_image_url TEXT NOT NULL DEFAULT '',
    is_public BOOLEAN NOT NULL DEFAULT FALSE,
    meta JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 12. 共享音色素材库表 (模块 08 & 10: 数字人与语音实验室实时同步)
CREATE TABLE IF NOT EXISTS voice_profiles (
    id VARCHAR(64) PRIMARY KEY,
    workspace_id VARCHAR(64), -- NULL 表示系统预置共享音色
    name VARCHAR(120) NOT NULL,
    source VARCHAR(32) NOT NULL DEFAULT 'xtts_local', -- system | srvor_voiceclone | xtts_local | volc_v3 | cloud_clone
    dialect VARCHAR(32) NOT NULL DEFAULT 'standard', -- 19 种方言枚举
    language VARCHAR(16) NOT NULL DEFAULT 'zh',
    remote_voice_id VARCHAR(128) NOT NULL DEFAULT '', -- SRVOR VoiceClone voice_id / 火山 Speaker ID / 云端克隆 ID
    sample_asset_id VARCHAR(64) REFERENCES media_assets(id) ON DELETE SET NULL,
    sample_path TEXT NOT NULL DEFAULT '',
    duration_sec DOUBLE PRECISION NOT NULL DEFAULT 0,
    authorized_confirmed BOOLEAN NOT NULL DEFAULT FALSE,
    clone_status VARCHAR(32) NOT NULL DEFAULT 'ready', -- ready | pending | failed
    meta JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_voice_profiles_ws ON voice_profiles(workspace_id, source);

-- 13. 白模与深度动作模板表 (模块 12 & 15 & 16)
CREATE TABLE IF NOT EXISTS motion_templates (
    id VARCHAR(64) PRIMARY KEY,
    workspace_id VARCHAR(64), -- NULL 表示公开动作样例
    name VARCHAR(160) NOT NULL,
    template_type VARCHAR(32) NOT NULL DEFAULT 'white_model', -- white_model | depth
    source_type VARCHAR(32) NOT NULL DEFAULT 'extracted', -- extracted | imported | open_dataset
    source_video_asset_id VARCHAR(64) REFERENCES media_assets(id) ON DELETE SET NULL,
    source_audio_asset_id VARCHAR(64) REFERENCES media_assets(id) ON DELETE SET NULL,
    output_asset_id VARCHAR(64) REFERENCES media_assets(id) ON DELETE SET NULL,
    surface_asset_id VARCHAR(64) REFERENCES media_assets(id) ON DELETE SET NULL,
    long_side INTEGER NOT NULL DEFAULT 512, -- 512 | 768
    window_sec INTEGER NOT NULL DEFAULT 5, -- 5 | 8
    review_status VARCHAR(32) NOT NULL DEFAULT 'pending_review', -- pending_review | approved | rejected
    review_checklist JSONB NOT NULL DEFAULT '{}'::jsonb,
    meta JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 14. 统一异步生成任务表 (全站异步任务状态机 + 一键复用快照)
CREATE TABLE IF NOT EXISTS generation_tasks (
    id VARCHAR(64) PRIMARY KEY,
    workspace_id VARCHAR(64) NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id VARCHAR(64) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    module VARCHAR(48) NOT NULL, -- image | ecommerce | video | director | orbit_360 | digital_human | music | upscale | analysis | replica | clip | drama
    sub_mode VARCHAR(64) NOT NULL DEFAULT '',
    engine VARCHAR(48) NOT NULL DEFAULT 'srvor_local', -- srvor_local | cloud_api | avatar_api | media_worker
    remote_task_id VARCHAR(128) NOT NULL DEFAULT '',
    title VARCHAR(200) NOT NULL DEFAULT '',
    status VARCHAR(32) NOT NULL DEFAULT 'queued', -- queued | running | segmented | pending_review | completed | cancelled | failed
    progress INTEGER NOT NULL DEFAULT 0, -- 0..100
    seg_idx INTEGER NOT NULL DEFAULT 0,
    seg_total INTEGER NOT NULL DEFAULT 0,
    stage VARCHAR(120) NOT NULL DEFAULT '',
    error_message TEXT NOT NULL DEFAULT '',
    params_snapshot JSONB NOT NULL DEFAULT '{}'::jsonb,
    result_payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    output_asset_id VARCHAR(64) REFERENCES media_assets(id) ON DELETE SET NULL,
    watermark_confirmed BOOLEAN NOT NULL DEFAULT FALSE,
    started_at TIMESTAMPTZ,
    finished_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_gen_tasks_ws_mod ON generation_tasks(workspace_id, module, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_gen_tasks_status ON generation_tasks(status, updated_at DESC);

-- 15. 异步任务分段进度表 (长音频数字人 / 多段导演台 / 宫格分镜 / 断点续跑)
CREATE TABLE IF NOT EXISTS task_segments (
    id VARCHAR(64) PRIMARY KEY,
    task_id VARCHAR(64) NOT NULL REFERENCES generation_tasks(id) ON DELETE CASCADE,
    seg_index INTEGER NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'queued', -- queued | running | completed | failed | skipped
    start_sec DOUBLE PRECISION NOT NULL DEFAULT 0,
    end_sec DOUBLE PRECISION NOT NULL DEFAULT 0,
    prompt TEXT NOT NULL DEFAULT '',
    output_asset_id VARCHAR(64) REFERENCES media_assets(id) ON DELETE SET NULL,
    error_message TEXT NOT NULL DEFAULT '',
    meta JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (task_id, seg_index)
);

-- 16. 智能剪辑工程表 (模块 06: 自动剪辑 / 多素材组片 / 完整动效工程)
CREATE TABLE IF NOT EXISTS clip_projects (
    id VARCHAR(64) PRIMARY KEY,
    workspace_id VARCHAR(64) NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id VARCHAR(64) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name VARCHAR(200) NOT NULL,
    processing_mode VARCHAR(48) NOT NULL DEFAULT 'single_replay_slice', -- single_replay_slice | multi_replay_best | multi_asset_assemble
    content_structure VARCHAR(48) NOT NULL DEFAULT 'full_qa',
    template_id VARCHAR(64) NOT NULL DEFAULT 'glass_star_orbit',
    aspect_ratio VARCHAR(16) NOT NULL DEFAULT '16:9',
    resolution VARCHAR(16) NOT NULL DEFAULT '1080p',
    status VARCHAR(32) NOT NULL DEFAULT 'draft', -- draft | analyzing | reviewing | rendering | completed | failed
    source_assets JSONB NOT NULL DEFAULT '[]'::jsonb, -- <=100 个素材与用途标签、SRT 路径
    asr_transcript JSONB NOT NULL DEFAULT '{}'::jsonb, -- 全文词级时间戳
    multicam_sync JSONB NOT NULL DEFAULT '{}'::jsonb, -- 多机位音频偏移分析
    render_config JSONB NOT NULL DEFAULT '{}'::jsonb, -- 字幕/音效/BGM/角标/brief JSON
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_clip_projects_ws ON clip_projects(workspace_id, created_at DESC);

-- 17. 智能剪辑候选切片表 (审片与帧级精修)
CREATE TABLE IF NOT EXISTS clip_candidates (
    id VARCHAR(64) PRIMARY KEY,
    project_id VARCHAR(64) NOT NULL REFERENCES clip_projects(id) ON DELETE CASCADE,
    title VARCHAR(200) NOT NULL DEFAULT '',
    start_frame INTEGER NOT NULL DEFAULT 0,
    end_frame INTEGER NOT NULL DEFAULT 0,
    fps DOUBLE PRECISION NOT NULL DEFAULT 30.0,
    semantic_score DOUBLE PRECISION NOT NULL DEFAULT 0,
    risk_flags JSONB NOT NULL DEFAULT '[]'::jsonb,
    subtitle_cues JSONB NOT NULL DEFAULT '[]'::jsonb,
    framing_mode VARCHAR(32) NOT NULL DEFAULT 'keep_full', -- keep_full | crop_fill | face_track | dual_split
    audio_config JSONB NOT NULL DEFAULT '{}'::jsonb,
    approval_status VARCHAR(24) NOT NULL DEFAULT 'pending', -- pending | approved | rejected
    output_asset_id VARCHAR(64) REFERENCES media_assets(id) ON DELETE SET NULL,
    clean_asset_id VARCHAR(64) REFERENCES media_assets(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_clip_candidates_proj ON clip_candidates(project_id);

-- 18. 智能剪辑审片版本快照表
CREATE TABLE IF NOT EXISTS clip_versions (
    id VARCHAR(64) PRIMARY KEY,
    project_id VARCHAR(64) NOT NULL REFERENCES clip_projects(id) ON DELETE CASCADE,
    version_no INTEGER NOT NULL,
    note VARCHAR(255) NOT NULL DEFAULT '',
    snapshot JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_by VARCHAR(64) REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (project_id, version_no)
);

-- 19. 口播动效模板库表 (模块 06: 玻璃星轨口播 / 口播笔记 / 知识蓝卡等数据驱动定义)
CREATE TABLE IF NOT EXISTS talking_templates (
    id VARCHAR(64) PRIMARY KEY,
    code VARCHAR(64) NOT NULL UNIQUE,
    name VARCHAR(120) NOT NULL,
    category VARCHAR(48) NOT NULL, -- talking_real | full_motion | basic_pack | candidate_motion | short_ops
    aspect_ratio VARCHAR(16) NOT NULL DEFAULT '16:9',
    target_fps INTEGER NOT NULL DEFAULT 30,
    preview_url TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    layout_spec JSONB NOT NULL DEFAULT '{}'::jsonb, -- 胶囊进度/星轨/毛玻璃卡片/字体样式配置
    is_builtin BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 20. 分发复盘数据表 (模块 06: 多平台运营回填与原工程溯源)
CREATE TABLE IF NOT EXISTS publish_analytics (
    id VARCHAR(64) PRIMARY KEY,
    workspace_id VARCHAR(64) NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    clip_project_id VARCHAR(64) REFERENCES clip_projects(id) ON DELETE SET NULL,
    asset_id VARCHAR(64) REFERENCES media_assets(id) ON DELETE SET NULL,
    platform VARCHAR(32) NOT NULL, -- douyin | bilibili | xiaohongshu | wechat_channels | kuaishou
    account_name VARCHAR(120) NOT NULL DEFAULT '',
    post_url TEXT NOT NULL DEFAULT '',
    metric_scope VARCHAR(64) NOT NULL DEFAULT '7d',
    views BIGINT NOT NULL DEFAULT 0,
    valid_views BIGINT NOT NULL DEFAULT 0,
    watch_total_sec BIGINT NOT NULL DEFAULT 0,
    likes BIGINT NOT NULL DEFAULT 0,
    comments BIGINT NOT NULL DEFAULT 0,
    shares BIGINT NOT NULL DEFAULT 0,
    revenue_amount NUMERIC(14, 2) NOT NULL DEFAULT 0,
    revenue_currency VARCHAR(12) NOT NULL DEFAULT 'CNY',
    notes TEXT NOT NULL DEFAULT '',
    recorded_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_pub_analytics_ws ON publish_analytics(workspace_id, platform, recorded_at DESC);

-- 21. AI 智能助手会话表 (模块 01)
CREATE TABLE IF NOT EXISTS chat_sessions (
    id VARCHAR(64) PRIMARY KEY,
    workspace_id VARCHAR(64) NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id VARCHAR(64) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title VARCHAR(200) NOT NULL DEFAULT '新对话',
    agent_view VARCHAR(32) NOT NULL DEFAULT 'super_agent', -- super_agent | openclaw
    preset_mode VARCHAR(32) NOT NULL DEFAULT 'deep_chat', -- deep_chat | task_plan | content_create | doc_analysis
    model_id VARCHAR(128) NOT NULL DEFAULT 'qwen3.8-27b',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_chat_sessions_ws ON chat_sessions(workspace_id, updated_at DESC);

-- 22. AI 智能助手消息表 (支持多模态 <=8 附件与思考链)
CREATE TABLE IF NOT EXISTS chat_messages (
    id VARCHAR(64) PRIMARY KEY,
    session_id VARCHAR(64) NOT NULL REFERENCES chat_sessions(id) ON DELETE CASCADE,
    role VARCHAR(24) NOT NULL, -- system | user | assistant
    content TEXT NOT NULL DEFAULT '',
    reasoning_content TEXT NOT NULL DEFAULT '',
    attachments JSONB NOT NULL DEFAULT '[]'::jsonb,
    status VARCHAR(24) NOT NULL DEFAULT 'completed', -- streaming | completed | stopped | failed
    token_usage JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_chat_messages_sess ON chat_messages(session_id, created_at ASC);

-- 23. AI 影视导演分镜脚本表 (模块 07: 预置 >=30 套 + 用户生成方案)
CREATE TABLE IF NOT EXISTS director_scripts (
    id VARCHAR(64) PRIMARY KEY,
    workspace_id VARCHAR(64), -- NULL 表示全局模板或标杆作品
    script_kind VARCHAR(32) NOT NULL DEFAULT 'generated', -- template | benchmark_work | generated
    title VARCHAR(200) NOT NULL,
    category VARCHAR(64) NOT NULL DEFAULT '',
    production_template VARCHAR(64) NOT NULL DEFAULT '',
    creative_strategy VARCHAR(64) NOT NULL DEFAULT '',
    total_duration_sec INTEGER NOT NULL DEFAULT 20,
    segment_duration_sec INTEGER NOT NULL DEFAULT 10,
    aspect_ratio VARCHAR(16) NOT NULL DEFAULT '9:16',
    h3_mode VARCHAR(24) NOT NULL DEFAULT 't2va',
    hook_strategy TEXT NOT NULL DEFAULT '',
    asset_bible JSONB NOT NULL DEFAULT '{}'::jsonb,
    segments JSONB NOT NULL DEFAULT '[]'::jsonb,
    raw_markdown TEXT NOT NULL DEFAULT '',
    tags JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 24. 导演包表 (模块 04 & 18: <=120字名称，支持 ZIP 跨机导入导出)
CREATE TABLE IF NOT EXISTS director_packs (
    id VARCHAR(64) PRIMARY KEY,
    workspace_id VARCHAR(64) NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id VARCHAR(64) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name VARCHAR(120) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    workflow_id VARCHAR(64) NOT NULL DEFAULT 'DIRECTOR_TESTED8',
    common_params JSONB NOT NULL DEFAULT '{}'::jsonb,
    segments JSONB NOT NULL DEFAULT '[]'::jsonb,
    asset_refs JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_director_packs_ws ON director_packs(workspace_id, updated_at DESC);

-- 25. 短剧复刻工坊项目表 (模块 19)
CREATE TABLE IF NOT EXISTS drama_projects (
    id VARCHAR(64) PRIMARY KEY,
    workspace_id VARCHAR(64) NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id VARCHAR(64) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title VARCHAR(200) NOT NULL,
    input_type VARCHAR(24) NOT NULL DEFAULT 'local_video', -- local_video | video_url
    source_asset_id VARCHAR(64) REFERENCES media_assets(id) ON DELETE SET NULL,
    source_url TEXT NOT NULL DEFAULT '',
    target_segment_sec INTEGER NOT NULL DEFAULT 10, -- 3..30
    status VARCHAR(32) NOT NULL DEFAULT 'queued',
    director_thinking JSONB NOT NULL DEFAULT '{}'::jsonb, -- 核心冲突/黄金钩子/情绪曲线
    character_bible JSONB NOT NULL DEFAULT '[]'::jsonb, -- 角色与正侧背三视图提示词
    storyboard JSONB NOT NULL DEFAULT '[]'::jsonb, -- 逐镜分镜
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 26. 历史项目报告表 (模块 17: 短剧拆解与视频分析归档，支持 MD/JSONL/单条记忆导出)
CREATE TABLE IF NOT EXISTS history_reports (
    id VARCHAR(64) PRIMARY KEY,
    workspace_id VARCHAR(64) NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id VARCHAR(64) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    report_type VARCHAR(32) NOT NULL DEFAULT 'drama_decompose', -- drama_decompose | video_analysis | prompt_extract
    ref_id VARCHAR(64) NOT NULL DEFAULT '',
    title VARCHAR(200) NOT NULL,
    duration_sec DOUBLE PRECISION NOT NULL DEFAULT 0,
    resolution VARCHAR(32) NOT NULL DEFAULT '',
    summary TEXT NOT NULL DEFAULT '',
    report_payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_history_reports_ws ON history_reports(workspace_id, created_at DESC);

-- 27. 企业微信智能客服渠道配置表 (模块 02: 凭证 AES 加密)
CREATE TABLE IF NOT EXISTS wechat_kf_channels (
    id VARCHAR(64) PRIMARY KEY,
    workspace_id VARCHAR(64) NOT NULL UNIQUE REFERENCES workspaces(id) ON DELETE CASCADE,
    corp_id VARCHAR(128) NOT NULL DEFAULT '',
    open_kfid VARCHAR(128) NOT NULL DEFAULT '',
    secret_encrypted TEXT NOT NULL DEFAULT '',
    callback_token_encrypted TEXT NOT NULL DEFAULT '',
    encoding_aes_key_encrypted TEXT NOT NULL DEFAULT '',
    auto_reply_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    reply_delay_ms INTEGER NOT NULL DEFAULT 1500, -- 0..60000
    context_window INTEGER NOT NULL DEFAULT 10, -- 2..50
    fallback_reply TEXT NOT NULL DEFAULT '您好，人工客服正在为您接入，请稍候。',
    system_prompt TEXT NOT NULL DEFAULT '',
    llm_model VARCHAR(128) NOT NULL DEFAULT 'qwen3.8-27b',
    temperature DOUBLE PRECISION NOT NULL DEFAULT 0.3,
    wechat_open_appid VARCHAR(128) NOT NULL DEFAULT '',
    wechat_open_secret_encrypted TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 28. 微信客服关键词基础话术表 (数字越小优先级越高)
CREATE TABLE IF NOT EXISTS kf_reply_rules (
    id VARCHAR(64) PRIMARY KEY,
    workspace_id VARCHAR(64) NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    priority INTEGER NOT NULL DEFAULT 10,
    match_mode VARCHAR(24) NOT NULL DEFAULT 'any', -- any | all | exact | prefix
    keywords JSONB NOT NULL DEFAULT '[]'::jsonb,
    reply_text TEXT NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_kf_rules_ws ON kf_reply_rules(workspace_id, priority ASC);

-- 29. 微信客服客户会话表 (支持人工接管与交还 AI)
CREATE TABLE IF NOT EXISTS kf_conversations (
    id VARCHAR(64) PRIMARY KEY,
    workspace_id VARCHAR(64) NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    external_user_id VARCHAR(128) NOT NULL,
    customer_name VARCHAR(120) NOT NULL DEFAULT '',
    status VARCHAR(24) NOT NULL DEFAULT 'ai', -- ai | human | closed
    unread_count INTEGER NOT NULL DEFAULT 0,
    handover_note TEXT NOT NULL DEFAULT '',
    last_message_preview TEXT NOT NULL DEFAULT '',
    last_message_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, external_user_id)
);

-- 30. 微信客服消息记录表
CREATE TABLE IF NOT EXISTS kf_messages (
    id VARCHAR(64) PRIMARY KEY,
    conversation_id VARCHAR(64) NOT NULL REFERENCES kf_conversations(id) ON DELETE CASCADE,
    direction VARCHAR(16) NOT NULL, -- inbound | outbound
    source VARCHAR(24) NOT NULL DEFAULT 'customer', -- customer | rule_reply | ai_agent | human_agent
    msg_type VARCHAR(24) NOT NULL DEFAULT 'text',
    content TEXT NOT NULL DEFAULT '',
    raw_payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_kf_messages_conv ON kf_messages(conversation_id, created_at ASC);

-- 31. 短视频运营矩阵账号表 (模块 02: 抖音开放平台 / 视频号人工档案)
CREATE TABLE IF NOT EXISTS social_accounts (
    id VARCHAR(64) PRIMARY KEY,
    workspace_id VARCHAR(64) NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    platform VARCHAR(32) NOT NULL, -- douyin | wechat_channels
    account_name VARCHAR(120) NOT NULL,
    open_id VARCHAR(128) NOT NULL DEFAULT '',
    client_key VARCHAR(128) NOT NULL DEFAULT '',
    access_token_encrypted TEXT NOT NULL DEFAULT '',
    refresh_token_encrypted TEXT NOT NULL DEFAULT '',
    scopes JSONB NOT NULL DEFAULT '[]'::jsonb,
    status VARCHAR(24) NOT NULL DEFAULT 'connected', -- connected | expired | manual_only
    token_expires_at TIMESTAMPTZ,
    meta JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 32. 短视频制作与定时发布任务表 (模块 02)
CREATE TABLE IF NOT EXISTS publish_tasks (
    id VARCHAR(64) PRIMARY KEY,
    workspace_id VARCHAR(64) NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id VARCHAR(64) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    account_id VARCHAR(64) REFERENCES social_accounts(id) ON DELETE SET NULL,
    platform VARCHAR(32) NOT NULL DEFAULT 'douyin',
    title VARCHAR(500) NOT NULL DEFAULT '',
    tags JSONB NOT NULL DEFAULT '[]'::jsonb,
    source_asset_id VARCHAR(64) REFERENCES media_assets(id) ON DELETE SET NULL,
    rendered_asset_id VARCHAR(64) REFERENCES media_assets(id) ON DELETE SET NULL,
    template_id VARCHAR(64) NOT NULL DEFAULT 'knowledge_blue_card',
    audio_mix_mode VARCHAR(32) NOT NULL DEFAULT 'duck_original', -- keep_original | duck_original | replace_original
    schedule_at TIMESTAMPTZ,
    status VARCHAR(32) NOT NULL DEFAULT 'queued', -- queued | rendering | scheduled | publishing | published | manual_export | failed
    remote_item_id VARCHAR(128) NOT NULL DEFAULT '',
    error_message TEXT NOT NULL DEFAULT '',
    meta JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 33. 系统全局配置表 (动态品牌/版权/提示词种子与平台开关)
CREATE TABLE IF NOT EXISTS system_settings (
    key VARCHAR(128) PRIMARY KEY,
    value JSONB NOT NULL DEFAULT '{}'::jsonb,
    description VARCHAR(255) NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 附加表: 多模态大师提示词资产表 (供模块 18 提示词库与跨模块复用)
CREATE TABLE IF NOT EXISTS prompt_templates (
    id VARCHAR(64) PRIMARY KEY,
    workspace_id VARCHAR(64), -- NULL 表示内置大师提示词
    modality VARCHAR(32) NOT NULL, -- t2i | i2i | video | digital_human | music
    title VARCHAR(160) NOT NULL,
    category VARCHAR(64) NOT NULL DEFAULT '',
    prompt_zh TEXT NOT NULL DEFAULT '',
    prompt_en TEXT NOT NULL DEFAULT '',
    negative_prompt TEXT NOT NULL DEFAULT '',
    recommended_lora VARCHAR(128) NOT NULL DEFAULT '',
    tags JSONB NOT NULL DEFAULT '[]'::jsonb,
    meta JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_prompt_templates_mod ON prompt_templates(modality, category);
