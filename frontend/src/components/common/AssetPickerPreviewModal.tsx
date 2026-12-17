import React, { useEffect } from 'react';
import { Check, ChevronLeft, ChevronRight, Film, Image as ImageIcon, Music, X } from 'lucide-react';
import { formatAssetMeta, type PickableAsset } from './assetPickerUtils';

interface AssetPickerPreviewModalProps {
  items: PickableAsset[];
  index: number | null;
  selectedSet: Set<string>;
  onIndexChange: (nextIndex: number) => void;
  onConfirmSelect: (asset: PickableAsset) => void;
  onClose: () => void;
}

/** 素材库选前预览/播放弹窗：支持视频播放、图片原图左右切换、音频试听与一键确认选择 */
export const AssetPickerPreviewModal: React.FC<AssetPickerPreviewModalProps> = ({
  items,
  index,
  selectedSet,
  onIndexChange,
  onConfirmSelect,
  onClose,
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
  const isSelected = selectedSet.has(current.id);
  const metaText = formatAssetMeta(current);

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label="素材选前预览"
      className="fixed inset-0 z-[75] flex items-center justify-center bg-[var(--bg-overlay)] p-4 backdrop-blur-sm"
      onClick={onClose}
    >
      <div
        onClick={(e) => e.stopPropagation()}
        className="studio-card flex w-full max-w-3xl flex-col overflow-hidden rounded-2xl shadow-[var(--shadow-popover)]"
      >
        {/* 顶栏 */}
        <div className="flex items-center justify-between gap-3 border-b border-[var(--border-subtle)] px-4 py-3">
          <div className="flex min-w-0 items-center gap-2">
            {total > 1 && (
              <span className="shrink-0 rounded-full border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2 py-0.5 font-mono text-[11px] font-semibold text-[var(--accent)]">
                {safeIndex + 1} / {total}
              </span>
            )}
            <span className="shrink-0 text-[var(--accent)]">
              {current.mediaKind === 'video' ? (
                <Film className="h-4 w-4" />
              ) : current.mediaKind === 'audio' ? (
                <Music className="h-4 w-4" />
              ) : (
                <ImageIcon className="h-4 w-4" />
              )}
            </span>
            <div className="min-w-0">
              <div className="truncate text-xs font-semibold text-[var(--text-primary)]">{current.filename}</div>
              <div className="truncate font-mono text-[10px] text-[var(--text-muted)]">
                {current.id}{metaText ? ` · ${metaText}` : ''}
              </div>
            </div>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="关闭素材预览"
            className="rounded-lg p-1 text-[var(--text-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        {/* 媒体预览区 */}
        <div className="relative flex min-h-[260px] max-h-[62vh] items-center justify-center bg-[var(--bg-input)] p-4">
          {total > 1 && (
            <button
              type="button"
              onClick={() => onIndexChange((safeIndex - 1 + total) % total)}
              aria-label="上一个素材"
              title="上一个 (←)"
              className="absolute left-3 top-1/2 z-10 flex h-9 w-9 -translate-y-1/2 items-center justify-center rounded-full border border-[var(--border-strong)] bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-[var(--shadow-card)] hover:border-[var(--accent)] hover:text-[var(--accent)]"
            >
              <ChevronLeft className="h-5 w-5" />
            </button>
          )}

          {current.mediaKind === 'video' ? (
            <video
              key={current.resolvedUrl}
              src={current.resolvedUrl}
              controls
              autoPlay
              playsInline
              className="max-h-[56vh] w-full rounded-xl object-contain"
            />
          ) : current.mediaKind === 'audio' ? (
            <div className="flex w-full max-w-md flex-col items-center gap-4 rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-6">
              <div className="flex h-14 w-14 items-center justify-center rounded-2xl bg-[var(--accent-soft)] text-[var(--accent)]">
                <Music className="h-7 w-7" />
              </div>
              <div className="text-center">
                <div className="text-xs font-semibold text-[var(--text-primary)]">{current.filename}</div>
                {metaText && <div className="mt-0.5 font-mono text-[11px] text-[var(--text-muted)]">{metaText}</div>}
              </div>
              <audio key={current.resolvedUrl} src={current.resolvedUrl} controls autoPlay className="w-full" />
            </div>
          ) : (
            <img
              key={current.resolvedUrl}
              src={current.resolvedUrl}
              alt={current.filename}
              className="max-h-[56vh] rounded-xl object-contain"
            />
          )}

          {total > 1 && (
            <button
              type="button"
              onClick={() => onIndexChange((safeIndex + 1) % total)}
              aria-label="下一个素材"
              title="下一个 (→)"
              className="absolute right-3 top-1/2 z-10 flex h-9 w-9 -translate-y-1/2 items-center justify-center rounded-full border border-[var(--border-strong)] bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-[var(--shadow-card)] hover:border-[var(--accent)] hover:text-[var(--accent)]"
            >
              <ChevronRight className="h-5 w-5" />
            </button>
          )}
        </div>

        {/* 底部确认条 */}
        <div className="flex flex-wrap items-center justify-between gap-2 border-t border-[var(--border-subtle)] px-4 py-3">
          <span className="font-mono text-[11px] text-[var(--text-muted)]">
            {total > 1 ? '支持 ← / → 方向键切换 · Esc 关闭' : '按 Esc 关闭'}
          </span>
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={onClose}
              className="rounded-lg border border-[var(--border-subtle)] px-3 py-1.5 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
            >
              关闭
            </button>
            <button
              type="button"
              onClick={() => {
                onConfirmSelect(current);
                onClose();
              }}
              className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--accent)] px-4 py-1.5 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
            >
              <Check className="h-3.5 w-3.5" />
              <span>{isSelected ? '保持已选' : '选择此素材'}</span>
            </button>
          </div>
        </div>
      </div>
    </div>
  );
};
