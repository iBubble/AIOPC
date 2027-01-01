import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { ChevronLeft, ChevronRight, Loader2, ShieldAlert } from 'lucide-react';
import { useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import { CharacterCard } from './CharacterCard';
import { CharacterDetailModal } from './CharacterDetailModal';
import { CharacterFilterBar, type FacetOption } from './CharacterFilterBar';
import { CreateCharacterModal } from './CreateCharacterModal';
import {
  buildGalleryProxyUrl,
  COSTUME_COLORS_22,
  normalizeFacetArray,
  normalizeGalleryItems,
  PORTRAIT_HAIRS_4,
  PORTRAIT_SECTIONS_2,
} from './galleryUtils';
import { normalizeCharacters, type CharacterItem, type CharacterKind } from './types';

interface CharacterCatalogViewProps {
  kind: CharacterKind;
}

const PAGE_SIZE = 24;

function mapKindToGalleryType(kind: CharacterKind): 'pose' | 'costume' | 'face' {
  if (kind === 'outfit') return 'costume';
  if (kind === 'portrait') return 'face';
  return 'pose';
}

export const CharacterCatalogView: React.FC<CharacterCatalogViewProps> = ({ kind }) => {
  const navigate = useNavigate();
  const [sourceMode, setSourceMode] = useState<'gallery' | 'workspace'>('gallery');
  const [items, setItems] = useState<CharacterItem[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [rawFacets, setRawFacets] = useState<Record<string, unknown>>({});
  const [galleryDisabled, setGalleryDisabled] = useState(false);
  const [loading, setLoading] = useState(true);
  const [keyword, setKeyword] = useState('');
  const [angleKey, setAngleKey] = useState('front');
  const [primaryFilter, setPrimaryFilter] = useState('全部');
  const [secondaryFilter, setSecondaryFilter] = useState('全部');
  const [colorFilter, setColorFilter] = useState('全部');
  const [genderFilter, setGenderFilter] = useState('全部');
  const [previewItem, setPreviewItem] = useState<CharacterItem | null>(null);
  const [createOpen, setCreateOpen] = useState(false);

  useEffect(() => {
    setPrimaryFilter('全部');
    setSecondaryFilter('全部');
    setColorFilter('全部');
    setGenderFilter('全部');
    setKeyword('');
    setPage(1);
  }, [kind, sourceMode]);

  const loadData = useCallback(async () => {
    setLoading(true);
    setGalleryDisabled(false);
    try {
      if (sourceMode === 'gallery') {
        const gType = mapKindToGalleryType(kind);
        const query: Record<string, string | number | undefined> = {
          type: gType,
          q: keyword.trim() || undefined,
          page,
          page_size: PAGE_SIZE,
        };
        if (kind === 'pose') {
          query.angle = angleKey;
          if (primaryFilter !== '全部') query.category = primaryFilter;
          if (secondaryFilter !== '全部') query.group = secondaryFilter;
        } else if (kind === 'outfit') {
          if (primaryFilter !== '全部') query.category = primaryFilter;
          if (secondaryFilter !== '全部') query.group = secondaryFilter;
          if (colorFilter !== '全部') query.color = colorFilter;
        } else if (kind === 'portrait') {
          if (primaryFilter !== '全部') query.section = primaryFilter;
          if (secondaryFilter !== '全部') query.hair = secondaryFilter;
        }
        const res = await api.get<Record<string, unknown>>('/api/v1/characters/gallery', { query });
        if (res?.enabled === false) {
          setGalleryDisabled(true);
          setItems([]);
          setTotal(0);
        } else {
          const list = Array.isArray(res?.items) ? res.items : [];
          setItems(normalizeGalleryItems(list, kind, angleKey));
          setTotal(Number(res?.total ?? list.length));
          setRawFacets((res?.facets && typeof res.facets === 'object' ? res.facets : {}) as Record<string, unknown>);
        }
      } else {
        const res = await api.get<unknown>('/api/v1/characters', { query: { kind, page_size: 100 } });
        const list = normalizeCharacters(res, kind);
        setItems(list);
        setTotal(list.length);
        const f = res && typeof res === 'object' && 'facets' in (res as Record<string, unknown>)
          ? ((res as { facets?: Record<string, unknown> }).facets ?? {})
          : {};
        setRawFacets(f);
      }
    } catch {
      setItems([]);
      setTotal(0);
    } finally {
      setLoading(false);
    }
  }, [sourceMode, kind, keyword, angleKey, primaryFilter, secondaryFilter, colorFilter, page]);

  useEffect(() => {
    void loadData();
  }, [loadData]);

  useAuthRefresh(() => void loadData());

  const primaryOptions = useMemo<FacetOption[]>(() => {
    if (sourceMode === 'gallery') {
      if (kind === 'pose') return normalizeFacetArray(rawFacets.pose_categories || rawFacets.categories, '全部动作');
      if (kind === 'outfit') return normalizeFacetArray(rawFacets.costume_categories || rawFacets.categories, '全部季节');
      const sec = normalizeFacetArray(rawFacets.face_sections || rawFacets.sections, '全部分区');
      return sec.length > 1 ? sec : PORTRAIT_SECTIONS_2;
    }
    const vals = kind === 'pose' ? rawFacets.view_angles : kind === 'outfit' ? rawFacets.categories : rawFacets.regions;
    return normalizeFacetArray(vals, '全部');
  }, [sourceMode, kind, rawFacets]);

  const secondaryOptions = useMemo<FacetOption[]>(() => {
    if (sourceMode === 'gallery') {
      if (kind === 'pose') return normalizeFacetArray(rawFacets.pose_series, '全部系列');
      if (kind === 'outfit') return normalizeFacetArray(rawFacets.costume_groups || rawFacets.groups, '全部部位');
      if (kind === 'portrait') {
        const hairs = normalizeFacetArray(rawFacets.face_hairs || rawFacets.hairs, '全部发型');
        return hairs.length > 1 ? hairs : PORTRAIT_HAIRS_4;
      }
      return [];
    }
    const vals = kind === 'outfit' ? rawFacets.color_tones : kind === 'portrait' ? rawFacets.hairstyles : [];
    return normalizeFacetArray(vals, '全部');
  }, [sourceMode, kind, rawFacets]);

  const colorOptions = useMemo<FacetOption[]>(() => {
    if (kind !== 'outfit') return [];
    const fromFacets = normalizeFacetArray(rawFacets.costume_colors || rawFacets.colors, '全部').slice(1);
    return fromFacets.length > 0 ? fromFacets : COSTUME_COLORS_22.map((c) => ({ key: c.key, label: c.label }));
  }, [kind, rawFacets]);

  const displayedItems = useMemo(() => {
    if (sourceMode === 'gallery') return items;
    const kw = keyword.trim().toLowerCase();
    return items.filter((it) => {
      if (kw && ![it.name, it.code, it.promptZh, it.category, it.skeletonSummary].join(' ').toLowerCase().includes(kw)) return false;
      if (primaryFilter !== '全部' && !(it.view_angle || it.category || it.region || '').includes(primaryFilter)) return false;
      if (secondaryFilter !== '全部' && !(it.color_tone || it.hairstyle || '').includes(secondaryFilter)) return false;
      if (genderFilter !== '全部' && !(it.gender || '').includes(genderFilter.replace('性', ''))) return false;
      return true;
    });
  }, [sourceMode, items, keyword, primaryFilter, secondaryFilter, genderFilter]);

  const sendHandoff = async (item: CharacterItem, target: 'image' | 'video', chosenAngle?: string, chosenUrl?: string) => {
    const angle = chosenAngle || (kind === 'pose' ? angleKey : 'reference');
    const url = chosenUrl || (item.source === 'gallery' ? buildGalleryProxyUrl(item.id, angle, 'full') : item.imageUrl);
    let savedAssetId = '';
    if (item.source === 'gallery') {
      try {
        const saved = await api.post<{ asset_id?: string; id?: string }>('/api/v1/characters/gallery/save', {
          id: item.id, angle, save_as_asset: true,
        });
        savedAssetId = saved?.asset_id || saved?.id || '';
      } catch {
        // 若接口暂未启用持久化收藏，优雅回退透传代理直链
      }
    }
    const finalId = savedAssetId || item.id;
    const finalUrl = savedAssetId ? `/api/v1/assets/${encodeURIComponent(savedAssetId)}/download?inline=1` : url;
    const refFrameId = savedAssetId || (item.source !== 'gallery' ? item.id : '');
    const characterHandoff = { id: finalId, galleryId: item.id, name: item.name, kind: item.kind, angle, imageUrl: finalUrl, prompt: item.promptZh, source: item.source, nonce: Date.now() };
    if (target === 'image') {
      navigate('/image-gen', { state: { refAsset: { id: finalId, name: item.name, imageUrl: finalUrl, type: 'character', prompt: item.promptZh }, characterHandoff } });
    } else {
      navigate('/video-gen?tab=director-console', {
        state: {
          tab: 'director-console',
          characterHandoff,
          refAsset: { id: finalId, name: item.name, imageUrl: finalUrl, type: 'character', prompt: item.promptZh },
          directorPayload: {
            title: `角色参考·${item.name}`,
            mode: 'i2v',
            segments: [
              {
                duration_sec: 6,
                prompt: item.promptZh || `参考 ${item.name} 的外观与动作特征生成连贯镜头`,
                first_frame_asset_id: refFrameId || undefined,
                first_frame_url: finalUrl,
                reference_asset_ids: refFrameId ? [refFrameId] : undefined,
                referenceAssets: [{ id: refFrameId || finalId, assetId: refFrameId, name: item.name, url: finalUrl }],
              },
            ],
          },
        },
      });
    }
  };

  const handleDelete = async (item: CharacterItem) => {
    await api.delete(`/api/v1/characters/${encodeURIComponent(item.id)}`).catch(() => undefined);
    setItems((prev) => prev.filter((x) => x.id !== item.id));
  };

  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE));

  return (
    <div className="space-y-4">
      <CharacterFilterBar
        kind={kind} sourceMode={sourceMode} onSourceModeChange={setSourceMode}
        keyword={keyword} onKeywordChange={(v) => { setKeyword(v); setPage(1); }}
        angleKey={angleKey} onAngleChange={(v) => { setAngleKey(v); setPage(1); }}
        primaryFilter={primaryFilter} onPrimaryChange={(v) => { setPrimaryFilter(v); setPage(1); }}
        secondaryFilter={secondaryFilter} onSecondaryChange={(v) => { setSecondaryFilter(v); if (kind === 'pose') setPrimaryFilter('全部'); setPage(1); }}
        colorFilter={colorFilter} onColorChange={(v) => { setColorFilter(v); setPage(1); }}
        genderFilter={genderFilter} onGenderChange={(v) => { setGenderFilter(v); setPage(1); }}
        primaryOptions={primaryOptions} secondaryOptions={secondaryOptions} colorOptions={colorOptions}
        onOpenCreate={() => setCreateOpen(true)}
      />

      {galleryDisabled ? (
        <div className="studio-card flex flex-col items-center gap-2 rounded-2xl py-12 text-center text-xs text-[var(--text-secondary)]">
          <ShieldAlert className="h-6 w-6 text-[var(--status-warn)]" />
          <p>管理员已关闭「4,070 参考图库」公共展示开关，可切换至「工作空间 / 私有资产」查看或新增自有参考。</p>
          <button type="button" onClick={() => setSourceMode('workspace')} className="rounded-lg bg-[var(--accent)] px-3 py-1.5 font-semibold text-[var(--accent-fg)]">切换到工作空间资产</button>
        </div>
      ) : loading ? (
        <div className="flex items-center justify-center py-16 text-xs text-[var(--text-muted)]">
          <Loader2 className="mr-2 h-4 w-4 animate-spin" /> 加载资产库中...
        </div>
      ) : displayedItems.length === 0 ? (
        <div className="studio-card rounded-2xl py-16 text-center text-xs text-[var(--text-muted)]">
          当前筛选条件下暂无资产，可切换筛选条件或新增私有资产。
        </div>
      ) : (
        <>
          <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-[var(--text-muted)]">
            <span>共 {total.toLocaleString()} 项参考资产（第 {page} / {totalPages} 页）</span>
            {sourceMode === 'gallery' && totalPages > 1 && (
              <div className="flex items-center gap-1.5">
                <button type="button" disabled={page <= 1} onClick={() => setPage((p) => Math.max(1, p - 1))} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-xs disabled:opacity-40"><ChevronLeft className="h-3.5 w-3.5" />上一页</button>
                <button type="button" disabled={page >= totalPages} onClick={() => setPage((p) => Math.min(totalPages, p + 1))} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-xs disabled:opacity-40">下一页<ChevronRight className="h-3.5 w-3.5" /></button>
              </div>
            )}
          </div>
          <div className="grid grid-cols-2 gap-4 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5">
            {displayedItems.map((item) => (
              <CharacterCard
                key={item.id} item={item} onPreview={setPreviewItem}
                onUseInImageGen={(it) => void sendHandoff(it, 'image')}
                onUseInVideoGen={(it) => void sendHandoff(it, 'video')}
                onDelete={handleDelete}
              />
            ))}
          </div>
        </>
      )}

      <CharacterDetailModal
        item={previewItem} items={displayedItems} onSelectItem={setPreviewItem}
        onClose={() => setPreviewItem(null)}
        onUseInImageGen={(it, ang, url) => void sendHandoff(it, 'image', ang, url)}
        onUseInVideoGen={(it, ang, url) => void sendHandoff(it, 'video', ang, url)}
      />
      <CreateCharacterModal kind={kind} open={createOpen} onClose={() => setCreateOpen(false)} onCreated={() => { setSourceMode('workspace'); void loadData(); }} />
    </div>
  );
};
