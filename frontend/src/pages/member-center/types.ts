export type MemberTabId = 'profile' | 'security' | 'overview' | 'plans' | 'wechat';

export interface DailyConsumptionPoint {
  date: string;
  points: number;
}

export interface ModuleTaskShare {
  module: string;
  label: string;
  count: number;
}

export interface MemberOverviewData {
  tier: string;
  points_balance: number;
  points_total_used: number;
  storage_used_bytes: number;
  storage_quota_bytes: number;
  assets_count: number;
  tasks_count: number;
  valid_until?: string;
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
  concurrency: string;
  features: string[];
}

export interface WechatBindQrData {
  qr_url?: string;
  qr_svg?: string;
  scene_code?: string;
  expires_in?: number;
  bound?: boolean;
  wechat_nickname?: string;
  wechat_openid_masked?: string;
}

export const FALLBACK_OVERVIEW: MemberOverviewData = {
  tier: 'pro',
  points_balance: 3680,
  points_total_used: 1320,
  storage_used_bytes: 18.6 * 1024 * 1024 * 1024,
  storage_quota_bytes: 100 * 1024 * 1024 * 1024,
  assets_count: 142,
  tasks_count: 89,
  daily_consumption: [
    { date: '12-10', points: 140 },
    { date: '12-11', points: 215 },
    { date: '12-12', points: 180 },
    { date: '12-13', points: 290 },
    { date: '12-14', points: 165 },
    { date: '12-15', points: 245 },
    { date: '12-16', points: 195 },
  ],
  module_distribution: [
    { module: 'video', label: '视频与导演台', count: 28 },
    { module: 'image', label: '图片与电商套图', count: 24 },
    { module: 'digital_human', label: '数字人创作', count: 16 },
    { module: 'smart_clip', label: '智能剪辑与动效', count: 13 },
    { module: 'audio_music', label: '音乐与语音实验', count: 8 },
  ],
};

export const FALLBACK_PLANS: MemberPlanItem[] = [
  {
    tier: 'free',
    name: 'Free 体验版',
    price_label: '¥0 / 月',
    monthly_points: '1,000 积分',
    storage_quota: '20 GB 空间',
    concurrency: '1 并发任务',
    features: ['文生图 / 基础视频体验', '标准提示词库与历史归档', '社区技术支持'],
  },
  {
    tier: 'pro',
    name: 'Pro 创作者版',
    price_label: '¥199 / 月',
    badge: '最受欢迎',
    monthly_points: '8,000 积分',
    storage_quota: '100 GB 空间',
    concurrency: '3 并发任务',
    features: ['全功能导演台与短剧拆解', '数字人 6 模式 + 共享音色克隆', '4K 高清超分与无水印验收'],
  },
  {
    tier: 'studio',
    name: 'Studio 工作室版',
    price_label: '¥599 / 月',
    badge: '团队优选',
    monthly_points: '30,000 积分',
    storage_quota: '500 GB 空间',
    concurrency: '8 并发任务',
    features: ['多工作空间隔离与批量电商套图', '企业微信智能客服 + 短视频矩阵', '剪映草稿 ZIP / OTIO 无限导出'],
  },
  {
    tier: 'enterprise',
    name: 'Enterprise 企业专享',
    price_label: '定制授权',
    monthly_points: '无限本地算力',
    storage_quota: '2 TB+ 私有存储',
    concurrency: '集群独享队列',
    features: ['KUNGONG 8×910B 私有化集群部署', '品牌版权白标与 OpenAPI 全量授权', '7×24 专属技术架构师护航'],
  },
];

export function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  const exp = Math.min(units.length - 1, Math.floor(Math.log(bytes) / Math.log(1024)));
  const val = bytes / Math.pow(1024, exp);
  return `${val >= 100 ? val.toFixed(0) : val.toFixed(1)} ${units[exp]}`;
}

export function resolveMemberTab(raw: string | null): MemberTabId {
  if (raw === 'profile' || raw === 'security' || raw === 'overview' || raw === 'plans' || raw === 'wechat') {
    return raw;
  }
  if (raw === 'profile-security') return 'profile';
  if (raw === 'plans-redeem') return 'plans';
  return 'profile';
}
