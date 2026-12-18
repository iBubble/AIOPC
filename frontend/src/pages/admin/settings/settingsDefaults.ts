import { ALL_MODULES } from '@/routes/modules';
import type { SystemSettingsPayload } from '../api/coreApi';

/** 构建全量 21 个前台模块的默认导航开关映射 */
export function buildDefaultNavSwitches(): Record<string, boolean> {
  const out: Record<string, boolean> = {};
  for (const mod of ALL_MODULES) {
    out[mod.slug] = mod.defaultSidebarVisible !== false;
  }
  return out;
}

export const EMPTY_SYSTEM_SETTINGS: SystemSettingsPayload = {
  branding: {
    brand_name: 'OPC工作站',
    brand_subtitle: '新媒体 Agent 智能工作台',
    copyright_text: '© 2026 OPC工作站 · 全模态 AI 创作平台',
    logo_url: '',
  },
  registration_policy: {
    allow_registration: true,
    require_invite_code: false,
    default_register_points: 1000,
    default_storage_quota_gb: 100,
    default_role_code: 'creator',
  },
  rate_limits: {
    api_rpm: 120,
    upload_max_mb: 2048,
    max_concurrent_tasks_per_user: 5,
    chat_max_attachments: 8,
  },
  security_policy: {
    password_min_length: 12,
    password_max_length: 128,
    session_ttl_hours: 168,
    kick_on_password_change: true,
  },
  nav_switches: buildDefaultNavSwitches(),
};

/** 合并服务端配置与默认兜底值，确保全部字段可控 */
export function normalizeSystemSettings(raw?: Partial<SystemSettingsPayload> | null): SystemSettingsPayload {
  const defaultNav = buildDefaultNavSwitches();
  return {
    branding: { ...EMPTY_SYSTEM_SETTINGS.branding, ...(raw?.branding ?? {}) },
    registration_policy: {
      ...EMPTY_SYSTEM_SETTINGS.registration_policy,
      ...(raw?.registration_policy ?? {}),
    },
    rate_limits: { ...EMPTY_SYSTEM_SETTINGS.rate_limits, ...(raw?.rate_limits ?? {}) },
    security_policy: { ...EMPTY_SYSTEM_SETTINGS.security_policy, ...(raw?.security_policy ?? {}) },
    nav_switches: { ...defaultNav, ...(raw?.nav_switches ?? {}) },
    points_billing: raw?.points_billing,
    llm_policy: raw?.llm_policy,
  };
}
