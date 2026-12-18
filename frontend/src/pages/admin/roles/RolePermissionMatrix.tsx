import React from 'react';
import { Loader2, Lock, Save, ShieldAlert } from 'lucide-react';
import { InlineDeleteConfirm } from '@/components/common/InlineDeleteConfirm';
import type { RoleItem } from '../api/coreApi';
import { type PermissionGroup } from './roleConstants';
import { RolePermissionGroupCard } from './RolePermissionGroupCard';

interface RolePermissionMatrixProps {
  role: RoleItem | null;
  groups: PermissionGroup[];
  draftName: string;
  draftDesc: string;
  draftStatus: string;
  draftPerms: string[];
  dirty: boolean;
  saving: boolean;
  canManage: boolean;
  onChangeName: (v: string) => void;
  onChangeDesc: (v: string) => void;
  onChangeStatus: (v: string) => void;
  onTogglePerm: (code: string) => void;
  onToggleGroup: (codes: string[], selectAll: boolean) => void;
  onSave: () => Promise<void>;
  onDelete: (role: RoleItem) => Promise<void>;
}

/** 右侧角色属性与细粒度 RBAC 权限点分组勾选矩阵 */
export const RolePermissionMatrix: React.FC<RolePermissionMatrixProps> = ({
  role,
  groups,
  draftName,
  draftDesc,
  draftStatus,
  draftPerms,
  dirty,
  saving,
  canManage,
  onChangeName,
  onChangeDesc,
  onChangeStatus,
  onTogglePerm,
  onToggleGroup,
  onSave,
  onDelete,
}) => {
  if (!role) {
    return (
      <section className="studio-card rounded-2xl p-10 text-center text-xs text-[var(--text-muted)] lg:col-span-8">
        请在左侧选择一个角色以查看或配置权限点
      </section>
    );
  }

  const isSuperAdmin = role.code === 'super_admin';
  const selectedSet = new Set(draftPerms);

  return (
    <section className="studio-card rounded-2xl p-5 lg:col-span-8 space-y-5">
      <div className="flex flex-wrap items-start justify-between gap-3 border-b border-[var(--border-subtle)] pb-4">
        <div className="space-y-1">
          <div className="flex items-center gap-2">
            <h2 className="text-base font-semibold text-[var(--text-primary)]">{role.name}</h2>
            <span className="rounded-md border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-0.5 font-mono text-[11px] text-[var(--text-muted)]">{role.code}</span>
          </div>
          <p className="text-xs text-[var(--text-secondary)]">
            已分配 <strong className="font-mono text-[var(--accent)]">{draftPerms.length}</strong> 项细粒度权限 · 关联 {role.user_count ?? 0} 位用户
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {role.is_system ? (
            <button type="button" disabled title="内置系统角色受保护不可删除" className="inline-flex cursor-not-allowed items-center gap-1 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs text-[var(--text-muted)] opacity-60">
              <Lock className="h-3.5 w-3.5" /><span>内置角色不可删除</span>
            </button>
          ) : canManage ? (
            <InlineDeleteConfirm label="删除自定义角色" confirmLabel="确认删除" title="删除该自定义角色" onConfirm={() => onDelete(role)} />
          ) : null}

          {canManage && (
            <button type="button" disabled={saving || !dirty} onClick={() => void onSave()} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-1.5 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:cursor-not-allowed disabled:opacity-50 transition-colors">
              {saving ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Save className="h-3.5 w-3.5" />}
              <span>{saving ? '保存中...' : '一键保存权限'}</span>
            </button>
          )}
        </div>
      </div>

      <div className="grid grid-cols-1 gap-3 sm:grid-cols-3 text-xs">
        <label className="block space-y-1">
          <span className="font-medium text-[var(--text-secondary)]">角色名称</span>
          <input disabled={!canManage} value={draftName} onChange={(e) => onChangeName(e.target.value)} className="studio-input w-full rounded-xl px-3 py-2 disabled:opacity-60" />
        </label>
        <label className="block space-y-1">
          <span className="font-medium text-[var(--text-secondary)]">启用状态</span>
          <select disabled={!canManage || isSuperAdmin} value={draftStatus} onChange={(e) => onChangeStatus(e.target.value)} className="studio-input w-full rounded-xl px-3 py-2 disabled:opacity-60">
            <option value="active">正常启用</option>
            <option value="disabled">已停用</option>
          </select>
        </label>
        <label className="block space-y-1">
          <span className="font-medium text-[var(--text-secondary)]">角色说明</span>
          <input disabled={!canManage} value={draftDesc} onChange={(e) => onChangeDesc(e.target.value)} placeholder="描述适用职责范围" className="studio-input w-full rounded-xl px-3 py-2 disabled:opacity-60" />
        </label>
      </div>

      {isSuperAdmin && (
        <div className="flex items-center gap-2 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3.5 py-2 text-xs text-[var(--accent)]">
          <ShieldAlert className="h-4 w-4 shrink-0" />
          <span>超级管理员受系统安全锁定：禁止停用，且「进入管理后台」与「管理角色权限」核心权限点不可移除。</span>
        </div>
      )}

      <div className="space-y-3">
        {groups.map((group) => (
          <RolePermissionGroupCard
            key={group.module} group={group} isSuperAdmin={isSuperAdmin} canManage={canManage}
            selectedSet={selectedSet} onTogglePerm={onTogglePerm} onToggleGroup={onToggleGroup}
          />
        ))}
      </div>
    </section>
  );
};
