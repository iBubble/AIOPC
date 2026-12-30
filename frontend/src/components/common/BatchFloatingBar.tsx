import React from 'react';
import { Loader2, X } from 'lucide-react';

export type BatchActionTone = 'primary' | 'secondary' | 'success' | 'warning' | 'danger';

export interface BatchFloatingAction {
  id: string;
  label: string;
  icon?: React.ReactNode;
  tone?: BatchActionTone;
  loading?: boolean;
  disabled?: boolean;
  onClick: () => void;
}

interface BatchFloatingBarProps {
  selectedCount: number;
  summaryText?: string;
  actions: BatchFloatingAction[];
  onClear: () => void;
  busy?: boolean;
}

const TONE_CLASS_MAP: Record<BatchActionTone, string> = {
  primary: 'bg-[var(--accent)] text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]',
  secondary:
    'border border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-primary)] hover:border-[var(--accent)] hover:text-[var(--accent)]',
  success:
    'border border-[var(--status-ok)] bg-[var(--status-ok-soft)] text-[var(--status-ok)] hover:opacity-90',
  warning:
    'border border-[var(--status-warn)] bg-[var(--status-warn-soft)] text-[var(--status-warn)] hover:opacity-90',
  danger: 'bg-[var(--status-err)] text-[var(--accent-fg)] hover:opacity-90',
};

/** 通用吸底多选批量操作浮动栏 */
export const BatchFloatingBar: React.FC<BatchFloatingBarProps> = ({
  selectedCount,
  summaryText,
  actions,
  onClear,
  busy = false,
}) => {
  if (selectedCount <= 0) return null;

  return (
    <div className="sticky bottom-4 z-30 mx-auto max-w-4xl">
      <div
        className="studio-card flex flex-wrap items-center justify-between gap-3 rounded-2xl border-[var(--accent-border)] px-4 py-3"
        style={{ boxShadow: 'var(--shadow-popover)' }}
      >
        <div className="flex flex-wrap items-center gap-2 text-xs font-medium text-[var(--text-primary)]">
          <span className="inline-flex h-6 min-w-6 items-center justify-center rounded-full bg-[var(--accent)] px-1.5 font-mono text-[11px] font-semibold text-[var(--accent-fg)]">
            {selectedCount}
          </span>
          <span>项已选中</span>
          {summaryText && (
            <span className="rounded-md bg-[var(--bg-elevated)] px-2 py-0.5 font-mono text-[11px] text-[var(--text-secondary)]">
              {summaryText}
            </span>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {actions.map((act) => {
            const tone = act.tone ?? 'secondary';
            return (
              <button
                key={act.id}
                type="button"
                disabled={busy || act.disabled || act.loading}
                onClick={act.onClick}
                className={`inline-flex items-center gap-1.5 rounded-xl px-3.5 py-1.5 text-xs font-semibold transition-colors disabled:opacity-50 ${TONE_CLASS_MAP[tone]}`}
              >
                {act.loading ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : act.icon}
                <span>{act.label}</span>
              </button>
            );
          })}
          <button
            type="button"
            disabled={busy}
            onClick={onClear}
            className="inline-flex items-center gap-1 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)] disabled:opacity-50"
          >
            <X className="h-3.5 w-3.5" />
            <span>清空选择</span>
          </button>
        </div>
      </div>
    </div>
  );
};
