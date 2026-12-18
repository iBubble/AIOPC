import React from 'react';
import { AlertCircle, CheckCircle2, Info, X } from 'lucide-react';

export interface FeedbackState {
  type: 'ok' | 'err' | 'warn';
  text: string;
}

interface AdminFeedbackBannerProps {
  feedback: FeedbackState | null;
  onDismiss?: () => void;
}

/** 后台操作反馈横幅（成功 / 警告 / 错误） */
export const AdminFeedbackBanner: React.FC<AdminFeedbackBannerProps> = ({ feedback, onDismiss }) => {
  if (!feedback) return null;

  const toneClass =
    feedback.type === 'ok'
      ? 'border-[var(--status-ok)] bg-[var(--status-ok-soft)] text-[var(--status-ok)]'
      : feedback.type === 'warn'
        ? 'border-[var(--status-warn)] bg-[var(--status-warn-soft)] text-[var(--status-warn)]'
        : 'border-[var(--status-err)] bg-[var(--status-err-soft)] text-[var(--status-err)]';

  const Icon = feedback.type === 'ok' ? CheckCircle2 : feedback.type === 'warn' ? Info : AlertCircle;

  return (
    <div
      role="status"
      className={`flex items-center justify-between gap-2 rounded-xl border px-3.5 py-2.5 text-xs font-medium ${toneClass}`}
    >
      <span className="inline-flex min-w-0 items-center gap-2">
        <Icon className="h-4 w-4 shrink-0" />
        <span className="break-words">{feedback.text}</span>
      </span>
      {onDismiss && (
        <button
          type="button"
          onClick={onDismiss}
          aria-label="关闭提示"
          className="rounded p-0.5 opacity-80 hover:opacity-100"
        >
          <X className="h-3.5 w-3.5" />
        </button>
      )}
    </div>
  );
};
