import React from 'react';
import { ArrowLeftRight, Check, CheckSquare, Square, SquareMinus, X } from 'lucide-react';

interface BatchSelectionToolbarProps {
  totalCount: number;
  selectedCount: number;
  allSelected: boolean;
  someSelected: boolean;
  onToggleAll: () => void;
  onInvert: () => void;
  onClear: () => void;
  extraHint?: string;
  disabled?: boolean;
}

/** 通用批量选择工具条（当页全选/取消全选、反选、已选计数与 Shift 连选提示） */
export const BatchSelectionToolbar: React.FC<BatchSelectionToolbarProps> = ({
  totalCount,
  selectedCount,
  allSelected,
  someSelected,
  onToggleAll,
  onInvert,
  onClear,
  extraHint = '按住 Shift 可区间连选',
  disabled = false,
}) => {
  const empty = totalCount === 0;
  const ToggleIcon = allSelected ? CheckSquare : someSelected ? SquareMinus : Square;

  return (
    <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-xs">
      <div className="flex flex-wrap items-center gap-2">
        <button
          type="button"
          disabled={disabled || empty}
          onClick={onToggleAll}
          className={`inline-flex items-center gap-1.5 rounded-lg border px-2.5 py-1 font-medium transition-colors disabled:opacity-50 ${
            allSelected || someSelected
              ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
              : 'border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-primary)] hover:border-[var(--accent)]'
          }`}
        >
          <ToggleIcon className="h-3.5 w-3.5" />
          <span>{allSelected ? '取消全选' : '当页全选'}</span>
        </button>

        <button
          type="button"
          disabled={disabled || empty}
          onClick={onInvert}
          className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1 text-[var(--text-secondary)] hover:text-[var(--text-primary)] disabled:opacity-50"
        >
          <ArrowLeftRight className="h-3 w-3" />
          <span>反选</span>
        </button>

        <span className="font-mono text-[11px] text-[var(--text-secondary)]">
          已选 <strong className="text-[var(--text-primary)]">{selectedCount}</strong> / {totalCount} 项
        </span>

        {selectedCount > 0 && (
          <button
            type="button"
            disabled={disabled}
            onClick={onClear}
            className="inline-flex items-center gap-0.5 rounded-lg px-2 py-1 text-[11px] text-[var(--text-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)] disabled:opacity-50"
          >
            <X className="h-3 w-3" />
            <span>清空</span>
          </button>
        )}
      </div>

      {extraHint && (
        <span className="hidden text-[11px] text-[var(--text-muted)] sm:inline">{extraHint}</span>
      )}
    </div>
  );
};

interface BatchSelectCheckboxProps {
  checked: boolean;
  label: string;
  onToggle: (shiftKey: boolean) => void;
  className?: string;
}

/** 统一卡片批量选择复选框按钮（支持 Shift 区间连选且对比度清晰） */
export const BatchSelectCheckbox: React.FC<BatchSelectCheckboxProps> = ({
  checked,
  label,
  onToggle,
  className = '',
}) => (
  <button
    type="button"
    role="checkbox"
    aria-checked={checked}
    aria-label={label}
    title={`${label}（按住 Shift 点击可区间连选）`}
    onClick={(e) => {
      e.stopPropagation();
      onToggle(e.shiftKey);
    }}
    className={`inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-lg border transition-all ${
      checked
        ? 'border-[var(--accent)] bg-[var(--accent)] text-[var(--accent-fg)] shadow-sm'
        : 'border-[var(--border-strong)] bg-[var(--bg-surface)]/90 text-transparent hover:border-[var(--accent)]'
    } ${className}`}
  >
    <Check className="h-3.5 w-3.5 stroke-[2.75]" />
  </button>
);
