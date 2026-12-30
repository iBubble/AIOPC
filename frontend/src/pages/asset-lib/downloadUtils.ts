import { getAuthToken } from '@/lib/api';

export function appendTokenIfApiAsset(url: string): string {
  if (!url || !url.startsWith('/api/v1/assets/')) return url;
  if (url.includes('token=')) return url;
  const token = getAuthToken();
  if (!token) return url;
  return `${url}${url.includes('?') ? '&' : '?'}token=${encodeURIComponent(token)}`;
}

export function buildDownloadHref(assetId: string): string {
  return appendTokenIfApiAsset(`/api/v1/assets/${encodeURIComponent(assetId)}/download?inline=1`);
}

export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  const exp = Math.min(units.length - 1, Math.floor(Math.log(bytes) / Math.log(1024)));
  return `${(bytes / Math.pow(1024, exp)).toFixed(exp === 0 ? 0 : 1)} ${units[exp]}`;
}

export function formatDuration(sec: number): string {
  if (!Number.isFinite(sec) || sec <= 0) return '--:--';
  const m = Math.floor(sec / 60);
  const s = Math.floor(sec % 60);
  return `${String(m).padStart(2, '0')}:${String(s).padStart(2, '0')}`;
}

/** 带 JWT 鉴权拉取二进制 Blob 并触发浏览器本地下载 */
export async function downloadBlobWithAuth(url: string, filename: string, init?: RequestInit): Promise<void> {
  const token = getAuthToken();
  const headers = new Headers(init?.headers);
  if (token) headers.set('Authorization', `Bearer ${token}`);
  const resp = await fetch(url, { ...init, headers });
  if (!resp.ok) {
    let errMsg = `下载失败（HTTP ${resp.status}）`;
    try {
      const payload = (await resp.clone().json()) as { message?: string };
      if (payload?.message) errMsg = payload.message;
    } catch {
      // 非 JSON 错误体保留状态码提示
    }
    throw new Error(errMsg);
  }
  const blob = await resp.blob();
  const objUrl = window.URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = objUrl;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  window.URL.revokeObjectURL(objUrl);
}
