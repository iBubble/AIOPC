// 后台管理壳层、路由守卫、导航定义与 9 大板块占位页面统一导出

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
export {
  AdminOverviewPlaceholder,
  AdminUsersPlaceholder,
  AdminRolesPlaceholder,
  AdminPointsPlaceholder,
  AdminSettingsPlaceholder,
  AdminModelsPlaceholder,
  AdminPromptsPlaceholder,
  AdminAssetsPlaceholder,
  AdminSystemCenterPlaceholder,
} from './AdminPlaceholders';
