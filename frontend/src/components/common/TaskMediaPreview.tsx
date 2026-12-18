import React, { useState } from 'react';
import { Download, ExternalLink, Loader2 } from 'lucide-react';
import { getAuthToken } from '@/lib/api';
import type { TaskRecord } from '@/types/api';

type MediaKind = 'video' | 'audio' | 'image';

interface ResolvedTaskMedia {
  previewUrl: string;
  downloadUrl: string;
  kind: MediaKind;
  filename: string;
}

const VIDEO_MODULES = new Set([
  'replica',
  'video_replica',
  'analysis',
  'video_analysis',
  'video',
  'director',
  'digital_human',
  'orbit_360',
  'product_360',
  'clip',
  'smart_clip',
  'upscale',
  'video_hd',
  'character_lib',
  'motion',
]);
const AUDIO_MODULES = new Set(['music', 'voice', 'audio', 'voice_lab']);
const IMAGE_MODULES = new Set(['image', 'ecommerce', 'image_gen']);

function normalizeMediaUrl(raw: string): string {
  const s = raw.trim();
  if (!s) return '';
  if (/^(https?:\/\/|data:|blob:|\/)/i.test(s)) return s;
  return `/${s}`;
}

function toPreviewUrl(url: string): string {
  if (!url) return '';
  if (!/\/api\/v1\/assets\/[^/]+\/download/i.test(url)) return url;
  if (/[?&]inline=1(?:&|$)/i.test(url)) return url;
  return `${url}${url.includes('?') ? '&' : '?'}inline=1`;
}

function toDownloadUrl(url: string): string {
  if (!url) return '';
  if (!/\/api\/v1\/assets\/[^/]+\/download/i.test(url)) return url;
  return url
    .replace(/([?&])inline=1(&?)/i, (_, p1: string, p2: string) => (p1 === '?' && p2 ? '?' : ''))
    .replace(/[?&]$/, '');
}

function inferKind(task: TaskRecord, url: string, sourceKey: string, mimeType: string): MediaKind {
  const mime = mimeType.toLowerCase();
  if (mime.startsWith('video/')) return 'video';
  if (mime.startsWith('audio/')) return 'audio';
  if (mime.startsWith('image/')) return 'image';

  const cleanPath = url.split(/[?#]/)[0].toLowerCase();
  if (/\.(mp4|webm|mov|m4v|mkv)$/.test(cleanPath)) return 'video';
  if (/\.(mp3|wav|flac|ogg|m4a|aac)$/.test(cleanPath)) return 'audio';
  if (/\.(png|jpe?g|webp|gif|bmp)$/.test(cleanPath)) return 'image';

  if (sourceKey === 'video_url') return 'video';
  if (sourceKey === 'audio_url') return 'audio';
  if (sourceKey === 'image_url') return 'image';

  const mod = String(task.module || '').toLowerCase();
  if (AUDIO_MODULES.has(mod)) return 'audio';
  if (IMAGE_MODULES.has(mod)) return 'image';
  if (VIDEO_MODULES.has(mod)) return 'video';
  return 'video';
}

export function resolveTaskMedia(task: TaskRecord): ResolvedTaskMedia | null {
  const payload = (task.result_payload ?? {}) as Record<string, unknown>;
  const assetId =
    (task.output_asset_id || '').trim() ||
    (typeof payload.output_asset_id === 'string' ? payload.output_asset_id.trim() : '') ||
    (typeof payload.asset_id === 'string' ? payload.asset_id.trim() : '');
  const permUrl = assetId ? `/api/v1/assets/${encodeURIComponent(assetId)}/download?inline=1` : '';
  const candidates: Array<[string, unknown]> = [
    ['video_url', payload.video_url],
    ['output_url', payload.output_url],
    ['media_url', payload.media_url],
    ['audio_url', payload.audio_url],
    ['image_url', payload.image_url],
    ['url', payload.url],
    ['task_output_url', task.output_url],
  ];

  let rawUrl = '';
  let sourceKey = '';
  for (const [k, v] of candidates) {
    if (typeof v === 'string' && v.trim()) {
      rawUrl = v.trim();
      sourceKey = k;
      break;
    }
  }
  const taskOut = task.output_url ? task.output_url.trim() : '';
  if (taskOut && !taskOut.includes('/media/s/')) {
    rawUrl = taskOut;
    if (!sourceKey) sourceKey = 'task_output_url';
  } else if (permUrl && (!rawUrl || rawUrl.includes('/media/s/'))) {
    rawUrl = permUrl;
    if (!sourceKey) sourceKey = 'output_asset_id';
  }
  const normalized = normalizeMediaUrl(rawUrl);
  if (!normalized) return null;
  const previewUrl = toPreviewUrl(normalized);

  const mimeType =
    typeof payload.mime_type === 'string'
      ? payload.mime_type
      : typeof payload.content_type === 'string'
        ? payload.content_type
        : '';
  const kind = inferKind(task, previewUrl, sourceKey, mimeType);
  const ext = kind === 'video' ? 'mp4' : kind === 'audio' ? 'mp3' : 'png';
  const baseName = (task.title || task.id || task.task_id || 'opc-output')
    .replace(/[\\/:*?"<>|\s]+/g, '_')
    .slice(0, 48);

  return {
    previewUrl,
    downloadUrl: toDownloadUrl(previewUrl),
    kind,
    filename: `${baseName}.${ext}`,
  };
}

async function triggerAuthenticatedDownload(url: string, filename: string): Promise<void> {
  const headers = new Headers();
  const token = getAuthToken();
  if (token) headers.set('Authorization', `Bearer ${token}`);
  const resp = await fetch(url, { headers, credentials: 'same-origin' });
  if (!resp.ok) throw new Error(`HTTP ${resp.status}`);
  const blob = await resp.blob();
  const objectUrl = window.URL.createObjectURL(blob);
  const anchor = document.createElement('a');
  anchor.href = objectUrl;
  anchor.download = filename;
  document.body.appendChild(anchor);
  anchor.click();
  anchor.remove();
  window.setTimeout(() => window.URL.revokeObjectURL(objectUrl), 2500);
}

/** TaskProgressCard 内置已完成成品媒体预览与一键下载区（100% 双主题 CSS 变量） */
export const TaskMediaPreview: React.FC<{ task: TaskRecord }> = ({ task }) => {
  const [downloading, setDownloading] = useState(false);
  const media = resolveTaskMedia(task);
  if (!media) return null;

  const handleDownload = async () => {
    if (downloading) return;
    setDownloading(true);
    try {
      await triggerAuthenticatedDownload(media.downloadUrl, media.filename);
    } catch {
      const a = document.createElement('a');
      a.href = media.downloadUrl;
      a.download = media.filename;
      a.target = '_blank';
      a.rel = 'noopener noreferrer';
      a.click();
    } finally {
      setDownloading(false);
    }
  };

  return (
    <div
      className="mt-3 space-y-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-2.5"
      onClick={(e) => e.stopPropagation()}
    >
      {media.kind === 'video' && (
        <video
          src={media.previewUrl}
          controls
          playsInline
          preload="metadata"
          className="max-h-72 w-full rounded-xl bg-[var(--bg-overlay)] object-contain"
        />
      )}
      {media.kind === 'audio' && (
        <audio src={media.previewUrl} controls preload="metadata" className="w-full" />
      )}
      {media.kind === 'image' && (
        <img
          src={media.previewUrl}
          alt={task.title || '成品预览图'}
          loading="lazy"
          className="max-h-72 w-full rounded-xl bg-[var(--bg-surface)] object-contain"
        />
      )}
      <div className="flex flex-wrap items-center justify-end gap-2">
        <a
          href={media.previewUrl}
          target="_blank"
          rel="noopener noreferrer"
          className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1 text-xs font-medium text-[var(--text-secondary)] hover:border-[var(--border-strong)] hover:text-[var(--text-primary)]"
        >
          <ExternalLink className="h-3.5 w-3.5" />
          <span>新窗口打开</span>
        </a>
        <button
          type="button"
          disabled={downloading}
          onClick={() => void handleDownload()}
          className="inline-flex items-center gap-1 rounded-lg bg-[var(--accent)] px-3 py-1 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
        >
          {downloading ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Download className="h-3.5 w-3.5" />}
          <span>{downloading ? '下载中...' : '下载成品'}</span>
        </button>
      </div>
    </div>
  );
};
