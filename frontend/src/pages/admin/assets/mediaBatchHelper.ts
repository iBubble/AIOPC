import type { AdminMediaAssetItem } from '@/types/adminResources';
import {
  batchDeleteAdminMediaAssets,
  downloadAdminMediaBatchZip,
} from '../api/assetsMediaApi';
import type { FeedbackState } from '../shared/AdminFeedbackBanner';
import { extractErrorMessage, formatBytes } from '../shared/formatUtils';

/** 批量删除全站媒体素材/成品并统一处理引用保护跳过、前台级联清理与反馈横幅 */
export async function runAdminMediaBatchDelete(opts: {
  ids: string[];
  force: boolean;
  cascadeOutputs?: boolean;
  entityLabel: string;
  reload: () => Promise<void>;
  onFeedback: (fb: FeedbackState | null) => void;
  onClearSelection: () => void;
  onKeepBlocked: (blockedIds: string[]) => void;
}): Promise<void> {
  const { ids, force, cascadeOutputs = false, entityLabel, reload, onFeedback, onClearSelection, onKeepBlocked } = opts;
  try {
    const res = await batchDeleteAdminMediaAssets(ids, force, cascadeOutputs);
    const deletedCount = Number(res?.deleted_count ?? 0);
    const blocked = Array.isArray(res?.blocked) ? res.blocked : [];
    const freedBytes = Number(res?.freed_bytes ?? 0);
    await reload();
    if (blocked.length > 0) {
      const names = blocked
        .slice(0, 3)
        .map((b) => b.filename || b.id)
        .join('、');
      onFeedback({
        type: 'warn',
        text: `已清理 ${deletedCount} 项${entityLabel}（释放 ${formatBytes(freedBytes)}），另有 ${blocked.length} 项因存在引用已跳过（${names}${blocked.length > 3 ? ' 等' : ''}）；已保留选中状态方便确认后强制清理。`,
      });
      onKeepBlocked(blocked.map((b) => b.id));
    } else if (cascadeOutputs) {
      const c = res?.cascade;
      const parts: string[] = [];
      if (c && c.tasks_deleted + c.tasks_updated > 0) {
        parts.push(`生成任务 ${c.tasks_deleted + c.tasks_updated} 项`);
      }
      if (c && c.ecommerce_deleted + c.ecommerce_updated > 0) {
        parts.push(`电商套图 ${c.ecommerce_deleted + c.ecommerce_updated} 项`);
      }
      if (c && c.publish_tasks_deleted > 0) {
        parts.push(`运营成片 ${c.publish_tasks_deleted} 项`);
      }
      const detail = parts.length > 0 ? `（含前台 ${parts.join('、')}）` : '';
      onFeedback({
        type: 'ok',
        text: `已删除 ${deletedCount} 项${entityLabel}并连带清理所属用户前台对应生成物${detail}，释放存储 ${formatBytes(freedBytes)}。`,
      });
      onClearSelection();
    } else {
      onFeedback({
        type: 'ok',
        text: `${force ? '已强制清理' : '已安全删除'} ${deletedCount} 项${entityLabel}，释放存储 ${formatBytes(freedBytes)}。`,
      });
      onClearSelection();
    }
  } catch (err) {
    onFeedback({ type: 'err', text: extractErrorMessage(err, `批量删除${entityLabel}失败`) });
  }
}

/** 批量打包下载媒体 ZIP 并统一异常处理 */
export async function runAdminMediaBatchZip(
  ids: string[],
  zipName: string,
  onFeedback: (fb: FeedbackState | null) => void,
): Promise<void> {
  try {
    await downloadAdminMediaBatchZip(ids, zipName);
  } catch (err) {
    onFeedback({ type: 'err', text: extractErrorMessage(err, '批量打包 ZIP 下载失败') });
  }
}

/** 计算选中媒体列表总字节数 */
export function sumSelectedMediaBytes(items: AdminMediaAssetItem[], selectedIds: Set<string>): number {
  return items.reduce((acc, it) => (selectedIds.has(it.id) ? acc + (it.file_size || 0) : acc), 0);
}
