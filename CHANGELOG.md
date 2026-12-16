# 更新日志（CHANGELOG）

本项目遵循语义化版本规范，所有关键工程变更均在此记录。

## [1.0.0-rc1] - 2026-12-17

### 新增（Added）
- **全量 21 模块前后端闭环上线就绪**：
  - Go 1.22+ ARM64 后端 4 大业务子包（`handlers_core`、`handlers_visual`、`handlers_avatar_audio`、`handlers_clip_ops`）全部清零占位符并真实对接 PostgreSQL 16、Redis 7、AES-256-GCM 密钥托管、KUNGONG SRVOR 全模态推理栈与 Python 媒体侧车；全仓 11/11 测试包通过 `go test -race -count=1 ./...` 零竞态验证。
  - React 18 + Vite + TypeScript 全新原创双主题工作台 **「Obsidian & Alabaster Studio」**（亮色 / 暗色 / 跟随系统三态无闪烁切换，零硬编码单色残留），完整交付 21 个高定功能页面与 5 大业务分组侧栏。
  - 完整沉淀首批创意与口播资产：32 套导演分镜脚本、44 种人体姿态结构与 29 张 OpenPose SVG、88 条多模态大师提示词、19 个 KUNGONG 实测 LoRA 目录、48 张 NPU 直出主播/造型/服装/姿态/多视角高清实图，以及 24 套口播包装模板（含 24 张高清封面与 6 段带真实中文配音 MP4 样片）。
- **静态媒体安全直通与部署完善**：
  - 新增 `backend/internal/api/v1/static_output.go`，白名单安全挂载 `/output/*` 与 `/api/v1/static/output/*`（支持 MP4 Range 206 拖拽播放，阻断非白名单与目录穿越）。
  - 完善 `deploy/deploy_kungong.sh` 一键 ARM64 交叉编译、全量资产与公开媒体同步、首次脱敏 `.env` (0600) 自动初始化与健康探活。

### 优化与安全修复（Fixed & Improved）
- 修复任务队列与分片上传的跨工作空间租户隔离（IDOR 防护），新增 `BelongsToWorkspace` 与 `RegisterWorkspaceCancel`。
- 修复 `vite.config.ts` 代理前缀（`'/api/'`/`'/media/'`/`'/output/'`）避免劫持 `/api-config` 路由；升级 `srvor.HealthSnapshot` 为 `sync.WaitGroup` 10 节点并发探活；修正 `responses` 路径去重、`DeleteVoice` 错误状态码校验与 `seed.go` 真实全量资产解析。
- 优化 `GlobalVoiceFab` 定位至 `right-4 bottom-24` 并支持一键贴边收起，避免遮挡 AI 助手与视频导演台底部操作栏；下移玻璃星轨开场大字避免贴近顶部阶段胶囊。
