import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Image as ImageIcon, Loader2, RefreshCw, Search, ShieldAlert } from 'lucide-react';
import { api, getAuthToken } from '@/lib/api';
import {
  COSTUME_COLORS_22,
  normalizeFacetArray,
  normalizeGalleryItems,
  POSE_ANGLES_5,
  PORTRAIT_HAIRS_4,
  PORTRAIT_SECTIONS_2,
  type ParsedFacetEntry,
} from '@/pages/character-lib/galleryUtils';
import type { CharacterItem } from '@/pages/character-lib/types';
import { resolveMediaThumbUrl, type PickedLibraryAsset } from './atMentionUtils';

const GALLERY_PAGE_SIZE = 36;

export interface AtMentionGalleryPanelProps {
  kind: 'pose' | 'outfit' | 'portrait';
  onPick: (picked: PickedLibraryAsset) => void;
  onSwitchWorkspace: () => void;
}

/** 六大资产库弹窗内嵌「4,070 参考图库」检索与筛选面板（点击卡片自动落库复用为可用参考资产） */
export const AtMentionGalleryPanel: React.FC<AtMentionGalleryPanelProps> = ({
  kind,
  onPick,
  onSwitchWorkspace,
}) => {
  const [items, setItems] = useState<CharacterItem[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [loading, setLoading] = useState(true);
  const [loadingMore, setLoadingMore] = useState(false);
  const [keyword, setKeyword] = useState('');
  const [debouncedKeyword, setDebouncedKeyword] = useState('');
  const [angleKey, setAngleKey] = useState('front');
  const [primaryFilter, setPrimaryFilter] = useState('全部');
  const [secondaryFilter, setSecondaryFilter] = useState('全部');
  const [colorFilter, setColorFilter] = useState('全部');
  const [rawFacets, setRawFacets] = useState<Record<string, unknown>>({});
  const [galleryDisabled, setGalleryDisabled] = useState(false);
  const [pickingId, setPickingId] = useState<string | null>(null);
  const [pickError, setPickError] = useState<string | null>(null);
  const [brokenIds, setBrokenIds] = useState<Set<string>>(new Set());
  const reqSeqRef = useRef(0);

  useEffect(() => {
    const t = window.setTimeout(() => setDebouncedKeyword(keyword.trim()), 250);
    return () => window.clearTimeout(t);
  }, [keyword]);

  const fetchGallery = useCallback(async (targetPage = 1, append = false) => {
    const seq = ++reqSeqRef.current;
    if (append) setLoadingMore(true);
    else setLoading(true);
    try {
      const gType = kind === 'outfit' ? 'costume' : kind === 'portrait' ? 'face' : 'pose';
      const query: Record<string, string | number | undefined> = {
        type: gType,
        q: debouncedKeyword || undefined,
        page: targetPage,
        page_size: GALLERY_PAGE_SIZE,
      };
      if (kind === 'pose') {
        query.angle = angleKey;
        if (primaryFilter !== '全部') query.category = primaryFilter;
        if (secondaryFilter !== '全部') query.group = secondaryFilter;
      } else if (kind === 'outfit') {
        if (primaryFilter !== '全部') query.category = primaryFilter;
        if (secondaryFilter !== '全部') query.group = secondaryFilter;
        if (colorFilter !== '全部') query.color = colorFilter;
      } else {
        if (primaryFilter !== '全部') query.section = primaryFilter;
        if (secondaryFilter !== '全部') query.hair = secondaryFilter;
      }

      const res = await api.get<Record<string, unknown>>('/api/v1/characters/gallery', { query });
      if (seq !== reqSeqRef.current) return;
      if (res?.enabled === false) {
        setGalleryDisabled(true);
        setItems([]);
        setTotal(0);
        return;
      }
      setGalleryDisabled(false);
      const rawList = Array.isArray(res?.items) ? res.items : [];
      const normalized = normalizeGalleryItems(rawList, kind, angleKey);
      setTotal(Number(res?.total ?? normalized.length));
      setPage(targetPage);
      setRawFacets((res?.facets && typeof res.facets === 'object' ? res.facets : {}) as Record<string, unknown>);
      setItems((prev) => {
        if (!append) return normalized;
        const seen = new Set(prev.map((x) => x.id));
        return [...prev, ...normalized.filter((x) => !seen.has(x.id))];
      });
    } catch {
      if (seq === reqSeqRef.current && !append) {
        setItems([]);
        setTotal(0);
      }
    } finally {
      if (seq === reqSeqRef.current) {
        setLoading(false);
        setLoadingMore(false);
      }
    }
  }, [kind, angleKey, primaryFilter, secondaryFilter, colorFilter, debouncedKeyword]);

  useEffect(() => {
    void fetchGallery(1, false);
  }, [fetchGallery]);

  const primaryOptions = useMemo<ParsedFacetEntry[]>(() => {
    if (kind === 'pose') return normalizeFacetArray(rawFacets.pose_categories || rawFacets.categories, '全部动作');
    if (kind === 'outfit') return normalizeFacetArray(rawFacets.costume_categories || rawFacets.categories, '全部季节');
    const sec = normalizeFacetArray(rawFacets.face_sections || rawFacets.sections, '全部分区');
    return sec.length > 1 ? sec : PORTRAIT_SECTIONS_2;
  }, [kind, rawFacets]);

  const secondaryOptions = useMemo<ParsedFacetEntry[]>(() => {
    if (kind === 'pose') return normalizeFacetArray(rawFacets.pose_series, '全部系列');
    if (kind === 'outfit') return normalizeFacetArray(rawFacets.costume_groups || rawFacets.groups, '全部部位');
    if (kind === 'portrait') {
      const hairs = normalizeFacetArray(rawFacets.face_hairs || rawFacets.hairs, '全部发型');
      return hairs.length > 1 ? hairs : PORTRAIT_HAIRS_4;
    }
    return [];
  }, [kind, rawFacets]);

  const colorOptions = useMemo<ParsedFacetEntry[]>(() => {
    if (kind !== 'outfit') return [];
    const fromFacets = normalizeFacetArray(rawFacets.costume_colors || rawFacets.colors, '全部').slice(1);
    return fromFacets.length > 0 ? fromFacets : COSTUME_COLORS_22.map((c) => ({ key: c.key, label: c.label }));
  }, [kind, rawFacets]);

  const hasMore = items.length < total;

  const handlePickItem = async (item: CharacterItem) => {
    if (pickingId) return;
    setPickingId(item.id);
    setPickError(null);
    const angle = kind === 'pose' ? angleKey : 'reference';
    const angleLabel =
      kind === 'pose' ? POSE_ANGLES_5.find((a) => a.key === angleKey)?.label || item.view_angle || '' : '';
    try {
      const saved = await api.post<{ asset_id?: string; id?: string }>('/api/v1/characters/gallery/save', {
        id: item.id,
        angle,
        save_as_asset: true,
      });
      const assetId = String(saved?.asset_id || saved?.id || '').trim();
      if (!assetId) {
        throw new Error('参考图入库未返回有效资产 ID');
      }
      const token = getAuthToken();
      const rawUrl = `/api/v1/assets/${encodeURIComponent(assetId)}/download?inline=1`;
      const fullUrl = token ? `${rawUrl}&token=${encodeURIComponent(token)}` : rawUrl;
      const thumbUrl = resolveMediaThumbUrl(`${rawUrl}&thumb=1`);
      onPick({
        library: kind,
        id: assetId,
        assetId,
        type: 'character',
        kind: 'image',
        label: kind === 'pose' && angleLabel ? `${item.name} · ${angleLabel}` : item.name,
        subtitle: [item.view_angle, item.category, item.group, item.color_tone, item.hairstyle]
          .filter(Boolean)
          .join(' · '),
        thumbnailUrl: thumbUrl,
        url: fullUrl,
        prompt: item.promptZh,
      });
    } catch (err) {
      setPickError(err instanceof Error ? err.message : '引入参考图失败，请稍后重试');
    } finally {
      setPickingId(null);
    }
  };

  const pillCls = (active: boolean) =>
    `inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-[11px] font-medium transition-colors ${
      active
        ? 'bg-[var(--accent)] text-[var(--accent-fg)]'
        : 'bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
    }`;

  if (galleryDisabled) {
    return (
      <div className="flex flex-col items-center justify-center gap-3 rounded-xl border border-dashed border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-4 py-12 text-center text-xs text-[var(--text-muted)]">
        <ShieldAlert className="h-6 w-6 text-[var(--status-warn)]" />
        <p>管理员已关闭「4,070 参考图库」公共展示开关，请切换至工作空间资产。</p>
        <button
          type="button"
          onClick={onSwitchWorkspace}
          className="rounded-lg bg-[var(--accent)] px-3 py-1.5 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
        >
          切换至工作空间 / 私有资产
        </button>
      </div>
    );
  }

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-2.5">
      {/* 搜索框与筛选条 */}
      <div className="shrink-0 space-y-2">
        <div className="flex flex-wrap items-center gap-2">
          <div className="relative min-w-[200px] flex-1">
            <Search className="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-[var(--text-muted)]" />
            <input
              type="text"
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              placeholder="按名称、编码、标签或提示词检索 4,070 图库..."
              className="studio-input w-full rounded-lg py-1.5 pl-8 pr-3 text-xs"
            />
          </div>
          <button
            type="button"
            onClick={() => void fetchGallery(1, false)}
            className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-1.5 text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
            title="刷新"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
          </button>
          {total > 0 && (
            <span className="font-mono text-[11px] text-[var(--text-muted)]">
              {items.length}/{total}
            </span>
          )}
        </div>

        {kind === 'pose' && (
          <div className="flex flex-wrap items-center gap-1">
            <span className="mr-1 text-[11px] text-[var(--text-muted)]">视角：</span>
            {POSE_ANGLES_5.map((a) => (
              <button key={a.key} type="button" onClick={() => setAngleKey(a.key)} className={pillCls(angleKey === a.key)}>
                {a.label}
              </button>
            ))}
          </div>
        )}

        {kind === 'pose' && secondaryOptions.length > 1 && (
          <div className="flex flex-wrap items-center gap-1">
            <span className="mr-1 text-[11px] text-[var(--text-muted)]">系列：</span>
            {secondaryOptions.map((opt) => (
              <button
                key={opt.key}
                type="button"
                onClick={() => {
                  setSecondaryFilter(opt.key);
                  setPrimaryFilter('全部');
                }}
                className={pillCls(secondaryFilter === opt.key)}
              >
                <span>{opt.label}</span>
                {opt.count !== undefined && <span className="font-mono text-[10px] opacity-70">{opt.count}</span>}
              </button>
            ))}
          </div>
        )}

        <div className="flex flex-wrap items-center gap-1">
          <span className="mr-1 text-[11px] text-[var(--text-muted)]">
            {kind === 'pose' ? '动作：' : kind === 'outfit' ? '季节：' : '分区：'}
          </span>
          {primaryOptions.map((opt) => (
            <button key={opt.key} type="button" onClick={() => setPrimaryFilter(opt.key)} className={pillCls(primaryFilter === opt.key)}>
              <span>{opt.label}</span>
              {opt.count !== undefined && <span className="font-mono text-[10px] opacity-70">{opt.count}</span>}
            </button>
          ))}
        </div>

        {kind === 'outfit' && (
          <div className="flex flex-wrap items-center gap-2">
            {secondaryOptions.length > 1 && (
              <div className="flex flex-wrap items-center gap-1">
                <span className="text-[11px] text-[var(--text-muted)]">部位：</span>
                <select
                  aria-label="筛选服饰部位"
                  value={secondaryFilter}
                  onChange={(e) => setSecondaryFilter(e.target.value)}
                  className="studio-input rounded-lg px-2 py-1 text-[11px]"
                >
                  {secondaryOptions.map((g) => (
                    <option key={g.key} value={g.key}>
                      {g.count !== undefined ? `${g.label} (${g.count})` : g.label}
                    </option>
                  ))}
                </select>
              </div>
            )}
            <div className="flex items-center gap-1">
              <span className="text-[11px] text-[var(--text-muted)]">色系：</span>
              <select
                aria-label="筛选服饰色系"
                value={colorFilter}
                onChange={(e) => setColorFilter(e.target.value)}
                className="studio-input rounded-lg px-2 py-1 text-[11px]"
              >
                <option value="全部">全部色系</option>
                {colorOptions.map((c) => (
                  <option key={c.key} value={c.key}>
                    {c.label}
                  </option>
                ))}
              </select>
            </div>
          </div>
        )}

        {kind === 'portrait' && secondaryOptions.length > 1 && (
          <div className="flex flex-wrap items-center gap-1">
            <span className="mr-1 text-[11px] text-[var(--text-muted)]">发型：</span>
            {secondaryOptions.map((h) => (
              <button key={h.key} type="button" onClick={() => setSecondaryFilter(h.key)} className={pillCls(secondaryFilter === h.key)}>
                <span>{h.label}</span>
                {h.count !== undefined && <span className="font-mono text-[10px] opacity-70">{h.count}</span>}
              </button>
            ))}
          </div>
        )}

        {pickError && (
          <div className="rounded-lg border border-[var(--status-err)] bg-[var(--status-err-soft)] px-2.5 py-1.5 text-xs text-[var(--status-err)]">
            {pickError}
          </div>
        )}
      </div>

      <div
        onScroll={(e) => {
          if (!hasMore || loading || loadingMore) return;
          const el = e.currentTarget;
          if (el.scrollHeight - el.scrollTop - el.clientHeight <= 120) {
            void fetchGallery(page + 1, true);
          }
        }}
        className="min-h-0 flex-1 overflow-y-auto pr-0.5"
      >
        {loading ? (
          <div className="flex items-center justify-center py-12 text-xs text-[var(--text-muted)]">
            <Loader2 className="mr-2 h-4 w-4 animate-spin text-[var(--accent)]" /> 正在检索 4,070 参考图库...
          </div>
        ) : items.length === 0 ? (
          <div className="py-12 text-center text-xs text-[var(--text-muted)]">暂无匹配的参考图条目</div>
        ) : (
          <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-3 md:grid-cols-4">
            {items.map((item) => {
              const previewSrc = item.thumbUrl || item.imageUrl;
              const failed = brokenIds.has(item.id);
              const isPicking = pickingId === item.id;
              const badge = item.view_angle || item.color_tone || item.hairstyle || item.category;
              return (
                <button
                  key={`${item.id}-${angleKey}`}
                  type="button"
                  disabled={Boolean(pickingId)}
                  onClick={() => void handlePickItem(item)}
                  className="group relative flex flex-col overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-left transition-all hover:border-[var(--accent)] disabled:cursor-wait"
                >
                  <div className="relative aspect-square w-full overflow-hidden bg-[var(--bg-input)]">
                    {previewSrc && !failed ? (
                      <img
                        src={previewSrc}
                        alt={item.name}
                        loading="lazy"
                        onError={() => setBrokenIds((prev) => new Set(prev).add(item.id))}
                        className="h-full w-full object-cover transition-transform group-hover:scale-105"
                      />
                    ) : (
                      <div className="flex h-full w-full items-center justify-center text-[var(--text-muted)]">
                        <ImageIcon className="h-6 w-6 opacity-60" />
                      </div>
                    )}
                    {badge && (
                      <span className="absolute bottom-1 left-1 rounded bg-[var(--bg-overlay)] px-1.5 py-0.5 font-mono text-[9px] text-[var(--accent-fg)]">
                        {badge}
                      </span>
                    )}
                    {isPicking && (
                      <div className="absolute inset-0 flex flex-col items-center justify-center gap-1 bg-[var(--bg-overlay)] text-[11px] font-medium text-[var(--accent-fg)]">
                        <Loader2 className="h-4 w-4 animate-spin" />
                        <span>引入中...</span>
                      </div>
                    )}
                  </div>
                  <div className="p-2">
                    <div className="truncate text-xs font-medium text-[var(--text-primary)]">{item.name}</div>
                    {item.category && (
                      <div className="mt-0.5 truncate text-[10px] text-[var(--text-muted)]">{item.category}</div>
                    )}
                  </div>
                </button>
              );
            })}
            <div className="col-span-full flex items-center justify-center py-2 text-[11px] text-[var(--text-muted)]">
              {loadingMore ? (
                <span className="inline-flex items-center gap-1.5">
                  <Loader2 className="h-3.5 w-3.5 animate-spin text-[var(--accent)]" /> 正在加载更多...
                </span>
              ) : hasMore ? (
                <button
                  type="button"
                  onClick={() => void fetchGallery(page + 1, true)}
                  className="rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-1 text-xs font-medium text-[var(--accent)] hover:opacity-90"
                >
                  加载更多（已显示 {items.length} / 共 {total} 项）
                </button>
              ) : (
                <span>已显示全部 {total || items.length} 项</span>
              )}
            </div>
          </div>
        )}
      </div>
    </div>
  );
};
