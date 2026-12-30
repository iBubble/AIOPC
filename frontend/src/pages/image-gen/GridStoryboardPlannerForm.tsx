import React, { useMemo, useRef, useState } from 'react';
import { FolderOpen, ImagePlus, Loader2, Sparkles, Wand2, X } from 'lucide-react';
import { AssetLibraryPickerModal } from '@/components/common/AssetLibraryPickerModal';
import {
  AtMentionComposer,
  type PickedLibraryAsset,
  type UploadedMediaSlotItem,
} from '@/components/common/AtMentionComposer';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { PromptCraftTriggerButton } from '@/components/common/PromptCraftTriggerButton';
import { uploadFileDirect } from '@/lib/uploader';
import type { MentionOption } from '@/types/api';
import {
  GRID_BOARD_META_MAP,
  type GridRefSlot,
  type GridStoryboardCount,
} from './gridStoryboardTypes';
import { appendAssetAuthToken } from './helpers';
import type { LoraItem } from './types';

interface GridStoryboardPlannerFormProps {
  title: string;
  storyPrompt: string;
  styleBible: string;
  gridCount: GridStoryboardCount;
  aspectRatio: string;
  layoutMode: 'seamless' | 'annotated';
  consistencyAnchor: boolean;
  loraId: string;
  refImages: GridRefSlot[];
  loras: LoraItem[];
  mentionOptions: MentionOption[];
  planning: boolean;
  generating: boolean;
  onTitleChange: (v: string) => void;
  onStoryPromptChange: (v: string) => void;
  onStyleBibleChange: (v: string) => void;
  onGridCountChange: (v: GridStoryboardCount) => void;
  onAspectRatioChange: (v: string) => void;
  onLayoutModeChange: (v: 'seamless' | 'annotated') => void;
  onConsistencyAnchorChange: (v: boolean) => void;
  onLoraIdChange: (v: string) => void;
  onRefImagesChange: (next: GridRefSlot[]) => void;
  onPlan: () => void;
  onGenerate: () => void;
}

const GRID_COUNTS: GridStoryboardCount[] = [6, 9, 18, 25];

/** 宫格分镜规划与参数表单：剧情拆镜 + 参考图锚定 + 方案 A / 首帧强一致方案 C 切换 */
export const GridStoryboardPlannerForm: React.FC<GridStoryboardPlannerFormProps> = ({
  title,
  storyPrompt,
  styleBible,
  gridCount,
  aspectRatio,
  layoutMode,
  consistencyAnchor,
  loraId,
  refImages,
  loras,
  mentionOptions,
  planning,
  generating,
  onTitleChange,
  onStoryPromptChange,
  onStyleBibleChange,
  onGridCountChange,
  onAspectRatioChange,
  onLayoutModeChange,
  onConsistencyAnchorChange,
  onLoraIdChange,
  onRefImagesChange,
  onPlan,
  onGenerate,
}) => {
  const fileRef = useRef<HTMLInputElement | null>(null);
  const [libOpen, setLibOpen] = useState(false);
  const [extraMentions, setExtraMentions] = useState<MentionOption[]>([]);
  const busy = planning || generating;

  const uploadedMedia = useMemo<UploadedMediaSlotItem[]>(
    () =>
      refImages.map((s, idx) => ({
        kind: 'image',
        index: idx,
        id: s.id,
        assetId: s.assetId,
        label: `图${idx + 1}·${s.name}`,
        thumbnailUrl: appendAssetAuthToken(s.previewUrl),
      })),
    [refImages],
  );

  const mergedMentions = useMemo<MentionOption[]>(() => [...extraMentions, ...mentionOptions], [extraMentions, mentionOptions]);

  const handleUpload = async (files: FileList | null) => {
    if (!files?.length) return;
    const batch = Array.from(files).slice(0, Math.max(0, 3 - refImages.length));
    let cur = [...refImages];
    for (const file of batch) {
      const slot: GridRefSlot = {
        id: `gref_${Date.now()}_${Math.random().toString(36).slice(2, 5)}`,
        assetId: '',
        name: file.name,
        previewUrl: URL.createObjectURL(file),
        uploading: true,
      };
      cur = [...cur, slot];
      onRefImagesChange(cur);
      try {
        const asset = await uploadFileDirect(file, 'grid_ref');
        cur = cur.map((x) =>
          x.id === slot.id ? { ...x, assetId: asset.id, previewUrl: appendAssetAuthToken(asset.url || x.previewUrl), uploading: false } : x,
        );
      } catch {
        cur = cur.map((x) => (x.id === slot.id ? { ...x, uploading: false } : x));
      }
      onRefImagesChange(cur);
    }
  };

  const handleAttachMedia = (picked: PickedLibraryAsset): UploadedMediaSlotItem | void => {
    const refId = (picked.assetId || picked.id || '').trim();
    if (!refId) return undefined;
    const thumb = appendAssetAuthToken(picked.thumbnailUrl || picked.url || `/api/v1/assets/${encodeURIComponent(refId)}/download?inline=1`);
    if (picked.kind === 'image' && refImages.length < 3) {
      const idx = refImages.length;
      const slot: GridRefSlot = { id: `lib_${refId}_${Date.now()}`, assetId: refId, name: picked.label, previewUrl: thumb };
      onRefImagesChange([...refImages, slot]);
      return { kind: 'image', index: idx, id: slot.id, assetId: refId, label: `图${idx + 1}·${picked.label}`, thumbnailUrl: thumb };
    }
    setExtraMentions((prev) =>
      prev.some((m) => m.id === refId)
        ? prev
        : [...prev, { id: refId, type: picked.type === 'character' ? 'character' : 'asset', label: picked.label, subtitle: picked.subtitle, thumbnail_url: thumb }],
    );
    return undefined;
  };

  return (
    <div className="studio-card space-y-4 rounded-2xl p-5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-1.5">
          {GRID_COUNTS.map((g) => {
            const meta = GRID_BOARD_META_MAP[g];
            return (
              <button
                key={g}
                type="button"
                disabled={busy}
                onClick={() => onGridCountChange(g)}
                className={`rounded-xl border px-3 py-1.5 text-xs font-semibold transition-colors ${
                  gridCount === g
                    ? 'border-[var(--accent)] bg-[var(--accent-soft)] text-[var(--accent)]'
                    : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                }`}
              >
                {g} 宫格 · {meta.rows}×{meta.cols} · {meta.seconds}s
              </button>
            );
          })}
        </div>
        <div className="flex flex-wrap items-center gap-2 text-xs">
          <select value={aspectRatio} disabled={busy} onChange={(e) => onAspectRatioChange(e.target.value)} className="studio-input rounded-lg px-2.5 py-1.5 font-mono text-xs">
            {['16:9', '9:16', '1:1', '4:3', '3:4'].map((r) => (
              <option key={r} value={r}>画幅 {r}</option>
            ))}
          </select>
          <select value={layoutMode} disabled={busy} onChange={(e) => onLayoutModeChange(e.target.value as 'seamless' | 'annotated')} className="studio-input rounded-lg px-2.5 py-1.5 text-xs">
            <option value="seamless">无缝等宽拼图（推荐转视频）</option>
            <option value="annotated">细分隔线版（便于提案阅读）</option>
          </select>
        </div>
      </div>

      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <input value={title} disabled={busy} onChange={(e) => onTitleChange(e.target.value)} placeholder="分镜方案标题（可选，如：雨夜咖啡馆悬疑短片）" className="studio-input rounded-xl px-3 py-2 text-xs" />
        <input value={styleBible} disabled={busy} onChange={(e) => onStyleBibleChange(e.target.value)} placeholder="全片人物服装与光影锚定（拆镜后自动填充，可微调）" className="studio-input rounded-xl px-3 py-2 text-xs" />
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <input ref={fileRef} type="file" accept="image/*" multiple className="hidden" onChange={(e) => { void handleUpload(e.target.files); e.target.value = ''; }} />
        <button type="button" disabled={busy || refImages.length >= 3} onClick={() => fileRef.current?.click()} className="inline-flex items-center gap-1.5 rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-elevated)] px-3 py-2 text-xs text-[var(--text-secondary)] hover:border-[var(--accent)] hover:text-[var(--accent)] disabled:opacity-45">
          <ImagePlus className="h-3.5 w-3.5" />
          <span>主角/场景参考图 ({refImages.length}/3)</span>
        </button>
        <button type="button" disabled={busy || refImages.length >= 3} onClick={() => setLibOpen(true)} className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-xs text-[var(--accent)] hover:border-[var(--accent-border)] disabled:opacity-45">
          <FolderOpen className="h-3.5 w-3.5" />
          <span>素材库选图</span>
        </button>
        {refImages.map((slot, idx) => (
          <div key={slot.id} className="group relative h-10 w-10 overflow-hidden rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)]">
            <img src={appendAssetAuthToken(slot.previewUrl)} alt={slot.name} className="h-full w-full object-cover" />
            <span className="absolute left-0.5 top-0.5 rounded bg-[var(--accent)] px-1 text-[8px] font-bold text-[var(--accent-fg)]">图{idx + 1}</span>
            <button type="button" onClick={() => onRefImagesChange(refImages.filter((r) => r.id !== slot.id))} className="absolute right-0.5 top-0.5 hidden h-3.5 w-3.5 items-center justify-center rounded-full bg-black/75 text-white group-hover:flex"><X className="h-2.5 w-2.5" /></button>
          </div>
        ))}
        <PromptCraftTriggerButton
          label="嵌入情绪弧线/运镜/风格"
          defaultDomain="camera_movement"
          moduleFilter="grid-storyboard"
          className="ml-auto"
          onInsert={(txt) => onStoryPromptChange(storyPrompt.trim() ? `${storyPrompt.trim()}\n${txt}` : txt)}
        />
      </div>

      <AtMentionComposer rows={3} value={storyPrompt} disabled={busy} options={mergedMentions} uploadedMedia={uploadedMedia} onAttachMedia={handleAttachMedia} onChange={(v) => onStoryPromptChange(v)} placeholder="输入完整剧情或人物/场景设定（支持 @ 引用角色库/资产库/上传参考图），系统将按时间线剧情发展（起承转合）拆分为逐拍推进的分镜画面词与首尾帧动作提示词…" />

      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-3 text-xs">
          <label className="flex cursor-pointer items-center gap-1.5 text-[var(--text-primary)]">
            <input type="checkbox" disabled={busy} checked={consistencyAnchor} onChange={(e) => onConsistencyAnchorChange(e.target.checked)} className="accent-[var(--accent)]" />
            <span>首帧脸部锚定接力（可选 · 默认多机位极速切换最丰富，勾选后含人脸镜头绑定首镜五官）</span>
          </label>
          <select value={loraId} disabled={busy} onChange={(e) => onLoraIdChange(e.target.value)} className="studio-input max-w-[200px] rounded-lg px-2 py-1 text-xs">
            <option value="">不叠加风格 LoRA</option>
            {loras.map((l) => (
              <option key={l.id} value={l.id}>{l.name || l.id}</option>
            ))}
          </select>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <button type="button" disabled={busy || !storyPrompt.trim()} onClick={onPlan} className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3.5 py-2 text-xs font-semibold text-[var(--accent)] hover:opacity-90 disabled:opacity-45">
            {planning ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Sparkles className="h-3.5 w-3.5" />}
            <span>① AI 拆镜预览分镜词</span>
          </button>
          <button type="button" disabled={busy || !storyPrompt.trim()} onClick={onGenerate} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-45">
            {generating ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Wand2 className="h-3.5 w-3.5" />}
            <span>② 一键生成 {gridCount} 宫格分镜整图</span>
            <PointsCostBadge pricingKey="image" quantity={gridCount} variant="on-accent" />
          </button>
        </div>
      </div>

      <AssetLibraryPickerModal open={libOpen} title="选择主角/场景参考图片" category="image" onClose={() => setLibOpen(false)} onSelect={(asset) => {
        if (refImages.length >= 3 || refImages.some((r) => r.assetId === asset.id)) return;
        onRefImagesChange([...refImages, { id: `lib_${asset.id}`, assetId: asset.id, name: asset.filename || asset.id, previewUrl: appendAssetAuthToken(asset.thumbnail_url || asset.url || `/api/v1/assets/${encodeURIComponent(asset.id)}/download?inline=1`) }]);
      }} />
    </div>
  );
};
