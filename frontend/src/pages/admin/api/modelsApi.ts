import { api } from '@/lib/api';
import type { LlmPolicyConfig, SrvorNodeItem, SystemModelProviderItem } from '@/types/adminSettings';

export interface AdminCardTypeMeta {
  card_type: string;
  display_name?: string;
  label?: string;
  description?: string;
  default_protocol?: string;
}

export interface ModelPolicyPayload {
  policy: LlmPolicyConfig;
  srvor_nodes: SrvorNodeItem[];
  card_types: AdminCardTypeMeta[];
}

export interface ModelProviderUpsertPayload {
  card_type: string;
  display_name: string;
  provider_vendor?: string;
  base_url: string;
  model_id: string;
  protocol: string;
  api_key?: string;
  clear_api_key?: boolean;
  is_default?: boolean;
  enabled?: boolean;
  priority?: number;
  extra_config?: Record<string, unknown>;
}

export interface ModelProviderTestResult {
  id?: string;
  online: boolean;
  status_code?: number;
  latency_ms?: number;
  target_url?: string;
  message: string;
}

export interface ModelProviderFetchResult {
  models: string[];
  total: number;
}

function normalizePolicyResponse(raw: unknown): ModelPolicyPayload {
  const obj = (raw && typeof raw === 'object' ? raw : {}) as Record<string, unknown>;
  const policyRaw = (obj.policy && typeof obj.policy === 'object' ? obj.policy : obj) as Record<string, unknown>;
  return {
    policy: {
      allow_user_override: policyRaw.allow_user_override !== false,
      default_route_mode: String(policyRaw.default_route_mode ?? 'user_first'),
      fallback_to_srvor: policyRaw.fallback_to_srvor !== false,
      audit_prompt_enabled: Boolean(policyRaw.audit_prompt_enabled),
      updated_at: typeof policyRaw.updated_at === 'string' ? policyRaw.updated_at : undefined,
    },
    srvor_nodes: Array.isArray(obj.srvor_nodes) ? (obj.srvor_nodes as SrvorNodeItem[]) : [],
    card_types: Array.isArray(obj.card_types) ? (obj.card_types as AdminCardTypeMeta[]) : [],
  };
}

function normalizeFetchedModels(raw: unknown): ModelProviderFetchResult {
  const obj = (raw && typeof raw === 'object' ? raw : {}) as Record<string, unknown>;
  const listRaw = Array.isArray(raw)
    ? raw
    : Array.isArray(obj.models)
      ? obj.models
      : Array.isArray(obj.items)
        ? obj.items
        : [];
  const models = listRaw
    .map((m) => (typeof m === 'string' ? m : String((m as { id?: string; name?: string })?.id ?? (m as { name?: string })?.name ?? '')))
    .filter(Boolean);
  return { models, total: Number(obj.total ?? models.length) };
}

/** 读取大模型路由策略、支持卡片目录与本机 SRVOR 节点健康列表 */
export async function getModelPolicy(): Promise<ModelPolicyPayload> {
  const res = await api.get<unknown>('/api/v1/admin/models/policy');
  return normalizePolicyResponse(res);
}

/** 更新全局大模型路由策略与用户覆盖开关 */
export async function updateModelPolicy(payload: Partial<LlmPolicyConfig>): Promise<LlmPolicyConfig> {
  const res = await api.put<unknown>('/api/v1/admin/models/policy', payload);
  return normalizePolicyResponse(res).policy;
}

/** 查询全局模型与全驱渠道列表（可选按 card_type 过滤） */
export async function listModelProviders(cardType?: string): Promise<{ items: SystemModelProviderItem[]; total: number }> {
  const query = cardType && cardType !== 'all' ? { card_type: cardType } : undefined;
  const res = await api.get<{ items?: SystemModelProviderItem[]; total?: number }>('/api/v1/admin/models/providers', { query });
  const items = Array.isArray(res?.items) ? res.items : Array.isArray(res) ? (res as SystemModelProviderItem[]) : [];
  return { items, total: Number(res?.total ?? items.length) };
}

/** 新建全局模型渠道（API Key 由服务端 AES-256-GCM 加密） */
export function createModelProvider(payload: ModelProviderUpsertPayload): Promise<SystemModelProviderItem> {
  return api.post<SystemModelProviderItem>('/api/v1/admin/models/providers', payload);
}

/** 更新全局模型渠道（留空 api_key 且未勾选清空时保留原密文） */
export function updateModelProvider(id: string, payload: Partial<ModelProviderUpsertPayload>): Promise<SystemModelProviderItem> {
  return api.put<SystemModelProviderItem>(`/api/v1/admin/models/providers/${encodeURIComponent(id)}`, payload);
}

/** 删除全局模型渠道 */
export function deleteModelProvider(id: string): Promise<{ deleted?: boolean }> {
  return api.delete<{ deleted?: boolean }>(`/api/v1/admin/models/providers/${encodeURIComponent(id)}`);
}

/** 测试单条全局模型渠道连通性与延迟 */
export function testModelProvider(
  id: string,
  override?: { base_url?: string; api_key?: string },
): Promise<ModelProviderTestResult> {
  return api.post<ModelProviderTestResult>(`/api/v1/admin/models/providers/${encodeURIComponent(id)}/test`, override ?? {});
}

/** 拉取远端模型 ID 列表 */
export async function fetchProviderRemoteModels(
  id: string,
  override?: { base_url?: string; api_key?: string },
): Promise<ModelProviderFetchResult> {
  const res = await api.post<unknown>(`/api/v1/admin/models/providers/${encodeURIComponent(id)}/fetch-models`, override ?? {});
  return normalizeFetchedModels(res);
}
