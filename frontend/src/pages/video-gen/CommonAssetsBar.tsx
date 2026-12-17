import React, { useRef, useState } from 'react';
import { Film, FolderOpen, ImagePlus, Music, X } from 'lucide-react';
import { AssetLibraryPickerModal } from '@/components/common/AssetLibraryPickerModal';
import { uploadFileChunked, uploadFileDirect } from '@/lib/uploader';
import type { CommonAssetsState, UploadedMediaSlot } from './types';

interface CommonAssetsBarProps {
  assets: CommonAssetsState;
  onChange: (next: CommonAssetsState) => void;
}

const LIMITS: Record<keyof CommonAssetsState, { max: number; label: string; accept: string; kind: UploadedMediaSlot['kind'] }> = {
  images: { max: 9, label: '公共参考图', accept: 'image/*', kind: 'image' },
  videos: { max: 3, label: '公共参考视频', accept: 'video/*', kind: 'video' },
  audios: { max: 3, label: '公共参考音频', accept: 'audio/*', kind: 'audio' },
};

/** 导演台公共参数共享区：最多 9 图 + 3 视频 + 3 音频分片上传并自动注入分段 @ 引用 */
export const CommonAssetsBar: React.FC<CommonAssetsBarProps> = ({ assets, onChange }) => {
  const imgRef = useRef<HTMLInputElement | null>(null);
  const vidRef = useRef<HTMLInputElement | null>(null);
  const audRef = useRef<HTMLInputElement | null>(null);
  const [pickerKey, setPickerKey] = useState<keyof CommonAssetsState | null>(null);

  const refs: Record<keyof CommonAssetsState, React.RefObject<HTMLInputElement>> = {
    images: imgRef,
    videos: vidRef,
    audios: audRef,
  };

  const handleUpload = async (key: keyof CommonAssetsState, files: FileList) => {
    const cfg = LIMITS[key];
    const currentList = assets[key];
    const batch = Array.from(files).slice(0, Math.max(0, cfg.max - currentList.length));
    if (batch.length === 0) return;

    let updated = [...currentList];
    for (const file of batch) {
      const slot: UploadedMediaSlot = {
        id: `${key}_${Date.now()}_${Math.random().toString(36).slice(2, 5)}`,
        assetId: '',
        name: file.name,
        url: URL.createObjectURL(file),
        kind: cfg.kind,
        uploading: true,
        progress: 0,
      };
      updated = [...updated, slot];
      onChange({ ...assets, [key]: updated });
      try {
        const uploaded =
          file.size > 10 * 1024 * 1024
            ? await uploadFileChunked({
                file,
                category: `director_${cfg.kind}`,
                onProgress: (p) => {
                  updated = updated.map((it) => (it.id === slot.id ? { ...it, progress: p.percent } : it));
                  onChange({ ...assets, [key]: updated });
                },
              })
            : await uploadFileDirect(file, `director_${cfg.kind}`);
        updated = updated.map((it) =>
          it.id === slot.id ? { ...it, assetId: uploaded.id, url: uploaded.url || it.url, uploading: false, progress: 100 } : it,
        );
      } catch {
        updated = updated.map((it) => (it.id === slot.id ? { ...it, uploading: false } : it));
      }
      onChange({ ...assets, [key]: updated });
    }
  };

  const removeSlot = (key: keyof CommonAssetsState, id: string) => {
    onChange({ ...assets, [key]: assets[key].filter((s) => s.id !== id) });
  };

  return (
    <div className="studio-card rounded-2xl p-4">
      <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
        <div>
          <h3 className="text-xs font-semibold text-[var(--text-primary)]">公共参数与多模态共享素材槽</h3>
          <p className="text-[11px] text-[var(--text-muted)]">上传后自动注册为分段编辑器 @ 资产引用选项（≤9 图 / ≤3 视频 / ≤3 音频）</p>
        </div>
      </div>

      <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
        {(['images', 'videos', 'audios'] as const).map((key) => {
          const cfg = LIMITS[key];
          const list = assets[key];
          const Icon = key === 'images' ? ImagePlus : key === 'videos' ? Film : Music;
          return (
            <div key={key} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
              <div className="mb-2 flex items-center justify-between text-xs">
                <span className="inline-flex items-center gap-1.5 font-medium text-[var(--text-primary)]">
                  <Icon className="h-3.5 w-3.5 text-[var(--accent)]" />
                  <span>{cfg.label}</span>
                </span>
                <span className="font-mono text-[11px] text-[var(--text-muted)]">{list.length}/{cfg.max}</span>
              </div>
              <input
                ref={refs[key]}
                type="file"
                accept={cfg.accept}
                multiple
                className="hidden"
                onChange={(e) => {
                  if (e.target.files) void handleUpload(key, e.target.files);
                  e.target.value = '';
                }}
              />
              <div className="flex flex-wrap gap-1.5">
                <button
                  type="button"
                  disabled={list.length >= cfg.max}
                  onClick={() => refs[key].current?.click()}
                  className="rounded-lg border border-dashed border-[var(--border-strong)] bg-[var(--bg-surface)] px-2.5 py-1 text-[11px] text-[var(--text-secondary)] hover:border-[var(--accent)] hover:text-[var(--accent)] disabled:opacity-40"
                >
                  + 上传
                </button>
                <button
                  type="button"
                  disabled={list.length >= cfg.max}
                  onClick={() => setPickerKey(key)}
                  className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-1 text-[11px] text-[var(--accent)] hover:border-[var(--accent-border)] disabled:opacity-40"
                >
                  <FolderOpen className="h-3 w-3" /> 素材库
                </button>
                {list.map((slot, idx) => (
                  <span
                    key={slot.id}
                    className="inline-flex max-w-[140px] items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-1 text-[11px] text-[var(--text-primary)]"
                  >
                    <span className="font-mono text-[10px] text-[var(--accent)]">#{idx + 1}</span>
                    <span className="truncate">{slot.uploading ? `${slot.progress ?? 0}%` : slot.name}</span>
                    <button type="button" onClick={() => removeSlot(key, slot.id)} className="text-[var(--text-muted)] hover:text-[var(--status-err)]">
                      <X className="h-3 w-3" />
                    </button>
                  </span>
                ))}
              </div>
            </div>
          );
        })}
      </div>

      <AssetLibraryPickerModal
        open={pickerKey !== null}
        title={pickerKey ? `从素材库选择${LIMITS[pickerKey].label}` : '从素材库选择'}
        category={pickerKey ? LIMITS[pickerKey].kind : 'all'}
        onClose={() => setPickerKey(null)}
        onSelect={(asset) => {
          if (!pickerKey) return;
          const cfg = LIMITS[pickerKey];
          const cur = assets[pickerKey];
          if (cur.length >= cfg.max || cur.some((s) => s.assetId === asset.id)) return;
          const slot: UploadedMediaSlot = {
            id: `${pickerKey}_lib_${asset.id}`,
            assetId: asset.id,
            name: asset.filename || asset.id,
            url: asset.url || asset.thumbnail_url || `/api/v1/assets/${encodeURIComponent(asset.id)}/download?inline=1`,
            kind: cfg.kind,
            uploading: false,
            progress: 100,
          };
          onChange({ ...assets, [pickerKey]: [...cur, slot] });
        }}
      />
    </div>
  );
};
