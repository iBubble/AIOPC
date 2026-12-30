import type { PermissionItem } from '../api/coreApi';

export const ROLE_MODULE_META: Record<string, { label: string; order: number }> = {
  front_hub: { label: '前台 · 智能中枢', order: 1 },
  front_visual: { label: '前台 · 视觉视频工坊', order: 2 },
  front_avatar_audio: { label: '前台 · 数字人与音频', order: 3 },
  front_clip_ops: { label: '前台 · 复刻与运营矩阵', order: 4 },
  front_assets_system: { label: '前台 · 资产与系统', order: 5 },
  overview: { label: '后台 · 总览与审计', order: 11 },
  users: { label: '后台 · 用户管理', order: 12 },
  roles: { label: '后台 · 角色权限', order: 13 },
  points: { label: '后台 · 积分与卡密', order: 14 },
  settings: { label: '后台 · 系统设置', order: 15 },
  models: { label: '后台 · 大模型设置', order: 16 },
  prompts: { label: '后台 · 提示词管理', order: 17 },
  assets: { label: '后台 · 公共素材库', order: 18 },
  system: { label: '后台 · 系统中心', order: 19 },
};

export const SUPER_ADMIN_LOCKED_PERMS = new Set(['admin:access', 'admin:roles:manage']);

export const DEFAULT_EXCLUDED_CREATOR_MENU_CODES = new Set([
  'menu:prompt-library',
  'menu:api-config',
  'menu:system-center',
]);

export interface PermissionGroup {
  module: string;
  label: string;
  items: PermissionItem[];
}

export function isFrontMenuPermission(perm: PermissionItem): boolean {
  return perm.kind === 'front_menu' || perm.code.startsWith('menu:');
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

/** 将权限字典拆分为前台工作台菜单分组与后台管理分组 */
export function splitPermissionGroups(permissions: PermissionItem[]): {
  frontGroups: PermissionGroup[];
  adminGroups: PermissionGroup[];
} {
  const frontPerms: PermissionItem[] = [];
  const adminPerms: PermissionItem[] = [];
  for (const p of permissions) {
    if (isFrontMenuPermission(p)) {
      frontPerms.push(p);
    } else {
      adminPerms.push(p);
    }
  }
  return {
    frontGroups: groupPermissionsByModule(frontPerms),
    adminGroups: groupPermissionsByModule(adminPerms),
  };
}
