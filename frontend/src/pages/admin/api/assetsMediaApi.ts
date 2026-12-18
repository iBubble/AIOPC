import { api } from '@/lib/api';
import type { AdminMediaAssetItem } from '@/types/adminResources';

export interface AdminMediaListResult {
  items: AdminMediaAssetItem[];
  total: number;
  page: number;
  page_size: number;
}

/** 跨租户检索全站媒体素材（支持按类型、来源标签、工作空间与关键词分页） */
export async function listAdminMediaAssets(params?: {
  asset_type?: string;
  source_tag?: string;
  workspace_id?: string;
  q?: string;
  page?: number;
  page_size?: number;
}): Promise<AdminMediaListResult> {
  const res = await api.get<Partial<AdminMediaListResult>>('/api/v1/admin/assets/media', {
    query: {
      asset_type: params?.asset_type && params.asset_type !== 'all' ? params.asset_type : undefined,
      source_tag: params?.source_tag && params.source_tag !== 'all' ? params.source_tag : undefined,
      workspace_id: params?.workspace_id?.trim() || undefined,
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
  };
}

/** 删除全站媒体素材（force=false 时校验引用保护，force=true 强制清理） */
export function deleteAdminMediaAsset(id: string, force = false): Promise<{ deleted?: boolean }> {
  return api.delete<{ deleted?: boolean }>(`/api/v1/admin/assets/media/${encodeURIComponent(id)}`, {
    query: force ? { force: 1 } : undefined,
  });
}
