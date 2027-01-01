import React, { useRef, useState } from 'react';
import { FolderOpen, ImagePlus, Users, X } from 'lucide-react';
import { AssetLibraryPickerModal } from '@/components/common/AssetLibraryPickerModal';
import { AtMentionPickerModal } from '@/components/common/AtMentionPickerModal';
import type { PickedLibraryAsset } from '@/components/common/atMentionUtils';
import { uploadFileDirect } from '@/lib/uploader';
import type { MediaAsset } from '@/types/api';
import { appendAssetAuthToken } from './helpers';
import type { SmartVideoMode, UploadedMediaSlot } from './types';

interface SmartVideoFramePickerProps {
  mode: SmartVideoMode;
  firstFrame: UploadedMediaSlot | null;
  lastFrame: UploadedMediaSlot | null;
  refImages: UploadedMediaSlot[];
  onFirstFrame: (slot: UploadedMediaSlot | null) => void;
  onLastFrame: (slot: UploadedMediaSlot | null) => void;
  onRefImages: (slots: UploadedMediaSlot[]) => void;
}

/** 智能视频首帧/尾帧/多图参考上传区 */
export const SmartVideoFramePicker: React.FC<SmartVideoFramePickerProps> = ({
  mode,
  firstFrame,
  lastFrame,
  refImages,
  onFirstFrame,
  onLastFrame,
  onRefImages,
}) => {
  const firstRef = useRef<HTMLInputElement | null>(null);
  const lastRef = useRef<HTMLInputElement | null>(null);
  const multiRef = useRef<HTMLInputElement | null>(null);
  const [pickerTarget, setPickerTarget] = useState<'first' | 'last' | 'multi' | null>(null);
  const [charPickerTarget, setCharPickerTarget] = useState<'first' | 'last' | 'multi' | null>(null);

  if (mode === 't2va' || mode === 'fast_t2v') return null;

  const assetToSlot = (asset: MediaAsset): UploadedMediaSlot => ({
    id: `lib_${asset.id}_${Date.now()}`,
    assetId: asset.id,
    name: asset.filename || asset.id,
    url: appendAssetAuthToken(asset.thumbnail_url || asset.url || `/api/v1/assets/${encodeURIComponent(asset.id)}/download?inline=1`),
    kind: 'image',
    uploading: false,
  });

  const pickedToSlot = (picked: PickedLibraryAsset): UploadedMediaSlot => {
    const refId = (picked.assetId || picked.id || '').trim();
    return {
      id: `char_${refId}_${Date.now()}`,
      assetId: refId,
      name: picked.label || refId,
      url: appendAssetAuthToken(
        picked.thumbnailUrl || picked.url || `/api/v1/assets/${encodeURIComponent(refId)}/download?inline=1`,
      ),
      kind: 'image',
      uploading: false,
    };
  };

  const charPickerModal = (
    <AtMentionPickerModal
      open={charPickerTarget !== null}
      initialLibrary="pose"
      allowedLibraries={['pose', 'outfit', 'portrait']}
      onClose={() => setCharPickerTarget(null)}
      onSelect={(picked) => {
        const slot = pickedToSlot(picked);
        if (!slot.assetId) return;
        if (charPickerTarget === 'first') onFirstFrame(slot);
        else if (charPickerTarget === 'last') onLastFrame(slot);
        else if (charPickerTarget === 'multi') {
          if (refImages.length >= 9 || refImages.some((r) => r.assetId === slot.assetId)) return;
          onRefImages([...refImages, slot]);
        }
      }}
    />
  );

  const uploadSingle = async (file: File, setter: (s: UploadedMediaSlot | null) => void) => {
    const temp: UploadedMediaSlot = {
      id: `f_${Date.now()}`,
      assetId: '',
      name: file.name,
      url: URL.createObjectURL(file),
      kind: 'image',
      uploading: true,
    };
    setter(temp);
    try {
      const asset = await uploadFileDirect(file, 'video_frame');
      setter({ ...temp, assetId: asset.id, url: asset.url || temp.url, uploading: false });
    } catch {
      setter({ ...temp, uploading: false });
    }
  };

  const uploadMulti = async (files: FileList) => {
    const batch = Array.from(files).slice(0, Math.max(0, 9 - refImages.length));
    let current = [...refImages];
    for (const file of batch) {
      const slot: UploadedMediaSlot = {
        id: `ref_${Date.now()}_${Math.random().toString(36).slice(2, 5)}`,
        assetId: '',
        name: file.name,
        url: URL.createObjectURL(file),
        kind: 'image',
        uploading: true,
      };
      current = [...current, slot];
      onRefImages(current);
      try {
        const asset = await uploadFileDirect(file, 'video_ref');
        current = current.map((it) =>
          it.id === slot.id ? { ...it, assetId: asset.id, url: asset.url || it.url, uploading: false } : it,
        );
      } catch {
        current = current.map((it) => (it.id === slot.id ? { ...it, uploading: false } : it));
      }
      onRefImages(current);
    }
  };

  if (mode === 'fl2va') {
    const renderBox = (
      label: string,
      target: 'first' | 'last',
      slot: UploadedMediaSlot | null,
      ref: React.RefObject<HTMLInputElement>,
      setter: (s: UploadedMediaSlot | null) => void,
    ) => (
      <div className="space-y-1">
        <div className="flex items-center justify-between gap-1">
          <span className="text-[11px] font-medium text-[var(--text-secondary)]">{label}</span>
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={() => setPickerTarget(target)}
              className="inline-flex items-center gap-0.5 text-[10px] font-medium text-[var(--accent)] hover:underline"
            >
              <FolderOpen className="h-3 w-3" /> 素材库
            </button>
            <button
              type="button"
              onClick={() => setCharPickerTarget(target)}
              className="inline-flex items-center gap-0.5 text-[10px] font-medium text-[var(--accent)] hover:underline"
            >
              <Users className="h-3 w-3" /> 角色库
            </button>
          </div>
        </div>
        <input
          ref={ref}
          type="file"
          accept="image/*"
          className="hidden"
          onChange={(e) => {
            const f = e.target.files?.[0];
            if (f) void uploadSingle(f, setter);
            e.target.value = '';
          }}
        />
        {slot ? (
          <div className="relative h-24 overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)]">
            <img src={slot.url} alt={slot.name} className="h-full w-full object-cover" />
            <button
              type="button"
              onClick={() => setter(null)}
              className="absolute right-1.5 top-1.5 rounded-full bg-[var(--bg-overlay)] p-1 text-[var(--accent-fg)]"
            >
              <X className="h-3 w-3" />
            </button>
          </div>
        ) : (
          <button
            type="button"
            onClick={() => ref.current?.click()}
            className="flex h-24 w-full flex-col items-center justify-center gap-1 rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-elevated)] text-xs text-[var(--text-muted)] hover:border-[var(--accent)] hover:text-[var(--accent)]"
          >
            <ImagePlus className="h-4 w-4" />
            <span>点击上传{label}</span>
          </button>
        )}
      </div>
    );

    return (
      <>
        <div className="grid grid-cols-2 gap-3">
          {renderBox('首帧图像 *', 'first', firstFrame, firstRef, onFirstFrame)}
          {renderBox('尾帧图像（可选）', 'last', lastFrame, lastRef, onLastFrame)}
        </div>
        <AssetLibraryPickerModal
          open={pickerTarget !== null}
          title={pickerTarget === 'first' ? '从素材库选择首帧图像' : '从素材库选择尾帧图像'}
          category="image"
          onClose={() => setPickerTarget(null)}
          onSelect={(asset) => {
            if (pickerTarget === 'first') onFirstFrame(assetToSlot(asset));
            else if (pickerTarget === 'last') onLastFrame(assetToSlot(asset));
          }}
        />
        {charPickerModal}
      </>
    );
  }

  return (
    <div className="space-y-1.5">
      <div className="flex items-center justify-between text-[11px]">
        <span className="font-medium text-[var(--text-secondary)]">多图参考主体 / 场景（2–9 张）</span>
        <span className="font-mono text-[var(--text-muted)]">{refImages.length}/9</span>
      </div>
      <input
        ref={multiRef}
        type="file"
        accept="image/*"
        multiple
        className="hidden"
        onChange={(e) => {
          if (e.target.files) void uploadMulti(e.target.files);
          e.target.value = '';
        }}
      />
      <div className="flex flex-wrap gap-2">
        <button
          type="button"
          onClick={() => multiRef.current?.click()}
          className="flex h-16 w-20 flex-col items-center justify-center gap-0.5 rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-elevated)] text-[11px] text-[var(--text-muted)] hover:border-[var(--accent)]"
        >
          <ImagePlus className="h-4 w-4" />
          <span>添加</span>
        </button>
        <button
          type="button"
          disabled={refImages.length >= 9}
          onClick={() => setPickerTarget('multi')}
          className="flex h-16 w-20 flex-col items-center justify-center gap-0.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[11px] text-[var(--accent)] hover:border-[var(--accent-border)] hover:bg-[var(--accent-soft)] disabled:opacity-40"
        >
          <FolderOpen className="h-4 w-4" />
          <span>素材库</span>
        </button>
        <button
          type="button"
          disabled={refImages.length >= 9}
          onClick={() => setCharPickerTarget('multi')}
          className="flex h-16 w-20 flex-col items-center justify-center gap-0.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[11px] text-[var(--accent)] hover:border-[var(--accent-border)] hover:bg-[var(--accent-soft)] disabled:opacity-40"
        >
          <Users className="h-4 w-4" />
          <span>角色库</span>
        </button>
        {refImages.map((img, idx) => (
          <div key={img.id} className="relative h-16 w-16 overflow-hidden rounded-xl border border-[var(--border-subtle)]">
            <img src={img.url} alt={img.name} className="h-full w-full object-cover" />
            <span className="absolute left-1 top-1 rounded bg-[var(--bg-overlay)] px-1 font-mono text-[9px] font-semibold text-[var(--accent-fg)]">
              图{idx + 1}
            </span>
            <button
              type="button"
              onClick={() => onRefImages(refImages.filter((r) => r.id !== img.id))}
              className="absolute right-0.5 top-0.5 rounded-full bg-[var(--bg-overlay)] p-0.5 text-[var(--accent-fg)]"
            >
              <X className="h-2.5 w-2.5" />
            </button>
          </div>
        ))}
      </div>
      <AssetLibraryPickerModal
        open={pickerTarget === 'multi'}
        title="从素材库选择参考图片（最多 9 张）"
        category="image"
        onClose={() => setPickerTarget(null)}
        onSelect={(asset) => {
          if (refImages.length >= 9 || refImages.some((r) => r.assetId === asset.id)) return;
          onRefImages([...refImages, assetToSlot(asset)]);
        }}
      />
      {charPickerModal}
    </div>
  );
};
