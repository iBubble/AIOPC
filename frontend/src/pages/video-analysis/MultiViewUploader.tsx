import React from 'react';
import { ImagePlus, Trash2 } from 'lucide-react';
import { uploadFileChunked } from '@/lib/uploader';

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
 * 1–3 张多视图角色参考图上传槽位（正/侧/背）
 */
export const MultiViewUploader: React.FC<MultiViewUploaderProps> = ({ views, onChange }) => {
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

  const handleRemove = (slotView: 'front' | 'side' | 'back') => {
    onChange(views.filter((v) => v.view !== slotView));
  };

  return (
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
          </div>
        );
      })}
    </div>
  );
};
