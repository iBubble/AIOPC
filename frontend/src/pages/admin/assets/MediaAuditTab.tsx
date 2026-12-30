import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { Archive, Eye, FileArchive, FileText, FileVideo, Image as ImageIcon, Music, Search, ShieldAlert, Trash2 } from 'lucide-react';
import { BatchConfirmModal } from '@/components/common/BatchConfirmModal';
import { BatchFloatingBar, type BatchFloatingAction } from '@/components/common/BatchFloatingBar';
import { BatchSelectCheckbox, BatchSelectionToolbar } from '@/components/common/BatchSelectionToolbar';
import { InlineDeleteConfirm } from '@/components/common/InlineDeleteConfirm';
import { useBatchSelection } from '@/hooks/useBatchSelection';
import type { AdminMediaAssetItem } from '@/types/adminResources';
import { deleteAdminMediaAsset, listAdminMediaAssets } from '../api/assetsMediaApi';
import type { FeedbackState } from '../shared/AdminFeedbackBanner';
import { AdminPagination } from '../shared/AdminPagination';
import { extractErrorMessage, formatBytes, formatDateTime, normalizeMediaSrc } from '../shared/formatUtils';
import { MATERIAL_SOURCE_OPTIONS, MEDIA_TYPE_OPTIONS } from './constants';
import { runAdminMediaBatchDelete, runAdminMediaBatchZip, sumSelectedMediaBytes } from './mediaBatchHelper';
import { MediaPreviewModal } from './MediaPreviewModal';

interface MediaAuditTabProps {
  canManage: boolean;
  onFeedback: (fb: FeedbackState | null) => void;
}

/** Tab 1：跨用户/工作空间用户上传与参考素材库治理（AI 生成成品已拆分至「成品库」） */
export const MediaAuditTab: React.FC<MediaAuditTabProps> = ({ canManage, onFeedback }) => {
  const [assetType, setAssetType] = useState('all');
  const [sourceTag, setSourceTag] = useState('all');
  const [workspaceId, setWorkspaceId] = useState('');
  const [keyword, setKeyword] = useState('');
  const [debouncedWs, setDebouncedWs] = useState('');
  const [debouncedKeyword, setDebouncedKeyword] = useState('');
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(18);
  const [items, setItems] = useState<AdminMediaAssetItem[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);
  const [previewAsset, setPreviewAsset] = useState<AdminMediaAssetItem | null>(null);
  const [failedThumbIds, setFailedThumbIds] = useState<Record<string, boolean>>({});
  const [confirmMode, setConfirmMode] = useState<'safe' | 'force' | null>(null);
  const [batchBusy, setBatchBusy] = useState(false);
  const [zipBusy, setZipBusy] = useState(false);

  useEffect(() => {
    const timer = window.setTimeout(() => {
      setDebouncedWs(workspaceId);
      setDebouncedKeyword(keyword);
    }, 250);
    return () => window.clearTimeout(timer);
  }, [workspaceId, keyword]);

  const loadData = useCallback(async () => {
    setLoading(true);
    try {
      const res = await listAdminMediaAssets({
        library_scope: 'material',
        asset_type: assetType,
        source_tag: sourceTag,
        workspace_id: debouncedWs,
        q: debouncedKeyword,
        page,
        page_size: pageSize,
      });
      setItems(res.items);
      setTotal(res.total);
      setFailedThumbIds({});
    } catch (err) {
      onFeedback({ type: 'err', text: extractErrorMessage(err, '加载用户素材库失败') });
    } finally {
      setLoading(false);
    }
  }, [assetType, sourceTag, debouncedWs, debouncedKeyword, page, pageSize, onFeedback]);

  useEffect(() => {
    void loadData();
  }, [loadData]);

  const orderedIds = useMemo(() => items.map((x) => x.id), [items]);
  const selection = useBatchSelection(orderedIds, `${assetType}:${sourceTag}:${debouncedWs}:${debouncedKeyword}:${page}:${pageSize}`);
  const selectedItems = useMemo(() => items.filter((x) => selection.selectedIds.has(x.id)), [items, selection.selectedIds]);
  const selectedBytes = useMemo(() => sumSelectedMediaBytes(items, selection.selectedIds), [items, selection.selectedIds]);

  const handleBatchZip = async () => {
    if (selection.selectedCount === 0 || zipBusy) return;
    setZipBusy(true);
    await runAdminMediaBatchZip(selection.selectedList, `opc-materials-${selection.selectedCount}.zip`, onFeedback);
    setZipBusy(false);
  };

  const handleBatchDelete = async () => {
    if (!confirmMode || selection.selectedCount === 0 || batchBusy) return;
    setBatchBusy(true);
    const force = confirmMode === 'force';
    setConfirmMode(null);
    await runAdminMediaBatchDelete({
      ids: selection.selectedList,
      force,
      entityLabel: '素材',
      reload: loadData,
      onFeedback,
      onClearSelection: selection.clearSelection,
      onKeepBlocked: selection.replaceSelection,
    });
    setBatchBusy(false);
  };

  const floatingActions: BatchFloatingAction[] = [
    {
      id: 'zip',
      label: zipBusy ? '正在打包 ZIP...' : '批量打包 ZIP',
      icon: <Archive className="h-3.5 w-3.5" />,
      tone: 'primary',
      loading: zipBusy,
      onClick: () => void handleBatchZip(),
    },
  ];
  if (canManage) {
    floatingActions.push(
      { id: 'safe-del', label: '批量引用保护删', icon: <Trash2 className="h-3.5 w-3.5" />, tone: 'warning', onClick: () => setConfirmMode('safe') },
      { id: 'force-del', label: '批量强制清理', icon: <ShieldAlert className="h-3.5 w-3.5" />, tone: 'danger', onClick: () => setConfirmMode('force') },
    );
  }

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
      <div className="studio-card space-y-3 rounded-2xl p-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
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
              {MATERIAL_SOURCE_OPTIONS.map((opt) => <option key={opt.value} value={opt.value}>{opt.label}</option>)}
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

        <BatchSelectionToolbar
          totalCount={items.length}
          selectedCount={selection.selectedCount}
          allSelected={selection.allCurrentSelected}
          someSelected={selection.someCurrentSelected}
          onToggleAll={selection.toggleAllCurrent}
          onInvert={selection.invertCurrent}
          onClear={selection.clearSelection}
        />
      </div>

      <AdminPagination
        position="top"
        page={page}
        pageSize={pageSize}
        total={total}
        loading={loading}
        pageSizeOptions={[12, 18, 24, 36, 50, 100]}
        onChange={setPage}
        onPageSizeChange={(next) => { setPageSize(next); setPage(1); }}
      />

      {loading && items.length === 0 ? (
        <div className="studio-card rounded-2xl p-8 text-center text-xs text-[var(--text-muted)]">正在加载用户素材库...</div>
      ) : items.length === 0 ? (
        <div className="studio-card rounded-2xl p-10 text-center text-xs text-[var(--text-muted)]">暂无匹配的用户上传或参考素材。</div>
      ) : (
        <div className={`grid grid-cols-1 gap-3.5 transition-opacity sm:grid-cols-2 lg:grid-cols-3 ${loading ? 'pointer-events-none opacity-60' : ''}`}>
          {items.map((item) => {
            const checked = selection.isSelected(item.id);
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
              <article
                key={item.id}
                className={`studio-card flex flex-col justify-between overflow-hidden rounded-2xl transition-colors ${
                  checked ? 'border-[var(--accent)] ring-1 ring-[var(--accent-border)]' : 'hover:border-[var(--border-strong)]'
                }`}
              >
                <div
                  role="button"
                  tabIndex={0}
                  onClick={() => setPreviewAsset(item)}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter' || e.key === ' ') {
                      e.preventDefault();
                      setPreviewAsset(item);
                    }
                  }}
                  className="group relative flex h-40 w-full cursor-pointer items-center justify-center overflow-hidden bg-[var(--bg-input)] text-left"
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
                  <BatchSelectCheckbox
                    checked={checked}
                    label={`选择素材 ${item.filename}`}
                    onToggle={(shiftKey) => selection.toggleItem(item.id, shiftKey)}
                    className="absolute top-2 left-2 z-10"
                  />
                  <span className="absolute top-2 left-10 rounded-md bg-[var(--bg-surface)] px-2 py-0.5 font-mono text-[10px] font-semibold text-[var(--text-primary)]">
                    {item.asset_type}
                  </span>
                  <span className="absolute right-2 bottom-2 inline-flex items-center gap-1 rounded-lg bg-[var(--bg-overlay)] px-2 py-1 text-[10px] font-medium text-[var(--accent-fg)]">
                    <Eye className="h-3 w-3" />预览
                  </span>
                  {(item.ref_count ?? 0) > 0 && (
                    <span className="absolute top-2 right-2 rounded-full bg-[var(--status-warn-soft)] px-2 py-0.5 font-mono text-[10px] font-semibold text-[var(--status-warn)]">
                      {item.ref_count} 引用
                    </span>
                  )}
                </div>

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

      <AdminPagination
        page={page}
        pageSize={pageSize}
        total={total}
        loading={loading}
        pageSizeOptions={[12, 18, 24, 36, 50, 100]}
        onChange={setPage}
        onPageSizeChange={(next) => { setPageSize(next); setPage(1); }}
      />
      <BatchFloatingBar
        selectedCount={selection.selectedCount}
        summaryText={selectedBytes > 0 ? `合计 ${formatBytes(selectedBytes)}` : undefined}
        actions={floatingActions}
        onClear={selection.clearSelection}
        busy={batchBusy || zipBusy}
      />
      <BatchConfirmModal
        open={confirmMode !== null}
        tone={confirmMode === 'force' ? 'danger' : 'warning'}
        title={confirmMode === 'force' ? `确认强制清理 ${selection.selectedCount} 项素材？` : `确认批量删除 ${selection.selectedCount} 项素材？`}
        description={
          confirmMode === 'force'
            ? '强制清理将跳过引用保护并删除磁盘物理文件，操作不可撤销。'
            : '引用保护删会自动跳过正被任务或业务项目引用的素材，仅清理无引用项。'
        }
        itemLabels={selectedItems.map((it) => `${it.filename} · ${it.username || it.user_id || '--'}`)}
        confirmLabel={confirmMode === 'force' ? '确认强制清理' : '确认保护删除'}
        loading={batchBusy}
        onConfirm={() => void handleBatchDelete()}
        onClose={() => setConfirmMode(null)}
      />
      <MediaPreviewModal asset={previewAsset} onClose={() => setPreviewAsset(null)} />
    </div>
  );
};
