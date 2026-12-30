import React from 'react';
import { Navigate, useLocation } from 'react-router-dom';
import { Loader2 } from 'lucide-react';
import { useAuth } from '@/contexts/AuthContext';

interface RequireAuthGuardProps {
  children: React.ReactNode;
}

/**
 * 全站登录态守卫：未登录或身份加载完成前绝不展示工作台外壳，直接跳转独立登录页 /login
 */
export const RequireAuthGuard: React.FC<RequireAuthGuardProps> = ({ children }) => {
  const { user, loadingUser } = useAuth();
  const location = useLocation();

  if (loadingUser) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-[var(--bg-canvas)] px-4">
        <div className="flex items-center gap-2.5 rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-5 py-3 text-sm text-[var(--text-secondary)] shadow-[var(--shadow-card)]">
          <Loader2 className="h-4 w-4 animate-spin text-[var(--accent)]" />
          <span>正在核验工作台登录会话...</span>
        </div>
      </div>
    );
  }

  if (!user) {
    const target = `${location.pathname}${location.search}${location.hash}`;
    const loginPath =
      target && target !== '/' && !target.startsWith('/login')
        ? `/login?redirect=${encodeURIComponent(target)}`
        : '/login';
    return <Navigate to={loginPath} replace />;
  }

  return <>{children}</>;
};
