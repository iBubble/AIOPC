import type { ModuleIconName } from './icons';

export type ModuleGroupId = 'hub' | 'visual' | 'avatar-audio' | 'clip-ops' | 'assets-system';

export interface ModuleGroupMeta {
  id: ModuleGroupId;
  label: string;
  enLabel: string;
}

export interface ModuleTabMeta {
  id: string;
  label: string;
  description: string;
  accent?: 'default' | 'avatar';
}

export interface ModuleMeta {
  code: string;
  slug: string;
  path: string;
  name: string;
  eyebrow: string;
  description: string;
  icon: ModuleIconName;
  group: ModuleGroupId;
  accentVariant?: 'default' | 'avatar';
  defaultSidebarVisible?: boolean;
  managedInAdmin?: boolean;
  tabs: ModuleTabMeta[];
  endpoints: string[];
}

export const MODULE_GROUPS: ModuleGroupMeta[] = [
  { id: 'hub', label: '智能中枢', enLabel: 'INTELLIGENCE HUB' },
  { id: 'visual', label: '视觉视频工坊', enLabel: 'VISUAL & VIDEO STUDIO' },
  { id: 'avatar-audio', label: '数字人与音频', enLabel: 'AVATAR & AUDIO LAB' },
  { id: 'clip-ops', label: '复刻与运营矩阵', enLabel: 'CLIP & OPS MATRIX' },
  { id: 'assets-system', label: '资产与系统', enLabel: 'ASSETS & SYSTEM' },
];

/** 前 10 个核心模块（分组：智能中枢 / 视觉视频工坊 / 数字人与音频） */
export const MODULE_CATALOG_PART_A: ModuleMeta[] = [
  {
    code: '01',
    slug: 'ai-assistant',
    path: '/ai-assistant',
    name: 'AI 智能助手',
    eyebrow: '01 · SUPER AGENT & GATEWAY',
    description: '多模态超级智能体对话工作台，支持 4 预设模式、≤8×64MB 附件、SSE 流式输出与 OpenClaw 远程网关。',
    icon: 'Bot',
    group: 'hub',
    tabs: [
      { id: 'super-agent', label: '超级智能体', description: '4 预设模式、多附件推理、停止/重试与导出 Markdown' },
      { id: 'openclaw', label: 'OpenClaw 网关', description: '远程 Agent 网关连接、会话切换与指令流转' },
    ],
    endpoints: ['GET /api/v1/chat/sessions', 'POST /api/v1/chat/sessions/{id}/completions'],
  },
  {
    code: '07',
    slug: 'director-storyboard',
    path: '/director-storyboard',
    name: 'AI影视导演分镜系统',
    eyebrow: '07 · DIRECTOR STORYBOARD',
    description: '影视级导演台与分镜策划，涵盖生产模板、广告策略、资产圣经、≥30 套提示词与 8 大标杆案例。',
    icon: 'Clapperboard',
    group: 'hub',
    tabs: [
      { id: 'director-desk', label: 'AI 导演台', description: '结构化剧本分镜生成并一键送入全功能导演台' },
      { id: 'templates', label: '模板提示词库', description: '≥30 套影视/商业短片结构化模板提示词检索' },
      { id: 'works', label: '作品与完整方法', description: '8 大标杆案例拆解、分镜方法论与开源资料' },
    ],
    endpoints: ['POST /api/v1/director/generate', 'GET /api/v1/director/templates', 'GET /api/v1/director/works'],
  },
  {
    code: '18',
    slug: 'prompt-library',
    path: '/prompt-library',
    name: '提示词库',
    eyebrow: '18 · PROMPT & DIRECTOR PACKS',
    description: '导演包资产管理与多模态大师提示词库，支持搜索、一键复用与 ZIP 跨机迁移导入导出。',
    icon: 'BookMarked',
    group: 'hub',
    defaultSidebarVisible: false,
    managedInAdmin: true,
    tabs: [
      { id: 'director-packs', label: '导演包管理', description: '导演包搜索、保存、一键复用与 ZIP 导入导出' },
      { id: 'master-prompts', label: '大师提示词库', description: '覆盖 t2i / i2i / video / digital_human / music 全模态' },
    ],
    endpoints: ['GET /api/v1/prompt-library/packs', 'GET /api/v1/prompt-library/prompts'],
  },
  {
    code: '03',
    slug: 'image-gen',
    path: '/image-gen',
    name: '图片生成',
    eyebrow: '03 · IMAGE & E-COMMERCE',
    description: '文生图、最多 9 图参考编辑、@角色资产引入与 LoRA 控制，以及 8 平台电商套图自动化流水线。',
    icon: 'Image',
    group: 'visual',
    tabs: [
      { id: 'smart-image', label: '智能图片', description: 'Z-Image-Turbo 文生图、Qwen-Edit 多图编辑与 @ 角色引用' },
      { id: 'ecommerce', label: '电商制图', description: '8 平台视觉模板、11/15/25 档位套图、AI 整理文案与 ZIP 导出' },
    ],
    endpoints: ['POST /api/v1/images/generate', 'POST /api/v1/images/edit', 'POST /api/v1/ecommerce/projects'],
  },
  {
    code: '04',
    slug: 'video-gen',
    path: '/video-gen',
    name: '视频生成',
    eyebrow: '04 · VIDEO & DIRECTOR CONSOLE',
    description: '文/图/多图视频生成、AI 长短写作、宫格分镜图制作与拆格合成、6 模式全功能导演台。',
    icon: 'Video',
    group: 'visual',
    tabs: [
      { id: 'smart-video', label: '智能生成', description: '单镜头生成、AI 写作、长视频分段、宫格分镜图制作与拆格合成' },
      { id: 'director-console', label: '全功能导演台', description: '6 模式、公共参数、5 工作流、分段 ≤10s 校验与导演包复用' },
    ],
    endpoints: ['POST /api/v1/videos/generate', 'POST /api/v1/images/grid-storyboard/generate', 'POST /api/v1/videos/grid-storyboard/split', 'POST /api/v1/videos/director/submit'],
  },
  {
    code: '05',
    slug: 'product-360',
    path: '/product-360',
    name: '360度商品展示',
    eyebrow: '05 · 360° PRODUCT ORBIT',
    description: '单商品图自动补白去透明，支持 4/8/28 步档位与 512/768 正方形 360° 环绕展示短片。',
    icon: 'Orbit',
    group: 'visual',
    tabs: [
      { id: 'orbit-studio', label: '环绕短片生成', description: '单图输入、步数与分辨率档位配置及实时任务队列' },
    ],
    endpoints: ['POST /api/v1/product-360/generate', 'GET /api/v1/product-360/tasks'],
  },
  {
    code: '11',
    slug: 'video-hd',
    path: '/video-hd',
    name: '视频高清处理',
    eyebrow: '11 · VIDEO SUPER RESOLUTION',
    description: '720P / 1080P / 4K 多档位超分增强队列，采用双步人工无水印预览验收机制后解锁下载与入库。',
    icon: 'Sparkles',
    group: 'visual',
    tabs: [
      { id: 'upscale-queue', label: '超分队列', description: '创建 720P/1080P/4K 增强任务并追踪处理进度' },
      { id: 'watermark-review', label: '无水印验收', description: '预览核验画质并确认无水印后解锁下载与素材入库' },
    ],
    endpoints: ['POST /api/v1/video-hd/upscale', 'POST /api/v1/video-hd/{task_id}/confirm'],
  },
  {
    code: '08',
    slug: 'digital-human',
    path: '/digital-human',
    name: '数字人',
    eyebrow: '08 · DIGITAL HUMAN STUDIO',
    description: '覆盖 6 大生产模式：文字口播、长音频分段、视频人物口播、不露脸配音解说、高清固定镜头及全驱数字人·API。',
    icon: 'UserRound',
    group: 'avatar-audio',
    accentVariant: 'avatar',
    tabs: [
      { id: 'text-avatar', label: '文字口播', description: '共享音色库 + 200 字台词自动推荐时长生成' },
      { id: 'long-audio', label: '长音频分段', description: '自动切段采样延续动作并保留完整原声' },
      { id: 'video-avatar', label: '视频人物口播', description: '原视频动作参考 ≤5s 或首帧完整音频分段' },
      { id: 'faceless-dubbing', label: '不露脸解说', description: '画面短循环、长截短自动对齐解说音轨' },
      { id: 'hd-fixed', label: '高清固定镜头', description: '主图 + 侧脸辅助，3-12s 24fps 帧对齐试用' },
      { id: 'full-drive', label: '全驱数字人·API', description: '优雅紫专属三步向导、8 公共形象、我的角色与公网签名图链', accent: 'avatar' },
    ],
    endpoints: ['POST /api/v1/digital-human/text-avatar', 'POST /api/v1/digital-human/long-audio', 'POST /api/v1/digital-human/full-drive/submit'],
  },
  {
    code: '09',
    slug: 'music-studio',
    path: '/music-studio',
    name: '音乐创作',
    eyebrow: '09 · AI MUSIC STUDIO',
    description: '支持曲风本地整理预览、结构化歌词标签、YuE2 30s–5m 异步作曲、SheetSage2 扒谱与工作后台监控。',
    icon: 'Music2',
    group: 'avatar-audio',
    tabs: [
      { id: 'compose', label: '智能创作', description: '曲风整理、歌词结构标签、生成队列试听与复用' },
      { id: 'transcribe', label: '音频扒谱', description: 'SheetSage2 上传音频自动识别和弦与旋律谱' },
      { id: 'backend-status', label: '工作后台', description: '音乐引擎队列摘要与管理员只读详情监控' },
    ],
    endpoints: ['POST /api/v1/music/polish-style', 'POST /api/v1/music/generate', 'POST /api/v1/music/transcribe'],
  },
  {
    code: '10',
    slug: 'voice-lab',
    path: '/voice-lab',
    name: '语音实验室',
    eyebrow: '10 · VOICE & SPEECH LAB',
    description: '共享音色库（与数字人实时同步）、19 种中文方言声音克隆、火山豆包 V3 音色、变声/分离与全局 F1 STT。',
    icon: 'AudioLines',
    group: 'avatar-audio',
    tabs: [
      { id: 'voice-library', label: '共享音色库', description: '系统/自定义音色管理，与数字人模块实时同步' },
      { id: 'voice-clone', label: '声音克隆 & 方言', description: '3-20s 样本克隆、授权确认勾选与 19 种中文方言试听' },
      { id: 'volc-v3', label: '火山云音色 V3', description: '火山豆包云音色检索与参考音频一键入库' },
      { id: 'stt-tools', label: 'STT 与音频处理', description: '中文语音转文字测试、变声与人声分离' },
    ],
    endpoints: ['GET /api/v1/voices', 'POST /api/v1/voices/clone', 'POST /api/v1/audio/stt'],
  },
];
