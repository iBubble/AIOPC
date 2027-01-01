import { getAuthToken } from '@/lib/api';
import type { TaskCheckpointItem, TaskRecord } from '@/types/api';

function withAssetToken(url: string): string {
  const raw = url.trim();
  if (!raw || !raw.startsWith('/api/v1/assets/') || raw.includes('token=')) return raw;
  const token = getAuthToken();
  if (!token) return raw;
  return `${raw}${raw.includes('?') ? '&' : '?'}token=${encodeURIComponent(token)}`;
}

export interface ResolvedTaskCheckpoint {
  completedCount: number;
  totalCount: number;
  unit: string;
  canResume: boolean;
  canRestart: boolean;
  interrupted: boolean;
  interruptedReason: string;
  recoverableFault: boolean;
  autoResumePending: boolean;
  autoResumeAttempts: number;
  items: TaskCheckpointItem[];
}

function inferUnit(mod?: string, sub?: string): string {
  if (mod === 'image' && sub === 'grid_storyboard') return '格';
  if (mod === 'image' || mod === 'ecommerce' || mod === 'orbit_360') return '张';
  if (mod === 'analysis' && sub === 'extract') return '维';
  return '段';
}

function inferMediaType(mod?: string): 'image' | 'video' | 'audio' {
  if (mod === 'image' || mod === 'ecommerce' || mod === 'orbit_360') return 'image';
  if (mod === 'music') return 'audio';
  return 'video';
}

export function resolveCheckpointAssetUrl(item: TaskCheckpointItem): string {
  const raw = typeof item.url === 'string' ? item.url.trim() : '';
  if (raw && !raw.includes('/media/s/')) return withAssetToken(raw);
  const aid = typeof item.asset_id === 'string' ? item.asset_id.trim() : '';
  if (aid) return withAssetToken(`/api/v1/assets/${encodeURIComponent(aid)}/download?inline=1`);
  return raw ? withAssetToken(raw) : '';
}

function extractFallbackItems(task: TaskRecord, unit: string): TaskCheckpointItem[] {
  const payload = (task.result_payload ?? {}) as Record<string, unknown>;
  const items: TaskCheckpointItem[] = [];
  const seen = new Set<string>();
  const pushItem = (item: TaskCheckpointItem) => {
    const key = item.asset_id || item.url || `${item.index}:${item.label ?? ''}`;
    if (!key || seen.has(key)) return;
    if (!item.asset_id && !item.url) return;
    seen.add(key);
    items.push(item);
  };

  for (const key of ['completed_segments', 'shots', 'assets', 'dimensions']) {
    const list = payload[key];
    if (!Array.isArray(list)) continue;
    list.forEach((raw, idx) => {
      if (!raw || typeof raw !== 'object') return;
      const r = raw as Record<string, unknown>;
      const aid = String(r.asset_id ?? r.output_asset_id ?? r.id ?? '').trim();
      const url = String(r.url ?? '').trim();
      if (!aid && !url) return;
      const no = Number(r.index ?? r.seg_index ?? idx + 1) || idx + 1;
      const label = String(r.label ?? r.title ?? `第 ${no} ${unit}`).trim();
      const mediaType = String(r.media_type ?? (key === 'shots' || key === 'assets' ? 'image' : inferMediaType(task.module)));
      pushItem({
        index: no,
        label,
        asset_id: aid || undefined,
        url: url || undefined,
        status: String(r.status ?? 'completed'),
        media_type: mediaType,
        duration_sec: typeof r.duration_sec === 'number' ? r.duration_sec : undefined,
      });
    });
    if (items.length > 0) return items;
  }

  const kfId = typeof payload.keyframe_asset_id === 'string' ? payload.keyframe_asset_id.trim() : '';
  if (kfId) {
    pushItem({ index: 1, label: '首帧关键帧', asset_id: kfId, status: 'completed', media_type: 'image' });
  }
  if (items.length === 0 && task.output_asset_id) {
    pushItem({
      index: 1,
      label: '当前阶段产出',
      asset_id: task.output_asset_id,
      url: task.output_url,
      status: 'completed',
      media_type: inferMediaType(task.module),
    });
  }
  return items;
}

export function resolveTaskCheckpoint(task: TaskRecord): ResolvedTaskCheckpoint {
  const unit = task.checkpoint?.unit || inferUnit(task.module, task.sub_mode);
  const payload = (task.result_payload ?? {}) as Record<string, unknown>;
  const ck = task.checkpoint;
  const rawItems = ck?.items && ck.items.length > 0 ? ck.items : extractFallbackItems(task, unit);
  const segList = Array.isArray(payload.completed_segments) ? payload.completed_segments : [];
  const durByAsset = new Map<string, number>();
  const durByIdx = new Map<number, number>();
  for (let i = 0; i < segList.length; i++) {
    const raw = segList[i];
    if (!raw || typeof raw !== 'object') continue;
    const r = raw as Record<string, unknown>;
    if (typeof r.duration_sec !== 'number' || r.duration_sec <= 0) continue;
    const aid = String(r.asset_id ?? r.output_asset_id ?? '').trim();
    if (aid) durByAsset.set(aid, r.duration_sec);
    const no = Number(r.seg_index ?? r.index ?? i + 1);
    if (no > 0) durByIdx.set(no, r.duration_sec);
  }
  const items = rawItems.map((it) => {
    if (typeof it.duration_sec === 'number' && it.duration_sec > 0) return it;
    const matched = (it.asset_id && durByAsset.get(it.asset_id)) || durByIdx.get(it.index);
    return matched ? { ...it, duration_sec: matched } : it;
  });
  const latestSegByIdx = new Map<number, { asset_id?: string; url?: string; duration_sec?: number }>();
  for (let i = 0; i < segList.length; i++) {
    const raw = segList[i];
    if (!raw || typeof raw !== 'object') continue;
    const r = raw as Record<string, unknown>;
    const no = Number(r.seg_index ?? r.index ?? i + 1);
    if (no <= 0) continue;
    const aid = String(r.asset_id ?? r.output_asset_id ?? '').trim();
    const url = typeof r.url === 'string' ? r.url.trim() : '';
    const dur = typeof r.duration_sec === 'number' && r.duration_sec > 0 ? r.duration_sec : undefined;
    if (aid || url) latestSegByIdx.set(no, { asset_id: aid || undefined, url: url || undefined, duration_sec: dur });
  }
  const syncedItems = items.map((it) => {
    const latest = latestSegByIdx.get(it.index);
    if (!latest) return it;
    const nextAssetId = latest.asset_id || it.asset_id;
    const nextUrl = latest.url || (latest.asset_id && latest.asset_id !== it.asset_id ? `/api/v1/assets/${encodeURIComponent(latest.asset_id)}/download?inline=1` : it.url);
    return { ...it, asset_id: nextAssetId, url: nextUrl, duration_sec: latest.duration_sec ?? it.duration_sec };
  });
  const completedCount = Math.max(ck?.completed_count ?? 0, syncedItems.length);
  const totalCount = Math.max(ck?.total_count ?? 0, task.seg_total ?? 0, completedCount);
  const interrupted = Boolean(ck?.interrupted || payload.interrupted);
  const recoverableFault = Boolean(ck?.recoverable_fault || payload.recoverable_fault);
  const autoResumePending = Boolean(ck?.auto_resume_pending ?? payload.auto_resume_pending);
  const autoResumeAttempts = Number(ck?.auto_resume_attempts ?? payload.auto_resume_attempts ?? 0) || 0;
  const isTerminal = task.status === 'failed' || task.status === 'cancelled';
  const hasPartial =
    completedCount > 0 ||
    (task.seg_idx ?? 0) > 0 ||
    (task.progress ?? 0) > 0 ||
    Boolean(task.output_asset_id) ||
    interrupted;

  return {
    completedCount,
    totalCount,
    unit,
    canResume: typeof ck?.can_resume === 'boolean' ? ck.can_resume : isTerminal && hasPartial,
    canRestart: typeof ck?.can_restart === 'boolean' ? ck.can_restart : isTerminal,
    interrupted,
    interruptedReason: String(ck?.interrupted_reason ?? payload.interrupted_reason ?? ''),
    recoverableFault,
    autoResumePending,
    autoResumeAttempts,
    items: syncedItems,
  };
}

export interface SegmentRegenState {
  status: 'running' | 'completed' | 'failed';
  asset_id?: string;
  url?: string;
  duration_sec?: number;
  error?: string;
  updated_at?: number;
}

export function resolveSegmentRegenStates(task: TaskRecord): Record<number, SegmentRegenState> {
  const payload = (task.result_payload ?? {}) as Record<string, unknown>;
  const rawStates = payload.segment_regen_state;
  const out: Record<number, SegmentRegenState> = {};
  if (!rawStates || typeof rawStates !== 'object') return out;
  for (const [k, v] of Object.entries(rawStates as Record<string, unknown>)) {
    const idx = Number(k);
    if (!Number.isInteger(idx) || idx <= 0 || !v || typeof v !== 'object') continue;
    const rec = v as Record<string, unknown>;
    const st = String(rec.status ?? '').toLowerCase();
    if (st !== 'running' && st !== 'completed' && st !== 'failed') continue;
    out[idx] = {
      status: st,
      asset_id: typeof rec.asset_id === 'string' ? rec.asset_id : undefined,
      url: typeof rec.url === 'string' ? rec.url : undefined,
      duration_sec: typeof rec.duration_sec === 'number' ? rec.duration_sec : undefined,
      error: typeof rec.error === 'string' ? rec.error : undefined,
      updated_at: typeof rec.updated_at === 'number' ? rec.updated_at : undefined,
    };
  }
  return out;
}

export function taskNeedsRestitch(task: TaskRecord): boolean {
  const payload = (task.result_payload ?? {}) as Record<string, unknown>;
  return Boolean(payload.needs_restitch);
}
