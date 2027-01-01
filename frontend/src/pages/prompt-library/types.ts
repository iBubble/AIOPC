export type PromptModality = 'all' | 't2i' | 'i2i' | 'video' | 'digital_human' | 'music';

export interface DirectorPackSegment {
  index?: number;
  duration_sec: number;
  prompt: string;
  camera?: string;
}

export interface DirectorPack {
  id: string;
  workspace_id?: string;
  is_builtin?: boolean;
  is_system?: boolean;
  is_public?: boolean;
  deletable?: boolean;
  name: string;
  description?: string;
  workflow_id: string;
  common_params?: Record<string, unknown>;
  segments: DirectorPackSegment[];
  asset_refs?: Array<
    | string
    | {
        kind?: string;
        asset_id?: string;
        id?: string;
        name?: string;
        scope?: string;
        segment_index?: number;
        url?: string;
      }
  >;
  created_at?: string;
  updated_at?: string;
}

export function isBuiltinDirectorPack(pack: DirectorPack): boolean {
  if (pack.is_builtin === true || pack.is_system === true || pack.is_public === true || pack.deletable === false) {
    return true;
  }
  if (typeof pack.workspace_id === 'string' && pack.workspace_id.trim() === '') return true;
  if (/^(dpk|pack)_(builtin|seed|preset|system)_/i.test(pack.id)) return true;
  return false;
}

export interface RecommendedLoraObj {
  name?: string;
  scale?: number;
  local_path?: string;
}

export interface MasterPromptItem {
  id: string;
  modality: Exclude<PromptModality, 'all'> | string;
  title: string;
  category?: string;
  sub_category?: string;
  engine?: string;
  aspect_ratio?: string;
  prompt_zh?: string;
  prompt_en?: string;
  style?: string;
  lyrics?: string;
  duration_preset?: string;
  mood?: string;
  genre?: string;
  negative_prompt?: string;
  recommended_lora?: string | RecommendedLoraObj | null;
  tags?: string[];
}

export const WORKFLOW_OPTIONS = [
  { id: 'DIRECTOR_TESTED8', label: 'DIRECTOR_TESTED8 · 经典 8 步导演流' },
  { id: 'H3_T2VA_CINEMA', label: 'H3_T2VA_CINEMA · 音画同出电影级' },
  { id: 'H3_FL2VA_STORY', label: 'H3_FL2VA_STORY · 首尾帧连贯叙事' },
  { id: 'H3_REF2VA_CAST', label: 'H3_REF2VA_CAST · 多参考角色一致' },
  { id: 'WAN_DIRECT_FAST', label: 'WAN_DIRECT_FAST · 极速单镜直出' },
] as const;

export const MODALITY_META: Record<
  Exclude<PromptModality, 'all'>,
  { label: string; route: string; actionLabel: string; isAvatar?: boolean }
> = {
  t2i: { label: '文生图', route: '/image-gen?tab=smart-image', actionLabel: '送入图片生成' },
  i2i: { label: '图生图编辑', route: '/image-gen?tab=smart-image', actionLabel: '送入参考编辑' },
  video: { label: '视频生成', route: '/video-gen?tab=smart-video', actionLabel: '送入视频生成' },
  digital_human: {
    label: '数字人',
    route: '/digital-human?tab=text-avatar',
    actionLabel: '送入数字人台',
    isAvatar: true,
  },
  music: { label: '音乐创作', route: '/music-studio?tab=compose', actionLabel: '送入音乐工坊' },
};

export function formatLoraBadge(lora?: string | RecommendedLoraObj | null): string | null {
  if (!lora) return null;
  if (typeof lora === 'string') return lora.trim() || null;
  if (lora.name) {
    return typeof lora.scale === 'number' ? `${lora.name} ×${lora.scale}` : lora.name;
  }
  return null;
}

export function normalizePromptsResponse(data: unknown): MasterPromptItem[] | null {
  if (Array.isArray(data)) return data as MasterPromptItem[];
  if (!data || typeof data !== 'object') return null;
  const obj = data as Record<string, unknown>;
  if (Array.isArray(obj.items)) return obj.items as MasterPromptItem[];
  if (Array.isArray(obj.prompts)) return obj.prompts as MasterPromptItem[];
  if (obj.categories && typeof obj.categories === 'object') {
    const merged: MasterPromptItem[] = [];
    Object.values(obj.categories as Record<string, unknown>).forEach((arr) => {
      if (Array.isArray(arr)) merged.push(...(arr as MasterPromptItem[]));
    });
    return merged;
  }
  return null;
}
