/** 生成时间信息通用模型（严格区分开始时间、完成时间与扣除等待后的净耗时） */
export interface GenerationTimingInfo {
  status?: string | null;
  started_at?: string | null;
  finished_at?: string | null;
  active_started_at?: string | null;
  active_duration_ms?: number | null;
  generation_duration_ms?: number | null;
}

export function parseIsoTimeMs(iso?: string | null): number | null {
  if (!iso || typeof iso !== 'string') return null;
  const trimmed = iso.trim();
  if (!trimmed) return null;
  const ms = Date.parse(trimmed);
  return Number.isFinite(ms) ? ms : null;
}

function pad2(n: number): string {
  return String(n).padStart(2, '0');
}

/** 格式化展示时间戳：当年显示 MM-DD HH:mm:ss，跨年带 YYYY-MM-DD HH:mm:ss */
export function formatGenTimestamp(iso?: string | null): string {
  const ms = parseIsoTimeMs(iso);
  if (ms == null) return '—';
  const d = new Date(ms);
  const nowYear = new Date().getFullYear();
  const base = `${pad2(d.getMonth() + 1)}-${pad2(d.getDate())} ${pad2(d.getHours())}:${pad2(d.getMinutes())}:${pad2(d.getSeconds())}`;
  return d.getFullYear() !== nowYear ? `${d.getFullYear()}-${base}` : base;
}

/** 格式化完整时间戳 YYYY-MM-DD HH:mm:ss（用于 hover 悬浮提示） */
export function formatGenFullTimestamp(iso?: string | null): string {
  const ms = parseIsoTimeMs(iso);
  if (ms == null) return '—';
  const d = new Date(ms);
  return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())} ${pad2(d.getHours())}:${pad2(d.getMinutes())}:${pad2(d.getSeconds())}`;
}

/** 格式化净生成耗时：取消 3600s 上限限制 */
export function formatGenDuration(ms?: number | null): string {
  if (ms == null || !Number.isFinite(ms) || ms < 0) return '—';
  if (ms < 1000) return `${Math.round(ms)}ms`;
  const totalSec = ms / 1000;
  if (totalSec < 10) return `${totalSec.toFixed(1)}s`;
  const wholeSec = Math.round(totalSec);
  if (wholeSec < 60) return `${wholeSec}s`;
  const mins = Math.floor(wholeSec / 60);
  const secs = wholeSec % 60;
  if (mins < 60) return `${mins}m ${secs}s`;
  const hours = Math.floor(mins / 60);
  const remMins = mins % 60;
  return `${hours}h ${remMins}m ${secs}s`;
}

/** 计算净耗时（毫秒）：严格扣除本地排队、上游推理排队、并发信号量与人工验收等待 */
export function computeNetDurationMs(info: GenerationTimingInfo, nowMs: number = Date.now()): number | null {
  const st = (info.status || '').toLowerCase();
  if (st === 'running' || st === 'segmented') {
    const base = typeof info.active_duration_ms === 'number' && info.active_duration_ms > 0 ? info.active_duration_ms : 0;
    const activeStartMs = parseIsoTimeMs(info.active_started_at) ?? parseIsoTimeMs(info.started_at);
    if (activeStartMs != null) {
      return base + Math.max(0, nowMs - activeStartMs);
    }
    if (typeof info.generation_duration_ms === 'number' && info.generation_duration_ms >= 0) {
      return info.generation_duration_ms;
    }
    return base > 0 ? base : null;
  }
  if (st === 'queued') {
    // 排队中不累计等待耗时，仅保留断点续跑或上游重排队前已发生的净执行毫秒数
    if (typeof info.active_duration_ms === 'number' && info.active_duration_ms > 0) {
      return info.active_duration_ms;
    }
    if (typeof info.generation_duration_ms === 'number' && info.generation_duration_ms > 0) {
      return info.generation_duration_ms;
    }
    return null;
  }
  if (typeof info.generation_duration_ms === 'number' && Number.isFinite(info.generation_duration_ms) && info.generation_duration_ms >= 0) {
    // 注意对于已终态且服务端未写入 generation_duration_ms 的历史记录才会走下方回退
    if (info.generation_duration_ms > 0 || info.started_at || info.finished_at) {
      return info.generation_duration_ms;
    }
  }
  if (typeof info.active_duration_ms === 'number' && Number.isFinite(info.active_duration_ms) && info.active_duration_ms > 0) {
    return info.active_duration_ms;
  }
  const sMs = parseIsoTimeMs(info.started_at);
  const fMs = parseIsoTimeMs(info.finished_at);
  if (sMs != null && fMs != null && fMs >= sMs) {
    return fMs - sMs;
  }
  return null;
}

/** 从资产或扩展对象的 meta 字段中兜底提取生成时间 */
export function extractMetaTiming(meta?: Record<string, unknown> | null): GenerationTimingInfo {
  if (!meta || typeof meta !== 'object') return {};
  const str = (k: string): string | null => {
    const v = meta[k];
    return typeof v === 'string' && v.trim() ? v.trim() : null;
  };
  const num = (k: string): number | null => {
    const v = meta[k];
    if (typeof v === 'number' && Number.isFinite(v) && v >= 0) return v;
    if (typeof v === 'string' && v.trim()) {
      const parsed = Number(v.trim());
      if (Number.isFinite(parsed) && parsed >= 0) return parsed;
    }
    return null;
  };
  return {
    started_at: str('generation_started_at') ?? str('started_at'),
    finished_at: str('generation_finished_at') ?? str('finished_at'),
    generation_duration_ms: num('generation_duration_ms'),
  };
}

/** SSE 任务事件增量合并后的精确计时字段类型 */
export interface MergedTaskTiming {
  started_at?: string | null;
  finished_at?: string | null;
  active_started_at?: string | null;
  active_duration_ms?: number;
  generation_duration_ms?: number;
}

/** 从 SSE 任务进度事件增量合并计时字段，防止缺失字段覆写既有时间 */
export function mergeTaskTimingFromEvent<T extends Partial<GenerationTimingInfo>>(
  prev: T,
  ev: Partial<GenerationTimingInfo> & { status?: string },
): MergedTaskTiming {
  const nextStatus = (ev.status ?? prev.status ?? '').toLowerCase();
  const isRunning = nextStatus === 'running' || nextStatus === 'segmented';
  return {
    started_at: ev.started_at !== undefined ? ev.started_at : prev.started_at,
    finished_at: ev.finished_at !== undefined ? ev.finished_at : prev.finished_at,
    active_started_at:
      ev.active_started_at !== undefined
        ? ev.active_started_at
        : isRunning
          ? prev.active_started_at
          : null,
    active_duration_ms:
      typeof ev.active_duration_ms === 'number'
        ? ev.active_duration_ms
        : typeof prev.active_duration_ms === 'number'
          ? prev.active_duration_ms
          : undefined,
    generation_duration_ms:
      typeof ev.generation_duration_ms === 'number'
        ? ev.generation_duration_ms
        : typeof prev.generation_duration_ms === 'number'
          ? prev.generation_duration_ms
          : undefined,
  };
}
