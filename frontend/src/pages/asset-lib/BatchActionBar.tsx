import React from 'react';
import { Archive, Loader2, X } from 'lucide-react';

interface BatchActionBarProps {
  selectedCount: number;
  packing: boolean;
  onBatchZip: () => void;
  onClear: () => void;
}

/** 多选吸底批量操作栏（支持批量流式打包 ZIP 下载与一键清空选择） */
export const BatchActionBar: React.FC<BatchActionBarProps> = ({
  selectedCount,
  packing,
  onBatchZip,
  onClear,
}) => {
  if (selectedCount <= 0) return null;

  return (
    <div className="sticky bottom-4 z-30 mx-auto max-w-2xl">
      <div
        className="studio-card flex flex-wrap items-center justify-between gap-3 rounded-2xl border-[var(--accent-border)] px-4 py-3"
        style={{ boxShadow: 'var(--shadow-popover)' }}
      >
        <div className="flex items-center gap-2 text-xs font-medium text-[var(--text-primary)]">
          <span className="inline-flex h-6 min-w-6 items-center justify-center rounded-full bg-[var(--accent)] px-1.5 font-mono text-[11px] font-semibold text-[var(--accent-fg)]">
            {selectedCount}
          </span>
          <span>项素材已选中</span>
        </div>

        <div className="flex items-center gap-2">
          <button
            type="button"
            disabled={packing}
            onClick={onBatchZip}
            className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-1.5 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-60"
          >
            {packing ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Archive className="h-3.5 w-3.5" />}
            <span>{packing ? '正在流式打包 ZIP...' : '批量打包 ZIP 下载'}</span>
          </button>
          <button
            type="button"
            onClick={onClear}
            className="inline-flex items-center gap-1 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
          >
            <X className="h-3.5 w-3.5" /> 清空选择
          </button>
        </div>
      </div>
    </div>
  );
};
