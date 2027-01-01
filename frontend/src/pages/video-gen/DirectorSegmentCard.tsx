import React, { useMemo, useRef, useState } from 'react';
import { AlertTriangle, ArrowDown, ArrowUp, CheckSquare, FolderOpen, ImagePlus, Square, Trash2, X } from 'lucide-react';
import { AssetLibraryPickerModal } from '@/components/common/AssetLibraryPickerModal';
import { AtMentionComposer, type PickedLibraryAsset, type UploadedMediaSlotItem } from '@/components/common/AtMentionComposer';
import { PromptCraftTriggerButton } from '@/components/common/PromptCraftTriggerButton';
import { uploadFileDirect } from '@/lib/uploader';
import type { MentionOption } from '@/types/api';
import { appendAssetAuthToken, toUploadedMediaItems } from './helpers';
import type { DirectorSegment, UploadedMediaSlot } from './types';

interface DirectorSegmentCardProps {
  segment: DirectorSegment;
  index: number;
  total: number;
  fps: number;
  runSelectEnabled: boolean;
  mentionOptions: MentionOption[];
  commonUploadedMedia: UploadedMediaSlotItem[];
  onChange: (patch: Partial<DirectorSegment>) => void;
  onMove: (delta: -1 | 1) => void;
  onDelete: () => void;
}

/** 全功能导演台单段编辑器：独立运行开关（支持局部重跑）+ ≤10s 校验 + 分段素材覆盖 */
export const DirectorSegmentCard: React.FC<DirectorSegmentCardProps> = ({
  segment,
  index,
  total,
  fps,
  runSelectEnabled,
  mentionOptions,
  commonUploadedMedia,
  onChange,
  onMove,
  onDelete,
}) => {
  const fileRef = useRef<HTMLInputElement | null>(null);
  const [pickerOpen, setPickerOpen] = useState(false);
  const overLimit = segment.durationSec > 10 || segment.durationSec < 1;
  const segRefs = segment.referenceAssets ?? [];
  const effectiveChain = typeof segment.chainLastFrame === 'boolean' ? segment.chainLastFrame : segRefs.length === 0 && index > 0;

  const segmentUploadedMedia = useMemo<UploadedMediaSlotItem[]>(
    () => [...toUploadedMediaItems(segRefs, false), ...commonUploadedMedia],
    [segRefs, commonUploadedMedia],
  );

  const handleAttachSegmentMedia = (picked: PickedLibraryAsset): UploadedMediaSlotItem | void => {
    const refId = (picked.assetId || picked.id || '').trim();
    if (!refId || picked.kind !== 'image') return undefined;
    const url = appendAssetAuthToken(picked.thumbnailUrl || picked.url || `/api/v1/assets/${encodeURIComponent(refId)}/download?inline=1`);
    const existingIdx = segRefs.findIndex((r) => r.assetId === refId || r.id === refId);
    if (existingIdx >= 0) {
      return { kind: 'image', index: existingIdx, id: segRefs[existingIdx].id, assetId: refId, label: segRefs[existingIdx].name, thumbnailUrl: url };
    }
    if (segRefs.length >= 4) return undefined;
    const slot: UploadedMediaSlot = { id: `seglib_${refId}_${Date.now()}`, assetId: refId, name: picked.label, url, kind: 'image' };
    onChange({ referenceAssets: [...segRefs, slot] });
    return { kind: 'image', index: segRefs.length, id: slot.id, assetId: refId, label: `图${segRefs.length + 1}·${picked.label}`, thumbnailUrl: url };
  };

  const handleUploadOverride = async (files: FileList) => {
    const batch = Array.from(files).slice(0, Math.max(0, 4 - segRefs.length));
    let next = [...segRefs];
    for (const file of batch) {
      const slot: UploadedMediaSlot = { id: `segref_${Date.now()}_${Math.random().toString(36).slice(2, 5)}`, assetId: '', name: file.name, url: URL.createObjectURL(file), kind: 'image', uploading: true };
      next = [...next, slot];
      onChange({ referenceAssets: next });
      try {
        const asset = await uploadFileDirect(file, 'director_seg_ref');
        next = next.map((it) => (it.id === slot.id ? { ...it, assetId: asset.id, url: asset.url || it.url, uploading: false } : it));
      } catch {
        next = next.map((it) => (it.id === slot.id ? { ...it, uploading: false } : it));
      }
      onChange({ referenceAssets: next });
    }
  };

  return (
    <div
      className={`rounded-2xl border p-4 transition-colors ${
        overLimit
          ? 'border-[var(--status-err)] bg-[var(--status-err-soft)]'
          : segment.enabled
            ? runSelectEnabled
              ? 'border-[var(--accent)] bg-[var(--bg-surface)] shadow-[var(--shadow-card)]'
              : 'border-[var(--border-subtle)] bg-[var(--bg-surface)] shadow-[var(--shadow-card)]'
            : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] opacity-60'
      }`}
    >
      <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-2">
          <button type="button" onClick={() => onChange({ enabled: !segment.enabled })} className="inline-flex items-center gap-1.5 text-xs font-semibold text-[var(--text-primary)]">
            {segment.enabled ? <CheckSquare className="h-4 w-4 text-[var(--accent)]" /> : <Square className="h-4 w-4 text-[var(--text-muted)]" />}
            <span className="font-mono">分段 #{index + 1}</span>
            <span className={`rounded-full px-1.5 py-0.5 text-[10px] ${segment.enabled ? 'bg-[var(--accent-soft)] text-[var(--accent)]' : 'bg-[var(--bg-elevated)] text-[var(--text-muted)]'}`}>
              {segment.enabled ? (runSelectEnabled ? '局部运行' : '运行') : '复用/跳过'}
            </span>
          </button>
          <input value={segment.shotSize} onChange={(e) => onChange({ shotSize: e.target.value })} placeholder="景别" className="studio-input w-20 rounded-lg px-2 py-1 text-[11px]" />
          <input value={segment.cameraMovement} onChange={(e) => onChange({ cameraMovement: e.target.value })} placeholder="运镜轨迹" className="studio-input w-32 rounded-lg px-2 py-1 text-[11px]" />
          {index > 0 && (
            <button
              type="button"
              onClick={() => onChange({ chainLastFrame: !effectiveChain })}
              className={`rounded-full border px-2 py-0.5 text-[10px] font-medium transition-colors ${
                effectiveChain
                  ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                  : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
              }`}
              title="切换段间衔接策略：独立首帧切镜可杜绝跨景别液化变形"
            >
              {effectiveChain ? '衔接上段尾帧' : '独立首帧切镜'}
            </button>
          )}
        </div>
        <div className="flex items-center gap-2">
          <label className="inline-flex items-center gap-1.5 text-xs">
            <span className="text-[11px] text-[var(--text-secondary)]">时长(s)</span>
            <input type="number" min={1} max={20} step={1} value={segment.durationSec} onChange={(e) => onChange({ durationSec: Number(e.target.value) })} className={`w-16 rounded-lg border px-2 py-1 text-center font-mono text-xs font-semibold ${overLimit ? 'border-[var(--status-err)] bg-[var(--bg-surface)] text-[var(--status-err)]' : 'studio-input'}`} />
          </label>
          <span className="font-mono text-[11px] text-[var(--text-muted)]">{Math.max(0, Math.round(segment.durationSec * fps))} 帧</span>
          <div className="flex items-center gap-0.5 border-l border-[var(--border-subtle)] pl-1.5">
            <button type="button" disabled={index === 0} onClick={() => onMove(-1)} className="rounded-lg p-1 text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] disabled:opacity-30"><ArrowUp className="h-3.5 w-3.5" /></button>
            <button type="button" disabled={index === total - 1} onClick={() => onMove(1)} className="rounded-lg p-1 text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] disabled:opacity-30"><ArrowDown className="h-3.5 w-3.5" /></button>
            <button type="button" disabled={total <= 1} onClick={onDelete} className="rounded-lg p-1 text-[var(--text-secondary)] hover:text-[var(--status-err)] disabled:opacity-30"><Trash2 className="h-3.5 w-3.5" /></button>
          </div>
        </div>
      </div>

      {overLimit && (
        <div className="mb-2.5 flex items-center gap-1.5 rounded-lg border border-[var(--status-err)] bg-[var(--bg-surface)] px-2.5 py-1.5 text-xs font-medium text-[var(--status-err)]">
          <AlertTriangle className="h-3.5 w-3.5 shrink-0" />
          <span>单段时长必须严格控制在 1–10 秒内（当前 {segment.durationSec}s 超限），请拆分为多段后再提交。</span>
        </div>
      )}

      <AtMentionComposer rows={2} value={segment.prompt} options={mentionOptions} uploadedMedia={segmentUploadedMedia} onAttachMedia={handleAttachSegmentMedia} onChange={(prompt) => onChange({ prompt })} placeholder={`第 ${index + 1} 段镜头画面、动作、对白与环境音提示词，键入 @ 引用公共/本段素材或直达六大库...`} />

      <div className="mt-2.5 flex flex-wrap items-center justify-between gap-2 border-t border-[var(--border-subtle)] pt-2">
        <div className="flex flex-wrap items-center gap-1.5">
          <input ref={fileRef} type="file" accept="image/*" multiple className="hidden" onChange={(e) => { if (e.target.files) void handleUploadOverride(e.target.files); e.target.value = ''; }} />
          <button type="button" disabled={segRefs.length >= 4} onClick={() => fileRef.current?.click()} className="inline-flex items-center gap-1 rounded-lg border border-dashed border-[var(--border-strong)] bg-[var(--bg-elevated)] px-2 py-1 text-[11px] text-[var(--text-secondary)] hover:border-[var(--accent)] disabled:opacity-40"><ImagePlus className="h-3 w-3" /><span>本段参考图({segRefs.length}/4)</span></button>
          <button type="button" disabled={segRefs.length >= 4} onClick={() => setPickerOpen(true)} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-1 text-[11px] text-[var(--accent)] disabled:opacity-40"><FolderOpen className="h-3 w-3" /><span>素材库</span></button>
          <PromptCraftTriggerButton
            label="表演/运镜技法"
            defaultDomain="emotion_arc"
            moduleFilter="video-gen"
            onInsert={(txt, picked) => {
              const firstCam = picked.find((p) => p.domain === 'camera_movement');
              onChange({
                prompt: segment.prompt.trim() ? `${segment.prompt.trim()}\n${txt}` : txt,
                ...(firstCam && !segment.cameraMovement.trim() ? { cameraMovement: firstCam.title.slice(0, 24) } : {}),
              });
            }}
          />
          {segRefs.map((img) => (
            <span key={img.id} className="inline-flex items-center gap-1 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-1.5 py-0.5 text-[10px]">
              <img src={img.url} alt={img.name} className="h-4 w-4 rounded object-cover" />
              <span className="max-w-[70px] truncate">{img.name}</span>
              <button type="button" onClick={() => onChange({ referenceAssets: segRefs.filter((r) => r.id !== img.id) })}><X className="h-2.5 w-2.5" /></button>
            </span>
          ))}
        </div>
        <span className="text-[10px] text-[var(--text-muted)]">
          {segRefs.length > 0 && effectiveChain
            ? '当前段已有独立首帧，I2V 模式下将优先以本段首帧起拍避免液化变形'
            : segRefs.length > 0
              ? '已覆盖公共区，下段自动恢复'
              : '默认沿用公共区素材'}
        </span>
      </div>

      <AssetLibraryPickerModal open={pickerOpen} title={`选择第 ${index + 1} 段覆盖参考图`} category="image" onClose={() => setPickerOpen(false)} onSelect={(asset) => {
        if (segRefs.length >= 4 || segRefs.some((r) => r.assetId === asset.id)) return;
        onChange({ referenceAssets: [...segRefs, { id: `seglib_${asset.id}_${Date.now()}`, assetId: asset.id, name: asset.filename || asset.id, url: appendAssetAuthToken(asset.url || asset.thumbnail_url || `/api/v1/assets/${encodeURIComponent(asset.id)}/download?inline=1`), kind: 'image' }] });
      }} />
    </div>
  );
};
