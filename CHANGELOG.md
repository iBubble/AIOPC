# 更新日志（CHANGELOG）

本项目遵循语义化版本规范，所有关键工程变更均在此记录。

## [1.0.0] - 2026-12-17

### 正式发布收官修复（Fixed in Prod E2E Round 2）
- **[P1] 修复数字人 `ProcessLipsync` 无音轨问题**：在 `backend/internal/srvor/lipsync_subtitle.go` 预先物化 `vocals` 字节，并在 `:29198/v1/process` 返回二进制 MP4 时自动调用 `/v1/media/replace-audio` 混回原声配音轨（覆盖文字口播、长音频、视频口播与高清固定镜头全模式），出错清晰上报不静默吞错。
- **[P1] 修复 `MiniMax-H3` `fl2v_turbo4` 强制三参数契约**：在 `backend/internal/srvor/video.go` 与 `frontend/src/pages/video-gen/constants.ts` 同步适配 KUNGONG 实测契约（`num_inference_steps=5`、`flow_shift=6.0`、`audio_flow_shift=3.0`、省略 `sampler_mode`），保障视频生成、导演台与 360° 展示直出成功。
- **[P1] 修复浏览器原生媒体标签私有资产鉴权 401**：`handlers_core` 在登录/注册/刷新会话时下发同源 `HttpOnly` `opc_token` Cookie（登出与改密即时清除），`security/middleware.go` 补齐 `opc_token` Cookie 兜底读取，全 21 页私有图片/视频/音频无缝预览与 Range 播放。

## [1.0.0-rc2] - 2026-12-17

### 生产实测缺陷修复（Fixed in Prod E2E Round 1）
- **[P0] 修复 PostgreSQL 16 异步任务状态更新 `SQLSTATE 42P08`**：重构 `backend/internal/queue/manager.go` 为单参数唯一类型与 typed nil 指针。
- **[P1] 修复电商文案整理思考链截断空串**：提升 `handlers_visual` LLM `MaxTokens` 至 `4096–6144` 并增加 `reasoning_content` 与源文回退。
- **[P1] 修复智能剪辑模板画廊幽灵旧 ID 破图**：移除多余 fallback 拼接并精确对齐 24 套口播模板与封面路径。

## [1.0.0-rc1] - 2026-12-17

### 新增（Added）
- **全量 21 模块前后端闭环上线就绪**：Go 1.22+ ARM64 后端 4 大业务子包零占位符全量落地；React 18 + Vite 原创双主题 **「Obsidian & Alabaster Studio」**（亮/暗/跟随系统三态切换）；首批全模态创意与 24 套口播模板资产库；静态媒体白名单挂载（MP4 Range 206）与 openEuler SELinux 生产部署脚本。
