export type CharacterKind = 'pose' | 'outfit' | 'portrait';
export type CharacterLibTab = CharacterKind | 'motion';

export interface CharacterVariantItem {
  angle: string;
  label: string;
  thumbUrl: string;
  imageUrl: string;
}

export interface CharacterItem {
  id: string;
  rawId?: string;
  kind: CharacterKind;
  source?: 'gallery' | 'workspace';
  code?: string;
  name: string;
  category?: string;
  series?: string;
  group?: string;
  section?: string;
  view_angle?: string;
  color_tone?: string;
  region?: string;
  hairstyle?: string;
  gender?: string;
  thumbUrl?: string;
  imageUrl: string;
  promptZh: string;
  promptEn?: string;
  skeletonSummary?: string;
  isPublic: boolean;
  nsfw_flag?: boolean;
  variants?: CharacterVariantItem[];
  tags: string[];
}

export interface MotionTemplateItem {
  id: string;
  workspace_id?: string;
  is_public?: boolean;
  name: string;
  template_type: string;
  source_type: string;
  long_side: number;
  window_sec: number;
  review_status: 'pending_review' | 'approved' | 'rejected' | string;
  preview_url?: string;
  video_url?: string;
  thumbnail_url?: string;
  thumbnail_path?: string;
  video_path?: string;
  category?: string;
  duration_sec?: number;
  description?: string;
  source_video_asset_id?: string;
  source_audio_asset_id?: string;
  output_asset_id?: string;
  started_at?: string | null;
  finished_at?: string | null;
  generation_duration_ms?: number | null;
  created_at?: string;
}

export interface OpenDatasetItem {
  id?: string;
  name: string;
  category?: string;
  scale?: string;
  format?: string;
  license: string;
  commercial_allowed?: boolean;
  commercial_use?: string;
  scope?: string;
  source_url?: string;
  url?: string;
  description_zh?: string;
  use_in_opc?: string;
  notes?: string;
}

export const POSE_ANGLES = ['全部', '正面', '斜侧', '侧面', '俯视', '仰视'] as const;
export const OUTFIT_CATEGORIES = ['全部', '春', '夏', '秋', '冬', '商务正装', '新中式', '运动健身'] as const;
export const OUTFIT_COLORS = ['全部', '黑色', '白色', '象牙白', '奶油色', '米色', '棕色', '灰色', '红色', '酒红', '粉色', '淡紫', '紫色', '蓝色', '藏蓝', '薄荷色', '绿色', '橄榄绿', '卡其', '黄色', '橙色', '金色', '银色'] as const;
export const PORTRAIT_REGIONS = ['全部', '脸部', '造型', '华东都市', '日韩风尚', '新国风'] as const;
export const PORTRAIT_HAIRSTYLES = ['全部', '短发', '中发', '中长发', '长发'] as const;
export const PORTRAIT_GENDERS = ['全部', '女性', '男性'] as const;

export function normalizeTabFromState(raw?: string): CharacterLibTab | null {
  if (!raw) return null;
  const v = raw.toLowerCase();
  if (v === 'pose' || v === 'poses' || v === '姿态库') return 'pose';
  if (v === 'outfit' || v === 'outfits' || v === 'costume' || v === 'costumes' || v === '服饰库') return 'outfit';
  if (v === 'portrait' || v === 'portraits' || v === 'face' || v === 'faces' || v === '人像库') return 'portrait';
  if (v === 'motion' || v === 'motion-templates' || v === 'video-templates' || v === '视频模板库') return 'motion';
  return null;
}

function normalizeImageUrl(raw: Record<string, unknown>): string {
  const candidate =
    [raw.image_url, raw.thumbnail_url, raw.image_path, raw.svg_path, raw.avatar_url, raw.preview_url]
      .map((v) => (typeof v === 'string' ? v.trim() : ''))
      .find(Boolean) ?? '';
  if (!candidate) return '';
  if (/^(https?:\/\/|data:|blob:|\/)/i.test(candidate)) return candidate;
  return `/${candidate}`;
}

export function normalizeCharacters(res: unknown, fallbackKind: CharacterKind): CharacterItem[] {
  const list = Array.isArray(res)
    ? res
    : res && typeof res === 'object' && Array.isArray((res as Record<string, unknown>).items)
      ? ((res as Record<string, unknown>).items as unknown[])
      : [];

  return list
    .filter((x): x is Record<string, unknown> => Boolean(x && typeof x === 'object'))
    .map((r) => {
      const meta = (r.meta && typeof r.meta === 'object' ? r.meta : {}) as Record<string, unknown>;
      const skel = (r.skeleton_notes ?? meta.skeleton_notes) as Record<string, string> | undefined;
      const skeletonSummary = skel
        ? [skel.head_neck, skel.arms, skel.hands].filter(Boolean).join('；')
        : String(meta.skeleton_summary ?? r.description ?? '');
      return {
        id: String(r.id ?? ''),
        kind: (String(r.kind || fallbackKind) as CharacterKind),
        code: String(r.code ?? ''),
        name: String(r.name ?? r.id ?? '未命名资产'),
        category: String(r.category ?? ''),
        view_angle: String(r.view_angle ?? r.angle ?? ''),
        color_tone: String(r.color_tone ?? ''),
        region: String(r.region ?? ''),
        hairstyle: String(r.hairstyle ?? ''),
        gender: String(r.gender ?? ''),
        imageUrl: normalizeImageUrl(r),
        promptZh: String(r.prompt_zh ?? r.prompt ?? ''),
        promptEn: String(r.prompt_en ?? ''),
        skeletonSummary,
        isPublic: r.is_public !== false && !r.workspace_id,
        tags: Array.isArray(r.tags) ? r.tags.map(String) : [],
      };
    });
}

export function normalizeMotionTemplates(res: unknown): MotionTemplateItem[] {
  const list = Array.isArray(res)
    ? res
    : res && typeof res === 'object' && Array.isArray((res as Record<string, unknown>).items)
      ? ((res as Record<string, unknown>).items as unknown[])
      : [];
  return list as MotionTemplateItem[];
}

export function normalizeOpenDatasets(res: unknown): OpenDatasetItem[] {
  if (Array.isArray(res)) return res as OpenDatasetItem[];
  if (res && typeof res === 'object') {
    const obj = res as Record<string, unknown>;
    if (Array.isArray(obj.datasets)) return obj.datasets as OpenDatasetItem[];
    if (Array.isArray(obj.items)) return obj.items as OpenDatasetItem[];
  }
  return [];
}
