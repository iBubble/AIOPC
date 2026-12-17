import React, { useEffect, useState } from 'react';
import { FolderOpen, Upload, X } from 'lucide-react';
import { AssetLibraryPicker } from '@/components/common/AssetLibraryPicker';
import { uploadFileChunked } from '@/lib/uploader';
import type { ExtractType, LongSideOption, WindowSecOption } from './types';

interface MotionImportModalProps {
  open: boolean;
  onClose: () => void;
  onSubmit: (payload: {
    name: string;
    template_type: ExtractType;
    output_asset_id?: string;
    long_side: LongSideOption;
    window_sec: WindowSecOption;
  }) => Promise<void>;
}

/**
 * 导入已有白模 / 深度动作模板弹窗，支持 10MB 分片上传
 */
export const MotionImportModal: React.FC<MotionImportModalProps> = ({ open, onClose, onSubmit }) => {
  const [name, setName] = useState('');
  const [templateType, setTemplateType] = useState<ExtractType>('white_model');
  const [longSide, setLongSide] = useState<LongSideOption>(768);
  const [windowSec, setWindowSec] = useState<WindowSecOption>(5);
  const [sourceMode, setSourceMode] = useState<'upload' | 'library'>('upload');
  const [assetId, setAssetId] = useState<string | undefined>(undefined);
  const [fileName, setFileName] = useState('');
  const [uploadPct, setUploadPct] = useState<number>(0);
  const [uploading, setUploading] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!open) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [open, onClose]);

  if (!open) return null;

  const handleFileChange = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    setUploading(true);
    setError('');
    try {
      const asset = await uploadFileChunked({
        file,
        category: 'motion_template',
        onProgress: (p) => setUploadPct(p.percent),
      });
      setAssetId(asset.id);
      setFileName(file.name);
      if (!name.trim()) setName(file.name.replace(/\.[^.]+$/, ''));
    } catch (err) {
      setError(err instanceof Error ? err.message : '白模视频分片上传失败，请检查登录状态后重试');
    } finally {
      setUploading(false);
    }
  };

  const handleConfirm = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!name.trim()) {
      setError('请输入动作模板名称');
      return;
    }
    if (!assetId) {
      setError('请先上传有效的白模或深度 MP4 视频素材');
      return;
    }
    setSubmitting(true);
    setError('');
    try {
      await onSubmit({
        name: name.trim(),
        template_type: templateType,
        output_asset_id: assetId,
        long_side: longSide,
        window_sec: windowSec,
      });
      setName('');
      setFileName('');
      setAssetId(undefined);
      setUploadPct(0);
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : '导入动作模板失败');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div
      onClick={onClose}
      className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] p-4"
    >
      <div
        onClick={(e) => e.stopPropagation()}
        className="studio-card w-full max-w-md rounded-2xl p-5 shadow-[var(--shadow-popover)]"
      >
        <div className="mb-4 flex items-center justify-between">
          <h3 className="text-base font-semibold text-[var(--text-primary)]">导入已有白模 / 深度素材</h3>
          <button
            type="button"
            onClick={onClose}
            className="rounded-lg p-1 text-[var(--text-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <form onSubmit={handleConfirm} className="space-y-4">
          <div>
            <label className="mb-1.5 block text-xs font-medium text-[var(--text-secondary)]">模板名称</label>
            <input
              type="text"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="例如：女装走秀正面转身·白模"
              className="studio-input w-full rounded-xl px-3 py-2 text-sm"
            />
          </div>

          <div className="grid grid-cols-3 gap-2">
            <div>
              <label className="mb-1 block text-xs text-[var(--text-secondary)]">素材类型</label>
              <select
                value={templateType}
                onChange={(e) => setTemplateType(e.target.value as ExtractType)}
                className="studio-input w-full rounded-lg px-2.5 py-2 text-xs"
              >
                <option value="white_model">人体白模</option>
                <option value="depth">时序深度</option>
              </select>
            </div>
            <div>
              <label className="mb-1 block text-xs text-[var(--text-secondary)]">长边分辨率</label>
              <select
                value={longSide}
                onChange={(e) => setLongSide(Number(e.target.value) as LongSideOption)}
                className="studio-input w-full rounded-lg px-2.5 py-2 text-xs"
              >
                <option value={512}>512 px</option>
                <option value={768}>768 px</option>
              </select>
            </div>
            <div>
              <label className="mb-1 block text-xs text-[var(--text-secondary)]">采样窗口</label>
              <select
                value={windowSec}
                onChange={(e) => setWindowSec(Number(e.target.value) as WindowSecOption)}
                className="studio-input w-full rounded-lg px-2.5 py-2 text-xs"
              >
                <option value={5}>5 秒</option>
                <option value={8}>8 秒</option>
              </select>
            </div>
          </div>

          <div className="space-y-2">
            <div className="flex items-center justify-between">
              <span className="text-xs font-medium text-[var(--text-secondary)]">视频素材来源</span>
              <div className="inline-flex rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-input)] p-0.5 text-[11px]">
                <button
                  type="button"
                  onClick={() => setSourceMode('upload')}
                  className={`rounded-md px-2 py-0.5 font-medium ${
                    sourceMode === 'upload' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'
                  }`}
                >
                  本地上传
                </button>
                <button
                  type="button"
                  onClick={() => setSourceMode('library')}
                  className={`inline-flex items-center gap-1 rounded-md px-2 py-0.5 font-medium ${
                    sourceMode === 'library' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'
                  }`}
                >
                  <FolderOpen className="h-3 w-3" />素材库选取
                </button>
              </div>
            </div>

            {sourceMode === 'upload' ? (
              <label className="flex cursor-pointer flex-col items-center justify-center rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-input)] p-4 text-center hover:border-[var(--accent)]">
                <Upload className="mb-1.5 h-5 w-5 text-[var(--accent)]" />
                <span className="text-xs font-medium text-[var(--text-primary)]">
                  {fileName || '点击选择白模 / 深度 MP4 视频（10MB 分片上传）'}
                </span>
                {uploading && <span className="mt-1 font-mono text-[11px] text-[var(--accent)]">上传中 {uploadPct}%</span>}
                <input type="file" accept="video/*" onChange={handleFileChange} className="hidden" />
              </label>
            ) : (
              <AssetLibraryPicker
                category="video"
                selectedId={assetId ?? null}
                onSelect={(asset) => {
                  setAssetId(asset.id);
                  setFileName(asset.filename || asset.id);
                  if (!name.trim() && asset.filename) setName(asset.filename.replace(/\.[^.]+$/, ''));
                  setError('');
                }}
                gridClassName="grid-cols-2"
                maxHeightClass="max-h-52"
                emptyText="素材库暂无视频，请先本地上传"
              />
            )}
          </div>

          {error && <p className="text-xs text-[var(--status-warn)]">{error}</p>}

          <div className="flex justify-end gap-2 pt-2">
            <button
              type="button"
              onClick={onClose}
              className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-1.5 text-xs font-medium text-[var(--text-secondary)]"
            >
              取消
            </button>
            <button
              type="submit"
              disabled={submitting || uploading}
              className="rounded-lg bg-[var(--accent)] px-4 py-1.5 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
            >
              {submitting ? '导入中...' : '确认导入'}
            </button>
          </div>
        </form>
      </div>
    </div>
  );
};
