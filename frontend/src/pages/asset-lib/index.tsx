import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { useLocation, useSearchParams } from 'react-router-dom';
import { AlertTriangle, Film, Image as ImageIcon, Loader2, Music, Package, Trash2, UploadCloud, X } from 'lucide-react';
import { PageHeader } from '@/components/common/PageHeader';
import { useAuthRefresh } from '@/hooks/useActiveTaskPolling';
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
import { downloadBlobWithAuth, normalizeAssets, normalizeStats, type AssetItem, type AssetLibTab, type AssetStats } from './types';

const MAIN_TABS = [
  ['videos', '视频资产', Film],
  ['images', '图片资产', ImageIcon],
  ['audio', '音频资产', Music],
  ['ecommerce', '电商套图包', Package],
] as const;

const VALID_ASSET_TABS: AssetLibTab[] = ['videos', 'images', 'audio', 'ecommerce'];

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
  const [stats, setStats] = useState<AssetStats>(() => normalizeStats({}));
  const [assets, setAssets] = useState<AssetItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [selectedIds, setSelectedIds] = useState<Set<string>>(new Set());
  const [previewAsset, setPreviewAsset] = useState<AssetItem | null>(null);
  const [pendingDelete, setPendingDelete] = useState<AssetItem | null>(null);
  const [deleting, setDeleting] = useState(false);
  const [uploadOpen, setUploadOpen] = useState(false);
  const [packingZip, setPackingZip] = useState(false);
  const [notice, setNotice] = useState<{ kind: 'warn' | 'err'; text: string } | null>(null);

  useEscapeKey(Boolean(pendingDelete) && !deleting, () => setPendingDelete(null));

  useEffect(() => {
    const q = searchParams.get('tab') as AssetLibTab | null;
    if (q && VALID_ASSET_TABS.includes(q)) {
      setActiveTab(q);
    }
  }, [searchParams]);

  const loadStats = useCallback(async () => {
    setStats(normalizeStats(await api.get<unknown>('/api/v1/assets/stats').catch(() => ({}))));
  }, []);

  const loadAssets = useCallback(async () => {
    if (activeTab === 'ecommerce') return;
    setLoading(true);
    try {
      const category = activeTab === 'videos' ? 'video' : activeTab === 'audio' ? 'audio' : 'image';
      const res = await api.get<unknown>('/api/v1/assets', {
        query: { category, source_tag: sourceFilter === 'all' ? undefined : sourceFilter, page_size: 80 },
      });
      setAssets(normalizeAssets(res));
    } catch {
      setAssets([]);
    } finally {
      setLoading(false);
    }
  }, [activeTab, sourceFilter]);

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

  const filteredAssets = useMemo(() => {
    const kw = keyword.trim().toLowerCase();
    return assets.filter((a) => (sourceFilter === 'all' || a.source_tag === sourceFilter) && (!kw || `${a.filename} ${a.id} ${a.source_tag}`.toLowerCase().includes(kw)));
  }, [assets, sourceFilter, keyword]);

  const toggleSelect = (id: string) => {
    setSelectedIds((prev) => { const next = new Set(prev); if (next.has(id)) next.delete(id); else next.add(id); return next; });
  };

  const confirmDelete = async () => {
    const item = pendingDelete;
    if (!item || deleting) return;
    setDeleting(true);
    setNotice(null);
    try {
      await api.delete(`/api/v1/assets/${encodeURIComponent(item.id)}`);
      setAssets((prev) => prev.filter((x) => x.id !== item.id));
      setSelectedIds((prev) => { const next = new Set(prev); next.delete(item.id); return next; });
      setPendingDelete(null);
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
    if (selectedIds.size === 0) return;
    setPackingZip(true);
    setNotice(null);
    try {
      await downloadBlobWithAuth('/api/v1/assets/batch-zip', `opc-assets-${selectedIds.size}.zip`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ asset_ids: Array.from(selectedIds) }) });
    } catch (err) {
      setNotice({ kind: 'err', text: err instanceof Error ? err.message : '批量打包 ZIP 下载失败' });
    } finally {
      setPackingZip(false);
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
      <StatsOverviewCards stats={stats} />
      <div className="flex flex-wrap items-center gap-2 border-b border-[var(--border-subtle)] pb-3">
        {MAIN_TABS.map(([id, label, Icon]) => (
          <button
            key={id}
            type="button"
            onClick={() => {
              setActiveTab(id);
              setSearchParams({ tab: id }, { replace: true });
              setSourceFilter('all');
              setNotice(null);
            }}
            className={`inline-flex items-center gap-1.5 rounded-lg border px-3.5 py-1.5 text-xs font-medium transition-colors ${activeTab === id ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-transparent bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'}`}
          >
            <Icon className="h-3.5 w-3.5" /> {label}
          </button>
        ))}
      </div>
      {notice && (
        <div className="flex items-center gap-2 rounded-xl px-4 py-2.5 text-xs font-medium" style={{ backgroundColor: notice.kind === 'warn' ? 'var(--status-warn-soft)' : 'var(--status-err-soft)', color: notice.kind === 'warn' ? 'var(--status-warn)' : 'var(--status-err)' }}>
          <AlertTriangle className="h-4 w-4 shrink-0" /> <span>{notice.text}</span>
        </div>
      )}
      {activeTab === 'ecommerce' ? (
        <EcommercePackView />
      ) : (
        <div className="space-y-4">
          <AssetFilterToolbar tab={activeTab} sourceFilter={sourceFilter} onSourceChange={setSourceFilter} keyword={keyword} onKeywordChange={setKeyword} onSelectAll={() => setSelectedIds(new Set(filteredAssets.map((x) => x.id)))} />
          {loading ? (
            <div className="flex items-center justify-center py-16 text-xs text-[var(--text-muted)]"><Loader2 className="mr-2 h-4 w-4 animate-spin" /> 加载素材列表...</div>
          ) : (
            <MediaAssetGrid mode={activeTab === 'videos' ? 'video' : activeTab === 'audio' ? 'audio' : 'image'} items={filteredAssets} selectedIds={selectedIds} onToggleSelect={toggleSelect} onPreview={setPreviewAsset} onDownload={(it) => void downloadBlobWithAuth(`/api/v1/assets/${encodeURIComponent(it.id)}/download`, it.filename)} onDelete={(it) => setPendingDelete(it)} />
          )}
        </div>
      )}
      <BatchActionBar selectedCount={selectedIds.size} packing={packingZip} onBatchZip={() => void handleBatchZip()} onClear={() => setSelectedIds(new Set())} />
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
