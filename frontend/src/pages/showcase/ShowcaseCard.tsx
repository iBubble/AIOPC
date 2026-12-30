import React from 'react';
import { Download, Eye, FileCode2, FileText, Maximize2, Music2, Package } from 'lucide-react';
import { downloadBlobWithAuth, formatBytes } from '@/pages/asset-lib/downloadUtils';
import { extractMetricsChips, getShowcaseMeta, WAVE_BADGE_MAP } from './catalogMeta';
import { appendTokenIfShowcase, type ShowcaseArtifactItem, type ShowcaseMediaFile } from './types';

interface ShowcaseCardProps {
  item: ShowcaseArtifactItem;
  onPreviewFile: (file: ShowcaseMediaFile, title: string) => void;
  onPreviewImage: (file: ShowcaseMediaFile) => void;
}

export const ShowcaseCard: React.FC<ShowcaseCardProps> = ({ item, onPreviewFile, onPreviewImage }) => {
  const meta = getShowcaseMeta(item);
  const waveInfo = WAVE_BADGE_MAP[item.wave] ?? { label: item.wave, version: 'v2.0' };
  const files = item.media_files ?? [];
  const primary = files[0];
  const chips = extractMetricsChips(item);

  const handleOpenFile = (f: ShowcaseMediaFile) => {
    if (f.kind === 'image') onPreviewImage(f);
    else onPreviewFile(f, `${meta.title} · ${f.filename}`);
  };

  return (
    <article className="flex flex-col overflow-hidden rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] shadow-[var(--shadow-card)] transition-colors hover:border-[var(--border-strong)]">
      <div className="flex items-start justify-between gap-2 border-b border-[var(--border-subtle)] px-4 py-3">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-1.5">
            <span className="rounded-md border border-[var(--accent-border)] bg-[var(--accent-soft)] px-1.5 py-0.5 font-mono text-[10px] font-semibold text-[var(--accent)]">
              {waveInfo.label} · {waveInfo.version}
            </span>
            <span className="rounded-md bg-[var(--bg-elevated)] px-1.5 py-0.5 text-[10px] text-[var(--text-muted)]">
              {meta.moduleLabel}
            </span>
          </div>
          <h3 className="mt-1.5 truncate text-sm font-semibold text-[var(--text-primary)]" title={meta.title}>
            {meta.title}
          </h3>
          <p className="mt-0.5 line-clamp-1 text-xs text-[var(--text-secondary)]" title={meta.highlight}>
            {meta.highlight}
          </p>
        </div>
      </div>

      {/* 主媒体视觉预览区 */}
      <div className="relative bg-[var(--bg-canvas)] p-3">
        {!primary ? (
          <div className="flex h-44 items-center justify-center rounded-xl border border-dashed border-[var(--border-subtle)] text-xs text-[var(--text-muted)]">
            暂无直接关联文件
          </div>
        ) : primary.kind === 'video' ? (
          <div className="relative overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)]">
            <video
              controls
              preload="metadata"
              playsInline
              className="h-52 w-full object-contain"
              src={appendTokenIfShowcase(primary.url)}
            />
            <button
              type="button"
              onClick={() => onPreviewFile(primary, meta.title)}
              title="弹窗放大播放"
              className="absolute right-2 top-2 inline-flex h-7 w-7 items-center justify-center rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)]/90 text-[var(--text-primary)] hover:bg-[var(--bg-surface)]"
            >
              <Maximize2 className="h-3.5 w-3.5" />
            </button>
          </div>
        ) : primary.kind === 'image' ? (
          <button
            type="button"
            onClick={() => onPreviewImage(primary)}
            className="group relative block w-full overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)]"
          >
            <img
              loading="lazy"
              alt={meta.title}
              src={appendTokenIfShowcase(primary.thumb_url || primary.url)}
              className="h-52 w-full object-contain transition-transform duration-200 group-hover:scale-[1.02]"
            />
            <span className="absolute bottom-2 right-2 inline-flex items-center gap-1 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-surface)]/90 px-2 py-0.5 text-[11px] text-[var(--text-primary)]">
              <Maximize2 className="h-3 w-3" />
              <span>查看大图</span>
            </span>
          </button>
        ) : primary.kind === 'audio' ? (
          <div className="flex h-52 flex-col items-center justify-center gap-3 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-4">
            <div className="flex h-11 w-11 items-center justify-center rounded-full bg-[var(--accent-soft)] text-[var(--accent)]">
              <Music2 className="h-5 w-5" />
            </div>
            <div className="max-w-full truncate font-mono text-xs text-[var(--text-primary)]">{primary.filename}</div>
            <audio controls preload="metadata" className="w-full" src={appendTokenIfShowcase(primary.url)} />
          </div>
        ) : (
          <div className="flex h-52 flex-col items-center justify-between rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-4 text-center">
            <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-[var(--accent-soft)] text-[var(--accent)]">
              {primary.kind === 'archive' ? <Package className="h-5 w-5" /> : primary.kind === 'json' ? <FileCode2 className="h-5 w-5" /> : <FileText className="h-5 w-5" />}
            </div>
            <div className="w-full space-y-1">
              <div className="truncate font-mono text-xs font-medium text-[var(--text-primary)]">{primary.filename}</div>
              {item.endpoint && <div className="truncate font-mono text-[10px] text-[var(--text-muted)]">{item.endpoint}</div>}
            </div>
            <div className="flex items-center gap-2">
              {primary.kind !== 'archive' && (
                <button
                  type="button"
                  onClick={() => handleOpenFile(primary)}
                  className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-3 py-1.5 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--border-strong)]"
                >
                  <Eye className="h-3.5 w-3.5" />
                  <span>在线预览</span>
                </button>
              )}
              <button
                type="button"
                onClick={() => void downloadBlobWithAuth(primary.download_url, primary.filename)}
                className="inline-flex items-center gap-1 rounded-lg bg-[var(--accent)] px-3 py-1.5 text-xs font-medium text-[var(--accent-fg)] hover:opacity-90"
              >
                <Download className="h-3.5 w-3.5" />
                <span>下载</span>
              </button>
            </div>
          </div>
        )}
      </div>

      {/* 实测参数徽标与多附属文件操作栏 */}
      <div className="mt-auto space-y-2.5 border-t border-[var(--border-subtle)] px-4 py-3">
        {chips.length > 0 && (
          <div className="flex flex-wrap gap-1.5">
            {chips.map((chip) => (
              <span key={chip} className="rounded bg-[var(--bg-elevated)] px-1.5 py-0.5 font-mono text-[10px] text-[var(--text-secondary)]">
                {chip}
              </span>
            ))}
          </div>
        )}

        <div className="flex flex-wrap gap-1.5">
          {files.map((f) => (
            <div key={f.rel_path} className="inline-flex items-center overflow-hidden rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[11px]">
              <button
                type="button"
                onClick={() => handleOpenFile(f)}
                title={`预览 ${f.filename} (${formatBytes(f.size_bytes)})`}
                className="max-w-[155px] truncate px-2 py-1 text-[var(--text-primary)] hover:bg-[var(--bg-hover)]"
              >
                {f.filename}
              </button>
              <button
                type="button"
                onClick={() => void downloadBlobWithAuth(f.download_url, f.filename)}
                title={`下载 ${f.filename}`}
                className="border-l border-[var(--border-subtle)] px-1.5 py-1 text-[var(--text-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--accent)]"
              >
                <Download className="h-3 w-3" />
              </button>
            </div>
          ))}
        </div>
      </div>
    </article>
  );
};
