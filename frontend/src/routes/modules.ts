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

/**
 * 判定单个功能模块在当前导航中是否可见
 * 1. 优先读取 bootstrap.nav_switches?.[mod.slug] 显式布尔开关
 * 2. 当 mod.slug === 'api-config' 且关闭用户覆盖策略且未显式开启时默认隐藏
 * 3. 其余按 mod.defaultSidebarVisible !== false 判定
 */
export function isModuleVisible(
  mod: ModuleMeta,
  bootstrap?: Partial<BootstrapData> | null,
  _user?: AuthUser | null,
): boolean {
  const navSwitches = bootstrap?.nav_switches;
  const hasExplicit =
    Boolean(navSwitches) && Object.prototype.hasOwnProperty.call(navSwitches, mod.slug);
  const explicitValue = hasExplicit ? navSwitches?.[mod.slug] : undefined;

  if (typeof explicitValue === 'boolean') {
    return explicitValue;
  }

  if (mod.slug === 'api-config' && bootstrap?.allow_user_provider_override === false) {
    return false;
  }

  return mod.defaultSidebarVisible !== false;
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
