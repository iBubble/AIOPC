import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { ChevronDown, ChevronRight, Download, Eye, Image as ImageIcon, Loader2, Package, Trash2, X } from 'lucide-react';
import { BatchConfirmModal } from '@/components/common/BatchConfirmModal';
import { BatchFloatingBar } from '@/components/common/BatchFloatingBar';
import { BatchSelectCheckbox, BatchSelectionToolbar } from '@/components/common/BatchSelectionToolbar';
import { GenerationTimingBar } from '@/components/common/GenerationTimingBar';
import { ImageLightboxModal, type LightboxImageItem } from '@/components/common/ImageLightboxModal';
import { PaginationBar } from '@/components/common/PaginationBar';
import { useActiveTaskPolling, useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { useBatchSelection } from '@/hooks/useBatchSelection';
import { api } from '@/lib/api';
import { toThumbnailUrl } from '@/lib/mediaUrl';
import { useEscapeKey } from '@/lib/useEscapeKey';
import { buildDownloadHref, downloadBlobWithAuth, normalizeEcommerceProjects, type EcommerceProjectItem, type EcommerceSlot } from './types';

interface EcommercePackViewProps {
  onMutated?: () => void;
}

function summarizeSlotCategories(slots: EcommerceSlot[]): Record<string, number> {
  const counts: Record<string, number> = { 主图: 0, 场景图: 0, 卖点细节: 0, 详情长图: 0 };
  slots.forEach((s) => {
    const cat = String(s.category || '').toLowerCase();
    if (cat.includes('main') || cat.includes('主图')) counts['主图'] += 1;
    else if (cat.includes('scene') || cat.includes('场景')) counts['场景图'] += 1;
    else if (cat.includes('detail') || cat.includes('卖点') || cat.includes('feature')) counts['卖点细节'] += 1;
    else counts['详情长图'] += 1;
  });
  return counts;
}

/** 13 素材库 - 电商套图包视图（按项目折叠聚合母图与四分类成片，支持分类 ZIP 下载） */
export const EcommercePackView: React.FC<EcommercePackViewProps> = ({ onMutated }) => {
  const [projects, setProjects] = useState<EcommerceProjectItem[]>([]);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(12);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [expandedId, setExpandedId] = useState<string | null>(null);
  const [downloadingId, setDownloadingId] = useState<string | null>(null);
  const [pendingDelete, setPendingDelete] = useState<EcommerceProjectItem | null>(null);
  const [deleting, setDeleting] = useState(false);
  const [batchDeleteOpen, setBatchDeleteOpen] = useState(false);
  const [batchDeleting, setBatchDeleting] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [okMsg, setOkMsg] = useState<string | null>(null);
  const [lightbox, setLightbox] = useState<{ items: LightboxImageItem[]; index: number } | null>(null);

  const orderedIds = useMemo(() => projects.map((p) => p.id), [projects]);
  const selection = useBatchSelection(orderedIds, `ecommerce:${page}:${pageSize}`);
  const selectedProjects = useMemo(
    () => projects.filter((p) => selection.selectedIds.has(p.id)),
    [projects, selection.selectedIds],
  );

  useEscapeKey(Boolean(pendingDelete) && !deleting, () => setPendingDelete(null));

  const resolveSlotUrl = (s: EcommerceSlot): string => {
    const raw = (s.asset_url || s.image_url || '').trim();
    if (raw) return /^(https?:\/\/|data:|blob:|\/)/i.test(raw) ? raw : `/${raw}`;
    if (s.asset_id) return buildDownloadHref(s.asset_id);
    return '';
  };

  const openPackLightbox = (proj: EcommerceProjectItem, targetId?: string) => {
    const slots = Array.isArray(proj.slots) ? proj.slots : [];
    const list: LightboxImageItem[] = [];
    const masterUrl = proj.master_image_url || (proj.master_asset_id ? buildDownloadHref(proj.master_asset_id) : '');
    if (masterUrl) {
      list.push({
        id: `${proj.id}_master`,
        url: masterUrl,
        category: '商品母图',
        title: `${proj.product_name || proj.id} · 原始母图`,
        subtitle: proj.platform_template,
        downloadName: `${proj.product_name || proj.id}-master.png`,
      });
    }
    slots.forEach((s, idx) => {
      const url = resolveSlotUrl(s);
      if (!url) return;
      list.push({
        id: s.slot_id || s.id || `${proj.id}_${idx}`,
        url,
        category: s.category || '套图子图',
        title: s.title || `槽位 #${idx + 1}`,
        subtitle: proj.product_name,
        downloadName: `${proj.product_name || proj.id}-${idx + 1}.png`,
      });
    });
    if (list.length === 0) return;
    const found = targetId ? list.findIndex((x) => x.id === targetId) : 0;
    setLightbox({ items: list, index: found >= 0 ? found : 0 });
  };

  const loadProjects = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.get<unknown>('/api/v1/ecommerce/projects', { query: { page, page_size: pageSize } });
      const list = normalizeEcommerceProjects(res);
      setProjects(list);
      const rawTotal =
        res && typeof res === 'object' && 'total' in (res as Record<string, unknown>)
          ? Number((res as Record<string, unknown>).total ?? list.length)
          : list.length;
      setTotal(Number.isFinite(rawTotal) ? rawTotal : list.length);
    } catch {
      setProjects([]);
      setTotal(0);
    } finally {
      setLoading(false);
    }
  }, [page, pageSize]);

  useEffect(() => {
    void loadProjects();
  }, [loadProjects]);

  useAuthRefresh(() => void loadProjects());
  useActiveTaskPolling(projects, loadProjects, { intervalMs: 2500 });

  const handleZipDownload = async (proj: EcommerceProjectItem) => {
    setDownloadingId(proj.id);
    setErrorMsg(null);
    try {
      await downloadBlobWithAuth(`/api/v1/ecommerce/projects/${encodeURIComponent(proj.id)}/zip`, `${proj.product_name || proj.id}_套图包.zip`);
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '项目 ZIP 下载失败');
    } finally {
      setDownloadingId(null);
    }
  };

  const confirmDelete = async () => {
    const proj = pendingDelete;
    if (!proj || deleting) return;
    setDeleting(true);
    setErrorMsg(null);
    try {
      await api.delete(`/api/v1/ecommerce/projects/${encodeURIComponent(proj.id)}`);
      setProjects((prev) => prev.filter((x) => x.id !== proj.id));
      if (expandedId === proj.id) setExpandedId(null);
      setPendingDelete(null);
      setOkMsg(`已删除电商套图项目「${proj.product_name || proj.id}」。`);
      onMutated?.();
    } catch (err) {
      setPendingDelete(null);
      setErrorMsg(err instanceof Error ? err.message : '删除电商套图项目失败');
    } finally {
      setDeleting(false);
    }
  };

  const handleBatchDelete = async () => {
    if (selection.selectedCount === 0 || batchDeleting) return;
    setBatchDeleting(true);
    setErrorMsg(null);
    setOkMsg(null);
    try {
      const res = await api.post<{ deleted_ids?: string[]; deleted_count?: number }>(
        '/api/v1/ecommerce/projects/batch-delete',
        { project_ids: selection.selectedList },
      );
      const deletedIds = new Set(Array.isArray(res?.deleted_ids) ? res.deleted_ids : selection.selectedList);
      setProjects((prev) => prev.filter((p) => !deletedIds.has(p.id)));
      if (expandedId && deletedIds.has(expandedId)) setExpandedId(null);
      setBatchDeleteOpen(false);
      selection.clearSelection();
      setOkMsg(`已批量删除 ${Number(res?.deleted_count ?? deletedIds.size)} 个电商套图项目。`);
      onMutated?.();
    } catch (err) {
      setBatchDeleteOpen(false);
      setErrorMsg(err instanceof Error ? err.message : '批量删除电商套图项目失败');
    } finally {
      setBatchDeleting(false);
    }
  };

  if (loading && projects.length === 0) {
    return <div className="flex items-center justify-center py-16 text-xs text-[var(--text-muted)]"><Loader2 className="mr-2 h-4 w-4 animate-spin" /> 加载电商套图项目...</div>;
  }

  return (
    <div className="space-y-3">
      {errorMsg && <div className="rounded-xl bg-[var(--status-err-soft)] px-4 py-2.5 text-xs text-[var(--status-err)]">{errorMsg}</div>}
      {okMsg && <div className="rounded-xl bg-[var(--status-ok-soft)] px-4 py-2.5 text-xs text-[var(--status-ok)]">{okMsg}</div>}
      {projects.length > 0 && (
        <BatchSelectionToolbar
          totalCount={projects.length}
          selectedCount={selection.selectedCount}
          allSelected={selection.allCurrentSelected}
          someSelected={selection.someCurrentSelected}
          onToggleAll={selection.toggleAllCurrent}
          onInvert={selection.invertCurrent}
          onClear={selection.clearSelection}
        />
      )}
      <PaginationBar
        variant="card"
        position="top"
        page={page}
        pageSize={pageSize}
        total={total}
        loading={loading}
        pageSizeOptions={[10, 12, 20, 50, 100]}
        onPageChange={setPage}
        onPageSizeChange={(next) => { setPageSize(next); setPage(1); }}
      />
      {projects.length === 0 ? (
        <div className="studio-card rounded-2xl py-16 text-center text-xs text-[var(--text-muted)]">
          暂无电商套图项目，可在「03 图片生成 · 电商制图」创建一图生整套任务。
        </div>
      ) : (
        projects.map((proj) => {
          const slots = Array.isArray(proj.slots) ? proj.slots : [];
          const catSummary = summarizeSlotCategories(slots);
          const expanded = expandedId === proj.id;
          const checked = selection.isSelected(proj.id);
          const masterSrc = proj.master_image_url || (proj.master_asset_id ? buildDownloadHref(proj.master_asset_id) : '');
          return (
            <div
              key={proj.id}
              className={`studio-card overflow-hidden rounded-2xl transition-colors ${
                checked ? 'border-[var(--accent)] ring-1 ring-[var(--accent-border)]' : ''
              }`}
            >
              <div className="flex flex-wrap items-center justify-between gap-4 p-4">
                <div className="flex min-w-0 items-center gap-3.5">
                  <BatchSelectCheckbox
                    checked={checked}
                    label={`选择项目 ${proj.product_name || proj.id}`}
                    onToggle={(shiftKey) => selection.toggleItem(proj.id, shiftKey)}
                  />
                  <div
                    onClick={masterSrc ? () => openPackLightbox(proj, `${proj.id}_master`) : undefined}
                    title={masterSrc ? '点击浏览母图与全套高清大图' : undefined}
                    className={`flex h-14 w-14 shrink-0 items-center justify-center overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] ${masterSrc ? 'cursor-pointer hover:border-[var(--accent)]' : ''}`}
                  >
                    {masterSrc ? <img src={toThumbnailUrl(masterSrc)} alt={proj.product_name} loading="lazy" className="h-full w-full object-cover" /> : <ImageIcon className="h-5 w-5 text-[var(--text-muted)]" />}
                  </div>
                  <div className="min-w-0">
                    <div className="flex items-center gap-2">
                      <Package className="h-3.5 w-3.5 shrink-0 text-[var(--accent)]" />
                      <h3 className="truncate text-sm font-semibold text-[var(--text-primary)]">{proj.product_name || proj.id}</h3>
                      <span className="rounded bg-[var(--bg-elevated)] px-2 py-0.5 font-mono text-[10px] text-[var(--text-secondary)]">
                        {proj.platform_template} · {proj.delivery_tier}
                      </span>
                    </div>
                    <div className="mt-1.5 flex flex-wrap gap-2 text-[11px] text-[var(--text-secondary)]">
                      {Object.entries(catSummary).map(([k, count]) => (
                        <span key={k} className="rounded-md border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-0.5">
                          {k} <strong className="font-mono text-[var(--text-primary)]">{count}</strong>
                        </span>
                      ))}
                    </div>
                  </div>
                </div>
                <div className="flex items-center gap-2">
                  {(masterSrc || slots.some((s) => Boolean(resolveSlotUrl(s)))) && (
                    <button
                      type="button"
                      onClick={() => openPackLightbox(proj)}
                      className="inline-flex items-center gap-1 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-2 text-xs font-medium text-[var(--accent)] hover:opacity-90"
                    >
                      <Eye className="h-3.5 w-3.5" /> 浏览大图
                    </button>
                  )}
                  <button type="button" disabled={downloadingId === proj.id} onClick={() => void handleZipDownload(proj)} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
                    {downloadingId === proj.id ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Download className="h-3.5 w-3.5" />} 下载分类 ZIP
                  </button>
                  <button type="button" onClick={() => setExpandedId(expanded ? null : proj.id)} className="inline-flex items-center gap-1 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-2 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)]">
                    {expanded ? <ChevronDown className="h-4 w-4" /> : <ChevronRight className="h-4 w-4" />} 明细 ({slots.length})
                  </button>
                  <button
                    type="button"
                    title="删除该电商套图项目"
                    onClick={() => setPendingDelete(proj)}
                    className="inline-flex items-center gap-1 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-2 text-xs text-[var(--text-secondary)] hover:border-[var(--status-err)] hover:bg-[var(--status-err-soft)] hover:text-[var(--status-err)] transition-colors"
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                  </button>
                </div>
              </div>
              {(proj.started_at || proj.finished_at || proj.generation_duration_ms != null || proj.status === 'queued' || proj.status === 'running') && (
                <div className="px-4 pb-3">
                  <GenerationTimingBar
                    startedAt={proj.started_at}
                    finishedAt={proj.finished_at}
                    activeDurationMs={proj.active_duration_ms}
                    generationDurationMs={proj.generation_duration_ms}
                    status={proj.status}
                    variant="inline"
                    className="!mt-0"
                  />
                </div>
              )}
              {expanded && (
                <div className="grid grid-cols-2 gap-2.5 border-t border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-4 sm:grid-cols-4 lg:grid-cols-6">
                  {slots.length === 0 ? (
                    <span className="col-span-full text-xs text-[var(--text-muted)]">暂无子图明细记录</span>
                  ) : (
                    slots.map((s, idx) => {
                      const slotUrl = resolveSlotUrl(s);
                      const slotKey = s.slot_id || s.id || `${proj.id}_${idx}`;
                      return (
                        <div
                          key={slotKey}
                          onClick={slotUrl ? () => openPackLightbox(proj, slotKey) : undefined}
                          className={`rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-2 text-[11px] transition-colors ${slotUrl ? 'cursor-pointer hover:border-[var(--accent)]' : ''}`}
                        >
                          {slotUrl && (
                            <div className="mb-1.5 aspect-square w-full overflow-hidden rounded-lg bg-[var(--bg-input)]">
                              <img src={toThumbnailUrl(slotUrl)} alt={s.title || ''} loading="lazy" className="h-full w-full object-cover" />
                            </div>
                          )}
                          <div className="truncate font-medium text-[var(--text-primary)]">{s.title || `槽位 #${idx + 1}`}</div>
                          <div className="mt-0.5 flex justify-between font-mono text-[10px] text-[var(--text-muted)]">
                            <span>{s.category || '子图'}</span><span>{s.status || 'done'}</span>
                          </div>
                          <GenerationTimingBar
                            startedAt={s.started_at}
                            finishedAt={s.finished_at}
                            generationDurationMs={s.generation_duration_ms}
                            status={s.status}
                            variant="compact"
                          />
                        </div>
                      );
                    })
                  )}
                </div>
              )}
            </div>
          );
        })
      )}
      <PaginationBar
        variant="card"
        page={page}
        pageSize={pageSize}
        total={total}
        loading={loading}
        pageSizeOptions={[10, 12, 20, 50, 100]}
        onPageChange={setPage}
        onPageSizeChange={(next) => { setPageSize(next); setPage(1); }}
      />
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
                  <h3 className="text-sm font-semibold text-[var(--text-primary)]">确认永久删除该电商套图项目？</h3>
                  <p className="text-[11px] text-[var(--text-muted)]">删除后该项目记录及其套图槽位不可恢复</p>
                </div>
              </div>
              <button type="button" disabled={deleting} onClick={() => setPendingDelete(null)} className="rounded-lg p-1 text-[var(--text-muted)] hover:bg-[var(--bg-hover)]">
                <X className="h-4 w-4" />
              </button>
            </div>
            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-2.5 text-xs space-y-1">
              <div className="truncate font-medium text-[var(--text-primary)]">{pendingDelete.product_name || pendingDelete.id}</div>
              <div className="font-mono text-[11px] text-[var(--text-muted)]">{pendingDelete.id} · {pendingDelete.platform_template} · {pendingDelete.delivery_tier}</div>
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
      <BatchFloatingBar
        selectedCount={selection.selectedCount}
        summaryText="电商套图项目"
        actions={[
          {
            id: 'batch-delete-projects',
            label: batchDeleting ? '正在删除...' : '批量删除项目',
            icon: <Trash2 className="h-3.5 w-3.5" />,
            tone: 'danger',
            loading: batchDeleting,
            onClick: () => setBatchDeleteOpen(true),
          },
        ]}
        onClear={selection.clearSelection}
        busy={batchDeleting}
      />
      <BatchConfirmModal
        open={batchDeleteOpen}
        tone="danger"
        title={`确认批量删除 ${selection.selectedCount} 个电商套图项目？`}
        description="删除后项目记录与套图槽位不可恢复（已生成到图片库的子图资产不受影响）。"
        itemLabels={selectedProjects.map((p) => `${p.product_name || p.id} (${p.platform_template})`)}
        confirmLabel="确认批量删除"
        loading={batchDeleting}
        onConfirm={() => void handleBatchDelete()}
        onClose={() => setBatchDeleteOpen(false)}
      />
      <ImageLightboxModal
        items={lightbox?.items ?? []}
        index={lightbox ? lightbox.index : null}
        onIndexChange={(nextIdx) => setLightbox((prev) => (prev ? { ...prev, index: nextIdx } : null))}
        onClose={() => setLightbox(null)}
        onDownload={(item) =>
          downloadBlobWithAuth(item.url, item.downloadName || `${item.id}.png`).catch(() => {
            window.open(item.url, '_blank', 'noopener,noreferrer');
          })
        }
      />
    </div>
  );
};
