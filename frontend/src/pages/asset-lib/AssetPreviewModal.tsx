import React, { useEffect, useState } from 'react';
import { Check, ChevronLeft, ChevronRight, Copy, Download, Link2, Loader2, Music, X } from 'lucide-react';
import { api } from '@/lib/api';
import { copyTextToClipboard } from '@/lib/clipboard';
import { buildDownloadHref, downloadBlobWithAuth, formatBytes, formatDuration, type AssetItem } from './types';

interface AssetPreviewModalProps {
  asset: AssetItem | null;
  items?: AssetItem[];
  onSelectAsset?: (asset: AssetItem) => void;
  onClose: () => void;
}

/** 视频播放 / 图片双击大图验收弹窗 + 上下张方向键切换 + HMAC 签名直链签发 */
export const AssetPreviewModal: React.FC<AssetPreviewModalProps> = ({ asset, items = [], onSelectAsset, onClose }) => {
  const [signedUrl, setSignedUrl] = useState('');
  const [loadingLink, setLoadingLink] = useState(false);
  const [copied, setCopied] = useState(false);
  const [linkErr, setLinkErr] = useState<string | null>(null);
  const currentIndex = asset ? items.findIndex((x) => x.id === asset.id) : -1;
  const canNavigate = Boolean(onSelectAsset) && items.length > 1 && currentIndex >= 0;

  useEffect(() => {
    setSignedUrl('');
    setCopied(false);
    setLinkErr(null);
  }, [asset?.id]);

  useEffect(() => {
    if (!asset) return;
    const onKeyDown = (ev: KeyboardEvent) => {
      if (ev.key === 'Escape') {
        onClose();
        return;
      }
      const tag = (ev.target as HTMLElement | null)?.tagName;
      if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return;
      if (ev.key === 'ArrowLeft' && canNavigate && onSelectAsset) {
        ev.preventDefault();
        onSelectAsset(items[(currentIndex - 1 + items.length) % items.length]);
      } else if (ev.key === 'ArrowRight' && canNavigate && onSelectAsset) {
        ev.preventDefault();
        onSelectAsset(items[(currentIndex + 1) % items.length]);
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [asset, onClose, canNavigate, onSelectAsset, items, currentIndex]);

  if (!asset) return null;

  const isVideo = asset.asset_type === 'video' || asset.mime_type.startsWith('video/');
  const isAudio = asset.asset_type === 'audio' || asset.mime_type.startsWith('audio/');
  const mediaSrc = asset.url || buildDownloadHref(asset.id);

  const fetchSignedUrl = async () => {
    setLoadingLink(true);
    setLinkErr(null);
    try {
      const res = await api.get<Record<string, unknown>>(`/api/v1/assets/${encodeURIComponent(asset.id)}/signed-url`);
      const next = String(res?.signed_url ?? res?.url ?? res?.public_url ?? '');
      if (!next) throw new Error('服务端未返回签名直链');
      setSignedUrl(next);
    } catch (err) {
      setLinkErr(err instanceof Error ? err.message : '获取 HMAC 签名直链失败');
    } finally {
      setLoadingLink(false);
    }
  };

  const handleCopy = async () => {
    if (!signedUrl) return;
    if (await copyTextToClipboard(signedUrl)) {
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1600);
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] p-4" onClick={onClose}>
      <div
        onClick={(e) => e.stopPropagation()}
        className="studio-card w-full max-w-4xl overflow-hidden rounded-2xl"
        style={{ boxShadow: 'var(--shadow-popover)' }}
      >
        <div className="flex items-center justify-between border-b border-[var(--border-subtle)] px-5 py-3.5">
          <div className="flex min-w-0 items-center gap-2.5">
            {canNavigate && (
              <span className="shrink-0 rounded-full border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2 py-0.5 font-mono text-[11px] font-semibold text-[var(--accent)]">
                {currentIndex + 1} / {items.length}
              </span>
            )}
            <div className="min-w-0">
              <h3 className="truncate text-sm font-semibold text-[var(--text-primary)]">{asset.filename}</h3>
              <p className="font-mono text-[11px] text-[var(--text-muted)]">
                {asset.id}
                {!isAudio && ` · ${asset.width && asset.height ? `${asset.width}×${asset.height}` : '未知尺寸'}`}
                {(isVideo || isAudio) && asset.duration_sec > 0 ? ` · ${formatDuration(asset.duration_sec)}` : ''} · {formatBytes(asset.file_size)}
              </p>
            </div>
          </div>
          <button type="button" onClick={onClose} className="rounded-lg p-1 text-[var(--text-muted)] hover:bg-[var(--bg-hover)]">
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="relative flex max-h-[62vh] items-center justify-center bg-[var(--bg-input)] p-4">
          {canNavigate && onSelectAsset && (
            <button
              type="button"
              onClick={() => onSelectAsset(items[(currentIndex - 1 + items.length) % items.length])}
              aria-label="上一个素材"
              title="上一个 (←)"
              className="absolute left-3 top-1/2 z-10 flex h-9 w-9 -translate-y-1/2 items-center justify-center rounded-full border border-[var(--border-strong)] bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-[var(--shadow-card)] hover:border-[var(--accent)] hover:text-[var(--accent)]"
            >
              <ChevronLeft className="h-5 w-5" />
            </button>
          )}
          {isVideo ? (
            <video key={mediaSrc} src={mediaSrc} controls autoPlay playsInline className="max-h-[56vh] w-full rounded-xl object-contain" />
          ) : isAudio ? (
            <div className="flex w-full max-w-xl flex-col items-center gap-4 py-10">
              <span className="flex h-16 w-16 items-center justify-center rounded-2xl border border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]">
                <Music className="h-8 w-8" />
              </span>
              <audio key={mediaSrc} src={mediaSrc} controls autoPlay className="w-full" />
            </div>
          ) : (
            <img src={mediaSrc} alt={asset.filename} className="max-h-[56vh] rounded-xl object-contain" />
          )}
          {canNavigate && onSelectAsset && (
            <button
              type="button"
              onClick={() => onSelectAsset(items[(currentIndex + 1) % items.length])}
              aria-label="下一个素材"
              title="下一个 (→)"
              className="absolute right-3 top-1/2 z-10 flex h-9 w-9 -translate-y-1/2 items-center justify-center rounded-full border border-[var(--border-strong)] bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-[var(--shadow-card)] hover:border-[var(--accent)] hover:text-[var(--accent)]"
            >
              <ChevronRight className="h-5 w-5" />
            </button>
          )}
        </div>

        <div className="space-y-3 border-t border-[var(--border-subtle)] p-4">
          {signedUrl && (
            <div className="flex items-center gap-2 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-2">
              <span className="truncate font-mono text-[11px] text-[var(--text-primary)] flex-1">{signedUrl}</span>
              <button type="button" onClick={() => void handleCopy()} className="inline-flex shrink-0 items-center gap-1 rounded-lg bg-[var(--accent)] px-2.5 py-1 text-[11px] font-medium text-[var(--accent-fg)]">
                {copied ? <Check className="h-3 w-3" /> : <Copy className="h-3 w-3" />} {copied ? '已复制' : '复制直链'}
              </button>
            </div>
          )}
          {linkErr && <div className="text-xs text-[var(--status-err)]">{linkErr}</div>}

          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="rounded-md bg-[var(--bg-elevated)] px-2 py-1 font-mono text-[11px] text-[var(--text-secondary)]">
              来源标签：{asset.source_tag}
            </span>
            <div className="flex items-center gap-2">
              <button
                type="button"
                disabled={loadingLink}
                onClick={() => void fetchSignedUrl()}
                className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-strong)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs font-medium text-[var(--text-primary)] hover:bg-[var(--bg-hover)]"
              >
                {loadingLink ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Link2 className="h-3.5 w-3.5" />}
                获取 HMAC 签名直链
              </button>
              <button
                type="button"
                onClick={() => void downloadBlobWithAuth(`/api/v1/assets/${encodeURIComponent(asset.id)}/download`, asset.filename)}
                className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--accent)] px-3.5 py-1.5 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
              >
                <Download className="h-3.5 w-3.5" /> 下载原文件
              </button>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
};
