import React from 'react';
import { AlertTriangle, Clock, Download, Eye, Layers, Loader2, ScrollText, Wand2 } from 'lucide-react';
import { GenerationTimingBar } from '@/components/common/GenerationTimingBar';
import { toThumbnailUrl } from '@/lib/mediaUrl';
import type { EcommerceProjectEx, EcommerceSlotEx } from './EcommerceConfig';

export interface PartitionMeta {
  category: 'main' | 'detail' | 'buyer_show' | 'long_poster';
  label: string;
  desc: string;
  checkTip: string;
}

interface EcommerceCategorySectionProps {
  project: EcommerceProjectEx;
  meta: PartitionMeta;
  slots: EcommerceSlotEx[];
  resolveSlotUrl: (slot: EcommerceSlotEx) => string;
  onPreviewStandard: (slotKey: string) => void;
  onPreviewLong: (slot: EcommerceSlotEx, idx: number, url: string) => void;
  onDownloadSlot: (slot: EcommerceSlotEx, idx: number, url: string) => void;
  onOpenRegenerate: (slot: EcommerceSlotEx, url: string) => void;
}

function getSlotKey(slot: EcommerceSlotEx, cat: string, idx: number): string {
  return String(slot.slot_key || slot.key || slot.id || `${cat}_${slot.index ?? idx + 1}`);
}

/** 四类检查分区卡片：含单图下载、真 1080×auto 超长图入口及每张槽位「重绘 / 微调提示词」按钮 */
export const EcommerceCategorySection: React.FC<EcommerceCategorySectionProps> = ({
  project, meta, slots, resolveSlotUrl, onPreviewStandard, onPreviewLong, onDownloadSlot, onOpenRegenerate,
}) => {
  const isLong = meta.category === 'long_poster';
  const doneCount = slots.filter((s) => s.status === 'completed').length;
  const failCount = slots.filter((s) => s.status === 'failed').length;

  return (
    <section className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div>
          <div className="flex items-center gap-1.5 text-xs font-semibold text-[var(--text-primary)]">
            {isLong ? <ScrollText className="h-3.5 w-3.5 text-[var(--accent)]" /> : <Layers className="h-3.5 w-3.5 text-[var(--accent)]" />}
            <span>{meta.label}</span>
            {isLong && (
              <span className="rounded bg-[var(--accent-soft)] px-1.5 py-0.5 font-mono text-[10px] text-[var(--accent)]">
                1080×auto 纵向拼接
              </span>
            )}
          </div>
          <p className="mt-0.5 text-[11px] text-[var(--text-secondary)]">{meta.desc}</p>
        </div>
        <span className="rounded-md bg-[var(--bg-surface)] px-2 py-0.5 font-mono text-[11px] font-semibold text-[var(--text-primary)]">
          {doneCount}/{slots.length}
          {failCount > 0 && <em className="ml-1 not-italic text-[var(--status-err)]">({failCount} 失败)</em>}
        </span>
      </div>

      <div className="mt-2 flex items-center gap-1.5 rounded-lg bg-[var(--bg-surface)] px-2.5 py-1.5 text-[10px] text-[var(--text-muted)]">
        <AlertTriangle className="h-3 w-3 shrink-0 text-[var(--status-warn)]" />
        <span>检查要点：{meta.checkTip}</span>
      </div>

      {slots.length > 0 && (
        <div className={`mt-3 grid gap-2.5 ${isLong ? 'grid-cols-1 sm:grid-cols-2' : 'grid-cols-2 sm:grid-cols-3 md:grid-cols-4'}`}>
          {slots.map((slot, sIdx) => {
            const url = resolveSlotUrl(slot);
            const slotKey = getSlotKey(slot, meta.category, sIdx);
            const isWechat = slot.channel === 'wechat' || (isLong && !slot.channel && sIdx === 0);
            const longChannelTag = isLong ? (isWechat ? '微信暗金 · 1080×auto' : '小红书暖粉 · 1080×auto') : '';
            const slotTitle = slot.variant_label || slot.title || `${meta.label} #${sIdx + 1}`;
            const isRunning = slot.status === 'running' || slot.status === 'queued';

            return (
              <article key={slotKey} className="flex flex-col overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)]">
                {isLong && (
                  <div className="flex items-center justify-between border-b border-[var(--border-subtle)] bg-[var(--bg-input)] px-2.5 py-1.5 text-[10px]">
                    <span className="font-semibold text-[var(--text-primary)]">{longChannelTag}</span>
                    <span className="font-mono text-[var(--accent)]">超长图</span>
                  </div>
                )}

                <div className={`relative overflow-hidden bg-[var(--bg-input)] ${isLong ? 'h-56 overflow-y-auto' : meta.category === 'main' ? 'aspect-square' : 'aspect-[3/4]'}`}>
                  {url ? (
                    isLong ? (
                      <img src={url} alt={slotTitle} loading="lazy" onClick={() => onPreviewLong(slot, sIdx, url)} className="block h-auto w-full cursor-pointer" />
                    ) : (
                      <img src={toThumbnailUrl(url)} alt={slotTitle} loading="lazy" onClick={() => onPreviewStandard(slotKey)} className="h-full w-full cursor-pointer object-cover transition-transform duration-200 hover:scale-105" />
                    )
                  ) : (
                    <div className="flex h-full w-full flex-col items-center justify-center gap-1.5 p-2 text-center font-mono text-[10px]">
                      {slot.status === 'running' ? (
                        <>
                          <Loader2 className="h-4 w-4 animate-spin text-[var(--accent)]" />
                          <span className="rounded-full bg-[var(--accent-soft)] px-2 py-0.5 font-sans text-[10px] font-medium text-[var(--accent)]">
                            生成中
                          </span>
                        </>
                      ) : slot.status === 'queued' ? (
                        <>
                          <Clock className="h-4 w-4 text-[var(--status-warn)]" />
                          <span className="rounded-full border border-[var(--status-warn)] bg-[var(--status-warn-soft)] px-2 py-0.5 font-sans text-[10px] font-medium text-[var(--status-warn)]">
                            排队中
                          </span>
                        </>
                      ) : (
                        <span className="text-[var(--text-muted)]">
                          {slot.status === 'failed' ? '生成失败' : '等待提交'}
                        </span>
                      )}
                    </div>
                  )}
                </div>

                <div className="flex flex-1 flex-col justify-between gap-2 p-2.5">
                  <div>
                    <div className="truncate text-[11px] font-semibold text-[var(--text-primary)]" title={slotTitle}>
                      {slotTitle}
                    </div>
                    {(slot.error || slot.error_message) && (
                      <p className="mt-0.5 line-clamp-2 text-[10px] text-[var(--status-err)]" title={slot.error || slot.error_message}>
                        {slot.error || slot.error_message}
                      </p>
                    )}
                  </div>

                  <div className="flex flex-wrap items-center gap-1">
                    {url && (
                      <button
                        type="button"
                        onClick={() => (isLong ? onPreviewLong(slot, sIdx, url) : onPreviewStandard(slotKey))}
                        className="inline-flex flex-1 items-center justify-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-1 text-[10px] font-medium text-[var(--text-secondary)] hover:border-[var(--accent)] hover:text-[var(--text-primary)]"
                      >
                        <Eye className="h-3 w-3" />
                        <span>{isLong ? '长图预览' : '预览'}</span>
                      </button>
                    )}
                    {url && (
                      <button
                        type="button"
                        onClick={() => onDownloadSlot(slot, sIdx, url)}
                        title="下载此单张成品"
                        className="inline-flex items-center justify-center rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-1 text-[var(--text-secondary)] hover:border-[var(--accent)] hover:text-[var(--accent)]"
                      >
                        <Download className="h-3 w-3" />
                      </button>
                    )}
                    <button
                      type="button"
                      disabled={isRunning && project.status === 'running'}
                      onClick={() => onOpenRegenerate(slot, url)}
                      title="单张重绘 / 微调提示词"
                      className="inline-flex items-center justify-center gap-1 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2 py-1 text-[10px] font-medium text-[var(--accent)] hover:bg-[var(--accent)] hover:text-[var(--accent-fg)] disabled:opacity-45"
                    >
                      <Wand2 className="h-3 w-3" />
                      <span>重绘</span>
                    </button>
                  </div>
                  <GenerationTimingBar
                    startedAt={slot.started_at}
                    finishedAt={slot.finished_at}
                    generationDurationMs={slot.generation_duration_ms}
                    status={slot.status}
                    variant="compact"
                  />
                </div>
              </article>
            );
          })}
        </div>
      )}
    </section>
  );
};
