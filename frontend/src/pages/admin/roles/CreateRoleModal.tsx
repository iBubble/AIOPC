import React, { useEffect, useState } from 'react';
import { Loader2, Plus } from 'lucide-react';
import { AdminModal, createRole, type PermissionItem, type RoleItem } from '../api/coreApi';

interface CreateRoleModalProps {
  open: boolean;
  permissions: PermissionItem[];
  onClose: () => void;
  onCreated: (role: RoleItem) => void;
}

/** 新建自定义角色弹窗 */
export const CreateRoleModal: React.FC<CreateRoleModalProps> = ({
  open,
  permissions,
  onClose,
  onCreated,
}) => {
  const [code, setCode] = useState('');
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [selectedPerms, setSelectedPerms] = useState<string[]>(['admin:access', 'admin:overview:view']);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!open) return;
    setCode('');
    setName('');
    setDescription('');
    setSelectedPerms(['admin:access', 'admin:overview:view']);
    setError('');
  }, [open]);

  const togglePerm = (permCode: string) => {
    setSelectedPerms((prev) =>
      prev.includes(permCode) ? prev.filter((item) => item !== permCode) : [...prev, permCode],
    );
  };

  const applyMenuPreset = () => {
    const menuCodes = permissions.filter((p) => p.kind === 'menu').map((p) => p.code);
    setSelectedPerms(menuCodes);
  };

  const handleSubmit = async (ev: React.FormEvent) => {
    ev.preventDefault();
    setError('');
    const cleanCode = code.trim().toLowerCase();
    const cleanName = name.trim();
    if (!/^[a-z][a-z0-9_]{1,48}$/.test(cleanCode)) {
      setError('角色编码需以小写字母开头，仅含小写字母、数字或下划线（2–49 位）');
      return;
    }
    if (!cleanName) {
      setError('请输入角色名称');
      return;
    }
    setSubmitting(true);
    try {
      const created = await createRole({
        code: cleanCode,
        name: cleanName,
        description: description.trim() || undefined,
        status: 'active',
        permissions: selectedPerms,
      });
      onCreated(created);
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : '创建自定义角色失败');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <AdminModal open={open} onClose={onClose} eyebrow="RBAC · CUSTOM ROLE" title="新建自定义角色" maxWidthClass="max-w-xl">
      <form onSubmit={(e) => void handleSubmit(e)} className="space-y-4 text-xs">
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">角色编码 *</span>
            <input required value={code} onChange={(e) => setCode(e.target.value)} placeholder="如 content_auditor" className="studio-input w-full rounded-xl px-3 py-2 font-mono" />
          </label>
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">角色名称 *</span>
            <input required value={name} onChange={(e) => setName(e.target.value)} placeholder="如 内容审核专员" className="studio-input w-full rounded-xl px-3 py-2" />
          </label>
        </div>

        <label className="block space-y-1">
          <span className="font-medium text-[var(--text-secondary)]">职责说明</span>
          <input value={description} onChange={(e) => setDescription(e.target.value)} placeholder="简要描述该角色负责的后台管理模块" className="studio-input w-full rounded-xl px-3 py-2" />
        </label>

        <div>
          <div className="mb-1.5 flex items-center justify-between">
            <span className="font-medium text-[var(--text-secondary)]">初始权限集合（已选 {selectedPerms.length} 项）</span>
            <button type="button" onClick={applyMenuPreset} className="text-[11px] font-medium text-[var(--accent)] hover:underline">
              一键勾选全部「菜单查看」只读权限
            </button>
          </div>
          <div className="max-h-52 overflow-y-auto rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-2.5 grid grid-cols-1 gap-1.5 sm:grid-cols-2">
            {permissions.map((p) => {
              const checked = selectedPerms.includes(p.code);
              return (
                <label key={p.code} className="flex cursor-pointer items-center gap-2 rounded-lg bg-[var(--bg-surface)] px-2.5 py-1.5 hover:bg-[var(--bg-hover)]">
                  <input type="checkbox" checked={checked} onChange={() => togglePerm(p.code)} className="h-3.5 w-3.5 accent-[var(--accent)]" />
                  <span className="truncate font-medium text-[var(--text-primary)]">{p.name}</span>
                  <span className="ml-auto shrink-0 text-[10px] text-[var(--text-muted)]">
                    {p.kind === 'menu' ? '查看' : '管理'}
                  </span>
                </label>
              );
            })}
          </div>
        </div>

        {error && <div className="rounded-xl border border-[var(--status-err)] bg-[var(--status-err-soft)] px-3 py-2 text-[var(--status-err)]">{error}</div>}

        <div className="flex justify-end gap-2 pt-2">
          <button type="button" onClick={onClose} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-4 py-2 font-medium text-[var(--text-secondary)]">取消</button>
          <button type="submit" disabled={submitting} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
            {submitting ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Plus className="h-3.5 w-3.5" />}
            <span>{submitting ? '创建中...' : '创建角色'}</span>
          </button>
        </div>
      </form>
    </AdminModal>
  );
};
