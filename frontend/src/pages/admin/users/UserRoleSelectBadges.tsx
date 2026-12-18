import React from 'react';
import type { RoleItem } from '../api/coreApi';

interface UserRoleSelectBadgesProps {
  roles: RoleItem[];
  selectedIds: string[];
  emptyTip?: string;
  onToggle: (roleId: string) => void;
}

export const USER_TIER_OPTIONS = [
  { value: 'free', label: '免费版 Free' },
  { value: 'pro', label: '专业版 Pro' },
  { value: 'studio', label: '工作室 Studio' },
  { value: 'enterprise', label: '企业版 Enterprise' },
];

/** 可复用的用户角色多选徽章组 */
export const UserRoleSelectBadges: React.FC<UserRoleSelectBadgesProps> = ({
  roles,
  selectedIds,
  emptyTip = '暂无可选角色（将由系统分配默认创作者角色）',
  onToggle,
}) => {
  if (roles.length === 0) {
    return (
      <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-[var(--text-muted)]">
        {emptyTip}
      </div>
    );
  }

  return (
    <div className="flex flex-wrap gap-2">
      {roles.map((r) => {
        const checked = selectedIds.includes(r.id);
        return (
          <button
            key={r.id}
            type="button"
            onClick={() => onToggle(r.id)}
            className={`rounded-lg border px-2.5 py-1 text-xs font-medium transition-colors ${
              checked
                ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
            }`}
          >
            {r.name}
          </button>
        );
      })}
    </div>
  );
};
