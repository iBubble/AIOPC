-- 全站生成物精确计时增强迁移 (009_task_generation_timing.sql)
-- 记录任务真实活跃开始时间 active_started_at 与扣除排队/重试/人工等待后的净耗时 active_duration_ms

ALTER TABLE generation_tasks
    ADD COLUMN IF NOT EXISTS active_started_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS active_duration_ms BIGINT NOT NULL DEFAULT 0;

-- 历史终态/待验收任务净耗时回填（以已记录 started_at 与 finished_at 差值为准）
UPDATE generation_tasks
SET active_duration_ms = GREATEST(0, FLOOR(EXTRACT(EPOCH FROM (finished_at - started_at)) * 1000))::bigint
WHERE active_duration_ms = 0
  AND started_at IS NOT NULL
  AND finished_at IS NOT NULL
  AND finished_at >= started_at
  AND status IN ('completed', 'pending_review', 'failed', 'cancelled');

-- 电商套图项目表补充生成时间与净耗时
ALTER TABLE ecommerce_projects
    ADD COLUMN IF NOT EXISTS started_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS finished_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS active_duration_ms BIGINT NOT NULL DEFAULT 0;

-- 智能剪辑工程表补充渲染开始/完成时间与净耗时
ALTER TABLE clip_projects
    ADD COLUMN IF NOT EXISTS started_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS finished_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS active_duration_ms BIGINT NOT NULL DEFAULT 0;

-- 短剧复刻工坊项目表补充拆解开始/完成时间与净耗时
ALTER TABLE drama_projects
    ADD COLUMN IF NOT EXISTS started_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS finished_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS active_duration_ms BIGINT NOT NULL DEFAULT 0;
