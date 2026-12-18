// 后台系统设置、全局大模型渠道路由与 SRVOR 节点状态类型定义

export interface AdminBrandingSettings {
  brand_name: string;
  brand_subtitle: string;
  copyright_text: string;
  logo_url?: string;
}

export interface AdminRegistrationPolicy {
  allow_registration: boolean;
  require_invite_code?: boolean;
  default_register_points: number;
  default_storage_quota_gb: number;
  default_role_code?: string;
}

export interface AdminRateLimitsConfig {
  api_rpm?: number;
  upload_max_mb?: number;
  max_concurrent_tasks_per_user?: number;
  chat_max_attachments?: number;
}

export interface AdminSecurityPolicy {
  password_min_length: number;
  password_max_length: number;
  session_ttl_hours?: number;
  kick_on_password_change?: boolean;
  allow_user_provider_override?: boolean;
}

export interface SystemSettingsPayload {
  branding: AdminBrandingSettings;
  registration_policy: AdminRegistrationPolicy;
  rate_limits: AdminRateLimitsConfig;
  nav_switches: Record<string, boolean>;
  security_policy: AdminSecurityPolicy;
  points_billing?: { enabled: boolean };
  llm_policy?: LlmPolicyConfig;
}

export interface SystemModelProviderItem {
  id: string;
  card_type: string;
  display_name: string;
  provider_vendor: string;
  base_url: string;
  model_id: string;
  protocol: string;
  has_api_key?: boolean;
  api_key_masked: string;
  is_default: boolean;
  enabled: boolean;
  priority: number;
  extra_config?: Record<string, unknown>;
  created_at?: string;
  updated_at?: string;
}

export interface LlmPolicyConfig {
  allow_user_override: boolean;
  default_route_mode?: 'user_first' | 'global_first' | 'srvor_only' | string;
  fallback_to_srvor?: boolean;
  audit_prompt_enabled?: boolean;
  updated_at?: string;
}

export interface SrvorNodeItem {
  id: string;
  name: string;
  port: number;
  endpoint?: string;
  role: string;
  category?: string;
  online: boolean;
  latency_ms?: number;
  status?: 'online' | 'degraded' | 'offline' | string;
  model_name?: string;
  npu_indices?: number[];
  note?: string;
}
