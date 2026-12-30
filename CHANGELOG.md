# 更新日志（CHANGELOG）

本项目遵循语义化版本规范，所有关键工程变更均在此记录。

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
