import React, { useMemo } from 'react';
import { NavLink } from 'react-router-dom';
import { PanelLeftClose, PanelLeftOpen, ShieldCheck, Sparkles, X } from 'lucide-react';
import { useAuth } from '@/contexts/AuthContext';
import { useEscapeKey } from '@/lib/useEscapeKey';
import { getVisibleGroupedModules } from '@/routes/modules';
import { getModuleIcon } from '@/routes/icons';
import { CreatorSpaceMenu } from './CreatorSpaceMenu';

interface SidebarProps {
  collapsed: boolean;
  mobileOpen: boolean;
  onToggleCollapse: () => void;
  onCloseMobile: () => void;
}

/** 原创极简建筑感几何靛蓝品牌徽标 */
const BrandGeometricMark: React.FC = () => (
  <svg
    viewBox="0 0 32 32"
    fill="none"
    aria-hidden="true"
    className="h-8 w-8 shrink-0"
  >
    <rect x="2" y="2" width="28" height="28" rx="8" fill="var(--accent)" />
    <path
      d="M16 7.5L23.5 11.8V20.2L16 24.5L8.5 20.2V11.8L16 7.5Z"
      stroke="var(--accent-fg)"
      strokeWidth="1.75"
      strokeLinejoin="round"
    />
    <path
      d="M16 7.5V16M16 16L23.5 11.8M16 16L8.5 11.8M16 16V24.5"
      stroke="var(--accent-fg)"
      strokeOpacity="0.72"
      strokeWidth="1.5"
      strokeLinecap="round"
    />
  </svg>
);

/**
 * 左侧主导航栏：桌面端 240px/68px 展开折叠 + 移动端抽屉
 * 承载 5 大业务分组全量 21 个一级功能模块
 */
export const Sidebar: React.FC<SidebarProps> = ({
  collapsed,
  mobileOpen,
  onToggleCollapse,
  onCloseMobile,
}) => {
  const { bootstrap, user } = useAuth();
  useEscapeKey(mobileOpen, onCloseMobile);

  const visibleGroups = useMemo(
    () => getVisibleGroupedModules(bootstrap, user).filter((g) => g.items.length > 0),
    [bootstrap, user],
  );
  const canAccessAdmin = Boolean(user?.can_access_admin || user?.role === 'admin');

  const renderContent = (isCompact: boolean) => (
    <div className="flex h-full flex-col bg-[var(--bg-sidebar)] text-[var(--text-primary)]">
      {/* 顶部品牌与折叠栏 */}
      <div
        className={`flex h-14 shrink-0 items-center border-b border-[var(--border-subtle)] px-3 ${
          isCompact ? 'justify-center' : 'justify-between gap-2'
        }`}
      >
        <div className="flex min-w-0 items-center gap-2.5">
          <BrandGeometricMark />
          {!isCompact && (
            <div className="min-w-0">
              <div className="truncate text-[14px] font-semibold tracking-tight text-[var(--text-primary)]">
                {bootstrap.brand_name}
              </div>
              <div className="truncate text-[11px] text-[var(--text-muted)]">
                {bootstrap.brand_subtitle}
              </div>
            </div>
          )}
        </div>

        {!isCompact && (
          <>
            <button
              type="button"
              onClick={onToggleCollapse}
              title="折叠侧边栏"
              className="hidden lg:inline-flex h-7 w-7 items-center justify-center rounded-lg text-[var(--text-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)] transition-colors"
            >
              <PanelLeftClose className="h-4 w-4" />
            </button>
            <button
              type="button"
              onClick={onCloseMobile}
              title="关闭导航"
              className="inline-flex lg:hidden h-7 w-7 items-center justify-center rounded-lg text-[var(--text-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
            >
              <X className="h-4 w-4" />
            </button>
          </>
        )}
      </div>

      {/* 折叠态展开触发条 */}
      {isCompact && (
        <div className="hidden lg:flex justify-center border-b border-[var(--border-subtle)] py-1.5">
          <button
            type="button"
            onClick={onToggleCollapse}
            title="展开侧边栏"
            className="inline-flex h-7 w-7 items-center justify-center rounded-lg text-[var(--text-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)] transition-colors"
          >
            <PanelLeftOpen className="h-4 w-4" />
          </button>
        </div>
      )}

      {/* 中部按可见性配置动态过滤后的业务模块导航 */}
      <nav aria-label="主业务模块导航" className="flex-1 overflow-y-auto px-2 py-3 space-y-4">
        {visibleGroups.map(({ group, items }) => (
          <div key={group.id}>
            {!isCompact ? (
              <div className="mb-1.5 flex items-center justify-between px-2.5">
                <span className="text-[11px] font-semibold tracking-wider text-[var(--text-muted)] uppercase">
                  {group.label}
                </span>
                <span className="font-mono text-[10px] text-[var(--text-muted)] opacity-70">
                  {items.length}
                </span>
              </div>
            ) : (
              <div className="mx-auto mb-1.5 h-px w-6 bg-[var(--border-subtle)]" />
            )}

            <ul className="space-y-0.5">
              {items.map((mod) => {
                const Icon = getModuleIcon(mod.icon);
                const isAvatar = mod.accentVariant === 'avatar';
                return (
                  <li key={mod.slug}>
                    <NavLink
                      to={mod.path}
                      onClick={onCloseMobile}
                      title={isCompact ? `${mod.code} ${mod.name}` : undefined}
                      className={({ isActive }) => {
                        const activeStyle = isAvatar
                          ? 'bg-[var(--avatar-surface)] text-[var(--avatar-accent)] border-[var(--avatar-border)] font-medium'
                          : 'bg-[var(--accent-soft)] text-[var(--accent)] border-[var(--accent-border)] font-medium';
                        const idleStyle =
                          'border-transparent text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]';
                        return `group flex items-center rounded-lg border text-[13px] transition-colors ${
                          isCompact ? 'justify-center px-2 py-2' : 'gap-2.5 px-2.5 py-1.5'
                        } ${isActive ? activeStyle : idleStyle}`;
                      }}
                    >
                      <Icon className="h-4 w-4 shrink-0" />
                      {!isCompact && (
                        <>
                          <span className="flex-1 truncate">{mod.name}</span>
                          <span className="font-mono text-[10px] opacity-60 group-hover:opacity-90">
                            {mod.code}
                          </span>
                        </>
                      )}
                    </NavLink>
                  </li>
                );
              })}
            </ul>
          </div>
        ))}
      </nav>

      {/* 全员常驻快捷入口：v2.0 真实端到端成品验收展厅 */}
      <div className="border-t border-[var(--border-subtle)] px-2.5 pt-2.5 pb-1">
        <NavLink
          to="/showcase"
          onClick={onCloseMobile}
          title={isCompact ? 'v2.0 成品验收展厅' : undefined}
          className={({ isActive }) =>
            `group flex items-center rounded-xl border text-[13px] font-medium transition-colors ${
              isCompact ? 'justify-center p-2' : 'gap-2.5 px-3 py-2'
            } ${
              isActive
                ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-primary)] hover:border-[var(--border-strong)] hover:bg-[var(--bg-hover)]'
            }`
          }
        >
          <Sparkles className="h-4 w-4 shrink-0 text-[var(--accent)]" />
          {!isCompact && (
            <>
              <span className="flex-1 truncate">v2.0 成品展厅</span>
              <span className="rounded bg-[var(--status-ok-soft)] px-1.5 py-0.5 font-mono text-[10px] text-[var(--status-ok)]">
                32
              </span>
            </>
          )}
        </NavLink>
      </div>

      {/* 管理员专属入口：进入后台管理 */}
      {canAccessAdmin && (
        <div className="border-t border-[var(--border-subtle)] px-2.5 pt-2.5 pb-1">
          <NavLink
            to="/admin/overview"
            onClick={onCloseMobile}
            title={isCompact ? '进入后台管理' : undefined}
            className={`group flex items-center rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] text-[13px] font-semibold text-[var(--accent)] hover:bg-[var(--accent)] hover:text-[var(--accent-fg)] transition-colors ${
              isCompact ? 'justify-center p-2' : 'gap-2.5 px-3 py-2'
            }`}
          >
            <ShieldCheck className="h-4 w-4 shrink-0" />
            {!isCompact && (
              <>
                <span className="flex-1 truncate">进入后台管理</span>
                <span className="rounded bg-[var(--bg-surface)]/80 px-1.5 py-0.5 font-mono text-[10px] text-[var(--accent)] group-hover:bg-[var(--accent-fg)]/20 group-hover:text-[var(--accent-fg)]">
                  ADMIN
                </span>
              </>
            )}
          </NavLink>
        </div>
      )}

      {/* 底部创作者空间 + 动态版权 */}
      <CreatorSpaceMenu collapsed={isCompact} onNavigate={onCloseMobile} />
    </div>
  );

  return (
    <>
      {/* 桌面端固定侧栏 */}
      <aside
        className={`relative z-30 hidden lg:block shrink-0 border-r border-[var(--border-subtle)] transition-[width] duration-200 ${
          collapsed ? 'w-[68px]' : 'w-[240px]'
        }`}
      >
        {renderContent(collapsed)}
      </aside>

      {/* 移动端抽屉 */}
      {mobileOpen && (
        <div className="fixed inset-0 z-50 flex lg:hidden">
          <div
            className="fixed inset-0 bg-[var(--bg-overlay)] backdrop-blur-[2px]"
            onClick={onCloseMobile}
            aria-hidden="true"
          />
          <aside className="relative z-10 h-full w-[264px] border-r border-[var(--border-subtle)] shadow-[var(--shadow-popover)]">
            {renderContent(false)}
          </aside>
        </div>
      )}
    </>
  );
};
