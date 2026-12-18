import React from 'react';
import { Layers, ShieldCheck, Wrench } from 'lucide-react';
import { PageHeader } from '@/components/common/PageHeader';
import { getModuleIcon } from '@/routes/icons';
import { ADMIN_NAV_ITEMS, type AdminNavItem } from './adminNav';

interface AdminPlaceholderCardProps {
  item: AdminNavItem;
}

/** 统一后台模块占位容器（供 Wave 2 业务子页按名称无缝替换） */
const AdminPlaceholderCard: React.FC<AdminPlaceholderCardProps> = ({ item }) => {
  const Icon = getModuleIcon(item.icon);

  return (
    <div>
      <PageHeader
        eyebrow={item.eyebrow}
        title={item.title}
        subtitle={item.description}
        badge={
          <span className="inline-flex items-center gap-1 rounded-md border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2 py-0.5 font-mono text-[11px] font-medium text-[var(--accent)]">
            <ShieldCheck className="h-3 w-3" />
            <span>{item.permission}</span>
          </span>
        }
      />

      <div className="studio-card rounded-2xl p-6 sm:p-8">
        <div className="flex flex-col items-start gap-5 sm:flex-row sm:items-center">
          <div className="flex h-14 w-14 shrink-0 items-center justify-center rounded-2xl border border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]">
            <Icon className="h-7 w-7" />
          </div>

          <div className="min-w-0 flex-1 space-y-2">
            <div className="inline-flex items-center gap-1.5 rounded-full border border-[var(--status-warn)] bg-[var(--status-warn-soft)] px-3 py-0.5 text-xs font-medium text-[var(--status-warn)]">
              <Wrench className="h-3.5 w-3.5" />
              <span>Wave 2 模块装配中</span>
            </div>
            <h2 className="text-base font-semibold text-[var(--text-primary)]">
              {item.title}管理视图已就绪接入壳层
            </h2>
            <p className="text-sm leading-relaxed text-[var(--text-secondary)]">
              当前路由（<code className="font-mono text-xs text-[var(--accent)]">{item.path}</code>
              ）已完成 RBAC 权限校验、双主题布局容器与面包屑联动配置，待 Wave 2 业务工蜂装配交互页面后即可直接生效。
            </p>
          </div>
        </div>

        <div className="mt-6 grid grid-cols-1 gap-3 border-t border-[var(--border-subtle)] pt-5 sm:grid-cols-3">
          <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5">
            <div className="flex items-center gap-1.5 text-xs font-medium text-[var(--text-muted)]">
              <Layers className="h-3.5 w-3.5 text-[var(--accent)]" />
              <span>模块路由标识</span>
            </div>
            <div className="mt-1.5 font-mono text-xs font-semibold text-[var(--text-primary)]">{item.path}</div>
          </div>
          <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5">
            <div className="text-xs font-medium text-[var(--text-muted)]">准入 RBAC 权限码</div>
            <div className="mt-1.5 font-mono text-xs font-semibold text-[var(--text-primary)]">{item.permission}</div>
          </div>
          <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5">
            <div className="text-xs font-medium text-[var(--text-muted)]">当前装配阶段</div>
            <div className="mt-1.5 text-xs font-semibold text-[var(--accent)]">Wave 1 壳层已就绪 · 等待 Wave 2</div>
          </div>
        </div>
      </div>
    </div>
  );
};

function createPlaceholder(key: string): React.FC {
  const item = ADMIN_NAV_ITEMS.find((entry) => entry.key === key) ?? ADMIN_NAV_ITEMS[0];
  const Component: React.FC = () => <AdminPlaceholderCard item={item} />;
  Component.displayName = `AdminPlaceholder(${key})`;
  return Component;
}

export const AdminOverviewPlaceholder = createPlaceholder('overview');
export const AdminUsersPlaceholder = createPlaceholder('users');
export const AdminRolesPlaceholder = createPlaceholder('roles');
export const AdminPointsPlaceholder = createPlaceholder('points');
export const AdminSettingsPlaceholder = createPlaceholder('settings');
export const AdminModelsPlaceholder = createPlaceholder('models');
export const AdminPromptsPlaceholder = createPlaceholder('prompts');
export const AdminAssetsPlaceholder = createPlaceholder('assets');
export const AdminSystemCenterPlaceholder = createPlaceholder('system-center');
