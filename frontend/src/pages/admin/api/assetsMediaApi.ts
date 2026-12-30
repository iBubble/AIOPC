import { api } from '@/lib/api';
import { downloadBlobWithAuth } from '@/pages/asset-lib/downloadUtils';
import type { AdminMediaAssetItem } from '@/types/adminResources';

export interface AdminMediaListResult {
  items: AdminMediaAssetItem[];
  total: number;
  page: number;
  page_size: number;
}

export interface AdminMediaBatchBlockedItem {
  id: string;
  filename: string;
  workspace_id: string;
  references: Record<string, number>;
}

export interface AdminMediaCascadeStats {
  tasks_deleted: number;
  tasks_updated: number;
  ecommerce_deleted: number;
  ecommerce_updated: number;
  publish_tasks_deleted: number;
}

export interface AdminMediaBatchDeleteResult {
  deleted_ids: string[];
  deleted_count: number;
  blocked: AdminMediaBatchBlockedItem[];
  blocked_count: number;
  not_found_ids: string[];
  freed_bytes: number;
  cascade?: AdminMediaCascadeStats;
}

/** 跨租户检索全站媒体素材或成品（支持按库别、类型、来源模块/标签、工作空间与关键词分页） */
export async function listAdminMediaAssets(params?: {
  library_scope?: 'all' | 'material' | 'output';
  module?: string;
  asset_type?: string;
  source_tag?: string;
  workspace_id?: string;
  q?: string;
  page?: number;
  page_size?: number;
}): Promise<AdminMediaListResult> {
  const res = await api.get<Partial<AdminMediaListResult>>('/api/v1/admin/assets/media', {
    query: {
      library_scope: params?.library_scope && params.library_scope !== 'all' ? params.library_scope : undefined,
      module: params?.module && params.module !== 'all' ? params.module : undefined,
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

/** 删除全站媒体素材（force=false 时校验引用保护；cascadeOutput=true 时连带清理所属用户前台对应生成物） */
export function deleteAdminMediaAsset(
  id: string,
  force = false,
  cascadeOutput = false,
): Promise<{ deleted?: boolean; cascade?: AdminMediaCascadeStats }> {
  const effectiveForce = force || cascadeOutput;
  return api.delete<{ deleted?: boolean; cascade?: AdminMediaCascadeStats }>(
    `/api/v1/admin/assets/media/${encodeURIComponent(id)}`,
    {
      query: {
        force: effectiveForce ? 1 : undefined,
        cascade_output: cascadeOutput ? 1 : undefined,
      },
    },
  );
}

/** 批量删除全站媒体素材/成品（支持引用保护跳过或级联清理前台生成物） */
export function batchDeleteAdminMediaAssets(
  ids: string[],
  force = false,
  cascadeOutputs = false,
): Promise<AdminMediaBatchDeleteResult> {
  return api.post<AdminMediaBatchDeleteResult>('/api/v1/admin/assets/media/batch-delete', {
    ids,
    force: force || cascadeOutputs,
    cascade_outputs: cascadeOutputs || undefined,
  });
}

/** 跨工作空间批量流式打包 ZIP 下载 */
export function downloadAdminMediaBatchZip(ids: string[], zipName?: string): Promise<void> {
  const filename = zipName || `opc-admin-assets-${ids.length}.zip`;
  return downloadBlobWithAuth('/api/v1/admin/assets/media/batch-zip', filename, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ ids, zip_name: filename }),
  });
}
