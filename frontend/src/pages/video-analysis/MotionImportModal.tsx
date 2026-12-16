import React, { useState } from 'react';
import { Upload, X } from 'lucide-react';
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
  const [assetId, setAssetId] = useState<string | undefined>(undefined);
  const [fileName, setFileName] = useState('');
  const [uploadPct, setUploadPct] = useState<number>(0);
  const [uploading, setUploading] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');

  if (!open) return null;

  const handleFileChange = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    setFileName(file.name);
    if (!name.trim()) setName(file.name.replace(/\.[^.]+$/, ''));
    setUploading(true);
    setError('');
    try {
      const asset = await uploadFileChunked({
        file,
        category: 'motion_template',
        onProgress: (p) => setUploadPct(p.percent),
      });
      setAssetId(asset.id);
    } catch {
      // 后端未连接时仍保留本地文件名供降级导入
      setUploadPct(100);
      setError('分片上传端点暂未就绪，将以本地预览模式完成导入登记');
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
    setSubmitting(true);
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
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] p-4">
      <div className="studio-card w-full max-w-md rounded-2xl p-5 shadow-[var(--shadow-popover)]">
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

          <label className="flex cursor-pointer flex-col items-center justify-center rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-input)] p-4 text-center hover:border-[var(--accent)]">
            <Upload className="mb-1.5 h-5 w-5 text-[var(--accent)]" />
            <span className="text-xs font-medium text-[var(--text-primary)]">
              {fileName || '点击选择白模 / 深度 MP4 视频（10MB 分片上传）'}
            </span>
            {uploading && <span className="mt-1 font-mono text-[11px] text-[var(--accent)]">上传中 {uploadPct}%</span>}
            <input type="file" accept="video/*" onChange={handleFileChange} className="hidden" />
          </label>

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
