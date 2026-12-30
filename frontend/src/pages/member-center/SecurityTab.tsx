import React, { useMemo, useState } from 'react';
import { AlertTriangle, CheckCircle2, Eye, EyeOff, KeyRound, ShieldAlert } from 'lucide-react';
import { useAuth } from '@/contexts/AuthContext';
import { api } from '@/lib/api';

const MIN_PWD_LEN = 8;
const MAX_PWD_LEN = 128;

function meetsBaseRule(pwd: string): boolean {
  return (
    pwd.length >= MIN_PWD_LEN &&
    pwd.length <= MAX_PWD_LEN &&
    /[A-Z]/.test(pwd) &&
    /[a-z]/.test(pwd) &&
    /\d/.test(pwd)
  );
}

function evaluateStrength(pwd: string): { score: number; label: string; colorVar: string } {
  if (!pwd) return { score: 0, label: '待输入', colorVar: 'var(--border-strong)' };
  let score = 0;
  if (pwd.length >= MIN_PWD_LEN) score += 1;
  if (/[a-z]/.test(pwd) && /[A-Z]/.test(pwd)) score += 1;
  if (/\d/.test(pwd)) score += 1;
  if (/[^A-Za-z0-9]/.test(pwd) || pwd.length >= 12) score += 1;

  if (!meetsBaseRule(pwd)) return { score: Math.min(1, score), label: '需 8 位以上含大小写字母和数字', colorVar: 'var(--status-err)' };
  if (score <= 3) return { score: 3, label: '符合标准', colorVar: 'var(--accent)' };
  return { score: 4, label: '极强', colorVar: 'var(--status-ok)' };
}

export const SecurityTab: React.FC = () => {
  const { user, logout, openAuthModal } = useAuth();
  const [currentPassword, setCurrentPassword] = useState('');
  const [newPassword, setNewPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [showPwd, setShowPwd] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [status, setStatus] = useState<{ ok: boolean; text: string; relogin?: boolean } | null>(null);

  const strength = useMemo(() => evaluateStrength(newPassword), [newPassword]);
  const lengthValid = meetsBaseRule(newPassword);
  const matchValid = newPassword.length > 0 && newPassword === confirmPassword;

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!user) return openAuthModal('login');
    if (!currentPassword) return setStatus({ ok: false, text: '请输入当前密码。' });
    if (!lengthValid) {
      return setStatus({ ok: false, text: `新密码须为 ${MIN_PWD_LEN}–${MAX_PWD_LEN} 位，且包含大小写字母和数字。` });
    }
    if (!matchValid) return setStatus({ ok: false, text: '两次输入的新密码不一致。' });

    setSubmitting(true);
    setStatus(null);
    try {
      await api.post('/api/v1/member/password', {
        current_password: currentPassword,
        new_password: newPassword,
        confirm_password: confirmPassword,
      });
      setCurrentPassword('');
      setNewPassword('');
      setConfirmPassword('');
      await logout();
      setStatus({
        ok: true,
        relogin: true,
        text: '密码修改成功！全端历史登录会话已全部撤销，当前页面已安全退出，请使用新密码重新登录。',
      });
    } catch (err) {
      setStatus({ ok: false, text: err instanceof Error ? err.message : '修改密码失败，请核对当前密码。' });
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="max-w-2xl space-y-5">
      {/* 强制安全警告横幅 */}
      <div
        role="alert"
        className="flex items-start gap-3 rounded-2xl border border-[var(--status-warn)] bg-[var(--status-warn-soft)] p-4 text-xs leading-relaxed text-[var(--status-warn)]"
      >
        <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" />
        <div>
          <div className="font-semibold">安全会话强重置提示</div>
          <p className="mt-0.5">
            修改密码后将立即撤销全端所有设备的历史登录会话，当前页面也将退出并要求重新登录。
          </p>
        </div>
      </div>

      {status && (
        <div
          className={`flex flex-wrap items-center justify-between gap-3 rounded-xl border border-[var(--border-subtle)] px-4 py-3 text-xs ${
            status.ok
              ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]'
              : 'bg-[var(--status-err-soft)] text-[var(--status-err)]'
          }`}
        >
          <span>{status.text}</span>
          {status.relogin && (
            <button
              type="button"
              onClick={() => openAuthModal('login')}
              className="rounded-lg bg-[var(--accent)] px-3 py-1.5 text-xs font-medium text-[var(--accent-fg)]"
            >
              立即重新登录
            </button>
          )}
        </div>
      )}

      <form onSubmit={(e) => void handleSubmit(e)} className="studio-card space-y-4 rounded-2xl p-5">
        <div className="flex items-center justify-between">
          <h2 className="inline-flex items-center gap-1.5 text-sm font-semibold text-[var(--text-primary)]">
            <ShieldAlert className="h-4 w-4 text-[var(--accent)]" />
            <span>修改登录密码</span>
          </h2>
          <button
            type="button"
            onClick={() => setShowPwd((prev) => !prev)}
            className="inline-flex items-center gap-1 text-xs text-[var(--text-muted)] hover:text-[var(--text-primary)]"
          >
            {showPwd ? <EyeOff className="h-3.5 w-3.5" /> : <Eye className="h-3.5 w-3.5" />}
            <span>{showPwd ? '隐藏明文' : '显示明文'}</span>
          </button>
        </div>

        <div>
          <label className="mb-1 block text-xs font-medium text-[var(--text-secondary)]">当前密码</label>
          <input
            type={showPwd ? 'text' : 'password'}
            autoComplete="current-password"
            value={currentPassword}
            onChange={(e) => setCurrentPassword(e.target.value)}
            placeholder="请输入正在使用的登录密码"
            className="studio-input w-full rounded-lg px-3 py-2 text-xs"
          />
        </div>

        <div>
          <div className="mb-1 flex items-center justify-between text-xs">
            <label className="font-medium text-[var(--text-secondary)]">新密码（8 位以上含大小写字母与数字）</label>
            <span className="font-mono text-[11px] text-[var(--text-muted)]">
              当前长度：{newPassword.length} 位
            </span>
          </div>
          <input
            type={showPwd ? 'text' : 'password'}
            autoComplete="new-password"
            value={newPassword}
            onChange={(e) => setNewPassword(e.target.value)}
            placeholder="请输入 8 位以上密码（含大小写字母和数字）"
            className="studio-input w-full rounded-lg px-3 py-2 text-xs"
          />

          {/* 4 段实时强度进度条 */}
          <div className="mt-2.5 space-y-1.5">
            <div className="grid grid-cols-4 gap-1.5">
              {[1, 2, 3, 4].map((seg) => (
                <div
                  key={seg}
                  className="h-1.5 rounded-full transition-colors"
                  style={{
                    backgroundColor:
                      seg <= strength.score ? strength.colorVar : 'var(--bg-input)',
                  }}
                />
              ))}
            </div>
            <div className="flex flex-wrap items-center justify-between gap-2 text-[11px]">
              <span style={{ color: strength.colorVar }}>强度：{strength.label}</span>
              <span className="inline-flex items-center gap-1 text-[var(--text-muted)]">
                <CheckCircle2
                  className="h-3 w-3"
                  style={{ color: lengthValid ? 'var(--status-ok)' : 'var(--text-muted)' }}
                />
                8+ 位大小写与数字校验
              </span>
            </div>
          </div>
        </div>

        <div>
          <label className="mb-1 block text-xs font-medium text-[var(--text-secondary)]">确认新密码</label>
          <input
            type={showPwd ? 'text' : 'password'}
            autoComplete="new-password"
            value={confirmPassword}
            onChange={(e) => setConfirmPassword(e.target.value)}
            placeholder="请再次输入新密码"
            className="studio-input w-full rounded-lg px-3 py-2 text-xs"
          />
          {confirmPassword.length > 0 && !matchValid && (
            <p className="mt-1 text-[11px] text-[var(--status-err)]">两次输入的新密码不匹配。</p>
          )}
        </div>

        <div className="flex justify-end border-t border-[var(--border-subtle)] pt-4">
          <button
            type="submit"
            disabled={submitting || !lengthValid || !matchValid || !currentPassword}
            className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--accent)] px-4 py-2 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
          >
            <KeyRound className="h-3.5 w-3.5" />
            <span>{submitting ? '提交并吊销全端会话...' : '确认修改密码'}</span>
          </button>
        </div>
      </form>
    </div>
  );
};
