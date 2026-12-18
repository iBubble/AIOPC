import React from 'react';
import { X } from 'lucide-react';
import { useEscapeKey } from '@/lib/useEscapeKey';

interface AdminModalProps {
  open: boolean;
  title: string;
  eyebrow?: string;
  subtitle?: string;
  maxWidthClass?: string;
  onClose: () => void;
  children: React.ReactNode;
}

/**
 * 后台管理统一模态框壳层（Obsidian & Alabaster Studio 双主题适配，支持 ESC 与遮罩关闭）
 */
export const AdminModal: React.FC<AdminModalProps> = ({
  open,
  title,
  eyebrow,
  subtitle,
  maxWidthClass = 'max-w-lg',
  onClose,
  children,
}) => {
  useEscapeKey(open, onClose);

  if (!open) return null;

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label={title}
      className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] px-4 py-6 backdrop-blur-[2px]"
      onMouseDown={(ev) => {
        if (ev.target === ev.currentTarget) onClose();
      }}
    >
      <div
        className={`flex max-h-[90vh] w-full flex-col rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] shadow-[var(--shadow-popover)] ${maxWidthClass}`}
      >
        <div className="flex items-start justify-between gap-3 border-b border-[var(--border-subtle)] px-6 py-4">
          <div className="min-w-0">
            {eyebrow && (
              <div className="font-mono text-[11px] font-semibold tracking-wider text-[var(--accent)] uppercase">
                {eyebrow}
              </div>
            )}
            <h2 className="mt-0.5 text-base font-semibold text-[var(--text-primary)]">{title}</h2>
            {subtitle && (
              <p className="mt-1 text-xs leading-relaxed text-[var(--text-secondary)]">{subtitle}</p>
            )}
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="关闭弹窗"
            className="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-lg text-[var(--text-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)] transition-colors"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="overflow-y-auto px-6 py-5">{children}</div>
      </div>
    </div>
  );
};
