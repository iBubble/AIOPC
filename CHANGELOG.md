# 更新日志（CHANGELOG）

本项目遵循语义化版本规范，所有关键工程变更均在此记录。

## [1.0.0-rc2] - 2026-12-17

### 生产实测缺陷修复（Fixed in Prod E2E Round 1）
- **[P0] 修复 PostgreSQL 16 异步任务状态更新 `SQLSTATE 42P08` 故障**：重构 `backend/internal/queue/manager.go` `UpdateProgress` SQL，消除 `$10::text` / `$10::jsonb` 同参数多类型强转，全部参数改为严格单类型与 typed nil 指针并显式记录错误日志，全仓 SQL 扫描确认 `0` 处同类隐患。
- **[P1] 修复电商文案整理在思考链模型下返回空串**：将 `handlers_visual` 电商文案与视频/导演 LLM `MaxTokens` 提升至 `4096–6144`，增加 `reasoning_content` 提取与源文回退兜底，`nullableStr` 升级为 typed `*string`。
- **[P1] 修复智能剪辑模板画廊幽灵旧 ID 破图**：移除 `smart-clip/index.tsx` 收到后端真实 24 套模板后的旧 `FALLBACK_TEMPLATES` 拼接逻辑，并将 `constants.ts` 24 套 ID 与 `talking_templates.json` 100% 精确对齐。

## [1.0.0-rc1] - 2026-12-17

### 新增（Added）
- **全量 21 模块前后端闭环上线就绪**：Go 1.22+ ARM64 后端 4 大业务子包零占位符全量落地；React 18 + Vite 原创双主题 **「Obsidian & Alabaster Studio」**（亮/暗/跟随系统三态切换）；首批全模态创意与 24 套口播模板资产库。
- **静态媒体安全直通与部署适配**：白名单挂载 `/output/*` 与 `/api/v1/static/output/*`（支持 MP4 Range 206）；适配 openEuler SELinux `chcon -t bin_t`、`docker-compose` 与 `systemd` `journal` 日志。
