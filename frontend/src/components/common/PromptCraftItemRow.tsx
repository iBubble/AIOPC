import React, { useState } from 'react';
import { Check, ChevronDown, ChevronUp, Plus, ShieldAlert, Sparkles } from 'lucide-react';
import type { PromptCraftItem } from '@/lib/promptCraftApi';

interface PromptCraftItemRowProps {
  item: PromptCraftItem;
  selected: boolean;
  onToggleSelect: () => void;
  onQuickInsert: (text: string, item: PromptCraftItem) => void;
}

export const PromptCraftItemRow: React.FC<PromptCraftItemRowProps> = ({
  item,
  selected,
  onToggleSelect,
  onQuickInsert,
}) => {
  const [expanded, setExpanded] = useState(false);
  const beats = Array.isArray(item.meta?.timeline_beats)
    ? (item.meta.timeline_beats as Array<{ time?: string; desc?: string }>)
    : [];
  const insight = typeof item.meta?.editorial_insight === 'string' ? item.meta.editorial_insight : '';
  const facsUnits = typeof item.meta?.f_action_units === 'string' ? item.meta.f_action_units : '';
  const hasZh = Boolean(item.prompt_zh?.trim());
  const hasEn = Boolean(item.prompt_en?.trim());
  const hasNeg = Boolean(item.negative_prompt?.trim());

  return (
    <div
      className={`rounded-xl border p-3 transition-colors ${
        selected
          ? 'border-[var(--accent)] bg-[var(--accent-soft)]'
          : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] hover:border-[var(--border-strong)]'
      }`}
    >
      <div className="flex items-start justify-between gap-2">
        <button type="button" onClick={onToggleSelect} className="flex min-w-0 flex-1 items-start gap-2 text-left">
          <span
            className={`mt-0.5 flex h-4 w-4 shrink-0 items-center justify-center rounded border text-[10px] ${
              selected
                ? 'border-[var(--accent)] bg-[var(--accent)] text-[var(--accent-fg)]'
                : 'border-[var(--border-strong)] bg-[var(--bg-surface)]'
            }`}
          >
            {selected && <Check className="h-3 w-3" />}
          </span>
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-1.5">
              <span className="text-xs font-semibold text-[var(--text-primary)]">{item.title}</span>
              {item.category && (
                <span className="rounded bg-[var(--bg-surface)] px-1.5 py-0.5 text-[10px] text-[var(--text-muted)]">
                  {item.category}
                </span>
              )}
            </div>
            {item.summary && (
              <p className="mt-1 line-clamp-2 text-[11px] leading-relaxed text-[var(--text-secondary)]">
                {item.summary}
              </p>
            )}
          </div>
        </button>

        <div className="flex shrink-0 flex-wrap items-center gap-1">
          {hasZh && (
            <button
              type="button"
              onClick={() => onQuickInsert(item.prompt_zh, item)}
              className="inline-flex items-center gap-1 rounded-lg bg-[var(--accent)] px-2.5 py-1 text-[11px] font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
            >
              <Plus className="h-3 w-3" />
              <span>插中文</span>
            </button>
          )}
          {hasEn && (
            <button
              type="button"
              onClick={() => onQuickInsert(item.prompt_en, item)}
              className="rounded-lg border border-[var(--accent-border)] bg-[var(--bg-surface)] px-2 py-1 text-[11px] font-medium text-[var(--accent)] hover:bg-[var(--accent-soft)]"
            >
              插EN
            </button>
          )}
          {hasNeg && (
            <button
              type="button"
              title="插入负面约束"
              onClick={() => onQuickInsert(`负面约束：${item.negative_prompt}`, item)}
              className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-1 text-[var(--text-muted)] hover:text-[var(--status-warn)]"
            >
              <ShieldAlert className="h-3.5 w-3.5" />
            </button>
          )}
          <button
            type="button"
            onClick={() => setExpanded((v) => !v)}
            className="rounded-lg p-1 text-[var(--text-muted)] hover:text-[var(--text-primary)]"
            title={expanded ? '收起完整提示词' : '展开完整提示词与表演节拍'}
          >
            {expanded ? <ChevronUp className="h-3.5 w-3.5" /> : <ChevronDown className="h-3.5 w-3.5" />}
          </button>
        </div>
      </div>

      {!expanded && (hasZh || hasEn) && (
        <p className="mt-1.5 line-clamp-2 rounded-lg bg-[var(--bg-surface)] px-2.5 py-1.5 text-[11px] text-[var(--text-secondary)]">
          {item.prompt_zh || item.prompt_en}
        </p>
      )}

      {expanded && (
        <div className="mt-2 space-y-2 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-2.5 text-[11px]">
          {insight && (
            <div className="flex items-start gap-1.5 text-[var(--accent)]">
              <Sparkles className="mt-0.5 h-3 w-3 shrink-0" />
              <span>编辑洞察：{insight}</span>
            </div>
          )}
          {beats.length > 0 && (
            <div className="space-y-1">
              {beats.map((b, i) => (
                <div key={i} className="flex gap-2">
                  <span className="shrink-0 font-mono font-semibold text-[var(--accent)]">{b.time}</span>
                  <span className="text-[var(--text-secondary)]">{b.desc}</span>
                </div>
              ))}
            </div>
          )}
          {hasZh && <pre className="whitespace-pre-wrap font-sans text-[var(--text-primary)]">{item.prompt_zh}</pre>}
          {facsUnits && <p className="text-[10px] text-[var(--accent)]">FACS 肌肉要点：{facsUnits}</p>}
          {hasEn && <p className="font-mono text-[10px] text-[var(--text-muted)]">{item.prompt_en}</p>}
          {hasNeg && <p className="text-[10px] text-[var(--status-warn)]">禁止/负面约束：{item.negative_prompt}</p>}
        </div>
      )}
    </div>
  );
};
