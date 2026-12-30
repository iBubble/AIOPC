import React from 'react';
import { Clapperboard, Download, Film, Grid3X3, ZoomIn } from 'lucide-react';
import type { GridStoryboardSheetItem, GridStoryboardShot } from './gridStoryboardTypes';
import { appendAssetAuthToken } from './helpers';

interface GridStoryboardResultCardProps {
  sheet: GridStoryboardSheetItem;
  firstFrameShot: GridStoryboardShot | null;
  lastFrameShot: GridStoryboardShot | null;
  cacheNonce?: number;
  onZoomSheet: () => void;
  onSendToGridDrawer: () => void;
  onSendFramesToVideo: () => void;
  onSendToDirectorConsole: () => void;
}

/** 已生成宫格分镜整图交付卡：高清预览放大、下载整图与 3 路视频/首尾帧一键直通 */
export const GridStoryboardResultCard: React.FC<GridStoryboardResultCardProps> = ({
  sheet,
  firstFrameShot,
  lastFrameShot,
  cacheNonce,
  onZoomSheet,
  onSendToGridDrawer,
  onSendFramesToVideo,
  onSendToDirectorConsole,
}) => {
  const rawUrl = appendAssetAuthToken(sheet.url || `/api/v1/assets/${encodeURIComponent(sheet.id)}/download?inline=1`);
  const imgUrl = cacheNonce ? `${rawUrl}${rawUrl.includes('?') ? '&' : '?'}v=${cacheNonce}` : rawUrl;
  const dlHref = appendAssetAuthToken(`/api/v1/assets/${encodeURIComponent(sheet.id)}/download`);

  return (
    <div className="studio-card space-y-3 rounded-2xl p-5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-2">
          <Grid3X3 className="h-4 w-4 text-[var(--accent)]" />
          <h3 className="text-sm font-semibold text-[var(--text-primary)]">{sheet.title || sheet.filename}</h3>
          <span className="rounded bg-[var(--accent-soft)] px-2 py-0.5 font-mono text-[11px] font-semibold text-[var(--accent)]">
            {sheet.grid_count} 宫格 · {sheet.aspect_ratio || '16:9'}
          </span>
          {sheet.width > 0 && sheet.height > 0 && (
            <span className="font-mono text-[11px] text-[var(--text-muted)]">
              {sheet.width} × {sheet.height}px
            </span>
          )}
        </div>
        <a
          href={dlHref}
          download={sheet.filename || 'grid_storyboard.png'}
          className="inline-flex items-center gap-1 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs font-medium text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
        >
          <Download className="h-3.5 w-3.5" />
          <span>下载高清整图 PNG</span>
        </a>
      </div>

      <button
        type="button"
        onClick={onZoomSheet}
        className="group relative block w-full overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)]"
      >
        <img src={imgUrl} alt={sheet.title} className="max-h-[420px] w-full object-contain" />
        <span className="absolute right-3 top-3 inline-flex items-center gap-1 rounded-lg bg-black/75 px-2.5 py-1 text-xs font-medium text-white opacity-90 transition-opacity group-hover:opacity-100">
          <ZoomIn className="h-3.5 w-3.5" /> 点击全屏高清查看
        </span>
      </button>

      <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            onClick={onSendToGridDrawer}
            className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
          >
            <Grid3X3 className="h-3.5 w-3.5" />
            <span>送入宫格拆格工作台转视频</span>
          </button>
          <button
            type="button"
            disabled={!firstFrameShot?.asset_id}
            onClick={onSendFramesToVideo}
            className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3.5 py-2 text-xs font-semibold text-[var(--accent)] hover:opacity-90 disabled:opacity-45"
          >
            <Film className="h-3.5 w-3.5" />
            <span>
              {firstFrameShot
                ? lastFrameShot
                  ? `用第 #${firstFrameShot.index}→#${lastFrameShot.index} 镜首尾帧生视频`
                  : `用第 #${firstFrameShot.index} 镜首帧生视频`
                : '在下表选择首帧/尾帧'}
            </span>
          </button>
          <button
            type="button"
            onClick={onSendToDirectorConsole}
            className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-2 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--accent)]"
          >
            <Clapperboard className="h-3.5 w-3.5" />
            <span>整套送入全功能导演台</span>
          </button>
        </div>
      </div>
    </div>
  );
};
