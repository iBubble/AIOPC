import React, { useCallback, useEffect, useState } from 'react';
import { ChevronDown, ChevronRight, Download, Image as ImageIcon, Loader2, Package } from 'lucide-react';
import { useActiveTaskPolling, useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import { toThumbnailUrl } from '@/lib/mediaUrl';
import { buildDownloadHref, downloadBlobWithAuth, normalizeEcommerceProjects, type EcommerceProjectItem, type EcommerceSlot } from './types';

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
export const EcommercePackView: React.FC = () => {
  const [projects, setProjects] = useState<EcommerceProjectItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [expandedId, setExpandedId] = useState<string | null>(null);
  const [downloadingId, setDownloadingId] = useState<string | null>(null);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const loadProjects = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.get<unknown>('/api/v1/ecommerce/projects', { query: { page_size: 40 } });
      setProjects(normalizeEcommerceProjects(res));
    } catch {
      setProjects([]);
    } finally {
      setLoading(false);
    }
  }, []);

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

  if (loading) {
    return <div className="flex items-center justify-center py-16 text-xs text-[var(--text-muted)]"><Loader2 className="mr-2 h-4 w-4 animate-spin" /> 加载电商套图项目...</div>;
  }

  return (
    <div className="space-y-3">
      {errorMsg && <div className="rounded-xl bg-[var(--status-err-soft)] px-4 py-2.5 text-xs text-[var(--status-err)]">{errorMsg}</div>}
      {projects.length === 0 ? (
        <div className="studio-card rounded-2xl py-16 text-center text-xs text-[var(--text-muted)]">
          暂无电商套图项目，可在「03 图片生成 · 电商制图」创建一图生整套任务。
        </div>
      ) : (
        projects.map((proj) => {
          const slots = Array.isArray(proj.slots) ? proj.slots : [];
          const catSummary = summarizeSlotCategories(slots);
          const expanded = expandedId === proj.id;
          const masterSrc = proj.master_image_url || (proj.master_asset_id ? buildDownloadHref(proj.master_asset_id) : '');
          return (
            <div key={proj.id} className="studio-card overflow-hidden rounded-2xl">
              <div className="flex flex-wrap items-center justify-between gap-4 p-4">
                <div className="flex min-w-0 items-center gap-3.5">
                  <div className="flex h-14 w-14 shrink-0 items-center justify-center overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)]">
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
                  <button type="button" disabled={downloadingId === proj.id} onClick={() => void handleZipDownload(proj)} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
                    {downloadingId === proj.id ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Download className="h-3.5 w-3.5" />} 下载分类 ZIP
                  </button>
                  <button type="button" onClick={() => setExpandedId(expanded ? null : proj.id)} className="inline-flex items-center gap-1 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-2 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)]">
                    {expanded ? <ChevronDown className="h-4 w-4" /> : <ChevronRight className="h-4 w-4" />} 明细 ({slots.length})
                  </button>
                </div>
              </div>
              {expanded && (
                <div className="grid grid-cols-2 gap-2.5 border-t border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-4 sm:grid-cols-4 lg:grid-cols-6">
                  {slots.length === 0 ? (
                    <span className="col-span-full text-xs text-[var(--text-muted)]">暂无子图明细记录</span>
                  ) : (
                    slots.map((s, idx) => (
                      <div key={s.slot_id || idx} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-2 text-[11px]">
                        <div className="truncate font-medium text-[var(--text-primary)]">{s.title || `槽位 #${idx + 1}`}</div>
                        <div className="mt-0.5 flex justify-between font-mono text-[10px] text-[var(--text-muted)]">
                          <span>{s.category || '子图'}</span><span>{s.status || 'done'}</span>
                        </div>
                      </div>
                    ))
                  )}
                </div>
              )}
            </div>
          );
        })
      )}
    </div>
  );
};
