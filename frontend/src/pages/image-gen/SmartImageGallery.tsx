import React from 'react';
import { Copy, Download, Eye, Image as ImageIcon } from 'lucide-react';
import { GenerationTimingBar } from '@/components/common/GenerationTimingBar';
import { InlineDeleteConfirm } from '@/components/common/InlineDeleteConfirm';
import { toThumbnailUrl } from '@/lib/mediaUrl';
import { downloadWithAuth, ratioToAspectClass } from './helpers';
import type { GeneratedImageItem } from './types';

interface SmartImageGalleryProps {
  items: GeneratedImageItem[];
  onPreview: (item: GeneratedImageItem) => void;
  onReuse: (item: GeneratedImageItem) => void;
  onDelete?: (item: GeneratedImageItem) => Promise<void> | void;
}

/** 作品轨道网格：双击高清验收 Modal + 参数回显 + 一键复用 + 下载 + 安全删除 */
export const SmartImageGallery: React.FC<SmartImageGalleryProps> = ({
  items,
  onPreview,
  onReuse,
  onDelete,
}) => (
  <section className="space-y-3">
    <div className="flex items-center justify-between">
      <h2 className="text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)]">
        作品轨道 · 点击或双击高清大图验收 ({items.length})
      </h2>
    </div>

    {items.length === 0 ? (
      <div className="studio-card flex min-h-[220px] flex-col items-center justify-center rounded-2xl p-8 text-center">
        <div className="flex h-12 w-12 items-center justify-center rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--accent)]">
          <ImageIcon className="h-6 w-6" />
        </div>
        <p className="mt-3 text-sm font-medium text-[var(--text-primary)]">作品轨道暂无成片</p>
        <p className="mt-1 max-w-md text-xs text-[var(--text-secondary)]">
          在左侧参数面板输入提示词、拖拽最多 9 张参考图或键入 @ 引入角色库资产即可开始创作。
        </p>
      </div>
    ) : (
      <div className="grid grid-cols-2 gap-3.5 sm:grid-cols-3 2xl:grid-cols-4">
        {items.map((item) => (
          <div
            key={item.id}
            onDoubleClick={() => onPreview(item)}
            className="studio-card group overflow-hidden rounded-xl transition-transform hover:-translate-y-0.5"
          >
            <div
              onClick={() => onPreview(item)}
              className={`relative w-full cursor-pointer overflow-hidden bg-[var(--bg-elevated)] ${ratioToAspectClass(item.aspectRatio)}`}
            >
              <img
                src={toThumbnailUrl(item.thumbnailUrl || item.url)}
                alt={item.prompt}
                className="h-full w-full object-cover"
                loading="lazy"
              />
              <div className="absolute inset-0 flex items-end justify-between bg-gradient-to-t from-[var(--bg-overlay)] via-transparent to-transparent p-2.5 opacity-0 transition-opacity group-hover:opacity-100">
                <button
                  type="button"
                  onClick={(e) => {
                    e.stopPropagation();
                    onPreview(item);
                  }}
                  className="inline-flex items-center gap-1 rounded-lg bg-[var(--bg-surface)] px-2 py-1 text-[11px] font-medium text-[var(--text-primary)]"
                >
                  <Eye className="h-3 w-3" />
                  <span>放大预览</span>
                </button>
                <div className="flex items-center gap-1">
                  <button
                    type="button"
                    onClick={(e) => {
                      e.stopPropagation();
                      onReuse(item);
                    }}
                    title="一键复用参数"
                    className="rounded-lg bg-[var(--bg-surface)] p-1.5 text-[var(--text-primary)] hover:text-[var(--accent)]"
                  >
                    <Copy className="h-3.5 w-3.5" />
                  </button>
                  <button
                    type="button"
                    onClick={(e) => {
                      e.stopPropagation();
                      void downloadWithAuth(item.url, `opc-${item.id}.png`).catch(() => {
                        window.open(item.url, '_blank', 'noopener,noreferrer');
                      });
                    }}
                    title="下载原图"
                    className="rounded-lg bg-[var(--bg-surface)] p-1.5 text-[var(--text-primary)] hover:text-[var(--accent)]"
                  >
                    <Download className="h-3.5 w-3.5" />
                  </button>
                </div>
              </div>
            </div>
            <div className="p-2.5">
              <p className="line-clamp-2 text-xs leading-relaxed text-[var(--text-primary)]">
                {item.prompt || '未命名作品'}
              </p>
              <div className="mt-1.5 flex items-center justify-between gap-1 font-mono text-[10px] text-[var(--text-muted)]">
                <span className="truncate">{item.aspectRatio} · {item.loraId || item.channel}</span>
                {onDelete && (
                  <InlineDeleteConfirm
                    compact
                    title={
                      (item.batchTotal ?? 1) > 1
                        ? '仅删除此图片（保留同批其他图片）'
                        : '删除该生成图片及任务记录'
                    }
                    confirmLabel="确认删除"
                    onConfirm={() => onDelete(item)}
                  />
                )}
              </div>
              <GenerationTimingBar
                startedAt={item.startedAt ?? item.task?.started_at}
                finishedAt={item.finishedAt ?? item.task?.finished_at}
                activeDurationMs={item.task?.active_duration_ms}
                generationDurationMs={item.generationDurationMs ?? item.task?.generation_duration_ms}
                status={item.task?.status}
                variant="compact"
              />
            </div>
          </div>
        ))}
      </div>
    )}
  </section>
);
