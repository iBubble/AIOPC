import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { Eye, EyeOff, Loader2, Save, Search, ShieldAlert, ShieldCheck } from 'lucide-react';
import { BatchFloatingBar, type BatchFloatingAction } from '@/components/common/BatchFloatingBar';
import { BatchSelectionToolbar } from '@/components/common/BatchSelectionToolbar';
import { useBatchSelection } from '@/hooks/useBatchSelection';
import { api } from '@/lib/api';
import type { FeedbackState } from '../shared/AdminFeedbackBanner';
import { AdminPagination } from '../shared/AdminPagination';
import { extractErrorMessage } from '../shared/formatUtils';
import { ReferenceGalleryCard, type GalleryAdminItem } from './ReferenceGalleryCard';

interface Props { canManage: boolean; onFeedback: (fb: FeedbackState | null) => void; }

/** 后台治理：4,070 参考图库检索（人像/姿态/服饰）、单条及批量启停/敏感标定与全局门禁 */
export const ReferenceGalleryAdminPanel: React.FC<Props> = ({ canManage, onFeedback }) => {
  const [enabled, setEnabled] = useState(true);
  const [hideSensitive, setHideSensitive] = useState(true);
  const [savingSettings, setSavingSettings] = useState(false);
  const [typeFilter, setTypeFilter] = useState<'all' | 'pose' | 'costume' | 'face'>('all');
  const [sensitiveFilter, setSensitiveFilter] = useState<'all' | 'safe' | 'nsfw'>('all');
  const [enabledFilter, setEnabledFilter] = useState<'all' | '1' | '0'>('all');
  const [keyword, setKeyword] = useState('');
  const [page, setPage] = useState(1);
  const [items, setItems] = useState<GalleryAdminItem[]>([]);
  const [total, setTotal] = useState(0);
  const [counts, setCounts] = useState<Record<string, number>>({});
  const [loading, setLoading] = useState(false);
  const [busy, setBusy] = useState(false);

  const loadGallery = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.get<Record<string, unknown>>('/api/v1/admin/assets/reference-gallery', {
        query: {
          type: typeFilter,
          q: keyword.trim() || undefined,
          nsfw: sensitiveFilter === 'all' ? undefined : sensitiveFilter === 'nsfw' ? '1' : '0',
          enabled: enabledFilter === 'all' ? undefined : enabledFilter,
          page,
          page_size: 24,
        },
      });
      setItems(Array.isArray(res?.items) ? (res.items as GalleryAdminItem[]) : []);
      setTotal(Number(res?.total ?? 0));
      if (res?.counts && typeof res.counts === 'object') setCounts(res.counts as Record<string, number>);
      const st = (res?.settings && typeof res.settings === 'object' ? res.settings : {}) as Record<string, unknown>;
      if (typeof st.enabled === 'boolean') setEnabled(st.enabled);
      if (typeof st.hide_sensitive === 'boolean') setHideSensitive(st.hide_sensitive);
    } catch (err) {
      onFeedback({ type: 'err', text: extractErrorMessage(err, '加载 4,070 参考图库失败') });
    } finally {
      setLoading(false);
    }
  }, [typeFilter, sensitiveFilter, enabledFilter, keyword, page, onFeedback]);

  useEffect(() => { void loadGallery(); }, [loadGallery]);

  const orderedIds = useMemo(() => items.map((x) => x.id), [items]);
  const selection = useBatchSelection(orderedIds, `${typeFilter}:${sensitiveFilter}:${enabledFilter}:${keyword}:${page}`);

  const handleSaveSwitches = async () => {
    if (!canManage || savingSettings) return;
    setSavingSettings(true);
    try {
      await api.put('/api/v1/admin/assets/reference-gallery/settings', { enabled, hide_sensitive: hideSensitive });
      onFeedback({ type: 'ok', text: '4,070 参考库显示开关与敏感过滤策略已保存并记入审计日志。' });
      void loadGallery();
    } catch (err) {
      onFeedback({ type: 'err', text: extractErrorMessage(err, '保存参考库开关失败') });
    } finally { setSavingSettings(false); }
  };

  const handleGovernOne = async (item: GalleryAdminItem, patch: { enabled?: boolean; nsfw_flag?: boolean }) => {
    setBusy(true);
    try {
      const updated = await api.put<GalleryAdminItem>(`/api/v1/admin/assets/reference-gallery/${encodeURIComponent(item.id)}`, patch);
      setItems((prev) => prev.map((it) => (it.id === item.id ? { ...it, ...updated } : it)));
      onFeedback({ type: 'ok', text: `已更新「${item.name}」的参考库治理状态。` });
    } catch (err) {
      onFeedback({ type: 'err', text: extractErrorMessage(err, '更新单条参考库状态失败') });
    } finally { setBusy(false); }
  };

  const runBatch = async (action: 'enable' | 'disable' | 'mark_sensitive' | 'unmark_sensitive') => {
    if (selection.selectedCount === 0 || busy) return;
    setBusy(true);
    try {
      const res = await api.post<{ affected_count?: number }>('/api/v1/admin/assets/reference-gallery/batch', { ids: selection.selectedList, action });
      onFeedback({ type: 'ok', text: `批量处理 ${res?.affected_count ?? selection.selectedCount} 项完成。` });
      selection.clearSelection();
      void loadGallery();
    } catch (err) {
      onFeedback({ type: 'err', text: extractErrorMessage(err, '批量治理参考库失败') });
    } finally { setBusy(false); }
  };

  const batchActions: BatchFloatingAction[] = [
    { id: 'en', label: '批量启用', icon: <Eye className="h-3.5 w-3.5" />, tone: 'success', onClick: () => void runBatch('enable') },
    { id: 'dis', label: '批量停用', icon: <EyeOff className="h-3.5 w-3.5" />, tone: 'warning', onClick: () => void runBatch('disable') },
    { id: 'nsfw', label: '标为敏感', icon: <ShieldAlert className="h-3.5 w-3.5" />, tone: 'warning', onClick: () => void runBatch('mark_sensitive') },
    { id: 'safe', label: '取消敏感', icon: <ShieldCheck className="h-3.5 w-3.5" />, tone: 'primary', onClick: () => void runBatch('unmark_sensitive') },
  ];

  return (
    <div className="space-y-4">
      <div className="studio-card space-y-3 rounded-2xl p-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h3 className="text-sm font-semibold text-[var(--text-primary)]">4,070 扩容参考库全站控制与敏感内容门禁</h3>
            <p className="mt-0.5 text-xs text-[var(--text-muted)]">总资产 {counts.total_assets ?? 4070}（人像 {counts.faces ?? 1499} · 姿态 {counts.pose_variants ?? 1164} · 服饰 {counts.costumes ?? 1407} · 敏感 {Number(counts.nsfw_pose_variants ?? 674) + Number(counts.nsfw_costumes ?? 394)}）</p>
          </div>
          {canManage && (
            <button type="button" disabled={savingSettings} onClick={() => void handleSaveSwitches()} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-2 text-xs font-semibold text-[var(--accent-fg)] disabled:opacity-50">
              {savingSettings ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Save className="h-3.5 w-3.5" />}<span>保存开关策略</span>
            </button>
          )}
        </div>
        <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
          <label className="flex cursor-pointer items-center justify-between rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-2.5 text-xs">
            <span className="flex items-center gap-2 font-medium text-[var(--text-primary)]">{enabled ? <Eye className="h-4 w-4 text-[var(--status-ok)]" /> : <EyeOff className="h-4 w-4 text-[var(--text-muted)]" />}<span>启用前台 4,070 参考图库（enabled）</span></span>
            <input type="checkbox" disabled={!canManage} checked={enabled} onChange={(e) => setEnabled(e.target.checked)} className="h-4 w-4 accent-[var(--accent)]" />
          </label>
          <label className="flex cursor-pointer items-center justify-between rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-2.5 text-xs">
            <span className="flex items-center gap-2 font-medium text-[var(--text-primary)]"><ShieldCheck className="h-4 w-4 text-[var(--status-warn)]" /><span>前台默认屏蔽敏感分类（hide_sensitive）</span></span>
            <input type="checkbox" disabled={!canManage} checked={hideSensitive} onChange={(e) => setHideSensitive(e.target.checked)} className="h-4 w-4 accent-[var(--accent)]" />
          </label>
        </div>
      </div>

      <div className="studio-card flex flex-wrap items-center justify-between gap-2.5 rounded-2xl p-4">
        <div className="flex flex-wrap gap-1.5">
          {([['all', '全部类别'], ['face', '人像 (1499)'], ['pose', '姿态 (233组×5视角)'], ['costume', '服饰 (1407)']] as const).map(([k, lbl]) => (
            <button key={k} type="button" onClick={() => { setTypeFilter(k); setPage(1); }} className={`rounded-lg border px-2.5 py-1 text-xs font-medium ${typeFilter === k ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'}`}>{lbl}</button>
          ))}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <select value={sensitiveFilter} onChange={(e) => { setSensitiveFilter(e.target.value as typeof sensitiveFilter); setPage(1); }} className="studio-input rounded-xl px-2.5 py-1.5 text-xs"><option value="all">敏感：全部</option><option value="safe">仅安全项</option><option value="nsfw">仅敏感项</option></select>
          <select value={enabledFilter} onChange={(e) => { setEnabledFilter(e.target.value as typeof enabledFilter); setPage(1); }} className="studio-input rounded-xl px-2.5 py-1.5 text-xs"><option value="all">状态：全部</option><option value="1">仅已启用</option><option value="0">仅已停用</option></select>
          <div className="relative"><Search className="pointer-events-none absolute top-2 left-2.5 h-3.5 w-3.5 text-[var(--text-muted)]" /><input value={keyword} onChange={(e) => { setKeyword(e.target.value); setPage(1); }} placeholder="检索编号/名称/标签..." className="studio-input rounded-xl py-1.5 pr-3 pl-8 text-xs" /></div>
        </div>
      </div>

      {canManage && items.length > 0 && (
        <BatchSelectionToolbar
          totalCount={items.length}
          selectedCount={selection.selectedCount}
          allSelected={selection.allCurrentSelected}
          someSelected={selection.someCurrentSelected}
          onToggleAll={selection.toggleAllCurrent}
          onInvert={selection.invertCurrent}
          onClear={selection.clearSelection}
        />
      )}
      <AdminPagination position="top" page={page} pageSize={24} total={total} loading={loading} onChange={setPage} />
      {loading ? <div className="studio-card rounded-2xl p-8 text-center text-xs text-[var(--text-muted)]">正在加载 4,070 参考图库...</div> : (
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-4 lg:grid-cols-6">
          {items.map((it) => <ReferenceGalleryCard key={it.id} item={it} canManage={canManage} selected={selection.isSelected(it.id)} busy={busy} onToggleSelect={(id) => selection.toggleItem(id)} onGovern={(item, patch) => void handleGovernOne(item, patch)} />)}
        </div>
      )}
      {canManage && <BatchFloatingBar selectedCount={selection.selectedCount} summaryText="参考图库条目" actions={batchActions} onClear={selection.clearSelection} busy={busy} />}
    </div>
  );
};
