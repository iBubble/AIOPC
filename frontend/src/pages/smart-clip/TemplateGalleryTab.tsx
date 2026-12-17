import React, { useEffect, useMemo, useState } from 'react';
import { Check, Film, Play, Search, Sparkles, X } from 'lucide-react';
import { toThumbnailUrl } from '@/lib/mediaUrl';
import { TEMPLATE_CATEGORIES } from './constants';
import type { TalkingTemplate } from './types';

interface TemplateGalleryTabProps {
  templates: TalkingTemplate[];
  selectedTemplateId: string;
  onUseTemplate: (tpl: TalkingTemplate) => void;
}

const CATEGORY_LABEL: Record<string, string> = {
  full_motion: '完整动效',
  live_talking: '真人口播',
  basic_pack: '基础包装',
  short_ops: '9:16 竖屏运营',
};

interface NormalizedSamplePoint {
  heading: string;
  bullets: string[];
}

const DEFAULT_SAMPLE_POINTS: NormalizedSamplePoint[] = [
  { heading: '开场大标入场', bullets: [] },
  { heading: '要点玻璃浮卡', bullets: [] },
  { heading: '精准双行字幕', bullets: [] },
];

function normalizeMediaSrc(raw?: string): string {
  const s = (raw ?? '').trim();
  if (!s) return '';
  if (/^(https?:|data:|blob:|\/)/i.test(s)) return s;
  return `/${s}`;
}

function normalizeSamplePoints(pts?: TalkingTemplate['sample_points']): NormalizedSamplePoint[] {
  if (!Array.isArray(pts) || pts.length === 0) return DEFAULT_SAMPLE_POINTS;
  const items: NormalizedSamplePoint[] = [];
  for (const pt of pts) {
    if (typeof pt === 'string') {
      const text = pt.trim();
      if (text) items.push({ heading: text, bullets: [] });
      continue;
    }
    if (pt && typeof pt === 'object') {
      const bullets = Array.isArray(pt.bullets)
        ? pt.bullets.filter((b): b is string => typeof b === 'string' && b.trim().length > 0).map((b) => b.trim())
        : [];
      const heading = [pt.badge, pt.title]
        .filter((s): s is string => typeof s === 'string' && s.trim().length > 0)
        .map((s) => s.trim())
        .join(' · ');
      if (heading || bullets.length > 0) {
        items.push({ heading: heading || bullets[0], bullets: heading ? bullets : bullets.slice(1) });
      }
    }
  }
  return items.length > 0 ? items : DEFAULT_SAMPLE_POINTS;
}

export const TemplateGalleryTab: React.FC<TemplateGalleryTabProps> = ({
  templates,
  selectedTemplateId,
  onUseTemplate,
}) => {
  const [category, setCategory] = useState('all');
  const [ratio, setRatio] = useState('all');
  const [keyword, setKeyword] = useState('');
  const [previewTpl, setPreviewTpl] = useState<TalkingTemplate | null>(null);
  const [brokenImages, setBrokenImages] = useState<Record<string, boolean>>({});

  useEffect(() => {
    if (!previewTpl) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setPreviewTpl(null);
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [previewTpl]);

  const filtered = useMemo(() => {
    const q = keyword.trim().toLowerCase();
    return templates.filter((t) => {
      if (category !== 'all' && t.category !== category) return false;
      if (ratio !== 'all' && t.aspect_ratio !== ratio) return false;
      if (!q) return true;
      return `${t.name} ${t.description} ${(t.tags ?? []).join(' ')}`.toLowerCase().includes(q);
    });
  }, [templates, category, ratio, keyword]);

  return (
    <div className="space-y-4">
      <div className="studio-card flex flex-wrap items-center justify-between gap-3 rounded-2xl p-4">
        <div className="flex flex-wrap items-center gap-1.5">
          {TEMPLATE_CATEGORIES.map((c) => (
            <button
              key={c.id}
              type="button"
              onClick={() => setCategory(c.id)}
              className={`rounded-lg px-3 py-1.5 text-xs font-medium transition-colors ${
                category === c.id
                  ? 'bg-[var(--accent)] text-[var(--accent-fg)]'
                  : 'bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
              }`}
            >
              {c.label}
            </button>
          ))}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <select value={ratio} onChange={(e) => setRatio(e.target.value)} className="studio-input rounded-lg px-2.5 py-1.5 text-xs">
            <option value="all">全部画幅</option>
            <option value="16:9">16:9 横屏</option>
            <option value="9:16">9:16 竖屏</option>
          </select>
          <div className="relative">
            <Search className="pointer-events-none absolute left-2.5 top-2 h-3.5 w-3.5 text-[var(--text-muted)]" />
            <input
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              placeholder={`检索 ${templates.length} 套口播模板...`}
              className="studio-input rounded-lg py-1.5 pl-8 pr-3 text-xs"
            />
          </div>
        </div>
      </div>

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
        {filtered.map((tpl) => {
          const rawImgSrc = normalizeMediaSrc(tpl.preview_url || tpl.preview_image);
          const imgSrc = toThumbnailUrl(rawImgSrc);
          const imgFailed = !imgSrc || brokenImages[tpl.id];
          const isPortrait = tpl.aspect_ratio === '9:16';
          const active = tpl.id === selectedTemplateId;
          return (
            <div key={tpl.id} className={`studio-card flex flex-col overflow-hidden rounded-2xl transition-colors ${active ? 'border-[var(--accent)]' : ''}`}>
              <div
                className={`relative aspect-video overflow-hidden border-b border-[var(--border-subtle)] ${
                  isPortrait ? 'bg-[var(--bg-input)]' : 'bg-[var(--bg-elevated)]'
                }`}
              >
                {!imgFailed ? (
                  <img
                    src={imgSrc}
                    alt={tpl.name}
                    loading="lazy"
                    className={`h-full w-full ${isPortrait ? 'object-contain' : 'object-cover'}`}
                    onError={() => setBrokenImages((prev) => ({ ...prev, [tpl.id]: true }))}
                  />
                ) : (
                  <div className="flex h-full flex-col justify-between p-3.5">
                    <div className="flex items-center justify-between text-[10px]">
                      <span className="rounded-full border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2 py-0.5 font-medium text-[var(--accent)]">
                        {CATEGORY_LABEL[tpl.category] || tpl.category}
                      </span>
                      <span className="font-mono text-[var(--text-muted)]">{tpl.aspect_ratio}</span>
                    </div>
                    <div className="space-y-1">
                      <div className="text-sm font-semibold text-[var(--text-primary)]">{tpl.name}</div>
                      <div className="h-1.5 w-3/4 rounded-full bg-[var(--accent-soft)]" />
                    </div>
                    <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1 text-center text-[10px] text-[var(--text-secondary)]">
                      双行精准字幕 · 进度胶囊 · 浮卡动效
                    </div>
                  </div>
                )}
                <div className="absolute right-2 top-2 flex gap-1">
                  {tpl.supports_rmbg && (
                    <span className="inline-flex items-center gap-0.5 rounded-md bg-[var(--accent)] px-1.5 py-0.5 text-[10px] font-medium text-[var(--accent-fg)]">
                      <Sparkles className="h-2.5 w-2.5" />RMBG
                    </span>
                  )}
                  <span className="rounded-md border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-1.5 py-0.5 font-mono text-[10px] text-[var(--text-primary)]">
                    {tpl.aspect_ratio}
                  </span>
                </div>
              </div>

              <div className="flex flex-1 flex-col p-3.5">
                <div className="flex items-center justify-between gap-2">
                  <h3 className="truncate text-sm font-semibold text-[var(--text-primary)]">{tpl.name}</h3>
                  <span className="shrink-0 text-[10px] text-[var(--text-muted)]">{CATEGORY_LABEL[tpl.category] || tpl.category}</span>
                </div>
                <p className="mt-1.5 line-clamp-2 flex-1 text-xs leading-relaxed text-[var(--text-secondary)]">{tpl.description}</p>
                <div className="mt-3 flex items-center gap-2">
                  <button type="button" onClick={() => setPreviewTpl(tpl)} className="inline-flex flex-1 items-center justify-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1.5 text-xs font-medium text-[var(--text-secondary)] hover:border-[var(--border-strong)] hover:text-[var(--text-primary)]">
                    <Play className="h-3.5 w-3.5" />演示预览
                  </button>
                  <button type="button" onClick={() => onUseTemplate(tpl)} className="inline-flex flex-1 items-center justify-center gap-1 rounded-lg bg-[var(--accent)] px-2.5 py-1.5 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]">
                    {active ? <Check className="h-3.5 w-3.5" /> : <Film className="h-3.5 w-3.5" />}
                    <span>{active ? '已选用' : '套用剪辑'}</span>
                  </button>
                </div>
              </div>
            </div>
          );
        })}
      </div>

      {previewTpl && (
        <div
          onClick={() => setPreviewTpl(null)}
          className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] p-4"
        >
          <div
            onClick={(e) => e.stopPropagation()}
            className="studio-card w-full max-w-2xl overflow-hidden rounded-2xl"
          >
            <div className="flex items-center justify-between border-b border-[var(--border-subtle)] px-5 py-3.5">
              <div>
                <h3 className="text-sm font-semibold text-[var(--text-primary)]">{previewTpl.name} · 样片演示</h3>
                <p className="text-xs text-[var(--text-muted)]">{previewTpl.description}</p>
              </div>
              <button type="button" onClick={() => setPreviewTpl(null)} className="rounded-lg p-1.5 text-[var(--text-muted)] hover:bg-[var(--bg-hover)]">
                <X className="h-4 w-4" />
              </button>
            </div>
            <div className="p-5">
              {(() => {
                const demoSrc = normalizeMediaSrc(previewTpl.demo_url || previewTpl.demo_video);
                const posterSrc = normalizeMediaSrc(previewTpl.preview_url || previewTpl.preview_image);
                const points = normalizeSamplePoints(previewTpl.sample_points);
                if (demoSrc) {
                  return (
                    <video
                      src={demoSrc}
                      poster={posterSrc || undefined}
                      controls
                      autoPlay
                      className="aspect-video w-full rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)]"
                    />
                  );
                }
                return (
                  <div className="space-y-3">
                    {posterSrc && !brokenImages[previewTpl.id] ? (
                      <div className="overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)]">
                        <img
                          src={posterSrc}
                          alt={previewTpl.name}
                          className="max-h-[360px] w-full object-contain"
                          onError={() => setBrokenImages((prev) => ({ ...prev, [previewTpl.id]: true }))}
                        />
                      </div>
                    ) : (
                      <div className="flex aspect-video flex-col items-center justify-center rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-6 text-center">
                        <Film className="h-8 w-8 text-[var(--accent)]" />
                        <div className="mt-2 text-sm font-semibold text-[var(--text-primary)]">{previewTpl.sample_title || previewTpl.name}</div>
                      </div>
                    )}
                    <div className="flex flex-wrap justify-center gap-2">
                      {points.map((pt, idx) => (
                        <div key={`${pt.heading}-${idx}`} className="rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-1.5 text-left text-xs">
                          <div className="font-medium text-[var(--accent)]">{pt.heading}</div>
                          {pt.bullets.length > 0 && (
                            <div className="mt-0.5 text-[11px] text-[var(--text-secondary)]">{pt.bullets.join(' · ')}</div>
                          )}
                        </div>
                      ))}
                    </div>
                  </div>
                );
              })()}
              <div className="mt-4 flex justify-end gap-2">
                <button type="button" onClick={() => setPreviewTpl(null)} className="rounded-xl border border-[var(--border-subtle)] px-4 py-2 text-xs font-medium text-[var(--text-secondary)]">关闭</button>
                <button type="button" onClick={() => { onUseTemplate(previewTpl); setPreviewTpl(null); }} className="rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-semibold text-[var(--accent-fg)]">立即使用此模板剪辑</button>
              </div>
            </div>
          </div>
        </div>
      )}
    </div>
  );
};
