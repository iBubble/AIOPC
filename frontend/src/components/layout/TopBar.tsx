import React from 'react';
import { useLocation, useNavigate } from 'react-router-dom';
import {
  ChevronRight,
  Coins,
  Cpu,
  LogIn,
  Menu,
  Monitor,
  Moon,
  Search,
  ShieldCheck,
  Sun,
} from 'lucide-react';
import { useTheme, type ThemeMode } from '@/contexts/ThemeContext';
import { useAuth } from '@/contexts/AuthContext';
import { getGroupById, getModuleByPath, getModuleBySlug, isModuleVisible } from '@/routes/modules';
import { GlobalTaskCenter } from './GlobalTaskCenter';

interface TopBarProps {
  onOpenMobileMenu: () => void;
  onOpenCommandPalette: () => void;
}

const THEME_OPTIONS: { mode: ThemeMode; label: string; icon: React.ComponentType<{ className?: string }> }[] = [
  { mode: 'light', label: '亮色', icon: Sun },
  { mode: 'dark', label: '暗色', icon: Moon },
  { mode: 'system', label: '系统', icon: Monitor },
];

/**
 * 全局轻量化顶栏
 * 包含：当前分组/模块面包屑 + ⌘K 命令面板 + 亮/暗/跟随系统三态切换 + 本地算力徽标 + 系统任务中心 + 登录/头像入口
 */
export const TopBar: React.FC<TopBarProps> = ({ onOpenMobileMenu, onOpenCommandPalette }) => {
  const location = useLocation();
  const navigate = useNavigate();
  const { themeMode, setThemeMode } = useTheme();
  const { bootstrap, user, openAuthModal } = useAuth();

  const currentModule = getModuleByPath(location.pathname);
  const currentGroup = currentModule ? getGroupById(currentModule.group) : undefined;
  const computeOnline = bootstrap.compute_status?.online ?? true;
  const computeLabel = bootstrap.compute_status?.label || '本地算力就绪';
  const canAccessAdmin = Boolean(user?.can_access_admin || user?.role === 'admin');
  const systemCenterMod = getModuleBySlug('system-center');
  const canJumpSystemCenter = systemCenterMod ? isModuleVisible(systemCenterMod, bootstrap, user) : false;

  const handleComputeClick = () => {
    if (canAccessAdmin) {
      navigate('/admin/system-center');
      return;
    }
    if (canJumpSystemCenter) {
      navigate('/system-center');
    }
  };

  return (
    <header className="flex h-14 shrink-0 items-center justify-between gap-3 border-b border-[var(--border-subtle)] bg-[var(--bg-surface)] px-4 lg:px-6">
      {/* 左侧：移动端菜单 + 分组/模块面包屑 */}
      <div className="flex min-w-0 items-center gap-2.5">
        <button
          type="button"
          onClick={onOpenMobileMenu}
          aria-label="打开导航菜单"
          className="inline-flex lg:hidden h-8 w-8 items-center justify-center rounded-lg border border-[var(--border-subtle)] text-[var(--text-secondary)] hover:bg-[var(--bg-hover)]"
        >
          <Menu className="h-4 w-4" />
        </button>

        <nav aria-label="页面面包屑" className="flex min-w-0 items-center gap-1.5 text-sm">
          {currentGroup ? (
            <>
              <span className="hidden sm:inline truncate text-[var(--text-muted)]">
                {currentGroup.label}
              </span>
              <ChevronRight className="hidden sm:inline h-3.5 w-3.5 shrink-0 text-[var(--text-muted)]" />
            </>
          ) : location.pathname === '/showcase' ? (
            <>
              <span className="hidden sm:inline truncate text-[var(--text-muted)]">成果验收</span>
              <ChevronRight className="hidden sm:inline h-3.5 w-3.5 shrink-0 text-[var(--text-muted)]" />
            </>
          ) : null}
          {currentModule ? (
            <div className="flex min-w-0 items-center gap-2">
              <span className="rounded-md bg-[var(--bg-elevated)] border border-[var(--border-subtle)] px-1.5 py-0.5 font-mono text-[11px] font-medium text-[var(--text-muted)]">
                {currentModule.code}
              </span>
              <span className="truncate font-semibold text-[var(--text-primary)]">
                {currentModule.name}
              </span>
            </div>
          ) : location.pathname === '/showcase' ? (
            <div className="flex min-w-0 items-center gap-2">
              <span className="rounded-md bg-[var(--bg-elevated)] border border-[var(--border-subtle)] px-1.5 py-0.5 font-mono text-[11px] font-medium text-[var(--accent)]">
                v2.0
              </span>
              <span className="truncate font-semibold text-[var(--text-primary)]">
                成品验收展厅
              </span>
            </div>
          ) : (
            <span className="font-semibold text-[var(--text-primary)]">{bootstrap.brand_name}</span>
          )}
        </nav>
      </div>

      {/* 右侧：⌘K + 三态主题切换 + 本地算力状态 + 系统任务中心 + 登录/头像 */}
      <div className="flex shrink-0 items-center gap-2 sm:gap-2.5">
        {/* ⌘K 快速跳转按钮 */}
        <button
          type="button"
          onClick={onOpenCommandPalette}
          className="hidden md:flex items-center gap-2 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-input)] px-2.5 py-1.5 text-xs text-[var(--text-muted)] hover:border-[var(--border-strong)] hover:text-[var(--text-primary)] transition-colors"
        >
          <Search className="h-3.5 w-3.5" />
          <span>快速跳转模块...</span>
          <kbd className="ml-1 rounded border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-1.5 py-0.5 font-mono text-[10px] text-[var(--text-secondary)]">
            ⌘K
          </kbd>
        </button>

        <button
          type="button"
          onClick={onOpenCommandPalette}
          aria-label="快速跳转模块"
          className="inline-flex md:hidden h-8 w-8 items-center justify-center rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-input)] text-[var(--text-secondary)]"
        >
          <Search className="h-4 w-4" />
        </button>

        {/* 亮色 / 暗色 / 跟随系统三态分段切换器 */}
        <div
          role="group"
          aria-label="界面主题切换"
          data-testid="theme-switcher"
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

        {/* 本地算力状态徽标 */}
        <button
          type="button"
          onClick={handleComputeClick}
          disabled={!canAccessAdmin && !canJumpSystemCenter}
          title={
            canAccessAdmin
              ? '前往后台系统中心查看硬件与 8×NPU 实时遥测'
              : canJumpSystemCenter
                ? '查看系统中心与本地 8×NPU 实时遥测'
                : `${computeLabel}（当前节点运行正常）`
          }
          className={`hidden sm:inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1.5 text-xs font-medium text-[var(--text-secondary)] transition-colors ${
            canAccessAdmin || canJumpSystemCenter
              ? 'hover:border-[var(--border-strong)] hover:text-[var(--text-primary)]'
              : 'cursor-default opacity-90'
          }`}
        >
          <span
            className="h-2 w-2 rounded-full"
            style={{ backgroundColor: computeOnline ? 'var(--status-ok)' : 'var(--status-warn)' }}
          />
          <Cpu className="h-3.5 w-3.5 text-[var(--text-muted)]" />
          <span className="hidden 2xl:inline max-w-[140px] truncate">{computeLabel}</span>
        </button>

        {/* 管理员快捷入口 */}
        {canAccessAdmin && (
          <button
            type="button"
            onClick={() => navigate('/admin/overview')}
            title="进入后台管理中心"
            className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2.5 py-1.5 text-xs font-medium text-[var(--accent)] hover:bg-[var(--accent)] hover:text-[var(--accent-fg)] transition-colors"
          >
            <ShieldCheck className="h-3.5 w-3.5" />
            <span className="hidden sm:inline">后台管理</span>
          </button>
        )}

        {/* 全局系统任务中心（活跃任务计数 + 未读完成提醒 + 悬浮面板） */}
        <GlobalTaskCenter />

        {/* 实时积分余额胶囊 */}
        {user && (
          <button
            type="button"
            onClick={() => navigate('/member-center?tab=overview')}
            title="查看我的积分余额与收支明细"
            className={`inline-flex items-center gap-1.5 rounded-lg border px-2.5 py-1.5 text-xs font-medium transition-colors ${
              bootstrap.points_billing_enabled && Number(user.points_balance ?? user.credits ?? 0) <= 0
                ? 'border-[var(--status-err)]/50 bg-[var(--status-err-soft)] text-[var(--status-err)]'
                : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-primary)] hover:border-[var(--border-strong)]'
            }`}
          >
            <Coins className="h-3.5 w-3.5 text-[var(--accent)]" />
            <span className="font-mono font-semibold">
              {Number(user.points_balance ?? user.credits ?? 0).toLocaleString()}
            </span>
            <span className="hidden sm:inline text-[11px] text-[var(--text-muted)]">分</span>
            {!bootstrap.points_billing_enabled && (
              <span className="hidden md:inline rounded bg-[var(--status-ok-soft)] px-1 py-0.2 text-[10px] font-medium text-[var(--status-ok)]">
                限免
              </span>
            )}
          </button>
        )}

        {/* 登录 / 头像快捷按钮 */}
        {user ? (
          <button
            type="button"
            onClick={() => navigate('/member-center')}
            className="inline-flex items-center gap-2 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--border-strong)] transition-colors"
          >
            <span className="flex h-6 w-6 items-center justify-center rounded-md bg-[var(--accent)] text-[11px] font-semibold text-[var(--accent-fg)]">
              {(user.nickname || user.username).slice(0, 1).toUpperCase()}
            </span>
            <span className="hidden sm:inline max-w-[96px] truncate">{user.nickname || user.username}</span>
          </button>
        ) : (
          <button
            type="button"
            onClick={() => openAuthModal('login')}
            className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--accent)] px-3 py-1.5 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] transition-colors"
          >
            <LogIn className="h-3.5 w-3.5" />
            <span>登录</span>
          </button>
        )}
      </div>
    </header>
  );
};
