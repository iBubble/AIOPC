import React from 'react';
import { Shield, ShieldCheck, Users } from 'lucide-react';
import type { RoleItem } from '../api/coreApi';

interface RoleListPanelProps {
  roles: RoleItem[];
  selectedId: string;
  loading: boolean;
  onSelect: (role: RoleItem) => void;
}

/** 左侧角色列表面板（展示内置角色标识、状态、关联人数与权限总数） */
export const RoleListPanel: React.FC<RoleListPanelProps> = ({
  roles,
  selectedId,
  loading,
  onSelect,
}) => {
  return (
    <aside className="studio-card rounded-2xl p-3.5 lg:col-span-4 space-y-2.5">
      <div className="flex items-center justify-between border-b border-[var(--border-subtle)] px-1 pb-2.5">
        <div className="flex items-center gap-2 text-xs font-semibold text-[var(--text-primary)]">
          <ShieldCheck className="h-4 w-4 text-[var(--accent)]" />
          <span>平台角色目录</span>
        </div>
        <span className="font-mono text-[11px] text-[var(--text-muted)]">{roles.length} 个角色</span>
      </div>

      {loading && roles.length === 0 ? (
        <div className="py-10 text-center text-xs text-[var(--text-muted)]">正在加载角色列表...</div>
      ) : roles.length === 0 ? (
        <div className="py-10 text-center text-xs text-[var(--text-muted)]">暂无角色数据</div>
      ) : (
        <div className="space-y-2">
          {roles.map((role) => {
            const active = role.id === selectedId;
            const permCount = role.permissions?.length ?? role.permission_count ?? 0;
            const disabled = (role.status || 'active').toLowerCase() !== 'active';

            return (
              <button
                key={role.id}
                type="button"
                onClick={() => onSelect(role)}
                className={`w-full rounded-xl border p-3 text-left transition-colors ${
                  active
                    ? 'border-[var(--accent-border)] bg-[var(--accent-soft)]'
                    : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] hover:border-[var(--border-strong)] hover:bg-[var(--bg-hover)]'
                }`}
              >
                <div className="flex items-start justify-between gap-2">
                  <div className="min-w-0">
                    <div className="flex items-center gap-1.5">
                      <span className="truncate text-xs font-semibold text-[var(--text-primary)]">{role.name}</span>
                      {disabled && (
                        <span className="rounded bg-[var(--status-err-soft)] px-1.5 py-0.5 text-[10px] font-medium text-[var(--status-err)]">
                          已停用
                        </span>
                      )}
                    </div>
                    <div className="mt-0.5 font-mono text-[11px] text-[var(--text-muted)]">{role.code}</div>
                  </div>
                  <span
                    className={`inline-flex shrink-0 items-center gap-1 rounded-full border px-2 py-0.5 text-[10px] font-medium ${
                      role.is_system
                        ? 'border-[var(--accent-border)] bg-[var(--bg-surface)] text-[var(--accent)]'
                        : 'border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-secondary)]'
                    }`}
                  >
                    {role.is_system && <Shield className="h-2.5 w-2.5" />}
                    <span>{role.is_system ? '内置系统' : '自定义'}</span>
                  </span>
                </div>

                {role.description && (
                  <p className="mt-1.5 line-clamp-2 text-[11px] leading-relaxed text-[var(--text-secondary)]">
                    {role.description}
                  </p>
                )}

                <div className="mt-2.5 flex items-center justify-between text-[11px] text-[var(--text-muted)]">
                  <span className="inline-flex items-center gap-1">
                    <Users className="h-3 w-3" />
                    <span>关联 {role.user_count ?? 0} 人</span>
                  </span>
                  <span className="font-mono font-medium text-[var(--text-secondary)]">{permCount} 项权限</span>
                </div>
              </button>
            );
          })}
        </div>
      )}
    </aside>
  );
};
