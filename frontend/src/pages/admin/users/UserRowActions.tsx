import React, { useEffect, useState } from 'react';
import { Edit3, KeyRound, Loader2, LogOut, Power } from 'lucide-react';
import type { AdminUserItem } from '../api/coreApi';

interface UserRowActionsProps {
  user: AdminUserItem;
  canManage: boolean;
  onEdit: (user: AdminUserItem) => void;
  onResetPassword: (user: AdminUserItem) => void;
  onToggleStatus: (user: AdminUserItem) => Promise<void>;
  onKick: (user: AdminUserItem) => Promise<void>;
}

/** 用户行操作列：支持编辑角色、重置密码及内联二次确认启停/强制踢下线 */
export const UserRowActions: React.FC<UserRowActionsProps> = ({
  user,
  canManage,
  onEdit,
  onResetPassword,
  onToggleStatus,
  onKick,
}) => {
  const [confirmKind, setConfirmKind] = useState<'status' | 'kick' | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!confirmKind || busy) return;
    const timer = window.setTimeout(() => setConfirmKind(null), 6000);
    return () => window.clearTimeout(timer);
  }, [confirmKind, busy]);

  if (!canManage) {
    return <span className="text-[11px] text-[var(--text-muted)]">仅只读</span>;
  }

  const isActive = (user.status || 'active').toLowerCase() === 'active';

  if (confirmKind) {
    const isStatus = confirmKind === 'status';
    const confirmText = isStatus ? (isActive ? '确认停用' : '确认启用') : '确认踢下线';
    return (
      <div className="inline-flex items-center gap-1 rounded-lg border border-[var(--status-warn)] bg-[var(--status-warn-soft)] px-2 py-1">
        <button
          type="button"
          disabled={busy}
          onClick={async () => {
            setBusy(true);
            try {
              if (isStatus) await onToggleStatus(user);
              else await onKick(user);
              setConfirmKind(null);
            } finally {
              setBusy(false);
            }
          }}
          className="inline-flex items-center gap-1 rounded-md bg-[var(--status-warn)] px-2 py-0.5 text-[11px] font-semibold text-[var(--accent-fg)] hover:opacity-90 disabled:opacity-50"
        >
          {busy && <Loader2 className="h-3 w-3 animate-spin" />}
          <span>{confirmText}</span>
        </button>
        <button
          type="button"
          disabled={busy}
          onClick={() => setConfirmKind(null)}
          className="px-1.5 py-0.5 text-[11px] font-medium text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
        >
          取消
        </button>
      </div>
    );
  }

  return (
    <div className="inline-flex flex-wrap items-center justify-end gap-1.5">
      <button
        type="button"
        onClick={() => onEdit(user)}
        title="编辑资料与分配角色"
        className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-1 text-[11px] font-medium text-[var(--text-primary)] hover:border-[var(--accent-border)] hover:text-[var(--accent)] transition-colors"
      >
        <Edit3 className="h-3 w-3" />
        <span>编辑</span>
      </button>
      <button
        type="button"
        onClick={() => onResetPassword(user)}
        title="重置密码并踢出全端会话"
        className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-1 text-[11px] font-medium text-[var(--text-secondary)] hover:border-[var(--border-strong)] hover:text-[var(--text-primary)] transition-colors"
      >
        <KeyRound className="h-3 w-3" />
        <span>改密</span>
      </button>
      <button
        type="button"
        onClick={() => setConfirmKind('status')}
        title={isActive ? '停用该账号' : '重新启用该账号'}
        className={`inline-flex items-center gap-1 rounded-lg border px-2 py-1 text-[11px] font-medium transition-colors ${
          isActive
            ? 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--status-warn)] hover:border-[var(--status-warn)] hover:bg-[var(--status-warn-soft)]'
            : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--status-ok)] hover:border-[var(--status-ok)] hover:bg-[var(--status-ok-soft)]'
        }`}
      >
        <Power className="h-3 w-3" />
        <span>{isActive ? '停用' : '启用'}</span>
      </button>
      <button
        type="button"
        onClick={() => setConfirmKind('kick')}
        title="强制踢出该用户全端在线会话"
        className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-1 text-[11px] font-medium text-[var(--status-err)] hover:border-[var(--status-err)] hover:bg-[var(--status-err-soft)] transition-colors"
      >
        <LogOut className="h-3 w-3" />
        <span>踢下线</span>
      </button>
    </div>
  );
};
