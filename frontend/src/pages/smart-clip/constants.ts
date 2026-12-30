import { getAuthToken } from '@/lib/api';
import type {
  GalleryGroupId,
  SmartClipTabId,
  TalkingPreviewVariant,
  TalkingTemplate,
  TalkingTemplateFamily,
} from './types';

export const PREVIEW_VARIANT_STORAGE_KEY = 'opc_talking_preview_variant';

export const SMART_CLIP_TABS: { id: SmartClipTabId; label: string; hint: string }[] = [
  { id: 'auto-clip', label: '自动剪辑', hint: '≤100素材 + SRT + 3模式' },
  { id: 'templates', label: '模板样片', hint: '19口播 + 51动效真片' },
  { id: 'talking-clip', label: '口播模板剪辑', hint: '零手填一键套模板' },
  { id: 'tasks', label: '任务中心', hint: '帧级审片编辑器' },
  { id: 'finished', label: '成品中心', hint: '剪映 ZIP & OTIO' },
  { id: 'analytics', label: '分发复盘', hint: '多平台指标与溯源' },
];

export const PROCESSING_MODES = [
  { id: 'single_replay_slice', label: '单条长回放高光切片', desc: '单路直播/访谈自动 ASR + 语义切分高光段' },
  { id: 'multi_replay_best', label: '多机位回放择优对齐', desc: 'FFT 音频互相关毫秒级对齐多机位并择优切换' },
  { id: 'multi_asset_assemble', label: '多素材智能组片', desc: '最多 100 路主素材与 B-Roll 按叙事结构自动拼装' },
] as const;

export const CONTENT_STRUCTURES = [
  { id: 'full_qa', label: '完整问答拆解' },
  { id: 'golden_hook', label: '黄金 3 秒痛点钩子' },
  { id: 'three_steps', label: '三步方法论清单' },
  { id: 'story_arc', label: '起承转合故事线' },
  { id: 'product_review', label: '种草测评对比' },
  { id: 'highlight_reel', label: '高燃金句混剪' },
];

export const TEMPLATE_CATEGORIES = [
  { id: 'all', label: '全部模板' },
  { id: 'full_motion', label: '完整动效' },
  { id: 'live_talking', label: '真人口播' },
  { id: 'basic_pack', label: '基础包装' },
  { id: 'short_ops', label: '9:16 竖屏运营' },
];

export const GALLERY_GROUPS: { id: GalleryGroupId; label: string; hint: string }[] = [
  { id: 'live_talking', label: '真人口播', hint: '19 套双画幅' },
  { id: 'full_motion', label: '完整动效', hint: '8 套母版' },
  { id: 'basic_pack', label: '基础包装', hint: '9 套字幕' },
  { id: 'candidate_motion', label: '候选动效', hint: '34 套进阶' },
];

export const TALKING_FAMILY_FILTERS: { id: 'all' | TalkingTemplateFamily; label: string }[] = [
  { id: 'all', label: '全部 19 套' },
  { id: 'glass_orbit', label: '玻璃星轨 (1)' },
  { id: 'adu_scene', label: '阿杜原生场景 (11)' },
  { id: 'infographic', label: '信息图 (4)' },
  { id: 'liquid_glass', label: '液态玻璃 (2)' },
  { id: 'translate_zh', label: '多语言译中 (1)' },
];

export const TALKING_FAMILY_LABELS: Record<string, string> = {
  glass_orbit: '玻璃星轨',
  adu_scene: '阿杜原生场景',
  infographic: '信息图动效',
  liquid_glass: '液态玻璃',
  translate_zh: '多语言译中',
  gallery: '动效样片',
  custom: '扩展模板',
};

export const PLATFORMS = [
  { id: 'douyin', label: '抖音' },
  { id: 'bilibili', label: 'B 站' },
  { id: 'xiaohongshu', label: '小红书' },
  { id: 'wechat_channels', label: '微信视频号' },
  { id: 'kuaishou', label: '快手' },
] as const;

const previewV2 = (stem: string, ext: 'jpg' | 'mp4') => `/output/templates/previews_v2/${stem}.${ext}`;

const T19 = (
  id: string,
  name: string,
  family: TalkingTemplateFamily,
  description: string,
  opts: { pack?: string; scene?: number; renderer?: string; supports_rmbg?: boolean; aliases?: string[]; tags?: string[] } = {},
): TalkingTemplate => ({
  id,
  code: id,
  name,
  category: 'live_talking',
  group: '真人口播',
  family,
  pack: opts.pack,
  scene: opts.scene,
  renderer: opts.renderer,
  aliases: opts.aliases,
  aspect_ratio: '9:16 / 16:9',
  description,
  supports_rmbg: Boolean(opts.supports_rmbg),
  tags: opts.tags ?? [TALKING_FAMILY_LABELS[family] || '真人口播', '竖横双画幅'],
  sample_title: `${name} · 真片示范`,
  preview_vertical_cover: previewV2(`${id}@1.0.0-a`, 'jpg'),
  preview_horizontal_cover: previewV2(`${id}@1.0.0-b`, 'jpg'),
  preview_vertical_url: previewV2(`${id}@1.0.0-a`, 'mp4'),
  preview_horizontal_url: previewV2(`${id}@1.0.0-b`, 'mp4'),
  preview_image: previewV2(`${id}@1.0.0-a`, 'jpg'),
  cover_url: previewV2(`${id}@1.0.0-a`, 'jpg'),
  demo_video: previewV2(`${id}@1.0.0-a`, 'mp4'),
});

/** 原版 app.asar om 数组 19 套真人口播完整体系 */
export const TALKING_TEMPLATES_19: TalkingTemplate[] = [
  T19('glass-orbit-presenter', '玻璃星轨口播', 'glass_orbit', '人物居中，玻璃卡片绕行，后半段展示重点。', {
    pack: 'glass-orbit-presenter', scene: 0, supports_rmbg: true, aliases: ['glass_star_orbit'], tags: ['旗舰动效', 'RMBG 压字', '3D 星轨'],
  }),
  T19('stage-performance', '纵深舞台', 'adu_scene', '阿杜原生场景 · 人物窗口横移，为分项卡片和连线让位。', { pack: 'stage-performance', scene: 0 }),
  T19('editorial-performance', '杂志分屏', 'adu_scene', '阿杜原生场景 · 人物与文字分栏，依次展开内容目录。', { pack: 'editorial-performance', scene: 0 }),
  T19('kinetic-performance', '节拍字效舞台', 'adu_scene', '阿杜原生场景 · 标题分拍入场，人物窗口缩为圆形。', { pack: 'kinetic-performance', scene: 0 }),
  T19('paper-balance', '纸面天平', 'adu_scene', '阿杜原生场景 · 用天平的运动对照两个概念。', { pack: 'paper-balance', scene: 0 }),
  T19('classic-performance', '原片节奏', 'adu_scene', '阿杜原生场景 · 以大字开场，逐层展开内容卡。', { pack: 'classic-performance', scene: 0 }),
  T19('paper-ball-performance', '纸面聚合', 'adu_scene', '阿杜原生场景 · 多张素材卡收拢为网络，最后聚焦主题。', { pack: 'paper-ball-performance', scene: 0 }),
  T19('stage-breakdown', '三步拆解舞台', 'adu_scene', '阿杜原生场景 · 三个要点分开演示，再汇入结论卡。', { pack: 'stage-performance', scene: 2 }),
  T19('editorial-notebook', '图解手记', 'adu_scene', '阿杜原生场景 · 把口播拆成三栏笔记，收成一页摘要。', { pack: 'editorial-performance', scene: 2 }),
  T19('paper-calendar', '纸页日历', 'adu_scene', '阿杜原生场景 · 从日历翻页展开话题标签，再汇成一页。', { pack: 'paper-ball-performance', scene: 1 }),
  T19('kinetic-focus', '镜头聚焦', 'adu_scene', '阿杜原生场景 · 素材窗口切换到局部聚焦，关键词按节拍出现。', { pack: 'kinetic-performance', scene: 1 }),
  T19('continuous-container', '观点收纳盒', 'adu_scene', '阿杜原生场景 · 概念卡片连续变形，最后收进同一个内容容器。', { pack: 'continuous-performance', scene: 0 }),
  T19('podcast-wave', '播客声波', 'infographic', 'Remotion Audiogram · 官方模板适配。原声驱动金色波形，人物与标题分栏。', { renderer: 'source-scene', aliases: ['podcast_wave_card'] }),
  T19('podcast-spectrum', '播客频谱', 'infographic', 'Remotion Audiogram · 官方模板适配。按声音频段绘制紫色动态频谱，适合访谈和播客。', { renderer: 'source-scene' }),
  T19('presenter-flow', '制作流程图', 'infographic', 'Motion Canvas 缓动 · 自制流程图场景源码。按口播段落提取关键词，连接步骤卡片。', { renderer: 'source-scene' }),
  T19('presenter-numbers', '数字拆解', 'infographic', 'ManimGL · 自制 CutMap 场景源码。提取口播中的数值逐段展示，无数字时展开讲述要点。', { renderer: 'source-scene' }),
  T19('liquid-prism', '液态玻璃 · 棱镜卡', 'liquid_glass', 'iOS 风格自制场景 · Liquid Glass React 原版折射组件。浮动标题卡与人物分栏。', { renderer: 'source-scene' }),
  T19('liquid-dock', '液态玻璃 · 悬浮胶囊', 'liquid_glass', 'iOS 风格自制场景 · Liquid Glass React 原版折射组件。全画幅人物，下方胶囊随口播换字。', { renderer: 'source-scene' }),
  T19('translate-zh', '多语言译中', 'translate_zh', '自动识别英语、日语、韩语、粤语和普通话，使用本机大模型翻译为简体字幕，保留原声和画幅。', { renderer: 'translate-zh' }),
];

const XC = (
  id: string,
  name: string,
  category: 'full_motion' | 'basic_pack' | 'candidate_motion',
  group: string,
): TalkingTemplate => ({
  id,
  code: id,
  name,
  category,
  group,
  family: 'gallery',
  aspect_ratio: '16:9 / 9:16',
  description:
    category === 'basic_pack'
      ? '在「自动剪辑」中选用这个基础字幕包装，也可直接套用于口播剪辑。'
      : '在「成品中心」打开一条切片，进入「完整动效工程」选用此模板。',
  note:
    category === 'basic_pack'
      ? '在「自动剪辑」中选用这个包装。'
      : '在「成品中心」打开一条切片，进入「完整动效工程」选用此模板。',
  preview_image: previewV2(id, 'jpg'),
  cover_url: previewV2(id, 'jpg'),
  demo_video: previewV2(id, 'mp4'),
  demo_url: previewV2(id, 'mp4'),
});

/** 原版 app.asar xC 数组 51 套动效与基础包装样片（8 完整动效 + 9 基础包装 + 34 候选动效） */
export const GALLERY_XC_TEMPLATES: TalkingTemplate[] = [
  XC('glass-orbit-presenter@1.0.0', '玻璃星轨口播', 'full_motion', '完整动效'),
  XC('classic-performance@1.0.0', '原片节奏', 'full_motion', '完整动效'),
  XC('continuous-performance@1.0.0', '连续形变', 'full_motion', '完整动效'),
  XC('stage-performance@1.0.0', '纵深舞台', 'full_motion', '完整动效'),
  XC('editorial-performance@1.0.0', '杂志分屏', 'full_motion', '完整动效'),
  XC('kinetic-performance@1.0.0', '节拍字效', 'full_motion', '完整动效'),
  XC('paper-balance@1.0.0', '纸面天平', 'full_motion', '完整动效'),
  XC('paper-ball-performance@1.0.0', '纸面聚合', 'full_motion', '完整动效'),
  XC('auto', '智能匹配', 'basic_pack', '基础包装'),
  XC('clean', '清爽口播', 'basic_pack', '基础包装'),
  XC('commerce', '商品讲解', 'basic_pack', '基础包装'),
  XC('interview', '访谈精华', 'basic_pack', '基础包装'),
  XC('montage', '氛围混剪', 'basic_pack', '基础包装'),
  XC('kinetic', '节拍观点', 'basic_pack', '基础包装'),
  XC('paper', '纸面知识卡', 'basic_pack', '基础包装'),
  XC('broadcast', '回放播报', 'basic_pack', '基础包装'),
  XC('podcast_quote', '播客引语', 'basic_pack', '基础包装'),
  XC('classic-performance@1.1.1-candidate', '原片节奏', 'candidate_motion', '候选动效'),
  XC('continuous-performance@1.1.1-candidate', '连续形变', 'candidate_motion', '候选动效'),
  XC('stage-performance@1.1.1-candidate', '纵深舞台', 'candidate_motion', '候选动效'),
  XC('editorial-performance@1.1.0-candidate', '杂志分屏', 'candidate_motion', '候选动效'),
  XC('editorial-performance@1.2.0-candidate', '杂志分屏', 'candidate_motion', '候选动效'),
  XC('editorial-performance@1.2.1-candidate', '杂志分屏', 'candidate_motion', '候选动效'),
  XC('kinetic-performance@1.1.0-candidate', '节拍字效', 'candidate_motion', '候选动效'),
  XC('kinetic-performance@1.2.0-candidate', '节拍字效', 'candidate_motion', '候选动效'),
  XC('kinetic-performance@1.2.1-candidate', '节拍字效', 'candidate_motion', '候选动效'),
  XC('paper-balance@1.1.1-candidate', '纸面天平', 'candidate_motion', '候选动效'),
  XC('paper-ball-performance@1.1.1-candidate', '纸面聚合', 'candidate_motion', '候选动效'),
  XC('doubao-console-performance@0.1.2-candidate', '仪器台演示', 'candidate_motion', '候选动效'),
  XC('doubao-console-performance@0.2.0-candidate', '仪器台演示', 'candidate_motion', '候选动效'),
  XC('doubao-console-performance@0.3.0-candidate', '仪器台演示', 'candidate_motion', '候选动效'),
  XC('doubao-console-performance@0.3.1-candidate', '仪器台演示', 'candidate_motion', '候选动效'),
  XC('vivid-sticker-performance@0.1.1-candidate', '角色与物件接力', 'candidate_motion', '候选动效'),
  XC('vivid-sticker-performance@0.2.0-candidate', '角色与物件接力', 'candidate_motion', '候选动效'),
  XC('vivid-sticker-performance@0.2.1-candidate', '角色与物件接力', 'candidate_motion', '候选动效'),
  XC('vibrant-color-performance@0.1.0-candidate', '原生竖屏', 'candidate_motion', '候选动效'),
  XC('vibrant-color-performance@0.1.1-candidate', '原生竖屏', 'candidate_motion', '候选动效'),
  XC('classic-performance@0.2.1-candidate', '原片节奏：语义镜头组候选', 'candidate_motion', '候选动效'),
  XC('classic-performance@1.1.0-candidate', '原片节奏：完整镜头组', 'candidate_motion', '候选动效'),
  XC('continuous-performance@0.2.1-candidate', '连续形变：语义镜头组候选', 'candidate_motion', '候选动效'),
  XC('continuous-performance@1.1.0-candidate', '连续形变：完整镜头组', 'candidate_motion', '候选动效'),
  XC('doubao-console-performance@0.1.1-candidate', '深色科技控制台 · 双输入融合、三步对话与手册交付', 'candidate_motion', '候选动效'),
  XC('editorial-performance@0.2.2-candidate', '杂志分屏：分栏交接与遮罩', 'candidate_motion', '候选动效'),
  XC('kinetic-performance@0.2.2-candidate', '节拍字效：整词与实体推动', 'candidate_motion', '候选动效'),
  XC('paper-balance@0.1.6-candidate', '纸面透视 · 矛盾转用途', 'candidate_motion', '候选动效'),
  XC('paper-balance@1.1.0-candidate', '纸面透视 · 矛盾转用途', 'candidate_motion', '候选动效'),
  XC('paper-ball-performance@0.1.3-candidate', '纸面聚合 · 小球与内容交付', 'candidate_motion', '候选动效'),
  XC('paper-ball-performance@1.1.0-candidate', '纸面聚合 · 小球与内容交付', 'candidate_motion', '候选动效'),
  XC('stage-performance@0.2.2-candidate', '舞台镜头：前后层与人物让位', 'candidate_motion', '候选动效'),
  XC('stage-performance@1.1.0-candidate', '舞台镜头：前后层与人物让位', 'candidate_motion', '候选动效'),
  XC('vivid-sticker-performance@0.1.0-candidate', '鲜色角色叙事 · 关键词递进、成果交接与反馈升级', 'candidate_motion', '候选动效'),
];
export const FALLBACK_TEMPLATES: TalkingTemplate[] = TALKING_TEMPLATES_19;

const TALKING_19_IDS = new Set(TALKING_TEMPLATES_19.map((t) => t.id));
const XC_IDS = new Set(GALLERY_XC_TEMPLATES.map((t) => t.id));

export const TEMPLATE_ID_ALIASES: Record<string, string> = {
  glass_star_orbit: 'glass-orbit-presenter',
  podcast_wave_card: 'podcast-wave',
  'continuous-performance': 'continuous-container',
};

export function normalizeTalkingTemplateId(rawId?: string | null): string {
  const s = (rawId ?? '').trim();
  if (!s) return 'glass-orbit-presenter';
  if (TALKING_19_IDS.has(s)) return s;
  if (TEMPLATE_ID_ALIASES[s]) return TEMPLATE_ID_ALIASES[s];
  const base = s.split('@')[0];
  if (TALKING_19_IDS.has(base)) return base;
  if (TEMPLATE_ID_ALIASES[base]) return TEMPLATE_ID_ALIASES[base];
  return s;
}

export function resolveGalleryUseTemplateId(tpl: TalkingTemplate): string {
  const normalized = normalizeTalkingTemplateId(tpl.id);
  if (TALKING_19_IDS.has(normalized)) return normalized;
  return tpl.id;
}

function isPreviewsV2(url?: string): boolean {
  return Boolean(url && url.includes('/previews_v2/'));
}

function mergeSingleTemplate(base: TalkingTemplate, incoming: TalkingTemplate): TalkingTemplate {
  return {
    ...base,
    ...incoming,
    id: base.id,
    code: base.code || incoming.code,
    name: base.name || incoming.name,
    group: base.group || incoming.group,
    family: base.family || incoming.family,
    description: incoming.description?.trim() ? incoming.description : base.description,
    preview_vertical_url: isPreviewsV2(incoming.preview_vertical_url)
      ? incoming.preview_vertical_url
      : base.preview_vertical_url,
    preview_horizontal_url: isPreviewsV2(incoming.preview_horizontal_url)
      ? incoming.preview_horizontal_url
      : base.preview_horizontal_url,
    preview_vertical_cover: isPreviewsV2(incoming.preview_vertical_cover)
      ? incoming.preview_vertical_cover
      : base.preview_vertical_cover,
    preview_horizontal_cover: isPreviewsV2(incoming.preview_horizontal_cover)
      ? incoming.preview_horizontal_cover
      : base.preview_horizontal_cover,
    preview_image: isPreviewsV2(incoming.preview_image) ? incoming.preview_image : base.preview_image,
    cover_url: isPreviewsV2(incoming.cover_url) ? incoming.cover_url : base.cover_url,
    demo_video: isPreviewsV2(incoming.demo_video) ? incoming.demo_video : base.demo_video,
  };
}

export function mergeTalkingCatalog(backendTemplates: TalkingTemplate[]): {
  core19: TalkingTemplate[];
  gallery51: TalkingTemplate[];
  extraTemplates: TalkingTemplate[];
} {
  const byCoreId = new Map<string, TalkingTemplate>(TALKING_TEMPLATES_19.map((t) => [t.id, t]));
  const byXcId = new Map<string, TalkingTemplate>(GALLERY_XC_TEMPLATES.map((t) => [t.id, t]));
  const extraMap = new Map<string, TalkingTemplate>();

  for (const item of backendTemplates) {
    const rawId = (item.id || item.code || '').trim();
    if (!rawId) continue;
    const norm = normalizeTalkingTemplateId(rawId);
    if (byCoreId.has(norm) && rawId === norm) {
      byCoreId.set(norm, mergeSingleTemplate(byCoreId.get(norm)!, item));
    } else if (byCoreId.has(norm) && TEMPLATE_ID_ALIASES[rawId]) {
      // 别名条目不覆盖官方主条目元信息，避免旧扩展模板覆盖 19 套官方配置
      continue;
    } else if (byXcId.has(rawId)) {
      byXcId.set(rawId, mergeSingleTemplate(byXcId.get(rawId)!, item));
    } else if (!TALKING_19_IDS.has(rawId) && !XC_IDS.has(rawId)) {
      extraMap.set(rawId, { ...item, family: item.family || 'custom', is_custom: true });
    }
  }
  return {
    core19: TALKING_TEMPLATES_19.map((t) => byCoreId.get(t.id) ?? t),
    gallery51: GALLERY_XC_TEMPLATES.map((t) => byXcId.get(t.id) ?? t),
    extraTemplates: Array.from(extraMap.values()),
  };
}

export function resolvePreviewMedia(
  tpl: TalkingTemplate,
  variant: TalkingPreviewVariant,
): { videoUrl: string; posterUrl: string; thumbUrl: string; isTalking19: boolean } {
  const is19 = TALKING_19_IDS.has(tpl.id);
  if (is19) {
    const videoUrl =
      variant === 'b'
        ? tpl.preview_horizontal_url || previewV2(`${tpl.id}@1.0.0-b`, 'mp4')
        : tpl.preview_vertical_url || previewV2(`${tpl.id}@1.0.0-a`, 'mp4');
    const coverUrl =
      variant === 'b'
        ? tpl.cover_horizontal_url || tpl.preview_horizontal_cover || previewV2(`${tpl.id}@1.0.0-b`, 'jpg')
        : tpl.cover_url || tpl.preview_vertical_cover || previewV2(`${tpl.id}@1.0.0-a`, 'jpg');
    return { videoUrl, posterUrl: coverUrl, thumbUrl: coverUrl, isTalking19: true };
  }
  const rawVideo = tpl.demo_url || tpl.demo_video || (XC_IDS.has(tpl.id) ? previewV2(tpl.id, 'mp4') : '');
  const rawCover = tpl.cover_url || tpl.preview_url || tpl.preview_image || (XC_IDS.has(tpl.id) ? previewV2(tpl.id, 'jpg') : '');
  const norm = (u: string) => (!u ? '' : /^(https?:|data:|blob:|\/)/i.test(u) ? u : `/${u}`);
  const cover = norm(rawCover);
  return { videoUrl: norm(rawVideo), posterUrl: cover, thumbUrl: cover, isTalking19: false };
}

export function resolveAssetMediaUrl(rawUrl?: string, assetId?: string): string {
  const base = (rawUrl || '').trim() || (assetId ? `/api/v1/assets/${encodeURIComponent(assetId)}/download?inline=1` : '');
  if (!base) return '';
  const normalized = /^(https?:|data:|blob:|\/)/i.test(base) ? base : `/${base}`;
  if (!normalized.startsWith('/api/v1/assets/')) return normalized;
  const withInline = /[?&]inline=/.test(normalized) ? normalized : `${normalized}${normalized.includes('?') ? '&' : '?'}inline=1`;
  const token = getAuthToken();
  if (!token || /[?&]token=/.test(withInline)) return withInline;
  return `${withInline}&token=${encodeURIComponent(token)}`;
}

export function readStoredPreviewVariant(): TalkingPreviewVariant {
  try {
    return window.sessionStorage.getItem(PREVIEW_VARIANT_STORAGE_KEY) === 'b' ? 'b' : 'a';
  } catch {
    return 'a';
  }
}

export function saveStoredPreviewVariant(variant: TalkingPreviewVariant): void {
  try {
    window.sessionStorage.setItem(PREVIEW_VARIANT_STORAGE_KEY, variant);
  } catch {
    // 忽略存储限制
  }
}

export function formatFrameTimecode(frame: number, fps = 30): string {
  const safe = Math.max(0, Math.round(frame));
  const totalSec = Math.floor(safe / fps);
  const f = safe % fps;
  const h = Math.floor(totalSec / 3600);
  const m = Math.floor((totalSec % 3600) / 60);
  const s = totalSec % 60;
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${pad(h)}:${pad(m)}:${pad(s)}:${pad(f)}`;
}
