import { getAuthToken } from '@/lib/api';
import type { MediaAsset, TaskRecord } from '@/types/api';

export type HdResolution = '720p' | '1080p' | '4k';
export type HdEnhanceMode = 'lanczos_denoise' | 'keyframe_2k_sr';

export interface UpscaleSubmitPayload {
  asset_id: string;
  source_asset_id?: string;
  target_resolution: HdResolution;
  enhance_mode: HdEnhanceMode;
  keyframe_enhance: boolean;
  keep_fps: boolean;
  confirm_upscale: boolean;
  title?: string;
}

export interface VideoHdTask extends TaskRecord {
  watermark_confirmed?: boolean;
  result_payload?: Record<string, unknown>;
}

export const RESOLUTION_OPTIONS: {
  id: HdResolution;
  label: string;
  spec: string;
  hint: string;
}[] = [
  { id: '720p', label: '720P', spec: '1280 × 720', hint: '快速轻量清晰化' },
  { id: '1080p', label: '1080P', spec: '1920 × 1080', hint: '主流平台推荐交付' },
  { id: '4k', label: '4K UHD', spec: '3840 × 2160', hint: '商业级高精超分' },
];

export const ENHANCE_MODES: {
  id: HdEnhanceMode;
  label: string;
  desc: string;
}[] = [
  {
    id: 'lanczos_denoise',
    label: 'Lanczos + 降噪锐化',
    desc: '经典高保真重采样结合时序降噪与细节锐化，速度均衡、色彩零偏移',
  },
  {
    id: 'keyframe_2k_sr',
    label: '2K 超分放大与关键帧对比增强',
    desc: '2K 超分放大与关键帧画质对比增强（支持原片/超分前后卷帘复核）',
  },
];

/** 归一化后端任务列表（兼容分页对象或纯数组） */
export function extractTaskList(res: unknown): VideoHdTask[] {
  if (Array.isArray(res)) return res as VideoHdTask[];
  if (res && typeof res === 'object') {
    const obj = res as Record<string, unknown>;
    if (Array.isArray(obj.items)) return obj.items as VideoHdTask[];
    if (Array.isArray(obj.tasks)) return obj.tasks as VideoHdTask[];
  }
  return [];
}

/** 归一化资产列表（兼容分页对象或纯数组） */
export function extractAssetList(res: unknown): MediaAsset[] {
  if (Array.isArray(res)) return res as MediaAsset[];
  if (res && typeof res === 'object') {
    const obj = res as Record<string, unknown>;
    if (Array.isArray(obj.items)) return obj.items as MediaAsset[];
  }
  return [];
}

/** 生成带鉴权参数的下载或内联播放链接 */
export function buildAssetDownloadUrl(assetId?: string, inline = false): string {
  if (!assetId) return '';
  const token = getAuthToken();
  const params = new URLSearchParams();
  if (inline) params.set('inline', '1');
  if (token) params.set('token', token);
  const qs = params.toString();
  return `/api/v1/assets/${encodeURIComponent(assetId)}/download${qs ? `?${qs}` : ''}`;
}

function firstUsableMediaUrl(candidates: unknown[], fallbackUrl: string): string {
  let expiredFallback = '';
  for (const c of candidates) {
    const val = typeof c === 'string' ? c.trim() : '';
    if (!val) continue;
    if (!val.includes('/media/s/')) return val;
    if (!expiredFallback) expiredFallback = val;
  }
  return fallbackUrl || expiredFallback;
}

/** 从任务记录中安全提取原片地址、预览地址、目标档位与确认状态 */
export function resolveHdTaskMeta(task: VideoHdTask) {
  const params = (task.params_snapshot ?? {}) as Record<string, unknown>;
  const result = (task.result_payload ?? {}) as Record<string, unknown>;
  const previewAsset = (result.preview_asset && typeof result.preview_asset === 'object' ? result.preview_asset : {}) as Record<string, unknown>;
  const sourceAssetId = String(
    params.asset_id ?? params.source_asset_id ?? params.video_asset_id ?? result.source_asset_id ?? result.asset_id ?? '',
  );
  const outputAssetId = String(task.output_asset_id ?? previewAsset.id ?? result.output_asset_id ?? '');
  const sourceUrl = String(
    result.source_url ?? params.source_url ?? (sourceAssetId ? buildAssetDownloadUrl(sourceAssetId, true) : ''),
  );
  const enhancedUrl = firstUsableMediaUrl(
    [result.download_url, task.output_url, result.preview_url, result.output_url],
    outputAssetId ? buildAssetDownloadUrl(outputAssetId, true) : '',
  );
  const confirmed = Boolean(
    task.watermark_confirmed ?? result.download_unlocked ?? result.watermark_free ?? task.status === 'completed',
  );
  const kfCompare = (result.keyframe_2k_compare && typeof result.keyframe_2k_compare === 'object'
    ? result.keyframe_2k_compare
    : {}) as Record<string, unknown>;
  const kfAssetId = String(result.keyframe_2k_asset_id ?? kfCompare.id ?? kfCompare.asset_id ?? '');
  const keyframe2kUrl = firstUsableMediaUrl(
    [result.keyframe_2k_url, kfCompare.url],
    kfAssetId ? buildAssetDownloadUrl(kfAssetId, true) : '',
  );
  const rawRes = String(params.target_resolution ?? result.target_resolution ?? task.sub_mode ?? '1080p');
  return {
    taskId: task.id || task.task_id || '',
    sourceAssetId,
    outputAssetId,
    sourceUrl,
    enhancedUrl,
    keyframe2kUrl,
    resolution: rawRes.toUpperCase(),
    enhanceMode: params.keyframe_enhance ? 'keyframe_2k_sr' : String(params.enhance_mode ?? result.enhance_mode ?? 'lanczos_denoise'),
    keepFps: params.keep_fps !== false,
    confirmed,
  };
}

export function formatTimecode(sec: number): string {
  if (!Number.isFinite(sec) || sec < 0) return '00:00.0';
  const m = Math.floor(sec / 60);
  const s = Math.floor(sec % 60);
  const tenths = Math.floor((sec % 1) * 10);
  return `${String(m).padStart(2, '0')}:${String(s).padStart(2, '0')}.${tenths}`;
}
