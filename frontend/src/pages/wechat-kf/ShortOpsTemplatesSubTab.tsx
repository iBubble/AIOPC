import React, { useState } from 'react';
import { ArrowUpRight, Check, Sparkles } from 'lucide-react';
import { toThumbnailUrl } from '@/lib/mediaUrl';
import type { OpsTemplate } from './types';

interface ShortOpsTemplatesSubTabProps {
  templates: OpsTemplate[];
  selectedTemplateId: string;
  onUseTemplate: (templateId: string) => void;
}

function resolveOpsPreviewSrc(tpl: OpsTemplate, tplKey: string): string {
  const raw = (tpl.preview_url || tpl.preview_image || '').trim();
  if (raw) {
    const normalized = /^(https?:|data:|blob:|\/)/i.test(raw) ? raw : `/${raw}`;
    return toThumbnailUrl(normalized);
  }
  return toThumbnailUrl(`/output/short_ops/${tplKey}.png`);
}

/** 短视频运营 2.3：8 套 9:16 竖屏运营模板卡片展示与一键选用跳转 */
export const ShortOpsTemplatesSubTab: React.FC<ShortOpsTemplatesSubTabProps> = ({
  templates, selectedTemplateId, onUseTemplate,
}) => {
  const [brokenCovers, setBrokenCovers] = useState<Record<string, boolean>>({});

  return (
    <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
      {templates.map((tpl, idx) => {
        const tplKey = tpl.id || tpl.code || `tpl_${idx}`;
        const active = tplKey === selectedTemplateId;
        const tagLabel = tpl.badge || tpl.category || '竖屏';
        const fps = tpl.target_fps ?? 30;
        const highlights = tpl.highlights?.length ? tpl.highlights : [tagLabel, tpl.base_preset || '9:16 动效'];
        const coverSrc = resolveOpsPreviewSrc(tpl, tplKey);
        const showCover = Boolean(coverSrc) && !brokenCovers[tplKey];

        return (
          <article
            key={tplKey}
            className={`studio-card flex flex-col justify-between rounded-2xl p-4 transition-colors ${active ? 'border-[var(--accent)]' : ''}`}
          >
            <div>
              <div className="relative mb-3 aspect-[9/16] overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)]">
                {showCover ? (
                  <img
                    src={coverSrc}
                    alt={`${tpl.name} 模板封面`}
                    loading="lazy"
                    className="h-full w-full object-cover"
                    onError={() => setBrokenCovers((prev) => ({ ...prev, [tplKey]: true }))}
                  />
                ) : (
                  <div className="flex h-full flex-col justify-end p-3">
                    <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-2">
                      <div className="text-xs font-semibold text-[var(--text-primary)]">{tpl.name}</div>
                      <div className="mt-0.5 text-[10px] text-[var(--text-muted)]">{tagLabel}</div>
                    </div>
                  </div>
                )}
                <div className="pointer-events-none absolute inset-x-2 top-2 flex items-center justify-between gap-1">
                  <span className="rounded-md border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-1.5 py-0.5 font-mono text-[10px] font-semibold text-[var(--text-primary)]">
                    #{String(idx + 1).padStart(2, '0')} · {tpl.aspect_ratio || '9:16'}
                  </span>
                  <span className="rounded-md border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-1.5 py-0.5 font-mono text-[10px] text-[var(--text-secondary)]">
                    {fps}fps
                  </span>
                </div>
              </div>

              <div className="flex items-center justify-between gap-2">
                <h4 className="text-sm font-semibold text-[var(--text-primary)]">{tpl.name}</h4>
                <span className="rounded bg-[var(--bg-elevated)] px-1.5 py-0.5 text-[10px] text-[var(--text-secondary)]">{tagLabel}</span>
              </div>
              <p className="mt-1.5 text-xs leading-relaxed text-[var(--text-secondary)]">{tpl.description}</p>

              <div className="mt-2.5 flex flex-wrap gap-1">
                {highlights.map((h) => (
                  <span key={h} className="inline-flex items-center gap-0.5 rounded bg-[var(--bg-input)] px-1.5 py-0.5 text-[10px] text-[var(--text-muted)]">
                    <Sparkles className="h-2.5 w-2.5 text-[var(--accent)]" />{h}
                  </span>
                ))}
              </div>
            </div>

            <button
              type="button"
              onClick={() => onUseTemplate(tplKey)}
              className={`mt-4 inline-flex w-full items-center justify-center gap-1.5 rounded-xl px-3 py-2 text-xs font-medium transition-colors ${
                active
                  ? 'bg-[var(--accent)] text-[var(--accent-fg)]'
                  : 'border border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)] hover:bg-[var(--accent)] hover:text-[var(--accent-fg)]'
              }`}
            >
              {active ? <Check className="h-3.5 w-3.5" /> : <ArrowUpRight className="h-3.5 w-3.5" />}
              <span>{active ? '已选用 · 前往制作' : '一键选用并制作'}</span>
            </button>
          </article>
        );
      })}
    </div>
  );
};
