import React from 'react';
import { LayoutGrid, RotateCcw } from 'lucide-react';
import { getModuleIcon } from '@/routes/icons';
import { ALL_MODULES, GROUPED_MODULES } from '@/routes/modules';
import { buildDefaultNavSwitches } from './settingsDefaults';

interface NavSwitchesMatrixCardProps {
  navSwitches: Record<string, boolean>;
  canManage: boolean;
  onChange: (next: Record<string, boolean>) => void;
}

/** 前台创作者工作台 21 个模块侧栏显隐开关矩阵 */
export const NavSwitchesMatrixCard: React.FC<NavSwitchesMatrixCardProps> = ({
  navSwitches,
  canManage,
  onChange,
}) => {
  const isEnabled = (slug: string, defaultVisible?: boolean) =>
    Object.prototype.hasOwnProperty.call(navSwitches, slug)
      ? Boolean(navSwitches[slug])
      : defaultVisible !== false;

  const visibleCount = ALL_MODULES.filter((m) => isEnabled(m.slug, m.defaultSidebarVisible)).length;

  const toggleModule = (slug: string, nextVal: boolean) => {
    onChange({ ...navSwitches, [slug]: nextVal });
  };

  return (
    <section className="studio-card rounded-2xl p-5 space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--border-subtle)] pb-3">
        <div className="flex items-center gap-2">
          <LayoutGrid className="h-4 w-4 text-[var(--accent)]" />
          <div>
            <h2 className="text-sm font-semibold text-[var(--text-primary)]">前台工作台默认导航显隐矩阵</h2>
            <p className="text-[11px] text-[var(--text-muted)]">
              配置默认全局兜底显隐状态（当前显示 {visibleCount} / {ALL_MODULES.length} 项）；已登录用户的菜单访问权限由「角色权限」精细控制
            </p>
          </div>
        </div>
        {canManage && (
          <button
            type="button"
            onClick={() => onChange(buildDefaultNavSwitches())}
            className="inline-flex items-center gap-1 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs font-medium text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
          >
            <RotateCcw className="h-3.5 w-3.5" />
            <span>恢复默认显隐</span>
          </button>
        )}
      </div>

      <div className="space-y-4">
        {GROUPED_MODULES.map(({ group, items }) => (
          <div key={group.id} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5">
            <div className="mb-2.5 flex items-center justify-between">
              <div className="text-xs font-semibold text-[var(--text-primary)]">
                {group.label}
                <span className="ml-2 font-mono text-[10px] font-normal text-[var(--text-muted)]">{group.enLabel}</span>
              </div>
              <span className="font-mono text-[11px] text-[var(--text-muted)]">
                {items.filter((m) => isEnabled(m.slug, m.defaultSidebarVisible)).length}/{items.length} 显示
              </span>
            </div>

            <div className="grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-3">
              {items.map((mod) => {
                const Icon = getModuleIcon(mod.icon);
                const enabled = isEnabled(mod.slug, mod.defaultSidebarVisible);
                return (
                  <label
                    key={mod.slug}
                    className={`flex items-center justify-between gap-2.5 rounded-xl border px-3 py-2 text-xs transition-colors ${
                      enabled
                        ? 'border-[var(--accent-border)] bg-[var(--bg-surface)]'
                        : 'border-[var(--border-subtle)] bg-[var(--bg-surface)] opacity-75'
                    } ${canManage ? 'cursor-pointer hover:border-[var(--border-strong)]' : 'cursor-default'}`}
                  >
                    <div className="flex min-w-0 items-center gap-2">
                      <Icon className={`h-4 w-4 shrink-0 ${enabled ? 'text-[var(--accent)]' : 'text-[var(--text-muted)]'}`} />
                      <div className="min-w-0">
                        <div className="flex items-center gap-1.5">
                          <span className="font-mono text-[10px] text-[var(--text-muted)]">{mod.code}</span>
                          <span className="truncate font-medium text-[var(--text-primary)]">{mod.name}</span>
                        </div>
                        <div className="flex items-center gap-1.5 font-mono text-[10px] text-[var(--text-muted)]">
                          <span>{mod.slug}</span>
                          {mod.managedInAdmin && (
                            <span className="rounded bg-[var(--status-warn-soft)] px-1 text-[9px] text-[var(--status-warn)]">
                              默认后台纳管
                            </span>
                          )}
                        </div>
                      </div>
                    </div>

                    <input
                      type="checkbox"
                      disabled={!canManage}
                      checked={enabled}
                      onChange={(e) => toggleModule(mod.slug, e.target.checked)}
                      className="h-4 w-4 shrink-0 accent-[var(--accent)]"
                    />
                  </label>
                );
              })}
            </div>
          </div>
        ))}
      </div>
    </section>
  );
};
