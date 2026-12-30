import React, { useRef, useState } from 'react';
import { FolderOpen, Loader2, UploadCloud, X } from 'lucide-react';
import { AssetLibraryPickerModal } from '@/components/common/AssetLibraryPickerModal';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { api } from '@/lib/api';
import { uploadFileChunked, type UploadProgress } from '@/lib/uploader';
import { useEscapeKey } from '@/lib/useEscapeKey';

interface MotionCreateModalProps {
  mode: 'from-video' | 'import' | null;
  onClose: () => void;
  onCreated: () => void;
}

/** 视频模板库两大创建入口弹窗：① 从彩色原片制白模 ② 导入已有白模 */
export const MotionCreateModal: React.FC<MotionCreateModalProps> = ({ mode, onClose, onCreated }) => {
  const [name, setName] = useState('');
  const [longSide, setLongSide] = useState<512 | 768>(512);
  const [windowSec, setWindowSec] = useState<5 | 8>(5);
  const [assetId, setAssetId] = useState('');
  const [filename, setFilename] = useState('');
  const [sourceVideoAssetId, setSourceVideoAssetId] = useState('');
  const [uploadProg, setUploadProg] = useState<UploadProgress | null>(null);
  const [uploading, setUploading] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [pickerTarget, setPickerTarget] = useState<'main' | 'source' | null>(null);
  const inputRef = useRef<HTMLInputElement | null>(null);
  useEscapeKey(Boolean(mode) && !pickerTarget, onClose);
  if (!mode) return null;

  const isFromVideo = mode === 'from-video';

  const handleUpload = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    setUploading(true);
    setError(null);
    try {
      const asset = await uploadFileChunked({ file, category: isFromVideo ? 'motion_source' : 'motion_white_model', onProgress: setUploadProg });
      setAssetId(asset.id);
      setFilename(asset.filename || file.name);
      if (!name) setName(file.name.replace(/\.[^.]+$/, ''));
    } catch (err) {
      setError(err instanceof Error ? err.message : '视频上传失败');
    } finally {
      setUploading(false);
      if (inputRef.current) inputRef.current.value = '';
    }
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!assetId) return setError(isFromVideo ? '请先上传彩色原片视频' : '请先上传已有白模视频');
    setSubmitting(true);
    setError(null);
    try {
      if (isFromVideo) {
        await api.post('/api/v1/motion-templates/from-video', { name: name.trim() || filename, video_asset_id: assetId, long_side: longSide, window_sec: windowSec });
      } else {
        await api.post('/api/v1/motion-templates/import', { name: name.trim() || filename, asset_id: assetId, source_video_asset_id: sourceVideoAssetId.trim() || undefined, template_type: 'white_model' });
      }
      setName('');
      setAssetId('');
      setFilename('');
      setUploadProg(null);
      onCreated();
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : '创建白模模板失败');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] p-4" onClick={onClose}>
      <form onSubmit={handleSubmit} onClick={(e) => e.stopPropagation()} className="studio-card w-full max-w-lg rounded-2xl p-5 space-y-3.5" style={{ boxShadow: 'var(--shadow-popover)' }}>
        <div className="flex items-center justify-between">
          <h3 className="text-sm font-semibold text-[var(--text-primary)]">{isFromVideo ? '从彩色原片制白模' : '导入已有白模视频'}</h3>
          <button type="button" onClick={onClose} className="text-[var(--text-muted)]"><X className="h-4 w-4" /></button>
        </div>
        <input value={name} onChange={(e) => setName(e.target.value)} placeholder="白模动作模板名称（如：正面口播自然手势 5s）" className="studio-input w-full rounded-xl px-3 py-2 text-xs" />
        <div className="rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-elevated)] p-3.5 text-center">
          <input ref={inputRef} type="file" accept="video/*" onChange={handleUpload} className="hidden" />
          <UploadCloud className="mx-auto h-5 w-5 text-[var(--accent)]" />
          <p className="mt-1 text-xs text-[var(--text-secondary)]">{filename ? `已选：${filename}` : isFromVideo ? '上传彩色动作原片（10MB 分片上传）或从素材库选择' : '上传已有白模 MP4 或从素材库选择'}</p>
          <div className="mt-2 flex flex-wrap items-center justify-center gap-2">
            <button type="button" disabled={uploading} onClick={() => inputRef.current?.click()} className="rounded-lg bg-[var(--accent)] px-3 py-1.5 text-xs font-medium text-[var(--accent-fg)] disabled:opacity-50">
              {uploading ? '分片上传中...' : '选择本地视频'}
            </button>
            <button
              type="button"
              onClick={() => setPickerTarget('main')}
              className="inline-flex items-center gap-1 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-1.5 text-xs font-medium text-[var(--accent)] hover:opacity-90"
            >
              <FolderOpen className="h-3.5 w-3.5" /> 从素材库选择
            </button>
          </div>
          {uploadProg && <div className="mt-2 h-1.5 overflow-hidden rounded-full bg-[var(--bg-input)]"><div className="h-full bg-[var(--accent)]" style={{ width: `${uploadProg.percent}%` }} /></div>}
        </div>
        {isFromVideo ? (
          <div className="grid grid-cols-2 gap-3">
            <div className="space-y-1">
              <span className="text-[11px] text-[var(--text-secondary)]">提取长边分辨率</span>
              <div className="grid grid-cols-2 gap-1.5">
                {([512, 768] as const).map((sz) => (
                  <button key={sz} type="button" onClick={() => setLongSide(sz)} className={`rounded-lg border py-1.5 font-mono text-xs ${longSide === sz ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'}`}>{sz}px</button>
                ))}
              </div>
            </div>
            <div className="space-y-1">
              <span className="text-[11px] text-[var(--text-secondary)]">切片采样窗口</span>
              <div className="grid grid-cols-2 gap-1.5">
                {([5, 8] as const).map((sec) => (
                  <button key={sec} type="button" onClick={() => setWindowSec(sec)} className={`rounded-lg border py-1.5 font-mono text-xs ${windowSec === sec ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'}`}>{sec}s</button>
                ))}
              </div>
            </div>
          </div>
        ) : (
          <div className="flex items-center gap-2">
            <input value={sourceVideoAssetId} onChange={(e) => setSourceVideoAssetId(e.target.value)} placeholder="可选：关联原始彩色视频资产 ID（用于保留原片与原声）" className="studio-input min-w-0 flex-1 rounded-xl px-3 py-2 text-xs" />
            <button
              type="button"
              onClick={() => setPickerTarget('source')}
              className="inline-flex shrink-0 items-center gap-1 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-2 text-xs font-medium text-[var(--accent)] hover:border-[var(--accent-border)]"
            >
              <FolderOpen className="h-3.5 w-3.5" /> 选原片
            </button>
          </div>
        )}
        {error && <div className="rounded-lg bg-[var(--status-err-soft)] px-3 py-2 text-xs text-[var(--status-err)]">{error}</div>}
        <div className="flex justify-end gap-2">
          <button type="button" onClick={onClose} className="rounded-lg border border-[var(--border-subtle)] px-3.5 py-1.5 text-xs text-[var(--text-secondary)]">取消</button>
          <button type="submit" disabled={submitting || uploading || !assetId} className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--accent)] px-4 py-1.5 text-xs font-semibold text-[var(--accent-fg)] disabled:opacity-50">
            {submitting && <Loader2 className="h-3.5 w-3.5 animate-spin" />} {isFromVideo ? '开始提取白模' : '确认导入白模'}
            {isFromVideo && <PointsCostBadge pricingKey="character_lib" variant="on-accent" />}
          </button>
        </div>
      </form>
      <AssetLibraryPickerModal
        open={pickerTarget !== null}
        title={pickerTarget === 'source' ? '从素材库选择关联彩色原片' : isFromVideo ? '从素材库选择彩色动作原片' : '从素材库选择白模视频'}
        category="video"
        selectedId={pickerTarget === 'source' ? sourceVideoAssetId || null : assetId || null}
        onClose={() => setPickerTarget(null)}
        onSelect={(asset) => {
          if (pickerTarget === 'source') {
            setSourceVideoAssetId(asset.id);
          } else {
            setAssetId(asset.id);
            setFilename(asset.filename || asset.id);
            if (!name) setName((asset.filename || asset.id).replace(/\.[^.]+$/, ''));
          }
        }}
      />
    </div>
  );
};
