import React, { useEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  ChevronUp,
  Crown,
  FolderKanban,
  KeyRound,
  LayoutDashboard,
  LogIn,
  LogOut,
  ShieldCheck,
  Sparkles,
  UserRound,
} from 'lucide-react';
import { useAuth } from '@/contexts/AuthContext';
import { useEscapeKey } from '@/lib/useEscapeKey';

interface CreatorSpaceMenuProps {
  collapsed: boolean;
  onNavigate?: () => void;
}

/**
 * 侧栏底部「创作者空间」触发行与向上弹出快捷菜单 + 动态版权信息条
 */
export const CreatorSpaceMenu: React.FC<CreatorSpaceMenuProps> = ({ collapsed, onNavigate }) => {
  const { user, bootstrap, openAuthModal, logout } = useAuth();
  const navigate = useNavigate();
  const [open, setOpen] = useState(false);
  const containerRef = useRef<HTMLDivElement | null>(null);

  useEscapeKey(open, () => setOpen(false));

  useEffect(() => {
    if (!open) return undefined;
    const handleOutside = (ev: MouseEvent) => {
      if (containerRef.current && !containerRef.current.contains(ev.target as Node)) {
        setOpen(false);
      }
    };
    document.addEventListener('mousedown', handleOutside);
    return () => document.removeEventListener('mousedown', handleOutside);
  }, [open]);

  const jump = (path: string) => {
    setOpen(false);
    onNavigate?.();
    navigate(path);
  };

  const displayName = user ? user.nickname || user.username : '创作者空间';
  const subLabel = user ? user.plan_name || (user.role === 'admin' ? '管理员空间' : '专业创作者') : '点击登录或管理空间';
  const initial = (user?.nickname || user?.username || 'O').slice(0, 1).toUpperCase();
  const canAccessAdmin = Boolean(user?.can_access_admin || user?.role === 'admin');
  const showApiConfig = bootstrap.allow_user_provider_override !== false;

  return (
    <div ref={containerRef} className="relative border-t border-[var(--border-subtle)] p-2.5">
      {open && (
        <div
          role="menu"
          className="absolute bottom-full left-2.5 right-2.5 mb-2 min-w-[216px] rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-1.5 text-sm shadow-[var(--shadow-popover)] z-50"
        >
          <div className="px-2.5 py-2 border-b border-[var(--border-subtle)] mb-1">
            <div className="text-xs font-semibold text-[var(--text-primary)] truncate">{displayName}</div>
            <div className="text-[11px] text-[var(--text-muted)] truncate">
              {subLabel}
              {typeof user?.credits === 'number' ? ` · ${user.credits.toLocaleString()} pts` : ''}
            </div>
          </div>

          {canAccessAdmin && (
            <button
              type="button"
              onClick={() => jump('/admin/overview')}
              className="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-[13px] font-medium text-[var(--accent)] bg-[var(--accent-soft)]/60 hover:bg-[var(--accent-soft)] transition-colors mb-1"
            >
              <LayoutDashboard className="h-4 w-4 text-[var(--accent)]" />
              <span>后台管理中心</span>
            </button>
          )}
          <button
            type="button"
            onClick={() => jump('/asset-lib')}
            className="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-[13px] text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)] transition-colors"
          >
            <FolderKanban className="h-4 w-4 text-[var(--accent)]" />
            <span>我的资产</span>
          </button>
          <button
            type="button"
            onClick={() => jump('/member-center?tab=profile')}
            className="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-[13px] text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)] transition-colors"
          >
            <UserRound className="h-4 w-4 text-[var(--text-muted)]" />
            <span>个人资料</span>
          </button>
          <button
            type="button"
            onClick={() => jump('/member-center?tab=security')}
            className="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-[13px] text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)] transition-colors"
          >
            <ShieldCheck className="h-4 w-4 text-[var(--status-ok)]" />
            <span>账号安全与改密</span>
          </button>
          {showApiConfig && (
            <button
              type="button"
              onClick={() => jump('/api-config')}
              className="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-[13px] text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)] transition-colors"
            >
              <KeyRound className="h-4 w-4 text-[var(--text-muted)]" />
              <span>API 接入</span>
            </button>
          )}
          <button
            type="button"
            onClick={() => jump('/member-center?tab=plans')}
            className="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-[13px] text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)] transition-colors"
          >
            <Crown className="h-4 w-4 text-[var(--status-warn)]" />
            <span>会员套餐</span>
          </button>

          <div className="my-1 border-t border-[var(--border-subtle)]" />

          {user ? (
            <button
              type="button"
              onClick={() => {
                setOpen(false);
                void logout();
              }}
              className="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-[13px] text-[var(--status-err)] hover:bg-[var(--status-err-soft)] transition-colors"
            >
              <LogOut className="h-4 w-4" />
              <span>退出登录</span>
            </button>
          ) : (
            <button
              type="button"
              onClick={() => {
                setOpen(false);
                openAuthModal('login');
              }}
              className="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-[13px] font-medium text-[var(--accent)] hover:bg-[var(--accent-soft)] transition-colors"
            >
              <LogIn className="h-4 w-4" />
              <span>登录 / 注册</span>
            </button>
          )}
        </div>
      )}

      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        title={collapsed ? displayName : undefined}
        className={`flex w-full items-center rounded-xl border border-transparent p-1.5 text-left transition-colors hover:border-[var(--border-subtle)] hover:bg-[var(--bg-hover)] ${
          collapsed ? 'justify-center' : 'gap-2.5'
        }`}
      >
        <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-[var(--accent-soft)] text-xs font-semibold text-[var(--accent)] border border-[var(--accent-border)]">
          {user ? initial : <Sparkles className="h-4 w-4" />}
        </div>
        {!collapsed && (
          <>
            <div className="min-w-0 flex-1">
              <div className="truncate text-[13px] font-medium text-[var(--text-primary)]">{displayName}</div>
              <div className="truncate text-[11px] text-[var(--text-muted)]">{subLabel}</div>
            </div>
            <ChevronUp
              className={`h-4 w-4 shrink-0 text-[var(--text-muted)] transition-transform ${open ? 'rotate-180' : ''}`}
            />
          </>
        )}
      </button>

      {!collapsed && (
        <div className="mt-2 px-1.5 text-[10px] leading-relaxed text-[var(--text-muted)] truncate" title={bootstrap.copyright_text}>
          {bootstrap.copyright_text}
        </div>
      )}
    </div>
  );
};
