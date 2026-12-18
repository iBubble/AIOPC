import React, { useEffect, useState } from 'react';
import { Loader2, Save, ShieldAlert } from 'lucide-react';
import { AdminModal, updateAdminUser, type AdminUserItem, type RoleItem } from '../api/coreApi';
import { USER_TIER_OPTIONS, UserRoleSelectBadges } from './UserRoleSelectBadges';

interface EditUserModalProps {
  user: AdminUserItem | null;
  roles: RoleItem[];
  onClose: () => void;
  onSuccess: (msg: string) => void;
}

/** 编辑用户资料、状态、配额及 RBAC 角色多选弹窗 */
export const EditUserModal: React.FC<EditUserModalProps> = ({ user, roles, onClose, onSuccess }) => {
  const [nickname, setNickname] = useState('');
  const [email, setEmail] = useState('');
  const [status, setStatus] = useState('active');
  const [tier, setTier] = useState('free');
  const [quotaGb, setQuotaGb] = useState(100);
  const [roleIds, setRoleIds] = useState<string[]>([]);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!user) return;
    setNickname(user.nickname ?? '');
    setEmail(user.email ?? '');
    setStatus(user.status ?? 'active');
    setTier(user.tier ?? 'free');
    setQuotaGb(Math.max(1, Math.round((user.storage_quota_bytes ?? 100 * 1024 ** 3) / 1024 ** 3)));
    setRoleIds((user.roles ?? []).map((r) => r.id).filter(Boolean));
    setError('');
  }, [user]);

  const toggleRole = (id: string) => {
    setRoleIds((prev) => (prev.includes(id) ? prev.filter((item) => item !== id) : [...prev, id]));
  };

  const handleSubmit = async (ev: React.FormEvent) => {
    ev.preventDefault();
    if (!user) return;
    setError('');
    setSubmitting(true);
    try {
      await updateAdminUser(user.id, {
        nickname: nickname.trim(),
        email: email.trim(),
        status,
        tier,
        storage_quota_gb: Math.max(1, Math.round(quotaGb)),
        role_ids: roles.length > 0 ? roleIds : undefined,
      });
      onSuccess(`已更新用户「${user.username}」的配置与角色权限`);
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : '保存用户信息失败');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <AdminModal open={Boolean(user)} onClose={onClose} eyebrow="USER & ROLE ASSIGNMENT" title={user ? `编辑用户 · ${user.username}` : '编辑用户'}>
      <form onSubmit={(e) => void handleSubmit(e)} className="space-y-4 text-xs">
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">显示昵称</span>
            <input value={nickname} onChange={(e) => setNickname(e.target.value)} className="studio-input w-full rounded-xl px-3 py-2" />
          </label>
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">联系邮箱</span>
            <input type="email" value={email} onChange={(e) => setEmail(e.target.value)} className="studio-input w-full rounded-xl px-3 py-2" />
          </label>
        </div>
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">账号状态</span>
            <select value={status} onChange={(e) => setStatus(e.target.value)} className="studio-input w-full rounded-xl px-3 py-2">
              <option value="active">正常启用</option>
              <option value="disabled">已停用（立即踢下线）</option>
            </select>
          </label>
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">会员等级</span>
            <select value={tier} onChange={(e) => setTier(e.target.value)} className="studio-input w-full rounded-xl px-3 py-2">
              {USER_TIER_OPTIONS.map((t) => <option key={t.value} value={t.value}>{t.label}</option>)}
            </select>
          </label>
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">存储配额 (GB)</span>
            <input type="number" min={1} max={102400} value={quotaGb} onChange={(e) => setQuotaGb(Number(e.target.value))} className="studio-input w-full rounded-xl px-3 py-2 font-mono" />
          </label>
        </div>
        <div>
          <span className="mb-1.5 block font-medium text-[var(--text-secondary)]">分配系统与自定义角色</span>
          <UserRoleSelectBadges roles={roles} selectedIds={roleIds} emptyTip="当前账号暂无 admin:roles:view 权限，本次保存将保留该用户既有角色绑定。" onToggle={toggleRole} />
        </div>
        <div className="flex items-start gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-[11px] text-[var(--text-secondary)]">
          <ShieldAlert className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[var(--status-warn)]" />
          <span>安全约束：系统禁止停用或剥夺平台最后一个启用状态超级管理员（super_admin）角色。</span>
        </div>
        {error && <div className="rounded-xl border border-[var(--status-err)] bg-[var(--status-err-soft)] px-3 py-2 text-[var(--status-err)]">{error}</div>}
        <div className="flex justify-end gap-2 pt-2">
          <button type="button" onClick={onClose} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-4 py-2 font-medium text-[var(--text-secondary)]">取消</button>
          <button type="submit" disabled={submitting} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
            {submitting ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Save className="h-3.5 w-3.5" />}
            <span>{submitting ? '保存中...' : '保存变更'}</span>
          </button>
        </div>
      </form>
    </AdminModal>
  );
};
