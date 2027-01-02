import React from 'react';
import { X } from 'lucide-react';
import { useAuth } from '@/contexts/AuthContext';
import { useEscapeKey } from '@/lib/useEscapeKey';
import { AuthFormPanel } from './AuthFormPanel';

/** 全局账密登录 / 短信注册双态弹窗（复用 AuthFormPanel，兼容显式触发弹窗的场景） */
export const AuthModal: React.FC = () => {
  const { authModalOpen, authModalTab, closeAuthModal, bootstrap } = useAuth();

  useEscapeKey(authModalOpen, closeAuthModal);

  if (!authModalOpen) return null;

  const ariaTitle =
    authModalTab === 'login' ? '账号登录' : authModalTab === 'register' ? '注册创作者账号' : '找回密码';

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label={ariaTitle}
      className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] px-4 backdrop-blur-[2px]"
      onMouseDown={(ev) => {
        if (ev.target === ev.currentTarget) closeAuthModal();
      }}
    >
      <div className="w-full max-w-md rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-6 shadow-[var(--shadow-popover)]">
        <div className="mb-4 flex items-start justify-between gap-3">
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

        <AuthFormPanel
          variant="modal"
          initialTab={authModalTab}
          resetSignal={authModalOpen}
          onSuccess={() => closeAuthModal()}
        />
      </div>
    </div>
  );
};
