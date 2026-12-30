import React from 'react';
import { useNavigate } from 'react-router-dom';
import { ArrowLeft, ShieldAlert, ShieldCheck } from 'lucide-react';
import { useAuth } from '@/contexts/AuthContext';
import { canAccessAdminConsole } from '@/pages/admin/adminNav';
import {
  getFirstAccessibleFrontPath,
  getFrontMenuPermissionCode,
  getModuleBySlug,
  hasFrontMenuPermission,
} from '@/routes/modules';

interface FrontModuleGuardProps {
  slug: string;
  children: React.ReactNode;
}

/**
 * 前台功能菜单路由权限守卫：
 * 当已登录用户的角色未开通当前前台菜单权限时，拦截访问并给出引导提示
 */
export const FrontModuleGuard: React.FC<FrontModuleGuardProps> = ({ slug, children }) => {
  const { user, bootstrap } = useAuth();
  const navigate = useNavigate();

  if (!user) {
    return null;
  }

  const permitted = hasFrontMenuPermission(slug, bootstrap, user);
  if (permitted) {
    return <>{children}</>;
  }

  const modName = getModuleBySlug(slug)?.name ?? slug;
  const permCode = getFrontMenuPermissionCode(slug);
  const fallbackPath = getFirstAccessibleFrontPath(bootstrap, user);
  const hasAnyFront = fallbackPath !== `/${slug}` && fallbackPath !== '/ai-assistant'
    ? true
    : hasFrontMenuPermission('ai-assistant', bootstrap, user);
  const canAdmin = canAccessAdminConsole(user);

  return (
    <div className="flex min-h-[68vh] items-center justify-center px-4 py-10">
      <div className="w-full max-w-lg rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-7 text-center shadow-[var(--shadow-card)]">
        <div className="mx-auto flex h-12 w-12 items-center justify-center rounded-2xl border border-[var(--status-err)] bg-[var(--status-err-soft)] text-[var(--status-err)]">
          <ShieldAlert className="h-5 w-5" />
        </div>
        <div className="mt-4 font-mono text-[11px] font-semibold tracking-wider text-[var(--status-err)] uppercase">
          403 · MENU ACCESS RESTRICTED
        </div>
        <h1 className="mt-1.5 text-lg font-semibold text-[var(--text-primary)]">
          当前角色暂未开通「{modName}」菜单权限
        </h1>
        <p className="mt-2 text-sm leading-relaxed text-[var(--text-secondary)]">
          您的账号「{user.nickname || user.username}」当前所绑定的角色未启用此功能菜单，请联系管理员在后台「角色权限」中勾选授权后刷新使用。
        </p>
        <div className="mt-3 inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1 font-mono text-xs text-[var(--text-muted)]">
          <span>所需菜单权限：</span>
          <span className="font-semibold text-[var(--text-primary)]">{permCode}</span>
        </div>

        <div className="mt-6 flex flex-wrap items-center justify-center gap-2.5">
          {hasAnyFront && (
            <button
              type="button"
              onClick={() => navigate(fallbackPath)}
              className="inline-flex items-center gap-2 rounded-xl bg-[var(--accent)] px-4 py-2.5 text-sm font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] transition-colors"
            >
              <ArrowLeft className="h-4 w-4" />
              <span>返回已授权工作台</span>
            </button>
          )}
          {canAdmin && (
            <button
              type="button"
              onClick={() => navigate('/admin/roles')}
              className="inline-flex items-center gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-4 py-2.5 text-sm font-medium text-[var(--text-secondary)] hover:border-[var(--border-strong)] hover:text-[var(--text-primary)] transition-colors"
            >
              <ShieldCheck className="h-4 w-4 text-[var(--accent)]" />
              <span>前往后台角色权限</span>
            </button>
          )}
        </div>
      </div>
    </div>
  );
};
