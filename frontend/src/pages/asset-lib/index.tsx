import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { useLocation } from 'react-router-dom';
import { AlertTriangle, Film, Image as ImageIcon, Loader2, Package, UploadCloud } from 'lucide-react';
import { PageHeader } from '@/components/common/PageHeader';
import { useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api, ApiError } from '@/lib/api';
import { subscribeWorkspaceEvents } from '@/lib/sse';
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
  ['ecommerce', '电商套图包', Package],
] as const;

/** 13 素材库模块独立页面入口（统计总览 + 10MB 分片上传 + 视频/图片/电商套图 + 批量 ZIP） */
const AssetLibPage: React.FC = () => {
  const location = useLocation();
  const routeState = (location.state as { tab?: AssetLibTab; sourceTag?: string } | null) ?? null;

  const [activeTab, setActiveTab] = useState<AssetLibTab>(routeState?.tab ?? 'videos');
  const [sourceFilter, setSourceFilter] = useState<string>(routeState?.sourceTag ?? 'all');
  const [keyword, setKeyword] = useState('');
  const [stats, setStats] = useState<AssetStats>(() => normalizeStats({}));
  const [assets, setAssets] = useState<AssetItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [selectedIds, setSelectedIds] = useState<Set<string>>(new Set());
  const [previewAsset, setPreviewAsset] = useState<AssetItem | null>(null);
  const [uploadOpen, setUploadOpen] = useState(false);
  const [packingZip, setPackingZip] = useState(false);
  const [notice, setNotice] = useState<{ kind: 'warn' | 'err'; text: string } | null>(null);

  const loadStats = useCallback(async () => {
    setStats(normalizeStats(await api.get<unknown>('/api/v1/assets/stats').catch(() => ({}))));
  }, []);

  const loadAssets = useCallback(async () => {
    if (activeTab === 'ecommerce') return;
    setLoading(true);
    try {
      const res = await api.get<unknown>('/api/v1/assets', {
        query: { category: activeTab === 'videos' ? 'video' : 'image', source_tag: sourceFilter === 'all' ? undefined : sourceFilter, page_size: 80 },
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

  const handleDelete = async (item: AssetItem) => {
    setNotice(null);
    try {
      await api.delete(`/api/v1/assets/${encodeURIComponent(item.id)}`);
      setAssets((prev) => prev.filter((x) => x.id !== item.id));
      setSelectedIds((prev) => { const next = new Set(prev); next.delete(item.id); return next; });
      void loadStats();
    } catch (err) {
      if (err instanceof ApiError && (err.status === 409 || err.code === 40901)) {
        setNotice({ kind: 'warn', text: `素材「${item.filename}」正被项目或任务引用（40901），已受引用保护禁止直接删除。` });
      } else {
        setNotice({ kind: 'err', text: err instanceof Error ? err.message : '删除素材失败' });
      }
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
        subtitle="集中管理视频（含无水印高清成片）、图片与电商套图项目，支持 10MB 分片断点上传、HMAC 签名直链与批量流式 ZIP。"
        actions={
          <button type="button" onClick={() => setUploadOpen(true)} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]">
            <UploadCloud className="h-4 w-4" /> 10MB 分片上传素材
          </button>
        }
      />
      <StatsOverviewCards stats={stats} />
      <div className="flex flex-wrap items-center gap-2 border-b border-[var(--border-subtle)] pb-3">
        {MAIN_TABS.map(([id, label, Icon]) => (
          <button key={id} type="button" onClick={() => { setActiveTab(id); setSourceFilter('all'); setNotice(null); }} className={`inline-flex items-center gap-1.5 rounded-lg border px-3.5 py-1.5 text-xs font-medium transition-colors ${activeTab === id ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-transparent bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'}`}>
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
            <MediaAssetGrid mode={activeTab === 'videos' ? 'video' : 'image'} items={filteredAssets} selectedIds={selectedIds} onToggleSelect={toggleSelect} onPreview={setPreviewAsset} onDownload={(it) => void downloadBlobWithAuth(`/api/v1/assets/${encodeURIComponent(it.id)}/download`, it.filename)} onDelete={(it) => void handleDelete(it)} />
          )}
        </div>
      )}
      <BatchActionBar selectedCount={selectedIds.size} packing={packingZip} onBatchZip={() => void handleBatchZip()} onClear={() => setSelectedIds(new Set())} />
      <AssetPreviewModal asset={previewAsset} onClose={() => setPreviewAsset(null)} />
      <ChunkUploadDrawer open={uploadOpen} onClose={() => setUploadOpen(false)} onUploaded={() => { void loadStats(); void loadAssets(); }} />
    </div>
  );
};

export default AssetLibPage;
