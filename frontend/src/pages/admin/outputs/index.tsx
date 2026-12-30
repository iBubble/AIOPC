import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import { Archive, ArrowRight, Database, Lock, Search, ShieldCheck, Sparkles, Trash2 } from 'lucide-react';
import { BatchConfirmModal } from '@/components/common/BatchConfirmModal';
import { BatchFloatingBar, type BatchFloatingAction } from '@/components/common/BatchFloatingBar';
import { BatchSelectionToolbar } from '@/components/common/BatchSelectionToolbar';
import { PageHeader } from '@/components/common/PageHeader';
import { useAuth } from '@/contexts/AuthContext';
import { useBatchSelection } from '@/hooks/useBatchSelection';
import type { AdminMediaAssetItem } from '@/types/adminResources';
import { hasAdminPermission } from '../adminNav';
import { deleteAdminMediaAsset, listAdminMediaAssets } from '../api/assetsMediaApi';
import { MEDIA_TYPE_OPTIONS, OUTPUT_MODULE_OPTIONS } from '../assets/constants';
import { runAdminMediaBatchDelete, runAdminMediaBatchZip, sumSelectedMediaBytes } from '../assets/mediaBatchHelper';
import { MediaPreviewModal } from '../assets/MediaPreviewModal';
import { AdminFeedbackBanner, type FeedbackState } from '../shared/AdminFeedbackBanner';
import { AdminPagination } from '../shared/AdminPagination';
import { extractErrorMessage, formatBytes } from '../shared/formatUtils';
import { OutputAssetCard } from './OutputAssetCard';

/** 后台管理 · 全站 AI 成品库（显示用户、生成时间、来源功能模块与提示词，支持批量选择与治理） */
export const AdminOutputsPage: React.FC = () => {
  const { user } = useAuth();
  const canManage = hasAdminPermission(user, 'admin:assets:manage');

  const [assetType, setAssetType] = useState('all');
  const [moduleFilter, setModuleFilter] = useState('all');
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
  const [feedback, setFeedback] = useState<FeedbackState | null>(null);
  const [confirmDeleteOpen, setConfirmDeleteOpen] = useState(false);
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
        library_scope: 'output',
        asset_type: assetType,
        module: moduleFilter,
        workspace_id: debouncedWs,
        q: debouncedKeyword,
        page,
        page_size: pageSize,
      });
      setItems(res.items);
      setTotal(res.total);
      setFailedThumbIds({});
    } catch (err) {
      setFeedback({ type: 'err', text: extractErrorMessage(err, '加载全站成品库失败') });
    } finally {
      setLoading(false);
    }
  }, [assetType, moduleFilter, debouncedWs, debouncedKeyword, page, pageSize]);

  useEffect(() => {
    void loadData();
  }, [loadData]);

  const orderedIds = useMemo(() => items.map((x) => x.id), [items]);
  const selection = useBatchSelection(orderedIds, `${assetType}:${moduleFilter}:${debouncedWs}:${debouncedKeyword}:${page}:${pageSize}`);
  const selectedItems = useMemo(
    () => items.filter((x) => selection.selectedIds.has(x.id)),
    [items, selection.selectedIds],
  );
  const selectedBytes = useMemo(
    () => sumSelectedMediaBytes(items, selection.selectedIds),
    [items, selection.selectedIds],
  );

  const handleDeleteSingle = async (item: AdminMediaAssetItem) => {
    try {
      await deleteAdminMediaAsset(item.id, true, true);
      setFeedback({ type: 'ok', text: `已删除成品「${item.filename}」，并同步清理所属用户前台对应生成物。` });
      await loadData();
    } catch (err) {
      setFeedback({
        type: 'err',
        text: extractErrorMessage(err, '删除成品及其关联生成物失败，请重试。'),
      });
    }
  };

  const handleBatchZip = async () => {
    if (selection.selectedCount === 0 || zipBusy) return;
    setZipBusy(true);
    await runAdminMediaBatchZip(selection.selectedList, `opc-outputs-${selection.selectedCount}.zip`, setFeedback);
    setZipBusy(false);
  };

  const handleBatchDelete = async () => {
    if (!confirmDeleteOpen || selection.selectedCount === 0 || batchBusy) return;
    setBatchBusy(true);
    setConfirmDeleteOpen(false);
    await runAdminMediaBatchDelete({
      ids: selection.selectedList,
      force: true,
      cascadeOutputs: true,
      entityLabel: '成品',
      reload: loadData,
      onFeedback: setFeedback,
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
    floatingActions.push({
      id: 'cascade-del',
      label: '批量删除',
      icon: <Trash2 className="h-3.5 w-3.5" />,
      tone: 'danger',
      onClick: () => setConfirmDeleteOpen(true),
    });
  }

  return (
    <div className="space-y-5">
      <PageHeader
        eyebrow="ADMIN · GENERATED OUTPUTS"
        title="全站 AI 成品库"
        subtitle="汇总跨工作空间各创作功能生成的图片、视频与音频成品，展示用户名、生成时间、来源功能模块与提示词，支持批量下载与清理。"
        badge={
          <span className="inline-flex items-center gap-1 rounded-full bg-[var(--accent-soft)] px-2.5 py-0.5 font-mono text-[11px] font-medium text-[var(--accent)]">
            <Sparkles className="h-3 w-3" />共 {total} 项成品
          </span>
        }
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <Link
              to="/admin/assets"
              className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--accent)] hover:text-[var(--accent)]"
            >
              <Database className="h-3.5 w-3.5" />
              <span>各类素材库</span>
              <ArrowRight className="h-3 w-3" />
            </Link>
            <span
              className={`inline-flex items-center gap-1 rounded-full px-3 py-1 text-xs font-medium ${
                canManage ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]'
              }`}
            >
              {canManage ? <ShieldCheck className="h-3.5 w-3.5" /> : <Lock className="h-3.5 w-3.5" />}
              <span>{canManage ? '可编辑治理' : '仅查看模式（只读）'}</span>
            </span>
          </div>
        }
      />

      <AdminFeedbackBanner feedback={feedback} onDismiss={() => setFeedback(null)} />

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
            <select
              value={moduleFilter}
              onChange={(e) => { setModuleFilter(e.target.value); setPage(1); }}
              className="studio-input rounded-xl px-2.5 py-1.5 text-xs"
            >
              {OUTPUT_MODULE_OPTIONS.map((opt) => (
                <option key={opt.value} value={opt.value}>{opt.label}</option>
              ))}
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
                placeholder="搜索文件名 / 用户名 / 提示词..."
                className="studio-input w-60 rounded-xl py-1.5 pr-3 pl-8 text-xs"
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
        <div className="studio-card rounded-2xl p-8 text-center text-xs text-[var(--text-muted)]">正在加载全站生成成品...</div>
      ) : items.length === 0 ? (
        <div className="studio-card rounded-2xl p-10 text-center text-xs text-[var(--text-muted)]">暂无匹配的 AI 生成成品。</div>
      ) : (
        <div className={`grid grid-cols-1 gap-3.5 transition-opacity sm:grid-cols-2 lg:grid-cols-3 ${loading ? 'pointer-events-none opacity-60' : ''}`}>
          {items.map((item) => (
            <OutputAssetCard
              key={item.id}
              item={item}
              checked={selection.isSelected(item.id)}
              canManage={canManage}
              thumbFailed={Boolean(failedThumbIds[item.id])}
              onThumbError={(id) => setFailedThumbIds((prev) => ({ ...prev, [id]: true }))}
              onToggleSelect={selection.toggleItem}
              onPreview={setPreviewAsset}
              onDelete={handleDeleteSingle}
            />
          ))}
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
        open={confirmDeleteOpen}
        tone="danger"
        title={`确认删除所选 ${selection.selectedCount} 项生成成品？`}
        description="确认删除后将永久删除磁盘文件，并连带清理所属用户前台（作品轨道、生成任务、电商套图及素材库）中对应的生成物记录，操作不可撤销。"
        itemLabels={selectedItems.map((it) => `${it.filename} · ${it.username || it.user_id || '--'}`)}
        confirmLabel="确认删除"
        loading={batchBusy}
        onConfirm={() => void handleBatchDelete()}
        onClose={() => setConfirmDeleteOpen(false)}
      />

      <MediaPreviewModal asset={previewAsset} onClose={() => setPreviewAsset(null)} />
    </div>
  );
};

export default AdminOutputsPage;
