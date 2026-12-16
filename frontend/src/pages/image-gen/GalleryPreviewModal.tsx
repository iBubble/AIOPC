import React, { useEffect } from 'react';
import { Copy, Download, Sparkles, X } from 'lucide-react';
import { IMAGE_CHANNELS } from './constants';
import { downloadWithAuth } from './helpers';
import type { GeneratedImageItem } from './types';

interface GalleryPreviewModalProps {
  item: GeneratedImageItem | null;
  onClose: () => void;
  onReuse: (item: GeneratedImageItem) => void;
}

/** 高清大图验收弹窗：支持全屏预览、参数回显、一键复用与原图下载 */
export const GalleryPreviewModal: React.FC<GalleryPreviewModalProps> = ({
  item,
  onClose,
  onReuse,
}) => {
  useEffect(() => {
    if (!item) return;
    const onKey = (ev: KeyboardEvent) => {
      if (ev.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [item, onClose]);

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
        className="flex max-h-[90vh] w-full max-w-5xl flex-col overflow-hidden rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] shadow-[var(--shadow-popover)] lg:flex-row"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="relative flex flex-1 items-center justify-center bg-[var(--bg-elevated)] p-4">
          <img
            src={item.url}
            alt={item.prompt || '生成图片预览'}
            className="max-h-[72vh] w-auto rounded-xl border border-[var(--border-subtle)] object-contain shadow-[var(--shadow-card)]"
          />
          <button
            type="button"
            onClick={onClose}
            aria-label="关闭大图预览"
            className="absolute right-3 top-3 inline-flex h-8 w-8 items-center justify-center rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <aside className="flex w-full shrink-0 flex-col justify-between border-t border-[var(--border-subtle)] p-5 lg:w-80 lg:border-l lg:border-t-0">
          <div className="space-y-4 overflow-y-auto">
            <div>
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
            </dl>
          </div>

          <div className="mt-5 flex items-center gap-2 border-t border-[var(--border-subtle)] pt-4">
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
            <button
              type="button"
              onClick={handleDownload}
              className="inline-flex items-center justify-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
            >
              <Download className="h-3.5 w-3.5" />
              <span>下载</span>
            </button>
          </div>
        </aside>
      </div>
    </div>
  );
};
