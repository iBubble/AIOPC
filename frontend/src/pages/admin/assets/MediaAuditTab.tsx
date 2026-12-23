import React, { useCallback, useEffect, useState } from 'react';
import { Eye, FileArchive, FileText, FileVideo, Image as ImageIcon, Music, Search, ShieldAlert, Trash2 } from 'lucide-react';
import { InlineDeleteConfirm } from '@/components/common/InlineDeleteConfirm';
import type { AdminMediaAssetItem } from '@/types/adminResources';
import { deleteAdminMediaAsset, listAdminMediaAssets } from '../api/assetsMediaApi';
import type { FeedbackState } from '../shared/AdminFeedbackBanner';
import { AdminPagination } from '../shared/AdminPagination';
import { extractErrorMessage, formatBytes, formatDateTime, normalizeMediaSrc } from '../shared/formatUtils';
import { MEDIA_SOURCE_OPTIONS, MEDIA_TYPE_OPTIONS } from './constants';
import { MediaPreviewModal } from './MediaPreviewModal';

interface MediaAuditTabProps {
  canManage: boolean;
  onFeedback: (fb: FeedbackState | null) => void;
}

/** Tab 1：跨用户/工作空间全站媒体素材审查与清理 */
export const MediaAuditTab: React.FC<MediaAuditTabProps> = ({ canManage, onFeedback }) => {
  const [assetType, setAssetType] = useState('all');
  const [sourceTag, setSourceTag] = useState('all');
  const [workspaceId, setWorkspaceId] = useState('');
  const [keyword, setKeyword] = useState('');
  const [page, setPage] = useState(1);
  const [items, setItems] = useState<AdminMediaAssetItem[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);
  const [previewAsset, setPreviewAsset] = useState<AdminMediaAssetItem | null>(null);
  const [failedThumbIds, setFailedThumbIds] = useState<Record<string, boolean>>({});

  const loadData = useCallback(async () => {
    setLoading(true);
    try {
      const res = await listAdminMediaAssets({
        asset_type: assetType,
        source_tag: sourceTag,
        workspace_id: workspaceId,
        q: keyword,
        page,
        page_size: 18,
      });
      setItems(res.items);
      setTotal(res.total);
      setFailedThumbIds({});
    } catch (err) {
      onFeedback({ type: 'err', text: extractErrorMessage(err, '加载全站媒体素材失败') });
    } finally {
      setLoading(false);
    }
  }, [assetType, sourceTag, workspaceId, keyword, page, onFeedback]);

  useEffect(() => {
    void loadData();
  }, [loadData]);

  const handleDelete = async (item: AdminMediaAssetItem, force: boolean) => {
    try {
      await deleteAdminMediaAsset(item.id, force);
      onFeedback({ type: 'ok', text: force ? `已强制清理素材「${item.filename}」。` : `已安全删除素材「${item.filename}」。` });
      await loadData();
    } catch (err) {
      onFeedback({
        type: force ? 'err' : 'warn',
        text: extractErrorMessage(err, '删除失败：该素材可能存在任务或电商项目引用，请确认后使用「强制清理」。'),
      });
    }
  };

  return (
    <div className="space-y-4">
      <div className="studio-card flex flex-wrap items-center justify-between gap-3 rounded-2xl p-4">
        <div className="flex flex-wrap items-center gap-1.5">
          {MEDIA_TYPE_OPTIONS.map((opt) => (
            <button
              key={opt.value}
              type="button"
              onClick={() => { setAssetType(opt.value); setPage(1); }}
              className={`rounded-lg border px-2.5 py-1.5 text-xs font-medium transition-colors ${
                assetType === opt.value
                  ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                  : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
              }`}
            >
              {opt.label}
            </button>
          ))}
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <select value={sourceTag} onChange={(e) => { setSourceTag(e.target.value); setPage(1); }} className="studio-input rounded-xl px-2.5 py-1.5 text-xs">
            {MEDIA_SOURCE_OPTIONS.map((opt) => <option key={opt.value} value={opt.value}>{opt.label}</option>)}
          </select>
          <input
            value={workspaceId}
            onChange={(e) => { setWorkspaceId(e.target.value); setPage(1); }}
            placeholder="过滤工作空间 ID..."
            className="studio-input w-40 rounded-xl px-3 py-1.5 font-mono text-xs"
          />
          <div className="relative">
            <Search className="pointer-events-none absolute top-2.5 left-2.5 h-3.5 w-3.5 text-[var(--text-muted)]" />
            <input
              value={keyword}
              onChange={(e) => { setKeyword(e.target.value); setPage(1); }}
              placeholder="搜索文件名 / 用户名..."
              className="studio-input w-52 rounded-xl py-1.5 pr-3 pl-8 text-xs"
            />
          </div>
        </div>
      </div>

      {loading ? (
        <div className="studio-card rounded-2xl p-8 text-center text-xs text-[var(--text-muted)]">正在加载全站媒体素材...</div>
      ) : items.length === 0 ? (
        <div className="studio-card rounded-2xl p-10 text-center text-xs text-[var(--text-muted)]">暂无匹配的媒体素材。</div>
      ) : (
        <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2 lg:grid-cols-3">
          {items.map((item) => {
            const thumb = normalizeMediaSrc(item.thumbnail_url || (item.asset_type === 'image' ? item.url : ''));
            const thumbFailed = Boolean(failedThumbIds[item.id]);
            const Icon =
              item.asset_type === 'video'
                ? FileVideo
                : item.asset_type === 'audio'
                  ? Music
                  : item.asset_type === 'archive'
                    ? FileArchive
                    : item.asset_type === 'image'
                      ? ImageIcon
                      : FileText;
            return (
              <article key={item.id} className="studio-card flex flex-col justify-between overflow-hidden rounded-2xl">
                <button
                  type="button"
                  onClick={() => setPreviewAsset(item)}
                  className="group relative flex h-40 w-full items-center justify-center overflow-hidden bg-[var(--bg-input)] text-left"
                >
                  {thumb && !thumbFailed ? (
                    <img
                      src={thumb}
                      alt={item.filename}
                      loading="lazy"
                      onError={() => setFailedThumbIds((prev) => ({ ...prev, [item.id]: true }))}
                      className="h-full w-full object-cover transition-transform duration-300 group-hover:scale-105"
                    />
                  ) : (
                    <div className="flex flex-col items-center gap-1.5 px-3 text-center">
                      <Icon className="h-9 w-9 text-[var(--text-muted)]" />
                      {thumbFailed && <span className="text-[11px] text-[var(--text-muted)]">缩略图加载失败，可点击预览</span>}
                    </div>
                  )}
                  <span className="absolute right-2 bottom-2 inline-flex items-center gap-1 rounded-lg bg-[var(--bg-overlay)] px-2 py-1 text-[10px] font-medium text-[var(--accent-fg)]">
                    <Eye className="h-3 w-3" />预览
                  </span>
                  <span className="absolute top-2 left-2 rounded-md bg-[var(--bg-surface)] px-2 py-0.5 font-mono text-[10px] font-semibold text-[var(--text-primary)]">
                    {item.asset_type}
                  </span>
                  {(item.ref_count ?? 0) > 0 && (
                    <span className="absolute top-2 right-2 rounded-full bg-[var(--status-warn-soft)] px-2 py-0.5 font-mono text-[10px] font-semibold text-[var(--status-warn)]">
                      {item.ref_count} 引用
                    </span>
                  )}
                </button>

                <div className="space-y-2 p-3.5">
                  <div className="truncate text-xs font-semibold text-[var(--text-primary)]" title={item.filename}>{item.filename}</div>
                  <div className="flex flex-wrap items-center justify-between gap-1 text-[11px] text-[var(--text-secondary)]">
                    <span>用户：{item.username || item.user_id || '--'}</span>
                    <span className="font-mono">{formatBytes(item.file_size)}</span>
                  </div>
                  <div className="flex flex-wrap items-center justify-between gap-1 font-mono text-[10px] text-[var(--text-muted)]">
                    <span>{item.width && item.height ? `${item.width}×${item.height}` : item.source_tag || '--'}</span>
                    <span>{formatDateTime(item.created_at)}</span>
                  </div>

                  {canManage && (
                    <div className="flex flex-wrap items-center justify-end gap-1.5 border-t border-[var(--border-subtle)] pt-2.5">
                      <button
                        type="button"
                        onClick={() => void handleDelete(item, false)}
                        className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-[11px] font-medium text-[var(--text-primary)] hover:border-[var(--status-warn)]"
                      >
                        <Trash2 className="h-3 w-3" /><span>引用保护删</span>
                      </button>
                      <InlineDeleteConfirm
                        onConfirm={() => handleDelete(item, true)}
                        label="强制清理"
                        confirmLabel="确认强删"
                        className="inline-flex items-center gap-1 rounded-lg border border-[var(--status-err)] bg-[var(--status-err-soft)] px-2.5 py-1 text-[11px] font-medium text-[var(--status-err)] hover:opacity-90"
                      />
                    </div>
                  )}
                </div>
              </article>
            );
          })}
        </div>
      )}

      {canManage && (
        <div className="flex items-center gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-2 text-[11px] text-[var(--text-muted)]">
          <ShieldAlert className="h-3.5 w-3.5 shrink-0 text-[var(--status-warn)]" />
          <span>「引用保护删」会拦截正被生成任务或电商项目引用的素材（返回 40901）；「强制清理」将软删记录并清理磁盘物理文件。</span>
        </div>
      )}

      <AdminPagination page={page} pageSize={18} total={total} onChange={setPage} />
      <MediaPreviewModal asset={previewAsset} onClose={() => setPreviewAsset(null)} />
    </div>
  );
};
