import React from 'react';
import { Film, Grid3X3, Loader2, RefreshCw } from 'lucide-react';
import { GenerationTimingBar } from '@/components/common/GenerationTimingBar';
import type { GridStoryboardSheetItem } from './gridStoryboardTypes';
import { appendAssetAuthToken, appendAssetVersion } from './helpers';

interface GridStoryboardHistoryStripProps {
  items: GridStoryboardSheetItem[];
  total?: number;
  loading: boolean;
  loadingMore?: boolean;
  activeId: string;
  activeCacheNonce?: number;
  onRefresh: () => void;
  onLoadMore?: () => void;
  onSelect: (item: GridStoryboardSheetItem) => void;
  onSendToGridVideo: (item: GridStoryboardSheetItem) => void;
}

/** 历史宫格分镜整图画廊：支持重新载入全部保存好的单格与动作提示词 */
export const GridStoryboardHistoryStrip: React.FC<GridStoryboardHistoryStripProps> = ({
  items,
  total,
  loading,
  loadingMore,
  activeId,
  activeCacheNonce,
  onRefresh,
  onLoadMore,
  onSelect,
  onSendToGridVideo,
}) => (
  <div className="studio-card space-y-3 rounded-2xl p-5">
    <div className="flex items-center justify-between gap-2">
      <div className="flex items-center gap-2">
        <Grid3X3 className="h-4 w-4 text-[var(--accent)]" />
        <h3 className="text-sm font-semibold text-[var(--text-primary)]">
          历史宫格分镜整图库（{total || items.length}）
        </h3>
      </div>
      <button
        type="button"
        disabled={loading}
        onClick={onRefresh}
        className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
      >
        <RefreshCw className={`h-3 w-3 ${loading ? 'animate-spin' : ''}`} />
        <span>刷新</span>
      </button>
    </div>

    {items.length === 0 ? (
      <div className="rounded-xl border border-dashed border-[var(--border-subtle)] bg-[var(--bg-elevated)] py-8 text-center text-xs text-[var(--text-muted)]">
        暂无保存的宫格分镜整图，填写左侧剧情后点击「一键生成宫格分镜整图」即可持久化入库。
      </div>
    ) : (
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-2">
        {items.map((item) => {
          const ver = Math.max(Number(item.updated_at || 0), item.id === activeId ? (activeCacheNonce || 0) : 0);
          const thumbUrl = appendAssetVersion(appendAssetAuthToken(item.thumbnail_url || item.url), ver || undefined);
          return (
          <article
            key={item.id}
            onClick={() => onSelect(item)}
            className={`cursor-pointer overflow-hidden rounded-xl border p-2.5 transition-colors ${
              activeId === item.id
                ? 'border-[var(--accent)] bg-[var(--accent-soft)]'
                : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] hover:border-[var(--accent-border)]'
            }`}
          >
            <img
              key={thumbUrl}
              src={thumbUrl}
              alt={item.title || item.filename}
              className="aspect-video w-full rounded-lg bg-[var(--bg-surface)] object-cover"
            />
            <div className="mt-2 flex items-center justify-between gap-1">
              <span className="truncate text-xs font-semibold text-[var(--text-primary)]">{item.title || item.filename}</span>
              <span className="shrink-0 rounded bg-[var(--bg-surface)] px-1.5 py-0.5 font-mono text-[10px] text-[var(--accent)]">
                {item.grid_count || item.shots?.length || 9}宫格
              </span>
            </div>
            <p className="mt-0.5 truncate text-[11px] text-[var(--text-muted)]">
              已保存 {item.shots_count ?? item.shots?.length ?? 0} 镜提示词 · {item.aspect_ratio || '16:9'}
            </p>
            <div className="mt-2 flex items-center gap-1.5">
              <button
                type="button"
                onClick={(e) => {
                  e.stopPropagation();
                  onSendToGridVideo(item);
                }}
                className="inline-flex flex-1 items-center justify-center gap-1 rounded-lg border border-[var(--accent-border)] bg-[var(--bg-surface)] py-1 text-[11px] font-medium text-[var(--accent)] hover:bg-[var(--accent-soft)]"
              >
                <Film className="h-3 w-3" />
                <span>送入拆格转视频</span>
              </button>
            </div>
            <GenerationTimingBar
              startedAt={item.started_at}
              finishedAt={item.finished_at}
              generationDurationMs={item.generation_duration_ms}
              variant="compact"
            />
          </article>
          );
        })}
      </div>
    )}
    {(total || 0) > items.length && onLoadMore && (
      <div className="flex justify-center pt-1">
        <button
          type="button"
          disabled={loadingMore}
          onClick={onLoadMore}
          className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-4 py-1.5 text-xs font-medium text-[var(--accent)] hover:opacity-90 disabled:opacity-50"
        >
          {loadingMore && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
          <span>加载更多历史分镜（已显示 {items.length} / 共 {total} 套）</span>
        </button>
      </div>
    )}
  </div>
);
