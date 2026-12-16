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
