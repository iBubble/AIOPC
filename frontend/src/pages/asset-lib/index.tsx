import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { useLocation, useSearchParams } from 'react-router-dom';
import { AlertTriangle, CheckCircle2, Film, Image as ImageIcon, Loader2, Mic2, Music, Package, Trash2, UploadCloud, X } from 'lucide-react';
import { BatchConfirmModal } from '@/components/common/BatchConfirmModal';
import { PageHeader } from '@/components/common/PageHeader';
import { PaginationBar } from '@/components/common/PaginationBar';
import { useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { useBatchSelection } from '@/hooks/useBatchSelection';
import { api, ApiError } from '@/lib/api';
import { subscribeWorkspaceEvents } from '@/lib/sse';
import { useEscapeKey } from '@/lib/useEscapeKey';
import { AssetFilterToolbar } from './AssetFilterToolbar';
import { AssetPreviewModal } from './AssetPreviewModal';
import { BatchActionBar } from './BatchActionBar';
import { ChunkUploadDrawer } from './ChunkUploadDrawer';
import { EcommercePackView } from './EcommercePackView';
import { MediaAssetGrid } from './MediaAssetGrid';
import { StatsOverviewCards } from './StatsOverviewCards';
import { VoiceLibraryView } from './VoiceLibraryView';
import { downloadBlobWithAuth, formatBytes, normalizeAssets, normalizeStats, type AssetItem, type AssetLibTab, type AssetStats } from './types';

interface AssetsBatchDeleteRes {
  deleted_ids?: string[];
  deleted_count?: number;
  blocked?: Array<{ id: string; filename?: string; references?: Record<string, number> }>;
  blocked_count?: number;
  freed_bytes?: number;
}

const MAIN_TABS = [
  ['videos', '视频资产', Film],
  ['images', '图片资产', ImageIcon],
  ['audio', '音频资产', Music],
  ['voices', '音色库', Mic2],
  ['ecommerce', '电商套图包', Package],
] as const;

const VALID_ASSET_TABS: AssetLibTab[] = ['videos', 'images', 'audio', 'voices', 'ecommerce'];

/** 13 素材库模块独立页面入口（统计总览 + 10MB 分片上传 + 视频/图片/电商套图 + 批量 ZIP） */
const AssetLibPage: React.FC = () => {
  const location = useLocation();
  const [searchParams, setSearchParams] = useSearchParams();
  const routeState = (location.state as { tab?: AssetLibTab; sourceTag?: string } | null) ?? null;
  const queryTabRaw = searchParams.get('tab') as AssetLibTab | null;
  const queryTab = queryTabRaw && VALID_ASSET_TABS.includes(queryTabRaw) ? queryTabRaw : null;

  const [activeTab, setActiveTab] = useState<AssetLibTab>(routeState?.tab ?? queryTab ?? 'videos');
  const [sourceFilter, setSourceFilter] = useState<string>(routeState?.sourceTag ?? 'all');
  const [keyword, setKeyword] = useState('');
  const [debouncedKeyword, setDebouncedKeyword] = useState('');
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(24);
  const [total, setTotal] = useState(0);
  const [stats, setStats] = useState<AssetStats>(() => normalizeStats({}));
  const [assets, setAssets] = useState<AssetItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [previewAsset, setPreviewAsset] = useState<AssetItem | null>(null);
  const [pendingDelete, setPendingDelete] = useState<AssetItem | null>(null);
  const [deleting, setDeleting] = useState(false);
  const [uploadOpen, setUploadOpen] = useState(false);
  const [packingZip, setPackingZip] = useState(false);
  const [batchDeleteOpen, setBatchDeleteOpen] = useState(false);
  const [batchForceDelete, setBatchForceDelete] = useState(false);
  const [batchDeleting, setBatchDeleting] = useState(false);
  const [notice, setNotice] = useState<{ kind: 'ok' | 'warn' | 'err'; text: string } | null>(null);

  useEscapeKey(Boolean(pendingDelete) && !deleting, () => setPendingDelete(null));

  useEffect(() => {
    const q = searchParams.get('tab') as AssetLibTab | null;
    if (q && VALID_ASSET_TABS.includes(q)) {
      setActiveTab(q);
      setPage(1);
    }
  }, [searchParams]);

  useEffect(() => {
    const timer = window.setTimeout(() => {
      setDebouncedKeyword(keyword.trim());
    }, 250);
    return () => window.clearTimeout(timer);
  }, [keyword]);

  const loadStats = useCallback(async () => {
    setStats(normalizeStats(await api.get<unknown>('/api/v1/assets/stats').catch(() => ({}))));
  }, []);

  const loadAssets = useCallback(async () => {
    if (activeTab === 'ecommerce' || activeTab === 'voices') return;
    setLoading(true);
    try {
      const category = activeTab === 'videos' ? 'video' : activeTab === 'audio' ? 'audio' : 'image';
      const res = await api.get<unknown>('/api/v1/assets', {
        query: {
          category,
          source_tag: sourceFilter === 'all' ? undefined : sourceFilter,
          q: debouncedKeyword || undefined,
          page,
          page_size: pageSize,
        },
      });
      const list = normalizeAssets(res);
      setAssets(list);
      const rawTotal =
        res && typeof res === 'object' && 'total' in (res as Record<string, unknown>)
          ? Number((res as Record<string, unknown>).total ?? list.length)
          : list.length;
      setTotal(Number.isFinite(rawTotal) ? rawTotal : list.length);
    } catch {
      setAssets([]);
      setTotal(0);
    } finally {
      setLoading(false);
    }
  }, [activeTab, sourceFilter, debouncedKeyword, page, pageSize]);

  useEffect(() => { void loadStats(); }, [loadStats]);
  useEffect(() => { void loadAssets(); }, [loadAssets]);

  useAuthRefresh(() => {
    void loadStats();
    void loadAssets();
  });

  useEffect(() => {
    const client = subscribeWorkspaceEvents((eventName) => {
      if (eventName === 'task.completed') {
        void loadStats();
        void loadAssets();
      }
    });
    return () => client.close();
  }, [loadStats, loadAssets]);

  const filteredAssets = useMemo(() => assets, [assets]);

  const orderedIds = useMemo(() => filteredAssets.map((a) => a.id), [filteredAssets]);
  const selection = useBatchSelection(orderedIds, `${activeTab}:${sourceFilter}:${debouncedKeyword}:${page}:${pageSize}`);

  const selectedAssets = useMemo(
    () => filteredAssets.filter((a) => selection.selectedIds.has(a.id)),
    [filteredAssets, selection.selectedIds],
  );
  const selectedTotalBytes = useMemo(
    () => selectedAssets.reduce((sum, a) => sum + (a.file_size || 0), 0),
    [selectedAssets],
  );

  const confirmDelete = async () => {
    const item = pendingDelete;
    if (!item || deleting) return;
    setDeleting(true);
    setNotice(null);
    try {
      await api.delete(`/api/v1/assets/${encodeURIComponent(item.id)}`);
      setAssets((prev) => prev.filter((x) => x.id !== item.id));
      setPendingDelete(null);
      setNotice({ kind: 'ok', text: `已永久删除素材「${item.filename}」。` });
      void loadStats();
    } catch (err) {
      setPendingDelete(null);
      if (err instanceof ApiError && (err.status === 409 || err.code === 40901)) {
        setNotice({ kind: 'warn', text: `素材「${item.filename}」正被项目或任务引用（40901），已受引用保护禁止直接删除。` });
      } else {
        setNotice({ kind: 'err', text: err instanceof Error ? err.message : '删除素材失败' });
      }
    } finally {
      setDeleting(false);
    }
  };

  const handleBatchZip = async () => {
    if (selection.selectedCount === 0) return;
    setPackingZip(true);
    setNotice(null);
    try {
      await downloadBlobWithAuth('/api/v1/assets/batch-zip', `opc-assets-${selection.selectedCount}.zip`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ asset_ids: selection.selectedList }),
      });
    } catch (err) {
      setNotice({ kind: 'err', text: err instanceof Error ? err.message : '批量打包 ZIP 下载失败' });
    } finally {
      setPackingZip(false);
    }
  };

  const handleBatchDeleteConfirm = async () => {
    if (selection.selectedCount === 0 || batchDeleting) return;
    setBatchDeleting(true);
    setNotice(null);
    try {
      const res = await api.post<AssetsBatchDeleteRes>('/api/v1/assets/batch-delete', {
        asset_ids: selection.selectedList,
        force: batchForceDelete,
      });
      const deletedCount = Number(res?.deleted_count ?? 0);
      const blocked = Array.isArray(res?.blocked) ? res.blocked : [];
      const freedBytes = Number(res?.freed_bytes ?? 0);
      const blockedIds = blocked.map((b) => b.id);

      setBatchDeleteOpen(false);
      await loadAssets();
      void loadStats();

      if (blocked.length > 0) {
        const previewNames = blocked
          .slice(0, 3)
          .map((b) => b.filename || b.id)
          .join('、');
        setNotice({
          kind: 'warn',
          text: `已删除 ${deletedCount} 项（释放 ${formatBytes(freedBytes)}），另有 ${blocked.length} 项因被任务或项目引用已跳过（${previewNames}${blocked.length > 3 ? ' 等' : ''}）；已保留被跳过项以便核查或勾选强制删除。`,
        });
        selection.replaceSelection(blockedIds);
      } else {
        setNotice({
          kind: 'ok',
          text: `已批量删除 ${deletedCount} 项素材，共释放存储 ${formatBytes(freedBytes)}。`,
        });
        selection.clearSelection();
      }
    } catch (err) {
      setBatchDeleteOpen(false);
      setNotice({ kind: 'err', text: err instanceof Error ? err.message : '批量删除素材失败' });
    } finally {
      setBatchDeleting(false);
    }
  };

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="13 · UNIFIED MEDIA LIBRARY"
        title="素材库"
        subtitle="集中管理视频（含无水印高清成片）、图片、音频（AI 音乐/语音/干声）与电商套图项目，支持 10MB 分片断点上传、HMAC 签名直链与批量流式 ZIP。"
        actions={
          <button type="button" onClick={() => setUploadOpen(true)} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]">
            <UploadCloud className="h-4 w-4" /> 10MB 分片上传素材
          </button>
        }
      />
      <StatsOverviewCards
        stats={stats}
        onSelectTab={(tab) => {
          setActiveTab(tab);
          setSearchParams({ tab }, { replace: true });
          setSourceFilter('all');
          setPage(1);
          setNotice(null);
        }}
      />
      <div className="flex flex-wrap items-center gap-2 border-b border-[var(--border-subtle)] pb-3">
        {MAIN_TABS.map(([id, label, Icon]) => (
          <button
            key={id}
            type="button"
            onClick={() => {
              setActiveTab(id);
              setSearchParams({ tab: id }, { replace: true });
              setSourceFilter('all');
              setPage(1);
              setNotice(null);
            }}
            className={`inline-flex items-center gap-1.5 rounded-lg border px-3.5 py-1.5 text-xs font-medium transition-colors ${activeTab === id ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-transparent bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'}`}
          >
            <Icon className="h-3.5 w-3.5" /> {label}
          </button>
        ))}
      </div>
      {notice && (
        <div
          className="flex items-center justify-between gap-2 rounded-xl px-4 py-2.5 text-xs font-medium"
          style={{
            backgroundColor:
              notice.kind === 'ok'
                ? 'var(--status-ok-soft)'
                : notice.kind === 'warn'
                  ? 'var(--status-warn-soft)'
                  : 'var(--status-err-soft)',
            color:
              notice.kind === 'ok'
                ? 'var(--status-ok)'
                : notice.kind === 'warn'
                  ? 'var(--status-warn)'
                  : 'var(--status-err)',
          }}
        >
          <span className="flex items-center gap-2">
            {notice.kind === 'ok' ? <CheckCircle2 className="h-4 w-4 shrink-0" /> : <AlertTriangle className="h-4 w-4 shrink-0" />}
            <span>{notice.text}</span>
          </span>
          <button type="button" onClick={() => setNotice(null)} aria-label="关闭提示" className="rounded p-0.5 opacity-80 hover:opacity-100">
            <X className="h-3.5 w-3.5" />
          </button>
        </div>
      )}
      {activeTab === 'voices' ? (
        <VoiceLibraryView onMutated={() => void loadStats()} />
      ) : activeTab === 'ecommerce' ? (
        <EcommercePackView onMutated={() => void loadStats()} />
      ) : (
        <div className="space-y-4">
          <AssetFilterToolbar
            tab={activeTab}
            sourceFilter={sourceFilter}
            onSourceChange={(s) => { setSourceFilter(s); setPage(1); }}
            keyword={keyword}
            onKeywordChange={(kw) => { setKeyword(kw); setPage(1); }}
            totalCount={filteredAssets.length}
            selectedCount={selection.selectedCount}
            allSelected={selection.allCurrentSelected}
            someSelected={selection.someCurrentSelected}
            onToggleAll={selection.toggleAllCurrent}
            onInvert={selection.invertCurrent}
            onClearSelection={selection.clearSelection}
          />
          <PaginationBar
            variant="card"
            position="top"
            page={page}
            pageSize={pageSize}
            total={total}
            loading={loading}
            pageSizeOptions={[12, 24, 36, 50, 100]}
            onPageChange={setPage}
            onPageSizeChange={(next) => { setPageSize(next); setPage(1); }}
          />
          {loading && filteredAssets.length === 0 ? (
            <div className="flex items-center justify-center py-16 text-xs text-[var(--text-muted)]"><Loader2 className="mr-2 h-4 w-4 animate-spin" /> 加载素材列表...</div>
          ) : (
            <div className={loading ? 'pointer-events-none opacity-60 transition-opacity' : 'transition-opacity'}>
              <MediaAssetGrid
                mode={activeTab === 'videos' ? 'video' : activeTab === 'audio' ? 'audio' : 'image'}
                items={filteredAssets}
                selectedIds={selection.selectedIds}
                onToggleSelect={selection.toggleItem}
                onPreview={setPreviewAsset}
                onDownload={(it) => void downloadBlobWithAuth(`/api/v1/assets/${encodeURIComponent(it.id)}/download`, it.filename)}
                onDelete={(it) => setPendingDelete(it)}
              />
            </div>
          )}
          <PaginationBar
            variant="card"
            page={page}
            pageSize={pageSize}
            total={total}
            loading={loading}
            pageSizeOptions={[12, 24, 36, 50, 100]}
            onPageChange={setPage}
            onPageSizeChange={(next) => { setPageSize(next); setPage(1); }}
          />
        </div>
      )}
      {activeTab !== 'ecommerce' && activeTab !== 'voices' && (
        <BatchActionBar
          selectedCount={selection.selectedCount}
          selectedTotalBytes={selectedTotalBytes}
          packing={packingZip}
          deleting={batchDeleting}
          onBatchZip={() => void handleBatchZip()}
          onBatchDelete={() => {
            setBatchForceDelete(false);
            setBatchDeleteOpen(true);
          }}
          onClear={selection.clearSelection}
        />
      )}
      <BatchConfirmModal
        open={batchDeleteOpen}
        tone="danger"
        title={`确认批量删除 ${selection.selectedCount} 项素材？`}
        description="默认启用引用保护：正被任务或电商项目引用的素材将被自动跳过；删除后物理文件不可恢复。"
        itemLabels={selectedAssets.map((a) => `${a.filename} (${formatBytes(a.file_size)})`)}
        confirmLabel={batchForceDelete ? '确认强制删除' : '确认批量删除'}
        loading={batchDeleting}
        checkbox={{
          label: '强制删除已被任务或电商项目引用的素材（跳过 40901 保护）',
          hint: '勾选后将一并清理仍被历史任务或项目引用的媒体文件，请谨慎确认。',
          checked: batchForceDelete,
          onChange: setBatchForceDelete,
        }}
        onConfirm={() => void handleBatchDeleteConfirm()}
        onClose={() => setBatchDeleteOpen(false)}
      />
      <AssetPreviewModal asset={previewAsset} items={filteredAssets} onSelectAsset={setPreviewAsset} onClose={() => setPreviewAsset(null)} />
      <ChunkUploadDrawer open={uploadOpen} onClose={() => setUploadOpen(false)} onUploaded={() => { void loadStats(); void loadAssets(); }} />
      {pendingDelete && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] p-4 backdrop-blur-xs"
          onClick={() => !deleting && setPendingDelete(null)}
        >
          <div
            onClick={(e) => e.stopPropagation()}
            className="studio-card w-full max-w-md rounded-2xl p-5 space-y-4"
            style={{ boxShadow: 'var(--shadow-popover)' }}
          >
            <div className="flex items-start justify-between gap-3">
              <div className="flex items-center gap-2.5">
                <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-[var(--status-err-soft)] text-[var(--status-err)]">
                  <Trash2 className="h-4 w-4" />
                </span>
                <div>
                  <h3 className="text-sm font-semibold text-[var(--text-primary)]">确认永久删除该素材？</h3>
                  <p className="text-[11px] text-[var(--text-muted)]">物理删除后无法找回；若仍被任务引用将被 40901 拦截保护</p>
                </div>
              </div>
              <button type="button" disabled={deleting} onClick={() => setPendingDelete(null)} className="rounded-lg p-1 text-[var(--text-muted)] hover:bg-[var(--bg-hover)]">
                <X className="h-4 w-4" />
              </button>
            </div>
            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-2.5 text-xs space-y-1">
              <div className="truncate font-medium text-[var(--text-primary)]">{pendingDelete.filename}</div>
              <div className="font-mono text-[11px] text-[var(--text-muted)]">{pendingDelete.id} · 来源 {pendingDelete.source_tag}</div>
            </div>
            <div className="flex justify-end gap-2">
              <button type="button" disabled={deleting} onClick={() => setPendingDelete(null)} className="rounded-lg border border-[var(--border-subtle)] px-3.5 py-1.5 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)]">
                取消
              </button>
              <button
                type="button"
                disabled={deleting}
                onClick={() => void confirmDelete()}
                className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--status-err)] px-4 py-1.5 text-xs font-semibold text-[var(--accent-fg)] disabled:opacity-50"
              >
                {deleting ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Trash2 className="h-3.5 w-3.5" />}
                确认永久删除
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
};

export default AssetLibPage;
