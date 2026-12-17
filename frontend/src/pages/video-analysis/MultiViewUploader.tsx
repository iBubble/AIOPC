import React, { useEffect, useState } from 'react';
import { FolderOpen, ImagePlus, Trash2, X } from 'lucide-react';
import { AssetLibraryPicker } from '@/components/common/AssetLibraryPicker';
import { uploadFileChunked } from '@/lib/uploader';
import type { MediaAsset } from '@/types/api';

export interface ViewRefItem {
  view: 'front' | 'side' | 'back';
  label: string;
  assetId?: string;
  filename: string;
  previewUrl?: string;
  uploading?: boolean;
}

interface MultiViewUploaderProps {
  views: ViewRefItem[];
  onChange: (next: ViewRefItem[]) => void;
}

const SLOTS: { view: 'front' | 'side' | 'back'; label: string; hint: string }[] = [
  { view: 'front', label: '正面参考（必选）', hint: '五官与正面服饰' },
  { view: 'side', label: '侧面参考（可选）', hint: '侧脸轮廓与发型' },
  { view: 'back', label: '背面参考（可选）', hint: '转身/背影一致性' },
];

/**
 * 1–3 张多视图角色参考图上传槽位（正/侧/背），支持本地上传与素材库可视化选取
 */
export const MultiViewUploader: React.FC<MultiViewUploaderProps> = ({ views, onChange }) => {
  const [pickerSlot, setPickerSlot] = useState<{ view: 'front' | 'side' | 'back'; label: string } | null>(null);

  useEffect(() => {
    if (!pickerSlot) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setPickerSlot(null);
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [pickerSlot]);

  const handleSelect = async (slotView: 'front' | 'side' | 'back', label: string, file?: File) => {
    if (!file) return;
    const localUrl = URL.createObjectURL(file);
    const updated = [
      ...views.filter((v) => v.view !== slotView),
      { view: slotView, label, filename: file.name, previewUrl: localUrl, uploading: true },
    ];
    onChange(updated);

    try {
      const asset = await uploadFileChunked({ file, category: 'character_multiview' });
      onChange([
        ...views.filter((v) => v.view !== slotView),
        { view: slotView, label, filename: file.name, assetId: asset.id, previewUrl: asset.url || localUrl },
      ]);
    } catch {
      onChange([
        ...views.filter((v) => v.view !== slotView),
        { view: slotView, label, filename: file.name, previewUrl: localUrl },
      ]);
    }
  };

  const handlePickFromLibrary = (asset: MediaAsset) => {
    if (!pickerSlot) return;
    const previewUrl = asset.url || `/api/v1/assets/${encodeURIComponent(asset.id)}/download?inline=1`;
    onChange([
      ...views.filter((v) => v.view !== pickerSlot.view),
      {
        view: pickerSlot.view,
        label: pickerSlot.label,
        assetId: asset.id,
        filename: asset.filename || asset.id,
        previewUrl,
      },
    ]);
    setPickerSlot(null);
  };

  const handleRemove = (slotView: 'front' | 'side' | 'back') => {
    onChange(views.filter((v) => v.view !== slotView));
  };

  return (
    <>
      <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-3">
        {SLOTS.map((slot) => {
          const current = views.find((v) => v.view === slot.view);
          return (
            <div
              key={slot.view}
              className="flex flex-col rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-2.5"
            >
              <div className="mb-2 flex items-center justify-between">
                <span className="text-[11px] font-semibold text-[var(--text-primary)]">{slot.label}</span>
                {current && (
                  <button
                    type="button"
                    onClick={() => handleRemove(slot.view)}
                    className="rounded p-0.5 text-[var(--text-muted)] hover:text-[var(--status-err)]"
                    title="移除该视角"
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                  </button>
                )}
              </div>

              {current?.previewUrl ? (
                <div className="relative aspect-[3/4] overflow-hidden rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)]">
                  <img src={current.previewUrl} alt={slot.label} className="h-full w-full object-cover" />
                  <span className="absolute bottom-1 left-1 right-1 truncate rounded bg-[var(--bg-overlay)] px-1.5 py-0.5 text-[10px] text-[var(--accent-fg)]">
                    {current.uploading ? '上传中...' : current.filename}
                  </span>
                </div>
              ) : (
                <label className="flex aspect-[3/4] cursor-pointer flex-col items-center justify-center rounded-lg border border-dashed border-[var(--border-strong)] bg-[var(--bg-elevated)] p-2 text-center hover:border-[var(--accent)]">
                  <ImagePlus className="mb-1.5 h-5 w-5 text-[var(--accent)]" />
                  <span className="text-[11px] font-medium text-[var(--text-secondary)]">上传视角图</span>
                  <span className="mt-0.5 text-[10px] text-[var(--text-muted)]">{slot.hint}</span>
                  <input
                    type="file"
                    accept="image/*"
                    onChange={(e) => void handleSelect(slot.view, slot.label, e.target.files?.[0])}
                    className="hidden"
                  />
                </label>
              )}

              <button
                type="button"
                onClick={() => setPickerSlot({ view: slot.view, label: slot.label })}
                className="mt-2 inline-flex items-center justify-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-1 text-[11px] text-[var(--text-secondary)] hover:border-[var(--accent)] hover:text-[var(--accent)]"
              >
                <FolderOpen className="h-3 w-3" />
                <span>{current ? '从素材库更换' : '从素材库选择'}</span>
              </button>
            </div>
          );
        })}
      </div>

      {pickerSlot && (
        <div
          onClick={() => setPickerSlot(null)}
          className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] p-4"
        >
          <div
            onClick={(e) => e.stopPropagation()}
            className="studio-card w-full max-w-2xl rounded-2xl p-5 shadow-[var(--shadow-popover)]"
          >
            <div className="mb-3 flex items-center justify-between">
              <h4 className="text-sm font-semibold text-[var(--text-primary)]">
                为「{pickerSlot.label}」从图片素材库选择参考图
              </h4>
              <button
                type="button"
                onClick={() => setPickerSlot(null)}
                className="rounded-lg p-1 text-[var(--text-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
              >
                <X className="h-4 w-4" />
              </button>
            </div>
            <AssetLibraryPicker
              category="image"
              selectedId={views.find((v) => v.view === pickerSlot.view)?.assetId ?? null}
              onSelect={handlePickFromLibrary}
              gridClassName="grid-cols-2 sm:grid-cols-3"
              maxHeightClass="max-h-80"
              emptyText="素材库暂无图片，请先上传角色图"
            />
          </div>
        </div>
      )}
    </>
  );
};
