import { getAuthToken } from '@/lib/api';

/** 格式化文件体积为可读单位 */
export function formatBytes(bytes?: number): string {
  if (!bytes || !Number.isFinite(bytes) || bytes <= 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  const exp = Math.min(units.length - 1, Math.floor(Math.log(bytes) / Math.log(1024)));
  return `${(bytes / Math.pow(1024, exp)).toFixed(exp === 0 ? 0 : 1)} ${units[exp]}`;
}

/** 格式化时长为 mm:ss */
export function formatDuration(sec?: number): string {
  if (!sec || !Number.isFinite(sec) || sec <= 0) return '--';
  const m = Math.floor(sec / 60);
  const s = Math.floor(sec % 60);
  return `${String(m).padStart(2, '0')}:${String(s).padStart(2, '0')}`;
}

/** 格式化 ISO 时间戳为本地短格式 */
export function formatDateTime(iso?: string): string {
  if (!iso) return '--';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString('zh-CN', { hour12: false });
}

/** 归一化媒体/图片路径并按需附加 JWT 鉴权参数 */
export function normalizeMediaSrc(raw?: string | null): string {
  const s = (raw ?? '').trim();
  if (!s) return '';
  const url = /^(https?:\/\/|data:|blob:|\/)/i.test(s) ? s : `/${s}`;
  if ((!url.startsWith('/api/v1/assets/') && !url.startsWith('/api/v1/voices/')) || url.includes('token=')) {
    return url;
  }
  const token = getAuthToken();
  if (!token) return url;
  return `${url}${url.includes('?') ? '&' : '?'}token=${encodeURIComponent(token)}`;
}

/** 解析逗号分隔标签文本为去重数组 */
export function parseTagsInput(raw: string): string[] {
  return Array.from(
    new Set(
      raw
        .split(/[,，\s]+/)
        .map((s) => s.trim())
        .filter(Boolean),
    ),
  );
}

/** 从未知错误对象提取中文提示 */
export function extractErrorMessage(err: unknown, fallback = '操作失败，请稍后重试'): string {
  if (err instanceof Error && err.message) return err.message;
  return fallback;
}
