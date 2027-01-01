import React, { useEffect } from 'react';
import { Brush, ChevronLeft, ChevronRight, Copy, Download, Sparkles, X } from 'lucide-react';
import { InlineDeleteConfirm } from '@/components/common/InlineDeleteConfirm';
import { IMAGE_CHANNELS } from './constants';
import { downloadWithAuth } from './helpers';
import type { GeneratedImageItem } from './types';

interface GalleryPreviewModalProps {
  item: GeneratedImageItem | null;
  items?: GeneratedImageItem[];
  onSelectItem?: (item: GeneratedImageItem) => void;
  onClose: () => void;
  onReuse: (item: GeneratedImageItem) => void;
  onMaskEdit?: (item: GeneratedImageItem) => void;
  onDelete?: (item: GeneratedImageItem) => Promise<void> | void;
}

/** 高清大图验收弹窗：支持全屏预览、上下张及方向键切换、参数回显、一键复用、局部遮罩重绘、删除与原图下载 */
export const GalleryPreviewModal: React.FC<GalleryPreviewModalProps> = ({
  item,
  items = [],
  onSelectItem,
  onClose,
  onReuse,
  onMaskEdit,
  onDelete,
}) => {
  const currentIndex = item ? items.findIndex((x) => x.id === item.id) : -1;
  const canNavigate = Boolean(onSelectItem) && items.length > 1 && currentIndex >= 0;

  useEffect(() => {
    if (!item) return;
    const onKey = (ev: KeyboardEvent) => {
      if (ev.key === 'Escape') {
        onClose();
        return;
      }
      const tag = (ev.target as HTMLElement | null)?.tagName;
      if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return;
      if (ev.key === 'ArrowLeft' && canNavigate && onSelectItem) {
        ev.preventDefault();
        onSelectItem(items[(currentIndex - 1 + items.length) % items.length]);
      } else if (ev.key === 'ArrowRight' && canNavigate && onSelectItem) {
        ev.preventDefault();
        onSelectItem(items[(currentIndex + 1) % items.length]);
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [item, onClose, canNavigate, onSelectItem, items, currentIndex]);

  if (!item) return null;

  const channelMeta = IMAGE_CHANNELS.find((c) => c.id === item.channel);

  const handleDownload = async () => {
    try {
      await downloadWithAuth(item.url, `opc-image-${item.taskId || item.id}.png`);
    } catch {
      window.open(item.url, '_blank', 'noopener,noreferrer');
    }
  };

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] p-4 backdrop-blur-sm"
      onClick={onClose}
    >
      <div
        className="relative flex max-h-[90vh] w-full max-w-5xl flex-col overflow-hidden rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] shadow-[var(--shadow-popover)] lg:flex-row"
        onClick={(e) => e.stopPropagation()}
      >
        <button
          type="button"
          onClick={onClose}
          aria-label="关闭大图预览"
          title="关闭 (Esc)"
          className="absolute right-3 top-3 z-20 inline-flex h-8 w-8 items-center justify-center rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-secondary)] hover:border-[var(--border-strong)] hover:text-[var(--text-primary)]"
        >
          <X className="h-4 w-4" />
        </button>
        <div className="relative flex flex-1 items-center justify-center bg-[var(--bg-elevated)] p-4">
          {canNavigate && onSelectItem && (
            <button
              type="button"
              onClick={() => onSelectItem(items[(currentIndex - 1 + items.length) % items.length])}
              aria-label="上一张"
              title="上一张 (←)"
              className="absolute left-3 top-1/2 z-10 flex h-9 w-9 -translate-y-1/2 items-center justify-center rounded-full border border-[var(--border-strong)] bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-[var(--shadow-card)] hover:border-[var(--accent)] hover:text-[var(--accent)]"
            >
              <ChevronLeft className="h-5 w-5" />
            </button>
          )}
          <img
            src={item.url}
            alt={item.prompt || '生成图片预览'}
            className="max-h-[72vh] w-auto rounded-xl border border-[var(--border-subtle)] object-contain shadow-[var(--shadow-card)]"
          />
          {canNavigate && onSelectItem && (
            <button
              type="button"
              onClick={() => onSelectItem(items[(currentIndex + 1) % items.length])}
              aria-label="下一张"
              title="下一张 (→)"
              className="absolute right-3 top-1/2 z-10 flex h-9 w-9 -translate-y-1/2 items-center justify-center rounded-full border border-[var(--border-strong)] bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-[var(--shadow-card)] hover:border-[var(--accent)] hover:text-[var(--accent)]"
            >
              <ChevronRight className="h-5 w-5" />
            </button>
          )}
          {canNavigate && (
            <span className="absolute left-3 top-3 rounded-full border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-0.5 font-mono text-[11px] font-semibold text-[var(--text-primary)]">
              {currentIndex + 1} / {items.length}
            </span>
          )}
        </div>

        <aside className="flex min-h-0 w-full shrink-0 flex-col justify-between border-t border-[var(--border-subtle)] p-5 lg:w-80 lg:border-l lg:border-t-0">
          <div className="space-y-4 overflow-y-auto overscroll-y-contain">
            <div className="pr-10">
              <div className="flex items-center gap-1.5 font-mono text-[11px] font-semibold uppercase tracking-wider text-[var(--accent)]">
                <Sparkles className="h-3.5 w-3.5" />
                <span>IMAGE INSPECTOR</span>
              </div>
              <h3 className="mt-1 text-sm font-semibold text-[var(--text-primary)]">高清成片验收与参数回显</h3>
            </div>

            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
              <div className="mb-1 text-[11px] font-medium text-[var(--text-muted)]">完整提示词</div>
              <p className="max-h-36 overflow-y-auto text-xs leading-relaxed text-[var(--text-primary)]">
                {item.prompt || '无提示词快照'}
              </p>
            </div>

            <dl className="grid grid-cols-2 gap-2 text-xs">
              <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-2.5">
                <dt className="text-[10px] text-[var(--text-muted)]">生成通道</dt>
                <dd className="mt-0.5 truncate font-medium text-[var(--text-primary)]">
                  {channelMeta?.label ?? item.channel}
                </dd>
              </div>
              <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-2.5">
                <dt className="text-[10px] text-[var(--text-muted)]">画幅比例</dt>
                <dd className="mt-0.5 font-mono font-medium text-[var(--text-primary)]">{item.aspectRatio}</dd>
              </div>
              <div className="col-span-2 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-2.5">
                <dt className="text-[10px] text-[var(--text-muted)]">挂载 LoRA / 权重</dt>
                <dd className="mt-0.5 truncate font-mono text-[11px] text-[var(--text-primary)]">
                  {item.loraId ? `${item.loraId} · ${item.loraScale ?? 0.85}` : '未挂载 LoRA（基础原生权重）'}
                </dd>
              </div>
              {item.referenceAssetIds && item.referenceAssetIds.length > 0 && (
                <div className="col-span-2 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-2.5">
                  <dt className="text-[10px] text-[var(--text-muted)]">复用携带参考图</dt>
                  <dd className="mt-0.5 font-mono text-[11px] text-[var(--accent)]">
                    已绑定 {item.referenceAssetIds.length} 张参考素材（支持一键完整复用）
                  </dd>
                </div>
              )}
            </dl>
          </div>

          <div className="mt-5 flex flex-wrap items-center gap-2 border-t border-[var(--border-subtle)] pt-4">
            <button
              type="button"
              onClick={() => {
                onReuse(item);
                onClose();
              }}
              className="inline-flex flex-1 items-center justify-center gap-1.5 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-2 text-xs font-semibold text-[var(--accent)] hover:opacity-90"
            >
              <Copy className="h-3.5 w-3.5" />
              <span>一键复用参数</span>
            </button>
            {onMaskEdit && (
              <button
                type="button"
                onClick={() => {
                  onMaskEdit(item);
                  onClose();
                }}
                className="inline-flex items-center justify-center gap-1.5 rounded-xl border border-[var(--border-strong)] bg-[var(--bg-elevated)] px-3 py-2 text-xs font-semibold text-[var(--text-primary)] hover:border-[var(--accent)] hover:text-[var(--accent)]"
              >
                <Brush className="h-3.5 w-3.5" />
                <span>局部重绘</span>
              </button>
            )}
            <button
              type="button"
              onClick={handleDownload}
              className="inline-flex items-center justify-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
            >
              <Download className="h-3.5 w-3.5" />
              <span>下载</span>
            </button>
            {onDelete && (
              <InlineDeleteConfirm
                title={
                  (item.batchTotal ?? 1) > 1
                    ? '仅删除此图片（保留同批其他图片）'
                    : '删除该成片及任务记录'
                }
                confirmLabel="确认删除"
                onConfirm={() => onDelete(item)}
              />
            )}
          </div>
        </aside>
      </div>
    </div>
  );
};
