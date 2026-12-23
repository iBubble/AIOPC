# 更新日志（CHANGELOG）

本项目遵循语义化版本规范，所有关键工程变更均在此记录。

## [1.7.3] - 2026-12-24

### 修复管理后台素材库跨空间预览报错与媒体 URL 治理（Backend & Frontend Hotfix）
- **[Backend] RBAC 跨空间素材审查放行与防越权隔离（`security/rbac.go`, `common/deps.go`, `handlers_core/assets_io.go`, `handlers_avatar_audio/voices_sample.go`）**：
  - 新增 `RBACService.HasAllPermissions` 与 `common.CanViewCrossWorkspaceAssets`，仅对同时具备 `admin:access` 与 `admin:assets:view` 权限的管理端用户开放跨工作空间媒体文件读取与缩略图回写；普通创作者越权访问他人素材仍严格返回 `HTTP 404`；
  - 抽取 `checkAssetWatermarkAccess` 校验无水印门禁，允许管理员在线审查 `upscale_pending`/`upscale_rejected` 素材预览但保持附件下载拦截；同步修复 `handleVoiceSample` 联表 `media_assets` 与跨空间试听。
- **[Backend] 纠正后台音色与主播预览链接生成（`handlers_admin/assets_catalogs_b.go`）**：
  - 修复 `resFormatVoiceItem` 将私有存储路径 `assets/...` 误拼为 `/output/assets/...` 的问题，改用 `/api/v1/assets/{sample_asset_id}/download?inline=1` 或 `/api/v1/voices/{id}/sample`；修复 `resFormatAvatarItem` 跳过已过期的 `/media/s/` 临时直链并回退永久资产接口。
- **[Frontend] 鉴权参数补齐与优雅降级体验（`admin/shared/formatUtils.ts`, `VoiceAuditionButton.tsx`, `admin/assets/{MediaAuditTab,MediaPreviewModal,AvatarsSection,CharactersTab}.tsx`）**：
  - 扩展 `normalizeMediaSrc` 与 `resolveVoiceSampleUrl` 对 `/api/v1/voices/` 及 `/api/v1/assets/.../download` 自动附加 `inline=1` 与 `token=`；
  - 为后台素材/角色/主播卡片补充 `onError` 占位降级与 `loading="lazy"`；增强 `MediaPreviewModal` 对非音视频图片资产（`archive`/`subtitle`）展示文件说明与「下载原文件」入口。
- **[QA & Release] 本地全量校验与线上真机端到端验收通过**：
  - 后端 `go vet ./...` 与全量 13 个测试包 `go test -count=1 -race ./...` 全通过，前端 `npx tsc --noEmit` 与 `vite build`（1914 modules）通过；原子升级线上至 `v1.7.3` 并仅重启 `opc-backend.service`，实测全站跨空间 31/31 条素材缩略图与原文件、音色样音均返回 `HTTP 200`，创作者越权隔离返回 `HTTP 404`/`403`。

## [1.7.2] - 2026-12-20

### 根治图片生成作品轨道及多模块 24 小时临时直链过期失效问题（Backend & Frontend Hotfix）
- **[Backend] 统一递归净化 `result_payload` 与写入端永久鉴权直链（`common/result_payload.go`, `handlers_core/tasks.go`, `handlers_visual/*`, `handlers_avatar_audio/dh_full_drive_exec.go`）**：
  - 抽取 `common.SanitizeResultPayload` 递归剥离任意嵌套层级的 `abs_path`/`AbsPath`，并将遗留的过期 `/media/s/` 临时签名直链（含 `assets[]` 批量生图数组、`video`/`asset`/`back_view_preview`/`preview_asset`/`keyframe_2k_compare` 嵌套对象及顶层 `download_url`/`output_url`/`audio_url` 等字段）精准重写为永久鉴权接口 `/api/v1/assets/{id}/download?inline=1`（或 `?thumb=1&inline=1`），同步覆盖 `handlers_core/tasks.go`、`product_360_ops.go` 与 `dh_full_drive_exec.go`；
  - 从写入源头调整 `registerExistingFileAsset`（`helpers_media.go`）、`video_hd_confirm.go` 与 `product_360_ops.go`，不再将 24 小时过期的 `/media/s/` 公网直链持久化到任务结果快照（保留 `SignPublicURL` 与 `/media/s/` 路由供外部云端渠道与试听拉取）。
- **[Frontend] 过期直链防御与缩略图链路对齐（`image-gen/helpers.ts`, `video-hd/types.ts`, `product-360/Product360Queue.tsx`, `video-gen/helpers.ts`）**：
  - 画廊与任务预览解析器自动跳过含 `/media/s/` 的过期直链并回退至 `/api/v1/assets/{id}/download?inline=1`，同时使作品轨道重新命中 `?inline=1&thumb=1` 缩略图缓存并携带同源凭证下载原图。
- **[QA & Release] 全量回归与线上无感切换上线**：
  - 后端 `go vet ./...` 与全量 13 个包 `go test -count=1 -race ./...` 全通过，Linux ARM64 交叉编译通过；前端 `npx tsc --noEmit` 与 `vite build`（1914 modules）通过；原子升级至 `v1.7.2` 并仅重启 `opc-backend.service`，线上 `/healthz`、`/api/v1/public/bootstrap`（`11/11` 模型与 `6` 卡 NPU 在线）及首页探活均正常。

## [1.7.1] - 2026-12-19

### 解耦服务器主业务大模型并收敛算力遥测范围（NPU 2–7 / 11 模型节点）
- **[Architecture & Isolation] 彻底移除对 `:28564` 与 NPU 0–1 的探测和调用（`config/config.go`, `srvor/llm.go`, `handlers_core/`, `handlers_admin/`）**：
  - 删除 `SRVORConfig.DeepSeekURL` 及 `SRVOR_DEEPSEEK_URL` 配置，切断 OPC 与服务器主业务 `DeepSeek-R1-70B`（`:28564`）的任何 HTTP 探测或推理连接；
  - `telemetry_npu.go` 与 `overview.go` 解析 `npu-smi info` 时跳过 NPU 0–1，仅统计并展示归属本系统多模态生态的 `NPU 2–7`（6 张算力卡）；`bootstrap` 与遥测接口统一回报 `11/11` 本地模型与 `npu_count: 6`。
  - 兼容历史会话与旧请求中的 `deepseek` 本地标识，后端自动平滑回退至本机 `Qwen3.8-27B`（`:29101`），用户自配的外部云端 API 渠道保持不受影响。
- **[Frontend] 移除本地 70B 选项与遥测卡片（`system-center/`, `ai-assistant/`, `wechat-kf/`, `admin/models/`）**：
  - 从系统中心算力遥测、AI 智能助手模型下拉及微信客服大脑选项中移除本地 70B 入口，默认 NPU 矩阵更新为 `NPU 2–7`（6 卡）。

## [1.7.0] - 2026-12-19

### 企业级后台管理中心（`/admin/*`）全量上线（RBAC / 积分账本 / 全局模型池 / 内容资产治理）
- **[Architecture & RBAC] 细粒度权限底座与安全守卫（`003_admin_rbac_points.sql`, `internal/security/rbac.go`, `internal/db/seed_admin.go`）**：
  - 新增 8 张后台核心数据表（`roles`、`permissions`、`role_permissions`、`user_roles`、`points_ledger`、`points_pricing_rules`、`system_model_providers`、`admin_audit_logs`）及任务扣退幂等唯一索引；
  - 落地 4 个系统内置角色（`super_admin`、`ops_admin`、`asset_admin`、`creator`）与 20 个细粒度权限点（`admin:access` 及各业务域 `:view`/`:manage`），`handlers_admin` 全路由统一由 `AuthMiddleware` + `RequirePermission` 双重拦截并持久化操作审计日志。
- **[Billing & Ops] 用户管理、积分账本流水、计费开关与卡密批次管理（`internal/points/`, `queue/manager.go`, `handlers_admin/{users,roles,points}.go`）**：
  - 接入队列任务预扣与失败/取消幂等退还积分钩子、12 个 AI 模块 `points_pricing_rules` 单次消耗定价、`points_billing.enabled` 总开关（默认关闭）、用户调账流水及会员卡密批量生成/作废全闭环。
- **[Models & Settings] 全局大模型渠道池、三级路由解析与前景导航收拢（`common/provider_resolver.go`, `handlers_admin/{models,settings}.go`）**：
  - 实现「用户私有配置 > 后台全局默认 `system_model_providers` > 本机 SRVOR 底座」三级优先级路由（受 `llm_policy.allow_user_override` 管控），支持 AES 加密落库与脱敏掩码展示（零明文/密文泄露）、渠道连通性测试、远端模型拉取及 13 个 SRVOR 节点状态监测；
  - 统一治理品牌白标、开放注册策略、密码/限流安全参数及 21 模块 `nav_switches`（`prompt-library`、`api-config`、`system-center` 默认收归后台）。
- **[Content & UI] 9 大后台管理独立双主题界面与内容资产治理（`frontend/src/pages/admin/*`, `App.tsx`, `handlers_admin/{prompts,assets_*}.go`）**：
  - 集中维护大师提示词库、全局导演包、导演分镜模板、全站媒体审查及角色/动作/音色/主播/口播五大公共资产库，并复用实时 SSE 算力遥测与工作流插件目录构建后台系统中心；
  - 前端完成 `AdminGuard`、`AdminLayout` 与 9 大模块独立按目录懒加载拆包装配（全面支持 Obsidian 暗色 / Alabaster 亮色双主题）。
- **[QA] 全量编译与自动化端到端验收通过**：
  - 后端 `go vet ./...` 与全 12 个测试包 `go test -count=1 -race ./...` 全部通过（零竞态），Linux ARM64 交叉编译通过；前端 `npx tsc --noEmit` 与 `npm run build`（`1914 modules` 独立分包）零报错通过；Playwright `1440×900` 亮/暗双主题覆盖普通创作者 403 拦截与管理员 9 大板块全子视图实测通过（0 console error、0 pageerror、0 横向溢出）。

## [1.6.0] - 2026-12-19

### 数字人自动景别重取景与默认全身（推荐）升级（Engine / Backend / Frontend）
- **[AI Engine] 景别自动识别、关键点智能缩景裁切与 `Qwen-Image-Edit-2511` 身份保持扩绘（`wan22_pose_helper.py`, `wan22_s2v_engine.py`, `server.py`）**：
  - 根治 `Wan2.2-S2V-14B` `ref_latents` 空间锁定导致「近景原图选半身/全身无区别、全身原图放大特写换脸漂移」问题：提交任务后一步自动执行 `detect_image_framing`（基于 ViTPose 人体关键点检测输入图真实景别 `full_body` / `half_body` / `portrait`）；
  - 缩景场景调用 `_smart_crop_framing` 在高清原图上执行 3:4 关键点安全构图裁切（实测 ~1.5s）；扩景场景调用本地 `Qwen-Image-Edit-2511`（20 步推理，客户端超时 `180s`）平滑补全腰部以上半身或头到脚全身站姿参考图（实测 37–52s），并持久化 SHA-256 磁盘缓存（二次命中 `7.80ms`）。
- **[Backend] 景别遥测头全链路透传与 `full_body` 默认兜底（`srvor/avatar_engine.go`, `handlers_avatar_audio/*`）**：
  - 透传并持久化 `X-Avatar-Detected-Framing`、`X-Avatar-Effective-Framing`、`X-Avatar-Framing-Action` 至资产 metadata 与任务 `result_payload`；修复长音频管线提示词默认沿用 `defaultStr(opts.VisibleBody, framing)`；`normalizeLivingFraming` 缺省兜底调整为 `full_body`，补充竞态单测且全量 `go vet` / `go test -race ./...` 通过。
- **[Frontend] 全数字人入口默认预选 `全身（推荐）`（`types.ts`, `ClassicFormsA.tsx`, `FullDriveWizard.tsx`, `FullDriveStep3.tsx`）**：
  - 「文字口播」「长音频分段」与「全驱向导」默认预选 `full_body` 并标注 `全身（推荐）`/`全身站姿（推荐）`。
- **[QA] 线上三组 `admin` 对比实测验收通过**：
  - 同近景锁骨原图 `ast_1a5d8c23-001` 下，全身（`tsk_2a8e6823-c0f`，`qwen_outpaint`）与半身（`tsk_abd4fde4-2a0`，`qwen_outpaint`）成片帧间均方差 `cross_MAD` 由改造前 `4.76` 跃升至 `66.92`（提升 14 倍）；全身原图 `ast_fe4e08bd-773` 裁切特写（`tsk_75c945ec-e83`，`cache_hit:smart_crop`）五官清晰零漂移；三片均通过 `verify_avatar_video.py`（`av_diff <= 0.0005s`）、HTTP `206` 及 9 帧逐帧目检。

## [1.5.2] - 2026-12-18

### 数字人创作工坊 12 栅格三栏等分与预览/队列左右分屏改版（Frontend Hotfix）
- **[UI][Digital Human] 全 6 模式统一升级为「左表单 ｜ 中预览 ｜ 右队列」三栏布局（`index.tsx`, `TaskQueuePanel.tsx`）**：
  - `DigitalHumanPage` 统一 6 大模式（5 个经典模式 + `full-drive` 全驱向导）为 `xl:grid-cols-12` 响应栅格：左侧参数表单收窄为 `xl:col-span-4`（减少横向挤压、提升同屏可视信息密度），右侧 `xl:col-span-8` 粘性挂载 `TaskQueuePanel`。
  - `TaskQueuePanel` 新增 `layout?: 'split' | 'stacked'` 开关（数字人台默认 `split`，保留 `stacked` 向后兼容），桌面端（`>=lg`）内部拆分为 `lg:col-span-6 + lg:col-span-6`（等高 `600px`，左侧 **数字人成片实时预览台** 适配竖/横屏完整视口，右侧 **实时分段采样队列** 独立纵向滚动）；零重启热切上线，不中断运行中的任务。
- **[UI][Polish] 窄栏表单适配优化（`ClassicFormsA.tsx`, `ClassicFormsB.tsx`, `MotionTemplatePicker.tsx`, `FullDriveWizard.tsx`, `FullDriveStep1/2/3.tsx`）**：
  - 收紧卡片内边距与表单列距，`MotionTemplatePicker` 与 `FullDriveStep1` 调整为 2 列滚动网格（高 `440px`），`FullDriveStep3` 与语音选择器适配 1/3 栏宽，保障 `1440px`/`1728px` 与亮/暗双色均无横向溢出与按钮折行。

## [1.5.1] - 2026-12-18

### 活体数字人引擎 4K 姿态提取管道死锁修复与启停僵尸显存治理（Hotfix）
- **[P0][AI Engine] 根治 `ffmpeg` 64KB `stderr` 管道缓冲区双向死锁（`wan22_pose_helper.py`, `wan22_s2v_engine.py`）**：
  - 将 `_write_rgb_mp4` 与 `_mux_video_audio` 的 `ffmpeg` 参数补齐 `-loglevel error -nostats`，并将 `stderr` 由 `subprocess.PIPE` 改为 `tempfile.TemporaryFile()`，彻底消除 4K/长视频裸流写入时与 `ffmpeg` 进度输出相互阻塞导致的 35 分钟 `context deadline exceeded`；同步改为逐帧流式写入、`wait(timeout)` 防挂死与原子临时文件替换（`.tmp.<pid>.mp4 -> os.replace`）。
- **[P1][AI Engine] 姿态提取 4K 缩放、内容哈希缓存与长音频帧数扩展（`wan22_pose_helper.py`）**：
  - `prepare_pose_video` 入口将超大图等比缩放至长边 `<= 832px`（偶数对齐，匹配 `Wan2.2-S2V` `480p` 推理画幅，显存与管道流量降低约 10 倍）；缓存键改用文件字节内容 SHA-256（跨随机临时路径二次命中 `0.29s`）；循环帧上限由 `320` 提升至 `1200`（支持至 75s 连续姿态驱动）。
- **[P0][Ops] 加固 `opc-avatar` 启停生命周期（`opc-avatar.service`, `start_opc_avatar.sh`）**：
  - 停服与重启前先 `SIGTERM` 等待 2s 后升级 `SIGKILL (-9)` 清理残留 `uvicorn --port 29132` 与 `pose_cache` 子进程（不干扰其余音频侧车），彻底避免异常重启后旧进程霸占 NPU 3 显存触发 OOM。

## [1.5.0] - 2026-12-18

### 全身动作数字人引擎 `Wan2.2-S2V-14B + LightX2V` 旗舰升级与 16 形象库上线
- **[AI Engine] 底座引擎升级为 `Wan2.2-S2V-14B + LightX2V` 6 步蒸馏 + 可选 ONNX 姿态驱动（NPU 3 `:29132`）**：
  - 针对 Kunpeng CPU BF16 软件模拟耗时瓶颈，新增 `_CachedT5Proxy` + `/tmp/t5_cache/*.pt` 磁盘/内存双层提示词缓存，预设景别提示词启动预热与 `blocks[:24]` 临时换出机制，单条 5s 480p@16fps 全身/半身口播压缩至 ~101s（动态提示词 ~143s、姿态驱动 ~145s），NPU 3 峰值显存稳定 `39.02 GB` 零 OOM，`av_diff = 0.000s`；与 `Ditto 6DoF Full-Head` 实现显存互斥热切换。
- **[Backend] 全栈路由、景别与骨架动作模板打通（`srvor/avatar_engine.go`, `handlers_avatar_audio/*`, `handlers_core/*`）**：
  - `AvatarGenerateRequest` 与 `08 数字人` 模式 1/2/5/6 及断点重试全面升级默认引擎 `wan22_s2v`（16fps / 480p 稳态 + 可选 Media-Worker 超分至 720p/1080p/2K），向后兼容历史 `echomimic_v3` 别名；
  - 全链路透传景别参数 `framing`（`full_body` / `half_body` / `portrait`）与可选 `motion_template_id`（优先读取 `motion_templates.json` `source_video_path` 与数据库源视频作为 `PoseVideo`）；更新系统中心节点与工作流目录名称为 `Wan2.2-S2V-14B 全身数字人引擎`。
- **[Frontend & Assets] 16 位公共形象库与数字人交互升级（`pages/digital-human/*`）**：
  - `assets/characters/avatars.json` 扩充至 16 位（`AVT-001`~`AVT-016`，覆盖全身/半身/特写三种景别），新增 `全部/全身/半身/特写` 筛选、卡片景别角标及自动景别同步；
  - 全驱向导、文字口播与长音频表单切换为 `Wan2.2-S2V-14B` 与 `Ditto 6DoF`，新增动作预设提示词芯片与支持缩略图及视频预览的 `MotionTemplatePicker`。

## [1.4.2] - 2026-12-18

### 历史任务永久媒体签名修复（Digital Human & Preview Hotfix）
- **[P0] 彻底修复 6 小时 `/media/s/` 临时直链过期导致视频无法加载（`handlers_core/tasks.go`, `TaskQueuePanel.tsx`, `TaskMediaPreview.tsx`）**：
  - 后端 `sanitizeResultPayload`（列表与详情接口统一调用）自动剥离内部 `abs_path`，并将 `result_payload` 中过期的 `/media/s/` 链接重写为绑定 `output_asset_id` 的永久 `/api/v1/assets/{id}/download?inline=1`；
  - 前端数字人队列与通用任务预览组件优先解析 `task.output_url` 与永久资产直链，确保既有全量成片永久可播放。

## [1.4.1] - 2026-12-17

### 克隆音色试听免鉴权秒播与声纹音域展示修复（UBUG-021 Hotfix）
- **[P0] 克隆音色签发 24h 免鉴权 `/media/s/` 签名直链秒播（`handlers_avatar_audio/voices_handlers.go`）**：新增 `buildVoiceSampleURL`，核实本地样音文件存在后复用 `Storage.SignPublicURL` 签发同源 24h 免鉴权 `/media/s/{token}/{filename}` 直链（`handleListVoices` 联表 `media_assets` 兜底样本路径，`handleCloneVoice` 统一签发），彻底消除浏览器 `<audio>` / `VoiceAuditionButton` / 下载直链 HTTP 401 与 12s TTS 回退。
- **[P1] 声纹音域特征补齐**：新增 `enrichClonedVoicePitchAndDesc`，当上游未回填 `pitch_label`/`f0_median_hz` 时从 `meta["voice"]` 自动补齐，缺省描述默认填充 `声纹音域：{pitch_label}`，新增专项单测覆盖无 Auth HTTP 200 & Range 206。

## [1.4.0] - 2026-12-17

### 开源活体数字人双引擎旗舰架构升级与全站 21 模块成品呈现 0 死角闭环（Living Avatar Engine & Full Delivery Views）
- **[Feature] 接入开源活体旗舰 `EchoMimicV3-Flash-Pro` + `Ditto 6DoF Full-Head` 微服务（`:29132`）**：
  - 底座配置与客户端：`config/config.go` 与 `deploy/.env.example` 新增 `OPC_AVATAR_ENGINE_URL`（默认 `http://127.0.0.1:29132`）；新建 `srvor/avatar_engine.go` 实现 `GenerateLivingAvatar`（支持 `echomimic_v3` / `ditto_fullhead`，透传 `X-Avatar-Engine`/`X-Avatar-Elapsed-Ms`/`X-Avatar-Duration`）与 `AvatarEngineHealth`；
  - 08 数字人全线重构（`handlers_avatar_audio/dh_living_avatar.go` 及模式 1/2/5/6 与重试执行器）：单图口播、长音频分段（`<=45s` 内置跨窗无缝续接、`>45s` 30s 大段末帧续接）、高清固定镜头（`720p`）与本地全驱默认升级为 `EchoMimicV3-Flash-Pro` 活体半身手势引擎（支持自然头动、眨眼、肩胸呼吸、手势律动与 0 乱码精准口型），旧 `ditto_liveportrait` 自动升级映射至 `ditto_fullhead` 6DoF 全头驱动，支持服务不可用时优雅回退；前端同步切换三档引擎选择并默认 `echomimic_v3`。
- **[Feature] 系统中心纳入活体引擎实时健康探活**：`srvor/client.go` 与 `handlers_core/{telemetry_host.go,system_catalog.go}` 纳入 `avatar_engine`（`EchoMimicV3 活体数字人引擎`）探活、工作流与插件状态，实时反映全链路算力健康。
- **[UX / Closure] `UBUG-019` / `UBUG-020` 全站 21 模块成品呈现 0 死角补齐（`DV-01`~`DV-05`）**：
  - `02 短视频运营` 新增持久化历史成片队列（`<video>` 预览、一键回填发布、鉴权下载、内联删）与发布任务卡预览下载，同步清理 `06 口播剪辑` 队列串流污染；
  - `13 素材库` 新增「音频资产」第 4 Tab 与音频卡片试听/下载/弹窗，修复音频分片上传误标 `video`；
  - `12 角色库视频模板库` 补齐异步白模任务进度队列与完成后自动刷新；`10 语音实验室`（方言/变声/分离/STT）与 `09 音乐扒谱` 全面补齐历史成品持久化，切 Tab/刷新永不蒸发；`08 数字人` 补全预览 URL 兜底与 Bearer 鉴权下载；新增统一 `TaskMediaPreview.tsx`。

## [1.3.2] - 2026-12-17

### 实弹验收最后 3 P0 + 2 P1 + 4 P2 彻底清零（Final E2E Closure & Polish）
- **[P0-1] 19 短剧复刻本地视频拆解防 126K 上下文撑爆**：`handlers_clip_ops/drama_worker.go` 新增递归 `stripBase64ForPrompt` 与 16KB UTF-8 安全上限 `serializeUnderstandForPrompt`，同步剥离归档 `history_reports` 中的大体积 base64，彻底杜绝 LLM 上下文溢出。
- **[P0-2] 16 视频复刻白模动作迁移 `flexString` 兼容修复 HTTP 400**：`handlers_clip_ops/video_replica_white.go` 将 `ConsistencyStrength`/`Quality` 升级为 `flexString`，无缝兼容前端数字/字符串/空值入参并完整落库。
- **[P0-3] 16 视频复刻原视频单人替换双纯色黑/白差分精确 Alpha 蓝人遮罩**：`handlers_clip_ops/video_replica_overlay.go` 依据 `#000000`/`#FFFFFF` 双纯色背景差分恒等式亚像素精确还原前景 Alpha 并合成高辨识科技蓝遮罩与亮青轮廓，诚实计算 `mask_confidence`/`foreground_ratio`（失败归 0 绝不硬编码）。
- **[P1] 03 智能图片切多图编辑自动清理不兼容 LoRA & 02 短视频运营发布包对齐**：`image-gen` 存在参考图或切引擎时自动高亮 `Qwen-Edit-2511` 并清理不兼容 `t2i` LoRA；短视频运营发布包 ZIP 对齐后端真实导出路由。
- **[P2] 全局 Toast 右下角避让、导演台防透字、分镜导出解包与签名直链 `HEAD` 支持**：`GlobalTaskToasts` 移至右下角非侵入区（同屏上限 2 条）；`DirectorConsoleTab` 吸底栏加实色下裙防透字；`ScriptViewer` 导出 JSON 自动解包信封；`router.go` 与 `handlers_core/routes.go` 补全 `HEAD /media/s/{token}/{filename}` 与 `HEAD /api/v1/assets/{id}/download` 200 OK 支持。

## [1.3.1] - 2026-12-17

### 增量安全加固、ABC 乐谱纯音乐零人声与 Round 2 体验精修（Security, Pure-Instrumental ABC & UX Polish）
- **[P0] 09 音乐纯音乐模式两阶段 ABC 声部静音化（`UBUG-017` 彻底根治）**：`srvor/audio_music.go` 新增 `PlanMusic`（`/v1/music/plan`）；`music_abc_instrumental.go` 实现 `convertABCToPureInstrumental` 精准解析 `M:`/`L:` 拍数、剥离 `w:`/`W:` 歌词与人声段落注释、将 `V: Vocal` 旋律无损移交 `V: Ins` 并强制清空全部人声声部音符（仅留等拍休止与和弦），外置 `abc` 强制 `cot="full"`，同时移除阻塞超时的 `separate-vocals` 重跑。
- **[P0] 文件上传严格白名单与防同源 Stored XSS（`R2-NEW-01`）**：`handlers_core/uploads.go` 在直传/分片初始化/合并全入口执行严格扩展名白名单校验（拦截 `.exe/.html/.svg/.js/.sh` 等返回 HTTP 400）；`assets_io.go` 与 `static_output.go` 全量注入 `X-Content-Type-Options: nosniff`，`?inline=1` 仅放行安全媒体 MIME 白名单，非安全类型强转 `application/octet-stream` + `attachment`。
- **[P0/P1] 11 视频高清放大确认门禁与 `keep_fps` 全链路透传（`R2-NEW-02` / `R2-GAP-02`）**：后端 `video_hd.go` 强制校验 `confirm_upscale: true`（未确认返 HTTP 400）并将 `keep_fps` 透传至 `media-worker` `scene_upscale.py` 真实生效；前端 `UpscaleForm.tsx` 补齐提交前显式确认勾选框与 2K 档位诚实描述。
- **[P0/P1] Round 2 交互与数据对齐精修**：`21 会员中心` 对齐后端 `daily_trend`/`module_breakdown` 真实渲染 7 日趋势与模块分布图；`15 视频分析动作库` 与 `12 角色库视频模板库` 补齐封面、高清弹窗播放与已审实心绿标；`15 动作复刻` 诚实标注本地/外部引擎；`03 图片生成` 归一化 `@` 浮层相对路径根治灰框并消除底部创作坞漏缝；`GlobalTaskCenter` 监听 `opc:tasks-changed` 消除提交 600ms 瞬态空窗。

## [1.3.0] - 2026-12-17

### 全站 21 模块深度闭环、6 大资料库真实资产包与 UBUG-001~018 清零（Full-Stack Completeness & Quality Release）
- **[P0/P1] 全站 21 模块假实现/断链/安全修复与 `UBUG-001`~`UBUG-018` 全量闭环**：
  - 后端补齐真实剪辑渲染/多机位/版本恢复、短视频运营后台定时调度、PDF/Office 文本提取（`media-worker/src/doc_extract.py`）、时序深度提取（`media-worker/src/depth_ops.py`）、精准裁切拼接静音对齐（`media-worker/src/edit_render.py`）、全模块断点重试分发器与公共资产 `builtin` 禁删保护；
  - 前端修复全站失效链接/菜单跳转（含左下角「账号设置」直达安全与密码页）、新增全局任务中心/悬浮提醒、素材库统一选择与大图预览、内联删除确认、AI 歌词生成面板、音频试听按钮与 `Escape` 统一关闭弹窗。
- **[P0] 音乐创作纯音乐零人声与 25Hz 时长精准校准（`UBUG-017`）**：`music_handlers.go`/`music_instrumental.go` 彻底净化纯音乐曲风与歌词（强制 `[Instrumental]`、清理 Markdown 与人声词）、校准 `duration_sec*25+75` 令牌换算与 `cot` 归一，成曲后执行人声分离 RMS 声学质检并自动二次零人声兜底重跑。
- **[P0] 数字人零鬼画符乱码文字与毫秒级音画口型对齐（`UBUG-018`）**：默认走 `media-worker` 毫秒级纯净底片驱动 Ditto LivePortrait，杜绝 H3 乱画假字幕与口型打架；显式动作时间轴模式强制闭口无字 Prompt 约束并经 `ConcatVideo` 精确 `trim_durations` 静音对齐；前端新增主播性别与音色智能匹配及提交前「形象·音色·文案」核对摘要。
- **[Assets] 6 大缺失资料库真实资产包 100% 补齐与解析对齐**：
  - 44 张影棚实拍姿态参考图（`output/poses/pose_struct_001~044.png` + `pose_structures.json`，清零旧 `svg_path`）；
  - 6 套真实动作视频模板（`output/motion_templates/{src,wm,depth,thumb}_01~06`，12 条 `approved` 公共白模/深度模板）；
  - 8 张短视频运营 9:16 竖屏封面（`output/short_ops/`）、8 张导演标杆作品 16:9 海报（`output/director_works/`）、6 套示范导演包（`director_packs.json`）及 8 条 48kHz 规范预置音色样音（`output/voices/preset_01~08.mp3` + `preset_voices.json`）。
- **[Brand] 全系统彻底清除 `KUNGONG` 与「创业谷」字样（`UBUG-016`）**：全仓代码、资产、前端构建产物、生产 `.env` 展示文案与数据库存量展示记录均实现 0 处 `KUNGONG` / 0 处「创业谷」透出，算力状态统一展示为「本地算力在线」。

## [1.2.0] - 2026-12-17

### 品牌更名「OPC工作站」与全模型契约/失败重试根治（Brand Rename & Core Hardening）
- **[Brand] 全站品牌更名为「OPC工作站」且 0 处旧名残留**：全面替换前端（`index.html`、`AuthContext.tsx` 及全部页面文案）、后端（默认 `BRAND_NAME`、迁移、路由、文案与单测）、`media-worker`、`assets/catalog/*.json` 及 `deploy/` 模板中的旧品牌名，同步清理生产环境 `.env` 与数据库存量记录。
- **[P0] 根治 `MiniMax-H3` 全参数底层源码契约（彻底消灭非 Turbo 500）**：依据 KUNGONG 底层推理源码校准 `backend/internal/srvor/video.go` 与全部视觉/导演/360°/数字人入口：非 Turbo 模式归一化 `sampler_mode` 为 `"res_multistep"` / `"euler"`（彻底消灭 `"default"`）、默认 `flow_shift=12.0`、`audio_flow_shift=3.0`；Turbo 模式严格省略 `sampler_mode` 并锁死 `fl2v_turbo4 (5/6/3)` 与 `ref2v_turbo8 (9/6/3)`；强制 `fps=24`、`duration∈[4,15]` 与 `short_edge` 32px 对齐画布换算；数字人文字口播参考音频增加时长边界保护。
- **[P0] 根治 `SQLSTATE 22001` 与任务状态假死**：新增幂等迁移 `backend/migrations/002_widen_task_stage.sql` 将 `generation_tasks.stage` 从 `VARCHAR(120)` 升级为 `TEXT`，同时在 `queue/manager.go` 底层增加 `TruncateRunes` 保护与 `failTaskSafe` 固定短 `stage` 写入，彻底避免超长报错写库失败导致任务永久卡死。
- **[P0] 修复 `06 口播模板剪辑` 422 与 RMBG 双路径**：`clip_render.go`（及 `short_ops_render_publish.go`）保证 `subtitles` 永不序列化为 `null`（空数组 `[]`）、消除 `rmbg_endpoint` 重复拼接 `/v1/image/rmbg`、兼容 `eyebrow`→`hero_eyebrow` 与 `points`→`cards` 持久化。
- **[P0] 全模块真实断点重试与失败原因全量透传**：`queue/manager.go` 新增模块级 `RegisterRetryHandler`/`DispatchRetry`，打通 `POST /api/v1/tasks/{id}/retry` 真重跑（覆盖 `orbit_360`/`image`/`video`/`upscale`/`clip`/`replica`/`music`）；后端全列表接口与 SSE 完整透传 `error_message`，前端 `TaskProgressCard` 与全部 10 个任务队列页在失败态以醒目语义告警条完整展示报错（支持展开/复制与重试防连点反馈）。

## [1.1.0] - 2026-12-17

### 全站实时体验与性能全面优化（Performance, Realtime UX & E2E Round 1 Fixes）
- **[P0] 同步 LLM 极速响应优化（30–85s → 3–8s）**：`backend/internal/srvor` 新增本机 `ChatTemplateKwargs`/`DisableThinking`（向本机 `qwen3.8-27b` 注入 `chat_template_kwargs: {"enable_thinking": false}`），全面覆盖 `07 导演分镜`、`03 电商文案整理`、`04 视频写作`、`02 微信客服`、`06 剪辑分析`、`08 外语翻译`、`09 音乐曲风整理` 与 `19 短剧拆解`，同时保留 `01 AI 智能助手` 深度思考链展示。
- **[P0] 全站 SSE 零竞态推流与前端双保险轮询**：后端 `sse/broker.go` 先确认 Redis/内存订阅就绪再输出响应头，`queue/manager.go` 广播补齐 `module`/`output_url`/`result_payload` 并加固全部 15 个异步 worker panic 恢复与取消安全写库；前端新增认证事件总线、`SseClient` 登录后即时重连、通用 `useActiveTaskPolling` (2s) 与 `useAuthRefresh`，覆盖全站 21 模块。
- **[P0] 修复 `01 AI 智能助手` 首条流式空白、`04 MiniMax-H3 ref2v_turbo8` 9-sigma 契约与 `06 口播模板剪辑` 孤岛刷新**：新建会话流式期跳过 `listMessages` 覆写；前后端统一将 `ref2v_turbo8` 步数校准为 `9`（`flow_shift=6, audio_flow_shift=3`）且 `t2va` 默认标准 25 步；口播模板剪辑接入任务队列轮询、SSE 与成片 `<video>` 播放下载。
- **[P1] 全站图片按需缩略图持久化缓存（`?thumb=1`）与本地 <1ms 图片探测**：新增纯 Go `storage/thumbnail.go`（`≤480px` JPEG Q82 持久化缓存）与 `storage/image_dim.go`（跳过 `media-worker /probe` 往返），`/output/*` 与 `/api/v1/assets/{id}/download` 全面支持 `?thumb=1`，前端 `mediaUrl.ts` 列表走缩略图、预览/下载走原图；同步完成宿主机 `abs_path` 全仓脱敏。
- **[P1/P2] 真实数据呈现与交互细节打磨**：清除 `19 短剧复刻工坊`、`16 视频复刻`、`20 系统中心` 假数据占位；修复 `11 视频高清` 验收原片流与 `sub_mode` 分辨率识别；`GlobalVoiceFab` 默认贴边收起避让操作按钮；`05 360°商品展示` 无损 FFmpeg `-an` 剥离杂音轨真静音；`13 素材库` 弹窗支持 `Escape` 关闭，`02 微信客服` 规则删除直发 `DELETE` 生效。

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
