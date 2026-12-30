import React, { useEffect, useState } from 'react';
import { Download, Maximize2, Minimize2, ScrollText, X } from 'lucide-react';
import { useEscapeKey } from '@/lib/useEscapeKey';

export interface LongPosterPreviewTarget {
  url: string;
  title: string;
  channelLabel: string;
  productName: string;
  downloadName: string;
}

interface EcommerceLongPreviewModalProps {
  target: LongPosterPreviewTarget | null;
  onClose: () => void;
  onDownload: (target: LongPosterPreviewTarget) => void;
}

/** 真 1080×auto 微信朋友圈/小红书超长图纵向滚动审阅弹窗 */
export const EcommerceLongPreviewModal: React.FC<EcommerceLongPreviewModalProps> = ({
  target,
  onClose,
  onDownload,
}) => {
  const [fullWidth, setFullWidth] = useState(false);
  const [dims, setDims] = useState<{ w: number; h: number } | null>(null);

  useEscapeKey(Boolean(target), onClose);

  useEffect(() => {
    setDims(null);
    setFullWidth(false);
  }, [target?.url]);

  if (!target) return null;

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label="1080×auto 超长图滚动预览"
      className="fixed inset-0 z-[75] flex flex-col bg-[var(--bg-overlay)] backdrop-blur-sm"
      onClick={onClose}
    >
      <div
        onClick={(e) => e.stopPropagation()}
        className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--border-subtle)] bg-[var(--bg-surface)] px-5 py-3"
      >
        <div className="flex min-w-0 items-center gap-2.5">
          <ScrollText className="h-4 w-4 shrink-0 text-[var(--accent)]" />
          <div className="min-w-0">
            <div className="flex items-center gap-2">
              <span className="truncate text-sm font-semibold text-[var(--text-primary)]">{target.title}</span>
              <span className="rounded-full bg-[var(--accent-soft)] px-2 py-0.5 font-mono text-[10px] font-semibold text-[var(--accent)]">
                {target.channelLabel} · 1080×auto
              </span>
              {dims && (
                <span className="hidden rounded bg-[var(--bg-elevated)] px-2 py-0.5 font-mono text-[10px] text-[var(--status-ok)] sm:inline">
                  实测 {dims.w}×{dims.h}px
                </span>
              )}
            </div>
            <p className="text-[11px] text-[var(--text-muted)]">
              {target.productName} · 请从顶部到底部滚动核查中文排版清晰度与底部文案是否完整无截断
            </p>
          </div>
        </div>

        <div className="flex items-center gap-2">
          <button
            type="button"
            onClick={() => setFullWidth((v) => !v)}
            className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1.5 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
          >
            {fullWidth ? <Minimize2 className="h-3.5 w-3.5" /> : <Maximize2 className="h-3.5 w-3.5" />}
            <span>{fullWidth ? '适屏宽度 (540px)' : '原始宽度 (1080px)'}</span>
          </button>
          <button
            type="button"
            onClick={() => onDownload(target)}
            className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--accent)] px-3 py-1.5 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
          >
            <Download className="h-3.5 w-3.5" />
            <span>下载超长图</span>
          </button>
          <button
            type="button"
            onClick={onClose}
            aria-label="关闭超长图预览"
            className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-1.5 text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
          >
            <X className="h-4 w-4" />
          </button>
        </div>
      </div>

      <div className="flex-1 overflow-y-auto px-4 py-6" onClick={onClose}>
        <div
          onClick={(e) => e.stopPropagation()}
          className={`mx-auto overflow-hidden rounded-2xl border border-[var(--border-strong)] bg-[var(--bg-surface)] shadow-[var(--shadow-popover)] transition-all ${
            fullWidth ? 'w-[1080px] max-w-full' : 'w-full max-w-[540px]'
          }`}
        >
          <img
            src={target.url}
            alt={target.title}
            onLoad={(e) => {
              const img = e.currentTarget;
              if (img.naturalWidth && img.naturalHeight) {
                setDims({ w: img.naturalWidth, h: img.naturalHeight });
              }
            }}
            className="block h-auto w-full"
          />
        </div>
      </div>
    </div>
  );
};
