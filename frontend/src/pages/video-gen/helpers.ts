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

/** 从任务记录提取可播放视频直链 */
export function resolveVideoUrl(task: TaskRecord): string | null {
  if (task.output_url) return task.output_url;
  const raw = task as unknown as Record<string, unknown>;
  const payload = (raw.result_payload ?? {}) as Record<string, unknown>;
  const assetObj = (payload.asset ?? payload.video) as Record<string, unknown> | undefined;
  if (assetObj && typeof assetObj.url === 'string' && assetObj.url) return assetObj.url;
  if (typeof payload.output_url === 'string' && payload.output_url) return payload.output_url;
  if (typeof payload.video_url === 'string' && payload.video_url) return payload.video_url;
  if (task.output_asset_id) return `/api/v1/assets/${encodeURIComponent(task.output_asset_id)}/download?inline=1`;
  return null;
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
