import React, { useEffect, useState } from 'react';
import { AlertTriangle, Eye, EyeOff, KeyRound, Loader2 } from 'lucide-react';
import { AdminModal, resetAdminUserPassword, type AdminUserItem } from '../api/coreApi';

interface ResetPasswordModalProps {
  user: AdminUserItem | null;
  onClose: () => void;
  onSuccess: (msg: string) => void;
}

/** 重置用户密码弹窗（8+ 位大小写字母与数字校验并强制全端踢下线） */
export const ResetPasswordModal: React.FC<ResetPasswordModalProps> = ({ user, onClose, onSuccess }) => {
  const [newPassword, setNewPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [showPwd, setShowPwd] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!user) return;
    setNewPassword('');
    setConfirmPassword('');
    setShowPwd(false);
    setError('');
  }, [user]);

  const handleSubmit = async (ev: React.FormEvent) => {
    ev.preventDefault();
    if (!user) return;
    setError('');
    const pwdOk =
      newPassword.length >= 8 &&
      newPassword.length <= 128 &&
      /[A-Z]/.test(newPassword) &&
      /[a-z]/.test(newPassword) &&
      /\d/.test(newPassword);
    if (!pwdOk) {
      setError('新密码须为 8–128 位，且包含大小写字母和数字');
      return;
    }
    if (newPassword !== confirmPassword) {
      setError('两次输入的新密码不一致');
      return;
    }
    setSubmitting(true);
    try {
      await resetAdminUserPassword(user.id, newPassword);
      onSuccess(`已重置「${user.username}」的密码，并吊销其全部在线设备会话`);
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : '重置密码失败');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <AdminModal
      open={Boolean(user)}
      onClose={onClose}
      eyebrow="SECURITY · PASSWORD RESET"
      title={user ? `重置用户密码 · ${user.username}` : '重置用户密码'}
    >
      <form onSubmit={(e) => void handleSubmit(e)} className="space-y-4 text-xs">
        <div className="flex items-start gap-2 rounded-xl border border-[var(--status-warn)] bg-[var(--status-warn-soft)] px-3.5 py-2.5 text-[var(--status-warn)]">
          <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" />
          <span className="leading-relaxed">
            安全提示：重置密码后系统将立即递增会话版本号并<strong>全端踢下线</strong>，该用户所有已登录终端均需使用新密码重新登录。
          </span>
        </div>

        <div>
          <div className="mb-1 flex items-center justify-between">
            <span className="font-medium text-[var(--text-secondary)]">新密码 *</span>
            <span className="font-mono text-[11px] text-[var(--text-muted)]">
              8 位以上，含大小写字母与数字
            </span>
          </div>
          <div className="relative">
            <input
              type={showPwd ? 'text' : 'password'}
              required
              minLength={8}
              maxLength={128}
              value={newPassword}
              onChange={(e) => setNewPassword(e.target.value)}
              placeholder="请输入 8 位以上密码（含大小写字母和数字）"
              className="studio-input w-full rounded-xl py-2 pl-3 pr-9"
            />
            <button type="button" onClick={() => setShowPwd((v) => !v)} className="absolute right-2.5 top-1/2 -translate-y-1/2 text-[var(--text-muted)] hover:text-[var(--text-primary)]">
              {showPwd ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
            </button>
          </div>
        </div>

        <label className="block space-y-1">
          <span className="font-medium text-[var(--text-secondary)]">确认新密码 *</span>
          <input
            type={showPwd ? 'text' : 'password'}
            required
            value={confirmPassword}
            onChange={(e) => setConfirmPassword(e.target.value)}
            placeholder="再次输入新密码"
            className="studio-input w-full rounded-xl px-3 py-2"
          />
        </label>

        {error && <div className="rounded-xl border border-[var(--status-err)] bg-[var(--status-err-soft)] px-3 py-2 text-[var(--status-err)]">{error}</div>}

        <div className="flex justify-end gap-2 pt-2">
          <button type="button" onClick={onClose} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-4 py-2 font-medium text-[var(--text-secondary)]">取消</button>
          <button type="submit" disabled={submitting} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
            {submitting ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <KeyRound className="h-3.5 w-3.5" />}
            <span>{submitting ? '提交中...' : '确认重置并踢下线'}</span>
          </button>
        </div>
      </form>
    </AdminModal>
  );
};
