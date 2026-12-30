// 后台管理核心类型定义：RBAC 权限、用户、概览审计与积分卡密体系

export interface PermissionItem {
  code: string;
  module: string;
  name: string;
  description?: string;
  kind?: string;
  sort_order?: number;
}

export interface RoleItem {
  id: string;
  code: string;
  name: string;
  description?: string;
  is_system: boolean;
  status: 'active' | 'disabled' | string;
  permissions?: string[];
  permission_count?: number;
  user_count?: number;
  created_at?: string;
  updated_at?: string;
}

export interface AdminUserItem {
  id: string;
  username: string;
  nickname: string;
  email?: string;
  phone?: string;
  avatar_url?: string;
  role: string;
  roles?: { id: string; code: string; name: string }[];
  permissions?: string[];
  can_access_admin?: boolean;
  status: 'active' | 'disabled' | 'suspended' | string;
  workspace_id?: string;
  plan_name?: string;
  tier?: string;
  credits?: number;
  points_balance?: number;
  storage_used_bytes?: number;
  storage_quota_bytes?: number;
  last_login_at?: string;
  created_at?: string;
  updated_at?: string;
}

export interface AuditLogItem {
  id: string;
  operator_user_id: string;
  operator_username: string;
  action: string;
  resource_type: string;
  resource_id?: string;
  summary: string;
  detail?: Record<string, unknown>;
  client_ip?: string;
  created_at: string;
}

export interface AdminOverviewDailyStat {
  date: string;
  tasks_count: number;
  points_spent: number;
  new_users?: number;
}

export interface AdminOverviewData {
  users_total: number;
  users_active: number;
  tasks_total: number;
  tasks_running: number;
  tasks_completed: number;
  tasks_failed: number;
  assets_total: number;
  storage_used_bytes: number;
  points_billing_enabled: boolean;
  points_total_balance?: number;
  points_consumed_today?: number;
  srvor_online?: boolean;
  npu_count?: number;
  daily_stats?: AdminOverviewDailyStat[];
  recent_audits?: AuditLogItem[];
}

export interface PointsUserAccount {
  user_id: string;
  username: string;
  nickname?: string;
  workspace_id?: string;
  tier?: string;
  points_balance: number;
  points_total_earned?: number;
  points_total_used?: number;
  status?: string;
  updated_at?: string;
}

export interface PointsLedgerItem {
  id: string;
  user_id: string;
  username?: string;
  workspace_id?: string;
  change_type: string;
  delta: number;
  balance_after: number;
  ref_type?: string;
  ref_id?: string;
  reason: string;
  operator_user_id?: string;
  meta?: Record<string, unknown>;
  created_at: string;
}

export interface PointsPricingRule {
  module_key: string;
  display_name: string;
  category: string;
  cost_points: number;
  unit_desc: string;
  enabled: boolean;
  description?: string;
  updated_at?: string;
}

export interface ActivationCardItem {
  id: string;
  code: string;
  batch_no?: string;
  tier?: string;
  points_value: number;
  duration_days?: number;
  status: 'unused' | 'redeemed' | 'expired' | 'disabled' | string;
  redeemed_by?: string;
  redeemed_by_username?: string;
  redeemed_at?: string;
  expires_at?: string;
  remark?: string;
  created_at?: string;
}
