import React, { useMemo, useRef, useState } from 'react';
import { CheckSquare, Film, FolderOpen, ImagePlus, Music, Square, X } from 'lucide-react';
import { AssetLibraryPickerModal } from '@/components/common/AssetLibraryPickerModal';
import { AtMentionComposer, type PickedLibraryAsset, type UploadedMediaSlotItem } from '@/components/common/AtMentionComposer';
import { uploadFileChunked, uploadFileDirect } from '@/lib/uploader';
import type { MentionOption } from '@/types/api';
import { appendAssetAuthToken, toUploadedMediaItems } from './helpers';
import type { CommonAssetsState, UploadedMediaSlot } from './types';

interface CommonAssetsBarProps {
  assets: CommonAssetsState;
  mentionOptions: MentionOption[];
  onChange: React.Dispatch<React.SetStateAction<CommonAssetsState>>;
}

const LIMITS: Record<'images' | 'videos' | 'audios', { max: number; label: string; accept: string; kind: UploadedMediaSlot['kind'] }> = {
  images: { max: 9, label: '公共参考图', accept: 'image/*', kind: 'image' },
  videos: { max: 3, label: '公共参考视频', accept: 'video/*', kind: 'video' },
  audios: { max: 3, label: '公共参考音频', accept: 'audio/*', kind: 'audio' },
};

/** 导演台公共参数共享区：支持 9 图 + 3 视频 + 3 音频、公共提示词与负向提示词 */
export const CommonAssetsBar: React.FC<CommonAssetsBarProps> = ({ assets, mentionOptions, onChange }) => {
  const imgRef = useRef<HTMLInputElement | null>(null);
  const vidRef = useRef<HTMLInputElement | null>(null);
  const audRef = useRef<HTMLInputElement | null>(null);
  const [pickerKey, setPickerKey] = useState<'images' | 'videos' | 'audios' | null>(null);
  const refs = { images: imgRef, videos: vidRef, audios: audRef };

  const uploadedMedia = useMemo<UploadedMediaSlotItem[]>(
    () => toUploadedMediaItems([...assets.images, ...assets.videos, ...assets.audios], true),
    [assets.images, assets.videos, assets.audios],
  );

  const handleAttachMedia = (picked: PickedLibraryAsset): UploadedMediaSlotItem | void => {
    const refId = (picked.assetId || picked.id || '').trim();
    if (!refId) return undefined;
    const key = picked.kind === 'video' ? 'videos' : picked.kind === 'audio' ? 'audios' : 'images';
    const cur = assets[key];
    const existingIdx = cur.findIndex((s) => s.assetId === refId || s.id === refId);
    const thumb = appendAssetAuthToken(picked.thumbnailUrl || picked.url || `/api/v1/assets/${encodeURIComponent(refId)}/download?inline=1`);
    if (existingIdx >= 0) {
      return { kind: picked.kind, index: existingIdx, id: cur[existingIdx].id, assetId: refId, label: cur[existingIdx].name, thumbnailUrl: thumb, shared: true };
    }
    if (cur.length >= LIMITS[key].max) return undefined;
    const slot: UploadedMediaSlot = { id: `${key}_lib_${refId}_${Date.now()}`, assetId: refId, name: picked.label, url: thumb, kind: picked.kind, uploading: false, progress: 100 };
    onChange((prev) => {
      const list = prev[key];
      if (list.length >= LIMITS[key].max || list.some((s) => s.assetId === refId || s.id === refId)) {
        return prev;
      }
      return { ...prev, enabled: true, [key]: [...list, slot] };
    });
    return { kind: picked.kind, index: cur.length, id: slot.id, assetId: refId, label: `公共·${picked.label}`, thumbnailUrl: thumb, shared: true };
  };

  const handleUpload = async (key: 'images' | 'videos' | 'audios', files: FileList) => {
    const cfg = LIMITS[key];
    const batch = Array.from(files).slice(0, Math.max(0, cfg.max - assets[key].length));
    if (batch.length === 0) return;
    for (const file of batch) {
      const slot: UploadedMediaSlot = { id: `${key}_${Date.now()}_${Math.random().toString(36).slice(2, 5)}`, assetId: '', name: file.name, url: URL.createObjectURL(file), kind: cfg.kind, uploading: true, progress: 0 };
      onChange((prev) => ({ ...prev, enabled: true, [key]: [...prev[key], slot] }));
      try {
        const uploaded = file.size > 10 * 1024 * 1024
          ? await uploadFileChunked({
              file,
              category: `director_${cfg.kind}`,
              onProgress: (p) =>
                onChange((prev) => ({
                  ...prev,
                  enabled: true,
                  [key]: prev[key].map((it) => (it.id === slot.id ? { ...it, progress: p.percent } : it)),
                })),
            })
          : await uploadFileDirect(file, `director_${cfg.kind}`);
        onChange((prev) => ({
          ...prev,
          enabled: true,
          [key]: prev[key].map((it) =>
            it.id === slot.id
              ? {
                  ...it,
                  assetId: uploaded.id,
                  url: appendAssetAuthToken(uploaded.url || `/api/v1/assets/${encodeURIComponent(uploaded.id)}/download?inline=1`),
                  uploading: false,
                  progress: 100,
                }
              : it,
          ),
        }));
      } catch {
        onChange((prev) => ({
          ...prev,
          enabled: true,
          [key]: prev[key].map((it) => (it.id === slot.id ? { ...it, uploading: false } : it)),
        }));
      }
    }
  };

  return (
    <div className="studio-card rounded-2xl p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <button type="button" onClick={() => onChange((prev) => ({ ...prev, enabled: !prev.enabled }))} className="inline-flex items-center gap-2 text-left">
          {assets.enabled ? <CheckSquare className="h-4 w-4 text-[var(--accent)]" /> : <Square className="h-4 w-4 text-[var(--text-muted)]" />}
          <div>
            <h3 className="text-xs font-semibold text-[var(--text-primary)]">启用公共参数与多模态共享区（≤9 图 / ≤3 视频 / ≤3 音频）</h3>
            <p className="text-[11px] text-[var(--text-muted)]">上传后自动供各段落 @ 引用；单段覆盖同槽位后，下一段自动恢复公共区</p>
          </div>
        </button>
        <span className="font-mono text-[11px] text-[var(--text-muted)]">
          {assets.images.length}/9 图 · {assets.videos.length}/3 视频 · {assets.audios.length}/3 音频
        </span>
      </div>

      {assets.enabled && (
        <div className="mt-3 space-y-3">
          <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
            {(['images', 'videos', 'audios'] as const).map((key) => {
              const cfg = LIMITS[key];
              const list = assets[key];
              const Icon = key === 'images' ? ImagePlus : key === 'videos' ? Film : Music;
              return (
                <div key={key} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
                  <div className="mb-2 flex items-center justify-between text-xs">
                    <span className="inline-flex items-center gap-1.5 font-medium text-[var(--text-primary)]"><Icon className="h-3.5 w-3.5 text-[var(--accent)]" /><span>{cfg.label}</span></span>
                    <span className="font-mono text-[11px] text-[var(--text-muted)]">{list.length}/{cfg.max}</span>
                  </div>
                  <input ref={refs[key]} type="file" accept={cfg.accept} multiple className="hidden" onChange={(e) => { if (e.target.files) void handleUpload(key, e.target.files); e.target.value = ''; }} />
                  <div className="mb-2 flex gap-1.5">
                    <button type="button" disabled={list.length >= cfg.max} onClick={() => refs[key].current?.click()} className="rounded-lg border border-dashed border-[var(--border-strong)] bg-[var(--bg-surface)] px-2.5 py-1 text-[11px] text-[var(--text-secondary)] hover:border-[var(--accent)] disabled:opacity-40">+ 上传</button>
                    <button type="button" disabled={list.length >= cfg.max} onClick={() => setPickerKey(key)} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-1 text-[11px] text-[var(--accent)] disabled:opacity-40"><FolderOpen className="h-3 w-3" /> 素材库</button>
                  </div>
                  <div className="flex flex-wrap gap-1.5">
                    {list.map((slot, idx) => (
                      <div key={slot.id} className="relative inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-1 text-[11px]">
                        {key === 'images' && <img src={slot.url} alt={slot.name} className="h-6 w-6 rounded object-cover" />}
                        <span className="font-mono text-[10px] text-[var(--accent)]">#{idx + 1}</span>
                        <span className="max-w-[90px] truncate text-[var(--text-primary)]">{slot.uploading ? `${slot.progress ?? 0}%` : slot.name}</span>
                        <button type="button" onClick={() => onChange((prev) => ({ ...prev, [key]: prev[key].filter((s) => s.id !== slot.id) }))} className="text-[var(--text-muted)] hover:text-[var(--status-err)]"><X className="h-3 w-3" /></button>
                      </div>
                    ))}
                  </div>
                </div>
              );
            })}
          </div>
          <AtMentionComposer rows={2} value={assets.commonPrompt} options={mentionOptions} uploadedMedia={uploadedMedia} onAttachMedia={handleAttachMedia} onChange={(commonPrompt) => onChange((prev) => ({ ...prev, commonPrompt }))} placeholder="公共提示词：人物身份锁定、世界观、服装与摄影规则，键入 @ 插入公共图/视频/音频或直达六大库..." />
          <input value={assets.negativePrompt} onChange={(e) => onChange((prev) => ({ ...prev, negativePrompt: e.target.value }))} placeholder="全局负向约束（如：畸形肢体、文字水印、换脸闪烁...）" className="studio-input w-full rounded-xl px-3 py-1.5 text-xs" />
        </div>
      )}

      <AssetLibraryPickerModal open={pickerKey !== null} title={pickerKey ? `从素材库选择${LIMITS[pickerKey].label}` : '从素材库选择'} category={pickerKey ? LIMITS[pickerKey].kind : 'all'} onClose={() => setPickerKey(null)} onSelect={(asset) => {
        if (!pickerKey) return;
        const cfg = LIMITS[pickerKey];
        onChange((prev) => {
          const cur = prev[pickerKey];
          if (cur.length >= cfg.max || cur.some((s) => s.assetId === asset.id)) return prev;
          return {
            ...prev,
            enabled: true,
            [pickerKey]: [...cur, { id: `${pickerKey}_lib_${asset.id}`, assetId: asset.id, name: asset.filename || asset.id, url: appendAssetAuthToken(asset.url || asset.thumbnail_url || `/api/v1/assets/${encodeURIComponent(asset.id)}/download?inline=1`), kind: cfg.kind, uploading: false, progress: 100 }],
          };
        });
      }} />
    </div>
  );
};
