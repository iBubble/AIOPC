import React from 'react';
import { AlertCircle, CheckCircle2, Info, X } from 'lucide-react';
import type { NoticeState } from './types';

interface NoticeBannerProps {
  notice: NoticeState | null;
  onClose?: () => void;
}

const TONE_CLASS: Record<NoticeState['tone'], string> = {
  ok: 'border-[var(--status-ok)] bg-[var(--status-ok-soft)] text-[var(--status-ok)]',
  warn: 'border-[var(--status-warn)] bg-[var(--status-warn-soft)] text-[var(--status-warn)]',
  err: 'border-[var(--status-err)] bg-[var(--status-err-soft)] text-[var(--status-err)]',
  info: 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]',
};

/** 语义双主题反馈提示横幅 */
export const NoticeBanner: React.FC<NoticeBannerProps> = ({ notice, onClose }) => {
  if (!notice) return null;

  const Icon =
    notice.tone === 'ok' ? CheckCircle2 : notice.tone === 'info' ? Info : AlertCircle;

  return (
    <div
      role="status"
      className={`flex items-center justify-between gap-3 rounded-xl border px-3.5 py-2.5 text-xs font-medium ${TONE_CLASS[notice.tone]}`}
    >
      <div className="flex items-center gap-2 min-w-0">
        <Icon className="h-4 w-4 shrink-0" />
        <span className="truncate">{notice.text}</span>
      </div>
      {onClose && (
        <button
          type="button"
          onClick={onClose}
          aria-label="关闭提示"
          className="rounded p-0.5 opacity-80 transition-opacity hover:opacity-100"
        >
          <X className="h-3.5 w-3.5" />
        </button>
      )}
    </div>
  );
};
