import React from 'react';
import { AlertTriangle, Loader2, X } from 'lucide-react';
import { useEscapeKey } from '@/lib/useEscapeKey';

export interface BatchConfirmCheckboxOption {
  label: string;
  hint?: string;
  checked: boolean;
  onChange: (checked: boolean) => void;
}

export interface BatchConfirmNoteOption {
  label: string;
  placeholder?: string;
  value: string;
  onChange: (value: string) => void;
}

interface BatchConfirmModalProps {
  open: boolean;
  title: string;
  description: string;
  tone?: 'danger' | 'warning' | 'primary';
  itemLabels: string[];
  confirmLabel: string;
  loading?: boolean;
  checkbox?: BatchConfirmCheckboxOption;
  noteInput?: BatchConfirmNoteOption;
  onConfirm: () => void;
  onClose: () => void;
}

/** 通用批量操作二次确认弹窗（支持 Escape 关闭、受影响项预览、强删勾选项与备注输入） */
export const BatchConfirmModal: React.FC<BatchConfirmModalProps> = ({
  open,
  title,
  description,
  tone = 'danger',
  itemLabels,
  confirmLabel,
  loading = false,
  checkbox,
  noteInput,
  onConfirm,
  onClose,
}) => {
  useEscapeKey(open && !loading, onClose);
  if (!open) return null;

  const iconToneClass =
    tone === 'danger'
      ? 'bg-[var(--status-err-soft)] text-[var(--status-err)]'
      : tone === 'warning'
        ? 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]'
        : 'bg-[var(--accent-soft)] text-[var(--accent)]';

  const confirmToneClass =
    tone === 'danger'
      ? 'bg-[var(--status-err)] text-[var(--accent-fg)] hover:opacity-90'
      : tone === 'warning'
        ? 'bg-[var(--status-warn)] text-[var(--accent-fg)] hover:opacity-90'
        : 'bg-[var(--accent)] text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]';

  const previewLabels = itemLabels.slice(0, 6);
  const restCount = Math.max(0, itemLabels.length - previewLabels.length);

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] p-4 backdrop-blur-[2px]"
      onClick={() => !loading && onClose()}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-label={title}
        onClick={(e) => e.stopPropagation()}
        className="studio-card w-full max-w-md space-y-4 rounded-2xl p-5"
        style={{ boxShadow: 'var(--shadow-popover)' }}
      >
        <div className="flex items-start justify-between gap-3">
          <div className="flex items-center gap-2.5">
            <span className={`flex h-9 w-9 shrink-0 items-center justify-center rounded-xl ${iconToneClass}`}>
              <AlertTriangle className="h-4 w-4" />
            </span>
            <div>
              <h3 className="text-sm font-semibold text-[var(--text-primary)]">{title}</h3>
              <p className="mt-0.5 text-[11px] text-[var(--text-muted)]">{description}</p>
            </div>
          </div>
          <button
            type="button"
            disabled={loading}
            onClick={onClose}
            aria-label="关闭确认弹窗"
            className="rounded-lg p-1 text-[var(--text-muted)] hover:bg-[var(--bg-hover)]"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        {previewLabels.length > 0 && (
          <div className="space-y-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-2.5 text-xs">
            <div className="text-[11px] font-medium text-[var(--text-secondary)]">
              涉及对象（共 {itemLabels.length} 项）：
            </div>
            <ul className="space-y-1 text-[11px] text-[var(--text-primary)]">
              {previewLabels.map((lbl, idx) => (
                <li key={`${idx}_${lbl}`} className="truncate font-mono">
                  · {lbl}
                </li>
              ))}
              {restCount > 0 && (
                <li className="text-[var(--text-muted)]">… 及其他 {restCount} 项</li>
              )}
            </ul>
          </div>
        )}

        {checkbox && (
          <label className="flex cursor-pointer items-start gap-2.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3 text-xs">
            <input
              type="checkbox"
              checked={checkbox.checked}
              disabled={loading}
              onChange={(e) => checkbox.onChange(e.target.checked)}
              className="mt-0.5 h-4 w-4 rounded border-[var(--border-strong)] accent-[var(--status-err)]"
            />
            <span className="space-y-0.5">
              <span className="block font-medium text-[var(--text-primary)]">{checkbox.label}</span>
              {checkbox.hint && (
                <span className="block text-[11px] text-[var(--text-muted)]">{checkbox.hint}</span>
              )}
            </span>
          </label>
        )}

        {noteInput && (
          <div className="space-y-1.5">
            <label className="block text-xs font-medium text-[var(--text-secondary)]">{noteInput.label}</label>
            <textarea
              rows={2}
              value={noteInput.value}
              disabled={loading}
              onChange={(e) => noteInput.onChange(e.target.value)}
              placeholder={noteInput.placeholder || '可选备注说明...'}
              className="studio-input w-full rounded-xl px-3 py-2 text-xs"
            />
          </div>
        )}

        <div className="flex justify-end gap-2">
          <button
            type="button"
            disabled={loading}
            onClick={onClose}
            className="rounded-lg border border-[var(--border-subtle)] px-3.5 py-1.5 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)] disabled:opacity-50"
          >
            取消
          </button>
          <button
            type="button"
            disabled={loading}
            onClick={onConfirm}
            className={`inline-flex items-center gap-1.5 rounded-lg px-4 py-1.5 text-xs font-semibold disabled:opacity-50 ${confirmToneClass}`}
          >
            {loading && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
            <span>{confirmLabel}</span>
          </button>
        </div>
      </div>
    </div>
  );
};
