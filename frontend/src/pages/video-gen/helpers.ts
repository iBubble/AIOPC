import { getAuthToken } from '@/lib/api';
import type { TaskRecord } from '@/types/api';
import { createDefaultSegment } from './constants';
import type { DirectorSegment, IncomingDirectorPayload } from './types';

export function unwrapVideoList<T>(res: unknown): T[] {
  if (Array.isArray(res)) return res as T[];
  if (res && typeof res === 'object') {
    const obj = res as Record<string, unknown>;
    if (Array.isArray(obj.items)) return obj.items as T[];
    if (Array.isArray(obj.segments)) return obj.segments as T[];
    if (Array.isArray(obj.cells)) return obj.cells as T[];
    if (Array.isArray(obj.frames)) return obj.frames as T[];
  }
  return [];
}

/** 从任务记录提取可播放视频直链（自动忽略已过期 /media/s/ 签名直链并回退永久接口） */
export function resolveVideoUrl(task: TaskRecord): string | null {
  const raw = task as unknown as Record<string, unknown>;
  const payload = (raw.result_payload ?? {}) as Record<string, unknown>;
  const assetObj = (payload.asset ?? payload.video) as Record<string, unknown> | undefined;
  const candidates = [task.output_url, assetObj?.url, payload.output_url, payload.video_url];
  let expiredFallback: string | null = null;
  for (const c of candidates) {
    const val = typeof c === 'string' ? c.trim() : '';
    if (!val) continue;
    if (!val.includes('/media/s/')) return val;
    if (!expiredFallback) expiredFallback = val;
  }
  const assetId = String(task.output_asset_id || assetObj?.id || assetObj?.asset_id || '').trim();
  if (assetId) return `/api/v1/assets/${encodeURIComponent(assetId)}/download?inline=1`;
  return expiredFallback;
}

/** 将外部导入的分镜脚本转换为导演台分段列表（兼容 07 导演分镜嵌套 payload，保留时长供红框超限提示） */
export function normalizeImportedSegments(payload?: IncomingDirectorPayload | null): DirectorSegment[] {
  const segs = payload?.directorPayload?.segments ?? payload?.segments;
  if (!segs || segs.length === 0) {
    return [createDefaultSegment(1)];
  }
  return segs.map((seg, idx) => ({
    id: `imp_${Date.now()}_${idx}`,
    enabled: seg.enabled !== false,
    durationSec: Number(seg.durationSec ?? seg.duration_sec ?? seg.duration_s ?? seg.duration ?? 6) || 6,
    prompt: seg.prompt || seg.prompt_zh || seg.promptZh || seg.prompt_en || '',
    shotSize: seg.shot_size || '中景',
    cameraMovement: seg.camera_movement || seg.camera || '稳态跟拍',
  }));
}

export async function downloadVideoWithAuth(url: string, filename: string): Promise<void> {
  const token = getAuthToken();
  const headers = new Headers();
  if (token) headers.set('Authorization', `Bearer ${token}`);
  const resp = await fetch(url, { headers });
  if (!resp.ok) throw new Error(`下载失败（HTTP ${resp.status}）`);
  const blob = await resp.blob();
  const objectUrl = window.URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = objectUrl;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  window.setTimeout(() => window.URL.revokeObjectURL(objectUrl), 2000);
}
