import React, { useRef, useState } from 'react';
import { FolderOpen, ImagePlus, Upload, X } from 'lucide-react';
import { AssetLibraryPickerModal } from '@/components/common/AssetLibraryPickerModal';
import { uploadFileChunked, uploadFileDirect } from '@/lib/uploader';
import type { RefImageSlot } from './types';

const MAX_REF_IMAGES = 9;

interface RefImageStripProps {
  items: RefImageSlot[];
  onChange: (next: RefImageSlot[], autoSwitchToEdit?: boolean) => void;
}

/** 最多 9 张参考图拖拽/分片上传缩略条 */
export const RefImageStrip: React.FC<RefImageStripProps> = ({ items, onChange }) => {
  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const [libraryOpen, setLibraryOpen] = useState(false);

  const handleFiles = async (files: FileList | File[]) => {
    const incoming = Array.from(files).filter((f) => f.type.startsWith('image/'));
    if (incoming.length === 0) return;
    const batch = incoming.slice(0, Math.max(0, MAX_REF_IMAGES - items.length));
    if (batch.length === 0) return;

    const placeholders: RefImageSlot[] = batch.map((f, idx) => ({
      id: `ref_${Date.now()}_${idx}`,
      assetId: '',
      name: f.name,
      previewUrl: URL.createObjectURL(f),
      uploading: true,
      progress: 0,
      source: 'upload',
    }));

    let current = [...items, ...placeholders];
    onChange(current, true);

    for (let i = 0; i < batch.length; i += 1) {
      const file = batch[i];
      const slot = placeholders[i];
      try {
        const asset =
          file.size > 10 * 1024 * 1024
            ? await uploadFileChunked({
                file,
                category: 'image_ref',
                onProgress: (p) => {
                  current = current.map((it) => (it.id === slot.id ? { ...it, progress: p.percent } : it));
                  onChange(current);
                },
              })
            : await uploadFileDirect(file, 'image_ref');
        current = current.map((it) =>
          it.id === slot.id
            ? { ...it, assetId: asset.id, previewUrl: asset.url || it.previewUrl, uploading: false, progress: 100 }
            : it,
        );
        onChange(current);
      } catch {
        current = current.map((it) => (it.id === slot.id ? { ...it, uploading: false } : it));
        onChange(current);
      }
    }
  };

  return (
    <div
      className="mb-3 flex items-center gap-2 overflow-x-auto pb-1"
      onDragOver={(e) => e.preventDefault()}
      onDrop={(e) => {
        e.preventDefault();
        if (e.dataTransfer.files?.length) void handleFiles(e.dataTransfer.files);
      }}
    >
      <input
        ref={fileInputRef}
        type="file"
        accept="image/*"
        multiple
        className="hidden"
        onChange={(e) => {
          if (e.target.files) void handleFiles(e.target.files);
          e.target.value = '';
        }}
      />
      <button
        type="button"
        disabled={items.length >= MAX_REF_IMAGES}
        onClick={() => fileInputRef.current?.click()}
        className="flex h-14 w-24 shrink-0 flex-col items-center justify-center gap-0.5 rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-elevated)] text-[11px] text-[var(--text-secondary)] hover:border-[var(--accent)] hover:text-[var(--accent)] disabled:opacity-40"
      >
        <ImagePlus className="h-4 w-4" />
        <span>参考图 {items.length}/{MAX_REF_IMAGES}</span>
      </button>
      <button
        type="button"
        disabled={items.length >= MAX_REF_IMAGES}
        onClick={() => setLibraryOpen(true)}
        className="flex h-14 w-20 shrink-0 flex-col items-center justify-center gap-0.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[11px] text-[var(--accent)] hover:border-[var(--accent-border)] hover:bg-[var(--accent-soft)] disabled:opacity-40"
      >
        <FolderOpen className="h-4 w-4" />
        <span>素材库</span>
      </button>

      {items.map((slot, idx) => (
        <div
          key={slot.id}
          className="group relative h-14 w-14 shrink-0 overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)]"
        >
          <img src={slot.previewUrl} alt={slot.name} className="h-full w-full object-cover" />
          <span className="absolute bottom-0.5 left-0.5 rounded bg-[var(--bg-overlay)] px-1 font-mono text-[9px] text-[var(--accent-fg)]">
            图{idx + 1}
          </span>
          {slot.uploading && (
            <div className="absolute inset-0 flex items-center justify-center bg-[var(--bg-overlay)] font-mono text-[10px] text-[var(--accent-fg)]">
              {slot.progress ?? 0}%
            </div>
          )}
          <button
            type="button"
            onClick={() => onChange(items.filter((r) => r.id !== slot.id))}
            className="absolute right-0.5 top-0.5 hidden h-4 w-4 items-center justify-center rounded-full bg-[var(--bg-overlay)] text-[var(--accent-fg)] group-hover:flex"
          >
            <X className="h-2.5 w-2.5" />
          </button>
        </div>
      ))}
      {items.length === 0 && (
        <div className="flex items-center gap-1.5 text-xs text-[var(--text-muted)]">
          <Upload className="h-3.5 w-3.5" />
          <span>拖拽、点击上传或从素材库选最多 9 张参考图（自动切换多图编辑），或键入 @ 引入角色</span>
        </div>
      )}

      <AssetLibraryPickerModal
        open={libraryOpen}
        title="从素材库选择参考图片"
        category="image"
        onClose={() => setLibraryOpen(false)}
        onSelect={(asset) => {
          if (items.length >= MAX_REF_IMAGES || items.some((r) => r.assetId === asset.id)) return;
          const next: RefImageSlot = {
            id: `lib_${asset.id}`,
            assetId: asset.id,
            name: asset.filename || asset.id,
            previewUrl: asset.thumbnail_url || asset.url || `/api/v1/assets/${encodeURIComponent(asset.id)}/download?inline=1`,
            uploading: false,
            progress: 100,
            source: 'upload',
          };
          onChange([...items, next], true);
        }}
      />
    </div>
  );
};
