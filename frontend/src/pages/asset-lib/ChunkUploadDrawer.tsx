import React, { useRef, useState } from 'react';
import { CheckCircle2, Loader2, UploadCloud, X, XCircle } from 'lucide-react';
import { uploadFileChunked, type UploadProgress } from '@/lib/uploader';
import { useEscapeKey } from '@/lib/useEscapeKey';
import { formatBytes } from './types';

interface UploadTaskItem {
  key: string;
  file: File;
  status: 'uploading' | 'done' | 'error';
  progress?: UploadProgress;
  error?: string;
  controller: AbortController;
}

interface ChunkUploadDrawerProps {
  open: boolean;
  onClose: () => void;
  onUploaded: () => void;
}

/** 多文件 10MB 分片上传弹窗（支持并发队列、分片进度条与单文件取消） */
export const ChunkUploadDrawer: React.FC<ChunkUploadDrawerProps> = ({ open, onClose, onUploaded }) => {
  const [queue, setQueue] = useState<UploadTaskItem[]>([]);
  const inputRef = useRef<HTMLInputElement | null>(null);
  useEscapeKey(open, onClose);
  if (!open) return null;

  const startFiles = (fileList: FileList | null) => {
    if (!fileList || fileList.length === 0) return;
    Array.from(fileList).forEach((file) => {
      const key = `${file.name}-${file.size}-${Date.now()}-${Math.random()}`;
      const controller = new AbortController();
      setQueue((prev) => [{ key, file, status: 'uploading', controller }, ...prev]);

      const ext = file.name.split('.').pop()?.toLowerCase() ?? '';
      const isAudio =
        file.type.startsWith('audio/') || ['mp3', 'wav', 'flac', 'ogg', 'm4a', 'aac'].includes(ext);
      const isImage =
        file.type.startsWith('image/') || ['png', 'jpg', 'jpeg', 'webp', 'gif', 'bmp'].includes(ext);

      void uploadFileChunked({
        file,
        category: isAudio ? 'audio' : isImage ? 'image' : 'video',
        signal: controller.signal,
        onProgress: (prog) => {
          setQueue((prev) => prev.map((it) => (it.key === key ? { ...it, progress: prog } : it)));
        },
      })
        .then(() => {
          setQueue((prev) => prev.map((it) => (it.key === key ? { ...it, status: 'done' } : it)));
          onUploaded();
        })
        .catch((err) => {
          const msg = err instanceof Error ? err.message : '上传失败';
          setQueue((prev) => prev.map((it) => (it.key === key ? { ...it, status: 'error', error: msg } : it)));
        });
    });
    if (inputRef.current) inputRef.current.value = '';
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] p-4" onClick={onClose}>
      <div
        onClick={(e) => e.stopPropagation()}
        className="studio-card w-full max-w-xl rounded-2xl p-5 space-y-4"
        style={{ boxShadow: 'var(--shadow-popover)' }}
      >
        <div className="flex items-center justify-between">
          <div>
            <h3 className="text-sm font-semibold text-[var(--text-primary)]">10MB 分片上传素材</h3>
            <p className="text-[11px] text-[var(--text-secondary)]">支持多选视频、图片与音频，自动断点续传与指数退避重试</p>
          </div>
          <button type="button" onClick={onClose} className="text-[var(--text-muted)] hover:text-[var(--text-primary)]">
            <X className="h-4 w-4" />
          </button>
        </div>

        <div
          onClick={() => inputRef.current?.click()}
          className="cursor-pointer rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-elevated)] p-6 text-center hover:border-[var(--accent)]"
        >
          <input ref={inputRef} type="file" multiple accept="video/*,image/*,audio/*" onChange={(e) => startFiles(e.target.files)} className="hidden" />
          <UploadCloud className="mx-auto h-7 w-7 text-[var(--accent)]" />
          <p className="mt-2 text-xs font-medium text-[var(--text-primary)]">点击选择多个本地文件（单分片 10MB）</p>
          <p className="mt-0.5 text-[11px] text-[var(--text-muted)]">MP4 / MOV / MKV / PNG / JPG / WebP / WAV / MP3</p>
        </div>

        {queue.length > 0 && (
          <div className="max-h-60 space-y-2 overflow-y-auto pr-1">
            {queue.map((item) => (
              <div key={item.key} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3 space-y-1.5">
                <div className="flex items-center justify-between gap-2 text-xs">
                  <span className="truncate font-medium text-[var(--text-primary)]">{item.file.name}</span>
                  <div className="flex shrink-0 items-center gap-2">
                    <span className="font-mono text-[10px] text-[var(--text-muted)]">{formatBytes(item.file.size)}</span>
                    {item.status === 'uploading' && (
                      <button type="button" onClick={() => item.controller.abort()} className="text-[11px] text-[var(--status-err)]">
                        取消
                      </button>
                    )}
                    {item.status === 'done' && <CheckCircle2 className="h-4 w-4 text-[var(--status-ok)]" />}
                    {item.status === 'error' && <XCircle className="h-4 w-4 text-[var(--status-err)]" />}
                  </div>
                </div>
                {item.status === 'uploading' && (
                  <>
                    <div className="flex justify-between font-mono text-[10px] text-[var(--text-muted)]">
                      <span className="inline-flex items-center gap-1">
                        <Loader2 className="h-3 w-3 animate-spin text-[var(--accent)]" />
                        分片 {item.progress?.completedChunks ?? 0}/{item.progress?.totalChunks ?? 1}
                      </span>
                      <span>{item.progress?.percent ?? 0}%</span>
                    </div>
                    <div className="h-1.5 overflow-hidden rounded-full bg-[var(--bg-input)]">
                      <div className="h-full bg-[var(--accent)] transition-[width]" style={{ width: `${item.progress?.percent ?? 0}%` }} />
                    </div>
                  </>
                )}
                {item.error && <p className="text-[11px] text-[var(--status-err)]">{item.error}</p>}
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  );
};
