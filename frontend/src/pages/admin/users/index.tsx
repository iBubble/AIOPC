import React, { useCallback, useEffect, useState } from 'react';
import { Lock, UserPlus } from 'lucide-react';
import { PageHeader } from '@/components/common/PageHeader';
import { useAuth } from '@/contexts/AuthContext';
import { hasAdminPermission } from '@/pages/admin/adminNav';
import {
  fetchAdminUsers,
  fetchRoles,
  kickAdminUser,
  updateAdminUser,
  type AdminUserItem,
  type RoleItem,
} from '../api/coreApi';
import { CreateUserModal } from './CreateUserModal';
import { EditUserModal } from './EditUserModal';
import { ResetPasswordModal } from './ResetPasswordModal';
import { UserFilterBar } from './UserFilterBar';
import { UserTable } from './UserTable';

/** 后台用户管理与角色绑定主页面 */
export const AdminUsersPage: React.FC = () => {
  const { user: currentUser } = useAuth();
  const canManageUsers = hasAdminPermission(currentUser, 'admin:users:manage');
  const canViewRoles = hasAdminPermission(currentUser, 'admin:roles:view');

  const [items, setItems] = useState<AdminUserItem[]>([]);
  const [roles, setRoles] = useState<RoleItem[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [q, setQ] = useState('');
  const [statusFilter, setStatusFilter] = useState('');
  const [roleFilter, setRoleFilter] = useState('');
  const [loading, setLoading] = useState(true);
  const [feedback, setFeedback] = useState<{ ok: boolean; text: string } | null>(null);
  const [createOpen, setCreateOpen] = useState(false);
  const [editingUser, setEditingUser] = useState<AdminUserItem | null>(null);
  const [resettingUser, setResettingUser] = useState<AdminUserItem | null>(null);
  const [pageSize, setPageSize] = useState(15);

  const loadUsers = useCallback(async (targetPage: number) => {
    setLoading(true);
    try {
      const res = await fetchAdminUsers({
        page: targetPage,
        page_size: pageSize,
        q: q.trim() || undefined,
        status: statusFilter || undefined,
        role_code: roleFilter || undefined,
      });
      setItems(res.items ?? []);
      setTotal(res.total ?? 0);
    } catch (err) {
      setFeedback({ ok: false, text: err instanceof Error ? err.message : '加载用户列表失败' });
    } finally {
      setLoading(false);
    }
  }, [pageSize, q, statusFilter, roleFilter]);

  useEffect(() => {
    void loadUsers(page);
  }, [page, loadUsers]);

  useEffect(() => {
    if (!canViewRoles) return;
    void fetchRoles().then(setRoles).catch(() => setRoles([]));
  }, [canViewRoles]);

  const handleToggleStatus = async (u: AdminUserItem) => {
    const nextStatus = (u.status || 'active').toLowerCase() === 'active' ? 'disabled' : 'active';
    try {
      await updateAdminUser(u.id, { status: nextStatus });
      setFeedback({ ok: true, text: `用户「${u.username}」已${nextStatus === 'active' ? '恢复启用' : '停用并踢出在线会话'}` });
      await loadUsers(page);
    } catch (err) {
      setFeedback({ ok: false, text: err instanceof Error ? err.message : '变更用户状态失败' });
    }
  };

  const handleKick = async (u: AdminUserItem) => {
    try {
      await kickAdminUser(u.id);
      setFeedback({ ok: true, text: `已强制踢出用户「${u.username}」的全部在线设备会话` });
    } catch (err) {
      setFeedback({ ok: false, text: err instanceof Error ? err.message : '强制下线操作失败' });
    }
  };

  const handleActionSuccess = (msg: string) => {
    setFeedback({ ok: true, text: msg });
    void loadUsers(page);
  };

  return (
    <div className="space-y-5">
      <PageHeader
        eyebrow="ADMIN · USER DIRECTORY"
        title="用户管理"
        subtitle="维护平台全量创作者与管理员账户、会员等级、存储配额、RBAC 角色绑定及会话安全控制。"
        badge={!canManageUsers ? (
          <span className="inline-flex items-center gap-1 rounded-md border border-[var(--status-warn)] bg-[var(--status-warn-soft)] px-2 py-0.5 text-[11px] font-medium text-[var(--status-warn)]">
            <Lock className="h-3 w-3" /><span>只读查看模式</span>
          </span>
        ) : undefined}
        actions={canManageUsers ? (
          <button type="button" onClick={() => setCreateOpen(true)} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] transition-colors">
            <UserPlus className="h-3.5 w-3.5" /><span>新建用户</span>
          </button>
        ) : undefined}
      />

      <UserFilterBar
        q={q} statusFilter={statusFilter} roleFilter={roleFilter} roles={roles} loading={loading}
        onChangeQ={setQ}
        onChangeStatus={(v) => { setStatusFilter(v); setPage(1); }}
        onChangeRole={(v) => { setRoleFilter(v); setPage(1); }}
        onSubmit={() => { setPage(1); void loadUsers(1); }}
      />

      {feedback && (
        <div className={`rounded-xl border px-4 py-2.5 text-xs ${feedback.ok ? 'border-[var(--status-ok)] bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : 'border-[var(--status-err)] bg-[var(--status-err-soft)] text-[var(--status-err)]'}`}>
          {feedback.text}
        </div>
      )}

      <UserTable
        items={items} total={total} page={page} pageSize={pageSize} loading={loading} canManage={canManageUsers}
        onPageChange={setPage}
        onPageSizeChange={(next) => { setPageSize(next); setPage(1); }}
        onEdit={setEditingUser} onResetPassword={setResettingUser}
        onToggleStatus={handleToggleStatus} onKick={handleKick}
      />

      <CreateUserModal open={createOpen} roles={roles} onClose={() => setCreateOpen(false)} onSuccess={handleActionSuccess} />
      <EditUserModal user={editingUser} roles={roles} onClose={() => setEditingUser(null)} onSuccess={handleActionSuccess} />
      <ResetPasswordModal user={resettingUser} onClose={() => setResettingUser(null)} onSuccess={handleActionSuccess} />
    </div>
  );
};

export default AdminUsersPage;
