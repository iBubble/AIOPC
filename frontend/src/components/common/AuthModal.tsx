import React, { useEffect, useState } from 'react';
import { Loader2, Lock, ShieldCheck, User, X } from 'lucide-react';
import { useAuth, type AuthModalTab } from '@/contexts/AuthContext';
import { useEscapeKey } from '@/lib/useEscapeKey';

/**
 * 全局账密登录 / 注册双态弹窗（强制校验密码长度 12-128 位，完全适配亮/暗双主题）
 */
export const AuthModal: React.FC = () => {
  const { authModalOpen, authModalTab, closeAuthModal, login, register, bootstrap } = useAuth();
  const [tab, setTab] = useState<AuthModalTab>(authModalTab);
  const [username, setUsername] = useState('');
  const [nickname, setNickname] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const allowRegistration = bootstrap.allow_registration !== false;

  useEscapeKey(authModalOpen, closeAuthModal);

  useEffect(() => {
    setTab(allowRegistration ? authModalTab : 'login');
    setError('');
  }, [authModalTab, authModalOpen, allowRegistration]);

  if (!authModalOpen) return null;

  const handleSubmit = async (ev: React.FormEvent) => {
    ev.preventDefault();
    setError('');
    if (tab === 'register' && !allowRegistration) {
      setError('当前系统已关闭公开注册，请联系管理员分配账号');
      return;
    }
    const trimmedUser = username.trim();
    if (trimmedUser.length < 3) {
      setError('账号长度至少为 3 个字符');
      return;
    }
    if (password.length < 12 || password.length > 128) {
      setError('依据安全策略，密码长度必须严格介于 12 至 128 位之间');
      return;
    }

    setSubmitting(true);
    try {
      if (tab === 'login') {
        await login(trimmedUser, password);
      } else {
        await register({
          username: trimmedUser,
          password,
          nickname: nickname.trim() || undefined,
        });
      }
      setPassword('');
    } catch (err) {
      setError(err instanceof Error ? err.message : '认证请求失败，请检查网络或凭据');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label={tab === 'login' ? '账号登录' : '注册创作者账号'}
      className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] px-4 backdrop-blur-[2px]"
      onMouseDown={(ev) => {
        if (ev.target === ev.currentTarget) closeAuthModal();
      }}
    >
      <div className="w-full max-w-md rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-6 shadow-[var(--shadow-popover)]">
        <div className="flex items-start justify-between gap-3">
          <div>
            <div className="font-mono text-[11px] font-semibold tracking-wider text-[var(--accent)] uppercase">
              WORKSPACE AUTHENTICATION
            </div>
            <h2 className="mt-1 text-lg font-semibold text-[var(--text-primary)]">{bootstrap.brand_name}</h2>
          </div>
          <button
            type="button"
            onClick={closeAuthModal}
            aria-label="关闭弹窗"
            className="inline-flex h-8 w-8 items-center justify-center rounded-lg text-[var(--text-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        {/* 双态切换（当关闭公开注册时禁用注册并给出中文提示） */}
        <div className="mt-5 grid grid-cols-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-1">
          {(['login', 'register'] as const).map((item) => {
            const disabledRegister = item === 'register' && !allowRegistration;
            return (
              <button
                key={item}
                type="button"
                disabled={disabledRegister}
                onClick={() => {
                  if (disabledRegister) return;
                  setTab(item);
                  setError('');
                }}
                className={`rounded-lg py-1.5 text-xs font-semibold transition-colors ${
                  disabledRegister
                    ? 'cursor-not-allowed text-[var(--text-muted)] opacity-50'
                    : tab === item
                      ? 'bg-[var(--bg-surface)] text-[var(--accent)] shadow-sm'
                      : 'text-[var(--text-muted)] hover:text-[var(--text-primary)]'
                }`}
              >
                {item === 'login' ? '账密登录' : allowRegistration ? '注册新账号' : '注册已关闭'}
              </button>
            );
          })}
        </div>

        {!allowRegistration && (
          <div className="mt-3 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-2.5 text-xs leading-relaxed text-[var(--text-secondary)]">
            当前平台已关闭自助注册通道，新账号请联系系统管理员在后台「用户管理」中创建或分配。
          </div>
        )}

        {tab === 'register' && !allowRegistration ? (
          <div className="mt-5 rounded-xl border border-[var(--status-warn)] bg-[var(--status-warn-soft)] p-4 text-center text-xs leading-relaxed text-[var(--status-warn)]">
            <p className="font-medium">系统暂未开放公开注册，请使用已有账号登录。</p>
            <button
              type="button"
              onClick={() => setTab('login')}
              className="mt-3 inline-flex items-center justify-center rounded-lg bg-[var(--accent)] px-3.5 py-1.5 font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] transition-colors"
            >
              切换至账密登录
            </button>
          </div>
        ) : (
        <form onSubmit={handleSubmit} className="mt-5 space-y-4">
          <div>
            <label className="mb-1.5 block text-xs font-medium text-[var(--text-secondary)]">登录账号</label>
            <div className="relative">
              <User className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-muted)]" />
              <input
                type="text"
                autoComplete="username"
                required
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                placeholder="请输入用户名"
                className="studio-input w-full rounded-xl py-2.5 pl-9 pr-3 text-sm"
              />
            </div>
          </div>

          {tab === 'register' && (
            <div>
              <label className="mb-1.5 block text-xs font-medium text-[var(--text-secondary)]">创作者昵称（可选）</label>
              <input
                type="text"
                maxLength={80}
                value={nickname}
                onChange={(e) => setNickname(e.target.value)}
                placeholder="用于工作台与团队空间展示"
                className="studio-input w-full rounded-xl px-3.5 py-2.5 text-sm"
              />
            </div>
          )}

          <div>
            <div className="mb-1.5 flex items-center justify-between">
              <label className="text-xs font-medium text-[var(--text-secondary)]">安全密码</label>
              <span className="font-mono text-[11px] text-[var(--text-muted)]">{password.length} / 12–128 位</span>
            </div>
            <div className="relative">
              <Lock className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-muted)]" />
              <input
                type="password"
                autoComplete={tab === 'login' ? 'current-password' : 'new-password'}
                required
                minLength={12}
                maxLength={128}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder="请输入 12 至 128 位安全密码"
                className="studio-input w-full rounded-xl py-2.5 pl-9 pr-3 text-sm"
              />
            </div>
          </div>

          {error && (
            <div className="rounded-xl border border-[var(--status-err)] bg-[var(--status-err-soft)] px-3 py-2 text-xs text-[var(--status-err)]">
              {error}
            </div>
          )}

          <button
            type="submit"
            disabled={submitting}
            className="flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--accent)] py-2.5 text-sm font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-60 transition-colors"
          >
            {submitting ? <Loader2 className="h-4 w-4 animate-spin" /> : <ShieldCheck className="h-4 w-4" />}
            <span>{tab === 'login' ? '立即登录工作台' : '创建创作者账号'}</span>
          </button>
        </form>
        )}
      </div>
    </div>
  );
};
