# OPC工作站 Web 平台全量 API 接口契约规范（v1）

> **适用范围**：本契约作为前后端、Python 媒体侧车与 4 大后端业务子包并行开发的唯一真相源（Single Source of Truth）。  
> **基础路径**：`/api/v1`（公开健康探活 `/healthz` 与 `/api/v1/healthz` 免鉴权；公网签名媒体直链 `/media/s/{token}/{filename}` 按 HMAC 签名放行）。

---

## 1. 统一响应协议与错误码

### 1.1 标准 JSON 响应包装
所有非二进制、非 SSE 的接口均统一返回：
```json
{
  "code": 0,
  "data": {},
  "message": "ok"
}
```
分页列表结构（置于 `data` 中）：
```json
{
  "items": [],
  "total": 42,
  "page": 1,
  "page_size": 20
}
```

### 1.2 全局错误码表
| `code` | HTTP 状态 | 语义说明 |
| :---: | :---: | :--- |
| `0` | 200 | 成功 |
| `40001` | 400 | 请求参数校验失败（字段缺失、长度或枚举越界） |
| `40101` | 401 | 未登录或 Token 过期/已被改密踢出 |
| `40301` | 403 | 权限不足（需要 `admin` 角色或无权操作他人工作空间） |
| `40401` | 404 | 资源或任务不存在 |
| `40901` | 409 | 业务冲突（账号已存在、素材被引用、状态不可转换） |
| `41301` | 413 | 文件超过单件大小上限 |
| `42901` | 429 | 请求频率超限或模型队列已满 |
| `50001` | 500 | 服务端内部错误 |
| `50201` | 502 | 上游 SRVOR 模型或外部第三方 API 调用失败 |
| `50301` | 503 | 媒体侧车或底层推理服务暂未就绪 |

### 1.3 鉴权与多工作空间隔离
- 请求头：`Authorization: Bearer <JWT>`（SSE `EventSource` 支持通过 Query `?token=<JWT>` 传递）。
- 密码策略：长度严格限定 `12–128` 字符；修改密码后服务端立刻撤销该用户在 Redis 中的全端会话（`session_version` 递增）。
- API Key 脱敏：所有 `/api/v1/providers*` 与 `/api/v1/digital-human/channels*` 接口**严禁返回明文密钥**，仅返回 `has_api_key: true` 与掩码 `api_key_masked`（如 `sk-****89ab`）；更新时若 `api_key` 留空则保留数据库加密原值。

---

## 2. SSE 实时事件流与异步任务状态机

### 2.1 SSE 订阅端点
- `GET /api/v1/events/stream`（订阅当前工作空间全部任务进度、系统遥测与通知）
- `GET /api/v1/tasks/{id}/stream`（订阅单个任务实时分段状态）
- 必须响应头：`Content-Type: text/event-stream; charset=utf-8`、`Cache-Control: no-cache, no-transform`、`X-Accel-Buffering: no`、`Connection: keep-alive`。
- 心跳：服务端每 `20s` 发送 `: ping\n\n` 保持连接不被中间网关回收。

### 2.2 SSE 事件结构
```text
event: task.progress
data: {"task_id":"tsk_xxx","module":"digital_human","status":"segmented","progress":45,"seg_idx":5,"seg_total":11,"stage":"分段口型采样","message":"第 5/11 段采样中","output_asset_id":"","updated_at":"2026-12-17T01:00:00Z"}
```
事件类型枚举：`task.created`、`task.progress`、`task.completed`、`task.failed`、`task.cancelled`、`system.telemetry`、`chat.delta`、`kf.message`。

### 2.3 统一任务状态机与接口
- 状态枚举：`queued` -> `running` / `segmented` -> `pending_review`（高清无水印验收、白模验收） -> `completed`；终态含 `cancelled`、`failed`。
- `GET /api/v1/tasks`（支持 `module`, `status`, `page`, `page_size`）
- `GET /api/v1/tasks/{id}`（含 `segments` 分段明细与 `params_snapshot`）
- `POST /api/v1/tasks/{id}/cancel`（取消排队/运行中任务）
- `POST /api/v1/tasks/{id}/retry`（失败/中断断点重试）
- `POST /api/v1/tasks/{id}/review`（人工验收：`{approved: true|false, watermark_free?: true, note?: ""}`）
- `GET /api/v1/tasks/{id}/reuse`（返回脱敏后的完整参数快照用于一键复用）

---

## 3. 10MB 分片上传与媒体资产端点

- `POST /api/v1/uploads/init`：`{filename, size, mime_type, category, chunk_size?: 10485760}` -> `{upload_id, chunk_size, total_chunks, uploaded_chunks: []}`
- `PUT /api/v1/uploads/{upload_id}/chunks/{index}`：`application/octet-stream`（单片 ≤10MB，支持幂等重试）
- `POST /api/v1/uploads/{upload_id}/complete`：合并分片、FFmpeg 探针提取分辨率/时长/缩略图并写入 `media_assets` -> 返回完整 `MediaAsset` 对象。
- `POST /api/v1/uploads/direct`：`multipart/form-data`（≤50MB 快速小文件直传）。
- `GET /api/v1/assets/{id}/signed-url`：签发带过期时间的 HMAC 公网临时直链 `/media/s/{token}/{filename}`（供全驱数字人等外部渠道拉取）。

---

## 4. 四大后端业务子包全量 21 模块 REST 路由矩阵

### 包 A：`handlers_core`（认证/会员/空间/API接入/素材库/系统中心/AI助手）
| 模块 | Method & Path | 核心功能 |
| :--- | :--- | :--- |
| **公共配置** | `GET /api/v1/public/bootstrap` | 返回动态品牌名、副标、版权牌、导航开关、默认算力就绪状态（免鉴权） |
| **认证与会员(21)** | `GET /api/v1/auth/sms/captcha`、`POST /api/v1/auth/sms/send` | 获取防人机图形验证码、发送注册/找回密码短信验证码（`scene`: `register` \| `reset_password`） |
| | `POST /api/v1/auth/register`、`POST /api/v1/auth/login`、`POST /api/v1/auth/password/reset`、`POST /api/v1/auth/logout` | 短信注册、账密登录、手机验证码找回重置密码（8-128位含大小写与数字，立即吊销全端会话）、退出登录 |
| | `GET /api/v1/auth/me`、`PATCH /api/v1/member/profile` | 获取当前用户与工作空间、修改昵称(≤80字)/头像 |
| | `POST /api/v1/member/password` | 修改密码（8-128位含大小写与数字，强制踢出全端历史会话） |
| | `GET /api/v1/member/overview`、`GET /api/v1/member/plans`、`POST /api/v1/member/redeem` | 使用概览、套餐权益、卡密核销 |
| | `GET /api/v1/member/wechat-bind-qr`、`POST /api/v1/member/wechat-bind` | 微信开放平台网页扫码绑定 |
| **API 接入(14)** | `GET /api/v1/providers`、`PUT /api/v1/providers/{card_type}` | 查询脱敏配置列表、独立保存 8 类配置卡片（留空保原密钥） |
| | `POST /api/v1/providers/{card_type}/test`、`POST /api/v1/providers/{card_type}/models` | 连接探活、动态拉取远端可用模型清单 |
| | `GET /api/v1/providers/local-reference` | 返回服务端开放 API 参考说明 |
| **素材库(13)** | `GET /api/v1/assets`、`GET /api/v1/assets/stats`、`GET /api/v1/assets/{id}` | 按视频(全部/高清)/图片/电商图筛选与统计总览 |
| | `GET /api/v1/assets/{id}/download`、`POST /api/v1/assets/batch-zip`、`DELETE /api/v1/assets/{id}` | 单文件/流式批量 ZIP 下载、引用检查与删除 |
| **系统中心(20)** | `GET /api/v1/system/telemetry`、`GET /api/v1/system/telemetry/stream` | 服务器 CPU/内存/磁盘与 8 张 NPU / SRVOR 模型在线状态（SSE） |
| | `GET /api/v1/system/workflows`、`GET /api/v1/system/plugins`、`GET /api/v1/system/version` | 可用工作流方案、LoRA 与服务组件只读状态、前后端版本与更新日志 |
| | `PUT /api/v1/system/settings`（仅 `admin`） | 动态更新品牌名、版权文案与全局限流策略 |
| **AI 智能助手(01)** | `GET /api/v1/chat/sessions`、`POST /api/v1/chat/sessions`、`DELETE /api/v1/chat/sessions/{id}` | 多会话管理（支持 4 预设模式与 OpenClaw 远程网关切换） |
| | `GET /api/v1/chat/sessions/{id}/messages`、`GET /api/v1/chat/sessions/{id}/export` | 历史消息查询、导出 Markdown |
| | `POST /api/v1/chat/sessions/{id}/completions`、`POST /api/v1/chat/messages/{id}/retry` | SSE 流式多模态对话（支持 ≤8×64MB 附件）、停止与重试 |

### 包 B：`handlers_visual`（图片/电商/视频/导演分镜/360°/高清/角色资源库）
| 模块 | Method & Path | 核心功能 |
| :--- | :--- | :--- |
| **图片生成(03)** | `POST /api/v1/images/generate`、`POST /api/v1/images/edit`、`GET /api/v1/images/loras` | 文生图(`Z-Image-Turbo`)/多图参考编辑(`Qwen-Edit` 1-9图+`@`角色+LoRA)/外部同步与异步通道 |
| **电商制图(03)** | `GET /api/v1/ecommerce/templates`、`POST /api/v1/ecommerce/organize-copy` | 8 平台视觉模板、3 档位配置、AI 智能整理三段详情文案 |
| | `GET /api/v1/ecommerce/projects`、`POST /api/v1/ecommerce/projects`、`GET /api/v1/ecommerce/projects/{id}` | 创建与查询电商套图项目（11/15/25 张四分类） |
| | `POST /api/v1/ecommerce/projects/{id}/retry-failed`、`GET /api/v1/ecommerce/projects/{id}/zip` | 仅重试失败项、分类结构 ZIP 流式下载 |
| **视频生成(04)** | `POST /api/v1/videos/generate`、`POST /api/v1/videos/ai-write`、`POST /api/v1/videos/long-write` | 单镜头文/图/多图视频生成、单段 AI 写作、长视频 1-3 段拆分 |
| | `POST /api/v1/videos/grid-storyboard/split`、`POST /api/v1/videos/grid-storyboard/compose` | 6/9/18/25 宫格拆格裁边、逐镜修图与静音硬切合成 |
| | `POST /api/v1/videos/director/submit` | 全功能导演台提交（6 模式、公共参数、5 工作流、分段≤10s 校验） |
| **360°展示(05)** | `POST /api/v1/product-360/generate`、`GET /api/v1/product-360/tasks` | 单商品图自动补白生成 360° 环绕短片（4/8/28 步、512/768） |
| **导演分镜(07)** | `POST /api/v1/director/generate`、`GET /api/v1/director/templates`、`GET /api/v1/director/works` | AI 导演台生成结构化方案、模板提示词库(≥30 套)、8 标杆案例与方法论 |
| | `GET /api/v1/director/scripts`、`GET /api/v1/director/scripts/{id}/export` | 已生成方案列表与 JSON 导出、一键送入导演台 payload |
| **视频高清(11)** | `POST /api/v1/video-hd/upscale`、`POST /api/v1/video-hd/{task_id}/confirm` | 720P/1080P/4K 增强任务、人工确认无水印后解锁下载与入库 |
| **角色资源库(12)** | `GET /api/v1/characters`、`POST /api/v1/characters`、`DELETE /api/v1/characters/{id}` | 姿态(5视角)/服饰(品类色系)/人像(分区发型) 多维检索与私有新增 |
| | `GET /api/v1/motion-templates`、`POST /api/v1/motion-templates/from-video`、`POST /api/v1/motion-templates/import` | 白模动作模板列表、彩色原片批量制白模、导入已有白模 |
| | `POST /api/v1/motion-templates/{id}/approve`、`GET /api/v1/motion-templates/open-datasets` | 白模人工勾选验收、开源动作数据集与许可清单 |

### 包 C：`handlers_avatar_audio`（数字人6模式/音乐创作/语音实验室/全局 F1 STT）
| 模块 | Method & Path | 核心功能 |
| :--- | :--- | :--- |
| **数字人(08)** | `POST /api/v1/digital-human/text-avatar` | 模式 1：文字口播数字人（系统/共享/临时音色 + 200字台词 + 自动推荐时长） |
| | `POST /api/v1/digital-human/long-audio` | 模式 2：长音频分段数字人（音频切段 + 分段采样延续动作 + 保留原声） |
| | `POST /api/v1/digital-human/video-avatar` | 模式 3：视频人物口播（原视频动作参考 ≤5s 或 首帧完整音频分段） |
| | `POST /api/v1/digital-human/faceless-dubbing` | 模式 4：不露脸视频配音解说（画面短循环/长截短自动对齐） |
| | `POST /api/v1/digital-human/hd-fixed` | 模式 5：高清固定镜头试用（主图+辅助侧脸 + 3-12s + 24fps 帧数对齐） |
| | `GET /api/v1/digital-human/public-avatars`、`GET/POST/DELETE /api/v1/digital-human/custom-roles` | 全驱数字人公共形象(8 位)与「我的角色」管理（支持自动签发公网图链） |
| | `GET/PUT /api/v1/digital-human/channels`、`POST /api/v1/digital-human/full-drive/submit`、`GET /api/v1/digital-human/full-drive/tasks/{remote_id}` | 全驱数字人渠道配置（主站/中转站 AES 加密）、三步向导提交与任务号反查 |
| **音乐创作(09)** | `POST /api/v1/music/polish-style`、`POST /api/v1/music/generate-lyrics`、`POST /api/v1/music/generate`、`POST /api/v1/music/transcribe` | 本地曲风整理预览、Qwen3.8 AI 一键生成/润色结构化歌词（带 `[Intro]`/`[Verse]`/`[Chorus]`/`[Bridge]`/`[Outro]` 与建议曲风）、YuE2 异步音乐生成、SheetSage2 音频扒谱 |
| | `GET /api/v1/music/backend-status` | 工作后台状态（普通用户脱敏队列摘要，管理员看详情） |
| **语音实验室(10)** | `GET /api/v1/voices`、`GET /api/v1/voices/{id}/sample`、`POST /api/v1/voices/clone`、`DELETE /api/v1/voices/{id}` | 共享音色库（规范预置秒播 + 与数字人实时同步）、音色样音缓存直出（Range 206）、声音克隆（3-20s + 强制授权勾选） |
| | `GET /api/v1/voices/dialects`、`POST /api/v1/voices/tts`、`POST /api/v1/voices/convert`、`POST /api/v1/voices/separate` | 19 种中文方言列表、克隆 TTS 试听、变声、人声分离 |
| | `GET /api/v1/voices/volc-catalog`、`POST /api/v1/voices/volc-synthesize` | 火山豆包云音色 V3 检索与参考音频入库 |
| | `POST /api/v1/audio/stt` | 中文语音转文字（供页内测试与全局 `F1` / 右下角悬浮球语音输入） |

### 包 D：`handlers_clip_ops`（智能剪辑/口播模板/剪映OTIO/微信客服+运营/视频分析/复刻/短剧/历史/提示词）
| 模块 | Method & Path | 核心功能 |
| :--- | :--- | :--- |
| **智能剪辑(06)** | `GET/POST /api/v1/clips/projects`、`GET /api/v1/clips/projects/{id}`、`POST /api/v1/clips/projects/{id}/analyze` | 创建剪辑工程(≤100素材+SRT)、触发 ASR+LLM 高光切片与多机位音频偏移分析 |
| | `GET/POST /api/v1/clips/projects/{id}/candidates`、`PATCH /api/v1/clips/candidates/{cid}` | 候选切片列表、帧级入出点/改字/构图/音量微调与审批 |
| | `GET/POST /api/v1/clips/projects/{id}/versions`、`POST /api/v1/clips/projects/{id}/render` | 版本快照恢复、多平台渲染与「玻璃星轨」等完整动效工程渲染 |
| | `GET /api/v1/clips/templates`、`POST /api/v1/clips/talking-render` | 口播模板清单（含 16+ 动效模板）与一键口播模板剪辑 |
| | `POST /api/v1/clips/projects/{id}/export/jianying`、`POST /api/v1/clips/projects/{id}/export/otio` | 导出剪映专业版草稿 ZIP 包与标准 `.otio` 时间线 |
| | `GET/POST/PATCH/DELETE /api/v1/clips/analytics` | 分发复盘运营指标登记、多平台筛选与原工程溯源 |
| **微信客服(02)** | `GET/POST /api/v1/wechat-agent/callback` | 企业微信客服官方公网 HTTPS 回调（支持明文/AES 验签，免用户 JWT） |
| | `GET/PUT /api/v1/kf/channel`、`POST /api/v1/kf/channel/test` | 企业微信渠道凭据（AES 加密）、连接测试与自动回复策略 |
| | `GET/POST/PUT/DELETE /api/v1/kf/rules`、`POST /api/v1/kf/debug/chat`、`POST /api/v1/kf/debug/simulate` | 多优先级关键词基础话术、模型直连测试、客服消息模拟联调 |
| | `GET /api/v1/kf/conversations`、`GET/POST /api/v1/kf/conversations/{id}/messages`、`POST /api/v1/kf/conversations/{id}/takeover` | 会话工作台列表、消息收发、人工接管与交还 AI |
| | `GET/POST /api/v1/ops/accounts`、`GET /api/v1/ops/templates`、`POST /api/v1/ops/videos/render`、`GET/POST /api/v1/ops/publish-tasks` | 短视频运营：抖音 OAuth / 视频号档案、8 套竖屏模板合成、立即/定时发布 |
| **视频分析(15)** | `POST /api/v1/analysis/extract`、`POST /api/v1/analysis/motion-replica` | 提取时序深度/人体白模、多视图(1-3图)原片动作复刻 |
| **视频复刻(16)** | `POST /api/v1/replica/white-model`、`POST /api/v1/replica/original/analyze`、`POST /api/v1/replica/original/start` | 白模动作迁移、原视频单人替换分析(人物遮罩+候选切点复核)、断点续跑 |
| **短剧工坊(19)** | `POST /api/v1/drama/decompose`、`GET /api/v1/drama/projects`、`GET /api/v1/drama/projects/{id}` | 本地短剧/链接拆解（3-30s），输出导演思维+三视图+分镜并归档历史 |
| **历史项目(17)** | `GET /api/v1/history/reports`、`GET /api/v1/history/reports/{id}`、`DELETE /api/v1/history/reports/{id}`、`GET /api/v1/history/export` | 拆解/分析报告检索与还原、单条记忆/全量 Markdown/智能体 JSONL 导出 |
| **提示词库(18)** | `GET/POST /api/v1/prompt-library/packs`、`GET /api/v1/prompt-library/packs/{id}/export`、`POST /api/v1/prompt-library/packs/import` | 导演包搜索/保存/一键复用/ZIP 跨机导入导出 |
| | `GET /api/v1/prompt-library/prompts` | 多模态大师提示词库（t2i/i2i/video/digital_human/music）检索与复制 |
