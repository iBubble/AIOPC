import React from 'react';
import { useLocation, useNavigate } from 'react-router-dom';
import { ArrowLeft, ChevronRight, Menu, Monitor, Moon, Sun } from 'lucide-react';
import { useTheme, type ThemeMode } from '@/contexts/ThemeContext';
import { useAuth } from '@/contexts/AuthContext';
import { getAdminGroupById, getAdminNavByPath } from './adminNav';

interface AdminTopBarProps {
  onOpenMobileMenu: () => void;
}

const THEME_OPTIONS: { mode: ThemeMode; label: string; icon: React.ComponentType<{ className?: string }> }[] = [
  { mode: 'light', label: '亮色', icon: Sun },
  { mode: 'dark', label: '暗色', icon: Moon },
  { mode: 'system', label: '系统', icon: Monitor },
];

/** 后台管理顶栏：面包屑、三态主题切换器、返回创作工作台按钮与管理员账号信息 */
export const AdminTopBar: React.FC<AdminTopBarProps> = ({ onOpenMobileMenu }) => {
  const location = useLocation();
  const navigate = useNavigate();
  const { themeMode, setThemeMode } = useTheme();
  const { user, bootstrap } = useAuth();

  const currentNav = getAdminNavByPath(location.pathname);
  const currentGroup = currentNav ? getAdminGroupById(currentNav.group) : undefined;

  return (
    <header className="flex h-14 shrink-0 items-center justify-between gap-3 border-b border-[var(--border-subtle)] bg-[var(--bg-surface)] px-4 lg:px-6">
      {/* 左侧：移动端菜单 + 后台面包屑 */}
      <div className="flex min-w-0 items-center gap-2.5">
        <button
          type="button"
          onClick={onOpenMobileMenu}
          aria-label="打开后台导航菜单"
          className="inline-flex lg:hidden h-8 w-8 items-center justify-center rounded-lg border border-[var(--border-subtle)] text-[var(--text-secondary)] hover:bg-[var(--bg-hover)]"
        >
          <Menu className="h-4 w-4" />
        </button>

        <nav aria-label="后台页面面包屑" className="flex min-w-0 items-center gap-1.5 text-sm">
          <span className="hidden sm:inline truncate text-[var(--text-muted)]">后台管理</span>
          {currentGroup && (
            <>
              <ChevronRight className="hidden sm:inline h-3.5 w-3.5 shrink-0 text-[var(--text-muted)]" />
              <span className="hidden md:inline truncate text-[var(--text-muted)]">{currentGroup.label}</span>
            </>
          )}
          {currentNav ? (
            <>
              <ChevronRight className="hidden sm:inline h-3.5 w-3.5 shrink-0 text-[var(--text-muted)]" />
              <span className="truncate font-semibold text-[var(--text-primary)]">{currentNav.title}</span>
            </>
          ) : (
            <span className="font-semibold text-[var(--text-primary)]">{bootstrap.brand_name} 控制台</span>
          )}
        </nav>
      </div>

      {/* 右侧：三态主题切换 + 返回创作工作台 + 管理员徽标 */}
      <div className="flex shrink-0 items-center gap-2 sm:gap-2.5">
        <div
          role="group"
          aria-label="后台界面主题切换"
          data-testid="admin-theme-switcher"
          className="inline-flex items-center rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-input)] p-0.5"
        >
          {THEME_OPTIONS.map(({ mode, label, icon: Icon }) => {
            const active = themeMode === mode;
            return (
              <button
                key={mode}
                type="button"
                data-theme-option={mode}
                aria-pressed={active}
                title={`切换为${label}主题`}
                onClick={() => setThemeMode(mode)}
                className={`inline-flex items-center gap-1 rounded-md px-2 py-1 text-xs font-medium transition-colors ${
                  active
                    ? 'bg-[var(--bg-surface)] text-[var(--accent)] shadow-sm'
                    : 'text-[var(--text-muted)] hover:text-[var(--text-primary)]'
                }`}
              >
                <Icon className="h-3.5 w-3.5" />
                <span className="hidden xl:inline">{label}</span>
              </button>
            );
          })}
        </div>

        <button
          type="button"
          onClick={() => navigate('/ai-assistant')}
          className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1.5 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--border-strong)] hover:bg-[var(--bg-hover)] transition-colors"
        >
          <ArrowLeft className="h-3.5 w-3.5 text-[var(--accent)]" />
          <span className="hidden sm:inline">返回创作工作台</span>
        </button>

        {user && (
          <button
            type="button"
            onClick={() => navigate('/member-center')}
            title="前往个人会员中心"
            className="inline-flex items-center gap-2 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--border-strong)] transition-colors"
          >
            <span className="flex h-6 w-6 items-center justify-center rounded-md bg-[var(--accent)] text-[11px] font-semibold text-[var(--accent-fg)]">
              {(user.nickname || user.username).slice(0, 1).toUpperCase()}
            </span>
            <span className="hidden sm:inline max-w-[96px] truncate">{user.nickname || user.username}</span>
          </button>
        )}
      </div>
    </header>
  );
};
