import React, { useRef, useState } from 'react';
import { UploadCloud, X } from 'lucide-react';
import { AssetLibraryPicker } from '@/components/common/AssetLibraryPicker';
import { uploadFileChunked, type UploadProgress } from '@/lib/uploader';
import type { MediaAsset } from '@/types/api';

interface SourceVideoPickerProps {
  selectedAsset: MediaAsset | null;
  onSelect: (asset: MediaAsset) => void;
  onUploadingChange: (busy: boolean) => void;
  onNotify: (msg: { kind: 'ok' | 'err'; text: string } | null) => void;
}

/** 源视频选取器：支持 10MB 分片上传与可视化素材库视频挑选（选前缩略图与一键播放预览） */
export const SourceVideoPicker: React.FC<SourceVideoPickerProps> = ({ selectedAsset, onSelect, onUploadingChange, onNotify }) => {
  const [mode, setMode] = useState<'upload' | 'library'>('upload');
  const [uploading, setUploading] = useState(false);
  const [progress, setProgress] = useState<UploadProgress | null>(null);
  const abortRef = useRef<AbortController | null>(null);
  const inputRef = useRef<HTMLInputElement | null>(null);

  const handleFile = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    onNotify(null);
    setUploading(true);
    onUploadingChange(true);
    const ctrl = new AbortController();
    abortRef.current = ctrl;
    try {
      const asset = await uploadFileChunked({ file, category: 'video_hd_source', signal: ctrl.signal, onProgress: setProgress });
      onSelect(asset);
      onNotify({ kind: 'ok', text: `10MB 分片上传完成：${asset.filename || file.name}` });
    } catch (err) {
      onNotify({ kind: 'err', text: err instanceof Error ? err.message : '视频上传失败' });
    } finally {
      setUploading(false);
      onUploadingChange(false);
      abortRef.current = null;
      if (inputRef.current) inputRef.current.value = '';
    }
  };

  return (
    <div className="space-y-2.5">
      <div className="flex items-center justify-between">
        <span className="text-xs font-medium text-[var(--text-secondary)]">源视频输入</span>
        <div className="inline-flex rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-input)] p-0.5 text-xs">
          {([['upload', '10MB 分片上传'], ['library', '从素材库选择']] as const).map(([k, label]) => (
            <button key={k} type="button" onClick={() => setMode(k)} className={`rounded-md px-2.5 py-1 font-medium ${mode === k ? 'bg-[var(--bg-surface)] text-[var(--text-primary)]' : 'text-[var(--text-secondary)]'}`}>
              {label}
            </button>
          ))}
        </div>
      </div>

      {mode === 'upload' ? (
        <div className="rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-elevated)] p-3.5 text-center">
          <input ref={inputRef} type="file" accept="video/*" onChange={handleFile} className="hidden" />
          <UploadCloud className="mx-auto h-5 w-5 text-[var(--accent)]" />
          <p className="mt-1 text-xs text-[var(--text-secondary)]">MP4 / MOV / MKV / WebM · 自动断点续传</p>
          <div className="mt-2 flex justify-center gap-2">
            <button type="button" disabled={uploading} onClick={() => inputRef.current?.click()} className="rounded-lg bg-[var(--accent)] px-3 py-1.5 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-60">
              {uploading ? '分片上传中...' : '选择源视频'}
            </button>
            {uploading && (
              <button type="button" onClick={() => abortRef.current?.abort()} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] px-2.5 py-1.5 text-xs text-[var(--status-err)]">
                <X className="h-3.5 w-3.5" /> 取消
              </button>
            )}
          </div>
          {progress && (
            <div className="mt-2.5 space-y-1 text-left">
              <div className="flex justify-between font-mono text-[11px] text-[var(--text-muted)]">
                <span>分片 {progress.completedChunks}/{progress.totalChunks}</span>
                <span>{progress.percent}%</span>
              </div>
              <div className="h-1.5 overflow-hidden rounded-full bg-[var(--bg-input)]">
                <div className="h-full bg-[var(--accent)] transition-[width]" style={{ width: `${progress.percent}%` }} />
              </div>
            </div>
          )}
        </div>
      ) : (
        <AssetLibraryPicker
          category="video"
          selectedId={selectedAsset?.id ?? null}
          onSelect={onSelect}
          gridClassName="grid-cols-2"
          maxHeightClass="max-h-64"
          showSelectedSummary={false}
          emptyText="暂无可选视频素材，可切换「10MB 分片上传」先上传源视频"
        />
      )}

      {selectedAsset && (
        <div className="flex items-center justify-between gap-2 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-1.5 text-xs">
          <span className="truncate font-medium text-[var(--text-primary)]">已选：{selectedAsset.filename || selectedAsset.id}</span>
          <span className="ml-2 shrink-0 font-mono text-[11px] text-[var(--accent)]">
            {selectedAsset.width && selectedAsset.height ? `${selectedAsset.width}×${selectedAsset.height}` : selectedAsset.id}
          </span>
        </div>
      )}
    </div>
  );
};
