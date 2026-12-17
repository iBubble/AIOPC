import React, { useEffect, useState } from 'react';
import { Check, Copy, Download, Link2, Loader2, X } from 'lucide-react';
import { api } from '@/lib/api';
import { buildDownloadHref, downloadBlobWithAuth, formatBytes, formatDuration, type AssetItem } from './types';

interface AssetPreviewModalProps {
  asset: AssetItem | null;
  onClose: () => void;
}

/** 视频播放 / 图片双击大图验收弹窗 + HMAC 签名直链签发 */
export const AssetPreviewModal: React.FC<AssetPreviewModalProps> = ({ asset, onClose }) => {
  const [signedUrl, setSignedUrl] = useState('');
  const [loadingLink, setLoadingLink] = useState(false);
  const [copied, setCopied] = useState(false);
  const [linkErr, setLinkErr] = useState<string | null>(null);

  useEffect(() => {
    setSignedUrl('');
    setCopied(false);
    setLinkErr(null);
  }, [asset?.id]);

  useEffect(() => {
    if (!asset) return;
    const onKeyDown = (ev: KeyboardEvent) => {
      if (ev.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [asset, onClose]);

  if (!asset) return null;

  const isVideo = asset.asset_type === 'video' || asset.mime_type.startsWith('video/');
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
    await navigator.clipboard.writeText(signedUrl).catch(() => undefined);
    setCopied(true);
    window.setTimeout(() => setCopied(false), 1600);
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] p-4" onClick={onClose}>
      <div
        onClick={(e) => e.stopPropagation()}
        className="studio-card w-full max-w-4xl overflow-hidden rounded-2xl"
        style={{ boxShadow: 'var(--shadow-popover)' }}
      >
        <div className="flex items-center justify-between border-b border-[var(--border-subtle)] px-5 py-3.5">
          <div className="min-w-0">
            <h3 className="truncate text-sm font-semibold text-[var(--text-primary)]">{asset.filename}</h3>
            <p className="font-mono text-[11px] text-[var(--text-muted)]">
              {asset.id} · {asset.width && asset.height ? `${asset.width}×${asset.height}` : '未知尺寸'}
              {isVideo ? ` · ${formatDuration(asset.duration_sec)}` : ''} · {formatBytes(asset.file_size)}
            </p>
          </div>
          <button type="button" onClick={onClose} className="rounded-lg p-1 text-[var(--text-muted)] hover:bg-[var(--bg-hover)]">
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="flex max-h-[62vh] items-center justify-center bg-[var(--bg-input)] p-4">
          {isVideo ? (
            <video src={mediaSrc} controls autoPlay playsInline className="max-h-[56vh] w-full rounded-xl object-contain" />
          ) : (
            <img src={mediaSrc} alt={asset.filename} className="max-h-[56vh] rounded-xl object-contain" />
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
