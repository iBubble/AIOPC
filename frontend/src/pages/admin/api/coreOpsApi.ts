import { api } from '@/lib/api';
import type { PaginatedData } from '@/types/api';
import type {
  AdminAuditQuery,
  AdminOverviewData,
  AdminUserItem,
  AdminUsersQuery,
  AuditLogItem,
  CreateAdminUserPayload,
  CreateRolePayload,
  PermissionItem,
  PermissionsListResponse,
  RoleItem,
  RolesListResponse,
  UpdateAdminUserPayload,
  UpdateRolePayload,
} from './coreTypes';

/** 获取平台总览运营指标、最近 7 日趋势及近期审计日志 */
export function fetchAdminOverview(): Promise<AdminOverviewData> {
  return api.get<AdminOverviewData>('/api/v1/admin/overview');
}

/** 分页检索管理后台操作审计日志 */
export function fetchAuditLogs(query: AdminAuditQuery = {}): Promise<PaginatedData<AuditLogItem>> {
  return api.get<PaginatedData<AuditLogItem>>('/api/v1/admin/audit-logs', {
    query: { ...query },
  });
}

/** 分页查询全平台用户账户列表 */
export function fetchAdminUsers(query: AdminUsersQuery = {}): Promise<PaginatedData<AdminUserItem>> {
  return api.get<PaginatedData<AdminUserItem>>('/api/v1/admin/users', {
    query: { ...query },
  });
}

/** 管理员新建平台用户 */
export function createAdminUser(payload: CreateAdminUserPayload): Promise<AdminUserItem> {
  return api.post<AdminUserItem>('/api/v1/admin/users', payload);
}

/** 编辑用户信息、启停状态、会员等级、配额及角色绑定 */
export function updateAdminUser(id: string, payload: UpdateAdminUserPayload): Promise<AdminUserItem> {
  return api.patch<AdminUserItem>(`/api/v1/admin/users/${encodeURIComponent(id)}`, payload);
}

/** 重置指定用户密码并踢出全端历史会话 */
export function resetAdminUserPassword(
  id: string,
  newPassword: string,
): Promise<{ updated?: boolean; kicked_sessions?: number }> {
  return api.post(`/api/v1/admin/users/${encodeURIComponent(id)}/reset-password`, {
    new_password: newPassword,
  });
}

/** 强制踢出指定用户的全端在线会话 */
export function kickAdminUser(id: string): Promise<{ kicked?: boolean }> {
  return api.post(`/api/v1/admin/users/${encodeURIComponent(id)}/kick`, {});
}

/** 获取全部系统内置细粒度权限点列表 */
export async function fetchPermissions(): Promise<PermissionItem[]> {
  const res = await api.get<PermissionsListResponse | PermissionItem[]>('/api/v1/admin/permissions');
  return Array.isArray(res) ? res : (res?.items ?? []);
}

/** 获取全部角色及其权限列表与关联用户数 */
export async function fetchRoles(): Promise<RoleItem[]> {
  const res = await api.get<RolesListResponse | RoleItem[]>('/api/v1/admin/roles');
  return Array.isArray(res) ? res : (res?.items ?? []);
}

/** 新建自定义角色 */
export function createRole(payload: CreateRolePayload): Promise<RoleItem> {
  return api.post<RoleItem>('/api/v1/admin/roles', payload);
}

/** 更新角色属性与权限集合 */
export function updateRole(id: string, payload: UpdateRolePayload): Promise<RoleItem> {
  return api.put<RoleItem>(`/api/v1/admin/roles/${encodeURIComponent(id)}`, payload);
}

/** 删除自定义角色 */
export function deleteRole(id: string): Promise<{ deleted?: boolean }> {
  return api.delete(`/api/v1/admin/roles/${encodeURIComponent(id)}`);
}
