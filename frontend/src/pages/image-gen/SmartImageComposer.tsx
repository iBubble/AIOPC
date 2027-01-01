import React, { useEffect, useMemo, useRef } from 'react';
import { Brush, Loader2, Sparkles } from 'lucide-react';
import {
  AtMentionComposer,
  type PickedLibraryAsset,
  type UploadedMediaSlotItem,
} from '@/components/common/AtMentionComposer';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { PromptCraftTriggerButton } from '@/components/common/PromptCraftTriggerButton';
import type { MentionOption } from '@/types/api';
import { ASPECT_RATIOS, IMAGE_CHANNELS } from './constants';
import { appendAssetAuthToken } from './helpers';
import { LoraSelectorBar } from './LoraSelectorBar';
import { RefImageStrip } from './RefImageStrip';
import type { LoraItem, RefImageSlot, SmartImageParams } from './types';

interface SmartImageComposerProps {
  params: SmartImageParams;
  loras: LoraItem[];
  mentionOptions: MentionOption[];
  submitting: boolean;
  errorMsg: string | null;
  noticeMsg?: string | null;
  onDismissNotice?: () => void;
  onCraftNotice?: (msg: string) => void;
  onChange: (patch: Partial<SmartImageParams>) => void;
  onOpenMaskModal?: (slot: RefImageSlot, index: number) => void;
  onSubmit: () => void;
}

/** 左侧参数面板：通道切换 + 比例/张数 + 9图参考条 + 19 LoRA + 局部遮罩 + @角色/六大库富文本编辑器 */
export const SmartImageComposer: React.FC<SmartImageComposerProps> = ({
  params,
  loras,
  mentionOptions,
  submitting,
  errorMsg,
  noticeMsg,
  onDismissNotice,
  onCraftNotice,
  onChange,
  onOpenMaskModal,
  onSubmit,
}) => {
  const uploadedMedia = useMemo<UploadedMediaSlotItem[]>(
    () =>
      params.refImages.map((slot, idx) => ({
        kind: 'image',
        index: idx,
        id: slot.id,
        assetId: slot.assetId,
        label: `图${idx + 1}·${slot.name}`,
        thumbnailUrl: slot.previewUrl,
      })),
    [params.refImages],
  );

  // 同槽位因上传完成或局部遮罩重绘替换 assetId 时，同步重写 prompt 中旧引用 ID 防止芯片瞬间失效
  const prevSlotKeyMapRef = useRef<Map<string, string>>(new Map());
  const latestPromptRef = useRef(params.prompt);
  const latestOnChangeRef = useRef(onChange);
  latestPromptRef.current = params.prompt;
  latestOnChangeRef.current = onChange;

  useEffect(() => {
    const prevMap = prevSlotKeyMapRef.current;
    const nextMap = new Map<string, string>();
    const replacements: Array<[string, string]> = [];
    for (const slot of params.refImages) {
      const activeKey = (slot.assetId || slot.id || '').trim();
      if (!activeKey) continue;
      nextMap.set(slot.id, activeKey);
      const prevKey = prevMap.get(slot.id);
      if (prevKey && prevKey !== activeKey && slot.assetId) {
        replacements.push([prevKey, slot.assetId]);
      }
    }
    prevSlotKeyMapRef.current = nextMap;
    if (replacements.length === 0) return;
    let nextPrompt = latestPromptRef.current;
    let changed = false;
    for (const [oldId, newId] of replacements) {
      for (const prefix of ['@[image:', '@[asset:', '@[character:']) {
        const from = `${prefix}${oldId}|`;
        if (nextPrompt.includes(from)) {
          nextPrompt = nextPrompt.split(from).join(`${prefix}${newId}|`);
          changed = true;
        }
      }
    }
    if (changed) latestOnChangeRef.current({ prompt: nextPrompt });
  }, [params.refImages]);

  const handleAttachLibraryAsset = (picked: PickedLibraryAsset): UploadedMediaSlotItem | void => {
    if (picked.kind !== 'image') return undefined;
    const refId = (picked.assetId || picked.id || '').trim();
    if (!refId) return undefined;
    const existingIdx = params.refImages.findIndex((r) => r.assetId === refId || r.id === refId);
    if (existingIdx >= 0) {
      const existing = params.refImages[existingIdx];
      return {
        kind: 'image',
        index: existingIdx,
        id: existing.id,
        assetId: existing.assetId,
        label: `图${existingIdx + 1}·${existing.name}`,
        thumbnailUrl: existing.previewUrl,
      };
    }
    if (params.refImages.length >= 9) return undefined;
    const nextIdx = params.refImages.length;
    const newSlot: RefImageSlot = {
      id: `lib_${refId}_${Date.now()}`,
      assetId: refId,
      name: picked.label,
      previewUrl: appendAssetAuthToken(picked.thumbnailUrl || picked.url || `/api/v1/assets/${encodeURIComponent(refId)}/download?inline=1`),
      uploading: false,
      progress: 100,
      source: picked.library === 'asset_lib' ? 'library' : 'character',
    };
    onChange({ refImages: [...params.refImages, newSlot] });
    return {
      kind: 'image',
      index: nextIdx,
      id: newSlot.id,
      assetId: newSlot.assetId,
      label: `图${nextIdx + 1}·${newSlot.name}`,
      thumbnailUrl: newSlot.previewUrl,
    };
  };

  return (
    <div className="studio-card space-y-3.5 rounded-2xl p-4">
      <div className="space-y-2.5">
        <div className="flex flex-wrap items-center gap-1.5">
          {IMAGE_CHANNELS.map((ch) => {
            const active = ch.id === params.channel;
            return (
              <button
                key={ch.id}
                type="button"
                title={ch.desc}
                onClick={() => onChange({ channel: ch.id })}
                className={`inline-flex items-center gap-1.5 rounded-lg border px-2.5 py-1 text-xs font-medium transition-colors ${
                  active
                    ? 'border-[var(--accent)] bg-[var(--accent-soft)] text-[var(--accent)]'
                    : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                }`}
              >
                <span>{ch.label}</span>
                <span className="font-mono text-[10px] opacity-75">{ch.badge}</span>
              </button>
            );
          })}
        </div>

        <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
          <select
            value={params.aspectRatio}
            onChange={(e) => onChange({ aspectRatio: e.target.value as SmartImageParams['aspectRatio'] })}
            className="studio-input rounded-lg px-2.5 py-1 text-xs font-medium"
          >
            {ASPECT_RATIOS.map((r) => (
              <option key={r.id} value={r.id}>{r.label}</option>
            ))}
          </select>
          <div className="inline-flex items-center rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-0.5">
            {[1, 2, 3, 4, 5].map((n) => (
              <button
                key={n}
                type="button"
                onClick={() => onChange({ count: n })}
                className={`rounded-md px-2 py-0.5 font-mono text-xs font-medium transition-colors ${
                  params.count === n
                    ? 'bg-[var(--accent)] text-[var(--accent-fg)]'
                    : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                }`}
              >
                {n}张
              </button>
            ))}
          </div>
        </div>
      </div>

      <RefImageStrip
        items={params.refImages}
        onChange={(refImages) => onChange({ refImages })}
        onMaskEditSlot={onOpenMaskModal}
      />

      <LoraSelectorBar
        loras={loras}
        channel={params.channel}
        selectedId={params.loraId}
        scale={params.loraScale}
        inlineExpand
        onSelect={(lora) => onChange({ loraId: lora?.id ?? '', loraScale: lora?.default_scale ?? 0.85 })}
        onScaleChange={(loraScale) => onChange({ loraScale })}
        onInsertTrigger={(tp) => onChange({ prompt: params.prompt ? `${params.prompt}, ${tp}` : tp })}
      />

      <div className="flex flex-wrap items-center gap-2">
        <PromptCraftTriggerButton
          label="表演/风格词库"
          defaultDomain="cinema_style"
          moduleFilter="image-gen"
          onInsert={(txt, items) => {
            const nextPrompt = params.prompt.trim() ? `${params.prompt.trim()}，${txt}` : txt;
            const prevIds = params.craftItemIds ?? [];
            const addedIds = items.map((it) => it.id).filter(Boolean);
            const mergedIds = Array.from(new Set([...prevIds, ...addedIds]));
            const prevNeg = (params.negativePrompt ?? '')
              .split(/[，,;；]+/)
              .map((s) => s.trim())
              .filter(Boolean);
            const itemNegs = items
              .flatMap((it) => (it.negative_prompt ?? '').split(/[，,;；]+/))
              .map((s) => s.trim())
              .filter(Boolean);
            const mergedNeg = Array.from(new Set([...prevNeg, ...itemNegs])).join('，');
            onChange({ prompt: nextPrompt, craftItemIds: mergedIds, negativePrompt: mergedNeg });
            if (items.some((it) => it.domain === 'expression') && onCraftNotice) {
              onCraftNotice('已载入表情 FACS 五官约束与反冲突负向词；图生图提交时将自动执行原图表情差分与成图自检');
            }
          }}
        />
        {onOpenMaskModal && (
          <button
            type="button"
            disabled={params.refImages.length === 0 || Boolean(params.refImages[0]?.uploading)}
            onClick={() => {
              if (params.refImages[0]) onOpenMaskModal(params.refImages[0], 0);
            }}
            title={params.refImages.length === 0 ? '请先上传或从素材库选择至少 1 张参考图' : '打开涂抹/框选画板对图1局部重绘'}
            className="inline-flex shrink-0 items-center gap-1.5 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-1.5 text-xs font-semibold text-[var(--accent)] hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-45"
          >
            <Brush className="h-3.5 w-3.5" />
            <span>局部遮罩涂抹重绘</span>
          </button>
        )}
      </div>

      <AtMentionComposer
        rows={4}
        value={params.prompt}
        options={mentionOptions}
        uploadedMedia={uploadedMedia}
        onAttachMedia={handleAttachLibraryAsset}
        onChange={(prompt) => onChange({ prompt })}
        placeholder="描述画面主体、机位光影与材质细节，键入 @ 可引用本页参考图或六大资产库（支持中文句中零空格触发）..."
      />

      <button
        type="button"
        disabled={submitting || !params.prompt.trim()}
        onClick={onSubmit}
        className="inline-flex h-11 w-full items-center justify-center gap-2 rounded-xl bg-[var(--accent)] px-5 text-sm font-semibold text-[var(--accent-fg)] shadow-[var(--shadow-card)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
      >
        {submitting ? <Loader2 className="h-4 w-4 animate-spin" /> : <Sparkles className="h-4 w-4" />}
        <span>{params.refImages.length > 0 ? '发起多图编辑' : '立即生成图片'}</span>
        <PointsCostBadge pricingKey="image" quantity={params.count} variant="on-accent" />
      </button>

      {noticeMsg && (
        <div className="flex items-center justify-between gap-2 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-1.5 text-xs text-[var(--accent)]">
          <span>{noticeMsg}</span>
          {onDismissNotice && (
            <button
              type="button"
              onClick={onDismissNotice}
              className="shrink-0 text-[11px] opacity-80 hover:opacity-100"
            >
              知道了
            </button>
          )}
        </div>
      )}
      {errorMsg && <p className="text-xs text-[var(--status-err)]">{errorMsg}</p>}
    </div>
  );
};
