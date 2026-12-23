# OPC工作站（AI-OPC Studio）

**OPC工作站**是一套面向一人公司（One-Person Company）与新媒体内容团队的全模态 AI 智能创作 Web 平台（当前版本 `v1.7.3`）。系统基于 Go + React + Python Media-Worker 与本地 6×Ascend 910B（NPU 2–7）推理集群构建，覆盖前台 **5 大业务分组、21 个一级生产模块** 及企业级 **后台管理中心（`/admin/*`）9 大治理板块**，支持 Obsidian 暗色 / Alabaster 亮色 / 跟随系统三态自适应主题，并内置 `Wan2.2-S2V-14B + LightX2V` 6 步蒸馏全身活体数字人旗舰引擎。

---

## 核心特性

- **21 个独立创作模块，覆盖新媒体全链路**：从超级智能体策划、影视分镜与提示词库，到文/图生图、电商套图、宫格视频、全身/半身活体数字人、AI 作曲扒谱、19 种方言语音克隆、自动高光剪辑、白模动作复刻、短剧拆解与企业微信/短视频矩阵运营。
- **旗舰全身活体数字人引擎（`Wan2.2-S2V-14B + Ditto 6DoF`）**：集成 ViTPose 自动景别识别、3:4 关键点智能缩景裁切与 `Qwen-Image-Edit-2511` 身份保持扩绘（默认预选 `全身（推荐）`），支持自然呼吸微动、双手讲解手势、ONNX 骨架姿态模板迁移与多窗无缝长音频续接；内置 16 位公共数字人主播及工作台三栏等分结构（左表单 ｜ 中预览 ｜ 右队列）。
- **企业级后台管理中心与 RBAC 权限底座**：内置 4 类角色（`super_admin` / `ops_admin` / `asset_admin` / `creator`）与 20 个细粒度权限点，覆盖用户与空间配额、积分账本与会员卡密、三级大模型路由池、全局系统开关、提示词资产与跨工作空间媒体素材治理。
- **本地全模态大模型原生协同与隔离**：通过统一内部推理网关仅整合本生态 11 个本地服务节点（`Qwen3.8-27B`、Z-Image-Turbo、Qwen-Image-Edit、MiniMax-H3、YuE2、SheetSage2、CosyVoice、VoiceClone、Lipsync、Subtitle 与 `Wan2.2-S2V-14B`，严格与宿主机主业务隔离），同时支持后台全局池与工作空间级外部云端 API 覆写（密钥经 AES-256-GCM 加密托管）。
- **高可靠异步工程底座**：支持 7 态异步任务机、Redis Pub/Sub SSE 实时分段进度推流、断点重试、参数复用、10MB 分片续传、递归净化过期 `/media/s/` 临时直链为永久鉴权接口及高清成片无水印人工双步验收门禁。

---

## 系统架构与技术栈

```mermaid
flowchart LR
    Client["Web 客户端<br/>React 18 + TS + Tailwind"] -->|"HTTPS / SSE"| API["OPC Server<br/>Go 1.22 + Chi v5 (:29130)"]
    API --> PG[("PostgreSQL 16<br/>任务/资产/RBAC (:29233)")]
    API --> Redis[("Redis 7<br/>会话/SSE 总线 (:29280)")]
    API -->|"音视频合成/抽帧/超分/导出"| Worker["Python Media-Worker<br/>FastAPI + FFmpeg (:29131)"]
    API -->|"全身/半身/头部活体驱动"| Avatar["OPC Avatar 双引擎<br/>Wan2.2-S2V-14B + Ditto (:29132)"]
    API -->|"LLM/绘图/视频/音乐/语音"| SRVOR["本地全模态推理网关<br/>6×Ascend 910B · 11 节点 (:29104)"]
```

| 层级 | 核心技术与组件 | 说明 |
| :--- | :--- | :--- |
| **前端应用** | React `18.3` · TypeScript `5.6` · Vite `5.4` · Tailwind CSS `3.4` · React Router `6` | 21 前台模块 + 9 大管理后台独立按需拆包懒加载，亮/暗/跟随系统三态 CSS 变量主题，`⌘K` 全局模块直达与全局任务通知中心 |
| **核心服务端** | Go `1.22` · Chi `v5.1` · `pgx/v5` · `go-redis/v9` · `golang-jwt/v5` | 路由按 5 大业务子包拆分解耦（含 `handlers_admin`），内嵌 `001`–`003` SQL 迁移，内置 RBAC 鉴权、积分账本服务与三级模型路由解析器 |
| **媒体侧车** | Python FastAPI · Uvicorn · FFmpeg · Pillow · NumPy · httpx | 负责音频静音智能切段、无漂移拼片、宫格拆格合成、字幕烧录、白模/深度提取与剪映/OTIO 草稿导出 |
| **活体数字人引擎** | `Wan2.2-S2V-14B` + `LightX2V` 6-step LoRA + `Ditto 6DoF Full-Head` | 与音频侧车共享 NPU 3，支持自动景别重取景、全身/半身自然肢体表演、ONNX 姿态骨架重映射及双引擎显存互斥加载 |
| **数据与模型端口** | PostgreSQL 16 (`:29233`) · Redis 7 (`:29280`) · 本地全模态服务集群 | 默认绑定 `127.0.0.1`，仅对接本生态 NPU 2–7 的 11 个推理节点：文本对话(`29101`)、生图(`29103`/`29105`/`29106`)、视频(`29102`)、音乐(`29109`)、语音(`29110`/`29111`)、字幕/口型(`29196`/`29198`) |

---

## 21 大核心功能模块清单

### 1. 智能中枢（Intelligence Hub）
| 编号 | 模块 | 路由 | 核心能力 |
| :--- | :--- | :--- | :--- |
| `01` | **AI 智能助手** | `/ai-assistant` | 4 预设推理模式、支持最多 8×64MB 附件、SSE 流式回复、停止/重试、Markdown 导出及 OpenClaw 远程网关 |
| `07` | **AI 影视导演分镜系统** | `/director-storyboard` | 结构化导演剧本与分镜策划、≥30 套商业模板提示词、8 大标杆案例拆解及一键送入全功能导演台 |
| `18` | **提示词库** | `/prompt-library` | 导演包管理（搜索、复用、ZIP 导入导出）与覆盖图像/视频/数字人/音乐全模态的大师提示词库（88 条预置；默认收拢至后台，可在系统设置按需开启前台入口） |

### 2. 视觉视频工坊（Visual & Video Studio）
| 编号 | 模块 | 路由 | 核心能力 |
| :--- | :--- | :--- | :--- |
| `03` | **图片生成** | `/image-gen` | Z-Image-Turbo 文生图、Qwen-Edit 最多 9 图参考编辑、`@` 角色资产弹窗引入、LoRA 控制、大图灯箱及 8 平台电商套图流水线（支持 ZIP 导出） |
| `04` | **视频生成** | `/video-gen` | 文/图/多图视频生成、AI 长短脚本写作、6/9/18/25 宫格分镜拆格合成与 6 模式全功能导演台（分段 ≤10s 校验与导演包复用） |
| `05` | **360度商品展示** | `/product-360` | 单商品图自动去透明补白，支持 4/8/28 步档位与 512/768 方形 360° 环绕展示短片 |
| `11` | **视频高清处理** | `/video-hd` | 720P / 1080P / 4K 超分队列，采用“在线预览确认无水印后解锁下载与入库”的双步门禁机制 |

### 3. 数字人与音频（Avatar & Audio Lab）
| 编号 | 模块 | 路由 | 核心能力 |
| :--- | :--- | :--- | :--- |
| `08` | **数字人** | `/digital-human` | 6 大生产模式：**文字口播**（≤200 字 8 语种翻译配音）、**长音频分段**（≤45s 跨窗直出 / >45s 30s 大段末帧续接保原声）、**视频人物口播**、**不露脸解说**、**高清固定镜头**、**全驱数字人·API** 三步向导；内置 **16 位公共主播**（全身 4 / 半身 4 / 特写 8）与可预览动作姿态模板，桌面端全模式三栏等分（左表单 ｜ 中预览 ｜ 右队列） |
| `09` | **音乐创作** | `/music-studio` | 曲风本地整理、结构化歌词标签（`[Intro]`/`[Verse]`/`[Chorus]` 等）、AI 歌词生成、YuE2 30s–5m 纯音乐/人声作曲、SheetSage2 音频扒谱 |
| `10` | **语音实验室** | `/voice-lab` | 与数字人实时同步的共享音色库（试听直链秒播）、3–20s 样本克隆与 19 种中文方言合成、火山豆包 V3 音色、变声/人声分离及全局 F1 语音转文字 |

### 4. 复刻与运营矩阵（Clip & Ops Matrix）
| 编号 | 模块 | 路由 | 核心能力 |
| :--- | :--- | :--- | :--- |
| `06` | **智能剪辑** | `/smart-clip` | 支持 ≤100 素材导入、ASR+LLM 自动高光切片、玻璃星轨等口播动效模板、多机位对齐、帧级精修与 **剪映草稿 ZIP / OpenTimelineIO (OTIO)** 导出 |
| `15` | **视频分析** | `/video-analysis` | 时序深度图与人体白模序列提取、1–3 图多视图原片动作复刻、开源人体动作数据集及许可规范目录 |
| `16` | **视频复刻** | `/video-replica` | `@角色 + @白模` 动作迁移复刻，以及原视频单人替换的遮罩分割、候选切点人工复核与断点续跑 |
| `19` | **短剧复刻工坊** | `/drama-workshop` | 本地短剧或链接输入，按 3–30s 片段拆解导演思维、角色圣经三视图提示词与逐镜分镜档案 |
| `02` | **微信智能客服** | `/wechat-kf` | 企业微信 HTTPS 回调、客服会话人工接管/交还 AI、关键词话术与消息模拟联调；集成抖音/视频号短视频模板矩阵与定时发布 |

### 5. 资产与系统（Assets & System）
| 编号 | 模块 | 路由 | 核心能力 |
| :--- | :--- | :--- | :--- |
| `12` | **角色资源库** | `/character-lib` | 5 视角姿态库、服饰库、人像库与白模视频动作模板库多维检索、批量制白模及人工勾选验收 |
| `13` | **素材库** | `/asset-lib` | 视频（含高清成片）、图片与电商套图聚合管理，10MB 分片续传、缩略图预览、流式批量 ZIP 打包与引用保护删除 |
| `17` | **历史项目** | `/history-projects` | 短剧拆解与视频分析报告统一回溯检索，支持单条记忆、全量 Markdown 及 Agent 训练 JSONL 导出 |
| `14` | **API 接入** | `/api-config` | 8 类外部模型与渠道卡片独立配置（AES-256-GCM 加密与留空保原值）、连通测试、动态拉取模型列表与 OpenAPI 参考（默认收拢至后台，受全局覆写策略与导航开关管控） |
| `20` | **系统中心** | `/system-center` | SSE 实时监测宿主机 CPU/内存/磁盘与 6 张昇腾 NPU（NPU 2–7）显存温度功耗、核心服务与 19 个 LoRA 插件只读状态、动态品牌版本配置（默认收拢至后台，可在系统设置按需开启） |
| `21` | **会员中心** | `/member-center` | 个人资料、12–128 位强密码改密（全端会话踢下线）、微信扫码绑定、用量统计与套餐卡密核销 |

### 企业级后台管理中心（`/admin/*`）9 大治理板块

| 分组 | 模块 | 路由 | 核心能力 |
| :--- | :--- | :--- | :--- |
| **运营与权限** | **总览与审计** | `/admin/overview` | 平台运行指标总览、核心算力健康度与全量管理操作审计日志检索 |
| **运营与权限** | **用户管理** | `/admin/users` | 管理平台用户账户、启停状态、角色绑定、存储配额与安全重置 |
| **运营与权限** | **角色权限** | `/admin/roles` | 维护内置与自定义角色，分配 20 项细粒度后台功能与资源权限码 |
| **运营与权限** | **积分与卡密** | `/admin/points` | 配置积分计费开关、模块定价规则、账户调账流水与卡密批次核销 |
| **配置与算力** | **系统设置** | `/admin/settings` | 统一管控品牌版权文案、注册策略、接口限流、导航开关与安全策略 |
| **配置与算力** | **大模型设置** | `/admin/models` | 管理全局外部模型渠道优先级、用户覆盖策略及本机 11 个 SRVOR 节点状态 |
| **配置与算力** | **系统中心** | `/admin/system-center` | 实时监测宿主机资源、6×Ascend 910B（NPU 2–7）算力负载与工作流服务状态 |
| **内容与资产** | **提示词管理** | `/admin/prompts` | 集中维护大师多模态提示词库、导演包及 AI 影视导演分镜剧本模板 |
| **内容与资产** | **各类素材库** | `/admin/assets` | 治理全平台媒体素材、角色服饰、动作白模、音色库、数字人及口播模板 |

---

## 关键工程实现亮点

### 1. `Wan2.2-S2V-14B` NPU 推理优化与稳定性治理
- **自动景别重取景与默认全身（`v1.6.0`）**：基于 ViTPose 人体关键点自动识别输入图真实景别（`full_body` / `half_body` / `portrait`），缩景执行 3:4 关键点安全裁切，扩景调用本地 `Qwen-Image-Edit-2511` 身份保持扩绘并落盘 SHA-256 缓存，全数字人入口默认预选 `全身（推荐）`。
- **T5 文本编码 NPU 卸载与双层缓存**：针对 ARM64 服务器 CPU 无硬件 `bf16` 指令集导致的文本编码瓶颈，引入 `_CachedT5Proxy` 类级代理与内存/磁盘（`t5_cache/*.pt`）双层缓存；预置 3 档景别提示词启动阶段直接预热，动态提示词阶段临时将 `blocks[:24]` 换出至 CPU 后在 NPU 3 完成 T5 编码并立即回收显存，使单条 5s 成片压缩至约 100s，NPU 3 峰值显存稳态约 `39–40.5 GB`。
- **4K 姿态提取防死锁与内容哈希缓存（`v1.5.1`）**：修复 `ffmpeg` `stderr=PIPE` 64KB 缓冲死锁（改为 `-loglevel error -nostats` + `tempfile.TemporaryFile()` 收集日志与原子临时文件替换），入口自动将超大图等比缩放至长边 `<= 832px`，支持最长 1,200 帧（75s）姿态循环与基于文件字节 SHA-256 的缓存秒级命中；`opc-avatar` 启停逻辑支持 `SIGTERM -> 2s -> SIGKILL` 兜底，防止异常进程残留占用显存。
- **双引擎显存互斥与长音频无缝续接**：`Wan2.2-S2V-14B` 与 `Ditto 6DoF Full-Head` 按需自动互卸载并切换；`<=45s` 音频单次整段生成，`>45s` 按 30s 大段切分并抽取末帧无缝续接，最后按 `trim_durations` + 原声音轨封装，确保 `av_diff ≈ 0.000s`。

### 2. 异步任务状态机与实时流式推送
- 全站生成任务统一落地 PostgreSQL `generation_tasks`，遵循 7 态流转（`queued` / `running` / `segmented` / `pending_review` / `completed` / `cancelled` / `failed`）；
- 状态与进度变更通过 Redis Pub/Sub 经 `/api/v1/events/stream` 与 `/api/v1/tasks/{id}/stream` 实时推送给浏览器右上角任务中心与业务队列面板，刷新页面自动恢复，并完整支持任务取消、断点重试与参数一键复用。

### 3. 安全基线、RBAC 治理与永久媒体直链
- **认证、RBAC 与密钥托管**：采用 JWT 访问令牌（支持 `12–128` 位密码策略及改密全端吊销）同步下发同源 `HttpOnly` Cookie（`opc_token`），保障 `<video>` / `<audio>` / `<img>` 原生媒体流无感鉴权；4 大内置角色与 20 项权限点覆盖全管理接口并落库审计日志；外部模型 API Key 统一以 AES-256-GCM 密文落库并在接口返回严格脱敏。
- **分片传输、永久直链净化与跨空间审查（`v1.7.2`–`v1.7.3`）**：支持 10MB 断点分片上传（`/api/v1/uploads/{init,chunks,complete}`）；任务列表通过 `common.SanitizeResultPayload` 递归重写嵌套层级过期 `/media/s/` 临时直链为永久鉴权接口 `/api/v1/assets/{id}/download?inline=1`，原生支持 `Range` 字节拖拽（HTTP 206）与 `?thumb=1` 缩略图按需缓存；`CanViewCrossWorkspaceAssets` 仅放行同时具备 `admin:access` + `admin:assets:view` 权限的管理员跨工作空间审查预览，普通创作者越权访问仍严格返回 `HTTP 404`。

---

## 内置种子资产目录（`assets/`）

仓库内包含结构化预置目录（对应公开媒体文件按 `.gitignore` 规范存放于部署服务器或本地 `output/`）：

| 文件路径 | 条目数 | 用途说明 |
| :--- | :---: | :--- |
| `assets/catalog/prompt_library.json` | 88 | 覆盖生图 / 编辑 / 视频 / 数字人 / 音乐全模态大师提示词 |
| `assets/catalog/pose_structures.json` | 44 | 人体姿态结构与构图参考索引 |
| `assets/catalog/director_scripts.json` | 32 | 结构化影视与商业短片导演脚本模板 |
| `assets/catalog/lora_catalog.json` | 19 | 本地 LoRA 权重分类、权重推荐与触发词说明 |
| `assets/characters/avatars.json` | 16 | `AVT-001`~`AVT-016` 公共数字人主播（全身 4 / 半身 4 / 特写 8） |
| `assets/catalog/motion_templates.json` | 12 | 预置动作模板（白模/源码/缩略图三元索引，供 Wan2.2 姿态迁移与预览） |
| `assets/characters/outfits.json` / `portraits.json` | 12 / 12 | 角色服装套装与人像资产索引（`@` 资产引用来源） |
| `assets/catalog/director_works.json` / `preset_voices.json` / `short_ops_templates.json` | 8 / 8 / 8 | 标杆案例拆解、系统预置音色、短视频运营竖屏模板 |
| `assets/catalog/director_packs.json` / `poses.json` / `talking_templates.json` | 6 / 5 / 5 | 导演包工程、5 视角姿态基准、口播动效模板 |

---

## 项目目录结构

```text
OPC/
├── backend/                 # Go 1.22 核心 API 服务与异步任务引擎
│   ├── cmd/opc-server/      # 服务入口（默认监听 127.0.0.1:29130）
│   ├── migrations/          # PostgreSQL 嵌入式 SQL 迁移（001_init, 002_widen_task_stage, 003_admin_rbac_points）
│   └── internal/            # api (5 大业务子包)、config、db、media、points、queue、security、srvor、sse、storage
├── frontend/                # React 18 + Vite + Tailwind 前端工程
│   └── src/                 # 21 个业务模块 + 9 大管理后台页面（pages/admin/）、公共组件（components/）、主题与认证上下文
├── media-worker/            # Python FastAPI + FFmpeg 媒体处理与导出侧车（:29131）
│   ├── src/                 # 切段/拼片/宫格/字幕/深度提取/超分/剪映与 OTIO 导出器
│   └── tests/               # pytest 单元测试
├── assets/                  # 角色、服装、姿态、提示词、动作模板与导演剧本 JSON 种子目录
├── deploy/                  # .env.example、docker-compose.remote.yml、systemd 服务单元与反向代理片段
├── docs/API_SPEC.md         # REST 与 SSE 接口规范文档
├── Records/work_status.md   # 跨会话工程状态存档
├── CHANGELOG.md             # 语义化版本变更日志（v1.0.0 ~ v1.7.3）
└── 需求文档.md / 架构设计.md / 技术决策记录.md
```

---

## 本地开发、测试与部署指南

### 1. 环境配置
复制 [deploy/.env.example](deploy/.env.example) 并按实际基础设施填写数据库、Redis、AES/JWT 密钥及本地推理节点地址：
```bash
cp deploy/.env.example .env
# 确保 POSTGRES_PASSWORD / REDIS_PASSWORD / AES_MASTER_KEY(32B) / JWT_SECRET(>=32B) / SIGNED_URL_SECRET 已替换为高强度随机值
```

### 2. 基础依赖（PostgreSQL 16 + Redis 7）
```bash
docker compose -f deploy/docker-compose.remote.yml up -d
```

### 3. 运行测试与构建
```bash
# Go 后端静态检查、竞态单元测试与 ARM64 交叉编译
cd backend
go vet ./...
go test -race -count=1 ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o bin/opc-server ./cmd/opc-server

# React 前端类型检查与生产构建
cd ../frontend
npm ci
npm run typecheck
npm run build

# Python Media-Worker 单元测试
cd ../media-worker
pytest
```

### 4. 生产发布与零停机热更新
- 后端二进制与媒体侧车通过 `deploy/opc-backend.service`（`:29130`）与 `deploy/opc-media.service`（`:29131`）由 `systemd` 托管，公网通过反向代理（参考 [deploy/caddy_opc.snippet](deploy/caddy_opc.snippet)）转发；
- 前端静态产物发布至版本化目录后，通过 `ln -sfn` + `mv -Tf` 原子切换 `frontend-dist` 软链，实现不重启 Go 服务、不中断进行中 AI 任务的零停机热升级。

---

## 相关文档

- 版本变更历史：[CHANGELOG.md](CHANGELOG.md)
- 接口契约说明：[docs/API_SPEC.md](docs/API_SPEC.md)
- 需求与架构设计：[需求文档.md](需求文档.md) · [架构设计.md](架构设计.md) · [技术决策记录.md](技术决策记录.md)
