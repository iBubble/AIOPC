import React, { useEffect, useState } from 'react';
import { Loader2, Trash2 } from 'lucide-react';

interface InlineDeleteConfirmProps {
  /** 触发二次确认后的真实删除异步回调 */
  onConfirm: () => Promise<void> | void;
  /** 图标按钮提示文案 */
  title?: string;
  /** 可选按钮文字（不传则仅渲染垃圾桶图标） */
  label?: string;
  /** 确认态文案 */
  confirmLabel?: string;
  /** 紧凑模式（卡片角落/侧栏行使用） */
  compact?: boolean;
  /** 外层按钮自定义类名 */
  className?: string;
  /** 是否禁用 */
  disabled?: boolean;
}

/**
 * 全站统一双主题内联二次确认删除控件（严禁使用 window.confirm 阻塞交互）
 * 首次点击展开「确认删除 / 取消」胶囊，6 秒未操作自动收起，防误删。
 */
export const InlineDeleteConfirm: React.FC<InlineDeleteConfirmProps> = ({
  onConfirm,
  title = '删除',
  label,
  confirmLabel = '确认删除',
  compact = false,
  className = '',
  disabled = false,
}) => {
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!confirming || busy) return;
    const timer = window.setTimeout(() => setConfirming(false), 6000);
    return () => window.clearTimeout(timer);
  }, [confirming, busy]);

  if (confirming) {
    return (
      <span
        onClick={(e) => e.stopPropagation()}
        className="inline-flex items-center gap-1 rounded-lg border border-[var(--status-err)] bg-[var(--status-err-soft)] px-1.5 py-0.5"
      >
        <button
          type="button"
          disabled={busy}
          onClick={async (e) => {
            e.stopPropagation();
            if (busy) return;
            setBusy(true);
            try {
              await onConfirm();
              setConfirming(false);
            } finally {
              setBusy(false);
            }
          }}
          className="inline-flex items-center gap-1 rounded-md bg-[var(--status-err)] px-2 py-0.5 text-[11px] font-semibold text-[var(--accent-fg)] hover:opacity-90 disabled:opacity-50"
        >
          {busy && <Loader2 className="h-3 w-3 animate-spin" />}
          <span>{busy ? '删除中...' : confirmLabel}</span>
        </button>
        <button
          type="button"
          disabled={busy}
          onClick={(e) => {
            e.stopPropagation();
            setConfirming(false);
          }}
          className="rounded-md px-1.5 py-0.5 text-[11px] font-medium text-[var(--text-secondary)] hover:text-[var(--text-primary)] disabled:opacity-50"
        >
          取消
        </button>
      </span>
    );
  }

  return (
    <button
      type="button"
      disabled={disabled || busy}
      title={title}
      aria-label={title}
      onClick={(e) => {
        e.stopPropagation();
        setConfirming(true);
      }}
      className={
        className ||
        (compact
          ? 'inline-flex items-center gap-1 rounded-md p-1 text-[var(--text-muted)] transition-colors hover:bg-[var(--status-err-soft)] hover:text-[var(--status-err)] disabled:opacity-45'
          : 'inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-xs font-medium text-[var(--text-secondary)] transition-colors hover:border-[var(--status-err)] hover:bg-[var(--status-err-soft)] hover:text-[var(--status-err)] disabled:opacity-45')
      }
    >
      <Trash2 className="h-3.5 w-3.5" />
      {label && <span>{label}</span>}
    </button>
  );
};
