import React, { useState } from 'react';
import { Lock, Plus, RefreshCw } from 'lucide-react';
import { PageHeader } from '@/components/common/PageHeader';
import { SplitScrollGrid, SplitScrollPane } from '@/components/common/SplitScrollLayout';
import { useAuth } from '@/contexts/AuthContext';
import { hasAdminPermission } from '@/pages/admin/adminNav';
import { CreateRoleModal } from './CreateRoleModal';
import { RoleListPanel } from './RoleListPanel';
import { RolePermissionMatrix } from './RolePermissionMatrix';
import { useRoleMatrix } from './useRoleMatrix';

/** 后台角色与 RBAC 细粒度权限矩阵管理页面 */
export const AdminRolesPage: React.FC = () => {
  const { user, refreshMe } = useAuth();
  const canManageRoles = hasAdminPermission(user, 'admin:roles:manage');
  const [createOpen, setCreateOpen] = useState(false);

  const matrix = useRoleMatrix(canManageRoles, refreshMe);

  return (
    <div className="space-y-5">
      <PageHeader
        eyebrow="ADMIN · RBAC MATRIX"
        title="角色权限"
        subtitle="配置系统内置角色与自定义职责角色的细粒度访问矩阵，全面控制前台 21 个工作台菜单与后台 20 项管理权限。"
        badge={!canManageRoles ? (
          <span className="inline-flex items-center gap-1 rounded-md border border-[var(--status-warn)] bg-[var(--status-warn-soft)] px-2 py-0.5 text-[11px] font-medium text-[var(--status-warn)]">
            <Lock className="h-3 w-3" /><span>只读查看模式</span>
          </span>
        ) : undefined}
        actions={
          <div className="flex items-center gap-2">
            <button type="button" disabled={matrix.loading} onClick={() => void matrix.loadData(matrix.selectedId)} className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--border-strong)]">
              <RefreshCw className={`h-3.5 w-3.5 text-[var(--accent)] ${matrix.loading ? 'animate-spin' : ''}`} />
              <span>刷新</span>
            </button>
            {canManageRoles && (
              <button type="button" onClick={() => setCreateOpen(true)} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]">
                <Plus className="h-3.5 w-3.5" /><span>新建自定义角色</span>
              </button>
            )}
          </div>
        }
      />

      {matrix.feedback && (
        <div className={`rounded-xl border px-4 py-2.5 text-xs ${matrix.feedback.ok ? 'border-[var(--status-ok)] bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : 'border-[var(--status-err)] bg-[var(--status-err-soft)] text-[var(--status-err)]'}`}>
          {matrix.feedback.text}
        </div>
      )}

      <SplitScrollGrid breakpoint="lg" gap="5">
        <SplitScrollPane className="lg:col-span-4">
          <RoleListPanel roles={matrix.roles} selectedId={matrix.selectedId} loading={matrix.loading} onSelect={matrix.syncDraft} />
        </SplitScrollPane>
        <SplitScrollPane className="lg:col-span-8">
          <RolePermissionMatrix
            role={matrix.selectedRole}
            frontGroups={matrix.frontGroups}
            adminGroups={matrix.adminGroups}
            draftName={matrix.draftName} draftDesc={matrix.draftDesc}
            draftStatus={matrix.draftStatus} draftPerms={matrix.draftPerms}
            dirty={matrix.dirty} saving={matrix.saving} canManage={canManageRoles}
            onChangeName={matrix.setDraftName} onChangeDesc={matrix.setDraftDesc}
            onChangeStatus={matrix.setDraftStatus} onTogglePerm={matrix.togglePerm}
            onToggleGroup={matrix.toggleGroup} onApplyFrontPreset={matrix.applyFrontMenuPreset}
            onSave={matrix.saveRole} onDelete={matrix.removeRole}
          />
        </SplitScrollPane>
      </SplitScrollGrid>

      <CreateRoleModal
        open={createOpen}
        permissions={matrix.permissions}
        onClose={() => setCreateOpen(false)}
        onCreated={(created) => {
          matrix.setFeedback({ ok: true, text: `已成功创建自定义角色「${created.name}」` });
          void matrix.loadData(created.id);
        }}
      />
    </div>
  );
};

export default AdminRolesPage;
