import React from 'react';
import { ArrowRight, CheckCircle2, Clock, GitBranch, Layers, Loader2, XCircle } from 'lucide-react';
import { toThumbnailUrl } from '@/lib/mediaUrl';
import { ECOM_CHECK_PARTITIONS, ECOM_TIERS_V2, type EcommerceProjectEx } from './EcommerceConfig';

interface EcommerceGenerationMapProps {
  project: EcommerceProjectEx;
}

/** 一图生整套 · 生成脉络：商品母图 ROOT -> 四分类交付分支进度 */
export const EcommerceGenerationMap: React.FC<EcommerceGenerationMapProps> = ({ project }) => {
  const slots = Array.isArray(project.slots) ? project.slots : [];
  const tierMeta = ECOM_TIERS_V2.find((t) => t.id === project.delivery_tier);
  const masterThumb = project.master_image_url
    ? toThumbnailUrl(project.master_image_url)
    : project.master_asset_id
      ? toThumbnailUrl(`/api/v1/assets/${encodeURIComponent(project.master_asset_id)}/download?inline=1`)
      : '';

  return (
    <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5">
      <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-1.5 text-xs font-semibold text-[var(--text-primary)]">
          <GitBranch className="h-3.5 w-3.5 text-[var(--accent)]" />
          <span>一图生整套 · 生成脉络</span>
        </div>
        {project.product_sha256 && (
          <span className="rounded bg-[var(--bg-surface)] px-2 py-0.5 font-mono text-[10px] text-[var(--text-muted)]">
            指纹 {project.product_sha256.slice(0, 16)}
          </span>
        )}
      </div>

      <div className="flex flex-col gap-3 lg:flex-row lg:items-center">
        <div className="flex items-center gap-2.5 rounded-xl border border-[var(--accent-border)] bg-[var(--bg-surface)] p-2.5 lg:w-52 lg:shrink-0">
          {masterThumb ? (
            <img
              src={masterThumb}
              alt={project.product_name}
              className="h-11 w-11 shrink-0 rounded-lg border border-[var(--border-subtle)] object-cover"
            />
          ) : (
            <div className="flex h-11 w-11 shrink-0 items-center justify-center rounded-lg bg-[var(--accent-soft)] text-[var(--accent)]">
              <Layers className="h-5 w-5" />
            </div>
          )}
          <div className="min-w-0">
            <div className="font-mono text-[10px] text-[var(--accent)]">商品母图 · ROOT</div>
            <div className="truncate text-xs font-semibold text-[var(--text-primary)]">{project.product_name}</div>
            <div className="text-[10px] text-[var(--text-muted)]">锁定外观与商标一致</div>
          </div>
        </div>

        <ArrowRight className="hidden h-4 w-4 shrink-0 text-[var(--text-muted)] lg:block" />

        <div className="grid flex-1 grid-cols-2 gap-2 sm:grid-cols-4">
          {ECOM_CHECK_PARTITIONS.map((part) => {
            const catSlots = slots.filter(
              (s) =>
                s.category === part.category ||
                (part.category === 'long_poster' && s.category === 'social_long'),
            );
            const expected = catSlots.length || tierMeta?.counts[part.category] || 0;
            const done = catSlots.filter((s) => s.status === 'completed').length;
            const running = catSlots.some((s) => s.status === 'running');
            const failed = catSlots.some((s) => s.status === 'failed');

            return (
              <div
                key={part.category}
                className="flex items-center justify-between gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-2"
              >
                <div className="min-w-0">
                  <div className="truncate text-[10px] text-[var(--text-muted)]">{part.shortBranch}</div>
                  <div className="font-mono text-xs font-semibold text-[var(--text-primary)]">
                    {done}/{expected} 张
                  </div>
                </div>
                {done >= expected && expected > 0 ? (
                  <CheckCircle2 className="h-3.5 w-3.5 shrink-0 text-[var(--status-ok)]" />
                ) : running ? (
                  <Loader2 className="h-3.5 w-3.5 shrink-0 animate-spin text-[var(--accent)]" />
                ) : failed ? (
                  <XCircle className="h-3.5 w-3.5 shrink-0 text-[var(--status-err)]" />
                ) : (
                  <Clock className="h-3.5 w-3.5 shrink-0 text-[var(--text-muted)]" />
                )}
              </div>
            );
          })}
        </div>
      </div>
    </div>
  );
};
