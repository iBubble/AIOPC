import { api } from '@/lib/api';
import type {
  AdminAvatarRoleItem,
  AdminCharacterItem,
  AdminMotionTemplateItem,
  AdminTalkingTemplateItem,
  AdminVoiceProfileItem,
} from '@/types/adminResources';

export interface PaginatedCatalog<T> {
  items: T[];
  total: number;
  page: number;
  page_size: number;
}

async function listCatalog<T>(
  path: string,
  query?: Record<string, string | number | boolean | undefined>,
): Promise<PaginatedCatalog<T>> {
  const res = await api.get<Partial<PaginatedCatalog<T>>>(path, { query });
  const items = Array.isArray(res?.items) ? res.items : [];
  return {
    items,
    total: Number(res?.total ?? items.length),
    page: Number(res?.page ?? query?.page ?? 1),
    page_size: Number(res?.page_size ?? query?.page_size ?? 24),
  };
}

// 1. 角色姿态服饰库 (character_catalog)
export const listAdminCharacters = (params?: {
  kind?: string;
  scope?: string;
  q?: string;
  page?: number;
  page_size?: number;
}) =>
  listCatalog<AdminCharacterItem>('/api/v1/admin/assets/characters', {
    kind: params?.kind && params.kind !== 'all' ? params.kind : undefined,
    scope: params?.scope && params.scope !== 'all' ? params.scope : undefined,
    q: params?.q?.trim() || undefined,
    page: params?.page ?? 1,
    page_size: params?.page_size ?? 24,
  });

export const createAdminCharacter = (payload: Partial<AdminCharacterItem>) =>
  api.post<AdminCharacterItem>('/api/v1/admin/assets/characters', payload);

export const updateAdminCharacter = (id: string, payload: Partial<AdminCharacterItem>) =>
  api.put<AdminCharacterItem>(`/api/v1/admin/assets/characters/${encodeURIComponent(id)}`, payload);

export const deleteAdminCharacter = (id: string) =>
  api.delete<{ deleted?: boolean }>(`/api/v1/admin/assets/characters/${encodeURIComponent(id)}`);

// 2. 动作白模库 (motion_templates)
export const listAdminMotions = (params?: {
  template_type?: string;
  review_status?: string;
  q?: string;
  page?: number;
  page_size?: number;
}) =>
  listCatalog<AdminMotionTemplateItem>('/api/v1/admin/assets/motions', {
    template_type: params?.template_type && params.template_type !== 'all' ? params.template_type : undefined,
    review_status: params?.review_status && params.review_status !== 'all' ? params.review_status : undefined,
    q: params?.q?.trim() || undefined,
    page: params?.page ?? 1,
    page_size: params?.page_size ?? 24,
  });

export const updateAdminMotion = (id: string, payload: Partial<AdminMotionTemplateItem>) =>
  api.put<AdminMotionTemplateItem>(`/api/v1/admin/assets/motions/${encodeURIComponent(id)}`, payload);

export const reviewAdminMotion = (id: string, reviewStatus: 'approved' | 'rejected', note?: string) =>
  api.post<AdminMotionTemplateItem>(`/api/v1/admin/assets/motions/${encodeURIComponent(id)}/review`, {
    review_status: reviewStatus,
    note,
  });

export const deleteAdminMotion = (id: string) =>
  api.delete<{ deleted?: boolean }>(`/api/v1/admin/assets/motions/${encodeURIComponent(id)}`);

// 3. 共享音色库 (voice_profiles)
export const listAdminVoices = (params?: { source?: string; dialect?: string; q?: string; page?: number; page_size?: number }) =>
  listCatalog<AdminVoiceProfileItem>('/api/v1/admin/assets/voices', {
    source: params?.source && params.source !== 'all' ? params.source : undefined,
    dialect: params?.dialect && params.dialect !== 'all' ? params.dialect : undefined,
    q: params?.q?.trim() || undefined,
    page: params?.page ?? 1,
    page_size: params?.page_size ?? 24,
  });

export const createAdminVoice = (payload: Partial<AdminVoiceProfileItem>) =>
  api.post<AdminVoiceProfileItem>('/api/v1/admin/assets/voices', payload);

export const updateAdminVoice = (id: string, payload: Partial<AdminVoiceProfileItem>) =>
  api.put<AdminVoiceProfileItem>(`/api/v1/admin/assets/voices/${encodeURIComponent(id)}`, payload);

export const deleteAdminVoice = (id: string) =>
  api.delete<{ deleted?: boolean }>(`/api/v1/admin/assets/voices/${encodeURIComponent(id)}`);

// 4. 公共数字人主播库 (avatar_custom_roles)
export const listAdminAvatars = (params?: { is_public?: string; q?: string; page?: number; page_size?: number }) =>
  listCatalog<AdminAvatarRoleItem>('/api/v1/admin/assets/avatars', {
    is_public: params?.is_public && params.is_public !== 'all' ? params.is_public : undefined,
    q: params?.q?.trim() || undefined,
    page: params?.page ?? 1,
    page_size: params?.page_size ?? 24,
  });

export const createAdminAvatar = (payload: Partial<AdminAvatarRoleItem>) =>
  api.post<AdminAvatarRoleItem>('/api/v1/admin/assets/avatars', payload);

export const updateAdminAvatar = (id: string, payload: Partial<AdminAvatarRoleItem>) =>
  api.put<AdminAvatarRoleItem>(`/api/v1/admin/assets/avatars/${encodeURIComponent(id)}`, payload);

export const deleteAdminAvatar = (id: string) =>
  api.delete<{ deleted?: boolean }>(`/api/v1/admin/assets/avatars/${encodeURIComponent(id)}`);

// 5. 口播动效模板库 (talking_templates)
export const listAdminTalkingTemplates = (params?: {
  category?: string;
  aspect_ratio?: string;
  q?: string;
  page?: number;
  page_size?: number;
}) =>
  listCatalog<AdminTalkingTemplateItem>('/api/v1/admin/assets/talking-templates', {
    category: params?.category && params.category !== 'all' ? params.category : undefined,
    aspect_ratio: params?.aspect_ratio && params.aspect_ratio !== 'all' ? params.aspect_ratio : undefined,
    q: params?.q?.trim() || undefined,
    page: params?.page ?? 1,
    page_size: params?.page_size ?? 24,
  });

export const createAdminTalkingTemplate = (payload: Partial<AdminTalkingTemplateItem>) =>
  api.post<AdminTalkingTemplateItem>('/api/v1/admin/assets/talking-templates', payload);

export const updateAdminTalkingTemplate = (id: string, payload: Partial<AdminTalkingTemplateItem>) =>
  api.put<AdminTalkingTemplateItem>(`/api/v1/admin/assets/talking-templates/${encodeURIComponent(id)}`, payload);

export const deleteAdminTalkingTemplate = (id: string) =>
  api.delete<{ deleted?: boolean }>(`/api/v1/admin/assets/talking-templates/${encodeURIComponent(id)}`);

export interface AdminCatalogBatchResult {
  action: string;
  affected_ids: string[];
  affected_count: number;
  not_found_ids: string[];
}

export const batchAdminCharacters = (ids: string[], action: 'delete' | 'set_public' | 'set_private') =>
  api.post<AdminCatalogBatchResult>('/api/v1/admin/assets/characters/batch', { ids, action });

export const batchAdminMotions = (
  ids: string[],
  action: 'approve' | 'reject' | 'delete',
  note?: string,
) => api.post<AdminCatalogBatchResult>('/api/v1/admin/assets/motions/batch', { ids, action, note });

export const batchAdminVoices = (ids: string[], action: 'delete') =>
  api.post<AdminCatalogBatchResult>('/api/v1/admin/assets/voices/batch', { ids, action });

export const batchAdminAvatars = (ids: string[], action: 'delete' | 'set_public' | 'set_private') =>
  api.post<AdminCatalogBatchResult>('/api/v1/admin/assets/avatars/batch', { ids, action });

export const batchAdminTalkingTemplates = (ids: string[], action: 'enable' | 'disable' | 'delete') =>
  api.post<AdminCatalogBatchResult>('/api/v1/admin/assets/talking-templates/batch', { ids, action });
