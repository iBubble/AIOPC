# OPC工作站（AI-OPC Studio）

**OPC工作站**是一套面向一人公司（One-Person Company）与新媒体内容团队的全模态 AI 智能创作 Web 平台（当前版本 `v2.0.17`）。系统基于 Go 1.22 + React 18 + Python Media-Worker 与本地 6×Ascend 910B（NPU 2–7）推理集群构建，覆盖前台 **5 大业务分组、21 个一级生产模块** 及企业级 **后台管理中心（`/admin/*`）9 大治理板块**，支持 Obsidian 暗色 / Alabaster 亮色 / 跟随系统三态自适应主题，并集成 `Wan2.2-S2V-14B + Ditto 6DoF` 双引擎数字人、6/9/18/25 宫格剧情分镜以及 845 条表演/运镜/新媒体结构化技法库。

---

## 核心特性

- **21 个全链路创作模块，精细化至每菜单权限点**：覆盖智能体策划、影视分镜与 845 技法提示词库、本地双引擎生图与 6/9/18/25 宫格整图拆镜、电商套图、视频生成与全功能导演台、全身/半身活体数字人、AI 作曲扒谱、19 种方言语音克隆、自动高光剪辑、白模动作复刻、短剧拆解与企微短视频运营矩阵。
- **独立认证体系、SMS 短信验证与纯 Go PNG 防人机验证**：新增独立浅紫蓝科技登录/注册页面（`/login`）与全站未登录强制跳转；注册强制绑定 11 位手机号并接入蓝队云短信验证码，发送前弹出纯 Go 标准库生成的多噪点/轻旋转 PNG 防人机图形验证（单次核销防重放与防手机号枚举，密钥由环境变量托管），支持用户名或手机号登录及 8–128 位（含大小写字母与数字）密码策略。
- **企业级 RBAC 后台与积分全闭环**：内置 4 类角色（`super_admin` / `ops_admin` / `asset_admin` / `creator`）与 **41 项细粒度权限点**（20 项后台治理权限 + 21 项前台菜单权限，`creator` 默认 18 项），支持 9 大管理板块、用户手机号存储检索、积分账本与异常断电退分及卡密核销。
- **845 条结构化技法库 + 6/9/18/25 宫格剧情拆镜 + 坐标精确重绘**：内置 7 大技能域 845 条技法（动态情绪弧线、表情词典、FACS 肌肉规则、电影运镜模板等）显隐融合至分镜/视频/AI 助手工具；宫格分镜按「起承转合」时间线拆镜并支持防复读自修、素材库自动识格调词，局部遮罩重绘直接以无损原图+精确边界坐标驱动，配合高清前后对比放大灯箱。
- **本地全模态大模型原生协同与高可靠工程底座**：整合本生态 11 个本地推理节点（与宿主机主业务严格隔离）及 AES-256-GCM 托管的外部 API 覆写；具备 7 态异步任务机、Redis Pub/Sub SSE 实时推流、10MB 分片续传、启动僵尸任务自动收口与积分幂等退还机制（`RecoverStaleTasks`）。

---

## 系统架构与技术栈

```mermaid
flowchart LR
    Client["Web 客户端<br/>React 18 + TS + Tailwind"] -->|"HTTPS / SSE"| API["OPC Server<br/>Go 1.22 + Chi v5 (:29130)"]
    API --> PG[("PostgreSQL 16<br/>任务/资产/RBAC (:29233)")]
    API --> Redis[("Redis 7<br/>会话/验证码/SSE 总线 (:29280)")]
    API -->|"音视频合成/抽帧/超分/导出"| Worker["Python Media-Worker<br/>FastAPI + FFmpeg (:29131)"]
    API -->|"全身/半身/头部活体驱动"| Avatar["OPC Avatar 双引擎<br/>Wan2.2-S2V-14B + Ditto (:29132)"]
    API -->|"LLM/绘图/视频/音乐/语音"| SRVOR["本地全模态推理网关<br/>6×Ascend 910B · 11 节点 (:29104)"]
```

| 层级 | 核心技术与组件 | 说明 |
| :--- | :--- | :--- |
| **前端应用** | React `18.3` · TypeScript `5.6` · Vite `5.4` · Tailwind CSS `3.4` · React Router `6` | 独立 `/login` 认证页、21 前台模块 + 9 大管理后台独立按需懒加载、简洁无数字侧边栏、`⌘K` 命令直达与防人机验证弹窗 |
| **核心服务端** | Go `1.22` · Chi `v5.1` · `pgx/v5` · `go-redis/v9` · `golang-jwt/v5` | 5 大业务子包解耦，内嵌 `001`–`008` SQL 迁移（含 `007` RBAC 菜单/手机号与 `008` 技法库），`internal/sms` 纯标准库短信与 PNG 图形验证码，启动期 `RecoverStaleTasks` 自愈 |
| **媒体侧车** | Python FastAPI · Uvicorn · FFmpeg · Pillow · NumPy · httpx | 静音智能切段、无漂移拼片、宫格拆格合成、深度/白模提取、精确遮罩合成、玻璃星轨动效与剪映/OTIO 草稿导出 |
| **活体数字人引擎** | `Wan2.2-S2V-14B` + `LightX2V` 6-step LoRA + `Ditto 6DoF Full-Head` | 自动景别识别与 3:4 扩缩绘、ONNX 姿态骨架迁移及双引擎显存互斥加载 |
| **数据与模型端口** | PostgreSQL 16 (`:29233`) · Redis 7 (`:29280`) · 本地全模态服务集群 | 默认绑定 `127.0.0.1`，对接 NPU 2–7 的 11 个推理节点：对话(`29101`)、生图(`29103`/`29105`/`29106`)、视频(`29102`)、音乐(`29109`)、语音(`29110`/`29111`)、字幕/口型(`29196`/`29198`) |

---

## 21 大核心功能模块清单

### 1. 智能中枢（Intelligence Hub）
| 编号 | 模块 | 路由 | 核心能力 |
| :--- | :--- | :--- | :--- |
| `01` | **AI 智能助手** | `/ai-assistant` | 4 预设推理模式、最多 8×64MB 附件、SSE 流式回复、集成 `search_prompt_craft_skills` 技法检索工具、Markdown 导出及 OpenClaw 网关 |
| `07` | **AI 影视导演分镜系统** | `/director-storyboard` | 结构化导演剧本策划、9 套导演策略、32 商业脚本模板、显式/隐式融合 FACS 表演与电影运镜技法 |
| `18` | **提示词库** | `/prompt-library` | 导演包管理与 **143 条**多模态大师提示词 + **845 条**结构化技法库检索插入（默认收拢至后台，可在角色权限与系统设置按需开通） |

### 2. 视觉视频工坊（Visual & Video Studio）
| 编号 | 模块 | 路由 | 核心能力 |
| :--- | :--- | :--- | :--- |
| `03` | **图片生成** | `/image-gen` | 聚焦本土双主力引擎（**`Z-Image-Turbo`** 9 步极速文生图 / **`Qwen-Edit-2511`** 多图参考编辑）、11 款实测图片 LoRA、**6/9/18/25 宫格剧情时间线拆镜与整图拼接**、坐标精准局部遮罩重绘与前后对比高清灯箱、8 平台电商套图流水线 |
| `04` | **视频生成** | `/video-gen` | 文/图/多图视频生成、AI 写作三轴情绪/运镜抽屉、素材库宫格整图自动识格拆格调词与 6 模式全功能导演台 |
| `05` | **360度商品展示** | `/product-360` | 单商品图自动去透明补白，支持 4/8/28 步档位与 512/768 方形 360° 环绕展示短片 |
| `11` | **视频高清处理** | `/video-hd` | 720P / 1080P / 4K 超分队列，采用“在线预览确认无水印后解锁下载与入库”的双步门禁机制 |

### 3. 数字人与音频（Avatar & Audio Lab）
| 编号 | 模块 | 路由 | 核心能力 |
| :--- | :--- | :--- | :--- |
| `08` | **数字人** | `/digital-human` | 6 大生产模式（文字口播 8 语种翻译、长音频 30s 末帧续接、视频口播、不露脸解说、固定镜头、全驱数字人三步向导），内置 **16 位公共主播**、姿态模板迁移与桌面端三栏等分工作台 |
| `09` | **音乐创作** | `/music-studio` | 曲风本地整理、结构化歌词标签、AI 歌词生成、YuE2 30s–5m 纯音乐/人声作曲、SheetSage2 音频扒谱 |
| `10` | **语音实验室** | `/voice-lab` | 共享音色库试听直链、3–20s 样本克隆与 19 种中文方言合成、火山豆包 V3 音色、人声分离及语音转文字 |

### 4. 复刻与运营矩阵（Clip & Ops Matrix）
| 编号 | 模块 | 路由 | 核心能力 |
| :--- | :--- | :--- | :--- |
| `06` | **智能剪辑** | `/smart-clip` | ≤100 素材导入、ASR+LLM 高光切片、玻璃星轨等口播动效（含 Alpha 镂空与时序抗闪保护）、多区间审片及 **剪映草稿 ZIP / OTIO** 导出 |
| `15` | **视频分析** | `/video-analysis` | 时序深度图与人体白模序列提取、1–3 图多视图原片动作复刻、开源人体动作数据集规范目录 |
| `16` | **视频复刻** | `/video-replica` | `@角色 + @白模` 动作迁移复刻，原视频单人替换的遮罩分割、候选切点人工复核与断点续跑 |
| `19` | **短剧复刻工坊** | `/drama-workshop` | 短剧拆解导演思维、融合 845 技法库规则、角色圣经三视图提示词与逐镜分镜档案 |
| `02` | **微信智能客服** | `/wechat-kf` | 企业微信回调、客服会话人工接管/交还 AI、关键词话术与抖音/视频号短视频定时运营矩阵 |

### 5. 资产与系统（Assets & System）
| 编号 | 模块 | 路由 | 核心能力 |
| :--- | :--- | :--- | :--- |
| `12` | **角色资源库** | `/character-lib` | 5 视角姿态库、服饰库、人像库与白模动作模板多维检索、批量制白模及人工勾选验收 |
| `13` | **素材库** | `/asset-lib` | 视频/图片/宫格整图/电商套图统一治理，10MB 分片续传、流式批量 ZIP 打包与引用保护删除 |
| `17` | **历史项目** | `/history-projects` | 短剧拆解与视频分析报告回溯，支持单条记忆、全量 Markdown 及 Agent 训练 JSONL 导出 |
| `14` | **API 接入** | `/api-config` | 8 类外部模型渠道配置（AES-256-GCM 加密与留空保原值）、连通测试与动态拉取模型（默认收拢至后台） |
| `20` | **系统中心** | `/system-center` | SSE 实时监测 CPU/内存/磁盘与 6×Ascend 910B 算力及插件状态（默认收拢至后台） |
| `21` | **会员中心** | `/member-center` | 个人资料、8–128 位（含大小写字母与数字）改密与全端踢下线、微信扫码绑定与卡密核销 |

### 企业级后台管理中心（`/admin/*`）9 大治理板块

| 分组 | 模块 | 路由 | 核心能力 |
| :--- | :--- | :--- | :--- |
| **运营与权限** | **总览与审计** | `/admin/overview` | 平台运行指标总览、核心算力健康度与全量管理操作审计日志检索 |
| **运营与权限** | **用户管理** | `/admin/users` | 用户账户启停、手机号保存/检索与唯一校验、角色分配、空间配额与安全重置 |
| **运营与权限** | **角色权限** | `/admin/roles` | 维护内置（含不可停用 `creator`）与自定义角色，细粒度配置 **41 项权限点**（21 前台菜单 + 20 后台治理） |
| **运营与权限** | **积分与卡密** | `/admin/points` | 积分计费开关、37 项模块定价规则、账户调账流水与卡密批次核销 |
| **配置与算力** | **系统设置** | `/admin/settings` | 品牌白标、注册策略、接口限流、导航兜底开关与安全策略管控 |
| **配置与算力** | **大模型设置** | `/admin/models` | 全局外部模型渠道优先级、用户覆盖策略及本机 11 个 SRVOR 节点状态 |
| **配置与算力** | **系统中心** | `/admin/system-center` | 实时监测宿主机资源、6×Ascend 910B（NPU 2–7）算力负载与工作流服务状态 |
| **内容与资产** | **提示词管理** | `/admin/prompts` | 集中维护 143 条大师提示词库、导演包、分镜模板及 **845 条结构化技法库**（支持批量启停/CRUD） |
| **内容与资产** | **各类素材库** | `/admin/assets` | 治理全平台媒体素材、角色服饰、动作白模、音色库、数字人及口播模板 |

---

## 内置种子资产目录（`assets/`）

仓库内包含结构化预置目录（大容量原始媒体与测试输入文件按 `.gitignore` 规范排除，存放于部署节点）：

| 文件路径 | 条目数 | 用途说明 |
| :--- | :---: | :--- |
| `assets/catalog/prompt_craft_library.json` | 845 | 7 大技能域结构化表演/表情/运镜/FACS 规则与爆款技法库 |
| `assets/catalog/reference_gallery_index.json` | 3,139 | 人像(`1,499`)、服饰(`1,407`)与姿态(`233`)参考资产分类索引 |
| `assets/catalog/prompt_library.json` | 143 | 覆盖生图 / 编辑 / 视频 / 数字人 / 音乐全模态大师提示词 |
| `assets/catalog/volc_voices_94.json` / `preset_voices.json` | 94 / 8 | 火山 V3 音色列表与系统预置试听音色 |
| `assets/catalog/pose_structures.json` / `director_scripts.json` | 44 / 32 | 人体姿态结构索引与商业短片导演脚本模板 |
| `assets/templates/talking_templates.json` / `lora_catalog.json` | 24 / 19 | 口播动效模板与实测 PEFT LoRA 权重说明 |
| `assets/characters/{avatars,outfits,portraits,poses}.json` | 16 / 12 / 12 / 10 | 公共数字人主播、服装套装、人像资产与 5 视角姿态基准 |
| `assets/catalog/motion_templates.json` / `director_library_v2.json` | 12 / 9 策略 | 白模动作模板三元索引与导演创意策略参考库 |

---

## 项目目录结构

```text
OPC/
├── backend/                 # Go 1.22 核心 API 服务与异步任务引擎 (:29130)
│   ├── cmd/opc-server/      # 服务入口（含启动期 RecoverStaleTasks 自愈）
│   ├── migrations/          # PostgreSQL 嵌入式 SQL 迁移（001_init ~ 008_prompt_craft_skills）
│   └── internal/            # api (5 业务子包)、config、db、media、points、queue、security、sms、srvor、sse、storage
├── frontend/                # React 18 + Vite + Tailwind 前端工程（含独立 /login 认证页）
├── media-worker/            # Python FastAPI + FFmpeg 媒体处理与导出侧车 (:29131)
├── assets/                  # 技法库、提示词、角色、动作模板与导演剧本 JSON 种子目录
├── scripts/                 # 技法与提示词资产清洗构建流水线
├── deploy/                  # .env.example、docker-compose.remote.yml、systemd 与反代配置
└── docs/API_SPEC.md · Records/work_status.md · CHANGELOG.md
```

---

## 本地开发、测试与部署指南

1. **环境配置**：复制 [deploy/.env.example](deploy/.env.example) 为 `.env`，替换数据库/Redis/AES/JWT 密钥，并填写蓝队云短信密钥 `SMS_ACCESS_KEY_ID`、`SMS_ACCESS_KEY_SECRET` 及签名模板参数（密钥不内置在源码中）。
2. **启动依赖**：`docker compose -f deploy/docker-compose.remote.yml up -d`
3. **测试与构建**：
   ```bash
   cd backend && go vet ./... && go test -race -count=1 ./...
   CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o bin/opc-server ./cmd/opc-server
   cd ../frontend && npm ci && npm run typecheck && npm run build
   cd ../media-worker && pytest
   ```
4. **生产部署与热更新**：后端（`deploy/opc-backend.service`，`:29130`）与侧车（`deploy/opc-media.service`，`:29131`）由 `systemd` 托管；前端更新 `frontend-dist` 软链后需重启 `opc-backend.service` 刷新静态 SPA 挂载目录（无需重启 `opc-media.service` 与 NPU 容器）。

---

## 相关文档

- 版本变更历史：[CHANGELOG.md](CHANGELOG.md) · 接口契约：[docs/API_SPEC.md](docs/API_SPEC.md)
- 需求与架构：[需求文档.md](需求文档.md) · [架构设计.md](架构设计.md) · [技术决策记录.md](技术决策记录.md)
