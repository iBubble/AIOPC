-- 升级 generation_tasks.stage 为 TEXT，彻底杜绝超长阶段或错误摘要写入触发 PostgreSQL SQLSTATE 22001 导致异步任务假死。
ALTER TABLE generation_tasks ALTER COLUMN stage TYPE TEXT;
