import { useCallback, useEffect, useMemo, useState } from 'react';
import { deleteRole, fetchPermissions, fetchRoles, updateRole, type PermissionItem, type RoleItem } from '../api/coreApi';
import {
  DEFAULT_EXCLUDED_CREATOR_MENU_CODES,
  groupPermissionsByModule,
  isFrontMenuPermission,
  splitPermissionGroups,
  SUPER_ADMIN_LOCKED_PERMS,
} from './roleConstants';

/** 角色与权限矩阵页面状态管理 Hook */
export function useRoleMatrix(canManageRoles: boolean, onAuthRefresh: () => Promise<void>) {
  const [roles, setRoles] = useState<RoleItem[]>([]);
  const [permissions, setPermissions] = useState<PermissionItem[]>([]);
  const [selectedId, setSelectedId] = useState('');
  const [draftName, setDraftName] = useState('');
  const [draftDesc, setDraftDesc] = useState('');
  const [draftStatus, setDraftStatus] = useState('active');
  const [draftPerms, setDraftPerms] = useState<string[]>([]);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [feedback, setFeedback] = useState<{ ok: boolean; text: string } | null>(null);

  const syncDraft = useCallback((role: RoleItem | null) => {
    if (!role) return;
    setSelectedId(role.id);
    setDraftName(role.name);
    setDraftDesc(role.description ?? '');
    setDraftStatus(role.status ?? 'active');
    setDraftPerms([...(role.permissions ?? [])]);
  }, []);

  const loadData = useCallback(async (preferredId?: string) => {
    setLoading(true);
    try {
      const [rolesList, permsList] = await Promise.all([fetchRoles(), fetchPermissions()]);
      setRoles(rolesList);
      setPermissions(permsList);
      const target = rolesList.find((r) => r.id === (preferredId || selectedId)) ?? rolesList[0] ?? null;
      if (target) syncDraft(target);
    } catch (err) {
      setFeedback({ ok: false, text: err instanceof Error ? err.message : '加载角色与权限失败' });
    } finally {
      setLoading(false);
    }
  }, [selectedId, syncDraft]);

  useEffect(() => {
    void loadData();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const selectedRole = useMemo(() => roles.find((r) => r.id === selectedId) ?? null, [roles, selectedId]);
  const groups = useMemo(() => groupPermissionsByModule(permissions), [permissions]);
  const { frontGroups, adminGroups } = useMemo(() => splitPermissionGroups(permissions), [permissions]);

  const dirty = useMemo(() => {
    if (!selectedRole) return false;
    return (
      draftName.trim() !== selectedRole.name ||
      draftDesc.trim() !== (selectedRole.description ?? '') ||
      draftStatus !== (selectedRole.status ?? 'active') ||
      [...(selectedRole.permissions ?? [])].sort().join(',') !== [...draftPerms].sort().join(',')
    );
  }, [selectedRole, draftName, draftDesc, draftStatus, draftPerms]);

  const togglePerm = (code: string) => {
    if (selectedRole?.code === 'super_admin' && SUPER_ADMIN_LOCKED_PERMS.has(code)) return;
    setDraftPerms((prev) => (prev.includes(code) ? prev.filter((p) => p !== code) : [...prev, code]));
  };

  const toggleGroup = (codes: string[], selectAll: boolean) => {
    setDraftPerms((prev) => {
      const next = new Set(prev);
      for (const c of codes) {
        if (selectAll) next.add(c);
        else if (!(selectedRole?.code === 'super_admin' && SUPER_ADMIN_LOCKED_PERMS.has(c))) next.delete(c);
      }
      return Array.from(next);
    });
  };

  const applyFrontMenuPreset = (mode: 'all' | 'creator_default' | 'clear') => {
    const frontCodes = permissions.filter((p) => isFrontMenuPermission(p)).map((p) => p.code);
    const frontSet = new Set(frontCodes);
    setDraftPerms((prev) => {
      const kept = prev.filter((c) => !frontSet.has(c));
      if (mode === 'all') {
        return Array.from(new Set([...kept, ...frontCodes]));
      }
      if (mode === 'creator_default') {
        const defaults = frontCodes.filter((c) => !DEFAULT_EXCLUDED_CREATOR_MENU_CODES.has(c));
        return Array.from(new Set([...kept, ...defaults]));
      }
      return kept;
    });
  };

  const saveRole = async () => {
    if (!selectedRole || !canManageRoles) return;
    setSaving(true);
    setFeedback(null);
    try {
      await updateRole(selectedRole.id, {
        name: draftName.trim() || selectedRole.name,
        description: draftDesc.trim(),
        status: selectedRole.code === 'super_admin' || selectedRole.code === 'creator' ? 'active' : draftStatus,
        permissions: draftPerms,
      });
      await Promise.all([loadData(selectedRole.id), onAuthRefresh()]);
      setFeedback({ ok: true, text: `已保存角色「${draftName.trim() || selectedRole.name}」的权限配置并刷新 RBAC 缓存` });
    } catch (err) {
      setFeedback({ ok: false, text: err instanceof Error ? err.message : '保存角色权限失败' });
    } finally {
      setSaving(false);
    }
  };

  const removeRole = async (role: RoleItem) => {
    setFeedback(null);
    try {
      await deleteRole(role.id);
      setFeedback({ ok: true, text: `已删除自定义角色「${role.name}」` });
      await loadData();
    } catch (err) {
      setFeedback({ ok: false, text: err instanceof Error ? err.message : '删除角色失败' });
    }
  };

  return {
    roles, permissions, selectedId, selectedRole, groups, frontGroups, adminGroups, dirty, loading, saving, feedback, setFeedback,
    draftName, setDraftName, draftDesc, setDraftDesc, draftStatus, setDraftStatus, draftPerms,
    syncDraft, loadData, togglePerm, toggleGroup, applyFrontMenuPreset, saveRole, removeRole,
  };
}
