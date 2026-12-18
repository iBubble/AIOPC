import { api } from '@/lib/api';
import type { PaginatedData } from '@/types/api';
import type {
  ActivationCardItem,
  CardsQuery,
  CreateCardsBatchPayload,
  CreateCardsBatchResponse,
  PointsAdjustPayload,
  PointsAdjustResult,
  PointsLedgerItem,
  PointsLedgerQuery,
  PointsPricingResponse,
  PointsUserAccount,
  PointsUsersQuery,
  UpdatePointsPricingPayload,
} from './coreBillingTypes';
import type { SystemSettingsPayload } from './coreTypes';

/** 分页查询用户积分账户余额与累计消耗 */
export function fetchPointsUsers(query: PointsUsersQuery = {}): Promise<PaginatedData<PointsUserAccount>> {
  return api.get<PaginatedData<PointsUserAccount>>('/api/v1/admin/points/users', {
    query: { ...query },
  });
}

/** 管理员对用户执行充扣积分调账 */
export function adjustUserPoints(payload: PointsAdjustPayload): Promise<PointsAdjustResult> {
  return api.post<PointsAdjustResult>('/api/v1/admin/points/adjust', payload);
}

/** 分页查询全站积分变动流水账本 */
export function fetchPointsLedger(query: PointsLedgerQuery = {}): Promise<PaginatedData<PointsLedgerItem>> {
  return api.get<PaginatedData<PointsLedgerItem>>('/api/v1/admin/points/ledger', {
    query: { ...query },
  });
}

/** 获取全站积分扣费总开关与各 AI 模块单次消耗规则 */
export function fetchPointsPricing(): Promise<PointsPricingResponse> {
  return api.get<PointsPricingResponse>('/api/v1/admin/points/pricing');
}

/** 更新全站积分扣费开关与模块定价规则 */
export function updatePointsPricing(payload: UpdatePointsPricingPayload): Promise<PointsPricingResponse> {
  return api.put<PointsPricingResponse>('/api/v1/admin/points/pricing', payload);
}

/** 分页查询会员积分卡密列表 */
export function fetchActivationCards(query: CardsQuery = {}): Promise<PaginatedData<ActivationCardItem>> {
  return api.get<PaginatedData<ActivationCardItem>>('/api/v1/admin/cards', {
    query: { ...query },
  });
}

/** 批量生成会员积分卡密 */
export function createActivationCardsBatch(
  payload: CreateCardsBatchPayload,
): Promise<CreateCardsBatchResponse> {
  return api.post<CreateCardsBatchResponse>('/api/v1/admin/cards/batch', payload);
}

/** 作废未使用的卡密 */
export function revokeActivationCard(id: string): Promise<{ revoked?: boolean; status?: string }> {
  return api.post(`/api/v1/admin/cards/${encodeURIComponent(id)}/revoke`, {});
}

/** 获取系统设置全量配置 */
export function fetchSystemSettings(): Promise<SystemSettingsPayload> {
  return api.get<SystemSettingsPayload>('/api/v1/admin/settings');
}

/** 保存系统设置（品牌白标、注册与安全策略、限流及导航模块开关） */
export function updateSystemSettings(
  payload: Partial<SystemSettingsPayload>,
): Promise<SystemSettingsPayload> {
  return api.put<SystemSettingsPayload>('/api/v1/admin/settings', payload);
}
