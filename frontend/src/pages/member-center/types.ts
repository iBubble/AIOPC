export type MemberTabId = 'profile' | 'security' | 'overview' | 'plans' | 'wechat' | 'guides';

export interface DailyConsumptionPoint {
  date: string;
  label?: string;
  points: number;
  tasks?: number;
  completed?: number;
}

export interface ModuleTaskShare {
  module: string;
  label: string;
  count: number;
}

export interface MemberOverviewAssetsBreakdown {
  total: number;
  video: number;
  image: number;
  audio: number;
}

export interface MemberOverviewTasksBreakdown {
  total: number;
  running: number;
  completed: number;
  failed: number;
}

export interface MemberOverviewData {
  workspace_id?: string;
  tier: string;
  points_balance: number;
  points_total_used: number;
  storage_used_bytes: number;
  storage_quota_bytes: number;
  assets_count: number;
  tasks_count: number;
  assets: MemberOverviewAssetsBreakdown;
  tasks: MemberOverviewTasksBreakdown;
  chat_sessions: number;
  ecommerce_projects: number;
  active_sessions: number;
  valid_until?: string | null;
  daily_consumption: DailyConsumptionPoint[];
  module_distribution: ModuleTaskShare[];
}

export interface MemberPlanItem {
  tier: 'free' | 'pro' | 'studio' | 'enterprise' | string;
  name: string;
  price_label: string;
  badge?: string;
  monthly_points: string;
  storage_quota: string;
  concurrency?: string;
  features: string[];
}

export interface WechatBindQrData {
  state?: string;
  configured?: boolean;
  appid?: string;
  redirect_uri?: string;
  qr_url?: string;
  expires_in?: number;
  hint?: string;
  bound?: boolean;
  wechat_nickname?: string;
  wechat_openid?: string;
  wechat_openid_masked?: string;
}

export const EMPTY_OVERVIEW: MemberOverviewData = {
  tier: 'free',
  points_balance: 0,
  points_total_used: 0,
  storage_used_bytes: 0,
  storage_quota_bytes: 0,
  assets_count: 0,
  tasks_count: 0,
  assets: { total: 0, video: 0, image: 0, audio: 0 },
  tasks: { total: 0, running: 0, completed: 0, failed: 0 },
  chat_sessions: 0,
  ecommerce_projects: 0,
  active_sessions: 0,
  daily_consumption: [],
  module_distribution: [],
};

export function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  const exp = Math.min(units.length - 1, Math.floor(Math.log(bytes) / Math.log(1024)));
  const val = bytes / Math.pow(1024, exp);
  return `${val >= 100 ? val.toFixed(0) : val.toFixed(1)} ${units[exp]}`;
}

export function resolveMemberTab(raw: string | null): MemberTabId {
  if (raw === 'profile' || raw === 'security' || raw === 'overview' || raw === 'plans' || raw === 'wechat' || raw === 'guides') {
    return raw;
  }
  if (raw === 'profile-security') return 'profile';
  if (raw === 'plans-redeem') return 'plans';
  if (raw === 'workflow-guides') return 'guides';
  return 'profile';
}
