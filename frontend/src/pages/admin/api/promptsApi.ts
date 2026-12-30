import { api } from '@/lib/api';
import { invalidatePromptCraftCache } from '@/lib/promptCraftApi';
import type {
  AdminDirectorPackItem,
  AdminDirectorScriptItem,
  AdminMasterPromptItem,
  AdminPromptCraftItem,
} from '@/types/adminResources';

export interface AdminPromptsListResult {
  items: AdminMasterPromptItem[];
  total: number;
  page: number;
  page_size: number;
  modality_counts: Record<string, number>;
}

export interface AdminDirectorPacksResult {
  items: AdminDirectorPackItem[];
  total: number;
  page: number;
  page_size: number;
}

export interface AdminDirectorScriptsResult {
  items: AdminDirectorScriptItem[];
  total: number;
  page: number;
  page_size: number;
}

/** 分页检索大师提示词库与各模态统计计数 */
export async function listAdminPrompts(params?: {
  modality?: string;
  category?: string;
  q?: string;
  page?: number;
  page_size?: number;
}): Promise<AdminPromptsListResult> {
  const res = await api.get<Partial<AdminPromptsListResult>>('/api/v1/admin/prompts/templates', {
    query: {
      modality: params?.modality && params.modality !== 'all' ? params.modality : undefined,
      category: params?.category || undefined,
      q: params?.q?.trim() || undefined,
      page: params?.page ?? 1,
      page_size: params?.page_size ?? 24,
    },
  });
  const items = Array.isArray(res?.items) ? res.items : [];
  return {
    items,
    total: Number(res?.total ?? items.length),
    page: Number(res?.page ?? params?.page ?? 1),
    page_size: Number(res?.page_size ?? params?.page_size ?? 24),
    modality_counts: res?.modality_counts ?? {},
  };
}

export function createAdminPrompt(payload: Partial<AdminMasterPromptItem>): Promise<AdminMasterPromptItem> {
  return api.post<AdminMasterPromptItem>('/api/v1/admin/prompts/templates', payload);
}

export function updateAdminPrompt(id: string, payload: Partial<AdminMasterPromptItem>): Promise<AdminMasterPromptItem> {
  return api.put<AdminMasterPromptItem>(`/api/v1/admin/prompts/templates/${encodeURIComponent(id)}`, payload);
}

export function deleteAdminPrompt(id: string): Promise<{ deleted?: boolean }> {
  return api.delete<{ deleted?: boolean }>(`/api/v1/admin/prompts/templates/${encodeURIComponent(id)}`);
}

/** 分页检索全站导演包（公共示范与工作空间包） */
export async function listAdminDirectorPacks(params?: {
  q?: string;
  page?: number;
  page_size?: number;
}): Promise<AdminDirectorPacksResult> {
  const res = await api.get<Partial<AdminDirectorPacksResult>>('/api/v1/admin/prompts/packs', {
    query: {
      q: params?.q?.trim() || undefined,
      page: params?.page ?? 1,
      page_size: params?.page_size ?? 20,
    },
  });
  const items = Array.isArray(res?.items) ? res.items : [];
  return {
    items,
    total: Number(res?.total ?? items.length),
    page: Number(res?.page ?? params?.page ?? 1),
    page_size: Number(res?.page_size ?? params?.page_size ?? 20),
  };
}

export function updateAdminDirectorPack(
  id: string,
  payload: Omit<Partial<AdminDirectorPackItem>, 'workspace_id'> & { workspace_id?: string | null },
): Promise<AdminDirectorPackItem> {
  return api.put<AdminDirectorPackItem>(`/api/v1/admin/prompts/packs/${encodeURIComponent(id)}`, payload);
}

export function deleteAdminDirectorPack(id: string): Promise<{ deleted?: boolean }> {
  return api.delete<{ deleted?: boolean }>(`/api/v1/admin/prompts/packs/${encodeURIComponent(id)}`);
}

/** 分页检索 AI 影视导演分镜剧本模板 */
export async function listAdminDirectorScripts(params?: {
  script_kind?: string;
  category?: string;
  q?: string;
  page?: number;
  page_size?: number;
}): Promise<AdminDirectorScriptsResult> {
  const res = await api.get<Partial<AdminDirectorScriptsResult>>('/api/v1/admin/prompts/director-scripts', {
    query: {
      script_kind: params?.script_kind && params.script_kind !== 'all' ? params.script_kind : undefined,
      category: params?.category?.trim() || undefined,
      q: params?.q?.trim() || undefined,
      page: params?.page ?? 1,
      page_size: params?.page_size ?? 20,
    },
  });
  const items = Array.isArray(res?.items) ? res.items : [];
  return {
    items,
    total: Number(res?.total ?? items.length),
    page: Number(res?.page ?? params?.page ?? 1),
    page_size: Number(res?.page_size ?? params?.page_size ?? 20),
  };
}

export function createAdminDirectorScript(payload: Partial<AdminDirectorScriptItem>): Promise<AdminDirectorScriptItem> {
  return api.post<AdminDirectorScriptItem>('/api/v1/admin/prompts/director-scripts', payload);
}

export function updateAdminDirectorScript(
  id: string,
  payload: Partial<AdminDirectorScriptItem>,
): Promise<AdminDirectorScriptItem> {
  return api.put<AdminDirectorScriptItem>(`/api/v1/admin/prompts/director-scripts/${encodeURIComponent(id)}`, payload);
}

export function deleteAdminDirectorScript(id: string): Promise<{ deleted?: boolean }> {
  return api.delete<{ deleted?: boolean }>(`/api/v1/admin/prompts/director-scripts/${encodeURIComponent(id)}`);
}

export interface AdminPromptCraftListResult {
  items: AdminPromptCraftItem[];
  total: number;
  page: number;
  page_size: number;
  domain_counts: Record<string, number>;
  categories_by_domain: Record<string, Record<string, number>>;
}

export async function listAdminPromptCraft(params?: {
  domain?: string;
  category?: string;
  enabled?: string;
  q?: string;
  page?: number;
  page_size?: number;
}): Promise<AdminPromptCraftListResult> {
  const res = await api.get<Partial<AdminPromptCraftListResult>>('/api/v1/admin/prompts/craft', {
    query: {
      domain: params?.domain && params.domain !== 'all' ? params.domain : undefined,
      category: params?.category || undefined,
      enabled: params?.enabled && params.enabled !== 'all' ? params.enabled : undefined,
      q: params?.q?.trim() || undefined,
      page: params?.page ?? 1,
      page_size: params?.page_size ?? 24,
    },
  });
  const items = Array.isArray(res?.items) ? res.items : [];
  return {
    items,
    total: Number(res?.total ?? items.length),
    page: Number(res?.page ?? params?.page ?? 1),
    page_size: Number(res?.page_size ?? params?.page_size ?? 24),
    domain_counts: res?.domain_counts ?? {},
    categories_by_domain: res?.categories_by_domain ?? {},
  };
}

export async function createAdminPromptCraft(payload: Partial<AdminPromptCraftItem>): Promise<AdminPromptCraftItem> {
  const res = await api.post<AdminPromptCraftItem>('/api/v1/admin/prompts/craft', payload);
  invalidatePromptCraftCache();
  return res;
}

export async function updateAdminPromptCraft(id: string, payload: Partial<AdminPromptCraftItem>): Promise<AdminPromptCraftItem> {
  const res = await api.put<AdminPromptCraftItem>(`/api/v1/admin/prompts/craft/${encodeURIComponent(id)}`, payload);
  invalidatePromptCraftCache();
  return res;
}

export async function deleteAdminPromptCraft(id: string): Promise<{ deleted?: boolean }> {
  const res = await api.delete<{ deleted?: boolean }>(`/api/v1/admin/prompts/craft/${encodeURIComponent(id)}`);
  invalidatePromptCraftCache();
  return res;
}

export async function batchAdminPromptCraft(action: 'enable' | 'disable' | 'delete', ids: string[]): Promise<{ affected?: number }> {
  const res = await api.post<{ affected?: number }>('/api/v1/admin/prompts/craft/batch', { action, ids });
  invalidatePromptCraftCache();
  return res;
}
