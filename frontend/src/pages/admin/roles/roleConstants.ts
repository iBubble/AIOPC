import type { PermissionItem } from '../api/coreApi';

export const ROLE_MODULE_META: Record<string, { label: string; order: number }> = {
  overview: { label: '总览与审计', order: 1 },
  users: { label: '用户管理', order: 2 },
  roles: { label: '角色权限', order: 3 },
  points: { label: '积分与卡密', order: 4 },
  settings: { label: '系统设置', order: 5 },
  models: { label: '大模型设置', order: 6 },
  prompts: { label: '提示词管理', order: 7 },
  assets: { label: '公共素材库', order: 8 },
  system: { label: '系统中心', order: 9 },
};

export const SUPER_ADMIN_LOCKED_PERMS = new Set(['admin:access', 'admin:roles:manage']);

export interface PermissionGroup {
  module: string;
  label: string;
  items: PermissionItem[];
}

/** 按 permissions.module 分组并按 sort_order 排序 */
export function groupPermissionsByModule(permissions: PermissionItem[]): PermissionGroup[] {
  const map = new Map<string, PermissionItem[]>();
  for (const perm of permissions) {
    const mod = perm.module || 'other';
    const arr = map.get(mod) ?? [];
    arr.push(perm);
    map.set(mod, arr);
  }
  return Array.from(map.entries())
    .sort(([a], [b]) => (ROLE_MODULE_META[a]?.order ?? 99) - (ROLE_MODULE_META[b]?.order ?? 99))
    .map(([mod, items]) => ({
      module: mod,
      label: ROLE_MODULE_META[mod]?.label ?? mod,
      items: [...items].sort((x, y) => (x.sort_order ?? 0) - (y.sort_order ?? 0)),
    }));
}
