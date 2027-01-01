import type { UploadedMediaSlotItem } from '@/components/common/AtMentionComposer';
import { getAuthToken } from '@/lib/api';
import type { TaskRecord } from '@/types/api';
import { createDefaultSegment } from './constants';
import type { CompletedSegmentMedia, DirectorSegment, IncomingDirectorPayload, IncomingSegmentLike, UploadedMediaSlot } from './types';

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

/** 为站内 /api/v1/assets/ 资源附带登录 token（避免 img/video 标签鉴权受阻） */
export function appendAssetAuthToken(url: string): string {
  const raw = (url ?? '').trim();
  if (!raw) return '';
  if (!raw.startsWith('/api/v1/assets/') || raw.includes('token=')) return raw;
  const token = getAuthToken();
  if (!token) return raw;
  return `${raw}${raw.includes('?') ? '&' : '?'}token=${encodeURIComponent(token)}`;
}

/** 统一转换 UploadedMediaSlot -> 新版 AtMentionComposer uploadedMedia 列表 */
export function toUploadedMediaItems(slots: UploadedMediaSlot[], shared = false): UploadedMediaSlotItem[] {
  const counters: Record<'image' | 'video' | 'audio', number> = { image: 0, video: 0, audio: 0 };
  return slots.map((slot) => {
    const kind = slot.kind || 'image';
    const index = counters[kind];
    counters[kind] += 1;
    const prefix = kind === 'video' ? '视频' : kind === 'audio' ? '音频' : '图';
    const baseName = slot.name || `${prefix}${index + 1}`;
    const url = appendAssetAuthToken(
      slot.url || (slot.assetId ? `/api/v1/assets/${encodeURIComponent(slot.assetId)}/download?inline=1` : ''),
    );
    return {
      kind,
      index,
      id: slot.id,
      assetId: slot.assetId || slot.id,
      label: shared ? `公共${prefix}${index + 1}·${baseName}` : `${prefix}${index + 1}·${baseName}`,
      thumbnailUrl: url,
      url,
      shared,
    };
  });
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
    if (!val.includes('/media/s/')) return appendAssetAuthToken(val);
    if (!expiredFallback) expiredFallback = val;
  }
  const assetId = String(task.output_asset_id || assetObj?.id || assetObj?.asset_id || '').trim();
  if (assetId) return appendAssetAuthToken(`/api/v1/assets/${encodeURIComponent(assetId)}/download?inline=1`);
  return expiredFallback;
}

/** 提取 fast_t2v SSE 推送的首帧预览图直链 */
export function resolveFirstFramePreview(task: TaskRecord): { url: string; assetId?: string } | null {
  const payload = (task.result_payload ?? {}) as Record<string, unknown>;
  const rawAssetId = String(payload.first_frame_asset_id || payload.keyframe_asset_id || payload.preview_asset_id || '').trim();
  const candidates = [payload.keyframe_preview_url, payload.first_frame_url, payload.first_frame_preview_url, payload.preview_url, payload.keyframe_url];
  for (const c of candidates) {
    const val = typeof c === 'string' ? c.trim() : '';
    if (val && !val.includes('/media/s/')) return { url: appendAssetAuthToken(val), assetId: rawAssetId || undefined };
  }
  if (rawAssetId) {
    return { url: appendAssetAuthToken(`/api/v1/assets/${encodeURIComponent(rawAssetId)}/download?inline=1`), assetId: rawAssetId };
  }
  return null;
}

/** 提取导演台已完成分段的可播放 MP4 直链列表，支持未拼接前即刻点播 */
export function resolveCompletedSegments(task: TaskRecord): CompletedSegmentMedia[] {
  const payload = (task.result_payload ?? {}) as Record<string, unknown>;
  const list = Array.isArray(payload.completed_segments) ? payload.completed_segments : [];
  const out: CompletedSegmentMedia[] = [];
  for (const item of list) {
    if (!item || typeof item !== 'object') continue;
    const rec = item as Record<string, unknown>;
    const idx = Number(rec.seg_index ?? rec.index ?? out.length + 1);
    const assetId = String(rec.asset_id ?? rec.output_asset_id ?? '').trim();
    const rawUrl = String(rec.url ?? rec.video_url ?? rec.download_url ?? '').trim();
    const url = rawUrl && !rawUrl.includes('/media/s/')
      ? appendAssetAuthToken(rawUrl)
      : assetId
        ? appendAssetAuthToken(`/api/v1/assets/${encodeURIComponent(assetId)}/download?inline=1`)
        : rawUrl;
    if (!url) continue;
    out.push({ index: idx, assetId, url, durationSec: typeof rec.duration_sec === 'number' ? rec.duration_sec : undefined });
  }
  return out.sort((a, b) => a.index - b.index);
}

function extractImportedSegmentRefs(seg: IncomingSegmentLike, segIdx: number): UploadedMediaSlot[] {
  const out: UploadedMediaSlot[] = [];
  const seen = new Set<string>();
  const pushSlot = (assetId: string, rawUrl: string, name: string, slotId?: string) => {
    let aid = assetId.trim();
    if (!aid && rawUrl) {
      const m = rawUrl.match(/\/api\/v1\/assets\/([^/?#]+)\/download/i);
      if (m) aid = decodeURIComponent(m[1]);
    }
    const cleanUrl = rawUrl.trim() ? appendAssetAuthToken(rawUrl.trim()) : aid ? appendAssetAuthToken(`/api/v1/assets/${encodeURIComponent(aid)}/download?inline=1`) : '';
    const key = aid || cleanUrl;
    if (!key || seen.has(key)) return;
    seen.add(key);
    out.push({ id: slotId || `imp_ref_${segIdx}_${out.length}`, assetId: aid, name, url: cleanUrl, kind: 'image', uploading: false });
  };
  if (Array.isArray(seg.referenceAssets)) {
    for (const r of seg.referenceAssets) {
      if (r) pushSlot(r.assetId || '', r.url || '', r.name || '参考图', r.id);
    }
  }
  if (seg.first_frame_asset_id || seg.first_frame_url) {
    pushSlot(seg.first_frame_asset_id || '', seg.first_frame_url || '', `分段${segIdx + 1}首帧`);
  }
  /** 扩展导入来源中的分段参考资产对象数组 */
  if (Array.isArray(seg.reference_assets)) {
    for (const r of seg.reference_assets) {
      if (r) pushSlot(r.asset_id || r.id || '', r.url || '', r.name || '参考图');
    }
  }
  if (Array.isArray(seg.reference_asset_ids)) {
    for (const aid of seg.reference_asset_ids) {
      if (typeof aid === 'string' && aid.trim()) pushSlot(aid, '', `参考图·${aid.slice(0, 8)}`);
    }
  }
  if (typeof seg.asset_id === 'string' && seg.asset_id.trim()) {
    pushSlot(seg.asset_id, '', `分段参考·${seg.asset_id.slice(0, 8)}`);
  }
  return out.slice(0, 4);
}

/** 将外部导入的分镜脚本转换为导演台分段列表（兼容 07 导演分镜嵌套 payload，保留首帧参考图与时长） */
export function normalizeImportedSegments(payload?: IncomingDirectorPayload | null): DirectorSegment[] {
  const segs = payload?.directorPayload?.segments ?? payload?.segments;
  if (!segs || segs.length === 0) return [createDefaultSegment(1)];
  return segs.map((seg, idx) => {
    const refs = extractImportedSegmentRefs(seg, idx);
    return {
      id: `imp_${Date.now()}_${idx}`,
      enabled: seg.enabled !== false,
      durationSec: Number(seg.durationSec ?? seg.duration_sec ?? seg.duration_s ?? seg.duration ?? 6) || 6,
      prompt: seg.prompt || seg.prompt_zh || seg.promptZh || seg.prompt_en || '',
      negativePrompt: seg.negative_prompt || '',
      shotSize: seg.shot_size || '中景',
      cameraMovement: seg.camera_movement || seg.camera || '稳态跟拍',
      chainLastFrame: typeof seg.chain_last_frame === 'boolean' ? seg.chain_last_frame : refs.length === 0 && idx > 0,
      referenceAssets: refs,
    };
  });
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
