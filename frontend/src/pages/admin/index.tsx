// 后台管理壳层、路由守卫、导航定义与 9 大管理板块真实页面统一导出

export { AdminGuard } from './AdminGuard';
export { AdminLayout } from './AdminLayout';
export {
  ADMIN_NAV_GROUPS,
  ADMIN_NAV_ITEMS,
  canAccessAdminConsole,
  getAdminGroupById,
  getAdminNavByPath,
  getVisibleAdminNavGroups,
  hasAdminPermission,
  type AdminNavGroupId,
  type AdminNavGroupMeta,
  type AdminNavItem,
} from './adminNav';
export { AdminOverviewPage } from './overview';
export { AdminUsersPage } from './users';
export { AdminRolesPage } from './roles';
export { AdminPointsPage } from './points';
export { AdminSettingsPage } from './settings';
export { AdminModelsPage } from './models';
export { AdminPromptsPage } from './prompts';
export { AdminAssetsPage } from './assets';
export { AdminOutputsPage } from './outputs';
export { AdminSystemCenterPage } from './system-center';
