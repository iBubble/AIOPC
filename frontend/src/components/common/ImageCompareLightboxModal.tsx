import React, { useEffect, useState } from 'react';
import { ChevronLeft, ChevronRight, Columns2, Maximize2, X, ZoomIn, ZoomOut } from 'lucide-react';
import { useEscapeKey } from '@/lib/useEscapeKey';

export interface CompareLightboxItem {
  url: string;
  label?: string;
  caption?: string;
}

export interface LightboxComparePair {
  beforeUrl: string;
  beforeLabel?: string;
  afterUrl: string;
  afterLabel?: string;
}

export interface ImageCompareLightboxModalProps {
  open: boolean;
  title?: string;
  items?: CompareLightboxItem[];
  initialIndex?: number;
  comparePair?: LightboxComparePair | null;
  initialCompareMode?: 'split' | 'before' | 'after';
  onClose: () => void;
}

function withAuthToken(u: string): string {
  if (!u || !u.startsWith('/api/v1/assets/') || u.includes('token=')) return u;
  try {
    const tok = window.localStorage.getItem('opc-auth-token');
    return tok ? `${u}${u.includes('?') ? '&' : '?'}token=${encodeURIComponent(tok)}` : u;
  } catch {
    return u;
  }
}

/** 高清对比放大灯箱：支持多图左右翻镜、缩放控制与修复前后并排/单图切换对比 */
export const ImageCompareLightboxModal: React.FC<ImageCompareLightboxModalProps> = ({
  open,
  title = '高清大图预览',
  items = [],
  initialIndex = 0,
  comparePair = null,
  initialCompareMode = 'split',
  onClose,
}) => {
  const [index, setIndex] = useState(initialIndex);
  const [zoom, setZoom] = useState<number>(1);
  const [compareMode, setCompareMode] = useState<'split' | 'before' | 'after'>(initialCompareMode);

  useEscapeKey(open, onClose);

  useEffect(() => {
    if (!open) return;
    setIndex(Math.max(0, Math.min(initialIndex, Math.max(0, items.length - 1))));
    setZoom(1);
    setCompareMode(initialCompareMode);
  }, [open, initialIndex, items.length, initialCompareMode]);

  useEffect(() => {
    if (!open || comparePair || items.length <= 1) return;
    const handleKey = (e: KeyboardEvent) => {
      if (e.key === 'ArrowLeft') setIndex((p) => (p - 1 + items.length) % items.length);
      if (e.key === 'ArrowRight') setIndex((p) => (p + 1) % items.length);
    };
    window.addEventListener('keydown', handleKey);
    return () => window.removeEventListener('keydown', handleKey);
  }, [open, comparePair, items.length]);

  if (!open) return null;

  const activeItem = items[index] ?? null;

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label={title}
      onClick={onClose}
      className="fixed inset-0 z-[90] flex flex-col bg-black/85 p-4 backdrop-blur-md"
    >
      <div
        onClick={(e) => e.stopPropagation()}
        className="mx-auto flex w-full max-w-6xl items-center justify-between gap-3 rounded-xl border border-white/15 bg-zinc-900/90 px-4 py-2.5 text-white"
      >
        <div className="min-w-0">
          <div className="truncate text-sm font-semibold">
            {title}
            {!comparePair && activeItem?.label ? ` · ${activeItem.label}` : ''}
          </div>
          {!comparePair && activeItem?.caption && (
            <p className="truncate text-[11px] text-zinc-400">{activeItem.caption}</p>
          )}
        </div>
        <div className="flex flex-wrap items-center gap-1.5 text-xs">
          {comparePair && (
            <div className="mr-2 inline-flex rounded-lg border border-white/15 bg-black/40 p-0.5">
              {([
                ['split', '并排对比'],
                ['before', comparePair.beforeLabel || '只看原图'],
                ['after', comparePair.afterLabel || '只看重绘'],
              ] as const).map(([mode, label]) => (
                <button
                  key={mode}
                  type="button"
                  onClick={() => setCompareMode(mode)}
                  className={`inline-flex items-center gap-1 rounded-md px-2.5 py-1 text-[11px] font-medium ${
                    compareMode === mode ? 'bg-[var(--accent)] text-white' : 'text-zinc-300 hover:text-white'
                  }`}
                >
                  {mode === 'split' && <Columns2 className="h-3 w-3" />}
                  <span>{label}</span>
                </button>
              ))}
            </div>
          )}
          <button
            type="button"
            onClick={() => setZoom((z) => Math.max(0.75, Number((z - 0.25).toFixed(2))))}
            className="rounded-lg border border-white/15 px-2 py-1 text-zinc-200 hover:bg-white/10"
            title="缩小"
          >
            <ZoomOut className="h-3.5 w-3.5" />
          </button>
          <span className="min-w-[44px] text-center font-mono text-[11px] text-zinc-300">{Math.round(zoom * 100)}%</span>
          <button
            type="button"
            onClick={() => setZoom((z) => Math.min(2.5, Number((z + 0.25).toFixed(2))))}
            className="rounded-lg border border-white/15 px-2 py-1 text-zinc-200 hover:bg-white/10"
            title="放大"
          >
            <ZoomIn className="h-3.5 w-3.5" />
          </button>
          <button
            type="button"
            onClick={() => setZoom(1)}
            className="rounded-lg border border-white/15 px-2 py-1 text-[11px] text-zinc-300 hover:bg-white/10"
            title="适应窗口"
          >
            <Maximize2 className="h-3.5 w-3.5" />
          </button>
          <button
            type="button"
            onClick={onClose}
            aria-label="关闭大图预览"
            className="ml-1 rounded-lg bg-white/10 p-1.5 text-white hover:bg-white/20"
          >
            <X className="h-4 w-4" />
          </button>
        </div>
      </div>

      <div
        onClick={(e) => e.stopPropagation()}
        className="relative mx-auto mt-3 flex min-h-0 w-full max-w-6xl flex-1 items-center justify-center overflow-auto rounded-2xl border border-white/10 bg-zinc-950/80 p-4"
      >
        {comparePair ? (
          compareMode === 'split' ? (
            <div className="grid w-full grid-cols-1 gap-4 md:grid-cols-2">
              {[
                { url: comparePair.beforeUrl, label: comparePair.beforeLabel || '修复前原图' },
                { url: comparePair.afterUrl, label: comparePair.afterLabel || '局部重绘结果' },
              ].map((pane, idx) => (
                <figure key={idx} className="flex flex-col items-center gap-2 overflow-auto rounded-xl border border-white/10 bg-black/50 p-3">
                  <figcaption className="text-xs font-medium text-zinc-300">{pane.label}</figcaption>
                  <img
                    src={withAuthToken(pane.url)}
                    alt={pane.label}
                    style={{ transform: `scale(${zoom})`, transformOrigin: 'center center' }}
                    className="max-h-[72vh] w-auto max-w-full rounded-lg object-contain transition-transform"
                  />
                </figure>
              ))}
            </div>
          ) : (
            <img
              src={withAuthToken(compareMode === 'before' ? comparePair.beforeUrl : comparePair.afterUrl)}
              alt={compareMode === 'before' ? comparePair.beforeLabel : comparePair.afterLabel}
              style={{ transform: `scale(${zoom})`, transformOrigin: 'center center' }}
              className="max-h-[78vh] w-auto max-w-full rounded-lg object-contain transition-transform"
            />
          )
        ) : activeItem ? (
          <>
            {items.length > 1 && (
              <button
                type="button"
                onClick={() => setIndex((p) => (p - 1 + items.length) % items.length)}
                className="absolute left-3 top-1/2 z-10 -translate-y-1/2 rounded-full bg-black/60 p-2 text-white hover:bg-black/85"
              >
                <ChevronLeft className="h-5 w-5" />
              </button>
            )}
            <img
              src={withAuthToken(activeItem.url)}
              alt={activeItem.label || title}
              style={{ transform: `scale(${zoom})`, transformOrigin: 'center center' }}
              className="max-h-[78vh] w-auto max-w-full rounded-lg object-contain transition-transform"
            />
            {items.length > 1 && (
              <button
                type="button"
                onClick={() => setIndex((p) => (p + 1) % items.length)}
                className="absolute right-3 top-1/2 z-10 -translate-y-1/2 rounded-full bg-black/60 p-2 text-white hover:bg-black/85"
              >
                <ChevronRight className="h-5 w-5" />
              </button>
            )}
          </>
        ) : null}
      </div>
    </div>
  );
};
