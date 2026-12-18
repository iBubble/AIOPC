import React, { useMemo } from 'react';
import { NavLink, useNavigate } from 'react-router-dom';
import { ArrowLeft, PanelLeftClose, PanelLeftOpen, ShieldCheck, X } from 'lucide-react';
import { useAuth } from '@/contexts/AuthContext';
import { useEscapeKey } from '@/lib/useEscapeKey';
import { getModuleIcon } from '@/routes/icons';
import { getVisibleAdminNavGroups } from './adminNav';

interface AdminSidebarProps {
  collapsed: boolean;
  mobileOpen: boolean;
  onToggleCollapse: () => void;
  onCloseMobile: () => void;
}

/** 后台管理左侧导航栏：按 RBAC 权限过滤 3 分组 9 板块，支持桌面折叠与移动端抽屉 */
export const AdminSidebar: React.FC<AdminSidebarProps> = ({
  collapsed,
  mobileOpen,
  onToggleCollapse,
  onCloseMobile,
}) => {
  const { user, bootstrap } = useAuth();
  const navigate = useNavigate();
  useEscapeKey(mobileOpen, onCloseMobile);

  const visibleGroups = useMemo(() => getVisibleAdminNavGroups(user), [user]);

  const renderContent = (isCompact: boolean) => (
    <div className="flex h-full flex-col bg-[var(--bg-sidebar)] text-[var(--text-primary)]">
      {/* 顶部后台控制台标识 */}
      <div
        className={`flex h-14 shrink-0 items-center border-b border-[var(--border-subtle)] px-3 ${
          isCompact ? 'justify-center' : 'justify-between gap-2'
        }`}
      >
        <div className="flex min-w-0 items-center gap-2.5">
          <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-[var(--accent)] text-[var(--accent-fg)] shadow-sm">
            <ShieldCheck className="h-4 w-4" />
          </div>
          {!isCompact && (
            <div className="min-w-0">
              <div className="truncate text-[14px] font-semibold tracking-tight text-[var(--text-primary)]">
                后台管理中心
              </div>
              <div className="truncate text-[11px] text-[var(--text-muted)]">
                {bootstrap.brand_name} · ADMIN
              </div>
            </div>
          )}
        </div>

        {!isCompact && (
          <>
            <button
              type="button"
              onClick={onToggleCollapse}
              title="折叠后台导航栏"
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

      {isCompact && (
        <div className="hidden lg:flex justify-center border-b border-[var(--border-subtle)] py-1.5">
          <button
            type="button"
            onClick={onToggleCollapse}
            title="展开后台导航栏"
            className="inline-flex h-7 w-7 items-center justify-center rounded-lg text-[var(--text-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)] transition-colors"
          >
            <PanelLeftOpen className="h-4 w-4" />
          </button>
        </div>
      )}

      {/* 按权限过滤的后台分组菜单 */}
      <nav aria-label="后台管理导航" className="flex-1 overflow-y-auto px-2 py-3 space-y-4">
        {visibleGroups.map(({ group, items }) => (
          <div key={group.id}>
            {!isCompact ? (
              <div className="mb-1.5 flex items-center justify-between px-2.5">
                <span className="text-[11px] font-semibold tracking-wider text-[var(--text-muted)] uppercase">
                  {group.label}
                </span>
                <span className="font-mono text-[10px] text-[var(--text-muted)] opacity-70">{items.length}</span>
              </div>
            ) : (
              <div className="mx-auto mb-1.5 h-px w-6 bg-[var(--border-subtle)]" />
            )}

            <ul className="space-y-0.5">
              {items.map((item) => {
                const Icon = getModuleIcon(item.icon);
                return (
                  <li key={item.key}>
                    <NavLink
                      to={item.path}
                      onClick={onCloseMobile}
                      title={isCompact ? item.title : undefined}
                      className={({ isActive }) =>
                        `group flex items-center rounded-lg border text-[13px] transition-colors ${
                          isCompact ? 'justify-center px-2 py-2' : 'gap-2.5 px-2.5 py-2'
                        } ${
                          isActive
                            ? 'bg-[var(--accent-soft)] text-[var(--accent)] border-[var(--accent-border)] font-medium'
                            : 'border-transparent text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]'
                        }`
                      }
                    >
                      <Icon className="h-4 w-4 shrink-0" />
                      {!isCompact && <span className="flex-1 truncate">{item.title}</span>}
                    </NavLink>
                  </li>
                );
              })}
            </ul>
          </div>
        ))}
      </nav>

      {/* 底部返回创作工作台 */}
      <div className="border-t border-[var(--border-subtle)] p-2.5 space-y-2">
        <button
          type="button"
          onClick={() => {
            onCloseMobile();
            navigate('/ai-assistant');
          }}
          title={isCompact ? '返回创作工作台' : undefined}
          className={`flex w-full items-center rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-xs font-medium text-[var(--text-primary)] hover:border-[var(--border-strong)] hover:bg-[var(--bg-hover)] transition-colors ${
            isCompact ? 'justify-center p-2' : 'gap-2 px-3 py-2'
          }`}
        >
          <ArrowLeft className="h-4 w-4 shrink-0 text-[var(--accent)]" />
          {!isCompact && <span className="truncate">返回创作工作台</span>}
        </button>

        {!isCompact && (
          <div className="px-1 text-[10px] text-[var(--text-muted)] truncate" title={bootstrap.copyright_text}>
            {bootstrap.copyright_text}
          </div>
        )}
      </div>
    </div>
  );

  return (
    <>
      <aside
        className={`relative z-30 hidden lg:block shrink-0 border-r border-[var(--border-subtle)] transition-[width] duration-200 ${
          collapsed ? 'w-[68px]' : 'w-[240px]'
        }`}
      >
        {renderContent(collapsed)}
      </aside>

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
