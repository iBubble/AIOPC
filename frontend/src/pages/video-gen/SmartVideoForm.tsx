import React, { useEffect, useMemo, useState } from 'react';
import { Clapperboard, Crop, Expand, Loader2, Zap } from 'lucide-react';
import {
  AtMentionComposer,
  type PickedLibraryAsset,
  type UploadedMediaSlotItem,
} from '@/components/common/AtMentionComposer';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { PromptCraftTriggerButton } from '@/components/common/PromptCraftTriggerButton';
import type { MentionOption } from '@/types/api';
import { SMART_VIDEO_MODES } from './constants';
import { SmartVideoEnginePanel } from './SmartVideoEnginePanel';
import { SmartVideoFramePicker } from './SmartVideoFramePicker';
import type { H3StepPreset, SmartVideoFormState, SmartVideoMode, VideoRefFitMode } from './types';

const RATIO_TABLE: Array<{ id: SmartVideoFormState['aspectRatio']; val: number }> = [
  { id: '16:9', val: 16 / 9 },
  { id: '9:16', val: 9 / 16 },
  { id: '1:1', val: 1 },
  { id: '4:3', val: 4 / 3 },
  { id: '3:4', val: 3 / 4 },
];

function analyzeRefAspect(w: number, h: number, target: SmartVideoFormState['aspectRatio']) {
  const srcRatio = w / h;
  const targetMeta = RATIO_TABLE.find((r) => r.id === target) ?? RATIO_TABLE[0];
  const diff = Math.max(srcRatio / targetMeta.val, targetMeta.val / srcRatio);
  let best = RATIO_TABLE[0];
  let bestDiff = Infinity;
  for (const r of RATIO_TABLE) {
    const d = Math.max(srcRatio / r.val, r.val / srcRatio);
    if (d < bestDiff) {
      bestDiff = d;
      best = r;
    }
  }
  return { diff, bestRatio: best.id };
}

interface SmartVideoFormProps {
  form: SmartVideoFormState;
  mentionOptions: MentionOption[];
  uploadedMedia: UploadedMediaSlotItem[];
  submitting: boolean;
  errorMsg: string | null;
  onAttachMedia: (picked: PickedLibraryAsset) => UploadedMediaSlotItem | void;
  onChange: (patch: Partial<SmartVideoFormState>) => void;
  onSubmit: () => void;
}

function defaultPresetForMode(mode: SmartVideoMode): H3StepPreset {
  if (mode === 'fast_t2v' || mode === 'fl2va') return 'turbo_4';
  if (mode === 'ref2va') return 'turbo_8';
  return 'std_28';
}

/** 智能视频生成参数工作台：4 模式（含默认极速文生 17s）+ 自动最优 Turbo 预设 + @ 芯片编辑器 */
export const SmartVideoForm: React.FC<SmartVideoFormProps> = ({
  form,
  mentionOptions,
  uploadedMedia,
  submitting,
  errorMsg,
  onAttachMedia,
  onChange,
  onSubmit,
}) => {
  const hasRefMode = form.mode === 'fl2va' || form.mode === 'ref2va';
  const primaryRefUrl =
    form.mode === 'fl2va'
      ? (form.firstFrame?.url || form.lastFrame?.url || '')
      : form.mode === 'ref2va'
        ? (form.refImages[0]?.url || '')
        : '';
  const [refDims, setRefDims] = useState<{ w: number; h: number } | null>(null);

  useEffect(() => {
    if (!hasRefMode || !primaryRefUrl) {
      setRefDims(null);
      return;
    }
    let alive = true;
    const img = new window.Image();
    img.onload = () => {
      if (alive && img.naturalWidth > 0 && img.naturalHeight > 0) {
        setRefDims({ w: img.naturalWidth, h: img.naturalHeight });
      }
    };
    img.onerror = () => {
      if (alive) setRefDims(null);
    };
    img.src = primaryRefUrl;
    return () => {
      alive = false;
    };
  }, [hasRefMode, primaryRefUrl]);

  const aspectMismatch = useMemo(() => {
    if (!refDims) return null;
    const res = analyzeRefAspect(refDims.w, refDims.h, form.aspectRatio);
    return res.diff > 1.06 ? { ...res, w: refDims.w, h: refDims.h } : null;
  }, [refDims, form.aspectRatio]);

  return (
  <div className="studio-card space-y-4 rounded-2xl p-5">
    <div className="grid grid-cols-2 gap-2">
      {SMART_VIDEO_MODES.map((m) => (
        <button
          key={m.id}
          type="button"
          onClick={() => onChange({ mode: m.id, stepPreset: defaultPresetForMode(m.id) })}
          className={`rounded-xl border p-2.5 text-left transition-colors ${
            form.mode === m.id
              ? 'border-[var(--accent)] bg-[var(--accent-soft)]'
              : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] hover:border-[var(--border-strong)]'
          }`}
        >
          <div className="flex items-center justify-between gap-1">
            <span className="inline-flex items-center gap-1 text-xs font-semibold text-[var(--text-primary)]">
              {m.id === 'fast_t2v' && <Zap className="h-3.5 w-3.5 text-[var(--accent)]" />}
              <span>{m.label}</span>
            </span>
            <span className="rounded bg-[var(--bg-surface)] px-1.5 py-0.5 font-mono text-[10px] text-[var(--accent)]">
              {m.badge}
            </span>
          </div>
          <p className="mt-0.5 text-[10px] text-[var(--text-muted)]">{m.desc}</p>
        </button>
      ))}
    </div>

    {form.mode === 'fast_t2v' && (
      <div className="rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-2 text-[11px] text-[var(--text-primary)]">
        已开启「极速文生（17s）」：先由本机 Z-Image-Turbo 瞬时生成首帧并推送预览，随即接入 MiniMax-H3 Turbo 4 步出片（比纯 25 步提速 3–4 倍）。
      </div>
    )}

    <SmartVideoFramePicker
      mode={form.mode}
      firstFrame={form.firstFrame}
      lastFrame={form.lastFrame}
      refImages={form.refImages}
      onFirstFrame={(firstFrame) => onChange({ firstFrame })}
      onLastFrame={(lastFrame) => onChange({ lastFrame })}
      onRefImages={(refImages) => onChange({ refImages })}
    />

    {hasRefMode && primaryRefUrl && (
      <div className="space-y-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-2.5">
        <div className="flex flex-wrap items-center justify-between gap-2 text-[11px]">
          <span className="font-medium text-[var(--text-secondary)]">参考图比例适配</span>
          <div className="flex flex-wrap gap-1">
            {([
              { id: 'auto' as VideoRefFitMode, label: '智能自动' },
              { id: 'outpaint' as VideoRefFitMode, label: 'AI 智能扩图' },
              { id: 'smart_crop' as VideoRefFitMode, label: '主体智能裁剪' },
              { id: 'none' as VideoRefFitMode, label: '原图直传' },
            ]).map((opt) => (
              <button
                key={opt.id}
                type="button"
                onClick={() => onChange({ referenceFitMode: opt.id })}
                className={`rounded-md border px-2 py-0.5 text-[10px] font-medium transition-colors ${
                  form.referenceFitMode === opt.id
                    ? 'border-[var(--accent)] bg-[var(--accent-soft)] text-[var(--accent)]'
                    : 'border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                }`}
              >
                {opt.label}
              </button>
            ))}
          </div>
        </div>
        {aspectMismatch && (
          <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2.5 py-1.5 text-[11px] text-[var(--text-primary)]">
            <span className="inline-flex items-center gap-1.5">
              {aspectMismatch.diff > 1.38 ? <Expand className="h-3.5 w-3.5 shrink-0 text-[var(--accent)]" /> : <Crop className="h-3.5 w-3.5 shrink-0 text-[var(--accent)]" />}
              <span>
                首图约 {aspectMismatch.bestRatio}（{aspectMismatch.w}×{aspectMismatch.h}），与 {form.aspectRatio} 不一致：
                {form.referenceFitMode === 'none'
                  ? '已选原图直传，可能被视频模型拉伸'
                  : form.referenceFitMode === 'outpaint' || (form.referenceFitMode === 'auto' && aspectMismatch.diff > 1.38)
                    ? '提交后将自动 AI 智能扩图补全背景防压扁'
                    : '提交后将自动主体感知裁剪防切头'}
              </span>
            </span>
            {aspectMismatch.bestRatio !== form.aspectRatio && (
              <button
                type="button"
                onClick={() => onChange({ aspectRatio: aspectMismatch.bestRatio })}
                className="shrink-0 rounded-md border border-[var(--accent-border)] bg-[var(--bg-surface)] px-2 py-0.5 text-[10px] font-semibold text-[var(--accent)] hover:opacity-90"
              >
                一键改用 {aspectMismatch.bestRatio}
              </button>
            )}
          </div>
        )}
      </div>
    )}

    <SmartVideoEnginePanel form={form} onChange={onChange} />

    <div className="grid grid-cols-2 gap-2.5 text-xs sm:grid-cols-4">
      <label className="space-y-1">
        <span className="text-[11px] text-[var(--text-secondary)]">时长（秒）</span>
        <select
          value={form.duration}
          onChange={(e) => onChange({ duration: Number(e.target.value) })}
          className="studio-input w-full rounded-lg px-2 py-1.5 font-mono text-xs"
        >
          {[4, 5, 6, 8, 10].map((s) => (
            <option key={s} value={s}>{s} 秒</option>
          ))}
        </select>
      </label>
      <label className="space-y-1">
        <span className="text-[11px] text-[var(--text-secondary)]">画幅比例</span>
        <select
          value={form.aspectRatio}
          onChange={(e) => onChange({ aspectRatio: e.target.value as SmartVideoFormState['aspectRatio'] })}
          className="studio-input w-full rounded-lg px-2 py-1.5 font-mono text-xs"
        >
          {(['16:9', '9:16', '1:1', '4:3', '3:4'] as const).map((r) => (
            <option key={r} value={r}>{r}</option>
          ))}
        </select>
      </label>
      <label className="space-y-1">
        <span className="text-[11px] text-[var(--text-secondary)]">输出帧率</span>
        <select
          value={form.fps}
          onChange={(e) => onChange({ fps: Number(e.target.value) })}
          className="studio-input w-full rounded-lg px-2 py-1.5 font-mono text-xs"
        >
          {[24, 25, 30].map((f) => (
            <option key={f} value={f}>{f} fps</option>
          ))}
        </select>
      </label>
      <label className="flex cursor-pointer items-center gap-2 self-end rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1.5">
        <input
          type="checkbox"
          checked={form.generateSound}
          onChange={(e) => onChange({ generateSound: e.target.checked })}
          className="accent-[var(--accent)]"
        />
        <span className="text-[11px] font-medium text-[var(--text-primary)]">原生音效</span>
      </label>
    </div>

    <div className="flex items-center justify-between gap-2">
      <span className="text-[11px] font-medium text-[var(--text-secondary)]">视频提示词与音效设计</span>
      <PromptCraftTriggerButton
        label="插入情绪/运镜/风格技法"
        defaultDomain="camera_movement"
        moduleFilter="video-gen"
        onInsert={(txt) => onChange({ prompt: form.prompt.trim() ? `${form.prompt.trim()}\n${txt}` : txt })}
      />
    </div>

    <AtMentionComposer
      rows={3}
      value={form.prompt}
      options={mentionOptions}
      uploadedMedia={uploadedMedia}
      onAttachMedia={onAttachMedia}
      onChange={(prompt) => onChange({ prompt })}
      placeholder="输入镜头动作、运镜轨迹与环境音效，键入 @ 引用本页参考图或直达六大资产库..."
    />

    {errorMsg && <p className="text-xs text-[var(--status-err)]">{errorMsg}</p>}

    <button
      type="button"
      disabled={submitting || !form.prompt.trim()}
      onClick={onSubmit}
      className="inline-flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--accent)] py-2.5 text-sm font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
    >
      {submitting ? <Loader2 className="h-4 w-4 animate-spin" /> : <Clapperboard className="h-4 w-4" />}
      <span>{form.mode === 'fast_t2v' ? '提交极速文生任务（~17s）' : '提交视频渲染任务'}</span>
      <PointsCostBadge pricingKey="video" variant="on-accent" />
    </button>
  </div>
  );
};
