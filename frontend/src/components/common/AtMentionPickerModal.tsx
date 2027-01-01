import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Film, FolderOpen, Image as ImageIcon, Loader2, RefreshCw, Search, X } from 'lucide-react';
import { api } from '@/lib/api';
import { useEscapeKey } from '@/lib/useEscapeKey';
import { AssetLibraryPicker } from './AssetLibraryPicker';
import { AtMentionGalleryPanel } from './AtMentionGalleryPanel';
import { extractPageTotal } from './assetPickerUtils';
import {
  LIBRARY_ENTRIES,
  resolveMediaThumbUrl,
  type AtMentionLibraryKind,
  type PickedLibraryAsset,
} from './atMentionUtils';

const LIB_PAGE_SIZE = 60;

export interface AtMentionPickerModalProps {
  open: boolean;
  initialLibrary: AtMentionLibraryKind;
  allowedLibraries?: AtMentionLibraryKind[];
  onClose: () => void;
  onSelect: (picked: PickedLibraryAsset) => void;
}

interface RawCatalogEntry {
  id: string;
  name: string;
  category?: string;
  view_angle?: string;
  color_tone?: string;
  region?: string;
  hairstyle?: string;
  gender?: string;
  image_url?: string;
  image_path?: string;
  svg_path?: string;
  prompt_zh?: string;
  template_type?: string;
  video_url?: string;
  thumbnail_url?: string;
  output_asset_id?: string;
  long_side?: number;
  window_sec?: number;
  review_status?: string;
  description?: string;
}

function normalizeImagePath(raw?: string): string {
  const s = (raw ?? '').trim();
  if (!s) return '';
  return /^(https?:\/\/|data:|blob:|\/)/i.test(s) ? s : `/${s}`;
}

function unwrapItems(res: unknown): RawCatalogEntry[] {
  if (Array.isArray(res)) return res as RawCatalogEntry[];
  if (res && typeof res === 'object') {
    const obj = res as Record<string, unknown>;
    if (Array.isArray(obj.items)) return obj.items as RawCatalogEntry[];
  }
  return [];
}

/** 六大资产库（姿态/服饰/人像/白模视频/黑白深度视频/我的素材库）可视化弹窗选择器 */
export const AtMentionPickerModal: React.FC<AtMentionPickerModalProps> = ({
  open,
  initialLibrary,
  allowedLibraries,
  onClose,
  onSelect,
}) => {
  const [activeLib, setActiveLib] = useState<AtMentionLibraryKind>(initialLibrary);
  const [charSource, setCharSource] = useState<'gallery' | 'workspace'>('gallery');
  const [keyword, setKeyword] = useState('');
  const [debouncedKeyword, setDebouncedKeyword] = useState('');
  const [subFilter, setSubFilter] = useState('全部');
  const [loading, setLoading] = useState(false);
  const [loadingMore, setLoadingMore] = useState(false);
  const [page, setPage] = useState(1);
  const [total, setTotal] = useState(0);
  const [items, setItems] = useState<RawCatalogEntry[]>([]);
  const reqSeqRef = useRef(0);

  useEscapeKey(open, onClose);

  useEffect(() => {
    const t = window.setTimeout(() => setDebouncedKeyword(keyword.trim()), 250);
    return () => window.clearTimeout(t);
  }, [keyword]);

  useEffect(() => {
    if (open) {
      setActiveLib(initialLibrary);
      setCharSource('gallery');
      setKeyword('');
      setDebouncedKeyword('');
      setSubFilter('全部');
      setPage(1);
      setTotal(0);
    }
  }, [open, initialLibrary]);

  const isCharLib = activeLib === 'pose' || activeLib === 'outfit' || activeLib === 'portrait';
  const useGalleryMode = isCharLib && charSource === 'gallery';

  const tabs = useMemo(() => {
    if (!allowedLibraries || allowedLibraries.length === 0) return LIBRARY_ENTRIES;
    return LIBRARY_ENTRIES.filter((e) => allowedLibraries.includes(e.library));
  }, [allowedLibraries]);

  const fetchLibData = useCallback(async (targetPage = 1, append = false, kw = debouncedKeyword) => {
    if (!open || activeLib === 'asset_lib' || useGalleryMode) return;
    const seq = ++reqSeqRef.current;
    if (append) setLoadingMore(true);
    else setLoading(true);
    try {
      const res = activeLib === 'pose' || activeLib === 'outfit' || activeLib === 'portrait'
        ? await api.get<unknown>('/api/v1/characters', {
            query: { kind: activeLib, q: kw || undefined, page: targetPage, page_size: LIB_PAGE_SIZE },
          })
        : await api.get<unknown>('/api/v1/motion-templates', {
            query: {
              template_type: activeLib === 'white' ? 'white_model' : 'depth',
              q: kw || undefined,
              page: targetPage,
              page_size: LIB_PAGE_SIZE,
            },
          });
      if (seq !== reqSeqRef.current) return;
      const list = unwrapItems(res);
      const totalCount = extractPageTotal(res, list.length);
      setTotal(totalCount);
      setPage(targetPage);
      setItems((prev) => {
        if (!append) return list;
        const seen = new Set(prev.map((x) => x.id));
        return [...prev, ...list.filter((x) => !seen.has(x.id))];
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
  }, [open, activeLib, debouncedKeyword, useGalleryMode]);

  useEffect(() => {
    void fetchLibData(1, false, debouncedKeyword);
  }, [fetchLibData]);

  const hasMore = activeLib !== 'asset_lib' && items.length < total;

  const filterChips = useMemo(() => {
    const vals = new Set<string>();
    items.forEach((it) => {
      const f =
        activeLib === 'pose'
          ? it.view_angle
          : activeLib === 'outfit'
            ? it.category
            : activeLib === 'portrait'
              ? it.region
              : it.review_status;
      if (f && f.trim()) vals.add(f.trim());
    });
    return vals.size > 0 ? ['全部', ...Array.from(vals)] : [];
  }, [items, activeLib]);

  const filtered = useMemo(() => {
    const kw = keyword.trim().toLowerCase();
    return items.filter((it) => {
      if (subFilter !== '全部') {
        const f =
          activeLib === 'pose'
            ? it.view_angle
            : activeLib === 'outfit'
              ? it.category
              : activeLib === 'portrait'
                ? it.region
                : it.review_status;
        if (f !== subFilter) return false;
      }
      if (!kw) return true;
      return `${it.name} ${it.id} ${it.category ?? ''} ${it.view_angle ?? ''} ${it.prompt_zh ?? ''} ${it.description ?? ''}`
        .toLowerCase()
        .includes(kw);
    });
  }, [items, keyword, subFilter, activeLib]);

  if (!open) return null;

  const isVideoLib = activeLib === 'white' || activeLib === 'depth';

  const handlePickCatalog = (it: RawCatalogEntry) => {
    if (isVideoLib) {
      const videoUrl = normalizeImagePath(it.video_url) || (it.output_asset_id ? `/api/v1/assets/${encodeURIComponent(it.output_asset_id)}/download?inline=1` : '');
      const thumb = normalizeImagePath(it.thumbnail_url) || (it.output_asset_id ? `/api/v1/assets/${encodeURIComponent(it.output_asset_id)}/download?inline=1&thumb=1` : '');
      onSelect({
        library: activeLib,
        id: it.id,
        type: 'motion',
        kind: 'video',
        label: it.name,
        subtitle: [it.long_side ? `${it.long_side}p` : '', it.window_sec ? `${it.window_sec}s` : ''].filter(Boolean).join(' · '),
        thumbnailUrl: thumb,
        url: videoUrl,
        assetId: it.output_asset_id || it.id,
      });
    } else {
      const img = normalizeImagePath(it.image_url || it.image_path || it.svg_path);
      onSelect({
        library: activeLib,
        id: it.id,
        type: 'character',
        kind: 'image',
        label: it.name,
        subtitle: [it.view_angle, it.category, it.region, it.color_tone].filter(Boolean).join(' · '),
        thumbnailUrl: img,
        url: img,
        assetId: it.id,
        prompt: it.prompt_zh,
      });
    }
    onClose();
  };

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label="六大资产库可视化选择器"
      className="fixed inset-0 z-[70] flex items-center justify-center bg-[var(--bg-overlay)] p-4 backdrop-blur-xs"
      onClick={onClose}
    >
      <div
        onClick={(e) => e.stopPropagation()}
        className={`studio-card flex w-full max-w-3xl flex-col overflow-hidden rounded-2xl shadow-[var(--shadow-popover)] ${
          useGalleryMode ? 'h-[82vh] max-h-[86vh]' : 'max-h-[86vh]'
        }`}
      >
        <div className="flex items-center justify-between gap-2 border-b border-[var(--border-subtle)] px-4 py-3">
          <div className="flex items-center gap-2">
            <FolderOpen className="h-4 w-4 text-[var(--accent)]" />
            <h3 className="text-sm font-semibold text-[var(--text-primary)]">从六大资产库引入参考素材</h3>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="关闭资产库选择器"
            className="rounded-lg p-1 text-[var(--text-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="flex flex-wrap gap-1.5 border-b border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-4 py-2">
          {tabs.map((t) => {
            const active = t.library === activeLib;
            return (
              <button
                key={t.library}
                type="button"
                onClick={() => {
                  setActiveLib(t.library);
                  setSubFilter('全部');
                  setKeyword('');
                  setDebouncedKeyword('');
                  setItems([]);
                  setPage(1);
                  setTotal(0);
                }}
                className={`rounded-lg border px-2.5 py-1 text-xs font-medium transition-colors ${
                  active
                    ? 'border-[var(--accent)] bg-[var(--accent-soft)] text-[var(--accent)]'
                    : 'border-transparent bg-[var(--bg-surface)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                }`}
              >
                {t.label}
              </button>
            );
          })}
        </div>

        {isCharLib && (
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--border-subtle)] bg-[var(--bg-surface)] px-4 py-2">
            <div className="inline-flex rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-0.5 text-xs">
              <button
                type="button"
                onClick={() => setCharSource('gallery')}
                className={`rounded-md px-2.5 py-1 font-medium transition-colors ${
                  charSource === 'gallery'
                    ? 'bg-[var(--accent)] text-[var(--accent-fg)]'
                    : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                }`}
              >
                4,070 参考图库
              </button>
              <button
                type="button"
                onClick={() => setCharSource('workspace')}
                className={`rounded-md px-2.5 py-1 font-medium transition-colors ${
                  charSource === 'workspace'
                    ? 'bg-[var(--accent)] text-[var(--accent-fg)]'
                    : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                }`}
              >
                工作空间 / 私有资产
              </button>
            </div>
            <span className="text-[11px] text-[var(--text-muted)]">
              与角色资源库同步，选中后自动引入为可用参考图
            </span>
          </div>
        )}

        <div
          onScroll={(e) => {
            if (useGalleryMode || !hasMore || loading || loadingMore) return;
            const el = e.currentTarget;
            if (el.scrollHeight - el.scrollTop - el.clientHeight <= 120) {
              void fetchLibData(page + 1, true, debouncedKeyword);
            }
          }}
          className={useGalleryMode ? 'flex min-h-0 flex-1 flex-col overflow-hidden p-4' : 'flex-1 overflow-y-auto p-4'}
        >
          {useGalleryMode ? (
            <AtMentionGalleryPanel
              key={activeLib}
              kind={activeLib as 'pose' | 'outfit' | 'portrait'}
              onSwitchWorkspace={() => setCharSource('workspace')}
              onPick={(picked) => {
                onSelect(picked);
                onClose();
              }}
            />
          ) : activeLib === 'asset_lib' ? (
            <AssetLibraryPicker
              category="all"
              maxHeightClass="max-h-[54vh]"
              gridClassName="grid-cols-2 sm:grid-cols-3 md:grid-cols-4"
              onSelect={(asset) => {
                const mime = (asset.mime_type || '').toLowerCase();
                const cat = (asset.category || '').toLowerCase();
                const kind: 'image' | 'video' | 'audio' =
                  mime.startsWith('video/') || cat.includes('video')
                    ? 'video'
                    : mime.startsWith('audio/') || cat.includes('audio')
                      ? 'audio'
                      : 'image';
                const url = asset.url || `/api/v1/assets/${encodeURIComponent(asset.id)}/download?inline=1`;
                onSelect({
                  library: 'asset_lib',
                  id: asset.id,
                  type: kind === 'video' ? 'motion' : kind === 'audio' ? 'voice' : 'asset',
                  kind,
                  label: asset.filename || asset.id,
                  thumbnailUrl: asset.thumbnail_url || url,
                  url,
                  assetId: asset.id,
                });
                onClose();
              }}
            />
          ) : (
            <div className="space-y-3">
              <div className="flex flex-wrap items-center gap-2">
                <div className="relative min-w-[200px] flex-1">
                  <Search className="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-[var(--text-muted)]" />
                  <input
                    type="text"
                    value={keyword}
                    onChange={(e) => setKeyword(e.target.value)}
                    placeholder="按名称、视角、描述关键词搜索..."
                    className="studio-input w-full rounded-lg py-1.5 pl-8 pr-3 text-xs"
                  />
                </div>
                <button
                  type="button"
                  onClick={() => void fetchLibData(1, false, debouncedKeyword)}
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

              {filterChips.length > 1 && (
                <div className="flex flex-wrap gap-1.5">
                  {filterChips.map((chip) => (
                    <button
                      key={chip}
                      type="button"
                      onClick={() => setSubFilter(chip)}
                      className={`rounded-md px-2 py-0.5 text-[11px] font-medium ${
                        subFilter === chip
                          ? 'bg-[var(--accent)] text-[var(--accent-fg)]'
                          : 'bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                      }`}
                    >
                      {chip}
                    </button>
                  ))}
                </div>
              )}

              {loading ? (
                <div className="flex items-center justify-center py-12 text-xs text-[var(--text-muted)]">
                  <Loader2 className="mr-2 h-4 w-4 animate-spin text-[var(--accent)]" /> 加载资产库...
                </div>
              ) : filtered.length === 0 ? (
                <div className="py-12 text-center text-xs text-[var(--text-muted)]">暂无匹配的资产条目</div>
              ) : (
                <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-3 md:grid-cols-4">
                  {filtered.map((it) => {
                    const rawPreview = isVideoLib
                      ? it.thumbnail_url || (it.output_asset_id ? `/api/v1/assets/${encodeURIComponent(it.output_asset_id)}/download?inline=1&thumb=1` : '')
                      : it.image_url || it.image_path || it.svg_path;
                    const thumb = resolveMediaThumbUrl(rawPreview);
                    return (
                      <button
                        key={it.id}
                        type="button"
                        onClick={() => handlePickCatalog(it)}
                        className="group flex flex-col overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-left transition-all hover:border-[var(--accent)]"
                      >
                        <div className="relative aspect-square w-full overflow-hidden bg-[var(--bg-input)]">
                          {thumb ? (
                            <img src={thumb} alt={it.name} loading="lazy" className="h-full w-full object-cover transition-transform group-hover:scale-105" />
                          ) : (
                            <div className="flex h-full w-full items-center justify-center text-[var(--text-muted)]">
                              {isVideoLib ? <Film className="h-6 w-6 opacity-60" /> : <ImageIcon className="h-6 w-6 opacity-60" />}
                            </div>
                          )}
                          {(it.view_angle || it.category || it.window_sec) && (
                            <span className="absolute bottom-1 left-1 rounded bg-[var(--bg-overlay)] px-1.5 py-0.5 font-mono text-[9px] text-[var(--accent-fg)]">
                              {it.view_angle || it.category || `${it.window_sec}s`}
                            </span>
                          )}
                        </div>
                        <div className="p-2">
                          <div className="truncate text-xs font-medium text-[var(--text-primary)]">{it.name}</div>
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
                        onClick={() => void fetchLibData(page + 1, true, debouncedKeyword)}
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
          )}
        </div>
      </div>
    </div>
  );
};
