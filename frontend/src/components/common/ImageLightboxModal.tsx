import React, { useEffect } from 'react';
import { ChevronLeft, ChevronRight, Download, X } from 'lucide-react';
import { toThumbnailUrl } from '@/lib/mediaUrl';

export interface LightboxImageItem {
  id: string;
  url: string;
  title?: string;
  category?: string;
  subtitle?: string;
  downloadName?: string;
}

interface ImageLightboxModalProps {
  items: LightboxImageItem[];
  index: number | null;
  onIndexChange: (nextIndex: number) => void;
  onClose: () => void;
  onDownload?: (item: LightboxImageItem) => void | Promise<void>;
}

/**
 * 全站通用高定原图大图灯箱：
 * 支持高清原图展示（非 thumb）、顶部序号与分类标签、左右悬浮上一张/下一张、
 * 键盘 ArrowLeft / ArrowRight 切换、Escape 与遮罩点击关闭及单张原图下载。
 */
export const ImageLightboxModal: React.FC<ImageLightboxModalProps> = ({
  items,
  index,
  onIndexChange,
  onClose,
  onDownload,
}) => {
  const open = index !== null && items.length > 0 && index >= 0 && index < items.length;
  const total = items.length;
  const safeIndex = open ? index : 0;

  useEffect(() => {
    if (!open) return;
    const onKeyDown = (ev: KeyboardEvent) => {
      if (ev.key === 'Escape') {
        ev.preventDefault();
        onClose();
        return;
      }
      const tag = (ev.target as HTMLElement | null)?.tagName;
      if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return;
      if (ev.key === 'ArrowLeft' && total > 1) {
        ev.preventDefault();
        onIndexChange((safeIndex - 1 + total) % total);
      } else if (ev.key === 'ArrowRight' && total > 1) {
        ev.preventDefault();
        onIndexChange((safeIndex + 1) % total);
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [open, safeIndex, total, onClose, onIndexChange]);

  if (!open) return null;
  const current = items[safeIndex];
  const goPrev = () => onIndexChange((safeIndex - 1 + total) % total);
  const goNext = () => onIndexChange((safeIndex + 1) % total);

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label="高清原图浏览灯箱"
      className="fixed inset-0 z-[70] flex flex-col bg-[var(--bg-overlay)] backdrop-blur-sm"
      onClick={onClose}
    >
      {/* 顶部信息与操作栏 */}
      <div
        onClick={(e) => e.stopPropagation()}
        className="flex items-center justify-between gap-3 border-b border-[var(--border-subtle)] bg-[var(--bg-surface)] px-4 py-3"
      >
        <div className="flex min-w-0 items-center gap-2.5">
          <span className="shrink-0 rounded-full border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2.5 py-0.5 font-mono text-xs font-semibold text-[var(--accent)]">
            {safeIndex + 1} / {total}
          </span>
          {current.category && (
            <span className="shrink-0 rounded-md bg-[var(--bg-elevated)] px-2 py-0.5 text-[11px] font-medium text-[var(--text-secondary)]">
              {current.category}
            </span>
          )}
          <span className="truncate text-xs font-semibold text-[var(--text-primary)]">
            {current.title || '高清原图'}
          </span>
          {current.subtitle && (
            <span className="hidden truncate font-mono text-[11px] text-[var(--text-muted)] md:inline">
              · {current.subtitle}
            </span>
          )}
        </div>

        <div className="flex shrink-0 items-center gap-2">
          {total > 1 && (
            <span className="hidden font-mono text-[11px] text-[var(--text-muted)] sm:inline">
              ← / → 切换 · Esc 关闭
            </span>
          )}
          {onDownload ? (
            <button
              type="button"
              onClick={() => void onDownload(current)}
              className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--accent)] px-3 py-1.5 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
            >
              <Download className="h-3.5 w-3.5" />
              <span>下载原图</span>
            </button>
          ) : (
            <a
              href={current.url}
              download={current.downloadName || `${current.id}.png`}
              className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--accent)] px-3 py-1.5 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
            >
              <Download className="h-3.5 w-3.5" />
              <span>下载原图</span>
            </a>
          )}
          <button
            type="button"
            onClick={onClose}
            aria-label="关闭大图灯箱"
            className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-1.5 text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
          >
            <X className="h-4 w-4" />
          </button>
        </div>
      </div>

      {/* 中央高清原图与左右切换大按钮 */}
      <div className="relative flex min-h-0 flex-1 items-center justify-center p-4 sm:p-8">
        {total > 1 && (
          <button
            type="button"
            onClick={(e) => {
              e.stopPropagation();
              goPrev();
            }}
            aria-label="上一张"
            title="上一张 (←)"
            className="absolute left-3 top-1/2 z-10 flex h-11 w-11 -translate-y-1/2 items-center justify-center rounded-full border border-[var(--border-strong)] bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-[var(--shadow-popover)] transition-transform hover:scale-105 hover:border-[var(--accent)] hover:text-[var(--accent)] sm:left-6"
          >
            <ChevronLeft className="h-6 w-6" />
          </button>
        )}

        <img
          key={current.id}
          src={current.url}
          alt={current.title || '高清原图'}
          onClick={(e) => e.stopPropagation()}
          className="max-h-[76vh] max-w-[84vw] rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] object-contain shadow-[var(--shadow-popover)]"
        />

        {total > 1 && (
          <button
            type="button"
            onClick={(e) => {
              e.stopPropagation();
              goNext();
            }}
            aria-label="下一张"
            title="下一张 (→)"
            className="absolute right-3 top-1/2 z-10 flex h-11 w-11 -translate-y-1/2 items-center justify-center rounded-full border border-[var(--border-strong)] bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-[var(--shadow-popover)] transition-transform hover:scale-105 hover:border-[var(--accent)] hover:text-[var(--accent)] sm:right-6"
          >
            <ChevronRight className="h-6 w-6" />
          </button>
        )}
      </div>

      {/* 底部多图快捷缩略图导航条 */}
      {total > 1 && (
        <div
          onClick={(e) => e.stopPropagation()}
          className="flex items-center justify-center gap-1.5 overflow-x-auto border-t border-[var(--border-subtle)] bg-[var(--bg-surface)] px-4 py-2.5"
        >
          {items.map((it, idx) => (
            <button
              key={it.id}
              type="button"
              onClick={() => onIndexChange(idx)}
              title={`${idx + 1}. ${it.category ? `[${it.category}] ` : ''}${it.title || ''}`}
              className={`h-11 w-11 shrink-0 overflow-hidden rounded-lg border transition-all ${
                idx === safeIndex
                  ? 'scale-105 border-[var(--accent)] ring-2 ring-[var(--accent-border)]'
                  : 'border-[var(--border-subtle)] opacity-65 hover:opacity-100'
              }`}
            >
              <img src={toThumbnailUrl(it.url)} alt={it.title || ''} loading="lazy" className="h-full w-full object-cover" />
            </button>
          ))}
        </div>
      )}
    </div>
  );
};
