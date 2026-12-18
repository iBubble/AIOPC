import React from 'react';
import { Music } from 'lucide-react';
import type { AdminMediaAssetItem } from '@/types/adminResources';
import { AdminModal } from '../shared/AdminModal';
import { formatBytes, formatDateTime, formatDuration, normalizeMediaSrc } from '../shared/formatUtils';

interface MediaPreviewModalProps {
  asset: AdminMediaAssetItem | null;
  onClose: () => void;
}

/** 全站媒体素材在线预览弹窗（支持图片、视频、音频） */
export const MediaPreviewModal: React.FC<MediaPreviewModalProps> = ({ asset, onClose }) => {
  if (!asset) return null;

  const isVideo = asset.asset_type === 'video' || asset.mime_type.startsWith('video/');
  const isAudio = asset.asset_type === 'audio' || asset.mime_type.startsWith('audio/');
  const src = normalizeMediaSrc(asset.url || `/api/v1/assets/${encodeURIComponent(asset.id)}/download?inline=1`);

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
          {isVideo ? (
            <video key={src} src={src} controls autoPlay playsInline className="max-h-[54vh] w-full rounded-lg object-contain" />
          ) : isAudio ? (
            <div className="flex w-full max-w-md flex-col items-center gap-3 py-8">
              <div className="flex h-14 w-14 items-center justify-center rounded-2xl bg-[var(--accent-soft)] text-[var(--accent)]">
                <Music className="h-7 w-7" />
              </div>
              <audio key={src} src={src} controls autoPlay className="w-full" />
            </div>
          ) : (
            <img src={src} alt={asset.filename} className="max-h-[54vh] rounded-lg object-contain" />
          )}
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
            <dt className="text-[11px] text-[var(--text-muted)]">来源 / 引用数</dt>
            <dd className="mt-0.5 font-mono font-semibold text-[var(--text-primary)]">
              {asset.source_tag || '--'} · {asset.ref_count ?? 0} 引用
            </dd>
          </div>
          <div className="rounded-xl bg-[var(--bg-elevated)] p-2.5">
            <dt className="text-[11px] text-[var(--text-muted)]">上传时间</dt>
            <dd className="mt-0.5 font-mono text-[11px] text-[var(--text-primary)]">{formatDateTime(asset.created_at)}</dd>
          </div>
        </dl>
      </div>
    </AdminModal>
  );
};
