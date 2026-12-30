import React, { useEffect, useState } from 'react';
import { Eye, EyeOff, Loader2, UserPlus } from 'lucide-react';
import { AdminModal, createAdminUser, type RoleItem } from '../api/coreApi';
import { USER_TIER_OPTIONS, UserRoleSelectBadges } from './UserRoleSelectBadges';

interface CreateUserModalProps {
  open: boolean;
  roles: RoleItem[];
  onClose: () => void;
  onSuccess: (msg: string) => void;
}

/** 管理员新建用户弹窗：含 8+ 位大小写数字密码校验、重复密码确认、多选角色与配额配置 */
export const CreateUserModal: React.FC<CreateUserModalProps> = ({ open, roles, onClose, onSuccess }) => {
  const [username, setUsername] = useState('');
  const [nickname, setNickname] = useState('');
  const [email, setEmail] = useState('');
  const [phone, setPhone] = useState('');
  const [password, setPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [showPwd, setShowPwd] = useState(false);
  const [roleIds, setRoleIds] = useState<string[]>([]);
  const [tier, setTier] = useState('free');
  const [initialPoints, setInitialPoints] = useState(1000);
  const [quotaGb, setQuotaGb] = useState(100);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!open) return;
    setUsername('');
    setNickname('');
    setEmail('');
    setPhone('');
    setPassword('');
    setConfirmPassword('');
    setShowPwd(false);
    setTier('free');
    setInitialPoints(1000);
    setQuotaGb(100);
    setError('');
    const defaultCreator = roles.find((r) => r.code === 'creator');
    setRoleIds(defaultCreator ? [defaultCreator.id] : []);
  }, [open, roles]);

  const toggleRole = (id: string) => {
    setRoleIds((prev) => (prev.includes(id) ? prev.filter((item) => item !== id) : [...prev, id]));
  };

  const handleSubmit = async (ev: React.FormEvent) => {
    ev.preventDefault();
    setError('');
    const cleanName = username.trim();
    if (cleanName.length < 3 || cleanName.length > 64) {
      setError('登录用户名长度须为 3 至 64 位字符');
      return;
    }
    const cleanPhone = phone.trim();
    if (cleanPhone && !/^1[3-9]\d{9}$/.test(cleanPhone)) {
      setError('请输入正确的 11 位手机号码');
      return;
    }
    const pwdOk =
      password.length >= 8 &&
      password.length <= 128 &&
      /[A-Z]/.test(password) &&
      /[a-z]/.test(password) &&
      /\d/.test(password);
    if (!pwdOk) {
      setError('初始密码须为 8–128 位，且包含大小写字母和数字');
      return;
    }
    if (password !== confirmPassword) {
      setError('两次输入的密码不一致');
      return;
    }
    setSubmitting(true);
    try {
      await createAdminUser({
        username: cleanName,
        password,
        nickname: nickname.trim() || undefined,
        email: email.trim() || undefined,
        phone: cleanPhone || undefined,
        role_ids: roleIds,
        tier,
        initial_points: Math.max(0, Math.round(initialPoints)),
        points_balance: Math.max(0, Math.round(initialPoints)),
        storage_quota_gb: Math.max(1, Math.round(quotaGb)),
      });
      onSuccess(`已成功创建用户「${cleanName}」`);
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : '创建用户失败');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <AdminModal open={open} onClose={onClose} eyebrow="USER PROVISIONING" title="新建平台用户">
      <form onSubmit={(e) => void handleSubmit(e)} className="space-y-4 text-xs">
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">登录用户名 *</span>
            <input required value={username} onChange={(e) => setUsername(e.target.value)} placeholder="3–64 位字母数字" className="studio-input w-full rounded-xl px-3 py-2" />
          </label>
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">显示昵称</span>
            <input value={nickname} onChange={(e) => setNickname(e.target.value)} placeholder="可选，默认同用户名" className="studio-input w-full rounded-xl px-3 py-2" />
          </label>
        </div>
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">手机号码</span>
            <input type="tel" inputMode="numeric" maxLength={11} value={phone} onChange={(e) => setPhone(e.target.value.replace(/\D/g, '').slice(0, 11))} placeholder="可选，11 位手机号" className="studio-input w-full rounded-xl px-3 py-2 font-mono" />
          </label>
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">联系邮箱</span>
            <input type="email" value={email} onChange={(e) => setEmail(e.target.value)} placeholder="可选，如 creator@example.com" className="studio-input w-full rounded-xl px-3 py-2" />
          </label>
        </div>
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div>
            <div className="mb-1 flex items-center justify-between">
              <span className="font-medium text-[var(--text-secondary)]">初始密码 *</span>
              <span className="font-mono text-[10px] text-[var(--text-muted)]">8+ 位含大小写与数字</span>
            </div>
            <div className="relative">
              <input type={showPwd ? 'text' : 'password'} required minLength={8} maxLength={128} value={password} onChange={(e) => setPassword(e.target.value)} placeholder="8 位以上含大小写字母和数字" className="studio-input w-full rounded-xl py-2 pl-3 pr-9" />
              <button type="button" onClick={() => setShowPwd((v) => !v)} className="absolute right-2.5 top-1/2 -translate-y-1/2 text-[var(--text-muted)] hover:text-[var(--text-primary)]">{showPwd ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}</button>
            </div>
          </div>
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">重复密码 *</span>
            <input type={showPwd ? 'text' : 'password'} required minLength={8} maxLength={128} value={confirmPassword} onChange={(e) => setConfirmPassword(e.target.value)} placeholder="请再次输入密码" className="studio-input w-full rounded-xl px-3 py-2" />
          </label>
        </div>
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">会员等级</span>
            <select value={tier} onChange={(e) => setTier(e.target.value)} className="studio-input w-full rounded-xl px-3 py-2">{USER_TIER_OPTIONS.map((t) => <option key={t.value} value={t.value}>{t.label}</option>)}</select>
          </label>
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">初始积分</span>
            <input type="number" min={0} value={initialPoints} onChange={(e) => setInitialPoints(Number(e.target.value))} className="studio-input w-full rounded-xl px-3 py-2 font-mono" />
          </label>
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">存储配额 (GB)</span>
            <input type="number" min={1} max={102400} value={quotaGb} onChange={(e) => setQuotaGb(Number(e.target.value))} className="studio-input w-full rounded-xl px-3 py-2 font-mono" />
          </label>
        </div>
        <div>
          <span className="mb-1.5 block font-medium text-[var(--text-secondary)]">初始分配角色（支持多选）</span>
          <UserRoleSelectBadges roles={roles} selectedIds={roleIds} onToggle={toggleRole} />
        </div>
        {error && <div className="rounded-xl border border-[var(--status-err)] bg-[var(--status-err-soft)] px-3 py-2 text-[var(--status-err)]">{error}</div>}
        <div className="flex justify-end gap-2 pt-2">
          <button type="button" onClick={onClose} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-4 py-2 font-medium text-[var(--text-secondary)]">取消</button>
          <button type="submit" disabled={submitting} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
            {submitting ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <UserPlus className="h-3.5 w-3.5" />}
            <span>{submitting ? '创建中...' : '确认创建'}</span>
          </button>
        </div>
      </form>
    </AdminModal>
  );
};
