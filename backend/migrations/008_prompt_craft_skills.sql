-- 008: 表演与运镜结构化技法库（32组情绪弧线、101表情词典、动作特写、运镜、电影风格、FACS规则、新媒体技能）
CREATE TABLE IF NOT EXISTS prompt_craft_items (
    id VARCHAR(80) PRIMARY KEY,
    workspace_id VARCHAR(64),
    domain VARCHAR(32) NOT NULL,
    category VARCHAR(64) NOT NULL DEFAULT '',
    sub_category VARCHAR(64) NOT NULL DEFAULT '',
    title VARCHAR(180) NOT NULL,
    summary TEXT NOT NULL DEFAULT '',
    prompt_zh TEXT NOT NULL DEFAULT '',
    prompt_en TEXT NOT NULL DEFAULT '',
    negative_prompt TEXT NOT NULL DEFAULT '',
    applicable_modules JSONB NOT NULL DEFAULT '[]'::jsonb,
    tags JSONB NOT NULL DEFAULT '[]'::jsonb,
    meta JSONB NOT NULL DEFAULT '{}'::jsonb,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    sort_order INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_prompt_craft_domain_cat ON prompt_craft_items(domain, category, enabled);
CREATE INDEX IF NOT EXISTS idx_prompt_craft_sort ON prompt_craft_items(domain, sort_order, id);
