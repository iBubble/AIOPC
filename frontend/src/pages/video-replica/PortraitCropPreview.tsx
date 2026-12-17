import React, { useEffect, useState } from 'react';
import { Crop, FolderOpen, ImagePlus, UserRound, X } from 'lucide-react';
import { AssetLibraryPicker } from '@/components/common/AssetLibraryPicker';
import { uploadFileChunked } from '@/lib/uploader';
import type { CropRatio } from './types';

interface PortraitCropPreviewProps {
  cropRatio: CropRatio;
  onCropRatioChange: (ratio: CropRatio) => void;
  portraitName: string;
  portraitUrl?: string;
  onPortraitUploaded: (info: { assetId?: string; filename: string; previewUrl: string }) => void;
}

const RATIO_CLASS: Record<CropRatio, string> = {
  '1:1': 'aspect-square w-36',
  '3:4': 'aspect-[3/4] w-32',
  '9:16': 'aspect-[9/16] w-28',
};

/**
 * 目标替换人物肖像上传与交互式裁切比例预览（1:1 / 3:4 / 9:16）
 */
export const PortraitCropPreview: React.FC<PortraitCropPreviewProps> = ({
  cropRatio,
  onCropRatioChange,
  portraitName,
  portraitUrl,
  onPortraitUploaded,
}) => {
  const [zoom, setZoom] = useState<number>(100);
  const [uploading, setUploading] = useState(false);
  const [libraryOpen, setLibraryOpen] = useState(false);

  useEffect(() => {
    if (!libraryOpen) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setLibraryOpen(false);
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [libraryOpen]);

  const handleFile = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    const localUrl = URL.createObjectURL(file);
    onPortraitUploaded({ filename: file.name, previewUrl: localUrl });
    setUploading(true);
    try {
      const asset = await uploadFileChunked({ file, category: 'replica_portrait' });
      onPortraitUploaded({ assetId: asset.id, filename: file.name, previewUrl: asset.url || localUrl });
    } catch {
      // 保留本地 ObjectURL 用于裁切预览
    } finally {
      setUploading(false);
    }
  };

  return (
    <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5 space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-1.5 text-xs font-semibold text-[var(--text-primary)]">
          <Crop className="h-3.5 w-3.5 text-[var(--accent)]" />
          <span>目标人物肖像与裁切框</span>
        </div>
        <div className="inline-flex rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-input)] p-0.5 text-[11px]">
          {(['1:1', '3:4', '9:16'] as const).map((r) => (
            <button
              key={r}
              type="button"
              onClick={() => onCropRatioChange(r)}
              className={`rounded-md px-2 py-0.5 font-mono font-medium transition-colors ${
                cropRatio === r
                  ? 'bg-[var(--accent)] text-[var(--accent-fg)]'
                  : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
              }`}
            >
              {r}
            </button>
          ))}
        </div>
      </div>

      <div className="flex flex-col items-center gap-3 sm:flex-row">
        {/* 裁切框预览区域 */}
        <div className="flex min-h-[152px] min-w-[152px] items-center justify-center rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-2">
          <div
            className={`relative overflow-hidden rounded-lg border-2 border-[var(--accent)] bg-[var(--bg-surface)] transition-all ${RATIO_CLASS[cropRatio]}`}
          >
            {portraitUrl ? (
              <img
                src={portraitUrl}
                alt="目标人物肖像"
                className="h-full w-full object-cover transition-transform"
                style={{ transform: `scale(${zoom / 100})` }}
              />
            ) : (
              <div className="flex h-full w-full flex-col items-center justify-center gap-1 text-[var(--text-muted)]">
                <UserRound className="h-8 w-8 text-[var(--accent)]" />
                <span className="font-mono text-[10px]">{cropRatio} 肖像框</span>
              </div>
            )}
            {/* 三分线参考格 */}
            <div className="pointer-events-none absolute inset-0 grid grid-cols-3 grid-rows-3 opacity-35">
              {Array.from({ length: 9 }).map((_, idx) => (
                <div key={idx} className="border border-[var(--accent)]" />
              ))}
            </div>
          </div>
        </div>

        {/* 右侧上传与缩放微调 */}
        <div className="flex-1 space-y-2.5 w-full">
          <label className="flex cursor-pointer items-center gap-2 rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-input)] px-3 py-2.5 text-xs hover:border-[var(--accent)]">
            <ImagePlus className="h-4 w-4 shrink-0 text-[var(--accent)]" />
            <div className="min-w-0 flex-1">
              <div className="truncate font-medium text-[var(--text-primary)]">
                {portraitName || '上传替换目标人物高清正面照'}
              </div>
              <div className="text-[11px] text-[var(--text-muted)]">
                {uploading ? '正在分片上传肖像...' : '支持 JPG / PNG，建议光线均匀无遮挡'}
              </div>
            </div>
            <input type="file" accept="image/*" onChange={handleFile} className="hidden" />
          </label>

          <button
            type="button"
            onClick={() => setLibraryOpen(true)}
            className="inline-flex w-full items-center justify-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-3 py-1.5 text-xs font-medium text-[var(--text-secondary)] hover:border-[var(--accent)] hover:text-[var(--accent)]"
          >
            <FolderOpen className="h-3.5 w-3.5" />
            <span>从图片素材库选择目标肖像（支持选前预览）</span>
          </button>

          <div>
            <div className="mb-1 flex items-center justify-between text-[11px] text-[var(--text-muted)]">
              <span>肖像框构图缩放</span>
              <span className="font-mono text-[var(--text-secondary)]">{zoom}%</span>
            </div>
            <input
              type="range"
              min={85}
              max={150}
              value={zoom}
              onChange={(e) => setZoom(Number(e.target.value))}
              className="h-1.5 w-full cursor-pointer accent-[var(--accent)]"
            />
          </div>
        </div>
      </div>

      {libraryOpen && (
        <div
          onClick={() => setLibraryOpen(false)}
          className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] p-4"
        >
          <div
            onClick={(e) => e.stopPropagation()}
            className="studio-card w-full max-w-2xl rounded-2xl p-5 shadow-[var(--shadow-popover)]"
          >
            <div className="mb-3 flex items-center justify-between">
              <h4 className="text-sm font-semibold text-[var(--text-primary)]">从图片素材库选择目标人物肖像</h4>
              <button
                type="button"
                onClick={() => setLibraryOpen(false)}
                className="rounded-lg p-1 text-[var(--text-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
              >
                <X className="h-4 w-4" />
              </button>
            </div>
            <AssetLibraryPicker
              category="image"
              onSelect={(asset) => {
                const url = asset.url || `/api/v1/assets/${encodeURIComponent(asset.id)}/download?inline=1`;
                onPortraitUploaded({ assetId: asset.id, filename: asset.filename || asset.id, previewUrl: url });
                setLibraryOpen(false);
              }}
              gridClassName="grid-cols-2 sm:grid-cols-3"
              maxHeightClass="max-h-80"
              emptyText="素材库暂无图片，请先上传目标肖像照"
            />
          </div>
        </div>
      )}
    </div>
  );
};
