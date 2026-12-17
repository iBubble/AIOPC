import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Check, Eye, Film, FolderOpen, Image as ImageIcon, Loader2, Music, Play, RefreshCw, Search, Square, X } from 'lucide-react';
import { useAuth } from '@/contexts/AuthContext';
import { api } from '@/lib/api';
import type { MediaAsset } from '@/types/api';
import { AssetPickerPreviewModal } from './AssetPickerPreviewModal';
import { formatAssetMeta, normalizePickableAssets, type AssetPickerCategory, type PickableAsset } from './assetPickerUtils';

export type { AssetPickerCategory, PickableAsset };

export interface AssetLibraryPickerProps {
  category?: AssetPickerCategory;
  selectedId?: string | null;
  onSelect?: (asset: MediaAsset) => void;
  multiple?: boolean;
  selectedIds?: string[];
  onMultiSelectChange?: (assets: MediaAsset[]) => void;
  maxSelect?: number;
  items?: MediaAsset[];
  maxHeightClass?: string;
  gridClassName?: string;
  showSelectedSummary?: boolean;
  emptyText?: string;
}

/**
 * 全站通用「从素材库选择」可视化组件：
 * 选前缩略图/视频首帧网格 + 关键词搜索 + 一键预览/播放/试听 + 单选/多选 + 已选预览条。
 */
export const AssetLibraryPicker: React.FC<AssetLibraryPickerProps> = ({
  category = 'all',
  selectedId = null,
  onSelect,
  multiple = false,
  selectedIds = [],
  onMultiSelectChange,
  maxSelect,
  items: externalItems,
  maxHeightClass = 'max-h-72',
  gridClassName = 'grid-cols-2 sm:grid-cols-3',
  showSelectedSummary = true,
  emptyText,
}) => {
  const { user } = useAuth();
  const [fetched, setFetched] = useState<PickableAsset[]>([]);
  const [loading, setLoading] = useState(!externalItems);
  const [keyword, setKeyword] = useState('');
  const [brokenThumbs, setBrokenThumbs] = useState<Set<string>>(new Set());
  const [previewIdx, setPreviewIdx] = useState<number | null>(null);
  const [playingAudioId, setPlayingAudioId] = useState<string | null>(null);
  const audioRef = useRef<HTMLAudioElement | null>(null);

  const loadAssets = useCallback(async () => {
    if (externalItems) return;
    setLoading(true);
    try {
      const res = await api.get<unknown>('/api/v1/assets', {
        query: { category: category === 'all' ? undefined : category, page_size: 40 },
      });
      setFetched(normalizePickableAssets(res, category));
    } catch {
      setFetched([]);
    } finally {
      setLoading(false);
    }
  }, [category, externalItems]);

  useEffect(() => {
    void loadAssets();
  }, [loadAssets, user?.id]);

  useEffect(() => () => {
    if (audioRef.current) {
      audioRef.current.pause();
      audioRef.current.src = '';
    }
  }, []);

  const assets = useMemo(
    () => (externalItems ? normalizePickableAssets(externalItems, category) : fetched),
    [externalItems, fetched, category],
  );

  const filtered = useMemo(() => {
    const q = keyword.trim().toLowerCase();
    if (!q) return assets;
    return assets.filter((a) => `${a.filename} ${a.id} ${a.sourceTag ?? ''}`.toLowerCase().includes(q));
  }, [assets, keyword]);

  const selectedSet = useMemo(
    () => new Set(multiple ? selectedIds : selectedId ? [selectedId] : []),
    [multiple, selectedIds, selectedId],
  );

  const selectedAssets = useMemo(
    () => assets.filter((a) => selectedSet.has(a.id)),
    [assets, selectedSet],
  );

  const handleTogglePick = (asset: PickableAsset) => {
    if (!multiple) {
      onSelect?.(asset);
      return;
    }
    const nextIds = new Set(selectedIds);
    if (nextIds.has(asset.id)) {
      nextIds.delete(asset.id);
    } else {
      if (maxSelect && nextIds.size >= maxSelect) return;
      nextIds.add(asset.id);
    }
    onMultiSelectChange?.(assets.filter((a) => nextIds.has(a.id)));
  };

  const toggleInlineAudio = (asset: PickableAsset) => {
    if (playingAudioId === asset.id) {
      audioRef.current?.pause();
      setPlayingAudioId(null);
      return;
    }
    if (!audioRef.current) audioRef.current = new Audio();
    const el = audioRef.current;
    el.onended = () => setPlayingAudioId(null);
    el.onerror = () => setPlayingAudioId(null);
    el.src = asset.resolvedUrl;
    el.load();
    el.play().then(() => setPlayingAudioId(asset.id)).catch(() => setPlayingAudioId(null));
  };

  return (
    <div className="space-y-2.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-2.5">
      {/* 顶部搜索与刷新 */}
      <div className="flex items-center gap-2">
        <div className="relative min-w-0 flex-1">
          <Search className="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-[var(--text-muted)]" />
          <input
            type="text"
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            placeholder="搜索素材文件名或 ID..."
            className="studio-input w-full rounded-lg py-1.5 pl-8 pr-2.5 text-xs"
          />
        </div>
        {!externalItems && (
          <button
            type="button"
            onClick={() => void loadAssets()}
            title="刷新素材库"
            className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-1.5 text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
          </button>
        )}
      </div>

      {/* 候选缩略图网格 */}
      {loading ? (
        <div className="flex items-center justify-center py-8 text-xs text-[var(--text-muted)]">
          <Loader2 className="mr-1.5 h-4 w-4 animate-spin text-[var(--accent)]" /> 加载素材库...
        </div>
      ) : filtered.length === 0 ? (
        <div className="flex flex-col items-center justify-center py-8 text-xs text-[var(--text-muted)]">
          <FolderOpen className="mb-1.5 h-5 w-5 opacity-60" />
          <span>{emptyText || '暂无匹配的素材，可先上传或更换关键词'}</span>
        </div>
      ) : (
        <div className={`grid gap-2 overflow-y-auto pr-0.5 ${gridClassName} ${maxHeightClass}`}>
          {filtered.map((asset, idx) => {
            const active = selectedSet.has(asset.id);
            const meta = formatAssetMeta(asset);
            const hasThumbImg = Boolean(asset.resolvedThumbUrl) && !brokenThumbs.has(asset.id);
            const isPlayingAudio = playingAudioId === asset.id;
            return (
              <div
                key={asset.id}
                role="button"
                tabIndex={0}
                onClick={() => handleTogglePick(asset)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter' || e.key === ' ') {
                    e.preventDefault();
                    handleTogglePick(asset);
                  }
                }}
                className={`group relative flex cursor-pointer flex-col overflow-hidden rounded-xl border text-left transition-all ${
                  active
                    ? 'border-[var(--accent)] bg-[var(--accent-soft)] ring-1 ring-[var(--accent-border)]'
                    : 'border-[var(--border-subtle)] bg-[var(--bg-surface)] hover:border-[var(--border-strong)]'
                }`}
              >
                <div className="relative aspect-video w-full overflow-hidden bg-[var(--bg-elevated)]">
                  {hasThumbImg ? (
                    <img
                      src={asset.resolvedThumbUrl}
                      alt={asset.filename}
                      loading="lazy"
                      onError={() => setBrokenThumbs((prev) => new Set(prev).add(asset.id))}
                      className="h-full w-full object-cover transition-transform duration-200 group-hover:scale-[1.03]"
                    />
                  ) : asset.mediaKind === 'video' && asset.resolvedUrl ? (
                    <video
                      src={`${asset.resolvedUrl}#t=0.1`}
                      preload="metadata"
                      muted
                      playsInline
                      className="h-full w-full object-cover"
                    />
                  ) : (
                    <div className="flex h-full w-full items-center justify-center text-[var(--text-muted)]">
                      {asset.mediaKind === 'audio' ? (
                        <Music className="h-6 w-6 text-[var(--accent)] opacity-80" />
                      ) : asset.mediaKind === 'video' ? (
                        <Film className="h-6 w-6 opacity-60" />
                      ) : (
                        <ImageIcon className="h-6 w-6 opacity-60" />
                      )}
                    </div>
                  )}

                  {active && (
                    <span className="absolute left-1.5 top-1.5 flex h-5 w-5 items-center justify-center rounded-full bg-[var(--accent)] text-[var(--accent-fg)]">
                      <Check className="h-3 w-3" />
                    </span>
                  )}

                  <button
                    type="button"
                    onClick={(e) => {
                      e.stopPropagation();
                      if (asset.mediaKind === 'audio') toggleInlineAudio(asset);
                      else setPreviewIdx(idx);
                    }}
                    title={asset.mediaKind === 'video' ? '播放预览视频' : asset.mediaKind === 'audio' ? (isPlayingAudio ? '停止试听' : '点击试听音频') : '查看大图预览'}
                    className="absolute right-1.5 top-1.5 inline-flex items-center gap-1 rounded-md bg-[var(--bg-overlay)] px-1.5 py-0.5 text-[10px] font-medium text-[var(--accent-fg)] transition-opacity hover:bg-[var(--accent)]"
                  >
                    {asset.mediaKind === 'audio' ? (
                      isPlayingAudio ? <Square className="h-2.5 w-2.5 fill-current" /> : <Play className="h-2.5 w-2.5 fill-current" />
                    ) : asset.mediaKind === 'video' ? (
                      <Play className="h-2.5 w-2.5 fill-current" />
                    ) : (
                      <Eye className="h-2.5 w-2.5" />
                    )}
                    <span>{asset.mediaKind === 'video' ? '播放' : asset.mediaKind === 'audio' ? (isPlayingAudio ? '停止' : '试听') : '预览'}</span>
                  </button>

                  {meta && (
                    <span className="absolute bottom-1 right-1 rounded bg-[var(--bg-overlay)] px-1.5 py-0.5 font-mono text-[9px] text-[var(--accent-fg)]">
                      {meta}
                    </span>
                  )}
                </div>

                <div className="px-2 py-1.5">
                  <div className="truncate text-[11px] font-medium text-[var(--text-primary)]" title={asset.filename}>
                    {asset.filename}
                  </div>
                </div>
              </div>
            );
          })}
        </div>
      )}

      {/* 已选预览条 */}
      {showSelectedSummary && selectedAssets.length > 0 && (
        <div className="space-y-1.5 border-t border-[var(--border-subtle)] pt-2">
          {selectedAssets.map((sel) => {
            const meta = formatAssetMeta(sel);
            const idxInFiltered = filtered.findIndex((x) => x.id === sel.id);
            return (
              <div key={sel.id} className="flex items-center justify-between gap-2 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2.5 py-1.5 text-xs">
                <div className="flex min-w-0 items-center gap-2">
                  <div className="h-7 w-10 shrink-0 overflow-hidden rounded bg-[var(--bg-surface)]">
                    {sel.resolvedThumbUrl && !brokenThumbs.has(sel.id) ? (
                      <img src={sel.resolvedThumbUrl} alt={sel.filename} className="h-full w-full object-cover" />
                    ) : sel.mediaKind === 'video' ? (
                      <video src={`${sel.resolvedUrl}#t=0.1`} preload="metadata" muted playsInline className="h-full w-full object-cover" />
                    ) : (
                      <div className="flex h-full w-full items-center justify-center text-[var(--accent)]">
                        {sel.mediaKind === 'audio' ? <Music className="h-3.5 w-3.5" /> : <ImageIcon className="h-3.5 w-3.5" />}
                      </div>
                    )}
                  </div>
                  <div className="min-w-0">
                    <div className="truncate text-[11px] font-semibold text-[var(--text-primary)]">{sel.filename}</div>
                    <div className="truncate font-mono text-[10px] text-[var(--text-muted)]">
                      {sel.id}{meta ? ` · ${meta}` : ''}
                    </div>
                  </div>
                </div>
                <div className="flex shrink-0 items-center gap-1">
                  {idxInFiltered >= 0 && (
                    <button
                      type="button"
                      onClick={() => setPreviewIdx(idxInFiltered)}
                      className="inline-flex items-center gap-1 rounded-md border border-[var(--accent-border)] bg-[var(--bg-surface)] px-2 py-0.5 text-[10px] font-medium text-[var(--accent)] hover:bg-[var(--accent)] hover:text-[var(--accent-fg)]"
                    >
                      {sel.mediaKind === 'video' ? <Play className="h-2.5 w-2.5" /> : <Eye className="h-2.5 w-2.5" />}
                      <span>{sel.mediaKind === 'video' ? '播放' : '预览'}</span>
                    </button>
                  )}
                  {multiple && (
                    <button
                      type="button"
                      onClick={() => handleTogglePick(sel)}
                      aria-label={`移除 ${sel.filename}`}
                      className="rounded-md p-0.5 text-[var(--text-muted)] hover:text-[var(--status-err)]"
                    >
                      <X className="h-3.5 w-3.5" />
                    </button>
                  )}
                </div>
              </div>
            );
          })}
        </div>
      )}

      <AssetPickerPreviewModal
        items={filtered}
        index={previewIdx}
        selectedSet={selectedSet}
        onIndexChange={setPreviewIdx}
        onConfirmSelect={(asset) => {
          if (!selectedSet.has(asset.id)) handleTogglePick(asset);
        }}
        onClose={() => setPreviewIdx(null)}
      />
    </div>
  );
};
