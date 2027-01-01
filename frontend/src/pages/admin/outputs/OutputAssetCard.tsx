import React, { useState } from 'react';
import {
  Check,
  Clock,
  Copy,
  Eye,
  FileArchive,
  FileText,
  FileVideo,
  Image as ImageIcon,
  Music,
  Sparkles,
  User,
} from 'lucide-react';
import { BatchSelectCheckbox } from '@/components/common/BatchSelectionToolbar';
import { copyTextToClipboard } from '@/lib/clipboard';
import { GenerationTimingBar } from '@/components/common/GenerationTimingBar';
import { InlineDeleteConfirm } from '@/components/common/InlineDeleteConfirm';
import type { AdminMediaAssetItem } from '@/types/adminResources';
import { formatBytes, formatDateTime, formatDuration, normalizeMediaSrc } from '../shared/formatUtils';

interface OutputAssetCardProps {
  item: AdminMediaAssetItem;
  checked: boolean;
  canManage: boolean;
  thumbFailed: boolean;
  onThumbError: (id: string) => void;
  onToggleSelect: (id: string, shiftKey: boolean) => void;
  onPreview: (item: AdminMediaAssetItem) => void;
  onDelete: (item: AdminMediaAssetItem) => Promise<void>;
}

/** 后台成品库卡片：展示用户名、生成时间、来源功能模块、提示词摘要与多选/清理操作 */
export const OutputAssetCard: React.FC<OutputAssetCardProps> = ({
  item,
  checked,
  canManage,
  thumbFailed,
  onThumbError,
  onToggleSelect,
  onPreview,
  onDelete,
}) => {
  const [copied, setCopied] = useState(false);
  const thumb = normalizeMediaSrc(item.thumbnail_url || (item.asset_type === 'image' ? item.url : ''));
  const Icon =
    item.asset_type === 'video'
      ? FileVideo
      : item.asset_type === 'audio'
        ? Music
        : item.asset_type === 'archive'
          ? FileArchive
          : item.asset_type === 'image'
            ? ImageIcon
            : FileText;

  const handleCopyPrompt = async (e: React.MouseEvent) => {
    e.stopPropagation();
    if (!item.prompt) return;
    if (await copyTextToClipboard(item.prompt)) {
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1600);
    }
  };

  return (
    <article
      className={`studio-card flex flex-col justify-between overflow-hidden rounded-2xl transition-colors ${
        checked ? 'border-[var(--accent)] ring-1 ring-[var(--accent-border)]' : 'hover:border-[var(--border-strong)]'
      }`}
    >
      <div
        role="button"
        tabIndex={0}
        onClick={() => onPreview(item)}
        onKeyDown={(e) => {
          if (e.key === 'Enter' || e.key === ' ') {
            e.preventDefault();
            onPreview(item);
          }
        }}
        className="group relative flex h-40 w-full cursor-pointer items-center justify-center overflow-hidden bg-[var(--bg-input)] text-left"
      >
        {thumb && !thumbFailed ? (
          <img
            src={thumb}
            alt={item.filename}
            loading="lazy"
            onError={() => onThumbError(item.id)}
            className="h-full w-full object-cover transition-transform duration-300 group-hover:scale-105"
          />
        ) : (
          <div className="flex flex-col items-center gap-1.5 px-3 text-center">
            <Icon className="h-9 w-9 text-[var(--text-muted)]" />
            {thumbFailed && <span className="text-[11px] text-[var(--text-muted)]">缩略图加载失败，可点击预览</span>}
          </div>
        )}
        <BatchSelectCheckbox
          checked={checked}
          label={`选择成品 ${item.filename}`}
          onToggle={(shiftKey) => onToggleSelect(item.id, shiftKey)}
          className="absolute top-2 left-2 z-10"
        />
        <span className="absolute top-2 left-10 rounded-md bg-[var(--bg-surface)] px-2 py-0.5 font-mono text-[10px] font-semibold text-[var(--text-primary)]">
          {item.asset_type}
        </span>
        {(item.ref_count ?? 0) > 0 && (
          <span className="absolute top-2 right-2 rounded-full bg-[var(--status-warn-soft)] px-2 py-0.5 font-mono text-[10px] font-semibold text-[var(--status-warn)]">
            {item.ref_count} 引用
          </span>
        )}
        <span className="absolute right-2 bottom-2 inline-flex items-center gap-1 rounded-lg bg-[var(--bg-overlay)] px-2 py-1 text-[10px] font-medium text-[var(--accent-fg)]">
          <Eye className="h-3 w-3" />预览
        </span>
      </div>

      <div className="flex flex-1 flex-col justify-between space-y-2.5 p-3.5">
        <div className="space-y-2">
          <div className="flex flex-wrap items-center gap-1.5">
            <span className="inline-flex items-center gap-1 rounded-md bg-[var(--accent-soft)] px-2 py-0.5 text-[10px] font-semibold text-[var(--accent)]">
              <Sparkles className="h-2.5 w-2.5" />
              {item.module_label || item.source_tag || 'AI 生成'}
            </span>
            {item.sub_mode_label && (
              <span className="rounded-md bg-[var(--bg-elevated)] px-2 py-0.5 font-mono text-[10px] text-[var(--text-secondary)]">
                {item.sub_mode_label}
              </span>
            )}
          </div>

          <div className="truncate text-xs font-semibold text-[var(--text-primary)]" title={item.filename}>
            {item.filename}
          </div>

          <div className="grid grid-cols-1 gap-1 text-[11px] text-[var(--text-secondary)]">
            <div className="flex items-center justify-between gap-2">
              <span className="inline-flex min-w-0 items-center gap-1 truncate">
                <User className="h-3 w-3 shrink-0 text-[var(--text-muted)]" />
                <span className="truncate">{item.username || item.user_id || '--'}</span>
              </span>
              <span className="shrink-0 font-mono text-[10px] text-[var(--text-muted)]">
                {item.width && item.height ? `${item.width}×${item.height}` : formatDuration(item.duration_sec)} · {formatBytes(item.file_size)}
              </span>
            </div>
            <div className="flex items-center gap-1 font-mono text-[10px] text-[var(--text-muted)]">
              <Clock className="h-3 w-3 shrink-0" />
              <span>{formatDateTime(item.created_at)}</span>
            </div>
          </div>

          <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-2.5">
            <div className="mb-1 flex items-center justify-between gap-1 text-[10px] font-medium text-[var(--text-muted)]">
              <span>提示词 / 指令</span>
              {item.prompt && (
                <button
                  type="button"
                  onClick={handleCopyPrompt}
                  className="inline-flex items-center gap-0.5 rounded px-1.5 py-0.5 text-[10px] text-[var(--accent)] hover:bg-[var(--accent-soft)]"
                >
                  {copied ? <Check className="h-2.5 w-2.5" /> : <Copy className="h-2.5 w-2.5" />}
                  <span>{copied ? '已复制' : '复制'}</span>
                </button>
              )}
            </div>
            {item.prompt ? (
              <p className="line-clamp-3 text-[11px] leading-relaxed text-[var(--text-primary)]" title={item.prompt}>
                {item.prompt}
              </p>
            ) : (
              <p className="text-[11px] text-[var(--text-muted)]">
                {item.task_title || '无提示词（原素材直出或参数未记录）'}
              </p>
            )}
          </div>
        </div>

        {canManage && (
          <div className="flex items-center justify-end border-t border-[var(--border-subtle)] pt-2.5">
            <InlineDeleteConfirm
              onConfirm={() => onDelete(item)}
              label="删除"
              confirmLabel="确认删除"
              title="删除该生成品，并连带删除所属用户前台对应的生成物与文件"
              className="inline-flex items-center gap-1 rounded-lg border border-[var(--status-err)] bg-[var(--status-err-soft)] px-2.5 py-1 text-[11px] font-medium text-[var(--status-err)] hover:opacity-90"
            />
          </div>
        )}
        <GenerationTimingBar
          startedAt={item.started_at}
          finishedAt={item.finished_at}
          generationDurationMs={item.generation_duration_ms}
          variant="compact"
        />
      </div>
    </article>
  );
};
