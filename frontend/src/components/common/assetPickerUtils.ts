import { getAuthToken } from '@/lib/api';
import { toThumbnailUrl } from '@/lib/mediaUrl';
import type { MediaAsset } from '@/types/api';

export type AssetPickerCategory = 'video' | 'image' | 'audio' | 'all';

export interface PickableAsset extends MediaAsset {
  sourceTag?: string;
  resolvedUrl: string;
  resolvedThumbUrl: string;
  mediaKind: 'video' | 'image' | 'audio';
}

function appendAuthTokenIfApi(url: string): string {
  if (!url || !url.startsWith('/api/v1/assets/')) return url;
  if (url.includes('token=')) return url;
  const token = getAuthToken();
  if (!token) return url;
  return `${url}${url.includes('?') ? '&' : '?'}token=${encodeURIComponent(token)}`;
}

function normalizePath(raw?: string): string {
  const s = (raw ?? '').trim();
  if (!s) return '';
  return /^(https?:\/\/|data:|blob:|\/)/i.test(s) ? s : `/${s}`;
}

export function detectMediaKind(asset: Partial<MediaAsset>, fallback?: AssetPickerCategory): 'video' | 'image' | 'audio' {
  const mime = String(asset.mime_type ?? '').toLowerCase();
  const cat = String((asset as Record<string, unknown>).asset_type ?? asset.category ?? '').toLowerCase();
  const name = String(asset.filename ?? '').toLowerCase();
  if (mime.startsWith('video/') || cat.includes('video') || /\.(mp4|mov|mkv|webm|avi)$/.test(name)) return 'video';
  if (mime.startsWith('audio/') || cat.includes('audio') || /\.(mp3|wav|m4a|flac|ogg|aac)$/.test(name)) return 'audio';
  if (mime.startsWith('image/') || cat.includes('image') || /\.(png|jpe?g|webp|gif|bmp)$/.test(name)) return 'image';
  if (fallback === 'video' || fallback === 'audio' || fallback === 'image') return fallback;
  return 'video';
}

export function normalizePickableAssets(raw: unknown, fallback?: AssetPickerCategory): PickableAsset[] {
  const list = Array.isArray(raw)
    ? raw
    : raw && typeof raw === 'object' && Array.isArray((raw as Record<string, unknown>).items)
      ? ((raw as Record<string, unknown>).items as unknown[])
      : raw && typeof raw === 'object' && Array.isArray((raw as Record<string, unknown>).assets)
        ? ((raw as Record<string, unknown>).assets as unknown[])
        : [];

  return list
    .filter((x): x is Record<string, unknown> => Boolean(x && typeof x === 'object'))
    .map((r) => {
      const id = String(r.id ?? '');
      const filename = String(r.filename ?? r.name ?? id);
      const base: MediaAsset = {
        id,
        category: String(r.category ?? r.asset_type ?? fallback ?? 'video'),
        filename,
        mime_type: r.mime_type ? String(r.mime_type) : '',
        size: Number(r.size ?? r.size_bytes ?? r.file_size ?? 0) || 0,
        width: Number(r.width ?? 0) || undefined,
        height: Number(r.height ?? 0) || undefined,
        duration: Number(r.duration ?? r.duration_sec ?? 0) || undefined,
        url: r.url ? String(r.url) : undefined,
        thumbnail_url: r.thumbnail_url ? String(r.thumbnail_url) : r.thumbnail_path ? String(r.thumbnail_path) : undefined,
        created_at: r.created_at ? String(r.created_at) : undefined,
      };
      const sourceTag = r.source_tag ? String(r.source_tag) : undefined;
      const mediaKind = detectMediaKind(base, fallback);
      const rawUrl = normalizePath(base.url) || (id ? `/api/v1/assets/${encodeURIComponent(id)}/download?inline=1` : '');
      const resolvedUrl = appendAuthTokenIfApi(rawUrl);
      const rawThumb = normalizePath(base.thumbnail_url);
      const resolvedThumbUrl = rawThumb
        ? appendAuthTokenIfApi(toThumbnailUrl(rawThumb))
        : mediaKind === 'image' && resolvedUrl
          ? toThumbnailUrl(resolvedUrl)
          : '';
      return { ...base, sourceTag, url: resolvedUrl, thumbnail_url: resolvedThumbUrl || undefined, resolvedUrl, resolvedThumbUrl, mediaKind };
    })
    .filter((a) => Boolean(a.id));
}

export function formatAssetMeta(asset: PickableAsset): string {
  const parts: string[] = [];
  if (asset.width && asset.height) parts.push(`${asset.width}×${asset.height}`);
  if (asset.duration && asset.duration > 0) parts.push(`${asset.duration.toFixed(1)}s`);
  if (parts.length === 0 && asset.size > 0) {
    const mb = asset.size / (1024 * 1024);
    parts.push(mb >= 1 ? `${mb.toFixed(1)}MB` : `${Math.max(1, Math.round(asset.size / 1024))}KB`);
  }
  return parts.join(' · ');
}

export function extractPageTotal(raw: unknown, fallbackLen: number): number {
  if (raw && typeof raw === 'object' && !Array.isArray(raw)) {
    const t = Number((raw as Record<string, unknown>).total);
    if (Number.isFinite(t) && t >= 0) return t;
  }
  return fallbackLen;
}
