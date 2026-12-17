import React, { useEffect, useState } from 'react';
import { ArrowRight, CheckCircle2, Eye, X, XCircle } from 'lucide-react';
import type { TaskStatus } from '@/types/api';

export interface TaskToastItem {
  id: string;
  taskId: string;
  status: TaskStatus;
  moduleLabel: string;
  title: string;
  route: string;
  detail?: string;
}

interface GlobalTaskToastsProps {
  toasts: TaskToastItem[];
  onNavigate: (toast: TaskToastItem) => void;
  onDismiss: (id: string) => void;
}

const SingleToastCard: React.FC<{
  toast: TaskToastItem;
  onNavigate: () => void;
  onDismiss: () => void;
}> = ({ toast, onNavigate, onDismiss }) => {
  const [hovered, setHovered] = useState(false);

  useEffect(() => {
    if (hovered) return;
    const timer = window.setTimeout(onDismiss, 8000);
    return () => window.clearTimeout(timer);
  }, [hovered, onDismiss]);

  const isFailed = toast.status === 'failed';
  const isReview = toast.status === 'pending_review';
  const toneColor = isFailed ? 'var(--status-err)' : isReview ? 'var(--status-warn)' : 'var(--status-ok)';
  const toneBg = isFailed ? 'var(--status-err-soft)' : isReview ? 'var(--status-warn-soft)' : 'var(--status-ok-soft)';
  const statusHeading = isFailed ? '任务执行失败' : isReview ? '成片待人工验收' : '任务新完成';
  const Icon = isFailed ? XCircle : isReview ? Eye : CheckCircle2;

  return (
    <div
      role="status"
      onMouseEnter={() => setHovered(true)}
      onMouseLeave={() => setHovered(false)}
      className="pointer-events-auto studio-card overflow-hidden rounded-2xl border p-3.5 shadow-[var(--shadow-popover)]"
      style={{ borderColor: toneColor }}
    >
      <div className="flex items-start gap-2.5">
        <span
          className="mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-xl"
          style={{ backgroundColor: toneBg, color: toneColor }}
        >
          <Icon className="h-4 w-4" />
        </span>

        <div className="min-w-0 flex-1">
          <div className="flex items-center justify-between gap-2">
            <div className="flex min-w-0 items-center gap-1.5">
              <span className="text-xs font-semibold" style={{ color: toneColor }}>
                {statusHeading}
              </span>
              <span className="truncate rounded bg-[var(--bg-elevated)] px-1.5 py-0.5 text-[10px] font-medium text-[var(--text-secondary)]">
                {toast.moduleLabel}
              </span>
            </div>
            <button
              type="button"
              onClick={onDismiss}
              aria-label="关闭通知"
              className="rounded-md p-0.5 text-[var(--text-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
            >
              <X className="h-3.5 w-3.5" />
            </button>
          </div>

          <p className="mt-1 truncate text-xs font-medium text-[var(--text-primary)]" title={toast.title}>
            {toast.title}
          </p>
          {toast.detail && (
            <p className="mt-0.5 line-clamp-2 text-[11px] text-[var(--text-secondary)]">{toast.detail}</p>
          )}

          <div className="mt-2.5 flex items-center justify-end">
            <button
              type="button"
              onClick={onNavigate}
              className="inline-flex items-center gap-1 rounded-lg bg-[var(--accent)] px-2.5 py-1 text-[11px] font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
            >
              <span>立即查看</span>
              <ArrowRight className="h-3 w-3" />
            </button>
          </div>
        </div>
      </div>
    </div>
  );
};

/** 右下角非侵入区全局任务完成 Toast 提示栈（最多同屏 2 条，8 秒自动消失，悬停保活，避让顶部 Tab 与右侧悬浮球） */
export const GlobalTaskToasts: React.FC<GlobalTaskToastsProps> = ({ toasts, onNavigate, onDismiss }) => {
  const visibleToasts = toasts.slice(0, 2);
  if (visibleToasts.length === 0) return null;
  return (
    <div
      aria-live="polite"
      className="pointer-events-none fixed bottom-5 right-16 z-[70] flex w-[min(24rem,calc(100vw-5rem))] flex-col gap-2.5"
    >
      {visibleToasts.map((t) => (
        <SingleToastCard
          key={t.id}
          toast={t}
          onNavigate={() => onNavigate(t)}
          onDismiss={() => onDismiss(t.id)}
        />
      ))}
    </div>
  );
};
