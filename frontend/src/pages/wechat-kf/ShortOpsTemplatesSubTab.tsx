import React from 'react';
import { ArrowUpRight, Check, Sparkles } from 'lucide-react';
import type { OpsTemplate } from './types';

interface ShortOpsTemplatesSubTabProps {
  templates: OpsTemplate[];
  selectedTemplateId: string;
  onUseTemplate: (templateId: string) => void;
}

/** 短视频运营 2.3：8 套 9:16 竖屏运营模板卡片展示与一键选用跳转 */
export const ShortOpsTemplatesSubTab: React.FC<ShortOpsTemplatesSubTabProps> = ({
  templates, selectedTemplateId, onUseTemplate,
}) => (
  <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
    {templates.map((tpl, idx) => {
      const tplKey = tpl.id || tpl.code || `tpl_${idx}`;
      const active = tplKey === selectedTemplateId;
      const tagLabel = tpl.badge || tpl.category || '竖屏';
      const fps = tpl.target_fps ?? 30;
      const highlights = tpl.highlights?.length ? tpl.highlights : [tagLabel, tpl.base_preset || '9:16 动效'];

      return (
        <article
          key={tplKey}
          className={`studio-card flex flex-col justify-between rounded-2xl p-4 transition-colors ${active ? 'border-[var(--accent)]' : ''}`}
        >
          <div>
            <div className="mb-3 flex aspect-[9/12] flex-col justify-between rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
              <div className="flex items-center justify-between">
                <span className="rounded bg-[var(--accent-soft)] px-1.5 py-0.5 font-mono text-[10px] font-semibold text-[var(--accent)]">
                  #{String(idx + 1).padStart(2, '0')} · {tpl.aspect_ratio || '9:16'}
                </span>
                <span className="font-mono text-[10px] text-[var(--text-muted)]">{fps}fps</span>
              </div>
              <div className="space-y-1.5">
                <div className="h-2 w-3/4 rounded-full bg-[var(--accent-border)]" />
                <div className="h-1.5 w-1/2 rounded-full bg-[var(--border-strong)]" />
              </div>
              <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-1.5">
                <div className="text-[10px] font-semibold text-[var(--text-primary)]">{tpl.name}</div>
                <div className="text-[10px] text-[var(--text-muted)]">{tagLabel}</div>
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
