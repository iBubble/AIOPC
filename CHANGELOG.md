# 更新日志（CHANGELOG）

本项目遵循语义化版本规范，所有关键工程变更均在此记录。

## [2.0.57] - 2027-01-02

### 导演台与宫格精修升级 16 步全稠密默认均衡（保留 21 步极致保留双档）并暂缓二期内核补丁
- **[A/B Benchmark Basis] 零内核改动 6 组控制变量实测定界（[patch_a_stage0_benchmark_report.md](file:///Users/gemini/.gemini/antigravity/brain/73413aed-1b7b-4f21-9a11-ca3caef36b60/patch_a_stage0_benchmark_report.md)）**：
  - 实证 `quality="high"`（`R=0.04`）在 `21` 步下 `0` 缓存命中且产物 MD5 一致、`12` 步（`G6_12_max`）跌破锐度底线、`balanced` 轻缓存虽更快但在快速抬手处现轻微虚糊；确认 **`16` 步 + `anti_liquify="max"`（`G3_16_max`）** 为零改动宿主机下的最优无损甜点档（DiT `112.0s → 81.0s` `-27.7%`，引擎净耗时 `126.37s → 94.82s` `-25.0%`，人脸与五指细节清晰过关）。因此同意暂缓重启 `srvor-h3-video` 挂载 `Patch A v2`。
- **[Backend Dual-Preset Upgrade & Tests] 导演台 `DIRECTOR_CINEMA_16` 与宫格 `cinema_16` 升级及向后兼容（[video_director.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_director.go)、[video_grid.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_grid.go)、[video_grid_segment_ops.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_grid_segment_ops.go)、[video_fast_v2_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_fast_v2_test.go)、[grid_mask_v2_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_mask_v2_test.go)）**：
  - `allowedDirectorWorkflows` 与默认工作流升级为 `DIRECTOR_CINEMA_16`（`16` 步 `res_multistep`、`flow_shift=12.0`、`audio_flow_shift=3.0`、`anti_liquify="max"`、`short_edge=768`），完整保留 `DIRECTOR_CINEMA_21`（`21` 步）兼容性。
  - `resolveGridQualitySettings` 默认及 `cinema_16` 升级为 `16` 步且强制锁定 `anti_liquify="max"`，显式 `cinema_21` 保留 `21` 步且支持 `max`/`balanced`；补充 `TestResolveGridQualitySettings16And21DualPresets` 与 `DIRECTOR_CINEMA_21` 兼容单测。
- **[Frontend Dual-Option UI Sync] 前端默认预设与双档选择器对齐（[typesDirector.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/typesDirector.ts)、[constantsDirector.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/constantsDirector.ts)、[video-gen/index.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/index.tsx)、[DirectorAdvancedPanel.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/DirectorAdvancedPanel.tsx)、[types.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/types.ts)、[GridStoryboardDrawer.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/GridStoryboardDrawer.tsx)、[GridStoryboardTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/GridStoryboardTab.tsx)、[system-center/constants.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/system-center/constants.ts)）**：
  - 导演台与宫格分镜拆格器默认预设升级为 `16 步全稠密均衡`，保留 `21 步极致保留` 选项联动；`cinema_16` 锁定 `max` 防液化保护，`cinema_21` 保持手动微调解锁。
- **[Verification, Guard & Production Rollout]**：`go vet ./...`、`handlers_visual` `-race`（29.347s PASS）、ARM64 交叉编译及前端 `typecheck && build`（2027 modules）全通过；对在途任务 `tsk_b484b4ed-afc` 执行 `online_task_guard.sh pause` 快照保护后通过 [deploy_kungong.sh](file:///Users/gemini/Projects/Own/OPC/deploy/deploy_kungong.sh) 原子上线至 `/mnt/data/opc/frontend-releases/20270102_170826`（`opc-backend` PID `560566`、`opc-media` PID `559510`），核验该任务自动恢复续跑第 `2/2` 段，并完成公网 `https://opc.liukun.com` 导演台与宫格弹窗双档 UI 实机复验。

## [2.0.56] - 2027-01-02

### 登录页手机验证码密码找回功能
- **[Backend Multi-Scene SMS & Password Reset] 短信验证码多场景隔离与重置密码接口（[landui.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/sms/landui.go)、[config.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/config/config.go)、[service.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/sms/service.go)、[auth_sms.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_core/auth_sms.go)、[auth_password_reset.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_core/auth_password_reset.go)、[routes.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_core/routes.go)、[API_SPEC.md](file:///Users/gemini/Projects/Own/OPC/docs/API_SPEC.md)）**：
  - `sms.Service` 新增 `SceneRegister`（`opc:sms:reg`）与 `SceneResetPassword`（`opc:sms:reset`）隔离前缀、`SendCode`/`VerifyCode`/`SendResetPasswordCode`/`VerifyResetPasswordCode` 及可选独立模板变量 `SMS_RESET_TEMPLATE_CODE`（默认回退 `SMS_TEMPLATE_CODE`），保持跨场景共享单 IP 小时限流。
  - 扩展 `GET /api/v1/auth/sms/captcha?scene=...` 与 `POST /api/v1/auth/sms/send` 支持 `reset_password` 场景（不受开放注册开关限制，先核验并消费人机图形码再校验绑定手机号存在且处于 `active` 状态）。
  - 新增免鉴权接口 `POST /api/v1/auth/password/reset`，遵循静态策略校验先行（8–128 位含大小写字母与数字 + 确认密码一致）再单次消费短信码，事务内更新密码哈希、递增 `session_version` 并吊销历史会话及清理认证 Cookie。
- **[Frontend Password Recovery Flow] 登录页与弹窗找回密码闭环（[AuthContext.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/contexts/AuthContext.tsx)、[SmsCaptchaModal.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/SmsCaptchaModal.tsx)、[useAuthForm.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/useAuthForm.ts)、[ResetPasswordFields.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/ResetPasswordFields.tsx)、[AuthFormPanel.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/AuthFormPanel.tsx)、[AuthModal.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/AuthModal.tsx)）**：
  - 登录表单密码栏右侧新增「忘记密码？」入口，支持切换「通过手机验证码找回密码」视图，分场景冷却倒计时并自动带入已输入的 11 位手机号；重置成功后自动切换回登录页签、预填手机号并提示使用新密码登录，兼容独立登录页（`page`）与双主题全局弹窗（`modal`）。
- **[Verification & Production Rollout]**：后端 `go vet ./...`、`internal/sms`（4/4 `-race`）与 `internal/api/v1/handlers_core`（26/26 `-race`）、ARM64 交叉编译及前端 `npm run typecheck && npm run build`（2027 modules）全部通过；6 表巡检在途任务与重复非空手机号均为 `0` 后通过 [deploy_kungong.sh](file:///Users/gemini/Projects/Own/OPC/deploy/deploy_kungong.sh) 原子上线至 `/mnt/data/opc/frontend-releases/20270102_160403`（`opc-backend` PID `3610997`、`opc-media` PID `3607358`），远端 bundle（`index-BkRFhP1J.js`）关键字与公网 `/login`、`/healthz`、`/api/v1/public/bootstrap`（HTTP 200）、`/api/v1/auth/sms/captcha?scene=reset_password`（HTTP 200 PNG）及错码防穿透校验（HTTP 400）复验全部通过。

## [2.0.55] - 2027-01-02

### 侧边栏导航分组与模块命名调整
- **[Director Storyboard Rename & Regroup] 「导演分镜系统」更名并迁入「视觉视频工坊」（[moduleCatalogA.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/routes/moduleCatalogA.ts)、[index.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/director-storyboard/index.tsx)、[rbac_front_menus.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/security/rbac_front_menus.go)、[rbac_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/security/rbac_test.go)、[system.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_core/system.go)）**：
  - 将模块 `07`（`/director-storyboard`）展示名称由「AI影视导演分镜系统」/「AI 影视导演分镜系统」统一更名为「导演分镜系统」，并从「智能中枢」迁至「视觉视频工坊」下「360度商品展示」之后、「视频高清处理」正上方（`menu:director-storyboard` `SortOrder: 360`，保留 `slug`、路由与权限码不变）。
- **[Prompt Library Regroup] 「提示词库」归入「资产与系统」分组并置于「素材库」下方（[moduleCatalogA.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/routes/moduleCatalogA.ts)、[moduleCatalogB.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/routes/moduleCatalogB.ts)、[rbac_front_menus.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/security/rbac_front_menus.go)、[rbac_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/security/rbac_test.go)、[system.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_core/system.go)）**：
  - 将模块 `18`（`/prompt-library`）从「智能中枢」迁移至「资产与系统」分组下「素材库」与「历史项目」之间（`menu:prompt-library` `SortOrder: 475`，保留 `defaultSidebarVisible: false`、`managedInAdmin: true` 及 `defaultExcludedCreatorMenus` 规则不变），并同步更新系统能力矩阵模块归属。
- **[Verification & Production Rollout]**：前端 `typecheck && build`（2026 modules）与后端 `go vet ./...` 及 `internal/security`（11 passed，含 `TestFrontMenuDirectorStoryboardPlacement` 与 `TestFrontMenuPromptLibraryPlacement`）、`internal/db`（4 passed）、`internal/api/v1/handlers_core`（25 passed）`-race` 单测全绿通过；6 表巡检在途任务均为 `0` 后通过 [deploy_kungong.sh](file:///Users/gemini/Projects/Own/OPC/deploy/deploy_kungong.sh) 原子上线至 `/mnt/data/opc/frontend-releases/20270102_143800`（`opc-backend` PID `2096485`、`opc-media` PID `2092615`），远端 bundle 校验、PostgreSQL `permissions` 字典与公网 `/`、`/healthz`、`/api/v1/public/bootstrap`（HTTP 200）复验全部通过。

## [2.0.54] - 2027-01-02

### 实测残留微修与单图 Turbo 8 步均衡解锁
- **[Template Copy Cleanup] 口播模板与系统目录文案全面去同质化并支持老库幂等清洗（[talking_templates.json](file:///Users/gemini/Projects/Own/OPC/assets/templates/talking_templates.json)、[seed.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/db/seed.go)、[seed_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/db/seed_test.go)、[system_catalog.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_core/system_catalog.go)、[assets_catalogs_a.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_admin/assets_catalogs_a.go)、[presets.py](file:///Users/gemini/Projects/Own/OPC/media-worker/src/templates/presets.py)、[presets_catalog.py](file:///Users/gemini/Projects/Own/OPC/media-worker/src/templates/presets_catalog.py)、[glass_orbit.py](file:///Users/gemini/Projects/Own/OPC/media-worker/src/templates/glass_orbit.py)、[overlays.py](file:///Users/gemini/Projects/Own/OPC/media-worker/src/templates/overlays.py)）**：
  - 保留 `glass_star_orbit` / `glass-orbit-presenter` / `tpl_glass_star` 技术标识符 100% 向后兼容，统一将前端可见名称与目录文案更新为「流光环绕口播」，并在 `seedBuiltinTalkingTemplates` 追加仅针对未改名历史默认行的幂等 `UPDATE` 清洗。
- **[Avatar Copy Cleanup] 数字人页面清理历史品牌词残留（[index.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/digital-human/index.tsx)、[FullDriveWizard.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/digital-human/FullDriveWizard.tsx)）**：
  - 将页面副标题与组件注释统一为「全驱数字人三步向导」。
- **[Smart Video `fl2va` Turbo 8 Unlock] 智能视频图生/首尾帧模式开放 `Turbo 8 步均衡` 预设与复用映射（[constants.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/constants.ts)、[SmartVideoTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/SmartVideoTab.tsx)）**：
  - 开放 `fl2va` 模式选择 `Turbo 8 步均衡`，提交时动态映射 `turbo_mode: 'fl2v_turbo8'`（`ref2va` 仍保持 `'ref2v_turbo8'`），并在任务复用 `handleReuseTask` 同步识别 `fl2v_turbo8`。
- **[Verification & Production Rollout]**：Go 5 个关联包 `-race` 测试与 ARM64 交叉编译、`media-worker pytest`（45 passed）及前端 `typecheck && build` 全通过；在途巡检 `ACTIVE_TOTAL=0` 后原子上线至 `20270102_123916`（`opc-backend` PID `6113`、`opc-media` PID `1577`），远端数据库 `talking_templates` 与公网 3 大页面实机复验均通过。

## [2.0.53] - 2027-01-02

### 全栈稳定性加固、算法提质（V1/V2 主力与 V3/V4 实机定界）、全驱/剪辑升级及文案去同质化
- **[NPU2 Pool & SRVOR Resilience] NPU 2 物理池合一与上游防泄漏（[slot_gate.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/srvor/slot_gate.go)、[npu_switch.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/srvor/npu_switch.go)、[image.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/srvor/image.go)、[video.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/srvor/video.go)）**：
  - 将共居 NPU 2 的 `z_image` 与 `h3_image` 合并为 `"npu2_image": 1` 共享池（保留 `qwen_edit(1)`/`avatar_engine`/`lipsync` 与 `EmitInferStatus`），`GenerateH3Image4K` 走 `doWithRetry` 支持 502/503 自动切卡，`switchMu` 改为响应 `ctx.Done()` 的通道互斥并复用 `httpClient`；异步下载强校验 `StatusCode >= 400` 防误写错误 JSON、轮询取消触发上游 `DELETE`/`/cancel` 回收算力，并移除缺失 LoRA（保留 11 项实装 PEFT 目录）。
- **[Video Quality V1+V2 & V3/V4 Hardware Gating] 视频连贯性主力上线与实机参数定界（[video_continuity_policy.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_continuity_policy.go)、[video_director.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_director.go)、[video_director_exec.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_director_exec.go)、[video_gen.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_gen.go)、[video_grid.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_grid.go)、[video_grid_segment_ops.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_grid_segment_ops.go)、[DirectorAdvancedPanel.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/DirectorAdvancedPanel.tsx)）**：
  - 落地 **V1** `ApplyMultiSegmentContinuityPolicy`（剥离前段中英文重启词与瞬时动作、仅透传持久外貌/光色锁并转写 `Established state`）接入导演台、宫格全段拼接与单段重生成，以及统一 `EncodeImageForVLM(..., 512, 85)` 供 VLM 缩图复用；
  - 落地 **V2** 导演台默认档升级 `DIRECTOR_CINEMA_21`（21 步 `res_multistep`、`flow_shift=12.0`、`audio_flow_shift=3.0`、`anti_liquify="max"`、`short_edge=768`），修复 `fl2v_turbo8` 降级、`SelfLift` 误切 `euler`，智能联动 `h3-realism-people`/`h3-locked-stab`，补齐 `effAudIDs` 与连续复用 `trimStartFrames=1`；
  - **V4 实机拦阻**：昇腾 910B `:29102` 实测 `guidance_scale`/`boundary_ratio`/`enable_frame_interpolation` 四组与基线字节级完全一致（MD5 `2feeeed04924d54bbc05ea52654e29f5`），严守不接入；
  - **V3 实机定界与防 500 闭环**：`media-worker` 放宽 `/internal/v1/video/extract-tail-clip` `tail_sec` 至 `1.0–5.0s`（默认 `2.2s`）并精确探测视频轨时长；导演台传 `TailSec: 2.2` 且 `< 2.0s` 自动降级静态尾帧 `fl2va`；因 3 组 NPU A/B 对照实测 `V1+V2` 第 0 帧 100% 锁帧清晰而 `V3`（`ref2va`）耗时增 `2.82x–4.52x` 且易跳切重影，将 V3 收归前端二期置灰区（保留 `tail_clip_inertia` 默认 `false` 兼容）。
- **[Concurrency, Security, Transparent PNG, Ecom 28-Step & Media Worker] 全栈并发、安全与侧车治本**：
  - 消除 [video_grid.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_grid.go) BGM 竞态、加固 [video_grid_segment_ops.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_grid_segment_ops.go) 队列纳管/重启解僵尸锁/`restitching` 版本防覆盖；修复 [video_ref_aspect.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_ref_aspect.go) `a < 65535` 透明 PNG 变黑底；电商套图落地 28 步、`sem=1`、`WithoutCancel`、项目互斥锁、Sync 退分及移除 8000 截断与纯色假图；360° 并发双底 RMBG 异步缓存与互斥防双跑；修复 5 项多租户越权/路径白名单/ZIP 炸弹防护；
  - [chromium_motion.py](file:///Users/gemini/Projects/Own/OPC/media-worker/src/chromium_motion.py) 修复 9:16 竖屏 3 倍拉伸与流式滑窗防 OOM（`Semaphore(2)`），[presets.py](file:///Users/gemini/Projects/Own/OPC/media-worker/src/templates/presets.py) 补齐扩展模板槽位；[clip_project_render.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_clip_ops/clip_project_render.go) 按 `clip_index` 合并 `face_track_meta`（`video_concat.py` 零改动）。
- **[Avatar Beat Engine, Smart Clip Sliding Window & Copywriting] 全驱节拍、高光选片、缓存与文案清洗**：
  - 全驱数字人升级 8 语种 4 级情感打分、防碰撞调度（`>=5s`/`>=12s`/`<=3s`）、`clips` 比例校准与失败降级，[FullDriveStep3.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/digital-human/FullDriveStep3.tsx) 内嵌原台词试听与间隔提示，扩展通道支持独立加密配音密钥；
  - 智能剪辑改 90 句滑窗枚举防断章 + 2-gram MMR 去重、放开 `translate-zh` 多语种、`clean_master` 纯 FFmpeg 快导；新增 `mtime` 目录缓存与有界内存封顶；前端解除 `location.state` 锁死并保留 `?tab=grid-storyboard` 弹窗、SSE 在线 `20s` 降频轮询、`⌘K` IME 保护与剪贴板兜底；[clip_templates.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_clip_ops/clip_templates.go) 等全站文案去同质化且 100% 保留既有 `id`/`aliases`。
- **[Verification & Production Rollout]**：全量 Go 17 测试包 `-race` 与 ARM64 交叉编译、`media-worker` `pytest -q`（45 passed）及前端 `typecheck && build` 全绿通过；发布前/后 5 表 `online_task_guard.sh` 均无在途中断任务，`deploy_kungong.sh` 原子上线至 `/mnt/data/opc/frontend-releases/20270102_055831`（`opc-backend` PID `3286845`、`opc-media` PID `3283808`），公网 `/healthz`、前端资源、鉴权与 24 并发压测均 HTTP 200。

## [2.0.52] - 2027-01-02

### 宫格分镜图多参考提速（3–4 倍）与实时出图缩略墙回显
- **[Backend Multi-Ref Grid Edit Speedup] 多图轻量化画布与精确采样步数管控（[grid_storyboard_stitch.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_stitch.go)、[grid_storyboard_gen.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_gen.go)、[grid_storyboard_ops.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_ops.go)、[image_edit.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/image_edit.go)、[video_ref_aspect.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_ref_aspect.go)）**：
  - 针对生产任务 `tsk_3f4bbabf-c7f` 实测暴露的 4 图满载 + 未传步数跑满 50 步 + 1344×768 DiT 20K Token 平方耗时瓶颈（`11.02s/it`、单次推理长达 `556.8s`）：
    1. 新增 `resolveCellSizeForGridEdit`，保留 `<=2` 图 `1344×768` 高清无变，在 `3–4` 图满载场景按同画幅缩放至高清轻量档（如 `1024×576`），消除 Token 耗时悬崖；
    2. 新增 `resolveGridQwenEditSteps`，明确传递 `num_inference_steps`（4 图/纠错重绘/18–25 宫格 `20` 步、3 图 `24` 步、`1–2` 图 `28` 步），全站 `image_edit` 与视频扩图同步设定 `24–28` 默认步数，彻底消灭隐式 50 步长耗；
    3. 将宫格首绘与 VLM 纠错重绘全部纳入 `attachVisualInferQueueHook`，并在触发纠错重绘时推进半格进度与写入 `retrying_shot_index` 提示。
- **[Backend Serial Slot & Timeout Guard] 单卡 NPU 串行槽位对齐（[slot_gate.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/srvor/slot_gate.go)、[client.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/srvor/client.go)）**：
  - 将 `"qwen_edit"` 池容量由 `2` 对齐为单卡实际吞吐 `1`，并发请求转由 FIFO 门控排队回报「排队中」位次；同步放宽 `httpClient` 超时至 `15` 分钟防止边缘中断。
- **[Frontend Real-Time Shot Preview Wall] 修复 `segmented` 同步漏判与队列卡片实时出图墙（[GridStoryboardTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/GridStoryboardTab.tsx)）**：
  - 修复仅在 `'running'` 时同步 `result_payload.shots` 的问题（兼容 `'segmented'`），并在 `TaskProgressCard` 内嵌实时出图 3 列缩略墙（支持直接点击放大与展示一致性精修中提示）。
- **[Tests]**：新增 [grid_storyboard_perf_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_perf_test.go) 与 [slot_gate_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/srvor/slot_gate_test.go) 用例，全量 `go vet ./... && go test -race -count=1 ./...`（17 包全 PASS）及 `npm run typecheck && npm run build` 通过。

## [2.0.51] - 2027-01-01

### 角色资源库与生图/生视频弹窗全面支持「上半身单人 / 全身」构图系列筛选
- **[Backend Series Facet Filtering] 姿态动作分类随构图系列精确联动（[characters_gallery.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/characters_gallery.go)、[char_gallery_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/char_gallery_test.go)）**：
  - `galleryFacetCollector.recordPose` 与 `queryReferenceGallery` 保持 `facets.pose_series` 全系列计数完整的同时，使 `facets.pose_categories` 仅聚合当前所选系列（如 `group=upper`）下的动作分类，避免切换至上半身后仍显示纯全身分类；新增 `group=upper` 回归测试验证返回数量与分类联动。
- **[Frontend Series Filter Pills] 角色资源库与六大资产库弹窗补齐构图系列筛选条（[CharacterCatalogView.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/character-lib/CharacterCatalogView.tsx)、[CharacterFilterBar.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/character-lib/CharacterFilterBar.tsx)、[AtMentionGalleryPanel.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/AtMentionGalleryPanel.tsx)）**：
  - 在「角色资源库 · 姿态库」与「图片/视频生成 · 角色库弹窗」的 5 视角切换下方新增「构图系列 / 系列（全部系列 / 全身单人・标准系 / 上半身单人等）」胶囊筛选并透传 `group` 参数，切换系列时自动重置动作分类为「全部动作」。

## [2.0.50] - 2027-01-01

### 试听按钮假报错根治与共享音色库全网扩容（26 → 125 条，全站 151+ 条）
- **[Frontend Audition Reliability] 彻底消除切换音色瞬间弹出“样音暂不可播”与失败残态问题（[VoiceAuditionButton.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/VoiceAuditionButton.tsx)、[AssetLibraryPicker.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/AssetLibraryPicker.tsx)）**：
  - 将音频清理从直接赋空 `el.src = ''`（会触发浏览器加载 HTML 并异步触发 `onerror` 假报错）改为先置空事件监听与递增播放序号，再调用 `el.pause(); el.removeAttribute('src'); el.load();` 安全卸载；
  - 新增 `playSeqRef` 异步回调序号守卫、`AbortError` 静默忽略、受损实例自动重建，以及主样音播放失败时自动回退至 `/api/v1/voices/{id}/sample` 重试机制。
- **[Shared Voice Library Expansion] 全网免费开源/高品质音色扩充 99 条（[shared_voices.json](file:///Users/gemini/Projects/Own/OPC/assets/catalog/shared_voices.json)、[voice_catalog_specs_kokoro.py](file:///Users/gemini/Projects/Own/OPC/scripts/voice_catalog_specs_kokoro.py)、[voice_catalog_specs_extra.py](file:///Users/gemini/Projects/Own/OPC/scripts/voice_catalog_specs_extra.py)、[gen_kokoro_extra.py](file:///Users/gemini/Projects/Own/OPC/scripts/gen_kokoro_extra.py)、[gen_edge_extra.py](file:///Users/gemini/Projects/Own/OPC/scripts/gen_edge_extra.py)、[expand_shared_voices.py](file:///Users/gemini/Projects/Own/OPC/scripts/expand_shared_voices.py)）**：
  - 引入 Apache 2.0 开源 `Kokoro-82M-v1.1-zh`（`sherpa-onnx`）50 条中文普通话精选音色（`shared_ext_27`–`shared_ext_76`，覆盖高亢少女/青春校园/品牌口播/知性职场/御姐悬疑/史诗旁白/纪录片男声等 28 女 + 22 男）与 Microsoft Edge Neural 49 条全球多语种/多地区音色（`shared_ext_77`–`shared_ext_125`，覆盖美/英/澳/加/新/港/爱/印英语、韩语、法/德/西/意/葡/俄及泰/越/印尼/马来/阿/印地语）；
  - 全部 125 条共享音色与 26 条系统预置共 151 个 MP3 样音本地落盘并通过 `afconvert` 声学时长与响度全量质检。
- **[Backend Concurrency Guard & Frontend Language Filters] 并发懒学习防重入与前端多语种筛选分组（[voice_synth_helper.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_avatar_audio/voice_synth_helper.go)、[voices_list_helpers.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_avatar_audio/voices_list_helpers.go)、[voiceCatalog.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/lib/voiceCatalog.ts)、[VoiceLibrarySelector.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/VoiceLibrarySelector.tsx)、[VoiceLibraryView.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/asset-lib/VoiceLibraryView.tsx)、[VoiceLibraryTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/voice-lab/VoiceLibraryTab.tsx)、[voice-lab/types.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/voice-lab/types.ts)）**：
  - 后端新增 `learnedCatalogVoiceLocks` 单 key 互斥锁与 double-check，防止并发首次调用同一未预热音色重复触发上游 `/v1/voices/learn`，并将 `kokoro_zh` 纳入 `external_shared` 分类识别；
  - 前端新增 `全语种 / 中文 / 英语 / 日韩 / 全球多语` 筛选与下拉框 4 大语种 `<optgroup>` 分组及实时计数；更新 [voices_catalog_music_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_avatar_audio/voices_catalog_music_test.go) 覆盖 125 共享音色与并发懒学习验证。

## [2.0.49] - 2027-01-01

### 360度商品展示（05）智能去背抠图、水平转盘轴向锁定与 8/28 步模型纠偏
- **[Backend RMBG Cutout & Stage Canvas Prep] 新增智能去背与展台画布预处理引擎（[product_360_prep.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/product_360_prep.go)、[product_360.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/product_360.go)、[retry_handlers.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/retry_handlers.go)）**：
  - 针对非透明底矩形实拍图（如 16:9 黑底图）原 `padImageToWhiteSquareWithDeps` 硬贴纯白画布导致黑色相片框与 2D 翻滚问题，新增三级画布管线 `prepareProduct360Canvas`：透明底自动保真提取 → 不透明图调用 `RMBG-1.4 (:29196/v1/image/rmbg)` `#000000`/`#FFFFFF` 双底差分还原 RGBA 并剔除微弱灰噪（`alpha < 0.04`）紧致裁剪居中至 78% 安全区 → 服务不可用时自适应边缘均匀色延展防黑框；
  - 校正 `obsidian_luxury`（「黑金轮廓光」）光影与画布底色映射至暗炭黑 `#14161A`，同时修正 `warm_gray`/`studio_white`/`soft_daylight`/`cool_tech` 展台背景色同步；新增 `ensureExactSquarePNG` 消除 180° 背面图二次白框套娃。
- **[Backend Y-Axis Orbit Prompt, NegativeGuard & FL2VA Alignment] 根除 `h3-bullet-time` 倾角先验与 `ref2va` 闪切（[product_360_ops.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/product_360_ops.go)、[system_catalog.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_core/system_catalog.go)）**：
  - 彻底移除 28 步挂载的 `h3-bullet-time` LoRA 及全档位 `bullet-time` 触发词，改用 `buildProduct360VideoPrompt` 明确锁定平视固定三脚架机位、水平转盘绕竖直 Y 轴单向连续顺/逆时针自转（四面依次展现防中途折返）与恒定角速度，并注入 `NegativePrompt` 抑制折返摆动、半圈旋转、2D 平面旋转、相机滚转、Dutch tilt 及画框边框；
  - 统一 4/8/28 步走严格首尾帧 `fl2va`（4 步维持 `fl2v_turbo4`，8 步均衡档底层升级为原生 16 步 `res_multistep` 无 LoRA 以规避实测确认的 `fl2v_turbo8` `euler` 折返/跳镜缺陷，28 步维持原生 28 步 `res_multistep`，常规单图直出跳过冗余背面图生成）；修正 180° 背面预测图补全 `qwen2511-multi-angles` 必需 `<sks> back view eye-level shot medium shot` 触发词，并在显式确认背面图时执行 `0°→180°` + `180°→360°` 双段 `fl2va` + FFmpeg 无缝拼接。
- **[Frontend Copy, Tests & Live NPU Frame Verification]（[Product360Form.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/product-360/Product360Form.tsx)、[testutil_v2_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/testutil_v2_test.go)、[product_360_fix_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/product_360_fix_test.go)）**：
  - 更新前端上传区智能去背与水平防倾斜提示；新增 6 项单元测试覆盖双底去背、降级延展、透明图免调 RMBG、无套娃、4/8/28 步参数/提示词/负向词与双段拼接闭环，并通过 `go vet ./...`、`go test -race`（`handlers_visual`/`handlers_core`/`srvor`）及 `npm run typecheck && npm run build`；同步以同款黑底汽车模型完成 4 步（`fl2v_turbo4`）/ 8 步（原生 16 步）/ 28 步（原生 28 步）真机 NPU 抽帧验收，三档均实现完整 360° 水平闭环旋转。

## [2.0.48] - 2027-01-01

### 宫格图生视频画幅纠偏、条件化人脸精修、VLM 关键帧视觉锁与扩图边带瑕疵根治
- **[Backend Grid Aspect Guard & Conditional FaceRefine] 宫格画幅自动识别与条件化五官精修引擎（[video_grid_prompt_guard.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_grid_prompt_guard.go)、[video_grid.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_grid.go)、[video_grid_segment_ops.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_grid_segment_ops.go)、[video_director_exec.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_director_exec.go)、[retry_handlers_ext.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/retry_handlers_ext.go)）**：
  - 针对生产任务 `tsk_42a882bb-441` 暴露的宽幅宫格变 `1:1`、人物突变与建筑图纸被画成人像眉毛/眼睛素描问题，新增 [video_grid_prompt_guard.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_grid_prompt_guard.go)：
    1. 拆格响应新增 `aspect_ratio`/`cell_width`/`cell_height` 实测推导；合成及断点重试入口调用 `reconcileGridComposeAspectRatio`，在用户未显式跨比例修改画幅时自动将误传 `1:1` 对齐回单格实际宽幅比例（`16:9`），杜绝盲目扩图；
    2. 彻底移除对每格无条件追加的 `, crisp facial details, natural skin texture, clear eyes`，改为仅在镜头明确为正面人脸特写/表情时追加安全保真词，并对 `architecture_or_object`/`hands_only`/`scenery`/`back_or_side_person` 自动注入防画人像素描、防人物特写切镜与黑白草图禁上色负向护栏（同步覆及导演台 [video_director_exec.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_director_exec.go)）；
    3. 新增 `analyzeGridShotsVisualContext` 调用本机 `Qwen3.8-27B` VLM 批量读取关键帧建立全片人物外貌锁（`global_character_lock`）、单镜主体锚定与黑白线稿媒介锁定。
- **[Backend Outpaint Clean-Source & Border Artifact Guard] 视频参考图无缝扩图去模糊边带与质检降级（[video_ref_aspect.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_ref_aspect.go)）**：
  - 移除拼接上下/左右高斯模糊条带的 `buildOutpaintSeedCanvas`，改为直接传入干净原图交由 `Qwen-Edit-2511` 自然外扩并保持原画风与人物比例；
  - 新增 `detectOutpaintBorderArtifact` 对扩图成品执行纯色信箱与“中心锐利+接缝阶跃+外带糊状”拼贴瑕疵检测，一旦检出自动降级至主体感知智能裁剪（`smart_crop_fallback`）。
- **[Frontend Grid Auto Aspect & Default Independent Cuts] 前端宫格工作台画幅对齐与默认独立切镜（[GridStoryboardDrawer.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/GridStoryboardDrawer.tsx)、[GridStoryboardControls.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/GridStoryboardControls.tsx)、[GridStoryboardShotCard.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/GridStoryboardShotCard.tsx)、[gridHelpers.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/gridHelpers.ts)、[types.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/types.ts)）**：
  - 将画幅默认值由 `'1:1'` 改为 `'16:9'`，拆格/导入/复用历史任务时自动测量单格像素比例匹配并校正误存画幅，偏离时提供一键「对齐单格实测画幅」提醒按钮；
  - 将拆格/导入默认 `chainPrev` 由全选 `true` 改为仅显式 `continuous_with_prev === true` 开启（默认独立切镜保留本镜原图关键帧）。
- **[Tests]**：新增 [video_grid_prompt_guard_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_grid_prompt_guard_test.go)，全量 `go vet ./... && go test -race -count=1 ./...`（17 包全 PASS）及前端 `npm run typecheck && npm run build` 通过。

## [2.0.47] - 2027-01-01

### 全链路明确区分「排队中」与「生成中」（后端并发槽位感知 + 前端视觉区分）
- **[Backend FIFO Slot Gate & Real-Time Queue Hooks] 推理槽位门控与排队位次实时回调（[slot_gate.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/srvor/slot_gate.go)、[slot_gate_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/srvor/slot_gate_test.go)、[client.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/srvor/client.go)、[avatar_engine.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/srvor/avatar_engine.go)、[lipsync_subtitle.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/srvor/lipsync_subtitle.go)、[image.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/srvor/image.go)、[npu_switch.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/srvor/npu_switch.go)、[video.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/srvor/video.go)）**：
  - 新增 `inferenceSlotGate`（支持 `avatar_engine`/`lipsync`/`z_image`/`qwen_edit`/`h3_image` 池容量门控、FIFO 队列、取消安全回收与前方位次变化广播），同步支持 NPU 切卡等待期间发射 `queued` 事件与 MiniMax-H3 上游 `queue_position`/`queue_ahead` 解析；
  - 将排队/执行状态钩子接入 [dh_living_avatar.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_avatar_audio/dh_living_avatar.go)、[dh_text_avatar_worker.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_avatar_audio/dh_text_avatar_worker.go)、[dh_hd_fixed_worker.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_avatar_audio/dh_hd_fixed_worker.go)、[dh_video_avatar_worker.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_avatar_audio/dh_video_avatar_worker.go)、[dh_pipeline_segmented.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_avatar_audio/dh_pipeline_segmented.go)、[video_helpers.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_helpers.go)、[video_grid.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_grid.go)、[video_gen.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_gen.go)、[image_gen.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/image_gen.go) 与 [image_edit.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/image_edit.go)，同时修正 [music_generate.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_avatar_audio/music_generate.go) 重试尝试时上游 `queued` 误标为 `running` 的问题。
- **[Frontend Unified Queue vs Generating Distinction] 全站前端状态视觉与文案强区分（[taskQueueStatus.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/lib/taskQueueStatus.ts)、[TaskProgressCard.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/TaskProgressCard.tsx)、[GlobalTaskCenter.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/layout/GlobalTaskCenter.tsx)、[GlobalTaskPanel.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/layout/GlobalTaskPanel.tsx)、[TaskQueuePanel.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/digital-human/TaskQueuePanel.tsx)、[SmartVideoQueue.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/SmartVideoQueue.tsx)、[MusicTaskQueue.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/music-studio/MusicTaskQueue.tsx)、[EcommerceCategorySection.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/EcommerceCategorySection.tsx)）**：
  - 统一以暖琥珀时钟徽标/进度条表示「排队中」（自动提取并展示前方位次/分段），品牌靛蓝旋转加载图标与进度条表示「生成中」，并在顶栏系统任务中心、数字人预览台、极速视频首帧卡片、音乐队列及电商套图槽位同步区分统计与状态提示。

## [2.0.46] - 2027-01-01

### 数字人素材库选择弹窗化改造与门户渲染防误提交加固
- **[Digital Human Modal Asset Picker] 将数字人「从素材库选择」由表单内联展开改为独立弹出窗口（[MediaUploadField.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/digital-human/MediaUploadField.tsx)、[AssetLibraryPickerModal.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/AssetLibraryPickerModal.tsx)）**：
  - 将 [MediaUploadField.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/digital-human/MediaUploadField.tsx) 内联展开的 `AssetLibraryPicker` 替换为通用弹窗 `AssetLibraryPickerModal`，统一覆盖数字人创作工坊 6 大生产模式及复用的音乐创作临时人声字段；
  - 修正选中视频或音频素材时 `previewUrl` 的取值逻辑（图片优先取 `thumbnail_url || url`，视频/音频直接使用 `asset.url`），确保 `<video>` 与 `<audio>` 预览播放可用；
  - 在 [AssetLibraryPickerModal.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/AssetLibraryPickerModal.tsx) 引入 `ReactDOM.createPortal` 挂载至 `document.body`，避免弹窗内搜索框按 `Enter` 误触外层表单提交或被局部滚动容器裁切。

## [2.0.45] - 2027-01-01

### 表情词库 FACS 升级与 VLM 差分自检、纯白模姿态转真人、视频参考图比例智能适配与任务成品单框合并
- **[101 Expression Catalog Upgrade & DB Sync] 101 条表情词典 FACS 具象肌肉升级与种子幂等更新（[upgrade_expression_catalog.py](file:///Users/gemini/Projects/Own/OPC/scripts/upgrade_expression_catalog.py)、[prompt_craft_library.json](file:///Users/gemini/Projects/Own/OPC/assets/catalog/prompt_craft_library.json)、[seed.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/db/seed.go)、[prompts_craft_ops.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_admin/prompts_craft_ops.go)）**：
  - 将全部 101 条 `expression` 词条升级为 `expr_facs_v2`，重写为精确五官几何肌肉描述（剔除听觉词与冷/怒/悲类词条中的“笑容/微笑”高冲突字样），配齐真正反冲突 `negative_prompt`、`meta.visual_edit_zh`、`meta.f_action_units` 及 `meta.legacy_prompt_zh`，并清理 `craft_expr_101` 残留后缀；
  - 升级 `importPromptCraftJSON` 基于 `catalog_revision` 条件更新公共库条目并保护管理员 `user_edited` 条目不被覆盖。
- **[Backend Expression Engine + VLM Diff/Verify & Single-Pose Real-Human Redraw] 表情方案三引擎与纯白模姿态转真人（[image_edit_expression.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/image_edit_expression.go)、[image_edit_pose.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/image_edit_pose.go)、[image_edit.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/image_edit.go)、[image_gen.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/image_gen.go)、[retry_handlers_ext.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/retry_handlers_ext.go)、[SmartImageComposer.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/SmartImageComposer.tsx)、[SmartImageTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/SmartImageTab.tsx)）**：
  - 新增 `detectExpressionEditPlan`（支持 `craft_item_ids`、101 词库及历史旧词 `legacy_prompt_zh` 反查）、`analyzeSourceExpressionWithVLM` 原图表情读取缓存（`sha256` 键）与差分修正、FACS 编辑指令构建与反冲突负向词合并、`verifyEditedExpressionWithVLM` 成图自检及偏差时最多 1 次自动纠错重绘，以及全图生图链路乱码文件名去噪；
  - 放宽白模姿态识别至纯单白模姿态+文本主体场景（如“一个中学生+白模姿势图”），注入 `【白模姿态转真人写实重绘】` 与 `【彻底清除白模与线稿】`，并新增 `verifyPoseMannequinReplacedWithVLM` 防止残留黑白线稿。
- **[Video Reference Aspect Auto-Outpaint & VLM Smart Crop] 视频参考图比例智能适配（[video_ref_aspect.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_ref_aspect.go)、[video_gen.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_gen.go)、[video_helpers.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_helpers.go)、[video_director_exec.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_director_exec.go)、[SmartVideoForm.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/SmartVideoForm.tsx)、[DirectorAdvancedPanel.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/DirectorAdvancedPanel.tsx)）**：
  - 新增 `auto`/`outpaint`/`smart_crop`/`none` 四模式策略引擎：跨方向比例（如 3:4 → 16:9）自动镜像平滑延展 + `Qwen-Edit-2511` AI 智能扩图（失败降级无损裁剪），轻微跨比（如 4:3 → 16:9）调本机 VLM 主体定位保留头部防切顶裁剪，同比例零耗时透传；前端实时探测首图尺寸并提供比例偏差提醒与「一键改用最接近画幅」按钮。
- **[Unified Single-Box Task & Output Card] 合并过程与成品为单卡片框并规范右下角按钮（[TaskProgressCard.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/TaskProgressCard.tsx)、[SmartVideoQueue.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/SmartVideoQueue.tsx)、[DirectorQueueSection.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/DirectorQueueSection.tsx)、[Product360Queue.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/product-360/Product360Queue.tsx)、[TalkingClipTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/smart-clip/TalkingClipTab.tsx)）**：
  - 扩展 `TaskProgressCard` `mediaSlot` / `footerLeftSlot` / `footerActionsSlot` 插槽，将全站 4 处过程+成品双框合为单框，消除重复「复用参数」按钮与重复耗时条，确保「复用参数」「删除」固定置于成品右下角。
- **[Tests]**：新增 [image_edit_expression_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/image_edit_expression_test.go)、[video_ref_aspect_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_ref_aspect_test.go) 并扩展 [image_edit_pose_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/image_edit_pose_test.go) 与 [seed_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/db/seed_test.go)，全量 `go vet ./...`、`go test -race -count=1 ./...`（17 包全 PASS）及前端 `npx tsc --noEmit && npm run build` 通过。

## [2.0.44] - 2027-01-01

### 音色库双分类扩容（外部精选 26 + 系统预置 26）、素材库音色库 Tab 与音乐创作选音色
- **[Voice Catalog Expansion & Strict Dual-Category Separation] 双分类音色库资产与后端按需懒学习（[preset_voices.json](file:///Users/gemini/Projects/Own/OPC/assets/catalog/preset_voices.json)、[shared_voices.json](file:///Users/gemini/Projects/Own/OPC/assets/catalog/shared_voices.json)、[voices_handlers.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_avatar_audio/voices_handlers.go)、[voices_list_helpers.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_avatar_audio/voices_list_helpers.go)、[voice_synth_helper.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_avatar_audio/voice_synth_helper.go)、[voices_sample.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_avatar_audio/voices_sample.go)、[short_ops_render_publish.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_clip_ops/short_ops_render_publish.go)）**：
  - 系统预置音色从 8 条扩充至 **26 条**（`preset_01`–`preset_26`，覆盖全年龄段、多情绪及方言），并为外部精选共享音色库新增 **26 条**高质量多语种/多方言神经音色（`shared_ext_01`–`shared_ext_26`，本地预置秒播样音 `output/voices/*.mp3` 并联动 [deploy_kungong.sh](file:///Users/gemini/Projects/Own/OPC/deploy/deploy_kungong.sh) 同步发布）；
  - `GET /api/v1/voices` 严格输出互斥分类 `library_category`（`shared` | `system`）及来源标识 `origin`（`workspace_clone` / `volc_v3` / `external_shared` / `system_preset`），支持 `category`/`origin`/`gender`/`dialect`/`q` 过滤；
  - 新增 `ensureCatalogVoiceRemoteID` 按名匹配与 `sync.Map` 并发懒学习缓存，配合 `scripts/prewarm_shared_voices.py` 实现零等待上线与全量声纹可用；同步补齐 `video-avatar` 与 `hd-fixed` 的 `temp_audio_asset_id` 临时音色支持，并在 `GET /api/v1/assets/stats` 返回 `voice_count`/`shared_voice_count`/`system_voice_count`。
- **[Music Studio Voice Selection & Singing Conversion] 音乐创作接入音色选择与伴奏保留歌声转换（[music_voice.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_avatar_audio/music_voice.go)、[music_generate.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_avatar_audio/music_generate.go)、[music-studio/index.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/music-studio/index.tsx)、[ComposePanel.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/music-studio/ComposePanel.tsx)、[MusicTaskQueue.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/music-studio/MusicTaskQueue.tsx)）**：
  - 智能作曲台支持选择「自动人声 / 共享音色库 / 系统预置 / 临时 3–15s 参考」（纯音乐模式自动收起跳过），支持性别协同曲风增强，成曲后自动调用 `:29110/v1/voices/convert`（`separate_bgm=true`）转换主唱歌声并保留原伴奏（临时参考声纹自动销毁）。
- **[Asset Library Voices Tab & Unified Selector] 素材库「音色库」上线与全站音色分类纠偏（[voiceCatalog.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/lib/voiceCatalog.ts)、[VoiceLibrarySelector.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/VoiceLibrarySelector.tsx)、[VoiceLibraryView.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/asset-lib/VoiceLibraryView.tsx)、[asset-lib/index.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/asset-lib/index.tsx)、[ClassicFormsA.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/digital-human/ClassicFormsA.tsx)）**：
  - 素材库新增「音色库」一级 Tab 及 5 卡统计概览，内置「共享音色库」与「系统预置」双分类切换、筛选、0.1s 试听与弹窗克隆；
  - 彻底修复数字人「共享音色库」与「系统预置」此前未区分的缺陷，统一接入文字口播、不露脸解说、视频人物口播、高清固定镜头、全驱数字人 Step 2、语音实验室与短视频运营配音。
- **[Tests]**：新增 [voices_catalog_music_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_avatar_audio/voices_catalog_music_test.go) 并全量通过 `go vet ./...`、`go test -race` 与 `npm run typecheck && npm run build`。

## [2.0.43] - 2027-01-01

### 方案 B 落地：多图编辑引用姿势防畸形（角色分工指令 + 本机 VLM 空间解剖自动解译缓存 + 通道回显修复）
- **[Backend Pose Anatomy & Role-Aware Prompting] 自动识别主体/姿态/服饰角色、VLM 自动补全三维空间解剖描述与防白模融合作弊（[image_edit_pose.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/image_edit_pose.go)、[image_edit.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/image_edit.go)、[retry_handlers_ext.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/retry_handlers_ext.go)、[helpers_prompt.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/helpers_prompt.go)）**：
  - 修复 `loadCharacterImageAndDesc` 查询 `character_catalog` 时遗漏 `meta->>'asset_id'=$1` 的隐患，确保以 `ast_xxx` 传入的参考姿势图能准确识别角色与元数据；
  - 新增 `inspectEditRefMeta` 多层识别主体（`subject`）/ 姿态（`pose`）/ 服饰（`outfit`）/ 人像（`portrait`）及白模线稿标识；对缺乏空间结构词的白模姿势图，自动调用本机 `Qwen3.8-27B` VLM（`12s` 超时 + 内存/数据库 `meta.vlm_anatomy_desc` 双层持久化缓存）提取视角、支撑面与四肢前后景深遮挡描述，并在异常时优雅降级不阻塞出图；
  - 针对「主体 + 姿势」多图编辑，自动剥离 `Gemini_Generated_Image_*.png` 等杂文件名噪音，拼装高权重 `【多图角色分工】` 与 `【严禁白模融合】` 指令（锁主体容貌、弃主体旧姿势、禁保留白模人偶与素描线条），并自动合并防多余肢体/白模残影安全负向词（完整保留原始 `params_snapshot.prompt` 不影响「一键复用参数」）。
- **[Frontend Channel Display Fix] 修复图片编辑成图详情错显生成通道（[helpers.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/helpers.ts)）**：
  - 修正 `normalizeImageChannel` 与 `taskToGalleryItems`，依据 `referenceAssetIds` 与 `sub_mode`（`i2i_*`）将 `srvor_local` 正确显示为 `Qwen-Image-Edit` 而非 `Z-Image-Turbo`。
- **[Tests]**：新增 [image_edit_pose_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/image_edit_pose_test.go)（覆盖 `asset_id` 反查、VLM 首次解译附带图像与二次缓存命中、分工提示词与去白模负向词拼装、VLM 异常降级放行）。

## [2.0.42] - 2027-01-01

### 多角色道具一致性强化：全片道具定妆参考板、单镜出镜角色隔离与 VLM 成图核验自纠
- **具象道具外观蓝图、穿搭区分与单镜出镜隔离（[grid_storyboard_plan.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_plan.go)、[gridStoryboardTypes.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/gridStoryboardTypes.ts)）**：
  - `gridVisualLock.characters[].prop` 强制升级为 15–35 字具体道具外观蓝图（尺寸/材质/护手刀鞘或短管无枪托套筒），非保留原服装模式下禁止两位角色穿同款雷同黑衣；
  - 分镜字段新增 `active_ref_indices`（及 `resolveShotActiveRefIndices` 智能推断），单人镜头仅写出镜者及自身道具并使用「画外对手」，彻底清理对方武器串词；`shotsConflictWithMultiRefIdentities` 新增笼统道具拦截、雷同穿搭拦截、单人镜跨武器串词拦截与双人镜显式手持动作检查。
- **纯无人物全片道具参考板、动态选图、防武器互换负向词与 VLM 成图自纠（[grid_storyboard_gen.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_gen.go)、[grid_storyboard_ops.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_ops.go)）**：
  - 新增 `prop_sheet_anchor` 纯静物平放道具造型固定参考板并持久化至 `prop_anchor_asset_id`（覆盖主成图、断点续跑与单格重绘）；单人镜精准只送出镜角色图 + 空镜 + 道具板（3 图隔离防跨注意力串扰），双人镜并入道具板（4 图对齐 `EditQwenImage` 上限）；
  - `buildWeaponExclusionNegative` 为手枪镜头强拦截 `突击步枪/长步枪/枪托/瞄准镜`，为单人镜屏蔽对方武器大类；出图后新增 `verifyGridCellCharacterPropsWithVLM` 核验发色与手持武器并在偏差时自动附加纠错指令重绘 1 次。
- **回归测试（[grid_storyboard_gen_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_gen_test.go)）**：扩展 `TestGridStoryboardMultiCharacterDualRefsBinding` 覆盖笼统道具自修、2 张参考锚点（空镜+道具板）、单人镜 3 图隔离与防刀负向词、双人镜 4 图与防步枪负向词、VLM 道具偏差纠错重绘及单格重绘恢复 `prop_anchor`。

## [2.0.41] - 2027-01-01

### 全站所有生成物列表下方统一展示生成时间（开始时间、完成时间与严格扣除全部等待时间的净耗时）
- **[DB Migration & Queue Timing State Machine] 数据库扩展与纯执行态净耗时状态机（[009_task_generation_timing.sql](file:///Users/gemini/Projects/Own/OPC/backend/migrations/009_task_generation_timing.sql)、[manager.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/queue/manager.go)、[recovery.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/queue/recovery.go)、[auto_resume.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/queue/auto_resume.go)、[migrations_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/db/migrations_test.go)）**：
  - 为 `generation_tasks` 新增 `active_started_at`、`active_duration_ms` 并回填历史任务净耗时，为 `ecommerce_projects`、`clip_projects`、`drama_projects` 新增 `started_at`、`finished_at`、`active_duration_ms`；
  - `queue.Manager` 严格仅在 `running`/`segmented` 活跃推理期累计净耗时，扣除本地排队等待、上游队列等待（MiniMax-H3 `/v1/videos`、YuE2、外部队列）、并发槽位等待、失败/停机断点续跑间隔与 `pending_review` 人工验收等待，进入 `pending_review` 即锁定 `finished_at` 并通过 SSE（Server-Sent Events，服务器推送事件）实时广播。
- **[Backend Upstream Hooks & API Pass-through] 全业务模块上游排队感知与生成物计时透传（[video.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/srvor/video.go)、[video_helpers.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_helpers.go)、[tasks.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_core/tasks.go)、[assets.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_core/assets.go)、[assets_media.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_admin/assets_media.go)、[assets_media_meta.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_admin/assets_media_meta.go) 等）**：
  - 新增 `WithH3StatusHook` 回调在异步视频队列 `queued` 时暂停任务计时、真正推理时恢复计时；补全单张生图/编辑、电商套图及单槽重绘、宫格分镜、语音/音乐、智能剪辑、短剧工坊、视频分析/白模动作模板、历史项目报告、工作空间素材库与管理后台成品库的计时透传与批量防 N+1 关联查询。
- **[Frontend Unified Timing Bar & 18 Lists] 全站 18 类生成物列表接入双主题生成时间组件与 SSE 合并（[generationTiming.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/lib/generationTiming.ts)、[GenerationTimingBar.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/GenerationTimingBar.tsx)、[TaskProgressCard.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/TaskProgressCard.tsx)、[GlobalTaskPanel.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/layout/GlobalTaskPanel.tsx) 等）**：
  - 统一渲染开始时间、完成时间（生成中/排队中态明确标注）与净耗时，取消原有 3600s 隐藏限制并修复原错用 `created_at` 计算耗时含等待的问题；同步全站 12 处 SSE 订阅增量合并。
- **[Verification]**：新增 [manager_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/queue/manager_test.go) `TestTaskTimingExcludesQueuedReviewAndRetryWait`、[video_ref2va_v2_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/srvor/video_ref2va_v2_test.go) `TestWithH3StatusHookAsyncQueueSequence` 与 [ecommerce_batch_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/ecommerce_batch_test.go) `TestEcommerceTimingFieldsInListAndSlots`；通过 `go vet ./...`、`go test -race -count=1 ./...`（17 包 PASS）、Linux ARM64 交叉编译及前端 `npm run typecheck && npm run build`。

## [2.0.40] - 2027-01-01

### 顶部栏收敛为双页签，「宫格分镜图制作」改由「智能生成」快捷卡片以居中大弹窗打开
- **[Video Gen Navigation & Modalization] 收敛顶栏并弹窗化宫格制作工作台（[video-gen/index.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/index.tsx)、[GridStoryboardMakerModal.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/GridStoryboardMakerModal.tsx)、[GridStoryboardTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/GridStoryboardTab.tsx)、[SmartVideoTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/SmartVideoTab.tsx)、[GridStoryboardDrawer.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/GridStoryboardDrawer.tsx)、[types.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/types.ts)、[moduleCatalogA.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/routes/moduleCatalogA.ts)、[PromptCraftPickerModal.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/PromptCraftPickerModal.tsx)）**：
  - 移除「视频生成与全功能导演台」顶部 Tab 栏中的「宫格分镜图制作」按钮，顶部仅保留「智能生成」与「全功能导演台」两项；
  - 新建居中工作台弹窗 `GridStoryboardMakerModal`（`h-[90vh] max-w-[1440px] rounded-2xl`），点击「智能生成」5 卡快捷栏中的「宫格分镜图制作」卡片或拆格器内的「去制作宫格」按钮即直接弹出；
  - `GridStoryboardTab` 新增 `inModal` 双栏独立滚动网格模式及 `onCloseModal` 联动关闭，保留左 7 / 右 5 左右独立滚动互不穿透结构，并兼容 `?tab=grid-storyboard`、`?openGridMaker=1` 及 `gridStoryboardSeed` 跨页直达。

## [2.0.39] - 2027-01-01

### 「宫格分镜图制作」与「全功能导演台」统一升级为左右独立滚动双栏工作台
- **[Layout Unification] 视频生成页三标签页全线对齐宽屏独立双栏滚动（[video-gen/index.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/index.tsx)、[GridStoryboardTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/GridStoryboardTab.tsx)、[GridStoryboardShotEditor.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/GridStoryboardShotEditor.tsx)、[GridStoryboardResultCard.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/GridStoryboardResultCard.tsx)、[GridStoryboardHistoryStrip.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/GridStoryboardHistoryStrip.tsx)）**：
  - `VideoGenPage` 主容器改为全标签页贴合 `SplitScrollGrid` 视口高度，消除宽屏外层冗余滚动条；
  - 「宫格分镜图制作」按左 7 / 右 5 列改造为 `SplitScrollGrid(breakpoint="xl")` 独立滚动双栏：左侧承载剧情拆镜表单与逐镜提示词编辑器（2 列卡片），右侧承载实时渲染队列、当前成品大图预览与历史宫格成品库（2 列卡片），左右滚动互不穿透。
- **[Director Console Split Layout] 「全功能导演台」左右双栏与常驻底部提交栏（[DirectorConsoleTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/DirectorConsoleTab.tsx)、[DirectorToolbarCard.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/DirectorToolbarCard.tsx)、[DirectorQueueSection.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/DirectorQueueSection.tsx)）**：
  - 左侧 7 列启用 `innerScroll`（工具栏、共享资产与分段分镜轨道独立滚动，提交统计与操作栏固定贴底常驻）；右侧 5 列独立滚动承载「导演台成品与实时分段点播」单列全宽播放器卡片。

## [2.0.38] - 2027-01-01

### 全量打通角色资源库（4,070 参考图库 + 工作空间私有资产）至图像生成与视频生成
- **[Backend Idempotency] 参考图入库工作空间级幂等复用（[characters_gallery.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/characters_gallery.go)、[char_gallery_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/char_gallery_test.go)）**：
  - `POST /api/v1/characters/gallery/save` 新增 `findExistingGallerySavedAsset`（无自定义重命名时按 `workspace_id + source_type='reference_gallery' + gallery_id + angle` 检索，并校验 `media_assets` 未软删且物理文件存在），命中即直接复用已有 `asset_id` 与 `character_id` 并返回 `reused: true`，避免在生图/生视频高频引用同一参考图时重复落盘。
- **[Frontend Gallery Picker] 全站六大资产库弹窗无缝接入 4,070 参考图库（[AtMentionGalleryPanel.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/AtMentionGalleryPanel.tsx)、[AtMentionPickerModal.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/AtMentionPickerModal.tsx)）**：
  - 新建 `AtMentionGalleryPanel` 复用 [galleryUtils.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/character-lib/galleryUtils.ts) 提供 4,070 图库检索：姿态支持 5 视角切换与动作分类，服饰支持季节、部位与 22 色系筛选，人像支持分区与发型筛选，并支持触底分页加载与点击自动调用 `/api/v1/characters/gallery/save` 落盘后直接回填生成槽位；
  - `AtMentionPickerModal` 的姿态/服饰/人像页签默认接入「4,070 参考图库」，并可一键切换「工作空间 / 私有资产」或响应管理员关闭总开关时的降级切换引导。
- **[Image/Video Direct Entry] 图像与视频生成参考区新增「角色库」直达入口（[RefImageStrip.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/RefImageStrip.tsx)、[SmartVideoFramePicker.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/SmartVideoFramePicker.tsx)）**：
  - 在「图片生成」参考图条和「视频生成」首尾帧/多图参考区新增「角色库」按钮，一键打开姿态/服饰/人像多维选择器并自动去重写入参考槽位。
- **[Verification]**：Go `go vet ./...` 0 告警且 `go test -race -count=1 ./...`（17 包含 `TestReferenceGalleryProxySecurityLocalFaceCacheAndSave` 幂等复测）全部 PASS；前端 `npx tsc --noEmit && npm run build` 0 错误产物构建通过。

## [2.0.37] - 2027-01-01

### 多主角 / 多参考图 `@` 角色绑定与武器道具隔离
- **多参考图角色独立视觉识别（[grid_storyboard_plan.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_plan.go)）**：`inspectRefIdentitiesWithVLM` 改为逐一提取最多 3 张参考图的真实性别、五官、发色发型并标注 `图1/图2/图3`，解决原先仅看图1导致多人被合并成同一主角的问题。
- **分镜视觉锁多角色建模与独占道具校验（[grid_storyboard_plan.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_plan.go)、[grid_storyboard_gen.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_gen.go)、[grid_storyboard_ops.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_ops.go)）**：`gridVisualLock` 新增 `characters`（`ref_index/name/design/prop`），分镜规划与单元格生成/单格重绘支持最多 3 张用户参考图（加无人空镜锁共 4 张），多角色模式下从负向词移除 `双人分身` 并追加防融合/防换道具约束。
- **前端多角色视觉锁展示与参考图回填（[gridStoryboardTypes.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/gridStoryboardTypes.ts)、[GridStoryboardPlannerForm.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/GridStoryboardPlannerForm.tsx)、[GridStoryboardTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/GridStoryboardTab.tsx)）**：视觉锁横幅按 `图1/图2` 独立展示各角色与专属道具；点击历史记录或「复用原始提示词与视觉锁」时自动根据 `reference_asset_ids` 与 `@` 标记恢复参考图缩略图，不再显示 `0/3`。

## [2.0.36] - 2027-01-01

### 图片生成栏目与全局任务中心彻底隔离宫格分镜图制作任务
- **[Frontend Task Isolation] 宫格生成任务仅归属「视频生成 · 宫格分镜图制作」（[image-gen/index.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/index.tsx)、[SmartImageTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/SmartImageTab.tsx)、[taskRouteMap.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/layout/taskRouteMap.ts)）**：
  - `ImageGenPage` 的 `fetchTasks`、`subscribeWorkspaceEvents` 与 `SmartImageTab` 的实时渲染队列/作品轨道全面过滤 `sub_mode === 'grid_storyboard'` 任务，防止在「视频生成」发起宫格分镜生成时仍显示在「图片生成与电商制图」栏目中；
  - 全局顶部任务路由映射 `resolveTaskRoute` 新增识别 `image + grid_storyboard`，展示模块标签为「宫格分镜图制作」并点击直达 `/video-gen?tab=grid-storyboard`。

## [2.0.35] - 2027-01-01

### 解除全站参考图/素材/角色/宫格选择弹窗数量限制，升级为无限分页与全库搜索
- **[Backend Unlimited Pagination & Accurate Totals] 移除列表硬截断、修正总数统计并补全按 ID 检索（[assets.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_core/assets.go)、[grid_storyboard_ops.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_ops.go)、[motion_templates.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/motion_templates.go)）**：
  - `handleAssetsList` 扩展支持 `q` 同时检索文件名 `filename` 与资产 ID `id`；
  - `handleGridStoryboardLibrary` 移除 DB `LIMIT 120` 与 `pageSize > 50` 截断，改为 SQL `COUNT(*) + LIMIT/OFFSET` 真分页返回准确 `total`，并支持按 `id` 精准搜索；
  - `handleMotionTemplatesList` 新增 `q` 搜索过滤并修复 DB 模式 `total` 错用当页条数的问题。
- **[Frontend Infinite Scroll & Search] 全站选择器彻底突破单页 40/36/60/100 项限制（[AssetLibraryPicker.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/AssetLibraryPicker.tsx)、[assetPickerUtils.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/assetPickerUtils.ts)、[AtMentionPickerModal.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/AtMentionPickerModal.tsx)、[GridStoryboardAssetPickerModal.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/GridStoryboardAssetPickerModal.tsx)、[GridStoryboardTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/GridStoryboardTab.tsx)、[GridStoryboardHistoryStrip.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/GridStoryboardHistoryStrip.tsx)）**：
  - 全站通用素材选择弹窗（48 项/页）、六大资产库选择器（60 项/页）及宫格分镜导入弹窗（36 项/页）统一升级为「滚动触底自动加载 + 加载更多按钮 + 250ms 防抖服务端全库搜索 + 实时总数指示 + 跨页已选资产缓存」，同时为历史宫格画廊增加分页加载更多支持。

## [2.0.34] - 2027-01-01

### 宫格分镜图改名迁移至「视频生成」栏目，并统一「单段 AI 写作 / 长视频拆解」为页面居中弹窗
- **[Navigation & Module Reorg] 「宫格分镜图」更名为「宫格分镜图制作」并迁入视频生成工作台（[video-gen/index.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/index.tsx)、[SmartVideoTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/SmartVideoTab.tsx)、[image-gen/index.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/index.tsx)、[GridStoryboardDrawer.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/GridStoryboardDrawer.tsx)、[ScriptViewer.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/director-storyboard/ScriptViewer.tsx)、[moduleCatalogA.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/routes/moduleCatalogA.ts)、[types.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/types.ts)、[typesDirector.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/typesDirector.ts)）**：
  - 「视频生成」页面顶部 Tab 栏与智能生成顶部快捷工具卡片栏同步新增 **`宫格分镜图制作`**（`?tab=grid-storyboard`），完整隔离 `gridTasks`、`imageLoras` 与带头像的 `@角色` 引用，不影响视频与导演台任务队列；
  - 从「图片生成」页移除「宫格分镜图」Tab，保留对旧书签/跳转 `/image-gen?tab=grid-storyboard` 的自动重定向，并更新拆格器与分镜策划台全部跳转链接。
- **[Modal UX Unification] 改造 AI 写作弹窗与宫格拆格器保持一致（[AiWriteDrawer.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/AiWriteDrawer.tsx)）**：
  - 将「单段 AI 写作」与「长视频 1–3 段拆解」弹窗由右侧全高贴边侧滑抽屉调整为居中自适应圆角模态框（`max-h-[90vh] w-full max-w-4xl rounded-2xl`），消除底部大片空白并保护嵌套素材库弹窗的 `Esc` 键隔离关闭。

## [2.0.33] - 2027-01-01

### 彻底解决单格重画后缩略图/全屏点选总览不更新与灯箱重画反馈不可见问题
- **[Backend HTTP Cache & Asset Versioning] 消除原位覆盖资产的 1 小时强缓存与启发式缓存（[assets_io.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_core/assets_io.go)、[assets.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_core/assets.go)、[grid_storyboard_ops.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_ops.go)、[grid_storyboard_gen.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_gen.go)、[helpers_catalog.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/helpers_catalog.go)）**：
  - `handleAssetDownload` 统一使用 `resolveAssetCacheControl(v)`：带版本参数 `?v=` 时允许 `private, max-age=3600`，未带版本参数强制 `private, no-cache` 协商校验；
  - `updateGridAssetInStore` 在覆写宫格整图 PNG 时同步清除旧静态预生成缩略图、重置 `thumbnail_path=''` 并重建缩略图缓存；`buildGridLibraryItem`、`handleGridStoryboardRegenerateCell` 与通用 `/api/v1/assets` 接口统一回传 `updated_at` 并在 `url` / `thumbnail_url` 自动附带 `&v=<updated_at>` 版本戳。
- **[Frontend Lightbox Regen UX & Version Busting] 全视图即时刷新、内联反馈与耗时遮罩（[GridStoryboardLightboxModal.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/GridStoryboardLightboxModal.tsx)、[GridStoryboardTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/GridStoryboardTab.tsx)、[GridStoryboardResultCard.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/GridStoryboardResultCard.tsx)、[GridStoryboardHistoryStrip.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/GridStoryboardHistoryStrip.tsx)、[GridStoryboardShotEditor.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/GridStoryboardShotEditor.tsx)、[GridStoryboardAssetPickerModal.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/GridStoryboardAssetPickerModal.tsx)、[helpers.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/helpers.ts)）**：
  - 统一通过 `appendAssetVersion` 为历史库缩略图、主交付整图卡片、逐镜缩略图以及灯箱「9 宫格全屏点选」与单格大图附带 `max(cacheNonce, updated_at)` 版本戳并绑定 React `<img key>`，单格重画完成后原地刷新 `history` 与 `activeSheet`，无需刷新页面即见最新拼图与缩略图；
  - 全屏灯箱新增内联 `statusMsg`/`errorMsg` 状态条与单格重画实时秒级计时遮罩，彻底消除背景页提示条被 `z-[90]` 遮罩挡住的问题。

## [2.0.32] - 2027-01-01

### 修复宫格单帧编辑弹窗键盘输入异常重置退出视图问题
- **[Frontend Lightbox Edit Fix] 修正单格编辑打字即退回整图问题（[GridStoryboardLightboxModal.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/GridStoryboardLightboxModal.tsx)、[useEscapeKey.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/lib/useEscapeKey.ts)）**：
  - 修复全屏灯箱初始化 `useEffect` 误将 `shots` 引用作为依赖数组项，导致用户在单格输入框内任意键入字符触发 `onPatchShot` 更新 `shots` 后立即把 `mode` 重置回整图总览/首镜的问题；将重置依赖精确收敛为 `[open, initialMode, initialShotIndex, sheet?.id]` 并使用 `firstShotIndexRef` 兜底默认镜号；
  - 同步为左右方向键切镜及全局 `useEscapeKey` 补充 `e.isComposing`（输入法组合态）与 `isContentEditable` 拦截保护，彻底避免中文输入法键入与候选切换时误关闭弹窗。

## [2.0.31] - 2026-12-31

### 成片分段界面支持「点击单段修改重生成」与整组下方「重新成片」快速重拼
- **[Backend Segment Regenerate & Restitch] 新增单段原处重算与快速重拼接口（[video_grid_segment_ops.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_grid_segment_ops.go)、[routes.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/routes.go)、[checkpoint_helpers.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/checkpoint_helpers.go)、[helpers.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/helpers.go)、[video_director_exec.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_director_exec.go)）**：
  - `POST /api/v1/videos/grid-storyboard/tasks/{task_id}/segments/{seg_index}/regenerate`：在保留原完整成片可回放的前提下，按最新视频提示词、时长、前后连续衔接开关及可选来源九宫格最新静帧异步重生成指定单段，自动维护 `segment_regen_state` 与 `needs_restitch` 标记并原地刷新分段播放器；
  - `POST /api/v1/videos/grid-storyboard/tasks/{task_id}/restitch`：免重复生成分段与 BGM，直接按最新全部分段与时长/连续衔接策略重新拼接为新版本 MP4 成片并自动切换播放器。
- **[Frontend Segment Inline Edit & Restitch UI] 分段预览原处交互闭环（[TaskProgressCard.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/TaskProgressCard.tsx)、[taskCheckpointUtils.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/taskCheckpointUtils.ts)、[SmartVideoQueue.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/SmartVideoQueue.tsx)、[GridSegmentEditModal.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/GridSegmentEditModal.tsx)）**：
  - 已完成宫格任务展开「分镜分段原处预览」后，每个视频片段支持点击片段标题或 **`修改/重生成`** 按钮打开单段编辑弹窗，整组分段网格底部新增 **`重新成片`** 操作栏与 4 秒态自动轮询同步。
- **[H3 Async Queue Protocol Upgrade] 彻底消除公用推理队列拥堵导致的 35 分钟同步超时丢弃（[video.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/srvor/video.go)、[client.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/srvor/client.go)、[video_grid.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_grid.go)、[retry_handlers_ext.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/retry_handlers_ext.go)、[video_grid_segment_ops.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_grid_segment_ops.go)）**：
  - `GenerateH3VideoSync` 升级为优先调用 `POST /v1/videos` 异步提交 + 轮询 `GET /v1/videos/{id}`（含网络抖动退避容错）+ `GET /v1/videos/{id}/content` 拉取成片（遇到 404/405 自动平滑回退 `/v1/videos/sync`），并将同步兜底与多段任务协程预算放宽至 90 分钟/单段，从根源避免长队列等待连接超时丢弃。

## [2.0.30] - 2026-12-31

### 宫格视频工作台正式上线「局部重跑指定段并重拼」（断点资产与 BGM 智能复用）
- **[Backend Partial Rerun & Segment/BGM Reuse] 宫格合成接口支持复用历史分段与既有纯器乐 BGM（[video_grid.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_grid.go)、[retry_handlers_ext.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/retry_handlers_ext.go)、[checkpoint_helpers.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/checkpoint_helpers.go)、[helpers.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/helpers.go)）**：
  - `/api/v1/videos/grid-storyboard/compose` 新增 `source_asset_id`、`reuse_task_id` 与 `rerun_indices` 参数：未在 `rerun_indices` 内的分段直接零耗时复用原任务成片资产（并在勾选后继连续时照常提取真实末帧衔接下一重跑段），仅按实际重跑段数精确扣分；
  - 开启 `auto_bgm` 时优先复用原任务已完成纯器乐 BGM 资产（`bgm_asset_id`），省去重复音乐渲染；并打通无 DB 单元测试模式下的 `memTaskPayloadStore` 任务载荷回查闭环。
- **[Frontend Selective Segment Rerun UI] 工作台与队列支持一键局部重跑（[SmartVideoTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/SmartVideoTab.tsx)、[SmartVideoQueue.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/SmartVideoQueue.tsx)、[GridStoryboardDrawer.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/GridStoryboardDrawer.tsx)、[GridStoryboardShotCard.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/GridStoryboardShotCard.tsx)、[gridHelpers.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/gridHelpers.ts)）**：
  - 在视频渲染队列的宫格合成任务卡片新增「局部重跑分段」快捷入口，并在宫格拆格工作台提供「局部重跑复用」历史任务选择器；
  - 载入更新后的九宫格图片并关联历史任务时，`computeAutoRerunIndices` 自动对比单镜图片/动作词差异并智能勾选受影响片段及其连续前驱桥接段，卡片显示「重跑本段 / 复用原段」切换标签，提交按钮按实际重跑段数实时显示积分并执行精确无痕重拼。
- **[Verification]**：新增 `TestGridComposePartialRerunReusesSegmentsAndBGM`，通过 Go `go vet ./... && go test -race -count=1 ./...`（17 包 PASS）与前端 `tsc --noEmit && vite build`（2013 modules）。

## [2.0.29] - 2026-12-31

### 分镜分段原处回放、FFmpeg 4.2.4 精准时长/倍速修复与消除面部闪烁白点
- **[Inline Segment Playback] 任务卡片支持分镜分段原处播放预览（[TaskProgressCard.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/TaskProgressCard.tsx)、[taskCheckpointUtils.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/taskCheckpointUtils.ts)、[DirectorQueueSection.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/DirectorQueueSection.tsx)、[api.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/types/api.ts)）**：
  - 修复局部成果与分段视频仅渲染静态图标及未附带鉴权令牌的问题，在 `TaskProgressCard` 内为视频分段原处挂载 `<video controls playsInline preload="metadata" />`（播放单段时自动互斥暂停同卡其余分段），并透传 `duration_sec` 徽标与下载/新窗链接；已完成任务同时提供「分镜分段原处预览 · 展开逐段回放」折叠面板。
- **[Exact Segment Duration & No Speed Freeze] 根治 FFmpeg 4.2.4 变速尾帧克隆导致的“时快时慢”与时长翻倍（[video_concat.py](file:///Users/gemini/Projects/Own/OPC/media-worker/src/video_concat.py)、[test_media.py](file:///Users/gemini/Projects/Own/OPC/media-worker/tests/test_media.py)、[video_grid.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_grid.go)、[video_director_exec.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_director_exec.go)）**：
  - 修复生产环境 FFmpeg 4.2.4 在 `setpts` + `fps=24.000` 链路下未关闭默认 `eof_action` 而将已加速分段补齐至原始 `4.458s`（导致前段快进、后段定格且总长膨胀为 `36.69s`）的缺陷：改用 `fps={fps}:eof_action=pass`、后置 `trim=duration={clip_dur},setpts=PTS-STARTPTS`（慢放加 `tpad` 护帧）与音频 `apad=whole_dur={clip_dur},atrim=duration={clip_dur}` 严格音画帧数锁死；
  - 统一宫格与导演台连续衔接分段的 `fit_modes="speed"` 与全分段 `trim_durations` 传递，并在 [gridHelpers.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/gridHelpers.ts)、[GridStoryboardDrawer.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/GridStoryboardDrawer.tsx)、[GridStoryboardShotCard.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/GridStoryboardShotCard.tsx) 增加旧版 1–2s 预设自动升级为 4–5s 原生节奏及 `<3s` 连续桥接倍速预警。
- **[Anti-Sparkle Guardrails] 三层拦截面部白色闪烁圆点（[grid_storyboard_plan.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_plan.go)、[video_grid.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_grid.go)、[video_director_exec.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_director_exec.go)）**：
  - 排查确认截图面部亮白点系第 6 镜静帧原图受 `sweat beads` 提示词影响生成的高反差白斑在视频中闪烁，在规划提示词铁律、宫格生图/重绘负向词及 H3 负向词中全面禁止高反差汗珠/水钻/白色颗粒噪点描写与渲染。
- **[Verification]**：通过 Go `go vet && go test -race -count=1 ./...`（17 包 PASS）、前端 `tsc --noEmit && vite build`（2013 modules）、[deploy_kungong.sh](file:///Users/gemini/Projects/Own/OPC/deploy/deploy_kungong.sh) 上线、远端 FFmpeg 4.2.4 `pytest`（15/15 PASSED）、用 `tsk_7a59967b-7f2` 真实 9 段资产实测拼出精确 `14.000s`（336 帧，修复前为 `36.690s`）及公网 `/healthz` HTTP/2 200。

## [2.0.28] - 2026-12-31

### 彻底解决宫格转视频与导演台画面马赛克/闪烁点、镜头不连续（一镜到底）、时长卡死及画质选项缺失
- **[Root Cause Fix: No More Mosaic / Flicker] 根治 32×32 块状马赛克与高频闪烁点（[client.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/srvor/client.go)、[video.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/srvor/video.go)、[video_grid.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_grid.go)、[video_director_exec.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_director_exec.go)）**：
  - 修复 `h3-turbo8-fl2v-v12`（9 步）叠加 `anti_liquify="balanced"`（`RAINFUSION_ATTN sparsity=0.55`）及被外层误覆盖为 `res_multistep` 引发 32×32 块状马赛克与闪烁点的问题：Turbo PEFT 权重强制锁定推荐采样器（8 步锁定 `euler`，新增 `TurboPika4StepPath`/`pika_4step` 锁定 `res_multistep`），并在工作台新增 4 档画质预设（默认推荐 `cinema_21` 21 步、`cinema_max` 25 步全稠密 `max`、`pika_fast` 4 步全稠密 `max`、`turbo_8` 8 步 `euler` + 全稠密 `max`）及 `768p`/`544p`、`balanced`/`max`/`off`、人脸细节精修与高码率 `crf=16`（超清 `15`）拼接；
  - 修复导演台 `DIRECTOR_CINEMA_21`（非 Turbo）被默认 `steps=9` 误降级缺陷，完善 [DirectorConsoleTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/DirectorConsoleTab.tsx) 切换工作流参数联动与 [SmartVideoTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/SmartVideoTab.tsx) 首尾帧直通 `768p` + `std_28`。
- **[Continuous One-Take Shot Chain] 宫格工作台与全功能导演台真正实现连续镜头接力（[video_grid.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_grid.go)、[video_director_exec.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_director_exec.go)、[schemas_media.py](file:///Users/gemini/Projects/Own/OPC/media-worker/src/schemas_media.py)、[routes.py](file:///Users/gemini/Projects/Own/OPC/media-worker/src/routes.py)、[video_concat.py](file:///Users/gemini/Projects/Own/OPC/media-worker/src/video_concat.py)）**：
  - 宫格工作台与宫格编辑器每镜新增「连续镜头（衔接上镜尾帧）」开关（`chain_prev` / `continuous_with_prev`）：开启时前一镜采用 `FL2VA [当前首帧, 下一镜原图]` 双图桥接，生成后提取真实末帧（`ExtractLastFrame` + `Media.Thumbnail` 降级）接力作为下一镜首帧；
  - [video_concat.py](file:///Users/gemini/Projects/Own/OPC/media-worker/src/video_concat.py) 新增 `trim_start_frames=1`（消除衔接点 1 帧重复卡顿）与 `fit_modes`（`keep` 不砍尾帧 / `speed` 经 `_build_atempo_chain` 变速保留首至尾全程运动 / `trim` 独立硬切）；修复导演台 `fl2v` 链式末段缺失额外尾帧时跳过 `prevLastFrame` 的缺陷，升级「整套送入全功能导演台」为 `fl2v` + `DIRECTOR_CINEMA_21` 连续桥接链路。
- **[Dynamic AI Durations 1–10s] 放开 AI 规划与工作台动态时长，彻底解除 15s 按钮置灰卡死（[grid_storyboard_gen.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_gen.go)、[grid_storyboard_plan.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_plan.go)、[grid_storyboard_ops.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_ops.go)、[GridStoryboardShotEditor.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/GridStoryboardShotEditor.tsx)、[GridStoryboardShotCard.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/GridStoryboardShotCard.tsx)、[GridStoryboardDrawer.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/GridStoryboardDrawer.tsx)、[gridHelpers.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/gridHelpers.ts)）**：
  - 全链路解除 `1s`/`2s` 与 `10/15/20/30s` 固定模板时长锁定，AI 规划与工作台均支持 `1–10s` 动态时长选择及快捷工具条（全片连续 / 全片切镜 / 一键 4s），并在工作台底部新增画质优化控制区与清晰的按钮禁用原因提示。
- **[Verification]**：新增/更新 [video_ref2va_v2_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/srvor/video_ref2va_v2_test.go)、[grid_mask_v2_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_mask_v2_test.go)、[checkpoint_resume_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/checkpoint_resume_test.go)、[grid_storyboard_gen_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_gen_test.go) 与 [test_media.py](file:///Users/gemini/Projects/Own/OPC/media-worker/tests/test_media.py)，通过 Go `go vet && go test -race -count=1 ./...`（17 包 PASS）、前端 `tsc --noEmit && vite build`（2013 modules）、[deploy_kungong.sh](file:///Users/gemini/Projects/Own/OPC/deploy/deploy_kungong.sh) 上线、远端 FFmpeg 4.2.4 `pytest`（4/4 PASSED）及公网 `/healthz` HTTP/2 200。

## [2.0.27] - 2026-12-31

### 宫格图生成视频自动匹配分镜物理音效（SFX）与连贯纯器乐 BGM（默认勾选、支持开关）
- **[Audio Director & Parallel BGM] 声音导演联合策划与双卡并发渲染（[video_grid_audio.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_grid_audio.go)、[video_grid_bgm.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_grid_bgm.go)、[music_abc_instrumental.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_avatar_audio/music_abc_instrumental.go)、[video_grid.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_grid.go)、[retry_handlers_ext.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/retry_handlers_ext.go)）**：
  - 新增 `planGridAudioDesign` 结合全片提示词 `brief` 与各分镜画面/动作描述生成全片唯一纯器乐 BGM 曲风标签与每镜专属物理拟音词，并严格封装 MiniMax-H3 三段式结构（`overall_soundscape` + `non_diegetic_music: N/A` + 负向防伪人声词）；
  - 启用 `auto_bgm` 时在独立 goroutine 中并发调用 NPU 3（YuE2-3B）创作覆盖全片时长的纯器乐 BGM（复用 `ConvertABCToPureInstrumental` 锁定无人声声部并支持断点续传资产复用），异常或超时时平滑降级绝不阻断视频交付。
- **[FFmpeg 4.2.4 Mix & De-Click] 升级媒体拼接去爆音与 BGM 混音（[schemas_media.py](file:///Users/gemini/Projects/Own/OPC/media-worker/src/schemas_media.py)、[routes.py](file:///Users/gemini/Projects/Own/OPC/media-worker/src/routes.py)、[video_concat.py](file:///Users/gemini/Projects/Own/OPC/media-worker/src/video_concat.py)、[test_media.py](file:///Users/gemini/Projects/Own/OPC/media-worker/tests/test_media.py)）**：
  - 为 `/internal/v1/video/concat` 新增 `bgm_path`、`bgm_volume` 与 `audio_declick`（每镜 30ms 首尾微淡入淡出消除切镜咔哒音），使用兼容 FFmpeg 4.2.4 的 `amix` + `alimiter` 滤镜混音（同步支持「音效+BGM」「仅音效」「仅BGM」「全关静音」四模式）。
- **[Frontend Studio UX] 宫格视频工作台新增默认勾选音画开关（[GridStoryboardDrawer.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/GridStoryboardDrawer.tsx)）**：
  - 底部操作栏新增默认勾选的「自动配音效」「自动配 BGM」复选框，导入 `story_prompt` 时自动清除内部 `@[type:id|label]` 标记并将完整内容提示与单镜标题/静帧词透传至 `/compose`。
- **[Verification]**：新增 `TestGridComposeAutoSFXAndBGMModes` 与 `test_video_concat_sfx_and_bgm_mix`，通过 Go `go vet ./... && go test -race -count=1 ./...`（17 包 PASS）、前端 `tsc --noEmit && vite build`（2013 modules）、[deploy_kungong.sh](file:///Users/gemini/Projects/Own/OPC/deploy/deploy_kungong.sh) 生产上线、公网 `/healthz` HTTP/2 200 及远端 FFmpeg 4.2.4 `pytest` 3/3 PASSED。

## [2.0.26] - 2026-12-31

### 根治宫格分镜姿态坍缩、动作权重稀释、重启假报错并清理续跑 `tsk_dd5a12ec-68d` 第 7–9 格
- **[Empty Scene Anchor & Prompt Reorder] 彻底消除人物姿态回落起跑蹲姿与杂物复制（[grid_storyboard_plan.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_plan.go)、[grid_storyboard_gen.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_gen.go)、[grid_storyboard_ops.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_ops.go)）**：
  - 带用户参考图时不再把第 1 格人物动作图设为 `scene_anchor`，改由 `buildEmptySceneAnchorPrompt` 生成纯无人无杂物的连续主场景环境参考板（`empty_scene_anchor`，标记 `scene_anchor_is_empty=true`），确保图 1 专职锁定主角形象/原服、图 2 专职锁定主场景材质与画风；
  - 新增 `resolveSceneAnchorIDForResume` 并在单格重绘与断点续跑中自动校验并丢弃旧版人物单格毒锚；
  - 重构 `generateSingleGridCellImageWithOptions` 将本镜全新景别与动态动作置顶，将双图分工指令置尾，并在未指定道具时强化负面防照搬姿势与无关散落杂物，同步禁止 `key_props` 引入未提及杂物。
- **[Timeout Scaling & Seamless Auto-Resume] 扩容超时窗口并消除重启短暂假失败提示（[grid_storyboard_gen.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_gen.go)、[retry_handlers_ext.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/retry_handlers_ext.go)、[GridStoryboardTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/GridStoryboardTab.tsx)）**：
  - 宫格任务与断点重试超时由 3m/格（30m–3h）扩容至 `scaledMultiSegmentTimeout(..., 6m, 45m, 4h)`，适配 `Qwen-Image-Edit` 单格耗时；
  - 前端在捕获 `auto_resume_pending=true` 的服务恢复瞬态时不再标红报错或断开轮询，并支持自动接管后台恢复中的运行任务。
- **[Verification & Production Task Recovery]**：新增 `TestGridResumeDiscardsLegacyPoseSceneAnchor` 与纯空镜/动作置顶断言，通过 `go vet ./... && go test -race -count=1 ./...`（17 包 PASS）与前端 `tsc && vite build`（2013 modules）；通过 [deploy_kungong.sh](file:///Users/gemini/Projects/Own/OPC/deploy/deploy_kungong.sh) 上线后已清理 `tsk_dd5a12ec-68d` 原第 7–9 格与旧整图，生成纯无人空镜 `ast_0a1904b9-c38` 并以幂等零重复扣分完成第 7/9 格续跑触发。

## [2.0.25] - 2026-12-31

### 修复 MiniMax-H3 图生视频/参考生视频 Turbo 权重白名单 500 错误
- **[Root Cause]**：生产 `srvor-h3-video`（`vllm-omni:v0.28.0`）的 `MINIMAX_H3_TURBO_ARTIFACT_SPECS` 仅对单文件 `.safetensors` 放行旧版 `v1.0`，传入 `minimax_h3_fl2v_turbo_4step_v1.2_768p_bf16.safetensors` 单文件会直接返回 `500 MiniMax-H3 Turbo supports only ...`；而服务端已在 `/mnt/data/srvor/weights/loras/minimax-h3/` 提供并实测通过标准化 PEFT 目录封装。
- **[PEFT Turbo Migration]（[client.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/srvor/client.go)、[video.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/srvor/video.go)）**：
  - 将 `TurboFL2V4StepPath`、`TurboFL2V8StepPath`、`TurboRef2V8StepPath` 切换为已实测 PEFT 目录 `/mnt/data/srvor/weights/loras/minimax-h3/h3-turbo4-v12`、`h3-turbo8-fl2v-v12`、`h3-turbo8-ref2v-v11`（并在 `TestedH3PEFTLoRAs` 补充 `h3-pika-flex-4step-lite` 与 `h3-realism-people`）；
  - 更新 `ResolveH3LoRAConfig` 与 `GenerateH3VideoSync`：PEFT Turbo 默认补齐 `scale=1.0`，并按 NPU 实测配置透传推荐采样器 `sampler_mode`（`fl2v_turbo4` → `res_multistep`，`fl2v_turbo8`/`ref2v_turbo8` → `euler`），同步新增 `normalizeH3TurboLoRAPath` 将遗留 `.safetensors` 单文件路径自动纠偏至 PEFT 目录。
- **[Tests & Verification]（[srvor_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/srvor/srvor_test.go)、[srvor_extra_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/srvor/srvor_extra_test.go)、[video_ref2va_v2_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/srvor/video_ref2va_v2_test.go)、[video_fast_v2_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_fast_v2_test.go)、[visual_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/visual_test.go)）**：
  - 对齐 PEFT Turbo 目录与采样器断言并补充 `safetensors` 遗留路径自动纠偏验证，通过 `go vet ./... && go test -race -count=1 ./...`（全部 17 个含测试包 PASS）及 [deploy_kungong.sh](file:///Users/gemini/Projects/Own/OPC/deploy/deploy_kungong.sh) 生产上线，公网 `https://opc.liukun.com/healthz` 返回 HTTP/2 200。

## [2.0.24] - 2026-12-31

### 全站任务删除补齐、宫格提示布局纠偏与「保留原服装」最高优先级护栏
- **[Task Deletion] 补齐全站任务卡片与全局任务中心删除能力（[GridStoryboardTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/GridStoryboardTab.tsx)、[TaskCenterTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/smart-clip/TaskCenterTab.tsx)、[GlobalTaskCenter.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/layout/GlobalTaskCenter.tsx)、[GlobalTaskPanel.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/layout/GlobalTaskPanel.tsx)）**：
  - 为宫格分镜任务卡及智能剪辑任务中心 `<TaskProgressCard>` 接入 `onDelete` 回调（调用 `DELETE /api/v1/tasks/{id}?delete_asset=1`，清理活跃状态并刷新任务列表）；
  - 为右上角全局系统任务中心最近完成/失败/取消列表接入 `handleDelete` 与 `InlineDeleteConfirm` 二次确认按钮（外层卡片重构为 `<div role="button">` 避免嵌套交互按钮）。
- **[Planner UX] 修正宫格拆镜状态/错误提示位置（[GridStoryboardTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/GridStoryboardTab.tsx)）**：
  - 将 `statusMsg`（含拆镜中加载转圈动效）与 `errorMsg` 提示条由任务进度卡列表下方移至 `<GridStoryboardPlannerForm>` 正下方、任务卡片之上，操作反馈紧贴表单直观可见。
- **[Keep Original Outfit] 新增「不要修改原本服装」最高优先级保留护栏（[grid_storyboard_plan.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_plan.go)、[grid_storyboard_gen.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_gen.go)、[grid_storyboard_ops.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_ops.go)、[grid_storyboard_gen_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_gen_test.go)）**：
  - 新增 `userRequestsKeepOriginalOutfit` 识别保留原服装诉求，拆镜提示词忽略遗留旧服饰描写并强制保留图 1 原服；`validateGridPlanConsistency` 豁免残留旧“短裤”字段对原服比基尼/裙装的误拦截；通过 `KeepOriginalOutfit` 透传生图与单格重绘 `Qwen-Image-Edit` 防换装指令。
- **[Verification]**：新增 `TestGridPlanKeepOriginalOutfitNotBlockedByStaleStyleNotes`，通过后端 `go vet ./... && go test -race -count=1 ./...`（全部 17 个含测试包 PASS）、前端 `npm run typecheck && npm run build`（2013 modules）与 [deploy_kungong.sh](file:///Users/gemini/Projects/Own/OPC/deploy/deploy_kungong.sh) 生产上线及公网 `/healthz`、`assets/index-DgZfOgSz.js` HTTP 200 核验。

## [2.0.23] - 2026-12-31

### 宫格参考图防变脸重拆护栏、可复制原始提示词与全屏放大点选单格精修重画
- **[Ref Identity Guard & Un-nesting] 根治参考图人物变脸与 `style_bible` 嵌套污染（[grid_storyboard_plan.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_plan.go)、[grid_storyboard_gen.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_gen.go)、[grid_storyboard_ops.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_ops.go)）**：
  - 新增 `parseVisualLockFromStyleBible` 与 `stripFormattedLockPrefixes` 修复 `normalizeVisualLock` 在未传 `visual_lock` 时对已格式化 `style_bible` 二次套娃拼接的缺陷；
  - 新增 `inspectRefIdentityWithVLM` 与 `shotsConflictWithRefIdentity`：上传参考图时自动由本机 `Qwen3.8-27B` 核验图 1 真实性别/五官/发色发型/原场景背景，拆镜和生成双阶段校验是否错写为不同性别或发色（例如参考图银灰发女性被旧分镜写为黑发男性时自动丢弃过期文案重新看图拆镜）；明确提示词「锁死图 1 人物五官发色性别，彻底忽略原图无关旧背景，全片落脚统一剧情服装与连续主场景」；有参考图时服务端强制锁定双锚点（`scene_anchor`）。
- **[Interactive Lightbox & Copyable Prompts] 交付结果原始提示词持久化复制与放大点选单格重画（[GridStoryboardLightboxModal.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/GridStoryboardLightboxModal.tsx)、[GridStoryboardResultCard.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/GridStoryboardResultCard.tsx)、[GridStoryboardShotEditor.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/GridStoryboardShotEditor.tsx)、[GridStoryboardTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/GridStoryboardTab.tsx)、[GridStoryboardPlannerForm.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/GridStoryboardPlannerForm.tsx)）**：
  - 结果交付卡持久化展示并支持一键「复制原始提示词」「复制完整方案」及「回填到表单继续改」，逐镜编辑框同步新增静帧/动作提示词快速复制按钮；
  - 新增交互式全屏放大灯箱 `GridStoryboardLightboxModal`：全屏看整图时直接点击任意宫格热区即可切入单格精修面板，现场修改标题/节拍/静帧词/动作词/主角出镜开关、保存改词、设为首尾帧并一键「重画本格」实时更新拼图；前端同时侦测参考图变更并在生成时自动按最新参考图重新规划。
- **[Verification]**：新增 `TestNormalizeVisualLockNoDoubleNesting` 与 `TestGridGenerateWithRefImageAutoReplansConflictingShots`，通过 `go vet ./... && go test -race -count=1 ./...`（全 17 个含测试包 PASS）、前端 `tsc --noEmit && vite build`（2013 modules）与 [deploy_kungong.sh](file:///Users/gemini/Projects/Own/OPC/deploy/deploy_kungong.sh) 生产部署。

## [2.0.22] - 2026-12-31

### 宫格分镜图人物形象、画风与连续主场景强一致性体系化根治
- **[Visual Lock & Consistency Gate] 引入结构化全片视觉锁与跨格一致性自修校验（[grid_storyboard_plan.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_plan.go)）**：
  - 新增 `gridVisualLock`（`art_style`/`character_design`/`primary_scene`/`lighting_palette`/`key_props`）与 `resolveDefaultArtStyle`，默认强制锁定单一电影实拍质感（显式选择或用户输入含特定非写实画风词时自动跟随），同步在 `buildNarrativeArcGuide` 移除诱发异地切景的「空间切换」引导并加入单格 `has_protagonist` 与 `scene_zone`；
  - 新增 `validateGridPlanConsistency`，结合去重与剧情演进质检自动拦截“画风混杂（如实拍混入美漫/2D二次元）”“擅自切入海滩/森林等未指定异地场景”“短裤突变裙装/泳衣”并触发自动二轮重写；`/plan` 接口同步接入用户参考图（最多 3 张）多模态识读，令 AI 拆镜直接忠实还原参考人设与场景。
- **[Dual-Anchor Unified Pipeline] 重构双锚点生成引擎与冲突指令清理（[grid_storyboard_gen.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_gen.go)、[grid_storyboard_ops.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_ops.go)、[retry_handlers_ext.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/retry_handlers_ext.go)）**：
  - 默认开启 `consistency_anchor = true`；无用户参考图时先用 `Z-Image-Turbo` 生成正面清晰的「全片人物+场景+画风定妆基准图」（`grid_storyboard_anchor`，已从素材库列表隐藏），随后所有含主角镜（含远景/全景/背影/动作镜，仅跳过纯空镜与道具微距）统一通过 `Qwen-Image-Edit-2511` 重拍，彻底消除跨模型画风撕裂与人物换脸换衣；
  - 带用户参考图时以“用户参考图 + 首张已生成角色镜 `scene_anchor`”双图锁定人物与画风场景；彻底移除旧版“必须彻底改变参考图的背景布局”冲突指令，改用 `formatVisualLockForShot` 与 `buildGridConsistencyNegativeGuard` 注入全格；同步补齐单格重绘 `regenerate-cell`（支持 `has_protagonist` 显式标记透传）与任务断点续传对原参考图和双锚点的完整恢复。
- **[Frontend Studio UX] 升级宫格分镜工作台交互与控制（[gridStoryboardTypes.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/gridStoryboardTypes.ts)、[GridStoryboardTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/GridStoryboardTab.tsx)、[GridStoryboardPlannerForm.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/GridStoryboardPlannerForm.tsx)、[GridStoryboardShotEditor.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/GridStoryboardShotEditor.tsx)）**：
  - 默认勾选「人物/画风/场景强一致锚定」，新增「统一画风」选择器、`visual_lock` 全片视觉锁摘要横条，以及每镜卡片「主角出镜 / 纯空镜」快速切换按钮。
- **[Verification]**：新增并更新 `grid_storyboard_gen_test.go` 4 组全链路测试，通过 `go vet ./...`、全量 17 个 Go 测试包 `-race` PASS 及前端 `tsc --noEmit && vite build`（2012 modules）零错误验证。

## [2.0.21] - 2026-12-31

### 全功能导演台与宫格分镜画质、物理一致性、FACS 表情与音轨体系化根治
- **[Cross-Cut Logic Fix] 彻底根治跨镜强行液化插值与动作倒放（[DirectorConsoleTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/DirectorConsoleTab.tsx)、[DirectorSegmentCard.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/DirectorSegmentCard.tsx)、[helpers.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/helpers.ts)、[GridStoryboardTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/GridStoryboardTab.tsx)、[video_director_exec.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_director_exec.go)）**：
  - 移除前端硬编码 `chain_last_frame: idx > 0`，改为按独立首帧自动设切镜并提供卡片级「独立首帧切镜 / 衔接上段尾帧」开关，修复 `i2v` 下将 `prevLastFrame` 与本段首帧混拼为 2 图并触发 `fl2va frame_indices:[0,-1]` 的跨景别强制变形与倒放问题（`i2v` 严格限 `maxParts = 1` 并跳过冗余 `ExtractLastFrame`）；同步消除英文提示词前强拼中文景别/运镜前缀导致的机位方向冲突。
- **[FACS Implicit Activation] 激活 `v2.0.15` 845 条 FACS 表情与结构化负面防畸变约束全链路默认生效（[prompt_craft_query.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/common/prompt_craft_query.go)、[grid_storyboard_plan.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_plan.go)、[grid_storyboard_gen.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_gen.go)、[director_storyboard.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/director_storyboard.go)、[h3_prompt_engine.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/h3_prompt_engine.go)）**：
  - 新增 `BuildDefaultPerformanceNegativeGuard` 与 `BuildImplicitFACSCraftGuidance`，从 `prompt_craft_library.json` 自动召回 FACS 眉眼唇 AU、`FACS 复合表情组合` 与四大 `结构化负面约束包`（`craft_rule_036~039`），在未手动点选技法时默认注入宫格拆镜、宫格生图/重绘、导演台渲染、宫格视频合成与 AI 写作链路。
- **[H3 Weights & Anti-Liquify & Audio] 升级 MiniMax-H3 Turbo v1.2/v1.1 权重、默认反液化与无对白防乱码声场（[client.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/srvor/client.go)、[video.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/srvor/video.go)、[video_director.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_director.go)、[video_grid.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_grid.go)、[DirectorAdvancedPanel.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/DirectorAdvancedPanel.tsx)）**：
  - 升级 `TurboFL2V4StepPath` 至 `v1.2`、新增 `TurboFL2V8StepPath`（`minimax_h3_fl2v_turbo_8step_v1.2`，9 步）、升级 `TurboRef2V8StepPath` 至 `v1.1`，修正 `DIRECTOR_TESTED8` 在 `fl2va` 时不再降级成 5 步而是使用 8 步 `v1.2`；新增 21 步精绘工作流 `DIRECTOR_CINEMA_21`；默认开启 `anti_liquify="balanced"`；新增 `ambient`（仅环境拟音）声场模式并默认在无 `<d>` 对白镜头自动封装 MiniMax-H3 `overall_soundscape` / `non_diegetic_music: N/A` 与负向抑制乱码伪人声。
- **[Grid Prompt Hygiene] 修复宫格源图 `styleTail` 截断错位注入主角穿搭并强化物理一致性（[grid_storyboard_plan.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_plan.go)、[grid_storyboard_gen.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_gen.go)、[grid_storyboard_ops.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_ops.go)）**：
  - 新增 `extractAtmosphereStyleOnly`（过滤人物穿搭句仅保留光影色调）与 `shotIsPureEnvironmentOrProp`（保护空镜/道具特写不被强塞锚点人物），并在拆镜规划规则中强制“单格单瞬间禁分身 / 道具颜色硬锁定 / 物理空间合理性 / 首帧一致性”；完成 Go 全 17 测试包 `-race` PASS、前端 `tsc --noEmit && vite build`（2012 modules）零错误及 [deploy_kungong.sh](file:///Users/gemini/Projects/Own/OPC/deploy/deploy_kungong.sh) 生产上线。

## [2.0.20] - 2026-12-31

### 全站左右分栏工作台与分栏弹窗「独立滚动互不影响」重构
- **[Layout Core] 新增通用自适应独立滚动原语（[SplitScrollLayout.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/SplitScrollLayout.tsx)、[theme.css](file:///Users/gemini/Projects/Own/OPC/frontend/src/styles/theme.css)）**：
  - 提供 `SplitScrollGrid`、`SplitScrollPane` 与 `useSplitWorkspaceHeight` Hook：基于 `ResizeObserver`、`MutationObserver` 与 `window.resize`（`requestAnimationFrame` 合帧）动态测量分栏距 `<main>` 顶部的真实偏移并写入 `--split-pane-h`；
  - 仅在 `lg`（≥1024px）/`xl`（≥1280px）宽屏媒体查询激活独立固定高度与内部滚动，窄屏自动保持自然纵向流式堆叠；全部分栏统一启用 `overscroll-behavior-y: contain` 彻底阻断滚动链穿透；通过 `main:has([data-split-workspace='viewport'])` 自适应收敛桌面端外层 `<main>` 底部冗余留白。
- **[Full-Site Rollout] 全站 39 处左右分栏页面与多处嵌套滚动/预览弹窗统一接入**：
  - **视觉与音视频创作主工作台**：视频生成（[video-gen/index.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/index.tsx)、[SmartVideoTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-gen/SmartVideoTab.tsx)）、360度商品展示（[product-360/index.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/product-360/index.tsx)）、图片生成与电商制图（[image-gen/index.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/index.tsx)、[SmartImageTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/SmartImageTab.tsx)、[EcommerceTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/EcommerceTab.tsx)）、数字人三栏工坊（[digital-human/index.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/digital-human/index.tsx)、[TaskQueuePanel.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/digital-human/TaskQueuePanel.tsx)）、AI 导演台（[DirectorDeskTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/director-storyboard/DirectorDeskTab.tsx)）、音乐创作与扒谱（[music-studio/index.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/music-studio/index.tsx)、[TranscribeTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/music-studio/TranscribeTab.tsx)）、语音实验室（[voice-lab/index.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/voice-lab/index.tsx)、[VolcCatalogTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/voice-lab/VolcCatalogTab.tsx)）、视频高清处理与无水印验收台（[video-hd/index.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-hd/index.tsx)、[WatermarkReviewDesk.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-hd/WatermarkReviewDesk.tsx)）；
  - **分析、复刻、剪辑、历史、短剧与 AI 助手**：视频分析（[ExtractTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-analysis/ExtractTab.tsx)、[MotionReplicaTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-analysis/MotionReplicaTab.tsx)）、视频复刻（[WhiteModelTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-replica/WhiteModelTab.tsx)、[PersonReplaceTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/video-replica/PersonReplaceTab.tsx)）、智能剪辑及帧级审片弹窗（[AutoClipTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/smart-clip/AutoClipTab.tsx)、[TaskCenterTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/smart-clip/TaskCenterTab.tsx)、[TalkingClipTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/smart-clip/TalkingClipTab.tsx)、[TemplateGalleryTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/smart-clip/TemplateGalleryTab.tsx)、[ReviewEditorModal.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/smart-clip/ReviewEditorModal.tsx)）、历史项目（[history-projects/index.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/history-projects/index.tsx)）、短剧复刻工坊（[drama-workshop/index.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/drama-workshop/index.tsx)）与 AI 智能助手（[ai-assistant/index.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/ai-assistant/index.tsx)、[SessionSidebar.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/ai-assistant/SessionSidebar.tsx)、[MessageList.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/ai-assistant/MessageList.tsx)）；
  - **微信智能客服、会员/系统中心、后台管理与通用壳层/预览弹窗**：微信客服 6 大子页与短运营子组件（[ConversationsTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/wechat-kf/ConversationsTab.tsx)、[ShortOpsStudioSubTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/wechat-kf/ShortOpsStudioSubTab.tsx)、[ShortOpsTasksSubTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/wechat-kf/ShortOpsTasksSubTab.tsx)、[ShortOpsAccountsSubTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/wechat-kf/ShortOpsAccountsSubTab.tsx)、[WechatLoginTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/wechat-kf/WechatLoginTab.tsx)、[AutoReplyTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/wechat-kf/AutoReplyTab.tsx)、[LlmBrainTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/wechat-kf/LlmBrainTab.tsx)、[DebugTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/wechat-kf/DebugTab.tsx) 等）、系统中心/会员中心（[BrandVersionTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/system-center/BrandVersionTab.tsx)、[OverviewTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/member-center/OverviewTab.tsx)、[ProfileTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/member-center/ProfileTab.tsx)、[WechatBindTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/member-center/WechatBindTab.tsx)）、后台角色与系统中心（[admin/roles/index.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/admin/roles/index.tsx)、[VersionChangelogTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/admin/system-center/VersionChangelogTab.tsx)）、[ModuleWorkspaceShell.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/ModuleWorkspaceShell.tsx)、[GalleryPreviewModal.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/GalleryPreviewModal.tsx) 与 [CharacterDetailModal.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/character-lib/CharacterDetailModal.tsx)。
- **[Verification]**：全站 39 处 `SplitScrollGrid` 断点与列宽一致性静态检查 0 告警；`npm run typecheck && npm run build`（2012 modules）零错误通过。

## [2.0.19] - 2026-12-31

### 多段/批量任务动态超时缩放、导演台与宫格断点抢救及服务自动恢复探活修复
- **[Timeout Scaling] 修复长多段任务 60 分钟硬超时截断问题（[checkpoint_helpers.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/checkpoint_helpers.go)、[video_director.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_director.go)、[retry_handlers_ext.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/retry_handlers_ext.go)、[video_grid.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_grid.go)、[grid_storyboard_gen.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_gen.go)、[ecommerce_ops.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/ecommerce_ops.go)、[video_replica_start.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_clip_ops/video_replica_start.go)、[dh_long_audio.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_avatar_audio/dh_long_audio.go)）**：
  - 新增 `scaledMultiSegmentTimeout` 按待执行分段/格数/槽位数动态计算超时（导演台按待渲染段数 × 20m、下限 90m/上限 12h；宫格合成 15m/格、60m~8h；宫格出图 3m/格、30m~3h；电商套图 5m/槽、60m~4h；原视频分段复刻放宽至 4h；长音频数字人放宽至 3h）。
- **[Checkpoints & Pipeline] 加固断点资产抢救、尾帧提取按需触发与任务终态清理（[video_director_exec.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_director_exec.go)、[video_grid.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_grid.go)、[manager.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/queue/manager.go)、[tasks_checkpoint.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_core/tasks_checkpoint.go)）**：
  - `loadReusableDirectorSegments` 与 `loadReusableGridClips` 放宽至抢救所有非空 `output_asset_id` 且物理文件 `Size() > 0` 的已产出分段（防止被中断或旧重试翻转为 `running`/`failed` 时遗漏），并与 `result_payload.completed_segments` 补缺合并；
  - `executeDirectorPipelineWithOptions` 复用分段仅在下一段需要新渲染（`nextShouldRun`）且开启 `ChainLastFrame` 时提取尾帧，消除前 N 段复用阶段的冗余尾帧请求；
  - `updateTaskProgressSQL` 在任务回到 `queued`/`running`/`segmented` 时清空旧 `finished_at`；`extractCheckpointItems` 改为补齐 `task_segments` 遗漏项并按 `index` 稳定排序。
- **[Auto-Resume & Prod Verification] 修复 `buildAutoResumeProbe` 服务嵌套解包缺陷并原子发布验证（[main.go](file:///Users/gemini/Projects/Own/OPC/backend/cmd/opc-server/main.go)、[auto_resume.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/queue/auto_resume.go)、[main_test.go](file:///Users/gemini/Projects/Own/OPC/backend/cmd/opc-server/main_test.go)、[checkpoint_resume_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/checkpoint_resume_test.go)）**：
  - 修复 `isOnline` 未解包 `HealthSnapshot` 的 `snap["services"]` 嵌套结构及 `default` 分支仅判断 `len(snap) > 0` 的缺陷，完善 `media-worker` 响应检查与 `auto_resume` 可观测日志，并新增对应单元测试；
  - 后端全量 `go vet ./... && go test -race -count=1 ./...`（17 个含测试包 PASS）、前端 `npm run typecheck && npm run build` 与生产原子发布（[deploy_kungong.sh](file:///Users/gemini/Projects/Own/OPC/deploy/deploy_kungong.sh)）全部通过；线上实测 `tsk_3fce65a8-2b1` 在服务重启 3 秒后自动触发续跑，无损复用第 1~10 段已有视频并从第 11/25 段继续渲染。

## [2.0.18] - 2026-12-31

### 全站任务断点保存/双模式恢复、服务重启自动续跑、图片工作台双栏独立滚动及提交后自动重置
- **[Queue & Auto-Resume] 断点保留、优雅停机保护与服务恢复自动续跑（[manager.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/queue/manager.go)、[recovery.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/queue/recovery.go)、[auto_resume.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/queue/auto_resume.go)、[main.go](file:///Users/gemini/Projects/Own/OPC/backend/cmd/opc-server/main.go)）**：
  - 升级 `updateTaskProgressSQL` 与停机生命周期（`BeginShutdown` / `IsShuttingDown`），失败/取消/优雅停机不再将已完成百分比、分段数与局部成果 payload 归零；重启自愈标记 `auto_resume_pending` 并将电商 `queued`/`running` 槽位安全标为 `SERVER_RESTART_INTERRUPTED` 且保留已完成槽位为 `partial_completed`。
  - 启动顺序调整为先 `v1.NewRouter` 注册全部业务处理器再启动自愈与 `StartAutoRecoveryLoop`；集成 SRVOR `HealthSnapshot` 与 MediaWorker `Healthz` 缓存探针，推理服务未就绪时跳过且不消耗恢复次数（上限 3 次），就绪后自动以 `resume` 模式恢复生成并重扣积分。
- **[Checkpoints & Retry API] 全模块分段断点持久化与双模式恢复接口（[tasks_checkpoint.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_core/tasks_checkpoint.go)、[tasks.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_core/tasks.go)）**：
  - `POST /api/v1/tasks/{id}/retry` 支持 `{ mode: "resume" | "restart" }`，任务列表/详情统一返回 `checkpoint` 摘要与局部成果预览清单；`restart` 对 `replica/original_replace` 保留切分点行而不误删。
  - 补全宫格视频合成（[video_grid.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_grid.go)）、导演台复用续跑（[retry_handlers_ext.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/retry_handlers_ext.go)）、宫格分镜图（[grid_storyboard_gen.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_gen.go)）、批量生图/图生图（[image_gen.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/image_gen.go)、[image_edit.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/image_edit.go)）、极速文生首帧复用（[video_gen.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_gen.go)）、数字人分段缓存持久化至工作空间存储（[dh_living_avatar.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_avatar_audio/dh_living_avatar.go)、[dh_pipeline_segmented.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_avatar_audio/dh_pipeline_segmented.go)）、电商 `/retry-failed` 与 `/regenerate`（[ecommerce_http.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/ecommerce_http.go)），以及 `analysis`、`drama`、`character_lib`、`clip/short_ops_render`、`replica/white_model` 原地恢复处理器。
- **[Frontend Studio UX] 双模式断点卡片、图片左右独立滚动工作台与全站提交重置**：
  - 升级 [TaskProgressCard.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/TaskProgressCard.tsx) 与全站 13+ 处重试调用方展示自愈待命横幅、局部成果缩略预览及「继续生成 / 重新生成」按钮。
  - 将图片生成页（[SmartImageTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/SmartImageTab.tsx)、[SmartImageComposer.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/SmartImageComposer.tsx)、[LoraSelectorBar.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/LoraSelectorBar.tsx)、[EcommerceTab.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/image-gen/EcommerceTab.tsx)）重构为「左参数 + 右成品」双栏独立滚动布局，互不影响。
  - 为生图、生视频、导演台、360 展示、数字人、音乐、语音实验室、智能剪辑、导演分镜、高清超分、视频分析/复刻、短剧工坊、模板制模与微信客服短运营补全提交成功后自动重置输入并安全释放 `blob:` URL（保留成品与队列展示）。

## [2.0.17] - 2026-12-31

### 独立登录鉴权体系、RBAC 前台 21 菜单权限、短信与 PNG 防人机验证及工作台收敛
- **[Auth & RBAC] 独立认证页与全站权限细化（`login/`, `rbac_front_menus.go`, `007_rbac_front_menus_and_phone.sql`）**：
  - 新增独立浅紫蓝科技登录/注册页面（`/login`）与全站未登录拦截守卫，新注册用户默认绑定内置 `creator`（创作者）角色且支持用户名或已绑定手机号登录；后台「用户管理」表格及新建/编辑弹窗完整展示与保存手机号并支持唯一性校验。
  - 将前台 21 个一级业务菜单全面纳入 RBAC 细粒度权限（总计 41 项权限点：20 项 `admin:*` + 21 项 `menu:*`，`creator` 默认授予 18 项，禁止停用或删除 `creator` 角色）；前后端接口路由统一按对应菜单权限码实施纵深鉴权。
- **[SMS & Anti-Bot] 蓝队云短信注册验证与纯 Go PNG 防人机弹窗（`sms/`, `auth_sms.go`, `SmsCaptchaModal.tsx`）**：
  - 基于纯 Go 标准库实现蓝队云短信发送与 Redis/内存双写限流（60s 冷却、5 次错码销毁、单 IP 每小时 20 次），并将短信 AK/SK 全面环境变量化；
  - 新增零外部依赖纯 Go 4 位去混淆 PNG 图形验证码引擎与前端防人机弹窗：点击「获取验证码」需先完成图形人机校验，`/api/v1/auth/sms/send` 在手机号查重与发信之前强制单次核销 `captcha_id`/`captcha_code`。
- **[Studio & Docs] 工作台收敛、侧边栏精简与文档同步**：
  - 「图片生成」通道选择器聚焦本土双主力引擎（`Z-Image-Turbo` / `Qwen-Edit-2511`）并兼容历史任务回退；移除前后台侧边栏菜单后的模块数量与编号展示；放宽全站密码规则为 8–128 位含大小写字母与数字；
  - 全面更新 `README.md` 至 `v2.0.17`，同步补齐 [deploy/.env.example](deploy/.env.example) 与 `.gitignore` 仓库安全边界。

## [2.0.16] - 2026-12-30

### 去除「v2.0 成品展厅」菜单、路由、RBAC 权限点与对应接口
- **[Frontend · 菜单与页面清理]**：
  - 移除 [Sidebar.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/layout/Sidebar.tsx) 底部「v2.0 成品展厅」常驻入口、[CommandPalette.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/layout/CommandPalette.tsx) 全局命令面板条目、[history-projects/index.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/history-projects/index.tsx) 顶部快捷跳转按钮，以及 [TopBar.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/layout/TopBar.tsx)、[FrontModuleGuard.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/FrontModuleGuard.tsx)、[login/index.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/login/index.tsx) 与 [modules.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/routes/modules.ts) 中的 `/showcase` 分支和 `SHOWCASE_MENU_SLUG`；
  - 移除 [App.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/App.tsx) `/showcase` 路由，删除 `frontend/src/pages/showcase/` 页面目录；同步将后台角色权限文案与常量（[adminNav.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/admin/adminNav.ts)、[roles/index.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/admin/roles/index.tsx)、[roleConstants.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/admin/roles/roleConstants.ts)）更新为 21 个前台菜单 / 41 项总权限。
- **[Backend · RBAC 与只读展厅接口清理]**：
  - 从 [rbac_front_menus.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/security/rbac_front_menus.go) 与 [rbac_permissions.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/security/rbac_permissions.go) 移除 `menu:showcase` 权限点（总内置权限由 42 项更新为 41 项）；在 [seed_admin.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/db/seed_admin.go) 新增 `DELETE FROM permissions WHERE code = 'menu:showcase'` 幂等清理存量权限与角色关联；
  - 移除 [handlers_core/routes.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_core/routes.go) `/showcase/manifest` 与 `/showcase/files/*` 路由，删除 `showcase.go`、`showcase_files.go`、`showcase_test.go`，并同步更新 [rbac_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/security/rbac_test.go)、[admin_foundation_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_core/admin_foundation_test.go)、[admin_core_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_admin/admin_core_test.go) 与 [router_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/router_test.go)；保留磁盘目录 `output/e2e_showcase/` 不变。
- **[验证]**：全仓残留引用核验通过；前端 `npm run typecheck && npm run build`（2009 modules）零错误通过；后端 `go vet ./... && go test -race -count=1 ./...` 全包 PASS。

## [2.0.15] - 2026-12-30

### 表演、运镜与新媒体技能资产体系化整合（845 条技法库 + 143 条大师词 + 全模块显式/隐式融合）
- **[ETL & 资产库] 从 `docs/SKILL` 清洗构建分层结构化技能资产（保留源档案完整）**：
  - 新增 `scripts/` 清洗构建流水线（[build_prompt_craft_catalog.py](file:///Users/gemini/Projects/Own/OPC/scripts/build_prompt_craft_catalog.py)、[etl_handbook.py](file:///Users/gemini/Projects/Own/OPC/scripts/etl_handbook.py)、[etl_media_packs.py](file:///Users/gemini/Projects/Own/OPC/scripts/etl_media_packs.py)），生成 7 大技能域共 **845 条**结构化技法库 [prompt_craft_library.json](file:///Users/gemini/Projects/Own/OPC/assets/catalog/prompt_craft_library.json)（32 组动态情绪弧线、101 条中英喜怒哀乐表情词典、25 条动作特写与手部/姿态原子库、215 条电影与漫剧运镜模板、401 条电影风格与分镜构图词、39 条 FACS 肌肉规则与负面约束包、32 项新媒体爆款/去 AI 味/短剧智能体技能）；
  - 将 [prompt_library.json](file:///Users/gemini/Projects/Own/OPC/assets/catalog/prompt_library.json) 从 88 条扩充至 **143 条**（新增东方美学电影 9 套、漫剧人设 15 套、微表情表演 15 套、电影级组合运镜 12 套、特效运镜 4 套）；
  - 将 [director_library_v2.json](file:///Users/gemini/Projects/Own/OPC/assets/catalog/director_library_v2.json) 扩充至 **9 套**导演创意策略（追加 `micro-expression-drama` 真人感微表情表演与 `cinema-camera-choreography` 电影级运镜调度）。
- **[Backend · 数据库、检索接口、后台 CRUD 与 AI 引擎注入]**：
  - 新增迁移 [008_prompt_craft_skills.sql](file:///Users/gemini/Projects/Own/OPC/backend/migrations/008_prompt_craft_skills.sql) 与种子自动导入（`prompt_craft_items`），新增公共缓存检索器 [prompt_craft_loader.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/common/prompt_craft_loader.go) 与 [prompt_craft_query.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/common/prompt_craft_query.go)；
  - 新增前台接口 `GET /api/v1/prompt-library/craft` 与 `GET /api/v1/prompt-library/craft/{id}`，升级 `GET /api/v1/prompt-library/prompts` 返回 `categories_by_modality`；新增管理员后台 5 接口 CRUD + 批量启停/删除与审计日志（[prompts_craft.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_admin/prompts_craft.go)、[prompts_craft_ops.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_admin/prompts_craft_ops.go)）；
  - 为 `H3` 单段/长段 AI 写作（[h3_prompt_engine.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/h3_prompt_engine.go)、[video_helpers.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/video_helpers.go)）、AI 导演分镜（[director_storyboard.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/director_storyboard.go)）、宫格拆镜（[grid_storyboard_plan.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/grid_storyboard_plan.go)）与短剧拆解（[drama_worker.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_clip_ops/drama_worker.go)）注入 FACS 微表情/运镜规则与 `emotion_arc_id`/`camera_craft_id`/`three_axis` 参数支持，并在 AI 智能助手（[chat.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_core/chat.go)）注册 `search_prompt_craft_skills` 工具。
- **[Frontend · 统一技法插片器、全工作台显式接入与管理后台]**：
  - 新建通用技法库模态选择器 [PromptCraftPickerModal.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/PromptCraftPickerModal.tsx) 与紧凑触发按钮 [PromptCraftTriggerButton.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/PromptCraftTriggerButton.tsx)，无缝接入提示词库（第 3 锚点 `CraftLibrarySection` + `MasterPromptsSection` 二级分类与分页）、视频智能生成/导演分段/AI 写作三轴滑块抽屉（`AiWriteCraftPanel.tsx`）、图片生成与宫格分镜、AI 影视导演台、全驱数字人、AI 智能助手技能指令库，以及管理后台「提示词与导演资产管理」第 4 Tab `PromptCraftTab` CRUD。
- **[验证]**：后端全包 `go vet ./... && go test -race ./...`（含新增技法库检索、后台 RBAC/校验、H3 三轴注入、AI 助手工具调用测试）与 ARM64 交叉编译全通过；前端 `npx tsc --noEmit && npm run build` 零错误构建。

## [2.0.14] - 2026-12-30

### 启动僵尸任务自愈（Startup Recovery）
- **[Backend · Queue] 新增服务启动滞留任务自愈机制（`recovery.go`, `recovery_test.go`, `main.go`）**：
  - 在 [recovery.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/queue/recovery.go) 实现 `Manager.RecoverStaleTasks`：在 `opc-server` 启动并挂载积分服务后、HTTP 对外监听前，将旧进程重启/强杀遗留的 `queued`/`running`/`segmented` 主任务与 `queued`/`running` 分段（及 `clip_projects`/`drama_projects`/`ecommerce_projects`/`publish_tasks` 运行中中间态）原子收口为 `failed`，保留中断瞬间进度与已完成分段产物（绝不触碰 `pending_review` 与 `completed` 分段）；
  - 按 `params_snapshot._billing.charge_ref_id` 幂等触发预扣积分自动退还，单条退款失败仅告警不阻断其余任务与 SSE `task.failed` 广播；
  - 新增 [recovery_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/queue/recovery_test.go) 验证 SQL 契约、空连接池、退款隔离、SSE 载荷及二次执行幂等性；全包 `go vet ./... && go test -race -count=1 ./...` 全 PASS，热更生产 Go 二进制并恢复 SELinux `bin_t` 重启后，实测自动收口卡死任务 `tsk_a249bc59-e0f`（保留第 1 段 `ast_4dbf7697-5eb`）、4 条残留运行中分段并幂等退还 `60` 积分，公网 `/healthz` 返回 HTTP 200。

## [2.0.13] - 2026-12-30

### 宫格分镜按剧情发展时间线（起承转合）拆镜、根治提示词雷同与画面趋同
- **[Backend · 剧情时间线与防复读引擎]（`grid_storyboard_plan.go`, `grid_storyboard_gen.go`, `grid_storyboard_ops.go`, `grid_storyboard_gen_test.go`）**：
  - 在 `gridStoryboardShotMeta` 及 `PATCH /shots`、`regenerate-cell` 中新增 `story_beat` 剧情节拍字段，内置 `buildNarrativeArcGuide`（按 6/9/18/25 宫格分配起→承→转→高潮→合叙事弧线）；即使仅输入人物外观+环境设定，AI 导演也会自动编排带因果递进与空间转移的完整微电影故事，严禁原地静态摆拍；
  - 落地 `validateGridPlanDiversity`（硬检中文完全同句、超长共享前缀、字面 2-gram Jaccard，以及英文纯动作词 2-gram 与静态人设短语复读）与 `validateGridNarrativeProgression`（核验 `story_beat` 覆盖度与原地站立停滞比例），不达标时自动不带脏种子二次重写，仍不足则由 `enforceShotVisualDifferentiation` 终态兜底；
  - 修复前端 `handlePlan` 与后端重试轮的旧 `seed_shots` 惯性污染 Bug；默认关闭 `consistency_anchor`（回归多机位互异 `Seed` 方案 A），并在开启方案 C 锚定时通过 `shotIsNonFaceScene` 对手部/水洼/微距/背影等非正脸镜头跳过人脸锚定，结合 `styleTail` 保持色调统一。
- **[Frontend · 节拍可视化与表单引导]（`gridStoryboardTypes.ts`, `GridStoryboardTab.tsx`, `GridStoryboardPlannerForm.tsx`, `GridStoryboardShotEditor.tsx`）**：
  - 新增 `story_beat` 类型与单镜顶部可微调「剧情节拍」输入框，移除 `handlePlan` 的 `seed_shots` 回传污染，并更新多机位锚定与时间线拆镜引导文案。
- **[验证与生产实测]**：`go vet ./...` 与 6 项宫格核心 `-race` 单测全 PASS；前端 `npx tsc --noEmit && npm run build` 零错误产出 `assets/index-DeJnHGo6.js`；交叉编译 ARM64 发布至 `/mnt/data/opc/releases/v2.0.14_*`，恢复 SELinux `bin_t` 并重启 `opc-backend.service` 后，生产真实 `Qwen3.8-27B` 对 9 宫格人设推理与 6 宫格侦探剧情两轮 `/plan` 均首轮无回退生成清晰起承转合分镜（`used_fallback=false, repaired=false`），公网 `/healthz` 与 `assets/index-DeJnHGo6.js` 均返回 HTTP 200。

## [2.0.12] - 2026-12-30

### 锁定全站所有富文本及多行输入框固定原始高度
- **[Frontend] 禁用输入区域随文本自动撑高（`AtMentionComposer.tsx`, `theme.css`）**：
  - [AtMentionComposer.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/AtMentionComposer.tsx) 将 `contentEditable` 编辑区由仅设 `minHeight` 调整为固定 `height` / `minHeight` / `maxHeight`（`Math.max(2, rows) * 22 + 18`），超出部分固定高度内部平滑滚动；
  - [theme.css](file:///Users/gemini/Projects/Own/OPC/frontend/src/styles/theme.css) 增加全局规则 `textarea.studio-input { resize: none; overflow-y: auto; }`，保持全站所有多行文本域的原始 `rows` 高度；
  - 通过 `npx tsc --noEmit && npm run build`（2006 modules），发布至 `/mnt/data/opc/releases/v2.0.12_20261230_223500/frontend-dist` 并重启 `opc-backend.service`，公网 `/` 命中 `assets/index-BzMqwG5d.js` 与 `assets/index-DPkalDn1.css`。

## [2.0.11] - 2026-12-30

### 6/9/18/25 宫格分镜整图制作工作台、工作台素材库自动识格调词、局部重绘失真根治与高清放大灯箱
- **[Backend & Visual] 根治局部遮罩重绘灰糊失真（`image_mask.go`, `image_edit.go`, `video_grid_ai.go`, `grid_mask_v2_test.go`）**：
  - 针对自然语言编辑模型 `Qwen-Image-Edit-2511` 去除涂灰预擦除预处理，改为直接向模型提交完整无损原图 + `computeMaskBoundingBox` 精准局部坐标指令，并忽略外层默认画幅锁死第一张参考图精确比例（32 像素对齐）；同时保留 `/internal/v1/media/inpaint-composite` 遮罩外 100% 原图像素保护、`10px` 羽化与 `MAD` 低变化拦截。
- **[Backend & Media] 落地 6/9/18/25 宫格分镜整图制作与素材库自动识格接口（`grid_storyboard_stitch.go`, `grid_storyboard_gen.go`, `grid_storyboard_ops.go`, `router.go`, `grid_storyboard_gen_test.go`）**：
  - 新增 `POST /images/grid-storyboard/plan`（剧情拆镜并输出每镜静帧词与视频动作提示词）、`POST /images/grid-storyboard/generate`（方案 A + 可选首帧视觉锚定方案 C，纯 Go 无缝/细分隔线整图拼接并持久化保存整图 `grid_storyboard` 与单格元数据）、`POST /regenerate-cell` 单格重绘、`PATCH /shots` 提示词保存、`GET /library` 及 `POST /videos/grid-storyboard/inspect-asset`（结合元数据、文件名正则与纯 Go 像素网格边缘能量自动判断 6/9/18/25 宫格并秒调对应提示词）。
- **[Frontend] 宫格分镜图主 Tab、工作台素材库导入与高清对比灯箱**：
  - 新建全屏缩放与修复前后对比灯箱 `ImageCompareLightboxModal.tsx` 升级 `ImageMaskCanvasModal.tsx` 原比例对比点击放大；
  - 新增 `03 · 图片生成 → 宫格分镜图` 主工作台（含拆镜/生图/单格重绘/保存词/首尾帧与导演台直通）及 `04 · 视频生成 → 宫格分镜工作台`「导入素材库分镜」弹窗、自动识格拆格、单镜放大预览，并在 `ScriptViewer.tsx` 与 `asset-lib/types.ts` 补齐直通与筛选入口。
- **[验证与发布]**：全量 Go `go vet ./... && go test -race -count=1 ./...` 全包 PASS；前端 `npx tsc --noEmit && npm run build` 零错误构建（`assets/index-Bndjf_90.js`）；ARM64 交叉编译上传至 `/mnt/data/opc/releases/v2.0.11_20261230_222700`，恢复 SELinux `bin_t` 并仅重启 `opc-backend.service`（未触碰 `opc-media.service`），公网 `/healthz`、`assets/index-Bndjf_90.js` 及新 API 路由均核验通过。

## [2.0.10] - 2026-12-30

### 彻底清除全站源码、资产目录、文档与生产服务描述中的旧品牌字样
- **[Brand & Frontend]（`FullDriveStep2.tsx`, `director_library_v2.json`）**：将全驱数字人台词占位示例文案与导演分镜作品库 `ai-opc-brand-origin` 标题统一规范为 `OPC工作站`。
- **[Docs & Production]（`docs/API_SPEC.md`, `需求文档.md`, `架构设计.md`, `技术决策记录.md`, `output/harvested/*`, `CHANGELOG.md`）**：同步清理全部项目规范与公开资产文档中的旧品牌字样；原子更新生产机前端发布包、资产目录、遗留测试字幕及 OPC systemd 服务描述。

## [2.0.9] - 2026-12-30

### 精简隐藏无意义/未实测 LoRA 并彻底根治全站 `@` 与 `<Picture N>` 引用「`@已失效`」
- **[Frontend · 选项 A LoRA 精简]（`SmartVideoEnginePanel.tsx`, `image-gen/index.tsx`）**：
  - 从「视频生成」主表单隐藏会关闭 Turbo 加速的 4 款「运镜与写实 LoRA」面板及滑块（保留 `form.loraId` 后端字段兼容）；
  - 在「图片生成」新增 `filterValidImageLoras` 过滤 `MiniMax-H3-Image` 及非 `t2i`/`i2i` 条目，仅展示 11 款实测图片 LoRA。
- **[Frontend · 全站 `@` 引用根治]（`atMentionUtils.ts`, `AtMentionComposer.tsx` 及 10 个流转页面）**：
  - 区分 `missing`（仅临时 `ref_`/`f_` 被删槽位红框 `@已移除`）与 `unbound`（未绑槽位 `<Picture/Video/Audio N>` 及未挂载持久化 ID 显示中性虚线 `待绑定` 而非误报 `@已失效`），`applyPickedAsset` 保留六大资产库原始持久化类型；
  - 打通 6 条跨模块流转回填：单段 AI 写作模式与参考图回填及 `fl2va`/`ref2va` 切模式保留（`AiWriteDrawer.tsx`, `SmartVideoTab.tsx`）、导演台打包/复用还原公共区（`video-gen/index.tsx`, `DirectorConsoleTab.tsx`）、方法演练草稿带图入导演台（`director-storyboard/{MethodResearchView,WorksMethodTab,index,DirectorDeskTab}.tsx`）、图片局部重绘/上传替换 `assetId` 自动重写提示词（`SmartImageComposer.tsx`）、视频复刻复用还原三类绑定 ID（`WhiteModelTab.tsx`）。
- **[验证与发布]**：`esbuild` + `node` 7 项 `@` 引用断言全 PASS，`npx tsc --noEmit && npm run build` 零错误构建（1998 modules），发布至 `/mnt/data/opc/releases/v2.0.9_20261230_215905/frontend-dist` 并重启 `opc-backend.service` 后，公网 `/` 命中 `assets/index-B3Zd4UN9.js`、`/healthz` 与 `/video-gen` 均返回 HTTP 200。

## [2.0.8] - 2026-12-30

### 修复全仓 `character_catalog` 遗留 `asset_id` SQL 隐患与视频复刻姿态结构回退
- **[Backend & DB] 修复 `character_catalog` 查询不存在 `asset_id` 列的遗留隐患（`video_replica_white.go`, `assets_io.go`, `assets_media.go`, `replica_char_sql_test.go`）**：
  - 将 `resolveReplicaCharDetail`（`video_replica_white.go:517`）与 `checkAssetReferences`（`assets_io.go:389`）中误查 `asset_id` 的 SQL 修正为 `COALESCE(meta->>'asset_id','')` 与 `meta->>'asset_id'=$1 OR image_path LIKE '%/api/v1/assets/' || $1 || '/%'`，并在后台 `resCheckMediaReferences`（`assets_media.go`）补齐同口径引用拦截；
  - 扩展 `findLocalCatalogCharacter` 补充检索 `catalog/pose_structures.json`，新增 `TestFindLocalCatalogCharacterIncludesPoseStructures` 回归验证 `pose_042` 加载；全仓审计已无任何 `character_catalog` 裸查 `asset_id` 列；
  - 生产库 `opc-postgres`（PostgreSQL 16）只读 `EXPLAIN` 验证两类查询计划通过，`go vet` 与 16 包 `go test -race` 全 PASS，交叉编译 ARM64 原子热更 `opc-backend.service`，公网 `/healthz` 返回 HTTP 200。

## [2.0.7] - 2026-12-30

### 修复 MiniMax-H3 导演台带图 AI 写作报 400 `image_url.detail` 校验失败
- **[Backend] 修正多模态 VLM `image_url.detail` 参数（`h3_prompt_engine.go`, `h3_v2_test.go`）**：
  - 修复 `callH3ChatPrompt` 构造 `image_url` 内容块时误传 `"detail": "default"` 导致本机 `:29101` `qwen3.8-27b` 触发 Pydantic `literal_error`（HTTP 400）的缺陷，统一改为 OpenAI 协议标准值 `"auto"`，覆盖单段/长视频所有带图模式（`i2va`、`fl2va`、`l2va`、`ref2va`）；
  - 在 `TestH3PromptRewriteEndpointSelfRepairAndAdProfile` 补充 `l2va` 单图与 `ref2va` 多图 `image_url.detail == "auto"` 断言，`go vet ./...` 与全量 16 包 `go test -race -count=1 ./...` 全部 PASS；交叉编译 ARM64 并原子热更生产 `opc-backend.service`（SHA-256 `8cceb6dcfa3081d600d5ab0f9e23bccd75e105a76670e67f66b503ff0bc23b4b`），本地及公网 `/healthz` 均返回 HTTP 200。

## [2.0.6] - 2026-12-30

### 方案 3 恢复 `Z-Image-Turbo`、后端 NPU 2 自动切卡容错与全站 `@` 选择姿势失效彻底修复
- **[SRVOR & Recovery] 恢复生产机 `Z-Image-Turbo` (:29103) 并落地 `npu5_switchd` 自动切卡重试与中文容错（`srvor/client.go`, `srvor/npu_switch.go`, `srvor/image.go`, `srvor/npu_switch_test.go`）**：
  - 核查并确认生产机 NPU 2 已切回 `dual-resident`（`srvor-z-image :29103` 与 `srvor-qwen-edit :29105` 均健康在线），实测 `POST http://127.0.0.1:29103/v1/images/generations` 返回 HTTP 200 及有效 PNG（`787,271 B`）；
  - 在 `srvor.Client` 新增 `switchMu` 并发互斥锁与 `ensureNPU2Mode`：`GenerateZImage` / `GenerateH3Image4K` 遇到上游拒连或 `502`/`503` 时，携带本地 `/mnt/data/srvor/webui/data/switch_token` 调用 `npu5_switchd` 自动切至 `dual-resident` / `h3-image-4k` 并轮询等待就绪后自动重试；若权重未就绪或切卡失败，返回包含原因与建议切换 `Qwen-Edit-2511` 的中文报错（绝不泄露令牌）。
- **[Frontend & Backend] 修复全站 `@` 选择姿势显示红框「@已失效」与跨库加载缺陷（`atMentionUtils.ts`, `AtMentionComposer.tsx`, `CommonAssetsBar.tsx`, `DirectorConsoleTab.tsx`, `helpers_prompt.go`, `image_edit.go`, `mention_pose_fix_test.go`）**：
  - 根治 `AtMentionComposer` `applyPickedAsset` 中 `await` 微任务 + 旧闭包 + `lastRenderSigRef` 导致的 DOM 死锁闪红问题，同步支持 `sanitizeMentionLabel` 与 `optionsSignature` 动态重绘；修正 `atMentionUtils.ts` `resolveTokenMetadata` 对 `asset` 跨库引用的误判；
  - 修复 `CommonAssetsBar` 与 `DirectorConsoleTab` 非函数式状态覆盖抹掉已挂载参考资产的同类 Bug；
  - 修复后端 `helpers_prompt.go` `@[image:...]` 回退角色/姿态及 `character_catalog` 错误查询列 `asset_id`（应为 `meta->>'asset_id'`）缺陷，补齐 4,070 参考图库兜底与 `image_edit.go` 多图按 ID 去重；全量 Go 16 包 `-race`、`tsc --noEmit`、`vite build`（1998 modules）及 `atMentionUtils` 逻辑校验全过，完成原子热更新并公网核验通过。

## [2.0.5] - 2026-12-30

### 拉平桌面端 3 项差异：解锁 ARM64 无头 Chromium 原生渲染、YuNet ONNX 人脸追踪与配乐侧链闪避
- **[Media-Worker & Infra] 解锁 13 套口播模板原生 Chromium 渲染（`chromium_cdp.py`, `chromium_motion.py`）**：
  - 在生产机 openEuler 22.03 ARM64 安装 `libatomic` 与纯 CPU `Chrome Headless Shell 161.0.8219.4` 至 `/mnt/data/opc/browsers`（`ldd` 零缺失依赖），配置 `OPC_CHROMIUM_BIN` 仅重启 `opc-media.service`（不扰动 `opc-backend` 及 NPU 容器）；
  - 强化 `HeadlessChromiumSession` 兼容 `chrome-headless-shell`、stderr DevTools 端口正则解析与异常自清理，完善全中文字体 CSS 回退链，实测 `stage-performance` 与 `liquid-prism` 均以 `chromium_motion` 渲染输出 `1280×720@24fps` 且中文无方框乱码。
- **[Face-Tracking] 人脸追踪升级为 YuNet ONNX 深度学习模型（`assets/models/face_detection_yunet_2023mar.onnx`, `face_follow.py`）**：
  - 引入 MIT 许可 OpenCV 官方 `face_detection_yunet_2023mar.onnx`（227 KB）优先执行 `cv2.FaceDetectorYN` 检出与 5 关键点眼鼻纵向构图（保留 Haar + `cv2.Sobel` 显著性二级兜底），真实口播视频实测 `detector_backend="yunet"`、`detection_ratio=1.0`。
- **[Audio Mastering] FFmpeg 4.2.4 兼容配乐侧链闪避与防削波限幅（`edit_render.py`, `schemas_media.py`, `routes.py`）**：
  - 新增 `bgm_ducking=True` 默认开启 `aformat(fltp)` + `sidechaincompress` 侧链闪避、`amix` + `volume=2.0` 响度回补及 `alimiter(limit=0.84, level=false)` 母带限幅；实测人声期 880Hz BGM 压低 **`-19.66 dB`**、峰值 **`-5.75 dBFS`**（零削波）；本地与生产机 `pytest` 全套 **38/38 PASS**，`ruff`/`mypy` 0 错。

## [2.0.4] - 2026-12-30

### 「人物图配音」默认接入 Wan2.2-S2V-14B 自动活体驱动、修复 `translate-zh` 字幕识别语种并重制 Wave B 口播成品
- **[Backend] 口播人物图配音自动活体驱动与译中语种归一化（`clip_talking_avatar.go`, `clip_render.go`, `talking_avatar_driver_test.go`, `lipsync_subtitle.go`, `srvor_extra_test.go`）**：
  - `POST /api/v1/clips/talking-render` 在「人物图配音」（`image_audio`）模式下默认调用本机 NPU 3 `:29132` `Wan2.2-S2V-14B`（半身/全身自然手势）生成活体底片后再套用动效模板与洁净母版渲染，失败时自动降级 `Ditto 6DoF Full-Head` 或静态图，纯音乐模式自动保留静态图；
  - 新增 `normalizeTalkingASRLangs` 与 `normalizeSubtitleLangs` 收口 `:29196` 字幕提取/烧录白名单（`{zh, en}`），将 `translate-zh` 缺省 `"auto"` 转为 `"zh,en"`，彻底解决英文语音被 `:29196` 拒收 HTTP 400 导致 0 字幕的问题，并补齐单元测试。
- **[Frontend] 口播引擎/景别选择与展厅文案更新（`smart-clip/{types.ts,TalkingClipTab.tsx}`, `showcase/catalogMeta.ts`）**：
  - 在「人物图配音」模式补充 3 选 1 动态驱动引擎（默认 `Wan2.2-S2V-14B` + 景别切换、`Ditto 6DoF`、`静态图快速铺底`），支持参数快照持久化与复用；同步更新展厅 Wave B 动态口播说明。
- **[Showcase & QA] 端到端重制 4 份 Wave B 动态口播成片并同步线上展厅**：
  - 端到端重制 `talking_glass_orbit.mp4`（`11.375s`, `1.82MB`, `MAD=13.164`, `max_adj_diff=4.008`）、`talking_infographic_spectrum.mp4`（`11.375s`, `1.20MB`, `MAD=4.842`, `max_adj_diff=2.628`）、`talking_translate_zh.mp4`（`7.75s`, `704KB`, `MAD=4.128`, `max_adj_diff=2.348`, `translated_to_zh=true`, 4 条中文译制字幕）及 `talking_adu_stage.mp4`（`11.375s`, `748KB`, `MAD=28.707`）；全量 16 包 `go test -race` PASS，零重启 `opc-media` 及 NPU 容器完成线上展厅同步。

## [2.0.3] - 2026-12-30

### 后台角色权限细化、新用户注册短信验证与独立登录页面上线
- **[Database & RBAC] 创作者默认角色锁定与全量 22 项前台菜单 RBAC 控制（`rbac_front_menus.go`, `rbac.go`, `seed_admin.go`, `roles.go`, `007_rbac_front_menus_and_phone.sql`）**：
  - 扩展内置权限字典至 **42 项**（保留 20 项 `admin:*` 后台管理权限，新增 22 项 `menu:*` 前台菜单权限覆盖 21 个业务模块及 `menu:showcase` 成品展厅）；
  - 内置 `creator` 角色默认赋予 19 项常规前台菜单（不含默认收归后台的 `prompt-library`/`api-config`/`system-center`）且受后端与界面双重保护禁止停用与删除；
  - 新增 `common.RequireAnyPermission` 纵深防御中间件覆盖 4 大业务子包专属功能接口，支持无缝兼容历史角色数据与实时权限热失效。
- **[SMS & Auth] 移植蓝队云注册短信验证与手机号登录闭环（`internal/sms/`, `handlers_core/{auth.go,auth_sms.go,member.go}`）**：
  - 完整移植 `docs/sms.go` 蓝队云 HMAC-SHA1 HTTP RPC 客户端至 `internal/sms`（无第三方 SDK 依赖），内置 60s 发送冷却、5 分钟有效期、最多 5 次错码自毁、单 IP 小时限流及脱敏日志；
  - 新增 `POST /api/v1/auth/sms/send` 公开接口，改造 `POST /api/v1/auth/register` 强制核验 11 位手机号与 6 位短信验证码并锁定分配 `creator` 角色；`handleLogin` 支持用户名或已绑定手机号登录。
- **[Frontend] 独立浅紫科技登录页、全站未登录拦截与后台角色菜单权限矩阵（`pages/login/`, `RequireAuthGuard`, `FrontModuleGuard`, `pages/admin/roles/`）**：
  - 落地独立 `/login` 页面（复刻参考图一「无限 TOKEN · OPC社区软硬件一站式解决方案」浅紫网格视觉，移除右侧服务器图标并以高质感磨砂白登录/短信注册卡片代替）；
  - 全站工作台与后台路由统一配置 `RequireAuthGuard` / `AdminGuard` 强制跳转 `/login`，所有 22 个前台模块均由 `FrontModuleGuard`、`Sidebar`、`CommandPalette`、`CreatorSpaceMenu` 与 `TopBar` 依据角色权限精确管控；
  - 后台「角色权限」矩阵分区展示前台 22 项菜单与后台 20 项管理权限并支持「全选前台 / 创作者默认 19 项 / 清空前台」一键配置；用户目录支持手机号展示与模糊检索；
  - 统一升级全站密码校验规则为 **8–128 位且包含大小写字母和数字**（不强制特殊符号，登录框不限制长度），注册与后台创建用户界面均新增「重复密码」一致性校验。

## [2.0.2] - 2026-12-30

### 根治动态口播模板开场闪烁、块状撕裂与 2.2s 突跳缺陷（`Media-Worker` 热修上线）
- **根因排查与核心修复（`media_helpers.py`, `glass_orbit_sdf.py`, `cards_subtitles.py`, `glass_orbit.py`, `renderer.py`）**：
  - 修复 `extract_first_frame_rgb` 默认 `ImageOps.fit` 将 `9:16` 竖屏人像裁切成巨型半身大头照去做 `RMBG`，导致与 `compose_blurred_stage` 舞台坐标系严重错位问题（新增 `contain_blur` 与 `contain_pad` 分离对齐，`renderer.py` 改用 `ImageOps.pad`）；
  - 重构 `HeadFlowTracker` 为纯 Alpha 遮罩传播器（新增 `alpha_mask_for_frame` 仅覆盖顶部 `54%` 并在尾部 16px 渐变淡出，帧差 `< 0.8` 时保持连续平滑遮罩、光流更新结合 `0.75/0.25` 时序融合，彻底废除低帧差切回静态 `base_fg` 及下半屏硬拼接）；
  - 修复 `cards_subtitles.py` `draw_hero_title` 整图 RGB 盖图 bug，改为仅用单通道 Alpha 对标题文字图层执行 `(1 - fg_alpha)` 镂空遮挡，保留动态人物 100% 原始实时帧像素；
  - 新增防闪烁跳帧回归用例 `test_glass_orbit_portrait_to_landscape_no_flicker_or_crop_mismatch`（[test_waveb_ecom_talking.py](file:///Users/gemini/Projects/Own/OPC/media-worker/tests/test_waveb_ecom_talking.py)）。
- **验证、热部署与重制实测**：
  - `ruff check`、`mypy`（49 files）0 错，本地（`12.57s`）与生产机 openEuler（`50.35s`）`pytest` 全套 **35/35 PASS**；仅热重启 `opc-media.service`（不扰动后端及 NPU 容器）；
  - 复用 3 份裸片重制新版「玻璃星轨」对比成片并逐帧核验：`ditto` `max_diff` 由 `26.62` 降至 **`2.558`**（`t=2.2s` `1.762`）、`wan22` 由 `28.20` 降至 **`4.100`**、`h3` 由 `32.19` 降至 **`3.329`**，已更新生产展厅 `/showcase`。

## [2.0.1] - 2026-12-30

### SPA 防缓存策略修复与「v2.0 成品验收展厅」全链路交付
- **[Backend] SPA 入口禁缓存与受鉴权成品展厅接口（`router.go`, `handlers_core/showcase.go`, `handlers_core/showcase_files.go`, `handlers_core/routes.go`）**：
  - 改造 `mountSPA` 静态托管策略：对 `index.html` 与所有 SPA 历史路由回退通过 `http.ServeContent` 直接输出 `200` 并强制写入 `Cache-Control: no-cache, no-store, must-revalidate`、`Pragma: no-cache` 与 `Expires: 0`；对 `/assets/*` 哈希分包写入 `public, max-age=31536000, immutable`；
  - 新增 `GET /api/v1/showcase/manifest` 与 `GET/HEAD /api/v1/showcase/files/*` 受鉴权只读接口，读取服务器 `/mnt/data/opc/storage/e2e_showcase/`（及本地 `output/e2e_showcase/`）32 项 / 48 文件端到端真实成品，支持 `?thumb=1` 缩略图、MP4/MP3 `206` 拖拽、防路径穿越与 `?download=1` 原文件下载；新增 `TestMountSPACacheControlHeaders` 与 `TestShowcaseManifestAndFilesSecurity` 单测。
- **[Frontend] 新增「v2.0 成品验收展厅」页与全员直达入口（`pages/showcase/`, `App.tsx`, `Sidebar.tsx`, `TopBar.tsx`, `history-projects/`）**：
  - 交付 `/showcase` 页面，按 Wave A/B/C 与视频/图片/音频/报告工程包分组检索 32 项成品，支持页内视频/音频播放、大图灯箱预览、JSON/MD/OTIO 格式化预览及一键下载，严格使用语义主题变量（0 硬编码色值）；
  - 在 `Sidebar` 底部新增全员常驻「v2.0 成品展厅」入口，并在 `TopBar` 面包屑与 `/history-projects` 顶部添加直达跳转。
- **[Release & Repo] 公网热更新、忽略规则规范与 Git 全量同步**：
  - 本地 `go test -race` 15/15、`tsc` + `vite build`（1992 modules）、`pytest` 34/34 全绿后原子更新 `opc-server` 与 `frontend-dist` 软链；公网实测 `/` `/showcase` `/smart-clip` 均 `no-cache, no-store, must-revalidate`，`/api/v1/showcase/manifest` 鉴权与 `32 项 / 48 文件`、`Range 206`、`thumb=1` 全部通过。
  - 更新 `.gitignore` 过滤 `docs/*.pptx`、`output/templates/previews_v2/`、`output/e2e_showcase/*`（保留 `manifest.json`）及大体积 `.ttf` 字体，同步更新远程 `CHANGELOG.md` 并推送 `main` 分支。

## [2.0.0] - 2026-12-30

### Wave C（M4 v1.9.3 + M5 v2.0.0）：智能剪辑 v2、AI 助手工具调用、四维/粘土白模/Ref2VA、短剧 URL 与系统能力矩阵
- **[Database] 增量迁移 `006_v2_clip_ranges_revisions.sql`（自动落库 PostgreSQL 16）**：
  - 幂等扩展 `clip_candidates`（`ranges_json`/`face_track_meta`/`review_notes`/`version_tag`）、`clip_projects`（`project_meta`/`export_history`）、`clip_versions`（`diff_summary`）、`publish_analytics`（`ctr_rate`/`completion_rate`/`conversion_count`/`diagnosis_json`）、`wechat_kf_channels`（`sync_error_count`）与 `media_assets`（`compliance_meta`）；
  - 新建 `kf_sync_dead_letters`、`social_token_refresh_jobs`、`director_pack_revisions`、`asset_lineage_edges` 及 `points_ledger` 复合覆盖索引 `idx_points_ledger_ws_created_type`。
- **[Media-Worker] FFmpeg 4.2.4 精准剪辑、OpenCV 5.1 显著性追踪、粘土白模与安全下载（`edit_render.py`, `face_follow.py`, `depth_ops.py`, `ytdlp_ops.py`, `doc_extract.py`, `scene_upscale.py`, `exporters/{jianying,otio}.py`）**：
  - 重构 `edit_render.py` 输入级 `-ss/-t` 精准定位修复 FFmpeg 4.2.4 时长溢出；`face_follow.py` 兼容 `opencv-python-headless 5.1.0` 无 `CascadeClassifier` 场景平滑切换 `cv2.Sobel` 显著性追踪，支持 `face_track`/`portrait_follow`/`dual_split`、`ranges_json` 与 `atempo`；
  - 新增 `POST /internal/v1/white-model`（优先 `:29196` `Depth-Anything-V2-Small`，离线降级 `cpu_clay_normal_ao` 粘土白模）与 `POST /internal/v1/video/download-url`（`yt-dlp` SSRF/禁 `--exec`/时长/体积熔断）；强化 `doc_extract.py` 防 Zip Bomb/XML 实体拦截、多轨剪映/OTIO 导出及 `scene_upscale.py` 2K 元数据。
- **[Backend] 智能剪辑 v2、AI 工具流、Ref2VA 规范与血缘/v2.0.0 矩阵（`handlers_clip_ops/`, `handlers_core/`, `internal/srvor/`, `internal/media/client_clip_v2.go`）**：
  - 落地 100 素材/3 模式/多机位同步、`Qwen3.8-27B` Local-First 语义高光与风险词标黄、多区间审片拆段合并、版本 `diff_summary` 回滚、`bundle_media` 剪映/OTIO/洁净版/SRT 导出（修复多段导出归零与补齐 `Speed`/`Keyframes` 透传）、`publish_analytics` AI 复盘诊断与短剧 `yt-dlp`/三视图入库；
  - 严格对齐 SRVOR `:29102` Ref2VA（`input_references` + `<Picture i><Video 1><Audio 1>` + 单路 `lora`，禁发无效字段）；升级 AI 助手 SSE `chat.tool_call`/`chat.handoff`、原片分段替换消费 `chr_*` 角色与血缘防穿越、历史血缘与 `v2.0.0` 系统矩阵 `/system/matrix`。
- **[Frontend] 智能剪辑 v2 与 8 大中枢/分析/复刻/短剧/高清/系统矩阵页面全面升级（`smart-clip/`, `ai-assistant/`, `video-analysis/`, `video-replica/`, `drama-workshop/`, `history-projects/`, `video-hd/`, `system-center/`, `api-config/`）**：
  - 落地帧级多区间与 5 构图审片台、AI 工具进度与 Handoff 卡片、四维拆解（粘土白模/深度/曲线/分镜）、双页 `@角色+@白模` 六大库集成、短剧 `yt-dlp` 与三视图、血缘图谱、`v2.0.0` 算力面板与双主题零硬编码色值。
- **[QA & Release] 全量回归、线上 3 项热点缺陷热修与生产机 34/34 `pytest` 原子发布 `v2.0.0_20261230_013305` 通过**：
  - 修复 Wave C 实测检出的 3 项跨端缺陷并完成热部署：`rmbg_client.py` 遇 `transparent` 400 自动双纯色无损还原 RGBA；`depth_ops.py` `/depth` 改传 `:29196` `mode="full_clay"`；`clip_project_render.go` 与 `edit_render.py` 实现多区间/相对字幕隔离去重与竖屏 9:16 避头点折行（`FontSize=13`, `<=12` 字符）；`srvor/image.go` `UpscaleImage2K` 按长边 `2048` 32px 对齐换算（失败自动降档 `1536` 重试）；
  - `backend` `go vet ./...`、15/15 可测包 `go test -race -count=1 ./...` 与 ARM64 编译（16M）全 PASS；`frontend` `npx tsc --noEmit` 0 错、`npm run build`（1986 modules）PASS；`media-worker` 本地 **34/34** 与生产机 openEuler ARM64（FFmpeg 4.2.4 + OpenCV 5.1.0）全套 4 文件 **34/34 PASS**（`35.70s`）；
  - 公网 `/healthz` 与 `/api/v1/public/bootstrap` 确认 `v2.0.0` 在线（`11/11` 模型、`6` 张 NPU），全部前端路由、新版分块及 17 个鉴权新/升级路由均实测通过。

## [1.9.2] - 2026-12-30

### Wave B（M2 v1.9.1 + M3 v1.9.2）：口播 19 套 4 引擎质变、电商超长图、企微/抖音/微信闭环、4,070 角色库与数字人/音色升级
- **[Infra & Assets] 宿主机纯 CPU 基建与 4,070 参考图库（`reference_gallery_index.json`）**：
  - 生产 `/mnt/data/opc/media-venv` 安装纯 CPU `opencv-python-headless==5.1.0.95` 与 `yt-dlp==2026.12.12`，系统就绪 `NotoSansCJKsc`/`wqy-zenhei`/`wqy-microhei` 中文字体；落盘 `assets/catalog/reference_gallery_index.json`（1,499 人像 + 1,164 姿态 + 1,407 服饰 = 4,070 项，标注 `nsfw_flag`），并将 1,499 CC0 人像（2,998 文件 / 4.6G）并发落盘至服务器。
- **[Media-Worker] 19 套口播 4 引擎渲染器、译中与电商排版（`ecommerce_compose.py`, `templates/*`, `translate_ops.py`, `chromium_motion.py`, `routes.py`）**：
  - 新增 `POST /internal/v1/media/ecommerce-long-image`（微信暗金 `#071522/#C8FF36`、小红书暖粉 `#FFF4ED/#FF4F68` `1080×auto` PNG）与 `/ecommerce-delivery-pad`（`1080×1440` `3:4` 高斯模糊无裁边延展）；
  - 解耦 19 套原版口播 + 6 套基线（共 25 套），实现 `glass-orbit`（SDF 毛玻璃 + Farneback 光流遮罩）、信息图 4 引擎（声波/频谱/流程图/数字点阵，已修复 FFmpeg 4.2.4 `showfreqs` 兼容）、`translate-zh` 译中烧录及 Chromium/13 套独立矢量双轨渲染。
- **[Backend] P0 企微/抖音/微信闭环、电商/360°、4,070 方案 A 与数字人/音乐/语音全本地细节**：
  - **企微 & 微信 & 抖音**：落地 `kf_wecom_client.go` 令牌缓存/`sync_msg`/`send_msg`、`reply_delay_ms` 防抖合并与严格加密回调防明文旁路（403）；微信扫码 OAuth2 公开回调/解绑/同步昵称；抖音两阶段 OAuth2、`io.Pipe` 流式上传、`/api/douyin/v1/video/{upload_video,create_video}/`、`social_publish_ledger` 防搬运与日限 75 条、1080×1920 成片；
  - **电商/360°/口播/角色治理**：9 平台（含 `xiaohongshu`）、8 节防幻觉文案白名单、SHA-256/`client_request_id` 幂等、错误分级熔断与单槽重绘；360° 24fps 帧校验与背面确认；19 套口播零手填 ASR+LLM 提炼；4,070 参考图库安全代理（禁重定向/≤12MB/魔数/`nosniff`/磁盘缓存）与后台开关/审计；
  - **数字人/音乐/语音**：全驱默认走本机 `Wan2.2-S2V-14B`/Ditto、`chuangxiang_v2` 协议与 `POST /api/v1/digital-human/full-drive/match-actions`；经典 5 模式补齐 11 语种/6 预设/辅助侧脸/24fps 对齐；民乐防错译二次自纠与 `actual_style`；94 条火山目录双鉴权及 SSRF/重定向拦截。
- **[Frontend] 口播零手填、电商/企微/抖音/引导流、数字人 6 模式与 4,070 角色全量升级**：
  - 升级 `smart-clip/`（19 套+51 样片双画幅播放）、`image-gen/Ecommerce*.tsx`（9 平台/`11=3+3+3+2` 等拆分/超长图预览/单槽重绘）、`wechat-kf/`（3 栏联调/转人工规则/抖音两阶段 OAuth）、`member-center/` & `CreatorSpaceMenu`（微信弹窗闭环与 9 大任务引导流）、`digital-human/`（多语种混排 WAV 拼接/直录克隆/防闪屏）、`character-lib/`（4,070 筛选与 5 大 Handoff）、`music-studio/`、`voice-lab/` 与 `admin/assets/`。
- **[QA & Release] 全量回归与原子发布 `v1.9.2_20261230_002747` + 生产 FFmpeg 4.2.4 复测通过**：
  - `backend` `go vet ./...` 与 14 包 `go test -race -count=1 ./...` 100% PASS，ARM64 编译通过；`frontend` `npx tsc --noEmit` 0 错、`npm run build`（1972 modules）通过；`media-worker` 本地 `pytest -v` 26/26 PASS、生产机 FFmpeg 4.2.4 实测新增 `test_inpaint_grid.py` + `test_waveb_ecom_talking.py` 13/13 PASS；
  - 公网 `/healthz` 与 `/api/v1/public/bootstrap` 确认 `v1.9.2` 在线（`11/11` 模型、`6` 张 NPU），全部前端路由、新版分包、样片、3 个公开回调（`400` 参数校验）与 21 个鉴权新路由（`401` 拦截）核验通过。

## [1.9.0] - 2026-12-29

### Wave A（M1）：H3 5模式导演引擎、视频提速、宫格分镜闭环与局部 Mask 重绘（Backend, Media-Worker, Frontend & Assets）
- **[Database & Assets] 增量迁移 `005_v2_protocol_director_assets.sql` 与 4 大全量资产包**：
  - 幂等扩展 `wechat_kf_channels`、`kf_messages`、`social_accounts`、`ecommerce_projects`、`director_scripts`、`character_catalog` 及新建 `social_publish_ledger`（自动迁移执行完毕）；
  - 落盘 `director_library_v2.json`（5 原则/7 创意策略/9 生产母版/8 标杆作品/15 毫秒模板/49 合规来源）、`volc_voices_94.json`（94 音色）、`ecommerce_variants.json`（9 平台及超长图规范）、`output/templates/previews_v2/`（178 个 jpg+mp4 样片）与 `media-worker/assets/motion-packs/`（49 套动效包）；同步落盘 `docs/整改优化方案_v2.0.md`。
- **[Backend & Media] Local-First 全本地算力全链路升级（`handlers_visual/`, `media/client.go`, `media-worker/src/image_inpaint_ops.py`）**：
  - **H3 5 模式与导演分镜**：新增 `h3_prompt_engine.go`/`h3_prompt_validator.go` 与 `POST /api/v1/prompts/h3-rewrite`（支持 `t2va`/`i2va`/`fl2va`/`l2va`/`ref2va`、对齐首句、对白标签与确定性修复）；升级 `director_catalog.go`/`director_storyboard.go`/`director_validator.go`，实现 `NormalizeShotTimeline` 0.000 覆盖校验、偏移归零与二轮自修；
  - **极速文生与导演台**：新增 `fast_t2v` 模式（Z-Image-Turbo 首帧联动 SSE 预览 + H3 `fl2va` 4 步极速）、导演台 `selected_segment_indices` + `reuse_task_id` 局部重跑、9 图+3 视频+3 音频与分段直链即刻可播；
  - **宫格与局部 Mask 闭环**：新增 `media-worker` `/internal/v1/media/{grid-split,inpaint-prepare,inpaint-composite}`（含纯 NumPy 降级连通域去圆镜号与 `low_change` MAD 拦截）及后端 `POST /api/v1/director/{storyboard-shots,image-repair-plan,image-repair-review}` 与局部重绘掩码校验。
- **[Frontend] 富文本 `@` 芯片、局部涂抹重绘弹窗与三大核心工坊升级**：
  - 升级 `AtMentionComposer` 行内芯片、中文零空格 `/@([^\s@<]*)$/` 触发、六大资产库 `AtMentionPickerModal`；新建 `ImageMaskCanvasModal` 打通框选涂抹、AI 诊断、局部重绘与解剖复审；
  - 全面升级 `/image-gen`、`/director-storyboard`（4 Tab 与 5 教学区块、Z-Image 首帧与带首帧送入导演台自动升档 `i2v`）与 `/video-gen`（极速文生推荐、宫格裁边/去镜号/逐镜 AI/保留生成、导演台局部重跑与高级参数透传）。
- **[QA & Release] 全量回归与原子发布 `v1.9.0_20261229_232340` 通过**：
  - 后端 `go vet ./...`、`go test -race -count=1 ./...`（14 包全 PASS）及 `ARM64` 交叉编译通过；前端 `npx tsc --noEmit && npm run build`（1945 modules）通过；媒体侧车本地 `pytest -v` 19/19 通过（远端纯 NumPy 路径新增 `test_inpaint_grid.py` 6/6 通过）；
  - 原子发布并仅重启 `opc-media.service` 与 `opc-backend.service`，公网 `/healthz` 与 `/api/v1/public/bootstrap` 确认 `v1.9.0` 在线（`11/11` 模型、`6` 张 NPU），核心页面、新版 JS 分包与 `previews_v2` 样片 `HTTP 200`，新版鉴权接口均正确返回 `401` 拦截。

## [1.8.3] - 2026-12-26

### 修复前台图片生成大图预览弹窗关闭按钮位置（Frontend Hotfix）
- **[Frontend] 调整 `GalleryPreviewModal.tsx` 关闭「X」按钮至弹窗整体右上角**：
  - 为弹窗外层容器增加 `relative` 定位，将关闭按钮（附 `title="关闭 (Esc)"`）从左侧预览区移至弹窗整体右上角（`z-20`），同时为右侧参数栏顶部标题区域增加 `pr-10` 防遮挡间距。
- **[QA & Release] 构建与原子发布 `v1.8.3_20261226_182752` 通过**：
  - 前端 `npx tsc --noEmit` 与 `npm run build`（1926 modules，产出 `assets/index-Dp_57Sua.js`、`image-gen-uDWlZaXo.js`）通过；原子发布并仅重启 `opc-backend.service`，公网 `/healthz`、`/api/v1/public/bootstrap`（`v1.8.3`、`11/11` 模型、`6` 张 NPU）与 `/image-gen` 均 `HTTP 200`。

## [1.8.2] - 2026-12-26

### 后台「AI 成品库」精简为单一删除按钮并支持级联清理前台生成物（Backend & Frontend）
- **[Backend] 公共输出裁剪能力与后台生成品级联清理事务（`internal/api/common/task_output_prune.go`, `handlers_admin/assets_output_cascade.go`）**：
  - 将 `PruneTaskOutputAsset` 与新增的 `PruneEcommerceProjectSlots` 下沉至 `internal/api/common` 供前后台统一复用；
  - 新增 `resDeleteMediaAssetCascade` 事务引擎并接入 `DELETE /api/v1/admin/assets/media/{id}?cascade_output=1`（`handlers_admin/assets_media.go`）及 `POST /api/v1/admin/assets/media/batch-delete`（`cascade_outputs: true`，`handlers_admin/assets_batch_media.go`）；
  - 确认删除后台生成成品时，自动在同一行锁事务内级联清理所属用户前台对应的 `generation_tasks` / `task_segments`（多图批量任务逐张裁剪并推进 `output_asset_id`/`output_url`，末张清空再删任务行）、`ecommerce_projects` 对应槽位（末个有效槽位清空再删项目）、`clip_candidates` / `clip_projects` / `publish_tasks` / `motion_templates` 引用、`media_assets` 及磁盘文件与工作空间存储配额。
- **[Frontend] 后台成品库单卡与批量栏精简为唯一删除按钮（`admin/outputs/`, `admin/api/assetsMediaApi.ts`, `admin/assets/mediaBatchHelper.ts`）**：
  - 移除 `OutputAssetCard.tsx` 原有的「引用保护删」「强制清理」双按钮及 `outputs/index.tsx` 的双批量删除分支，仅保留单一「删除 / 批量删除」按钮与明确二次确认文案；确认后同步清理所属用户前台对应生成物并汇总反馈清理数量。
- **[QA & Release] 全量测试、原子发布 `v1.8.2_20261226_182053` 与公网验收通过**：
  - 新增 `common/task_output_prune_test.go` 与级联接口 RBAC 测试，执行 `gofmt`、`go vet ./...`、全量 14 包 `go test -count=1 -race ./...`、`ARM64` 交叉编译及前端 `npx tsc --noEmit && npm run build`（1926 modules，产出 `assets/index-C1VIHLZc.js`、`outputs-CuvjCY4_.js`）全通过；
  - 已原子发布并仅重启 `opc-backend.service`，公网 `/healthz` 与 `/api/v1/public/bootstrap` 确认 `v1.8.2` 在线（`11/11` 模型、`6` 张 NPU），`/admin/outputs`、`/admin/assets`、`/image-gen`、`/asset-lib` 与新版分块资源均 `HTTP 200`。

## [1.8.1] - 2026-12-25

### 修复前台批量生图删除单张时误删整批问题（Backend & Frontend）
- **[Backend] 任务单张输出精准删除与行锁事务（`handlers_core/tasks.go`, `handlers_core/tasks_output_delete.go`）**：
  - 扩展 `DELETE /api/v1/tasks/{id}` 支持可选参数 `asset_id` 与 `asset_index`（校验非负整数，非法传参返回 `400`）；
  - 在数据库事务中通过 `SELECT ... FOR UPDATE` 行锁锁定任务并裁剪 `result_payload.assets[]` / `images[]` 中匹配的单张图片：
    - 若同批仍有剩余图片，仅更新 `result_payload`、自动推进 `output_asset_id` 与顶层 `output_url`（校验目标资产存在且未软删以防外键违例），并在事务提交后仅清理被删那张资产记录与物理文件；
    - 若为同批最后 1 张（或历史单图任务），先安全避开队列取消死锁再清理整条任务记录与该资产；若列表含 ID 且指定 `asset_id` 未命中则严格拒绝按索引回退误删。
- **[Frontend] 图片生成作品轨道与大图预览支持单张删除（`pages/image-gen/`）**：
  - `types.ts` 与 `helpers.ts` 为 `GeneratedImageItem` 补充 `assetId`、`assetIndex` 与 `batchTotal`，并以 `${taskId}:${assetId}` 保持剩余同批图片卡片稳定的 React `key`；
  - `index.tsx` 与 `SmartImageTab.tsx` 新增 `onDeleteImageItem`，请求单张删除接口后就地更新对应任务的 `result_payload`、`output_asset_id` 与 `output_url`，删除大图预览中的某张图片时自动切换至相邻剩余图片；`SmartImageGallery.tsx` 与 `GalleryPreviewModal.tsx` 同步优化提示文案为「仅删除此图片（保留同批其他图片）」。
- **[QA & Release] 本地全量回归、原子发布 `v1.8.1_20261225_212126` 与公网验收通过**：
  - 新增 `tasks_output_delete_test.go`（`TestPruneTaskOutputAssetBatchCases`、`TestPruneTaskOutputAssetGuardAndCompat`、`TestHandleTaskDeleteAssetIndexValidation`），执行 `gofmt`、`go vet ./...`、全量 14 包 `go test -count=1 -race ./...`、`ARM64` 交叉编译及前端 `npx tsc --noEmit && npm run build`（1926 modules，产出 `assets/index-B25otEkh.js`、`image-gen-BBfBD9z3.js`）均零报错通过；
  - 原子发布并仅重启 `opc-backend.service`，公网 `/healthz` 与 `/api/v1/public/bootstrap` 确认 `v1.8.1` 在线（`11/11` 模型、`6` 张 NPU、`points_billing_enabled: true`），`/image-gen`、`/asset-lib`、`/admin/outputs` 及新版分块资源均返回 `HTTP 200`。

## [1.8.0] - 2026-12-25

### 全站完整用户积分计费体系与实时配额拦截（Backend & Frontend）
- **[Database & Pricing] 迁移 `004_points_system_full.sql` 与 37 项阶梯定价（`internal/points/pricing_defaults.go`, `internal/db/seed_admin.go`）**：
  - 落地 `points_pricing_rules` 全站 37 条定价规则（视觉创作、声音/数字人、剪辑/复刻/短剧工坊三大分类），默认开启全局自动计费策略 `points_billing.enabled = true`（`nil` 数据库测试态降级保持兼容），并新增部分退还幂等索引 `uidx_points_ledger_partial_refund`；
  - 图片生成/编辑与电商套图固定 `5 分/张`（按请求张数预扣，部分成功按失败张数自动部分退还），全功能导演台（`30 分/段`）与宫格合成（`10 分/镜`）按实际启用单元数计费，其余全站 AI 与音视频算力接口按 Token/算力消耗分档计费；智能助手对话与微信客服外部消息自动回调明确免扣费。
- **[Backend] 积分事务引擎、不成功不扣分闭环与实时余额推送（`internal/points/`, `internal/queue/`, `internal/api/`）**：
  - 新增 `ChargeForTaskWithQty`、`PrecheckPoints`、`ChargeSyncSuccess`（`sync_charge`）与 `RefundPartialForTask`（`task_partial_refund`），余额不足 `< 0` 严格返回 `HTTP 402` + `code: 40201` 与缺口明细（`WriteTaskCreateError`），并在余额变化时推送 `points.updated` SSE；
  - `queue.Manager` 记录 `_billing` 快照与 `charge_ref_id`，覆盖全部 40+ 异步与同步业务接口，任务失败/取消/重试二次扣费或入库失败均支持自动全额或按量退还；`/public/bootstrap` 下发全站 `points_pricing`，新增 `GET /api/v1/member/points-ledger` 个人流水接口并升级后台概览与个人中心消费统计 SQL。
- **[Frontend] 后台概览计费开关、全站按钮积分标注与 402 余额不足弹窗**：
  - 后台「全站积分总余额」KPI 卡片（`OverviewKpiGrid.tsx`）新增支持 `admin:points:manage` 权限的交互式「计费已开启/已关闭」一键切换按钮（`role="switch"`），定价策略页新增分类筛选标签，积分流水页支持 `sync_charge` 与 `task_partial_refund` 类型筛选；
  - 顶栏实时展示当前用户积分余额胶囊，挂载全局 `InsufficientPointsModal`（响应 `402/40201` 与前端提交前预检，提供跳转充值/核销入口），并在全站 23 个业务组件的操作按钮旁挂载实时缩放的 `<PointsCostBadge />`（计费关闭时自动切换为「限免 · 原 X 分」）。
- **[QA & Release] 本地全量校验、原子发布 `v1.8.0_20261225_211608` 与线上真机验收通过**：
  - 后端新增 `TestPointsQtyPartialRefundAndSyncCharge`、`TestQtyPointsHookContractLookupFallbackAndDispatchRetry` 与 `points_helper_test.go` 等用例，执行 `go vet ./...`、全量 14 个含测试包 `go test -count=1 -race ./...` 与 `ARM64` 交叉编译通过；前端执行 `npx tsc --noEmit && npm run build`（1926 modules，产出 `assets/index-B0NwFIj9.js`、`overview-Do21ib4_.js`、`points-DG3j7ebR.js`）通过；
  - 已原子发布 `v1.8.0_20261225_211608` 并仅重启 `opc-backend.service`，公网 `/healthz`（`version: "v1.8.0"`）与 `/api/v1/public/bootstrap` 实测 `points_billing_enabled: true`、`points_pricing: 37` 项（`image: 5`、`ecommerce: 5`）、`compute_status` 显示 `11/11` 模型就绪与 `6` 张 NPU 在线；`/`、`/admin/overview`、`/admin/points`、`/image-gen`、`/member-center` 全 `HTTP 200`；PostgreSQL 16 核验 `004_points_system_full.sql`、`37` 条规则、`{"enabled": true}` 与 `uidx_points_ledger_partial_refund` 全部就位。

## [1.7.6] - 2026-12-25

### 全站上下双分页对齐与翻页自动回到页首（Frontend）
- **[Frontend] 全站 17 处分页视图统一支持「上下双分页」（`PaginationBar.tsx`, `admin/shared/AdminPagination.tsx`, `admin/api/AdminPagination.tsx`）**：
  - 将全站所有分页控件统一收敛至 `PaginationBar`（含补齐 `MemberPointsLedgerCard.tsx` 个人积分收支明细表），新增 `position?: 'top' | 'bottom'`，在后台卡片/网格 9 处（成品库、媒体素材库、角色/白模/音色主播/口播、提示词/导演包/分镜剧本）、后台表格 5 处（审计日志、用户管理、积分用户/流水/卡密）、前台 `/asset-lib` 2 处（媒体网格、电商套图包）及会员中心个人积分流水表均同步挂载顶部分页栏与底部分页栏，上下均支持切换每页条数与下拉跳页。
- **[Frontend] 翻页/切换每页条数自动精准滚回页首（`PaginationBar.tsx`）**：
  - 实现 `scrollToPageTop` 沿父级 DOM 链路识别 `AppShell` / `AdminLayout` 实际纵向滚动容器（`<main className="overflow-y-auto">` 及窗口），点击「上一页 / 下一页」、下拉直达指定页或切换每页显示数量后自动平滑回到页首。
- **[QA & Release] 全量本地验证与原子发布上线（`v1.7.6_20261225_210739`）**：
  - 前端 `npx tsc --noEmit` 零报错、Vite 构建（1926 modules）产出 `assets/index-B0NwFIj9.js`；后端 `go vet ./...` 与全量 14 个测试包 `go test -count=1 -race ./...` 全绿、Linux ARM64 二进制编译通过；
  - 已随同工作区当前后端构建产物一并原子发布并仅重启 `opc-backend.service`，公网 `/healthz` 与 `/api/v1/public/bootstrap` 核验 `v1.7.6` 在线（`11/11` 模型、`npu_count: 6`），`/admin/outputs`、`/admin/assets`、`/asset-lib`、`/member-center` 均 `HTTP 200` 且精准命中新版静态资源。

## [1.7.5] - 2026-12-25

### 成品库/素材库毫秒级查询优化与全站分页增强（Backend & Frontend）
- **[Performance] 彻底消除 `media_assets` 慢查询（`handlers_admin/assets_media.go`, `handlers_admin/assets_media_meta.go`）**：
  - 针对 `clip_output`（最大 7MB）与 `white_model`（最大 2.6MB）大 `meta` 字段在 `LEFT JOIN LATERAL` 下被重复 TOAST 解压导致单次分页耗时 >3–6s 的瓶颈：新增 `source_tag` 短路过滤，移除 `LEFT JOIN LATERAL` 与外层相关子查询，拆分「先分页后关联」快路径与无嵌套循环 Hash Join 搜索路径，并在数据库侧通过 `jsonb_strip_nulls(jsonb_build_object(...))` 仅投影轻量提示词/来源字段；
  - 线上 PostgreSQL 16 实测：第 9 页完整分页 SQL 执行耗时从 3,174ms+ 降至 **5.25ms**（搜索路径 **6.86ms**）。
- **[Frontend] 全站统一分页栏升级（`components/common/PaginationBar.tsx`, `admin/shared/AdminPagination.tsx`, `admin/api/AdminPagination.tsx`）**：
  - 新增通用 `PaginationBar` 支持 **每页数量选择**（`10/12/15/18/24/36/50/100` 等动态适配）与 **下拉直达指定页**（`第 1 页` .. `第 N 页`），并接入全部 14 个后台分页视图（成品库、用户素材库、角色/白模/音色主播/口播、提示词/导演包/分镜剧本、审计日志、用户管理、积分用户/流水/卡密）及前台 `/asset-lib`（视频/图片/音频与电商套图包）；
  - 为后台成品库与用户素材库新增 250ms 输入防抖与翻页平滑透明过渡（不再整屏闪白卸载）。
- **[Release] 已原子发布 `v1.7.5_20261225_205824` 上线并完成实测验证**：
  - 后端 `go vet ./...`、全量 14 个含测试包 `go test -count=1 -race ./...`、`ARM64` 交叉编译与前端 `tsc`/`vite build`（1922 modules）全通过；公网 `/healthz` 与 `/api/v1/public/bootstrap` 核验 `v1.7.5` 在线（11/11 模型、6 张 NPU），`/admin/outputs`、`/admin/assets`、`/asset-lib` 均为 `HTTP 200`。

## [1.7.4] - 2026-12-25

### 前后台素材管理全量批量选择操作与后台「素材库 / 成品库」分离（Backend & Frontend）
- **[Backend] 前后台媒体与五大公共资产库批量接口（`handlers_core/assets_batch.go`, `handlers_visual/ecommerce_http.go`, `handlers_admin/assets_batch_*.go`）**：
  - 新增前台 `POST /api/v1/assets/batch-delete`（≤200 项、租户隔离与无水印门禁、`force=false` 引用保护跳过并回传明细、一次性扣减工作空间配额与磁盘物理清理）与 `POST /api/v1/ecommerce/projects/batch-delete`（兼容 PG 与内存态租户防 IDOR）；
  - 新增后台 7 个 RBAC 授权批量端点：`POST /api/v1/admin/assets/media/batch-delete`、`POST /api/v1/admin/assets/media/batch-zip`（`admin:assets:view` 跨空间打包），以及角色、动作白模（含驳回备注）、音色、数字人主播、口播模板的批量操作端点，均附汇总审计日志。
- **[Backend] 后台用户素材库与 AI 成品库分离及溯源查询（`handlers_admin/assets_media.go`, `handlers_admin/assets_media_meta.go`）**：
  - `GET /api/v1/admin/assets/media` 新增 `library_scope`（`material`/`output` 互补拆分）与 `module` 筛选，联表 `generation_tasks` 与 `ecommerce_projects` 自动提取 `module_label`、`sub_mode_label`、`prompt`、`negative_prompt` 及用户名并支持提示词检索。
- **[Frontend] 通用多选基础设施、前台素材库与后台独立「成品库」（`hooks/useBatchSelection.ts`, `components/common/Batch*`, `pages/asset-lib/`, `pages/admin/outputs/`, `pages/admin/assets/`）**：
  - 抽象 `useBatchSelection`（Shift 区间连选、当页全选/反选、条件变更自动清空与跳过项回填）及 `BatchSelectionToolbar`、`BatchFloatingBar`、`BatchConfirmModal`；
  - 前台 `/asset-lib`（视频/图片/音频/电商套图包）与后台 `/admin/assets` 5 大治理区全量接入批量选择与操作；
  - 后台新增独立「成品库」（`/admin/outputs`），卡片与预览弹窗展示用户名、生成时间、来源功能模块、提示词摘要与一键复制；`/admin/assets` Tab 1 收敛为「用户上传素材库」并提供快捷跳转。
- **[QA & Release] 本地全量校验、原子发布上线与真机端到端实测通过**：
  - 新增 `assets_batch_test.go`、`ecommerce_batch_test.go`、`admin_assets_batch_test.go`；后端 `go vet ./...`、全量 14 个含测试包 `go test -count=1 -race ./...`、`GOOS=linux GOARCH=arm64 go build` 与前端 `npx tsc --noEmit`、`vite build`（1921 modules）全量通过；
  - 原子发布 `v1.7.4_20261225_204912` 至线上并仅重启 `opc-backend.service`（其余服务零中断），实测公网 `/healthz` 与 `/api/v1/public/bootstrap` 返回 `version: "v1.7.4"`（`11/11` 模型与 `npu_count: 6` 在线）、`/admin/assets` 与 `/admin/outputs` 及 `/asset-lib` 返回 `HTTP 200`，生产 PostgreSQL 16 实测 732 条活跃资产严格拆分为 140 条素材与 592 条成品且联表提取正常。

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
- **[Brand] 全系统彻底清除 `KUNGONG` 与旧品牌字样（`UBUG-016`）**：全仓代码、资产、前端构建产物、生产 `.env` 展示文案与数据库存量展示记录均实现 0 处 `KUNGONG` / 0 处旧品牌字样透出，算力状态统一展示为「本地算力在线」。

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
