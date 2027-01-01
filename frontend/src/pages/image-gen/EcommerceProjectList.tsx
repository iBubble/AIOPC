import React, { useState } from 'react';
import { Download, FolderArchive, Loader2, RefreshCw, RotateCcw } from 'lucide-react';
import { GenerationTimingBar } from '@/components/common/GenerationTimingBar';
import { ImageLightboxModal, type LightboxImageItem } from '@/components/common/ImageLightboxModal';
import { InlineDeleteConfirm } from '@/components/common/InlineDeleteConfirm';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { ECOM_CHECK_PARTITIONS, ECOM_TIERS_V2, type EcommerceProjectEx, type EcommerceSlotEx } from './EcommerceConfig';
import { EcommerceCategorySection } from './EcommerceCategorySection';
import { EcommerceGenerationMap } from './EcommerceGenerationMap';
import { EcommerceLongPreviewModal, type LongPosterPreviewTarget } from './EcommerceLongPreviewModal';
import { EcommerceSlotRegenerateModal } from './EcommerceSlotRegenerateModal';
import { downloadWithAuth } from './helpers';

interface EcommerceProjectListProps {
  projects: EcommerceProjectEx[];
  loading: boolean;
  onRefresh: () => void;
  onRetryFailed: (projectId: string) => Promise<void>;
  onRegenerateProject?: (projectId: string) => Promise<void>;
  onDeleteProject?: (projectId: string) => Promise<void>;
  onRegenerateSlot?: (projectId: string, slot: EcommerceSlotEx, customPrompt: string) => Promise<void>;
}

function resolveSlotOriginalUrl(slot: EcommerceSlotEx): string {
  const direct = (slot.asset_url || slot.image_url || '').trim();
  if (direct) return /^(https?:\/\/|data:|blob:|\/)/i.test(direct) ? direct : `/${direct}`;
  if (slot.asset_id) return `/api/v1/assets/${encodeURIComponent(slot.asset_id)}/download?inline=1`;
  return '';
}

/** 电商套图项目列表：生成脉络 + 四类检查分区（含真 1080×auto 滚动预览与单张重绘微调） */
export const EcommerceProjectList: React.FC<EcommerceProjectListProps> = ({
  projects, loading, onRefresh, onRetryFailed, onRegenerateProject, onDeleteProject, onRegenerateSlot,
}) => {
  const [busyId, setBusyId] = useState<string | null>(null);
  const [downloadingId, setDownloadingId] = useState<string | null>(null);
  const [lightbox, setLightbox] = useState<{ items: LightboxImageItem[]; index: number } | null>(null);
  const [longPreview, setLongPreview] = useState<LongPosterPreviewTarget | null>(null);
  const [regenState, setRegenState] = useState<{
    project: EcommerceProjectEx;
    slot: EcommerceSlotEx;
    url: string;
    submitting: boolean;
    error: string | null;
  } | null>(null);

  const openProjectLightbox = (proj: EcommerceProjectEx, targetSlotKey?: string) => {
    const slots = Array.isArray(proj.slots) ? proj.slots : [];
    const collected: LightboxImageItem[] = [];
    for (const part of ECOM_CHECK_PARTITIONS) {
      if (part.category === 'long_poster') continue;
      const catSlots = slots.filter((s) => s.category === part.category);
      catSlots.forEach((slot, sIdx) => {
        const url = resolveSlotOriginalUrl(slot);
        if (!url) return;
        const key = String(slot.slot_key || slot.key || slot.id || `${part.category}_${slot.index ?? sIdx + 1}`);
        collected.push({
          id: key, url, category: part.label,
          title: slot.variant_label || slot.title || `${part.label} #${sIdx + 1}`,
          subtitle: proj.product_name,
          downloadName: `${proj.product_name || proj.id}-${part.category}-${sIdx + 1}.png`,
        });
      });
    }
    if (collected.length === 0) return;
    const foundIdx = targetSlotKey ? collected.findIndex((x) => x.id === targetSlotKey) : 0;
    setLightbox({ items: collected, index: foundIdx >= 0 ? foundIdx : 0 });
  };

  const handleZip = async (proj: EcommerceProjectEx) => {
    setDownloadingId(proj.id);
    try {
      await downloadWithAuth(`/api/v1/ecommerce/projects/${encodeURIComponent(proj.id)}/zip`, `ecommerce-${proj.product_name || proj.id}.zip`);
    } finally {
      setDownloadingId(null);
    }
  };

  const handleConfirmRegenerate = async (slot: EcommerceSlotEx, promptText: string) => {
    if (!regenState || !onRegenerateSlot) return;
    setRegenState((prev) => (prev ? { ...prev, submitting: true, error: null } : null));
    try {
      await onRegenerateSlot(regenState.project.id, slot, promptText);
      setRegenState(null);
    } catch (err) {
      setRegenState((prev) => (prev ? { ...prev, submitting: false, error: err instanceof Error ? err.message : '单张重绘请求失败' } : null));
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <h3 className="text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)]">
          电商套图交付与四类检查 ({projects.length})
        </h3>
        <button type="button" onClick={onRefresh} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)]">
          <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
          <span>刷新项目</span>
        </button>
      </div>

      {projects.length === 0 ? (
        <div className="studio-card flex min-h-[260px] flex-col items-center justify-center rounded-2xl p-8 text-center">
          <FolderArchive className="h-8 w-8 text-[var(--accent)]" />
          <p className="mt-3 text-sm font-semibold text-[var(--text-primary)]">暂无电商套图项目</p>
          <p className="mt-1 max-w-sm text-xs text-[var(--text-secondary)]">
            在左侧上传商品母图、选择 9 大平台模板与 11/15/25 张档位，即可生成四分类商拍套图、真 1080×auto 超长图并打包 ZIP。
          </p>
        </div>
      ) : (
        <div className="space-y-5">
          {projects.map((proj) => {
            const slots = Array.isArray(proj.slots) ? proj.slots : [];
            const doneCount = slots.filter((s) => s.status === 'completed').length;
            const failedCount = slots.filter((s) => s.status === 'failed').length;
            const isInterrupted = proj.status === 'failed' || proj.status === 'partial_completed' || proj.status === 'cancelled';
            const strandedCount = isInterrupted ? slots.filter((s) => s.status === 'queued' || s.status === 'running').length : 0;
            const resumableCount = failedCount + strandedCount;
            const isActiveProj = proj.status === 'queued' || proj.status === 'running';
            const tierMeta = ECOM_TIERS_V2.find((t) => t.id === proj.delivery_tier);
            const total = slots.length || tierMeta?.count || 15;

            return (
              <div key={proj.id} className="studio-card space-y-4 rounded-2xl p-4">
                <div className="flex flex-wrap items-start justify-between gap-3 border-b border-[var(--border-subtle)] pb-3">
                  <div className="min-w-0">
                    <div className="flex flex-wrap items-center gap-2">
                      <h4 className="truncate text-sm font-semibold text-[var(--text-primary)]">{proj.product_name}</h4>
                      <span className="rounded-full bg-[var(--accent-soft)] px-2 py-0.5 font-mono text-[10px] font-semibold text-[var(--accent)]">
                        {proj.platform_template} · {tierMeta?.name ?? proj.delivery_tier}
                      </span>
                    </div>
                    <p className="mt-1 font-mono text-[11px] text-[var(--text-muted)]">
                      已完成 {doneCount}/{total} 张 {resumableCount > 0 ? `· 待恢复/失败 ${resumableCount} 张` : ''} · 状态 {proj.status}
                    </p>
                  </div>
                  <div className="flex flex-wrap items-center gap-2">
                    {resumableCount > 0 && proj.can_retry !== false && (
                      <button type="button" disabled={busyId === proj.id} onClick={() => { setBusyId(proj.id); void onRetryFailed(proj.id).finally(() => setBusyId(null)); }} className="inline-flex items-center gap-1 rounded-lg border border-[var(--status-warn)] bg-[var(--status-warn-soft)] px-2.5 py-1.5 text-xs font-medium text-[var(--status-warn)] disabled:opacity-50">
                        {busyId === proj.id ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <RotateCcw className="h-3.5 w-3.5" />}
                        <span>继续生成 ({resumableCount})</span>
                        <PointsCostBadge pricingKey="ecommerce" quantity={resumableCount} variant="subtle" />
                      </button>
                    )}
                    {onRegenerateProject && !isActiveProj && (
                      <button type="button" disabled={busyId === proj.id} onClick={() => { setBusyId(proj.id); void onRegenerateProject(proj.id).finally(() => setBusyId(null)); }} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1.5 text-xs font-medium text-[var(--text-secondary)] hover:border-[var(--accent-border)] hover:text-[var(--accent)] disabled:opacity-50">
                        <RefreshCw className={`h-3.5 w-3.5 ${busyId === proj.id ? 'animate-spin' : ''}`} />
                        <span>重新生成全套</span>
                      </button>
                    )}
                    <button type="button" disabled={downloadingId === proj.id || doneCount === 0} onClick={() => void handleZip(proj)} className="inline-flex items-center gap-1 rounded-lg bg-[var(--accent)] px-3 py-1.5 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
                      {downloadingId === proj.id ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Download className="h-3.5 w-3.5" />}
                      <span>打包下载 ZIP ({doneCount})</span>
                    </button>
                    {onDeleteProject && <InlineDeleteConfirm title="删除该电商套图项目" label="删除" onConfirm={() => onDeleteProject(proj.id)} />}
                  </div>
                </div>

                {proj.error_message && (
                  <div className="rounded-xl border border-[var(--status-err)] bg-[var(--status-err-soft)] px-3 py-2 text-xs text-[var(--status-err)]">
                    {proj.error_message}
                    {proj.can_retry === false && '（当前失败项不能原样重试，请调整母图或文案后新建套图）'}
                  </div>
                )}

                <EcommerceGenerationMap project={proj} />

                <div className="space-y-3">
                  {ECOM_CHECK_PARTITIONS.map((part) => {
                    const list = slots.filter((s) => s.category === part.category || (part.category === 'long_poster' && s.category === 'social_long'));
                    return (
                      <EcommerceCategorySection
                        key={part.category} project={proj} meta={part} slots={list} resolveSlotUrl={resolveSlotOriginalUrl}
                        onPreviewStandard={(slotKey) => openProjectLightbox(proj, slotKey)}
                        onPreviewLong={(slot, idx, url) => {
                          const isWechat = slot.channel === 'wechat' || (!slot.channel && idx === 0);
                          setLongPreview({ url, title: slot.variant_label || slot.title || (isWechat ? '微信朋友圈超长版' : '小红书超长版'), channelLabel: isWechat ? '微信朋友圈暗金版' : '小红书暖粉版', productName: proj.product_name, downloadName: `${proj.product_name || proj.id}-${isWechat ? 'wechat' : 'xiaohongshu'}-long.png` });
                        }}
                        onDownloadSlot={(slot, idx, url) => void downloadWithAuth(url, `${proj.product_name || proj.id}-${slot.category}-${idx + 1}.png`).catch(() => window.open(url, '_blank', 'noopener,noreferrer'))}
                        onOpenRegenerate={(slot, url) => setRegenState({ project: proj, slot, url, submitting: false, error: null })}
                      />
                    );
                  })}
                </div>
                <GenerationTimingBar
                  startedAt={proj.started_at}
                  finishedAt={proj.finished_at}
                  activeDurationMs={proj.active_duration_ms}
                  generationDurationMs={proj.generation_duration_ms}
                  status={proj.status}
                  variant="inline"
                />
              </div>
            );
          })}
        </div>
      )}

      <ImageLightboxModal items={lightbox?.items ?? []} index={lightbox ? lightbox.index : null} onIndexChange={(nextIdx) => setLightbox((prev) => (prev ? { ...prev, index: nextIdx } : null))} onClose={() => setLightbox(null)} onDownload={(item) => void downloadWithAuth(item.url, item.downloadName || `${item.id}.png`).catch(() => { window.open(item.url, '_blank', 'noopener,noreferrer'); })} />
      <EcommerceLongPreviewModal target={longPreview} onClose={() => setLongPreview(null)} onDownload={(t) => void downloadWithAuth(t.url, t.downloadName).catch(() => { window.open(t.url, '_blank', 'noopener,noreferrer'); })} />
      <EcommerceSlotRegenerateModal open={Boolean(regenState)} projectName={regenState?.project.product_name || ''} slot={regenState?.slot || null} slotImageUrl={regenState?.url || ''} submitting={Boolean(regenState?.submitting)} errorMsg={regenState?.error || null} onClose={() => setRegenState(null)} onSubmit={handleConfirmRegenerate} />
    </div>
  );
};
