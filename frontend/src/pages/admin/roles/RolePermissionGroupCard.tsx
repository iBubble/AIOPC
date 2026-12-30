import React from 'react';
import { CheckSquare, Lock, Square } from 'lucide-react';
import { SUPER_ADMIN_LOCKED_PERMS, type PermissionGroup } from './roleConstants';

interface RolePermissionGroupCardProps {
  group: PermissionGroup;
  isSuperAdmin: boolean;
  canManage: boolean;
  selectedSet: Set<string>;
  onTogglePerm: (code: string) => void;
  onToggleGroup: (codes: string[], selectAll: boolean) => void;
}

/** 单个后台模块细粒度权限点卡片（区分菜单查看与操作管理） */
export const RolePermissionGroupCard: React.FC<RolePermissionGroupCardProps> = ({
  group,
  isSuperAdmin,
  canManage,
  selectedSet,
  onTogglePerm,
  onToggleGroup,
}) => {
  const selectableCodes = group.items
    .filter((p) => !(isSuperAdmin && SUPER_ADMIN_LOCKED_PERMS.has(p.code)))
    .map((p) => p.code);
  const allSelected = group.items.every((p) => selectedSet.has(p.code));
  const checkedCount = group.items.filter((p) => selectedSet.has(p.code)).length;

  return (
    <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5">
      <div className="mb-2.5 flex items-center justify-between gap-2">
        <div className="flex items-center gap-2 text-xs font-semibold text-[var(--text-primary)]">
          <span>{group.label}</span>
          <span className="font-mono text-[11px] font-normal text-[var(--text-muted)]">
            ({checkedCount}/{group.items.length})
          </span>
        </div>
        {canManage && selectableCodes.length > 0 && (
          <button
            type="button"
            onClick={() => onToggleGroup(selectableCodes, !allSelected)}
            className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-1 text-[11px] font-medium text-[var(--text-secondary)] hover:text-[var(--accent)] transition-colors"
          >
            {allSelected ? <CheckSquare className="h-3 w-3 text-[var(--accent)]" /> : <Square className="h-3 w-3" />}
            <span>{allSelected ? '取消本组' : '全选本组'}</span>
          </button>
        )}
      </div>

      <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
        {group.items.map((perm) => {
          const checked = selectedSet.has(perm.code);
          const locked = isSuperAdmin && SUPER_ADMIN_LOCKED_PERMS.has(perm.code);
          const isFrontMenu = perm.kind === 'front_menu' || perm.code.startsWith('menu:');
          const isMenu = perm.kind === 'menu';
          const badgeLabel = isFrontMenu ? '前台菜单' : isMenu ? '菜单查看' : '操作管理';
          const badgeCls = isFrontMenu
            ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]'
            : isMenu
              ? 'bg-[var(--accent-soft)] text-[var(--accent)]'
              : 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]';
          return (
            <label
              key={perm.code}
              className={`flex items-start gap-2.5 rounded-xl border p-2.5 text-xs transition-colors ${
                checked ? 'border-[var(--accent-border)] bg-[var(--bg-surface)]' : 'border-[var(--border-subtle)] bg-[var(--bg-surface)] opacity-85'
              } ${canManage && !locked ? 'cursor-pointer hover:border-[var(--border-strong)]' : 'cursor-default'}`}
            >
              <input
                type="checkbox"
                checked={checked}
                disabled={!canManage || locked}
                onChange={() => onTogglePerm(perm.code)}
                className="mt-0.5 h-3.5 w-3.5 accent-[var(--accent)]"
              />
              <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-center gap-1.5">
                  <span className="font-medium text-[var(--text-primary)]">{perm.name}</span>
                  <span className={`rounded px-1.5 py-0.5 text-[10px] font-medium ${badgeCls}`}>
                    {badgeLabel}
                  </span>
                  {locked && <Lock className="h-3 w-3 text-[var(--text-muted)]" />}
                </div>
                <div className="mt-0.5 font-mono text-[10px] text-[var(--text-muted)]">{perm.code}</div>
                {perm.description && (
                  <div className="mt-1 text-[11px] leading-snug text-[var(--text-secondary)]">{perm.description}</div>
                )}
              </div>
            </label>
          );
        })}
      </div>
    </div>
  );
};
