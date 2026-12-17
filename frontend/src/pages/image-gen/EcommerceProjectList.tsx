import React, { useState } from 'react';
import { Download, Eye, FolderArchive, Layers, Loader2, RefreshCw, RotateCcw } from 'lucide-react';
import { ImageLightboxModal, type LightboxImageItem } from '@/components/common/ImageLightboxModal';
import { InlineDeleteConfirm } from '@/components/common/InlineDeleteConfirm';
import { toThumbnailUrl } from '@/lib/mediaUrl';
import { ECOM_CATEGORY_META, ECOM_TIERS } from './constants';
import { downloadWithAuth } from './helpers';
import type { EcommerceProject, EcommerceSlotItem } from './types';

interface EcommerceProjectListProps {
  projects: EcommerceProject[];
  loading: boolean;
  onRefresh: () => void;
  onRetryFailed: (projectId: string) => Promise<void>;
  onDeleteProject?: (projectId: string) => Promise<void>;
}

const CATEGORIES: ('main' | 'detail' | 'buyer_show' | 'social_long')[] = [
  'main',
  'detail',
  'buyer_show',
  'social_long',
];

/** 电商套图项目列表与四分类进度卡片（支持仅重试失败图与分类 ZIP 下载） */
export const EcommerceProjectList: React.FC<EcommerceProjectListProps> = ({
  projects,
  loading,
  onRefresh,
  onRetryFailed,
  onDeleteProject,
}) => {
  const [busyId, setBusyId] = useState<string | null>(null);
  const [downloadingId, setDownloadingId] = useState<string | null>(null);
  const [lightbox, setLightbox] = useState<{ items: LightboxImageItem[]; index: number } | null>(null);

  const resolveSlotOriginalUrl = (slot: EcommerceSlotItem): string => {
    const direct = (slot.asset_url || slot.image_url || '').trim();
    if (direct) return /^(https?:\/\/|data:|blob:|\/)/i.test(direct) ? direct : `/${direct}`;
    if (slot.asset_id) return `/api/v1/assets/${encodeURIComponent(slot.asset_id)}/download?inline=1`;
    return '';
  };

  const openProjectLightbox = (proj: EcommerceProject, targetSlotKey?: string) => {
    const slots = Array.isArray(proj.slots) ? proj.slots : [];
    const collected: LightboxImageItem[] = [];
    for (const cat of CATEGORIES) {
      const catSlots = slots.filter(
        (s) => s.category === cat || (cat === 'social_long' && s.category === 'long_poster'),
      );
      const catLabel = ECOM_CATEGORY_META[cat].label;
      catSlots.forEach((slot, sIdx) => {
        const url = resolveSlotOriginalUrl(slot);
        if (!url) return;
        const key = String(slot.id ?? `${cat}_${slot.index ?? sIdx}`);
        collected.push({
          id: key,
          url,
          category: catLabel,
          title: slot.title || `${catLabel} #${sIdx + 1}`,
          subtitle: proj.product_name,
          downloadName: `${proj.product_name || proj.id}-${cat}-${sIdx + 1}.png`,
        });
      });
    }
    if (collected.length === 0) return;
    const foundIdx = targetSlotKey ? collected.findIndex((x) => x.id === targetSlotKey) : 0;
    setLightbox({ items: collected, index: foundIdx >= 0 ? foundIdx : 0 });
  };

  const handleRetry = async (projectId: string) => {
    setBusyId(projectId);
    try {
      await onRetryFailed(projectId);
    } finally {
      setBusyId(null);
    }
  };

  const handleZip = async (proj: EcommerceProject) => {
    setDownloadingId(proj.id);
    try {
      await downloadWithAuth(
        `/api/v1/ecommerce/projects/${encodeURIComponent(proj.id)}/zip`,
        `ecommerce-${proj.product_name || proj.id}.zip`,
      );
    } catch {
      // 忽略异常由浏览器状态反馈
    } finally {
      setDownloadingId(null);
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <h3 className="text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)]">
          电商套图项目进度 ({projects.length})
        </h3>
        <button
          type="button"
          onClick={onRefresh}
          className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
        >
          <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
          <span>刷新项目</span>
        </button>
      </div>

      {projects.length === 0 ? (
        <div className="studio-card flex min-h-[260px] flex-col items-center justify-center rounded-2xl p-8 text-center">
          <FolderArchive className="h-8 w-8 text-[var(--accent)]" />
          <p className="mt-3 text-sm font-semibold text-[var(--text-primary)]">暂无电商套图项目</p>
          <p className="mt-1 max-w-sm text-xs text-[var(--text-secondary)]">
            在左侧上传商品母图、选择平台模板与 11/15/25 张档位，即可批量生成四分类商拍套图并打包 ZIP。
          </p>
        </div>
      ) : (
        <div className="space-y-4">
          {projects.map((proj) => {
            const slots = Array.isArray(proj.slots) ? proj.slots : [];
            const doneCount = slots.filter((s) => s.status === 'completed').length;
            const failedCount = slots.filter((s) => s.status === 'failed').length;
            const tierMeta = ECOM_TIERS.find((t) => t.id === proj.delivery_tier);
            const total = slots.length || tierMeta?.count || 15;

            return (
              <div key={proj.id} className="studio-card rounded-2xl p-4">
                <div className="flex flex-wrap items-start justify-between gap-3 border-b border-[var(--border-subtle)] pb-3">
                  <div className="min-w-0">
                    <div className="flex items-center gap-2">
                      <h4 className="truncate text-sm font-semibold text-[var(--text-primary)]">{proj.product_name}</h4>
                      <span className="rounded-full bg-[var(--accent-soft)] px-2 py-0.5 font-mono text-[10px] font-semibold text-[var(--accent)]">
                        {proj.platform_template} · {tierMeta?.name ?? proj.delivery_tier}
                      </span>
                    </div>
                    <p className="mt-1 font-mono text-[11px] text-[var(--text-muted)]">
                      进度 {doneCount}/{total} 张 {failedCount > 0 ? `· 失败 ${failedCount} 张` : ''} · 状态 {proj.status}
                    </p>
                  </div>

                  <div className="flex items-center gap-2">
                    {failedCount > 0 && (
                      <button
                        type="button"
                        disabled={busyId === proj.id}
                        onClick={() => void handleRetry(proj.id)}
                        className="inline-flex items-center gap-1 rounded-lg border border-[var(--status-warn)] bg-[var(--status-warn-soft)] px-2.5 py-1.5 text-xs font-medium text-[var(--status-warn)]"
                      >
                        {busyId === proj.id ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <RotateCcw className="h-3.5 w-3.5" />}
                        <span>仅重试失败图 ({failedCount})</span>
                      </button>
                    )}
                    <button
                      type="button"
                      disabled={downloadingId === proj.id}
                      onClick={() => void handleZip(proj)}
                      className="inline-flex items-center gap-1 rounded-lg bg-[var(--accent)] px-3 py-1.5 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
                    >
                      {downloadingId === proj.id ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Download className="h-3.5 w-3.5" />}
                      <span>下载分类 ZIP</span>
                    </button>
                    {onDeleteProject && (
                      <InlineDeleteConfirm
                        title="删除该电商套图项目"
                        label="删除"
                        onConfirm={() => onDeleteProject(proj.id)}
                      />
                    )}
                  </div>
                </div>

                {/* 四分类进度卡片 */}
                <div className="mt-3 grid grid-cols-1 gap-2.5 sm:grid-cols-2">
                  {CATEGORIES.map((cat) => {
                    const list: EcommerceSlotItem[] = slots.filter(
                      (s) => s.category === cat || (cat === 'social_long' && s.category === 'long_poster'),
                    );
                    const catDone = list.filter((s) => s.status === 'completed').length;
                    const catFail = list.filter((s) => s.status === 'failed').length;
                    const meta = ECOM_CATEGORY_META[cat];
                    return (
                      <div key={cat} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
                        <div className="flex items-center justify-between gap-2">
                          <span className="inline-flex items-center gap-1.5 text-xs font-semibold text-[var(--text-primary)]">
                            <Layers className="h-3.5 w-3.5 text-[var(--accent)]" />
                            <span>{meta.label}</span>
                          </span>
                          <span className="font-mono text-[11px] text-[var(--text-secondary)]">
                            {catDone}/{list.length}
                            {catFail > 0 && <em className="ml-1 not-italic text-[var(--status-err)]">({catFail} 失败)</em>}
                          </span>
                        </div>
                        <p className="mt-0.5 text-[10px] text-[var(--text-muted)]">{meta.shortDesc}</p>
                        {list.length > 0 && (
                          <div className="mt-2 flex gap-1.5 overflow-x-auto pb-0.5">
                            {list.map((slot, sIdx) => {
                              const origUrl = resolveSlotOriginalUrl(slot);
                              const slotKey = String(slot.id ?? `${cat}_${slot.index ?? sIdx}`);
                              return origUrl ? (
                                <button
                                  key={slotKey}
                                  type="button"
                                  onClick={() => openProjectLightbox(proj, slotKey)}
                                  title={`点击浏览高清大图：${slot.title}`}
                                  className="group relative h-12 w-12 shrink-0 overflow-hidden rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] transition-all hover:border-[var(--accent)]"
                                >
                                  <img src={toThumbnailUrl(origUrl)} alt={slot.title} loading="lazy" className="h-full w-full object-cover transition-transform duration-200 group-hover:scale-105" />
                                  <span className="absolute inset-0 flex items-center justify-center bg-[var(--bg-overlay)] text-[var(--accent-fg)] opacity-0 transition-opacity group-hover:opacity-100">
                                    <Eye className="h-3.5 w-3.5" />
                                  </span>
                                </button>
                              ) : (
                                <div
                                  key={slotKey}
                                  title={`${slot.title} (${slot.status})`}
                                  className="h-12 w-12 shrink-0 overflow-hidden rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)]"
                                >
                                  <div className="flex h-full w-full items-center justify-center font-mono text-[9px] text-[var(--text-muted)]">
                                    {slot.status === 'failed' ? 'ERR' : '...'}
                                  </div>
                                </div>
                              );
                            })}
                          </div>
                        )}
                      </div>
                    );
                  })}
                </div>
              </div>
            );
          })}
        </div>
      )}

      <ImageLightboxModal
        items={lightbox?.items ?? []}
        index={lightbox ? lightbox.index : null}
        onIndexChange={(nextIdx) => setLightbox((prev) => (prev ? { ...prev, index: nextIdx } : null))}
        onClose={() => setLightbox(null)}
        onDownload={(item) =>
          downloadWithAuth(item.url, item.downloadName || `${item.id}.png`).catch(() => {
            window.open(item.url, '_blank', 'noopener,noreferrer');
          })
        }
      />
    </div>
  );
};
