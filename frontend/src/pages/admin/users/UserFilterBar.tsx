import React from 'react';
import { RefreshCw, Search } from 'lucide-react';
import type { RoleItem } from '../api/coreApi';

interface UserFilterBarProps {
  q: string;
  statusFilter: string;
  roleFilter: string;
  roles: RoleItem[];
  loading: boolean;
  onChangeQ: (v: string) => void;
  onChangeStatus: (v: string) => void;
  onChangeRole: (v: string) => void;
  onSubmit: () => void;
}

const FALLBACK_ROLE_FILTERS = [
  { code: 'super_admin', name: '超级管理员' },
  { code: 'ops_admin', name: '运营管理员' },
  { code: 'asset_admin', name: '资产管理员' },
  { code: 'creator', name: '创作者' },
];

/** 用户列表多条件筛选栏 */
export const UserFilterBar: React.FC<UserFilterBarProps> = ({
  q,
  statusFilter,
  roleFilter,
  roles,
  loading,
  onChangeQ,
  onChangeStatus,
  onChangeRole,
  onSubmit,
}) => {
  const roleOptions = roles.length > 0 ? roles : FALLBACK_ROLE_FILTERS;

  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        onSubmit();
      }}
      className="studio-card flex flex-wrap items-center gap-2.5 rounded-2xl p-3.5"
    >
      <div className="relative min-w-[220px] flex-1">
        <Search className="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-[var(--text-muted)]" />
        <input
          value={q}
          onChange={(e) => onChangeQ(e.target.value)}
          placeholder="搜索用户名、昵称、手机号或邮箱..."
          className="studio-input w-full rounded-xl py-1.5 pl-8 pr-3 text-xs"
        />
      </div>
      <select
        value={statusFilter}
        onChange={(e) => onChangeStatus(e.target.value)}
        className="studio-input rounded-xl px-3 py-1.5 text-xs"
      >
        <option value="">全部账号状态</option>
        <option value="active">正常启用</option>
        <option value="disabled">已停用</option>
      </select>
      <select
        value={roleFilter}
        onChange={(e) => onChangeRole(e.target.value)}
        className="studio-input rounded-xl px-3 py-1.5 text-xs"
      >
        <option value="">全部绑定角色</option>
        {roleOptions.map((r) => (
          <option key={r.code} value={r.code}>
            {r.name}
          </option>
        ))}
      </select>
      <button
        type="submit"
        disabled={loading}
        className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-1.5 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--border-strong)]"
      >
        <RefreshCw className={`h-3.5 w-3.5 text-[var(--accent)] ${loading ? 'animate-spin' : ''}`} />
        <span>筛选</span>
      </button>
    </form>
  );
};
