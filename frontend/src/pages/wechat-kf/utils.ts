import { ApiError } from '@/lib/api';

/** 兼容后端返回 { items: T[] } / { list: T[] } 或直接数组 T[] */
export function unwrapItems<T>(payload: unknown): T[] {
  if (Array.isArray(payload)) return payload as T[];
  if (payload && typeof payload === 'object') {
    const record = payload as Record<string, unknown>;
    if (Array.isArray(record.items)) return record.items as T[];
    if (Array.isArray(record.list)) return record.list as T[];
  }
  return [];
}

/** 识别后端桩态(501/503)、未登录(401)或离线，用于界面优雅降级 */
export function isGracefulFallbackError(err: unknown): boolean {
  if (err instanceof ApiError) {
    return err.status === 501 || err.status === 503 || err.status === 404 || err.status === 401;
  }
  return err instanceof TypeError;
}

export function formatShortTime(iso?: string): string {
  if (!iso) return '刚刚';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  const mm = String(d.getMonth() + 1).padStart(2, '0');
  const dd = String(d.getDate()).padStart(2, '0');
  const hh = String(d.getHours()).padStart(2, '0');
  const mi = String(d.getMinutes()).padStart(2, '0');
  return `${mm}-${dd} ${hh}:${mi}`;
}
