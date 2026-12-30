import type {
  AdminOverviewData,
  AdminUserItem,
  AuditLogItem,
  PermissionItem,
  RoleItem,
  SystemSettingsPayload,
} from '@/types/admin';
import type { PaginatedData } from '@/types/api';

export type {
  AdminOverviewData,
  AdminUserItem,
  AuditLogItem,
  PermissionItem,
  RoleItem,
  SystemSettingsPayload,
};

export interface AdminAuditQuery {
  page?: number;
  page_size?: number;
  q?: string;
  action?: string;
  resource_type?: string;
  operator_user_id?: string;
}

export interface AdminUsersQuery {
  page?: number;
  page_size?: number;
  q?: string;
  status?: string;
  role_code?: string;
}

export interface CreateAdminUserPayload {
  username: string;
  password: string;
  nickname?: string;
  email?: string;
  phone?: string;
  status?: string;
  role_ids?: string[];
  tier?: string;
  initial_points?: number;
  points_balance?: number;
  storage_quota_gb?: number;
}

export interface UpdateAdminUserPayload {
  nickname?: string;
  email?: string;
  phone?: string;
  status?: string;
  role_ids?: string[];
  tier?: string;
  storage_quota_gb?: number;
}

export interface PermissionsListResponse {
  items: PermissionItem[];
  total: number;
}

export interface RolesListResponse {
  items: RoleItem[];
  total: number;
}

export interface CreateRolePayload {
  code: string;
  name: string;
  description?: string;
  status?: string;
  permissions: string[];
}

export interface UpdateRolePayload {
  name?: string;
  description?: string;
  status?: string;
  permissions?: string[];
}

export type AdminPaginated<T> = PaginatedData<T>;
