import { extractMetaTiming } from '@/lib/generationTiming';
import { appendTokenIfApiAsset, buildDownloadHref } from './downloadUtils';

export { buildDownloadHref, downloadBlobWithAuth, formatBytes, formatDuration } from './downloadUtils';

export type AssetLibTab = 'videos' | 'images' | 'audio' | 'voices' | 'ecommerce';

export interface AssetItem {
  id: string;
  asset_type: 'video' | 'image' | string;
  source_tag: string;
  filename: string;
  mime_type: string;
  file_size: number;
  width: number;
  height: number;
  duration_sec: number;
  url: string;
  thumbnail_url: string;
  started_at?: string | null;
  finished_at?: string | null;
  generation_duration_ms?: number | null;
  created_at?: string;
}

export interface AssetStats {
  video_count: number;
  hd_video_count: number;
  image_count: number;
  audio_count: number;
  voice_count: number;
  shared_voice_count: number;
  system_voice_count: number;
  ecommerce_project_count: number;
  ecommerce_image_count: number;
  storage_used_bytes: number;
  storage_quota_bytes: number;
}

export interface EcommerceSlot {
  slot_id?: string;
  id?: string;
  category?: string;
  title?: string;
  status?: string;
  asset_id?: string;
  asset_url?: string;
  image_url?: string;
  started_at?: string | null;
  finished_at?: string | null;
  generation_duration_ms?: number | null;
}

export interface EcommerceProjectItem {
  id: string;
  product_name: string;
  platform_template: string;
  delivery_tier: string;
  status: string;
  master_asset_id?: string;
  master_image_url?: string;
  slots: EcommerceSlot[];
  started_at?: string | null;
  finished_at?: string | null;
  active_duration_ms?: number;
  generation_duration_ms?: number | null;
  created_at?: string;
}

export const VIDEO_FILTERS = [
  { id: 'all', label: '全部视频' },
  { id: 'upscale_hd', label: '视频高清处理' },
  { id: 'clip_output', label: '智能剪辑成片' },
  { id: 'orbit_360', label: '360°商品展示' },
  { id: 'digital_human', label: '数字人' },
  { id: 'gen_video', label: 'AI视频生成' },
  { id: 'video_replica', label: '视频复刻' },
  { id: 'upload', label: '本地上传' },
] as const;

export const IMAGE_FILTERS = [
  { id: 'all', label: '全部图片' },
  { id: 'grid_storyboard', label: '宫格分镜图' },
  { id: 'gen_image', label: '智能图片' },
  { id: 'ecommerce', label: '电商子图' },
  { id: 'upload', label: '本地上传' },
] as const;

export const AUDIO_FILTERS = [
  { id: 'all', label: '全部音频' },
  { id: 'music', label: 'AI音乐创作' },
  { id: 'voice', label: '语音实验室' },
  { id: 'digital_human', label: '数字人音频' },
  { id: 'upload', label: '本地上传' },
] as const;

export function normalizeAssets(res: unknown): AssetItem[] {
  const raw = Array.isArray(res)
    ? res
    : res && typeof res === 'object' && Array.isArray((res as Record<string, unknown>).items)
      ? ((res as Record<string, unknown>).items as unknown[])
      : [];
  return raw
    .filter((x): x is Record<string, unknown> => Boolean(x && typeof x === 'object'))
    .map((r) => {
      const id = String(r.id ?? '');
      const thumb = String(r.thumbnail_url ?? r.thumbnail_path ?? '');
      const rawUrl = String(r.url ?? (id ? buildDownloadHref(id) : ''));
      const rawThumb = thumb ? (thumb.startsWith('http') || thumb.startsWith('/') ? thumb : `/${thumb}`) : '';
      const meta = r.meta && typeof r.meta === 'object' ? (r.meta as Record<string, unknown>) : undefined;
      const metaTiming = extractMetaTiming(meta);
      return {
        id,
        asset_type: String(r.asset_type ?? r.category ?? 'video'),
        source_tag: String(r.source_tag ?? r.source ?? 'upload'),
        filename: String(r.filename ?? id),
        mime_type: String(r.mime_type ?? ''),
        file_size: Number(r.file_size ?? r.size ?? 0),
        width: Number(r.width ?? 0),
        height: Number(r.height ?? 0),
        duration_sec: Number(r.duration_sec ?? r.duration ?? 0),
        url: appendTokenIfApiAsset(rawUrl),
        thumbnail_url: appendTokenIfApiAsset(rawThumb),
        started_at: (r.started_at ? String(r.started_at) : null) ?? metaTiming.started_at,
        finished_at: (r.finished_at ? String(r.finished_at) : null) ?? metaTiming.finished_at,
        generation_duration_ms: typeof r.generation_duration_ms === 'number' ? r.generation_duration_ms : metaTiming.generation_duration_ms,
        created_at: r.created_at ? String(r.created_at) : undefined,
      };
    });
}

export function normalizeStats(res: unknown): AssetStats {
  const r = (res && typeof res === 'object' ? res : {}) as Record<string, unknown>;
  const sharedVoices = Number(r.shared_voice_count ?? 0);
  const systemVoices = Number(r.system_voice_count ?? 0);
  return {
    video_count: Number(r.video_count ?? r.videos ?? 0),
    hd_video_count: Number(r.video_hd_count ?? r.hd_video_count ?? r.upscale_hd_count ?? 0),
    image_count: Number(r.image_count ?? r.images ?? 0),
    audio_count: Number(r.audio_count ?? r.audios ?? 0),
    voice_count: Number(r.voice_count ?? sharedVoices + systemVoices),
    shared_voice_count: sharedVoices,
    system_voice_count: systemVoices,
    ecommerce_project_count: Number(r.ecommerce_projects ?? r.ecommerce_project_count ?? 0),
    ecommerce_image_count: Number(r.ecommerce_images ?? r.ecommerce_image_count ?? r.ecommerce_outputs ?? 0),
    storage_used_bytes: Number(r.storage_used_bytes ?? r.used_bytes ?? 0),
    storage_quota_bytes: Number(r.storage_quota_bytes ?? r.quota_bytes ?? 107374182400),
  };
}

export function normalizeEcommerceProjects(res: unknown): EcommerceProjectItem[] {
  if (Array.isArray(res)) return res as EcommerceProjectItem[];
  if (res && typeof res === 'object' && Array.isArray((res as Record<string, unknown>).items)) {
    return (res as Record<string, unknown>).items as EcommerceProjectItem[];
  }
  return [];
}
