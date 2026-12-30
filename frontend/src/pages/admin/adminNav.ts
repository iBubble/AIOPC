import type { AuthUser } from '@/types/api';
import type { ModuleIconName } from '@/routes/icons';

export type AdminNavGroupId = 'ops' | 'config' | 'content';

export interface AdminNavGroupMeta {
  id: AdminNavGroupId;
  label: string;
}

export interface AdminNavItem {
  key: string;
  path: string;
  title: string;
  eyebrow: string;
  description: string;
  icon: ModuleIconName;
  group: AdminNavGroupId;
  permission: string;
}

export const ADMIN_NAV_GROUPS: AdminNavGroupMeta[] = [
  { id: 'ops', label: '运营与权限' },
  { id: 'config', label: '配置与算力' },
  { id: 'content', label: '内容与资产' },
];

/** 9 大后台管理核心板块导航清单（严格对齐权限码） */
export const ADMIN_NAV_ITEMS: AdminNavItem[] = [
  {
    key: 'overview',
    path: '/admin/overview',
    title: '总览与审计',
    eyebrow: 'ADMIN · OVERVIEW & AUDIT',
    description: '平台运行指标总览、核心算力健康度与全量管理操作审计日志检索。',
    icon: 'LayoutDashboard',
    group: 'ops',
    permission: 'admin:overview:view',
  },
  {
    key: 'users',
    path: '/admin/users',
    title: '用户管理',
    eyebrow: 'ADMIN · USER DIRECTORY',
    description: '管理平台用户账户、启停状态、角色绑定、存储配额与安全重置。',
    icon: 'UserCog',
    group: 'ops',
    permission: 'admin:users:view',
  },
  {
    key: 'roles',
    path: '/admin/roles',
    title: '角色权限',
    eyebrow: 'ADMIN · RBAC MATRIX',
    description: '维护内置与自定义角色，分配 20+ 细粒度后台功能与资源权限码。',
    icon: 'ShieldCheck',
    group: 'ops',
    permission: 'admin:roles:view',
  },
  {
    key: 'points',
    path: '/admin/points',
    title: '积分与卡密',
    eyebrow: 'ADMIN · POINTS & CARDS',
    description: '配置积分计费开关、模块定价规则、账户调账流水与卡密批次核销。',
    icon: 'Coins',
    group: 'ops',
    permission: 'admin:points:view',
  },
  {
    key: 'settings',
    path: '/admin/settings',
    title: '系统设置',
    eyebrow: 'ADMIN · SYSTEM SETTINGS',
    description: '统一管控品牌版权文案、注册策略、接口限流、导航开关与安全策略。',
    icon: 'Settings',
    group: 'config',
    permission: 'admin:settings:view',
  },
  {
    key: 'models',
    path: '/admin/models',
    title: '大模型设置',
    eyebrow: 'ADMIN · MODEL ROUTING',
    description: '管理全局外部模型渠道优先级、用户覆盖策略及本机 SRVOR 节点状态。',
    icon: 'Sliders',
    group: 'config',
    permission: 'admin:models:view',
  },
  {
    key: 'system-center',
    path: '/admin/system-center',
    title: '系统中心',
    eyebrow: 'ADMIN · INFRA TELEMETRY',
    description: '实时监测宿主机资源、8×Ascend 910B NPU 算力负载与工作流服务状态。',
    icon: 'Cpu',
    group: 'config',
    permission: 'admin:system:view',
  },
  {
    key: 'prompts',
    path: '/admin/prompts',
    title: '提示词管理',
    eyebrow: 'ADMIN · PROMPT ASSETS',
    description: '集中维护大师多模态提示词库、导演包及 AI 影视导演分镜剧本模板。',
    icon: 'BookMarked',
    group: 'content',
    permission: 'admin:prompts:view',
  },
  {
    key: 'assets',
    path: '/admin/assets',
    title: '各类素材库',
    eyebrow: 'ADMIN · MEDIA & ASSETS',
    description: '治理用户上传原始素材、角色服饰、动作白模、音色库、数字人及口播模板。',
    icon: 'Database',
    group: 'content',
    permission: 'admin:assets:view',
  },
  {
    key: 'outputs',
    path: '/admin/outputs',
    title: '成品库',
    eyebrow: 'ADMIN · GENERATED OUTPUTS',
    description: '集中审查各创作功能生成的全站 AI 成品，查看用户、时间、来源模块与提示词并支持批量清理。',
    icon: 'Sparkles',
    group: 'content',
    permission: 'admin:assets:view',
  },
];

/** 校验用户是否具备指定后台权限（无 permissions 数组时向下兼容 role === 'admin'） */
export function hasAdminPermission(user: AuthUser | null | undefined, perm?: string): boolean {
  if (!user) return false;
  const perms = user.permissions;
  const hasPermArray = Array.isArray(perms) && perms.length > 0;
  if (!perm) {
    return Boolean(user.can_access_admin || user.role === 'admin' || hasPermArray);
  }
  if (hasPermArray) {
    return perms.includes(perm) || perms.includes('*') || perms.includes('admin:*');
  }
  return user.role === 'admin';
}

/** 校验用户是否允许进入后台管理入口 */
export function canAccessAdminConsole(user: AuthUser | null | undefined): boolean {
  if (!user) return false;
  if (user.can_access_admin || user.role === 'admin') return true;
  if (Array.isArray(user.permissions)) {
    return user.permissions.some((p) => p === '*' || p.startsWith('admin:'));
  }
  return false;
}

export function getAdminNavByPath(pathname: string): AdminNavItem | undefined {
  const clean = pathname.split('?')[0].replace(/\/+$/, '');
  return ADMIN_NAV_ITEMS.find((item) => item.path === clean);
}

export function getAdminGroupById(groupId: AdminNavGroupId): AdminNavGroupMeta | undefined {
  return ADMIN_NAV_GROUPS.find((g) => g.id === groupId);
}

export function getVisibleAdminNavGroups(user: AuthUser | null | undefined) {
  return ADMIN_NAV_GROUPS.map((group) => ({
    group,
    items: ADMIN_NAV_ITEMS.filter(
      (item) => item.group === group.id && hasAdminPermission(user, item.permission),
    ),
  })).filter((entry) => entry.items.length > 0);
}
