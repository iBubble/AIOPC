import React, { useEffect, useMemo, useRef, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { ExternalLink, Film, Maximize2, Pause, Play, Search, Sparkles } from 'lucide-react';
import { SplitScrollGrid, SplitScrollPane } from '@/components/common/SplitScrollLayout';
import { toThumbnailUrl } from '@/lib/mediaUrl';
import {
  GALLERY_GROUPS,
  mergeTalkingCatalog,
  normalizeTalkingTemplateId,
  readStoredPreviewVariant,
  resolveGalleryUseTemplateId,
  resolvePreviewMedia,
  saveStoredPreviewVariant,
  TALKING_FAMILY_FILTERS,
  TALKING_FAMILY_LABELS,
} from './constants';
import type { GalleryGroupId, TalkingPreviewVariant, TalkingTemplate } from './types';

interface SampleVideoPlayerProps {
  videoUrl: string;
  posterUrl: string;
  title: string;
}

function formatClock(sec: number): string {
  if (!Number.isFinite(sec) || sec < 0) return '0:00';
  const total = Math.floor(sec);
  return `${Math.floor(total / 60)}:${String(total % 60).padStart(2, '0')}`;
}

export const SampleVideoPlayer: React.FC<SampleVideoPlayerProps> = ({ videoUrl, posterUrl, title }) => {
  const videoRef = useRef<HTMLVideoElement | null>(null);
  const [playing, setPlaying] = useState(false);
  const [currentTime, setCurrentTime] = useState(0);
  const [duration, setDuration] = useState(0);

  useEffect(() => {
    setPlaying(false);
    setCurrentTime(0);
    setDuration(0);
  }, [videoUrl]);

  const togglePlay = () => {
    const el = videoRef.current;
    if (!el) return;
    if (el.paused) {
      el.play().catch(() => undefined);
    } else {
      el.pause();
    }
  };

  const handleSeek = (e: React.ChangeEvent<HTMLInputElement>) => {
    const el = videoRef.current;
    const val = Number(e.target.value);
    if (!el || !Number.isFinite(val)) return;
    el.currentTime = val;
    setCurrentTime(val);
  };

  const handleFullscreen = () => {
    const el = videoRef.current;
    if (!el) return;
    if (document.fullscreenElement) {
      void document.exitFullscreen().catch(() => undefined);
    } else {
      void el.requestFullscreen?.().catch(() => undefined);
    }
  };

  if (!videoUrl) {
    return (
      <div className="flex aspect-video w-full flex-col items-center justify-center rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-6 text-center">
        <Film className="h-8 w-8 text-[var(--accent)]" />
        <span className="mt-2 text-xs text-[var(--text-muted)]">{title} · 暂无样片视频</span>
      </div>
    );
  }

  return (
    <div className="space-y-2">
      <div className="overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)]">
        <video
          ref={videoRef}
          key={videoUrl}
          src={videoUrl}
          poster={posterUrl || undefined}
          controls
          playsInline
          preload="metadata"
          aria-label={`${title}示范视频`}
          onPlay={() => setPlaying(true)}
          onPause={() => setPlaying(false)}
          onEnded={() => setPlaying(false)}
          onLoadedMetadata={(e) => setDuration(e.currentTarget.duration || 0)}
          onTimeUpdate={(e) => setCurrentTime(e.currentTarget.currentTime || 0)}
          className="aspect-video max-h-[380px] w-full bg-[var(--bg-input)] object-contain"
        />
      </div>
      <div className="flex items-center gap-2.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs">
        <button
          type="button"
          onClick={togglePlay}
          aria-label={playing ? '暂停样片' : '播放样片'}
          className="inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-[var(--accent-soft)] text-[var(--accent)] hover:bg-[var(--accent)] hover:text-[var(--accent-fg)] transition-colors"
        >
          {playing ? <Pause className="h-3.5 w-3.5" /> : <Play className="h-3.5 w-3.5" />}
        </button>
        <input
          type="range"
          min={0}
          max={duration > 0 ? duration : 1}
          step={0.05}
          value={Math.min(currentTime, duration > 0 ? duration : 1)}
          onChange={handleSeek}
          aria-label="样片播放进度"
          className="h-1.5 min-w-0 flex-1 cursor-pointer accent-[var(--accent)]"
        />
        <span className="shrink-0 font-mono text-[11px] text-[var(--text-muted)]">
          {formatClock(currentTime)} / {formatClock(duration)}
        </span>
        <button
          type="button"
          onClick={handleFullscreen}
          aria-label="全屏播放样片"
          title="全屏预览"
          className="inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-secondary)] hover:border-[var(--accent)] hover:text-[var(--accent)] transition-colors"
        >
          <Maximize2 className="h-3.5 w-3.5" />
        </button>
      </div>
    </div>
  );
};
interface TalkingTemplateShowcaseProps {
  templates: TalkingTemplate[];
  selectedId: string;
  onSelect: (tpl: TalkingTemplate) => void;
  variant: TalkingPreviewVariant;
  onVariantChange: (v: TalkingPreviewVariant) => void;
  onUseTemplate?: (tpl: TalkingTemplate) => void;
  onJumpGallery?: (tpl: TalkingTemplate) => void;
  keyword?: string;
  splitMode?: 'viewport' | 'section';
}

export const TalkingTemplateShowcase: React.FC<TalkingTemplateShowcaseProps> = ({
  templates,
  selectedId,
  onSelect,
  variant,
  onVariantChange,
  onUseTemplate,
  onJumpGallery,
  keyword = '',
  splitMode = 'section',
}) => {
  const [familyFilter, setFamilyFilter] = useState<string>('all');
  const [brokenCovers, setBrokenCovers] = useState<Record<string, boolean>>({});

  const normalizedId = normalizeTalkingTemplateId(selectedId);
  const activeTpl = templates.find((t) => t.id === normalizedId) ?? templates[0];
  const isTranslate = activeTpl?.id === 'translate-zh';
  const activeMedia = activeTpl ? resolvePreviewMedia(activeTpl, variant) : { videoUrl: '', posterUrl: '', thumbUrl: '', isTalking19: true };

  const visibleList = useMemo(() => {
    const q = keyword.trim().toLowerCase();
    return templates.filter((t) => {
      if (familyFilter !== 'all' && t.family !== familyFilter) return false;
      if (!q) return true;
      return `${t.id} ${t.name} ${t.description} ${(t.tags ?? []).join(' ')}`.toLowerCase().includes(q);
    });
  }, [templates, familyFilter, keyword]);

  if (!activeTpl) return null;

  return (
    <section aria-label="真人口播模板案例" className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-1.5">
          {TALKING_FAMILY_FILTERS.map((f) => {
            const active = familyFilter === f.id;
            return (
              <button
                key={f.id}
                type="button"
                onClick={() => setFamilyFilter(f.id)}
                className={`rounded-lg px-2.5 py-1 text-[11px] font-medium transition-colors ${
                  active
                    ? 'bg-[var(--accent-soft)] text-[var(--accent)] border border-[var(--accent-border)]'
                    : 'border border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                }`}
              >
                {f.label}
              </button>
            );
          })}
        </div>

        <div
          role="group"
          aria-label="案例素材"
          className="inline-flex rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-1 text-xs"
        >
          <button
            type="button"
            aria-pressed={variant === 'a'}
            onClick={() => onVariantChange('a')}
            className={`rounded-lg px-3 py-1 font-medium transition-colors ${
              variant === 'a'
                ? 'bg-[var(--accent)] text-[var(--accent-fg)]'
                : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
            }`}
          >
            {isTranslate ? '英语口播 · 片段一' : '口播一 · 竖幅原片'}
          </button>
          <button
            type="button"
            aria-pressed={variant === 'b'}
            onClick={() => onVariantChange('b')}
            className={`rounded-lg px-3 py-1 font-medium transition-colors ${
              variant === 'b'
                ? 'bg-[var(--accent)] text-[var(--accent-fg)]'
                : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
            }`}
          >
            {isTranslate ? '英语口播 · 片段二' : '口播二 · 横幅原片'}
          </button>
        </div>
      </div>

      <SplitScrollGrid mode={splitMode} breakpoint="lg" gap="5">
        <SplitScrollPane className="space-y-3 lg:col-span-6">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex flex-wrap items-center gap-2">
              <strong className="text-base font-semibold text-[var(--text-primary)]">{activeTpl.name}</strong>
              <span className="rounded-full border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2 py-0.5 text-[11px] font-medium text-[var(--accent)]">
                {TALKING_FAMILY_LABELS[activeTpl.family || ''] || '真人口播'}
              </span>
              {activeTpl.supports_rmbg && (
                <span className="inline-flex items-center gap-1 rounded-full bg-[var(--status-ok-soft)] px-2 py-0.5 text-[11px] font-medium text-[var(--status-ok)]">
                  <Sparkles className="h-3 w-3" />RMBG 景深压字
                </span>
              )}
            </div>
            <span className="font-mono text-[11px] text-[var(--text-muted)]">{activeTpl.id}</span>
          </div>

          <SampleVideoPlayer videoUrl={activeMedia.videoUrl} posterUrl={activeMedia.posterUrl} title={activeTpl.name} />

          <p className="text-xs leading-relaxed text-[var(--text-secondary)]">{activeTpl.description}</p>

          {onUseTemplate && (
            <button
              type="button"
              onClick={() => onUseTemplate(activeTpl)}
              className="inline-flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--accent)] px-4 py-2.5 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] transition-colors"
            >
              <Sparkles className="h-4 w-4" />
              <span>使用此模板剪辑</span>
            </button>
          )}
          {!onUseTemplate && onJumpGallery && (
            <button
              type="button"
              onClick={() => onJumpGallery(activeTpl)}
              className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-2 text-xs font-medium text-[var(--text-secondary)] hover:border-[var(--accent)] hover:text-[var(--accent)] transition-colors"
            >
              <ExternalLink className="h-3.5 w-3.5" />
              <span>在「模板样片」大屏对比全部 19+51 套样式</span>
            </button>
          )}
        </SplitScrollPane>

        <SplitScrollPane className="lg:col-span-6">
          {visibleList.length === 0 ? (
            <div className="flex h-48 items-center justify-center rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] text-xs text-[var(--text-muted)]">
              暂无匹配的口播模板，请调整筛选条件
            </div>
          ) : (
            <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-4">
              {visibleList.map((tpl) => {
                const selected = tpl.id === activeTpl.id;
                const media = resolvePreviewMedia(tpl, variant);
                const coverSrc = toThumbnailUrl(media.thumbUrl) || media.thumbUrl;
                const broken = !coverSrc || brokenCovers[`${tpl.id}:${variant}`];
                return (
                  <button
                    key={tpl.id}
                    type="button"
                    aria-pressed={selected}
                    onClick={() => onSelect(tpl)}
                    className={`group flex flex-col overflow-hidden rounded-xl border p-2 text-left transition-all ${
                      selected
                        ? 'border-[var(--accent)] bg-[var(--accent-soft)] ring-1 ring-[var(--accent-border)]'
                        : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] hover:border-[var(--border-strong)]'
                    }`}
                  >
                    <div className="relative aspect-video w-full overflow-hidden rounded-lg bg-[var(--bg-input)]">
                      {!broken ? (
                        <img
                          src={coverSrc}
                          alt={tpl.name}
                          loading="lazy"
                          onError={() => setBrokenCovers((prev) => ({ ...prev, [`${tpl.id}:${variant}`]: true }))}
                          className="h-full w-full object-contain transition-transform duration-200 group-hover:scale-[1.03]"
                        />
                      ) : (
                        <div className="flex h-full items-center justify-center text-[10px] text-[var(--text-muted)]">
                          {tpl.name}
                        </div>
                      )}
                      {tpl.supports_rmbg && (
                        <span className="absolute right-1 top-1 rounded bg-[var(--accent)] px-1 py-0.5 text-[9px] font-medium text-[var(--accent-fg)]">
                          RMBG
                        </span>
                      )}
                    </div>
                    <strong className="mt-2 truncate text-xs font-semibold text-[var(--text-primary)]">{tpl.name}</strong>
                    <span className="mt-0.5 truncate text-[10px] text-[var(--text-muted)]">
                      {TALKING_FAMILY_LABELS[tpl.family || ''] || tpl.id}
                    </span>
                  </button>
                );
              })}
            </div>
          )}
        </SplitScrollPane>
      </SplitScrollGrid>
    </section>
  );
};
interface TemplateGalleryTabProps {
  templates: TalkingTemplate[];
  selectedTemplateId: string;
  onUseTemplate: (tpl: TalkingTemplate) => void;
}

export const TemplateGalleryTab: React.FC<TemplateGalleryTabProps> = ({
  templates,
  selectedTemplateId,
  onUseTemplate,
}) => {
  const [searchParams] = useSearchParams();
  const { core19, gallery51, extraTemplates } = useMemo(() => mergeTalkingCatalog(templates), [templates]);

  const [group, setGroup] = useState<GalleryGroupId>('live_talking');
  const [variant, setVariant] = useState<TalkingPreviewVariant>(() => readStoredPreviewVariant());
  const [talkingId, setTalkingId] = useState<string>(() => normalizeTalkingTemplateId(selectedTemplateId));
  const [galleryId, setGalleryId] = useState<string>('glass-orbit-presenter@1.0.0');
  const [keyword, setKeyword] = useState('');
  const [brokenGalleryCovers, setBrokenGalleryCovers] = useState<Record<string, boolean>>({});

  const lastSyncRef = useRef<string>('');

  useEffect(() => {
    const paramVariant = searchParams.get('variant');
    if (paramVariant === 'a' || paramVariant === 'b') {
      setVariant(paramVariant);
      saveStoredPreviewVariant(paramVariant);
    }
    const rawTarget = searchParams.get('template') || searchParams.get('tpl') || selectedTemplateId;
    const syncKey = `${searchParams.toString()}|${selectedTemplateId}`;
    if (!rawTarget || lastSyncRef.current === syncKey) return;
    const norm = normalizeTalkingTemplateId(rawTarget);
    if (core19.some((t) => t.id === norm)) {
      lastSyncRef.current = syncKey;
      setTalkingId(norm);
      if (searchParams.get('group') !== 'full_motion' && searchParams.get('group') !== 'candidate_motion') {
        setGroup('live_talking');
      }
      return;
    }
    const inGallery = gallery51.find((t) => t.id === rawTarget);
    if (inGallery) {
      lastSyncRef.current = syncKey;
      setGalleryId(inGallery.id);
      if (inGallery.category === 'full_motion' || inGallery.category === 'basic_pack' || inGallery.category === 'candidate_motion') {
        setGroup(inGallery.category);
      }
      return;
    }
    const inExtra = extraTemplates.find((t) => t.id === rawTarget || t.code === rawTarget);
    if (inExtra) {
      lastSyncRef.current = syncKey;
      setGalleryId(inExtra.id);
      setGroup('custom');
    }
  }, [searchParams, selectedTemplateId, core19, gallery51, extraTemplates]);

  const handleVariantChange = (next: TalkingPreviewVariant) => {
    setVariant(next);
    saveStoredPreviewVariant(next);
  };

  const groupItems = useMemo(() => {
    const q = keyword.trim().toLowerCase();
    const list = group === 'custom' ? extraTemplates : gallery51.filter((t) => t.category === group);
    if (!q) return list;
    return list.filter((t) => `${t.id} ${t.name} ${t.description}`.toLowerCase().includes(q));
  }, [group, gallery51, extraTemplates, keyword]);

  const activeGalleryItem = groupItems.find((t) => t.id === galleryId) ?? groupItems[0] ?? gallery51[0];
  const activeGalleryMedia = activeGalleryItem ? resolvePreviewMedia(activeGalleryItem, variant) : { videoUrl: '', posterUrl: '', thumbUrl: '', isTalking19: false };

  const allGroups = useMemo(() => {
    const base = [...GALLERY_GROUPS];
    if (extraTemplates.length > 0) {
      base.push({ id: 'custom', label: '扩展模板', hint: `${extraTemplates.length} 套` });
    }
    return base;
  }, [extraTemplates.length]);

  const triggerUse = (tpl: TalkingTemplate) => {
    saveStoredPreviewVariant(variant);
    const mappedId = resolveGalleryUseTemplateId(tpl);
    const mappedTpl = core19.find((t) => t.id === mappedId) ?? tpl;
    onUseTemplate({ ...mappedTpl, id: mappedId });
  };

  return (
    <div className="space-y-4">
      <div className="studio-card flex flex-wrap items-center justify-between gap-3 rounded-2xl p-4">
        <div role="group" aria-label="模板分类" className="flex flex-wrap items-center gap-1.5">
          {allGroups.map((g) => {
            const active = group === g.id;
            return (
              <button
                key={g.id}
                type="button"
                aria-pressed={active}
                onClick={() => {
                  setGroup(g.id);
                  if (g.id !== 'live_talking') {
                    const first = g.id === 'custom' ? extraTemplates[0] : gallery51.find((item) => item.category === g.id);
                    if (first) setGalleryId(first.id);
                  }
                }}
                className={`inline-flex items-center gap-1.5 rounded-xl px-3 py-1.5 text-xs font-medium transition-colors ${
                  active
                    ? 'bg-[var(--accent)] text-[var(--accent-fg)]'
                    : 'border border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                }`}
              >
                <span>{g.label}</span>
                <span className={`font-mono text-[10px] ${active ? 'opacity-90' : 'text-[var(--text-muted)]'}`}>{g.hint}</span>
              </button>
            );
          })}
        </div>

        <div className="relative">
          <Search className="pointer-events-none absolute left-2.5 top-2 h-3.5 w-3.5 text-[var(--text-muted)]" />
          <input
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            placeholder="检索 19 套口播 / 51 套动效..."
            className="studio-input w-56 rounded-xl py-1.5 pl-8 pr-3 text-xs"
          />
        </div>
      </div>

      <div className="studio-card rounded-2xl p-5">
        {group === 'live_talking' ? (
          <TalkingTemplateShowcase
            templates={core19}
            selectedId={talkingId}
            onSelect={(tpl) => setTalkingId(tpl.id)}
            variant={variant}
            onVariantChange={handleVariantChange}
            onUseTemplate={triggerUse}
            keyword={keyword}
            splitMode="viewport"
          />
        ) : (
          <SplitScrollGrid mode="viewport" breakpoint="lg" gap="5">
            <SplitScrollPane className="space-y-3 lg:col-span-6">
              {activeGalleryItem ? (
                <>
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <strong className="text-base font-semibold text-[var(--text-primary)]">{activeGalleryItem.name}</strong>
                    <span className="font-mono text-[11px] text-[var(--text-muted)]">{activeGalleryItem.id}</span>
                  </div>
                  <SampleVideoPlayer
                    videoUrl={activeGalleryMedia.videoUrl}
                    posterUrl={activeGalleryMedia.posterUrl}
                    title={activeGalleryItem.name}
                  />
                  <p className="text-xs leading-relaxed text-[var(--text-secondary)]">
                    {activeGalleryItem.note || activeGalleryItem.description}
                  </p>
                  <button
                    type="button"
                    onClick={() => triggerUse(activeGalleryItem)}
                    className="inline-flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--accent)] px-4 py-2.5 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] transition-colors"
                  >
                    <Sparkles className="h-4 w-4" />
                    <span>使用此模板剪辑</span>
                  </button>
                </>
              ) : (
                <div className="flex h-48 items-center justify-center text-xs text-[var(--text-muted)]">暂无匹配样片</div>
              )}
            </SplitScrollPane>

            <SplitScrollPane className="lg:col-span-6">
              {groupItems.length === 0 ? (
                <div className="flex h-48 items-center justify-center rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] text-xs text-[var(--text-muted)]">
                  暂无匹配模板，请换个关键词试试
                </div>
              ) : (
                <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-4">
                  {groupItems.map((tpl) => {
                    const selected = activeGalleryItem?.id === tpl.id;
                    const media = resolvePreviewMedia(tpl, variant);
                    const coverSrc = toThumbnailUrl(media.thumbUrl) || media.thumbUrl;
                    const broken = !coverSrc || brokenGalleryCovers[tpl.id];
                    return (
                      <button
                        key={tpl.id}
                        type="button"
                        aria-pressed={selected}
                        onClick={() => setGalleryId(tpl.id)}
                        className={`group flex flex-col overflow-hidden rounded-xl border p-2 text-left transition-all ${
                          selected
                            ? 'border-[var(--accent)] bg-[var(--accent-soft)] ring-1 ring-[var(--accent-border)]'
                            : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] hover:border-[var(--border-strong)]'
                        }`}
                      >
                        <div className="relative aspect-video w-full overflow-hidden rounded-lg bg-[var(--bg-input)]">
                          {!broken ? (
                            <img
                              src={coverSrc}
                              alt={tpl.name}
                              loading="lazy"
                              onError={() => setBrokenGalleryCovers((prev) => ({ ...prev, [tpl.id]: true }))}
                              className="h-full w-full object-contain transition-transform duration-200 group-hover:scale-[1.03]"
                            />
                          ) : (
                            <div className="flex h-full items-center justify-center text-[10px] text-[var(--text-muted)]">{tpl.name}</div>
                          )}
                        </div>
                        <strong className="mt-2 truncate text-xs font-semibold text-[var(--text-primary)]">{tpl.name}</strong>
                        <small className="mt-0.5 truncate font-mono text-[10px] text-[var(--text-muted)]">{tpl.id}</small>
                      </button>
                    );
                  })}
                </div>
              )}
            </SplitScrollPane>
          </SplitScrollGrid>
        )}
      </div>
    </div>
  );
};
