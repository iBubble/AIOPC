import React, { useRef, useState } from 'react';
import { CheckCircle2, FileAudio, FileVideo, FolderOpen, Image as ImageIcon, Loader2, Upload, X } from 'lucide-react';
import { AssetLibraryPickerModal } from '@/components/common/AssetLibraryPickerModal';
import { uploadFileChunked, uploadFileDirect } from '@/lib/uploader';
import type { MediaAsset } from '@/types/api';
import { normalizeMediaUrl } from './types';

const KIND_LABEL: Record<'image' | 'audio' | 'video', string> = {
  image: '图片',
  audio: '音频',
  video: '视频',
};

export interface UploadedRef {
  assetId: string;
  filename: string;
  size: number;
  previewUrl?: string;
  rawFile?: File;
}

interface MediaUploadFieldProps {
  label: string;
  hint?: string;
  accept: string;
  kind: 'image' | 'audio' | 'video';
  maxMb?: number;
  value: UploadedRef | null;
  onChange: (next: UploadedRef | null) => void;
  purple?: boolean;
}

export const MediaUploadField: React.FC<MediaUploadFieldProps> = ({
  label,
  hint,
  accept,
  kind,
  maxMb = 150,
  value,
  onChange,
  purple = false,
}) => {
  const inputRef = useRef<HTMLInputElement | null>(null);
  const [progress, setProgress] = useState<number | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [pickerOpen, setPickerOpen] = useState(false);

  const handleFile = async (file: File) => {
    if (file.size > maxMb * 1024 * 1024) {
      setError(`文件超出 ${maxMb}MB 限制`);
      return;
    }
    setError(null);
    setProgress(5);
    const localPreview = kind === 'image' ? URL.createObjectURL(file) : undefined;
    try {
      let asset: MediaAsset;
      if (file.size > 10 * 1024 * 1024) {
        asset = await uploadFileChunked({
          file,
          category: `dh_${kind}`,
          onProgress: (p) => setProgress(p.percent),
        });
      } else {
        setProgress(40);
        asset = await uploadFileDirect(file, `dh_${kind}`);
        setProgress(100);
      }
      onChange({
        assetId: asset.id,
        filename: asset.filename || file.name,
        size: asset.size || file.size,
        previewUrl: normalizeMediaUrl(asset.url) || localPreview || (kind !== 'image' ? URL.createObjectURL(file) : undefined),
        rawFile: file,
      });
    } catch (err) {
      setError(err instanceof Error ? err.message : '上传失败，请重试');
    } finally {
      window.setTimeout(() => setProgress(null), 400);
    }
  };

  const Icon = kind === 'image' ? ImageIcon : kind === 'audio' ? FileAudio : FileVideo;
  const accentBorder = purple ? 'hover:border-[var(--avatar-border)]' : 'hover:border-[var(--accent-border)]';

  return (
    <div>
      <div className="mb-1.5 flex items-center justify-between gap-2">
        <label className="text-xs font-medium text-[var(--text-secondary)]">{label}</label>
        <div className="flex items-center gap-2">
          {hint && <span className="text-[11px] text-[var(--text-muted)]">{hint}</span>}
          <button
            type="button"
            onClick={() => setPickerOpen(true)}
            className={`inline-flex items-center gap-1 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-0.5 text-[11px] font-medium ${
              purple
                ? 'text-[var(--avatar-accent)] hover:border-[var(--avatar-border)]'
                : 'text-[var(--accent)] hover:border-[var(--accent-border)]'
            }`}
          >
            <FolderOpen className="h-3 w-3" />
            <span>从素材库选择</span>
          </button>
        </div>
      </div>

      <input
        ref={inputRef}
        type="file"
        accept={accept}
        className="hidden"
        onChange={(e) => {
          const f = e.target.files?.[0];
          if (f) void handleFile(f);
          e.target.value = '';
        }}
      />

      {value ? (
        <div className="flex items-center gap-3 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-2.5">
          {value.previewUrl && kind === 'image' ? (
            <img src={value.previewUrl} alt={value.filename} className="h-11 w-11 rounded-lg object-cover" />
          ) : (
            <div className="flex h-10 w-10 items-center justify-center rounded-lg bg-[var(--bg-surface)] text-[var(--status-ok)]">
              <CheckCircle2 className="h-5 w-5" />
            </div>
          )}
          <div className="min-w-0 flex-1">
            <div className="truncate text-xs font-medium text-[var(--text-primary)]">{value.filename}</div>
            <div className="font-mono text-[10px] text-[var(--text-muted)]">
              {(value.size / 1024 / 1024).toFixed(2)} MB · {value.assetId}
            </div>
          </div>
          <button
            type="button"
            onClick={() => onChange(null)}
            className="rounded-lg p-1.5 text-[var(--text-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--status-err)]"
          >
            <X className="h-4 w-4" />
          </button>
        </div>
      ) : (
        <button
          type="button"
          onClick={() => inputRef.current?.click()}
          disabled={progress !== null}
          className={`flex w-full items-center justify-center gap-2 rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-input)] px-3 py-3.5 text-xs text-[var(--text-secondary)] transition-colors ${accentBorder}`}
        >
          {progress !== null ? (
            <>
              <Loader2 className="h-4 w-4 animate-spin text-[var(--accent)]" />
              <span className="font-mono">分片上传中 {progress}%</span>
            </>
          ) : (
            <>
              <Icon className="h-4 w-4 text-[var(--text-muted)]" />
              <Upload className="h-3.5 w-3.5" />
              <span>点击上传（大文件自动 10MB 分片续传，≤{maxMb}MB）</span>
            </>
          )}
        </button>
      )}

      <AssetLibraryPickerModal
        open={pickerOpen}
        title={`从素材库选择${KIND_LABEL[kind]}`}
        category={kind}
        selectedId={value?.assetId ?? null}
        emptyText={`素材库暂无${KIND_LABEL[kind]}，请先点击上传或前往素材库导入`}
        onClose={() => setPickerOpen(false)}
        onSelect={(asset) => {
          const previewSource = kind === 'image' ? asset.thumbnail_url || asset.url : asset.url;
          onChange({
            assetId: asset.id,
            filename: asset.filename || asset.id,
            size: asset.size ?? 0,
            previewUrl: normalizeMediaUrl(previewSource) || undefined,
          });
        }}
      />

      {error && <p className="mt-1 text-[11px] text-[var(--status-err)]">{error}</p>}
    </div>
  );
};
