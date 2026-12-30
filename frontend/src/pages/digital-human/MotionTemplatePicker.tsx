import React, { useEffect, useMemo, useState } from 'react';
import { Check, Eye, Film, X } from 'lucide-react';
import { api } from '@/lib/api';
import { toThumbnailUrl } from '@/lib/mediaUrl';
import { normalizeMediaUrl } from './types';

export interface MotionTemplateOption {
  id: string;
  name: string;
  template_type?: string;
  category?: string;
  description?: string;
  prompt_hint?: string;
  thumbnail_url?: string;
  video_url?: string;
  source_video_url?: string;
}

interface MotionTemplatePickerProps {
  value?: string;
  onChange: (templateId: string, promptHint?: string) => void;
  purple?: boolean;
}

/** 从动作模板库选取姿态参考视频，选前支持缩略图浏览与原片/白模视频预览 */
export const MotionTemplatePicker: React.FC<MotionTemplatePickerProps> = ({ value = '', onChange, purple }) => {
  const [items, setItems] = useState<MotionTemplateOption[]>([]);
  const [previewItem, setPreviewItem] = useState<MotionTemplateOption | null>(null);

  useEffect(() => {
    api
      .get<unknown>('/api/v1/motion-templates')
      .then((res) => {
        const raw = Array.isArray(res)
          ? res
          : res && typeof res === 'object' && Array.isArray((res as Record<string, unknown>).items)
            ? ((res as Record<string, unknown>).items as unknown[])
            : [];
        const parsed = raw
          .filter((x): x is Record<string, unknown> => Boolean(x && typeof x === 'object'))
          .map((o) => {
            const meta = (o.meta && typeof o.meta === 'object' ? o.meta : {}) as Record<string, unknown>;
            const thumb = String(o.thumbnail_url || meta.thumbnail_url || meta.thumbnail_path || '');
            const srcVid = String(o.source_video_url || meta.source_video_url || meta.source_video_path || '');
            const wmVid = String(o.video_url || meta.video_url || meta.video_path || '');
            return {
              id: String(o.id ?? ''),
              name: String(o.name ?? '动作模板'),
              template_type: String(o.template_type ?? meta.template_type ?? ''),
              category: String(o.category ?? meta.category ?? ''),
              description: String(o.description ?? meta.description ?? ''),
              prompt_hint: String(meta.prompt_hint ?? o.prompt_hint ?? ''),
              thumbnail_url: normalizeMediaUrl(thumb),
              source_video_url: normalizeMediaUrl(srcVid),
              video_url: normalizeMediaUrl(wmVid),
            };
          })
          .filter((it) => it.id && it.template_type !== 'depth');
        setItems(parsed.slice(0, 12));
      })
      .catch(() => {});
  }, []);

  const selected = useMemo(() => items.find((it) => it.id === value) ?? null, [items, value]);
  const accentCls = purple
    ? 'border-[var(--avatar-accent)] bg-[var(--avatar-surface)] text-[var(--avatar-accent)]'
    : 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]';

  if (items.length === 0) return null;

  return (
    <div className="space-y-2">
      <div className="flex items-center justify-between text-xs">
        <span className="font-medium text-[var(--text-secondary)]">可选动作姿态模板（Wan2.2 骨架驱动 · 选前可预览）</span>
        {selected && (
          <button
            type="button"
            onClick={() => onChange('', '')}
            className="inline-flex items-center gap-1 rounded-md px-1.5 py-0.5 text-[11px] text-[var(--text-muted)] hover:text-[var(--status-err)]"
          >
            <X className="h-3 w-3" />
            <span>清除模板</span>
          </button>
        )}
      </div>

      <div className="grid grid-cols-2 gap-2">
        {items.map((tpl) => {
          const active = tpl.id === value;
          const thumbSrc = tpl.thumbnail_url ? toThumbnailUrl(tpl.thumbnail_url) : '';
          return (
            <div
              key={tpl.id}
              onClick={() => onChange(active ? '' : tpl.id, tpl.prompt_hint)}
              className={`group relative cursor-pointer overflow-hidden rounded-xl border text-left transition-all ${
                active ? `${accentCls} ring-1 ring-[var(--accent-border)]` : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] hover:border-[var(--border-strong)]'
              }`}
            >
              <div className="relative aspect-[16/10] w-full overflow-hidden bg-[var(--bg-input)]">
                {thumbSrc ? (
                  <img src={thumbSrc} alt={tpl.name} loading="lazy" className="h-full w-full object-cover transition-transform duration-300 group-hover:scale-105" />
                ) : (
                  <div className="flex h-full w-full items-center justify-center text-[var(--text-muted)]">
                    <Film className="h-5 w-5" />
                  </div>
                )}
                <button
                  type="button"
                  onClick={(e) => {
                    e.stopPropagation();
                    setPreviewItem(tpl);
                  }}
                  className="absolute bottom-1.5 right-1.5 inline-flex items-center gap-1 rounded-md bg-[var(--bg-overlay)] px-1.5 py-0.5 text-[10px] text-[var(--accent-fg)] hover:opacity-90"
                >
                  <Eye className="h-3 w-3" />
                  <span>预览</span>
                </button>
                {active && (
                  <span className="absolute right-1.5 top-1.5 flex h-5 w-5 items-center justify-center rounded-full bg-[var(--accent)] text-[var(--accent-fg)]">
                    <Check className="h-3 w-3" />
                  </span>
                )}
              </div>
              <div className="p-2">
                <div className="truncate text-[11px] font-semibold text-[var(--text-primary)]">{tpl.name}</div>
                <div className="truncate text-[10px] text-[var(--text-muted)]">{tpl.category || '动作姿态模板'}</div>
              </div>
            </div>
          );
        })}
      </div>

      {previewItem && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] p-4 backdrop-blur-sm" onClick={() => setPreviewItem(null)}>
          <div className="w-full max-w-md overflow-hidden rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-4 shadow-xl" onClick={(e) => e.stopPropagation()}>
            <div className="mb-2.5 flex items-center justify-between gap-2">
              <div className="truncate text-xs font-semibold text-[var(--text-primary)]">{previewItem.name}</div>
              <button type="button" onClick={() => setPreviewItem(null)} className="rounded-lg p-1 text-[var(--text-muted)] hover:text-[var(--text-primary)]">
                <X className="h-4 w-4" />
              </button>
            </div>
            {(previewItem.source_video_url || previewItem.video_url) ? (
              <video
                src={previewItem.source_video_url || previewItem.video_url}
                poster={previewItem.thumbnail_url || undefined}
                controls
                autoPlay
                loop
                playsInline
                className="max-h-[60vh] w-full rounded-xl bg-[var(--bg-elevated)] object-contain"
              />
            ) : (
              <div className="py-10 text-center text-xs text-[var(--text-muted)]">暂无视频预览流</div>
            )}
            <div className="mt-3 flex items-center justify-end gap-2">
              <button
                type="button"
                onClick={() => {
                  onChange(previewItem.id, previewItem.prompt_hint);
                  setPreviewItem(null);
                }}
                className="rounded-xl bg-[var(--accent)] px-3.5 py-1.5 text-xs font-semibold text-[var(--accent-fg)]"
              >
                选用此动作模板
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
};
