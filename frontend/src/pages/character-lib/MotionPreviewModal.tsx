import React from 'react';
import { ArrowRight, CheckCircle2, Clock, Eye, Film, X } from 'lucide-react';
import { getAuthToken } from '@/lib/api';
import { toThumbnailUrl } from '@/lib/mediaUrl';
import { useEscapeKey } from '@/lib/useEscapeKey';
import type { MotionTemplateItem } from './types';

interface MotionPreviewModalProps {
  template: MotionTemplateItem | null;
  onClose: () => void;
  onUseInReplica: (tpl: MotionTemplateItem) => void;
  onOpenReview: (tpl: MotionTemplateItem) => void;
}

function normUrl(raw?: string): string {
  const s = (raw ?? '').trim();
  if (!s) return '';
  return /^(https?:\/\/|data:|blob:|\/)/i.test(s) ? s : `/${s}`;
}

export function resolveMotionVideoUrl(tpl: MotionTemplateItem): string {
  const direct = normUrl(tpl.video_url || tpl.preview_url || tpl.video_path);
  if (direct) return direct;
  if (tpl.output_asset_id) {
    const token = getAuthToken();
    const qs = token ? `?inline=1&token=${encodeURIComponent(token)}` : '?inline=1';
    return `/api/v1/assets/${encodeURIComponent(tpl.output_asset_id)}/download${qs}`;
  }
  return '';
}

/** 12 角色资源库 - 白模/深度视频模板高清播放预览弹窗（支持 Esc 与遮罩关闭） */
export const MotionPreviewModal: React.FC<MotionPreviewModalProps> = ({
  template,
  onClose,
  onUseInReplica,
  onOpenReview,
}) => {
  useEscapeKey(Boolean(template), onClose);
  if (!template) return null;

  const videoSrc = resolveMotionVideoUrl(template);
  const thumbRaw = normUrl(template.thumbnail_url || template.thumbnail_path);
  const posterSrc = thumbRaw ? toThumbnailUrl(thumbRaw) : undefined;
  const pending = template.review_status === 'pending_review';
  const isDepth = template.template_type === 'depth';
  const durSec = template.duration_sec || template.window_sec || 5;

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label={`预览动作模板 ${template.name}`}
      className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] p-4 backdrop-blur-xs"
      onClick={onClose}
    >
      <div
        onClick={(e) => e.stopPropagation()}
        className="studio-card w-full max-w-3xl overflow-hidden rounded-2xl shadow-[var(--shadow-popover)]"
      >
        <div className="flex items-center justify-between gap-3 border-b border-[var(--border-subtle)] px-5 py-3.5">
          <div className="flex min-w-0 items-center gap-2.5">
            <Film className="h-4 w-4 shrink-0 text-[var(--accent)]" />
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-1.5">
                <h3 className="truncate text-sm font-semibold text-[var(--text-primary)]">{template.name}</h3>
                <span className="rounded bg-[var(--accent-soft)] px-1.5 py-0.5 text-[10px] font-medium text-[var(--accent)]">
                  {isDepth ? '黑白深度模板' : '人体白模'}
                </span>
                <span
                  className="inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[10px] font-medium"
                  style={{
                    backgroundColor: pending ? 'var(--status-warn-soft)' : 'var(--status-ok-soft)',
                    color: pending ? 'var(--status-warn)' : 'var(--status-ok)',
                  }}
                >
                  {pending ? <Clock className="h-2.5 w-2.5" /> : <CheckCircle2 className="h-2.5 w-2.5" />}
                  {pending ? '待人工验收' : '已验收可用'}
                </span>
              </div>
              <p className="mt-0.5 font-mono text-[11px] text-[var(--text-muted)]">
                {template.id} · {template.long_side || 512}px · {durSec}s
                {template.category ? ` · ${template.category}` : ''}
              </p>
            </div>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="关闭模板播放预览"
            className="rounded-lg p-1 text-[var(--text-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="flex max-h-[60vh] items-center justify-center bg-[var(--bg-input)] p-4">
          {videoSrc ? (
            <video
              key={videoSrc}
              src={videoSrc}
              poster={posterSrc}
              controls
              autoPlay
              loop
              playsInline
              className="max-h-[54vh] w-full rounded-xl object-contain"
            />
          ) : posterSrc ? (
            <img src={posterSrc} alt={template.name} className="max-h-[54vh] rounded-xl object-contain" />
          ) : (
            <div className="py-16 text-xs text-[var(--text-muted)]">暂无可播放的视频流</div>
          )}
        </div>

        <div className="flex flex-wrap items-center justify-between gap-2 border-t border-[var(--border-subtle)] px-5 py-3">
          <p className="min-w-0 flex-1 truncate text-xs text-[var(--text-secondary)]">
            {template.description || '支持直接送入「16 视频复刻」进行人物动作迁移与替换'}
          </p>
          <div className="flex shrink-0 items-center gap-2">
            <button
              type="button"
              onClick={onClose}
              className="rounded-lg border border-[var(--border-subtle)] px-3 py-1.5 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
            >
              关闭
            </button>
            {pending ? (
              <button
                type="button"
                onClick={() => {
                  onClose();
                  onOpenReview(template);
                }}
                className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--status-warn)] px-3.5 py-1.5 text-xs font-semibold text-[var(--accent-fg)]"
              >
                <Eye className="h-3.5 w-3.5" /> 前往人工验收
              </button>
            ) : (
              <button
                type="button"
                onClick={() => {
                  onClose();
                  onUseInReplica(template);
                }}
                className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--accent)] px-3.5 py-1.5 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
              >
                一键用于视频复刻 <ArrowRight className="h-3.5 w-3.5" />
              </button>
            )}
          </div>
        </div>
      </div>
    </div>
  );
};
