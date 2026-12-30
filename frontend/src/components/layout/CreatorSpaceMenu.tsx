import React, { useEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  BarChart3, ChevronUp, Compass, Crown, FolderKanban, Headphones,
  KeyRound, LayoutDashboard, LogIn, LogOut, ShieldCheck, Sparkles, UserRound,
} from 'lucide-react';
import { useAuth } from '@/contexts/AuthContext';
import { useEscapeKey } from '@/lib/useEscapeKey';
import { hasFrontMenuPermission } from '@/routes/modules';

interface CreatorSpaceMenuProps {
  collapsed: boolean;
  onNavigate?: () => void;
}

/** 侧栏底部「创作者空间」触发行与向上弹出快捷菜单 + 动态版权信息条 */
export const CreatorSpaceMenu: React.FC<CreatorSpaceMenuProps> = ({ collapsed, onNavigate }) => {
  const { user, bootstrap, openAuthModal, logout } = useAuth();
  const navigate = useNavigate();
  const [open, setOpen] = useState(false);
  const containerRef = useRef<HTMLDivElement | null>(null);

  useEscapeKey(open, () => setOpen(false));

  useEffect(() => {
    if (!open) return undefined;
    const handleOutside = (ev: MouseEvent) => {
      if (containerRef.current && !containerRef.current.contains(ev.target as Node)) setOpen(false);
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
  const showAssetLib = hasFrontMenuPermission('asset-lib', bootstrap, user);
  const showMemberCenter = hasFrontMenuPermission('member-center', bootstrap, user);
  const showApiConfig = hasFrontMenuPermission('api-config', bootstrap, user);

  return (
    <div ref={containerRef} className="relative border-t border-[var(--border-subtle)] p-2.5">
      {open && (
        <div
          id="creator-member-menu"
          role="menu"
          className="absolute bottom-full left-2.5 right-2.5 z-50 mb-2 min-w-[228px] rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-1.5 text-sm shadow-[var(--shadow-popover)]"
        >
          <div className="mb-1 flex items-center justify-between gap-2 border-b border-[var(--border-subtle)] px-2.5 py-2">
            <div className="min-w-0">
              <div className="truncate text-xs font-semibold text-[var(--text-primary)]">{displayName}</div>
              <div className="truncate text-[11px] text-[var(--text-muted)]">{subLabel}</div>
            </div>
            {typeof user?.credits === 'number' && (
              <span className="shrink-0 rounded-md bg-[var(--accent-soft)] px-1.5 py-0.5 font-mono text-[11px] font-semibold text-[var(--accent)]">
                {user.credits.toLocaleString()} 积分
              </span>
            )}
          </div>

          {canAccessAdmin && (
            <button type="button" onClick={() => jump('/admin/overview')} className="mb-1 flex w-full items-center gap-2.5 rounded-lg bg-[var(--accent-soft)]/60 px-2.5 py-2 text-left text-[13px] font-medium text-[var(--accent)] transition-colors hover:bg-[var(--accent-soft)]">
              <LayoutDashboard className="h-4 w-4 text-[var(--accent)]" /><span>后台管理中心</span>
            </button>
          )}
          {showAssetLib && (
            <button type="button" onClick={() => jump('/asset-lib')} className="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-[13px] text-[var(--text-secondary)] transition-colors hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]">
              <FolderKanban className="h-4 w-4 text-[var(--accent)]" /><span>我的资产</span>
            </button>
          )}
          {showMemberCenter && (
            <>
              <button type="button" onClick={() => jump('/member-center?tab=guides')} className="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-[13px] text-[var(--text-secondary)] transition-colors hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]">
                <Compass className="h-4 w-4 text-[var(--accent)]" /><span>9 大任务引导流</span>
              </button>
              <button type="button" onClick={() => jump('/member-center?tab=overview')} className="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-[13px] text-[var(--text-secondary)] transition-colors hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]">
                <BarChart3 className="h-4 w-4 text-[var(--text-muted)]" /><span>使用概览</span>
              </button>
              <button type="button" onClick={() => jump('/member-center?tab=profile')} className="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-[13px] text-[var(--text-secondary)] transition-colors hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]">
                <UserRound className="h-4 w-4 text-[var(--text-muted)]" /><span>账号设置</span>
              </button>
              <button type="button" onClick={() => jump('/member-center?tab=security')} className="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-[13px] text-[var(--text-secondary)] transition-colors hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]">
                <ShieldCheck className="h-4 w-4 text-[var(--status-ok)]" /><span>账号安全与改密</span>
              </button>
              <button type="button" onClick={() => jump('/member-center?tab=wechat')} className="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-[13px] text-[var(--text-secondary)] transition-colors hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]">
                <Headphones className="h-4 w-4 text-[var(--status-ok)]" /><span>客服与小程序</span>
              </button>
            </>
          )}
          {showApiConfig && (
            <button type="button" onClick={() => jump('/api-config')} className="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-[13px] text-[var(--text-secondary)] transition-colors hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]">
              <KeyRound className="h-4 w-4 text-[var(--text-muted)]" /><span>API 接入</span>
            </button>
          )}
          {showMemberCenter && (
            <button type="button" onClick={() => jump('/member-center?tab=plans')} className="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-[13px] text-[var(--text-secondary)] transition-colors hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]">
              <Crown className="h-4 w-4 text-[var(--status-warn)]" /><span>升级会员</span>
            </button>
          )}

          <div className="my-1 border-t border-[var(--border-subtle)]" />

          {user ? (
            <button type="button" onClick={() => { setOpen(false); void logout(); }} className="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-[13px] text-[var(--status-err)] transition-colors hover:bg-[var(--status-err-soft)]">
              <LogOut className="h-4 w-4" /><span>退出登录</span>
            </button>
          ) : (
            <button type="button" onClick={() => { setOpen(false); openAuthModal('login'); }} className="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-[13px] font-medium text-[var(--accent)] transition-colors hover:bg-[var(--accent-soft)]">
              <LogIn className="h-4 w-4" /><span>登录 / 注册</span>
            </button>
          )}
        </div>
      )}

      <button type="button" aria-expanded={open} aria-controls="creator-member-menu" onClick={() => setOpen((v) => !v)} title={collapsed ? displayName : undefined} className={`flex w-full items-center rounded-xl border border-transparent p-1.5 text-left transition-colors hover:border-[var(--border-subtle)] hover:bg-[var(--bg-hover)] ${collapsed ? 'justify-center' : 'gap-2.5'}`}>
        <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] text-xs font-semibold text-[var(--accent)]">
          {user ? initial : <Sparkles className="h-4 w-4" />}
        </div>
        {!collapsed && (
          <>
            <div className="min-w-0 flex-1">
              <div className="truncate text-[13px] font-medium text-[var(--text-primary)]">{displayName}</div>
              <div className="truncate text-[11px] text-[var(--text-muted)]">{subLabel}</div>
            </div>
            <ChevronUp className={`h-4 w-4 shrink-0 text-[var(--text-muted)] transition-transform ${open ? 'rotate-180' : ''}`} />
          </>
        )}
      </button>

      {!collapsed && (
        <div className="mt-2 truncate px-1.5 text-[10px] leading-relaxed text-[var(--text-muted)]" title={bootstrap.copyright_text}>
          {bootstrap.copyright_text}
        </div>
      )}
    </div>
  );
};
