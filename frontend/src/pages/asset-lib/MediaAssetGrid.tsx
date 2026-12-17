import React, { useState } from 'react';
import { CheckSquare, Download, Eye, Film, Image as ImageIcon, Music, Play, Sparkles, Square, Trash2 } from 'lucide-react';
import { toThumbnailUrl } from '@/lib/mediaUrl';
import { formatBytes, formatDuration, type AssetItem } from './types';

interface MediaAssetGridProps {
  mode: 'video' | 'image' | 'audio';
  items: AssetItem[];
  selectedIds: Set<string>;
  onToggleSelect: (id: string) => void;
  onPreview: (item: AssetItem) => void;
  onDownload: (item: AssetItem) => void;
  onDelete: (item: AssetItem) => void;
}

const SOURCE_LABELS: Record<string, string> = {
  upscale_hd: '视频高清',
  video_hd: '视频高清',
  clip_output: '智能剪辑成片',
  digital_human: '数字人',
  gen_video: 'AI视频',
  orbit_360: '360°商品展示',
  video_replica: '视频复刻',
  motion_white_model: '人体白模',
  motion_source: '动作原片',
  gen_image: '智能图片',
  ecommerce: '电商子图',
  ecommerce_master: '电商母图',
  music: 'AI音乐',
  voice: '语音实验室',
  upload: '本地上传',
};

/** 视频资产 & 图片资产 网格视图（支持多选、高清徽标、双击大图验收与单项下载/删除） */
export const MediaAssetGrid: React.FC<MediaAssetGridProps> = ({
  mode,
  items,
  selectedIds,
  onToggleSelect,
  onPreview,
  onDownload,
  onDelete,
}) => {
  const [brokenThumbs, setBrokenThumbs] = useState<Set<string>>(new Set());

  if (items.length === 0) {
    const label = mode === 'video' ? '视频' : mode === 'audio' ? '音频' : '图片';
    return (
      <div className="studio-card rounded-2xl py-16 text-center text-xs text-[var(--text-muted)]">
        当前筛选下暂无{label}资产，可点击右上角「10MB 分片上传素材」添加。
      </div>
    );
  }

  return (
    <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
      {items.map((item) => {
        const checked = selectedIds.has(item.id);
        const isHd = item.source_tag === 'upscale_hd';
        const rawThumb = item.thumbnail_url || (mode === 'image' ? item.url : '');
        const thumb = toThumbnailUrl(rawThumb);
        return (
          <div
            key={item.id}
            className={`studio-card group overflow-hidden rounded-2xl transition-colors ${
              checked ? 'border-[var(--accent)] ring-1 ring-[var(--accent-border)]' : 'hover:border-[var(--border-strong)]'
            }`}
          >
            {mode === 'audio' ? (
              <div className="relative flex flex-col justify-between gap-3 bg-[var(--bg-elevated)] p-3.5 pt-10">
                <button
                  type="button"
                  onClick={(e) => {
                    e.stopPropagation();
                    onToggleSelect(item.id);
                  }}
                  aria-label={`选择 ${item.filename}`}
                  className="absolute left-2.5 top-2.5 rounded-lg bg-[var(--bg-overlay)] p-1 text-[var(--accent-fg)]"
                >
                  {checked ? <CheckSquare className="h-4 w-4 text-[var(--accent-hover)]" /> : <Square className="h-4 w-4" />}
                </button>
                <div className="absolute right-2.5 top-2.5 flex items-center gap-1">
                  <span className="rounded-md bg-[var(--bg-overlay)] px-1.5 py-0.5 text-[10px] text-[var(--accent-fg)]">
                    {SOURCE_LABELS[item.source_tag] || item.source_tag}
                  </span>
                </div>
                <div className="flex items-center gap-2.5 pt-1">
                  <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]">
                    <Music className="h-5 w-5" />
                  </span>
                  <div className="min-w-0 flex-1">
                    <div className="truncate text-xs font-semibold text-[var(--text-primary)]" title={item.filename}>
                      {item.filename}
                    </div>
                    <div className="mt-0.5 font-mono text-[10px] text-[var(--text-muted)]">
                      {item.duration_sec > 0 ? formatDuration(item.duration_sec) : '音频文件'} · {formatBytes(item.file_size)}
                    </div>
                  </div>
                </div>
                <audio src={item.url} controls preload="metadata" className="h-9 w-full" />
              </div>
            ) : (
              <div
                onClick={mode === 'video' ? () => onPreview(item) : undefined}
                onDoubleClick={mode === 'image' ? () => onPreview(item) : undefined}
                title={mode === 'image' ? '双击查看大图验收' : '点击弹窗预览播放'}
                className="relative aspect-video cursor-pointer overflow-hidden bg-[var(--bg-input)]"
              >
                {thumb && !brokenThumbs.has(item.id) ? (
                  <img
                    src={thumb}
                    alt={item.filename}
                    loading="lazy"
                    onError={() =>
                      setBrokenThumbs((prev) => {
                        const next = new Set(prev);
                        next.add(item.id);
                        return next;
                      })
                    }
                    className="h-full w-full object-cover transition-transform duration-300 group-hover:scale-[1.03]"
                  />
                ) : (
                  <div className="flex h-full items-center justify-center text-[var(--text-muted)]">
                    {mode === 'video' ? <Film className="h-7 w-7 opacity-60" /> : <ImageIcon className="h-7 w-7 opacity-60" />}
                  </div>
                )}
                <button
                  type="button"
                  onClick={(e) => {
                    e.stopPropagation();
                    onToggleSelect(item.id);
                  }}
                  aria-label={`选择 ${item.filename}`}
                  className="absolute left-2.5 top-2.5 rounded-lg bg-[var(--bg-overlay)] p-1 text-[var(--accent-fg)]"
                >
                  {checked ? <CheckSquare className="h-4 w-4 text-[var(--accent-hover)]" /> : <Square className="h-4 w-4" />}
                </button>
                <div className="absolute right-2.5 top-2.5 flex items-center gap-1">
                  {isHd && (
                    <span className="inline-flex items-center gap-0.5 rounded-md bg-[var(--status-ok)] px-1.5 py-0.5 font-mono text-[10px] font-semibold text-[var(--accent-fg)]">
                      <Sparkles className="h-2.5 w-2.5" /> HD
                    </span>
                  )}
                  <span className="rounded-md bg-[var(--bg-overlay)] px-1.5 py-0.5 text-[10px] text-[var(--accent-fg)]">
                    {SOURCE_LABELS[item.source_tag] || item.source_tag}
                  </span>
                </div>
                {mode === 'video' && (
                  <div className="absolute bottom-2 right-2 flex items-center gap-1 rounded-md bg-[var(--bg-overlay)] px-1.5 py-0.5 font-mono text-[10px] text-[var(--accent-fg)]">
                    <Play className="h-2.5 w-2.5" /> {formatDuration(item.duration_sec)}
                  </div>
                )}
              </div>
            )}
            <div className="space-y-2 p-3.5">
              {mode !== 'audio' && (
                <>
                  <div className="truncate text-xs font-semibold text-[var(--text-primary)]" title={item.filename}>{item.filename}</div>
                  <div className="flex items-center justify-between font-mono text-[10px] text-[var(--text-muted)]">
                    <span>{item.width && item.height ? `${item.width}×${item.height}` : '标准规格'}</span>
                    <span>{formatBytes(item.file_size)}</span>
                  </div>
                </>
              )}
              <div className={`flex items-center justify-between ${mode !== 'audio' ? 'border-t border-[var(--border-subtle)] pt-2' : ''}`}>
                <button type="button" onClick={() => onPreview(item)} className="inline-flex items-center gap-1 text-[11px] font-medium text-[var(--accent)] hover:underline">
                  <Eye className="h-3.5 w-3.5" /> {mode === 'image' ? '大图验收' : '详情 / 直链'}
                </button>
                <div className="flex items-center gap-1.5">
                  <button type="button" onClick={() => onDownload(item)} title="单文件下载" className="rounded-lg p-1 text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]">
                    <Download className="h-3.5 w-3.5" />
                  </button>
                  <button type="button" onClick={() => onDelete(item)} title="删除素材" className="rounded-lg p-1 text-[var(--text-secondary)] hover:bg-[var(--status-err-soft)] hover:text-[var(--status-err)]">
                    <Trash2 className="h-3.5 w-3.5" />
                  </button>
                </div>
              </div>
            </div>
          </div>
        );
      })}
    </div>
  );
};
