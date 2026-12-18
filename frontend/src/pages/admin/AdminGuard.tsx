import React from 'react';
import { Outlet, useLocation, useNavigate } from 'react-router-dom';
import { ArrowLeft, Loader2, Lock, LogIn, ShieldAlert } from 'lucide-react';
import { useAuth } from '@/contexts/AuthContext';
import { AuthModal } from '@/components/common/AuthModal';
import { ADMIN_NAV_ITEMS, canAccessAdminConsole, hasAdminPermission } from './adminNav';

interface AdminGuardProps {
  requiredPermission?: string;
  withAuthModal?: boolean;
  children?: React.ReactNode;
}

/**
 * 后台路由权限守卫：
 * 1. 登录态加载中展示平滑占位，防止闪烁
 * 2. 未登录用户引导唤起登录弹窗并支持返回工作台
 * 3. 已登录但缺少权限时渲染 403 提示页
 */
export const AdminGuard: React.FC<AdminGuardProps> = ({
  requiredPermission,
  withAuthModal = false,
  children,
}) => {
  const { user, loadingUser, openAuthModal } = useAuth();
  const navigate = useNavigate();
  const location = useLocation();

  if (loadingUser) {
    return (
      <div className="flex min-h-[60vh] items-center justify-center bg-[var(--bg-canvas)] px-4">
        <div className="flex items-center gap-2.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-5 py-3 text-sm text-[var(--text-secondary)] shadow-[var(--shadow-card)]">
          <Loader2 className="h-4 w-4 animate-spin text-[var(--accent)]" />
          <span>正在核验后台管理权限...</span>
        </div>
      </div>
    );
  }

  if (!user) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-[var(--bg-canvas)] px-4">
        <div className="w-full max-w-md rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-7 text-center shadow-[var(--shadow-card)]">
          <div className="mx-auto flex h-12 w-12 items-center justify-center rounded-2xl border border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]">
            <Lock className="h-5 w-5" />
          </div>
          <div className="mt-4 font-mono text-[11px] font-semibold tracking-wider text-[var(--accent)] uppercase">
            ADMIN AUTHENTICATION REQUIRED
          </div>
          <h1 className="mt-1.5 text-lg font-semibold text-[var(--text-primary)]">请先登录管理员账号</h1>
          <p className="mt-2 text-sm leading-relaxed text-[var(--text-secondary)]">
            访问平台后台管理控制台需要经过身份认证与权限核验。请使用具备管理权限的账号登录后继续。
          </p>
          <div className="mt-6 flex flex-col gap-2.5 sm:flex-row sm:justify-center">
            <button
              type="button"
              onClick={() => openAuthModal('login')}
              className="inline-flex items-center justify-center gap-2 rounded-xl bg-[var(--accent)] px-4 py-2.5 text-sm font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] transition-colors"
            >
              <LogIn className="h-4 w-4" />
              <span>立即登录</span>
            </button>
            <button
              type="button"
              onClick={() => navigate('/ai-assistant')}
              className="inline-flex items-center justify-center gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-4 py-2.5 text-sm font-medium text-[var(--text-secondary)] hover:border-[var(--border-strong)] hover:text-[var(--text-primary)] transition-colors"
            >
              <ArrowLeft className="h-4 w-4" />
              <span>返回创作工作台</span>
            </button>
          </div>
        </div>
        {withAuthModal && <AuthModal />}
      </div>
    );
  }

  const permitted = requiredPermission
    ? hasAdminPermission(user, requiredPermission)
    : canAccessAdminConsole(user);

  if (!permitted) {
    const fallbackAdminNav = ADMIN_NAV_ITEMS.find(
      (item) => item.path !== location.pathname && hasAdminPermission(user, item.permission),
    );
    return (
      <div className="flex min-h-[70vh] items-center justify-center bg-[var(--bg-canvas)] px-4 py-12">
        <div className="w-full max-w-lg rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-7 text-center shadow-[var(--shadow-card)]">
          <div className="mx-auto flex h-12 w-12 items-center justify-center rounded-2xl border border-[var(--status-err)] bg-[var(--status-err-soft)] text-[var(--status-err)]">
            <ShieldAlert className="h-5 w-5" />
          </div>
          <div className="mt-4 font-mono text-[11px] font-semibold tracking-wider text-[var(--status-err)] uppercase">
            403 · ACCESS DENIED
          </div>
          <h1 className="mt-1.5 text-lg font-semibold text-[var(--text-primary)]">暂无当前后台模块访问权限</h1>
          <p className="mt-2 text-sm leading-relaxed text-[var(--text-secondary)]">
            当前登录账号「{user.nickname || user.username}」缺少访问该管理模块所需的 RBAC 权限，请联系超级管理员在「角色权限」中为您授权。
          </p>
          {requiredPermission && (
            <div className="mt-3 inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1 font-mono text-xs text-[var(--text-muted)]">
              <span>所需权限码：</span>
              <span className="font-semibold text-[var(--text-primary)]">{requiredPermission}</span>
            </div>
          )}
          <div className="mt-6 flex flex-wrap items-center justify-center gap-2.5">
            <button
              type="button"
              onClick={() => navigate('/ai-assistant')}
              className="inline-flex items-center gap-2 rounded-xl bg-[var(--accent)] px-4 py-2.5 text-sm font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] transition-colors"
            >
              <ArrowLeft className="h-4 w-4" />
              <span>返回创作工作台</span>
            </button>
            {fallbackAdminNav && requiredPermission && (
              <button
                type="button"
                onClick={() => navigate(fallbackAdminNav.path)}
                className="inline-flex items-center gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-4 py-2.5 text-sm font-medium text-[var(--text-secondary)] hover:border-[var(--border-strong)] hover:text-[var(--text-primary)] transition-colors"
              >
                <span>前往{fallbackAdminNav.title}</span>
              </button>
            )}
          </div>
        </div>
        {withAuthModal && <AuthModal />}
      </div>
    );
  }

  return <>{children ?? <Outlet />}</>;
};
