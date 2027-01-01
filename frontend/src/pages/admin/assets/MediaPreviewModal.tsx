import React, { useEffect, useState } from 'react';
import { Check, Copy, Download, FileArchive, FileText, Music } from 'lucide-react';
import { copyTextToClipboard } from '@/lib/clipboard';
import type { AdminMediaAssetItem } from '@/types/adminResources';
import { AdminModal } from '../shared/AdminModal';
import { formatBytes, formatDateTime, formatDuration, normalizeMediaSrc } from '../shared/formatUtils';

interface MediaPreviewModalProps {
  asset: AdminMediaAssetItem | null;
  onClose: () => void;
}

/** 全站媒体素材在线预览弹窗（支持图片、视频、音频，非媒体资产提供直下） */
export const MediaPreviewModal: React.FC<MediaPreviewModalProps> = ({ asset, onClose }) => {
  const [mediaLoadError, setMediaLoadError] = useState(false);
  const [copiedPrompt, setCopiedPrompt] = useState(false);

  useEffect(() => {
    setMediaLoadError(false);
    setCopiedPrompt(false);
  }, [asset?.id]);

  if (!asset) return null;

  const handleCopyPrompt = async (text: string) => {
    if (await copyTextToClipboard(text)) {
      setCopiedPrompt(true);
      window.setTimeout(() => setCopiedPrompt(false), 1800);
    }
  };

  const isVideo = asset.asset_type === 'video' || asset.mime_type.startsWith('video/');
  const isAudio = asset.asset_type === 'audio' || asset.mime_type.startsWith('audio/');
  const isImage = asset.asset_type === 'image' || asset.mime_type.startsWith('image/');
  const src = normalizeMediaSrc(asset.url || `/api/v1/assets/${encodeURIComponent(asset.id)}/download?inline=1`);
  const downloadSrc = normalizeMediaSrc(`/api/v1/assets/${encodeURIComponent(asset.id)}/download?download=1`);

  return (
    <AdminModal
      open={Boolean(asset)}
      onClose={onClose}
      maxWidthClass="max-w-3xl"
      title={asset.filename}
      subtitle={`所属用户：${asset.username || asset.user_id || '未知'} · 工作空间：${asset.workspace_id || '--'}`}
    >
      <div className="space-y-4">
        <div className="flex max-h-[60vh] items-center justify-center rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-4">
          {mediaLoadError ? (
            <div className="flex flex-col items-center gap-2 py-10 text-center text-xs text-[var(--text-muted)]">
              <FileText className="h-10 w-10 text-[var(--status-warn)]" />
              <span>媒体预览加载失败，请尝试下载原文件查看</span>
            </div>
          ) : isVideo ? (
            <video key={src} src={src} controls autoPlay playsInline onError={() => setMediaLoadError(true)} className="max-h-[54vh] w-full rounded-lg object-contain" />
          ) : isAudio ? (
            <div className="flex w-full max-w-md flex-col items-center gap-3 py-8">
              <div className="flex h-14 w-14 items-center justify-center rounded-2xl bg-[var(--accent-soft)] text-[var(--accent)]">
                <Music className="h-7 w-7" />
              </div>
              <audio key={src} src={src} controls autoPlay onError={() => setMediaLoadError(true)} className="w-full" />
            </div>
          ) : isImage ? (
            <img key={src} src={src} alt={asset.filename} onError={() => setMediaLoadError(true)} className="max-h-[54vh] rounded-lg object-contain" />
          ) : (
            <div className="flex flex-col items-center gap-2 py-10 text-center">
              {asset.asset_type === 'archive' ? (
                <FileArchive className="h-10 w-10 text-[var(--text-muted)]" />
              ) : (
                <FileText className="h-10 w-10 text-[var(--text-muted)]" />
              )}
              <p className="text-xs font-medium text-[var(--text-secondary)]">该资产类型为「{asset.asset_type || asset.mime_type}」，暂不支持在线预览</p>
              <p className="text-[11px] text-[var(--text-muted)]">可点击下方「下载原文件」保存到本地查看</p>
            </div>
          )}
        </div>

        <div className="flex items-center justify-between gap-2">
          <span className="font-mono text-[11px] text-[var(--text-muted)]">{asset.mime_type || asset.asset_type}</span>
          <a
            href={downloadSrc}
            download={asset.filename}
            className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--accent)] hover:text-[var(--accent)]"
          >
            <Download className="h-3.5 w-3.5" />
            <span>下载原文件</span>
          </a>
        </div>

        <dl className="grid grid-cols-2 gap-2.5 text-xs sm:grid-cols-4">
          <div className="rounded-xl bg-[var(--bg-elevated)] p-2.5">
            <dt className="text-[11px] text-[var(--text-muted)]">体积 / 格式</dt>
            <dd className="mt-0.5 font-mono font-semibold text-[var(--text-primary)]">{formatBytes(asset.file_size)}</dd>
          </div>
          <div className="rounded-xl bg-[var(--bg-elevated)] p-2.5">
            <dt className="text-[11px] text-[var(--text-muted)]">分辨率 / 时长</dt>
            <dd className="mt-0.5 font-mono font-semibold text-[var(--text-primary)]">
              {asset.width && asset.height ? `${asset.width}×${asset.height}` : formatDuration(asset.duration_sec)}
            </dd>
          </div>
          <div className="rounded-xl bg-[var(--bg-elevated)] p-2.5">
            <dt className="text-[11px] text-[var(--text-muted)]">来源模块 / 引用数</dt>
            <dd className="mt-0.5 font-mono font-semibold text-[var(--text-primary)]">
              {asset.module_label || asset.source_tag || '--'}
              {asset.sub_mode_label ? ` (${asset.sub_mode_label})` : ''} · {asset.ref_count ?? 0} 引用
            </dd>
          </div>
          <div className="rounded-xl bg-[var(--bg-elevated)] p-2.5">
            <dt className="text-[11px] text-[var(--text-muted)]">{asset.library_scope === 'output' ? '生成时间' : '上传时间'}</dt>
            <dd className="mt-0.5 font-mono text-[11px] text-[var(--text-primary)]">{formatDateTime(asset.created_at)}</dd>
          </div>
        </dl>

        {(asset.prompt || asset.negative_prompt || asset.task_title) && (
          <div className="space-y-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3 text-xs">
            <div className="flex items-center justify-between gap-2">
              <span className="font-medium text-[var(--text-secondary)]">
                提示词 / 生成指令{asset.task_title ? ` · ${asset.task_title}` : ''}
              </span>
              {asset.prompt && (
                <button
                  type="button"
                  onClick={() => void handleCopyPrompt(asset.prompt || '')}
                  className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-0.5 text-[11px] text-[var(--text-primary)] hover:border-[var(--accent)]"
                >
                  {copiedPrompt ? <Check className="h-3 w-3 text-[var(--status-ok)]" /> : <Copy className="h-3 w-3" />}
                  <span>{copiedPrompt ? '已复制' : '复制提示词'}</span>
                </button>
              )}
            </div>
            {asset.prompt && (
              <p className="whitespace-pre-wrap break-words leading-relaxed text-[var(--text-primary)]">
                {asset.prompt}
              </p>
            )}
            {asset.negative_prompt && (
              <p className="border-t border-[var(--border-subtle)] pt-2 text-[11px] text-[var(--text-muted)]">
                负向提示词：{asset.negative_prompt}
              </p>
            )}
          </div>
        )}
      </div>
    </AdminModal>
  );
};
