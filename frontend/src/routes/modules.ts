import type { AuthUser, BootstrapData } from '@/types/api';
import { MODULE_CATALOG_PART_A, MODULE_GROUPS, type ModuleGroupId, type ModuleGroupMeta, type ModuleMeta } from './moduleCatalogA';
import { MODULE_CATALOG_PART_B } from './moduleCatalogB';

export type { ModuleGroupId, ModuleGroupMeta, ModuleMeta, ModuleTabMeta } from './moduleCatalogA';
export { MODULE_GROUPS } from './moduleCatalogA';

/** 全部 21 个一级功能模块元数据清单（严格按 5 大业务分组排序） */
export const ALL_MODULES: ModuleMeta[] = [
  ...MODULE_CATALOG_PART_A,
  ...MODULE_CATALOG_PART_B,
];

/** 按 5 大业务分组聚合的模块树，供侧栏导航与命令面板消费 */
export interface GroupedModules {
  group: ModuleGroupMeta;
  items: ModuleMeta[];
}

export const GROUPED_MODULES: GroupedModules[] = MODULE_GROUPS.map((group) => ({
  group,
  items: ALL_MODULES.filter((item) => item.group === group.id),
}));

/** 将前台菜单 slug 转换为对应的 RBAC 权限码 */
export function getFrontMenuPermissionCode(slug: string): string {
  return `menu:${slug}`;
}

/**
 * 判定指定前台菜单（21 个业务模块）对当前用户是否可见/可访问
 * 1. 已登录用户严格以角色权限 permissions 为准（支持 '*' / 'menu:*' / 'menu:<slug>'）
 * 2. 若后端未返回 permissions 数组（兼容旧快照），admin 全放行，其余走默认策略
 * 3. 未登录时按 bootstrap.nav_switches 与默认显隐判定
 */
export function hasFrontMenuPermission(
  slug: string,
  bootstrap?: Partial<BootstrapData> | null,
  user?: AuthUser | null,
): boolean {
  if (user) {
    if (Array.isArray(user.permissions)) {
      const code = getFrontMenuPermissionCode(slug);
      return (
        user.permissions.includes(code) ||
        user.permissions.includes('menu:*') ||
        user.permissions.includes('*')
      );
    }
    if (user.role === 'admin') {
      return true;
    }
  }

  const navSwitches = bootstrap?.nav_switches;
  const hasExplicit = Boolean(navSwitches) && Object.prototype.hasOwnProperty.call(navSwitches, slug);
  if (hasExplicit) {
    return Boolean(navSwitches?.[slug]);
  }
  if (slug === 'api-config' && bootstrap?.allow_user_provider_override === false) {
    return false;
  }
  const mod = getModuleBySlug(slug);
  return mod ? mod.defaultSidebarVisible !== false : false;
}

/** 判定单个功能模块在当前导航中是否可见 */
export function isModuleVisible(
  mod: ModuleMeta,
  bootstrap?: Partial<BootstrapData> | null,
  user?: AuthUser | null,
): boolean {
  return hasFrontMenuPermission(mod.slug, bootstrap, user);
}

/** 获取当前用户首个有权访问的前台路由路径 */
export function getFirstAccessibleFrontPath(
  bootstrap?: Partial<BootstrapData> | null,
  user?: AuthUser | null,
): string {
  const firstVisible = ALL_MODULES.find((mod) => hasFrontMenuPermission(mod.slug, bootstrap, user));
  if (firstVisible) return firstVisible.path;
  return '/ai-assistant';
}

/** 按引导配置与用户权限过滤可见模块列表 */
export function filterVisibleModules(
  modules: ModuleMeta[],
  bootstrap?: Partial<BootstrapData> | null,
  user?: AuthUser | null,
): ModuleMeta[] {
  return modules.filter((mod) => isModuleVisible(mod, bootstrap, user));
}

/** 获取按业务分组聚合且剔除空组的可见模块导航树 */
export function getVisibleGroupedModules(
  bootstrap?: Partial<BootstrapData> | null,
  user?: AuthUser | null,
): GroupedModules[] {
  return MODULE_GROUPS.map((group) => ({
    group,
    items: filterVisibleModules(
      ALL_MODULES.filter((item) => item.group === group.id),
      bootstrap,
      user,
    ),
  })).filter((groupEntry) => groupEntry.items.length > 0);
}

const MODULE_BY_PATH = new Map<string, ModuleMeta>(ALL_MODULES.map((m) => [m.path, m]));
const MODULE_BY_SLUG = new Map<string, ModuleMeta>(ALL_MODULES.map((m) => [m.slug, m]));
const GROUP_BY_ID = new Map<ModuleGroupId, ModuleGroupMeta>(MODULE_GROUPS.map((g) => [g.id, g]));

export function getModuleByPath(pathname: string): ModuleMeta | undefined {
  const clean = pathname.split('?')[0].replace(/\/+$/, '') || '/ai-assistant';
  return MODULE_BY_PATH.get(clean);
}

export function getModuleBySlug(slug: string): ModuleMeta | undefined {
  return MODULE_BY_SLUG.get(slug);
}

export function getGroupById(groupId: ModuleGroupId): ModuleGroupMeta | undefined {
  return GROUP_BY_ID.get(groupId);
}
