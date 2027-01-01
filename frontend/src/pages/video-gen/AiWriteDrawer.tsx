import React, { useEffect, useMemo, useRef, useState } from 'react';
import { FolderOpen, ImagePlus, Loader2, Sparkles, Wand2, X } from 'lucide-react';
import { AssetLibraryPickerModal } from '@/components/common/AssetLibraryPickerModal';
import { AtMentionComposer, type PickedLibraryAsset, type UploadedMediaSlotItem } from '@/components/common/AtMentionComposer';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { PromptCraftTriggerButton } from '@/components/common/PromptCraftTriggerButton';
import { api } from '@/lib/api';
import { uploadFileDirect } from '@/lib/uploader';
import { useEscapeKey } from '@/lib/useEscapeKey';
import type { MentionOption } from '@/types/api';
import { AiWriteCraftPanel, type ThreeAxisState } from './AiWriteCraftPanel';
import { AiWriteResultPanel } from './AiWriteResultPanel';
import { CREATIVE_STRATEGIES_FALLBACK, H3_WRITE_MODES } from './constants';
import { appendAssetAuthToken, toUploadedMediaItems } from './helpers';
import type {
  CreativeStrategyOption,
  H3StructuredFields,
  H3ValidationReport,
  H3WriteMode,
  LongWriteSegment,
  UploadedMediaSlot,
} from './types';

interface AiWriteDrawerProps {
  mode: 'single' | 'long' | null;
  initialH3Mode?: H3WriteMode;
  initialIdea?: string;
  aspectRatio?: string;
  durationSec?: number;
  refSlots?: UploadedMediaSlot[];
  mentionOptions?: MentionOption[];
  onClose: () => void;
  onApplySingle: (prompt: string, meta?: { h3Mode: H3WriteMode; refs: UploadedMediaSlot[] }) => void;
  onSendLongToDirector: (segments: LongWriteSegment[], title: string, extra?: { aspectRatio?: string; h3Mode?: H3WriteMode; refs?: UploadedMediaSlot[] }) => void;
}

/** 快捷抽屉：H3 五模式(含 l2va) + 9 套导演与广告创意策略 + 真人感三轴/情绪弧线 + 结构化输出 */
export const AiWriteDrawer: React.FC<AiWriteDrawerProps> = ({
  mode,
  initialH3Mode = 't2va',
  initialIdea = '',
  aspectRatio = '16:9',
  durationSec = 8,
  refSlots = [],
  mentionOptions = [],
  onClose,
  onApplySingle,
  onSendLongToDirector,
}) => {
  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const [pickerOpen, setPickerOpen] = useState(false);
  const [drawerRefs, setDrawerRefs] = useState<UploadedMediaSlot[]>(refSlots);
  const [idea, setIdea] = useState(initialIdea);
  const [h3Mode, setH3Mode] = useState<H3WriteMode>(initialH3Mode);
  const [strategyId, setStrategyId] = useState('general-director');
  const [strategies, setStrategies] = useState<CreativeStrategyOption[]>(CREATIVE_STRATEGIES_FALLBACK);
  const [segmentDuration, setSegmentDuration] = useState<10 | 20>(10);
  const [segmentCount, setSegmentCount] = useState<1 | 2 | 3>(2);
  const [loading, setLoading] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [singleResult, setSingleResult] = useState('');
  const [alignmentLine, setAlignmentLine] = useState('');
  const [structuredH3, setStructuredH3] = useState<H3StructuredFields | null>(null);
  const [validationReport, setValidationReport] = useState<H3ValidationReport | null>(null);
  const [longSegments, setLongSegments] = useState<LongWriteSegment[]>([]);
  const [craftEnabled, setCraftEnabled] = useState(false);
  const [emotionArcId, setEmotionArcId] = useState('');
  const [cameraCraftId, setCameraCraftId] = useState('');
  const [threeAxis, setThreeAxis] = useState<ThreeAxisState>({ pressure: 4, amplitude: 2, control: 4 });

  const prevModeRef = useRef<'single' | 'long' | null>(null);

  useEscapeKey(Boolean(mode) && !pickerOpen, onClose);

  const uploadedMedia = useMemo(() => toUploadedMediaItems(drawerRefs), [drawerRefs]);

  useEffect(() => {
    if (mode && prevModeRef.current !== mode) {
      setH3Mode(initialH3Mode);
      setDrawerRefs(refSlots);
      setIdea(initialIdea);
      setErrorMsg(null);
    }
    prevModeRef.current = mode;
  }, [mode, initialH3Mode, initialIdea, refSlots]);

  useEffect(() => {
    api
      .get<{ creative_strategies?: Array<Record<string, unknown>> }>('/api/v1/director/works')
      .then((res) => {
        const list = Array.isArray(res?.creative_strategies) ? res.creative_strategies : [];
        if (list.length > 0) {
          setStrategies(
            list.map((s) => ({
              id: String(s.id ?? 'general-director'),
              category: String(s.category ?? '导演策略'),
              title: String(s.title ?? s.name ?? s.id ?? ''),
              summary: String(s.summary ?? s.tagline ?? ''),
            })),
          );
        }
      })
      .catch(() => undefined);
  }, []);

  if (!mode) return null;

  const refCountError = (() => {
    if (h3Mode === 'i2va' && drawerRefs.length !== 1) return 'I2VA 图生视频需要且仅需 1 张首帧参考图。';
    if (h3Mode === 'l2va' && drawerRefs.length !== 1) return 'L2VA 尾帧生视频需要且仅需 1 张尾帧参考图。';
    if (h3Mode === 'fl2va' && drawerRefs.length !== 2) return 'FL2VA 首尾帧模式需要 2 张首尾参考图。';
    if (h3Mode === 'ref2va' && (drawerRefs.length < 2 || drawerRefs.length > 9)) return 'Ref2VA 多图参考视频需要 2–9 张参考图。';
    return null;
  })();

  const handleUploadDrawerRefs = async (files: FileList) => {
    const batch = Array.from(files).slice(0, Math.max(0, 9 - drawerRefs.length));
    let next = [...drawerRefs];
    for (const file of batch) {
      const asset = await uploadFileDirect(file, 'video_ref');
      const url = appendAssetAuthToken(asset.url || `/api/v1/assets/${encodeURIComponent(asset.id)}/download?inline=1`);
      next = [...next, { id: `dw_${asset.id}`, assetId: asset.id, name: file.name, url, kind: 'image' }];
    }
    setDrawerRefs(next);
  };

  const handleAttachDrawerMedia = (picked: PickedLibraryAsset): UploadedMediaSlotItem | void => {
    const refId = (picked.assetId || picked.id || '').trim();
    if (!refId || picked.kind !== 'image' || drawerRefs.length >= 9) return undefined;
    const url = appendAssetAuthToken(picked.thumbnailUrl || picked.url || `/api/v1/assets/${encodeURIComponent(refId)}/download?inline=1`);
    const existingIdx = drawerRefs.findIndex((r) => r.assetId === refId || r.id === refId);
    if (existingIdx >= 0) return { kind: 'image', index: existingIdx, id: drawerRefs[existingIdx].id, assetId: refId, label: drawerRefs[existingIdx].name, thumbnailUrl: url };
    const slot: UploadedMediaSlot = { id: `dw_${refId}`, assetId: refId, name: picked.label, url, kind: 'image' };
    setDrawerRefs((p) => [...p, slot]);
    return { kind: 'image', index: drawerRefs.length, id: slot.id, assetId: refId, label: `图${drawerRefs.length + 1}·${picked.label}`, thumbnailUrl: url };
  };

  const handleGenerate = async () => {
    if (!idea.trim()) return;
    if (refCountError) {
      setErrorMsg(refCountError);
      return;
    }
    setLoading(true);
    setErrorMsg(null);
    const refAssetIds = drawerRefs.map((s) => s.assetId).filter(Boolean);
    const activeStrat = strategies.find((s) => s.id === strategyId);
    const craftPayload = craftEnabled
      ? {
          emotion_arc_id: emotionArcId || undefined,
          camera_craft_id: cameraCraftId || undefined,
          three_axis: threeAxis,
        }
      : {};
    try {
      if (mode === 'single') {
        const res = await api.post<Record<string, unknown>>('/api/v1/videos/ai-write', {
          idea: idea.trim(),
          requirement: idea.trim(),
          mode: h3Mode,
          h3_mode: h3Mode,
          strategy: activeStrat?.title || strategyId,
          creative_profile_id: strategyId,
          duration_sec: durationSec,
          aspect_ratio: aspectRatio,
          reference_asset_ids: refAssetIds,
          ...craftPayload,
        });
        setSingleResult(String(res.prompt ?? res.prompt_en ?? res.prompt_zh ?? res.text ?? ''));
        setAlignmentLine(typeof res.alignment_line === 'string' ? res.alignment_line : '');
        setStructuredH3((res.structured_h3 as H3StructuredFields) ?? null);
        setValidationReport((res.validation_report as H3ValidationReport) ?? null);
      } else {
        const totalSec = segmentCount * segmentDuration;
        const res = await api.post<{ segments?: Array<Record<string, unknown>>; local_director_note?: string }>('/api/v1/videos/long-write', {
          story: idea.trim(),
          mode: h3Mode,
          h3_mode: h3Mode,
          creative_profile_id: strategyId,
          style: activeStrat?.title || strategyId,
          total_duration_sec: Math.min(30, totalSec),
          segment_duration: segmentDuration,
          segment_count: segmentCount,
          aspect_ratio: aspectRatio,
          reference_asset_ids: refAssetIds,
          ...craftPayload,
        });
        const list = Array.isArray(res.segments) ? res.segments : [];
        setLongSegments(
          list.map((s, idx) => ({
            index: Number(s.index ?? idx + 1),
            duration_s: Number(s.duration_sec ?? s.duration_s ?? 10) || 10,
            prompt: String(s.prompt ?? s.prompt_en ?? s.prompt_zh ?? ''),
            shot_size: typeof s.shot_size === 'string' ? s.shot_size : undefined,
            camera_movement: typeof s.camera_movement === 'string' ? s.camera_movement : undefined,
            structured_h3: (s.structured_h3 as H3StructuredFields) ?? undefined,
            validation_report: (s.validation_report as H3ValidationReport) ?? undefined,
          })),
        );
      }
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : 'AI 写作服务暂不可用');
    } finally {
      setLoading(false);
    }
  };

  return (
    <>
    <div role="dialog" aria-modal="true" aria-label={mode === 'single' ? '单段 AI 写作' : '长视频 1–3 段连续拆解写作'} className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] p-4 backdrop-blur-sm" onClick={onClose}>
      <div className="flex max-h-[90vh] w-full max-w-4xl flex-col overflow-hidden rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] shadow-[var(--shadow-popover)]" onClick={(e) => e.stopPropagation()}>
        <div className="flex items-center justify-between border-b border-[var(--border-subtle)] px-5 py-3.5">
          <div className="flex items-center gap-2">
            <Wand2 className="h-4 w-4 text-[var(--accent)]" />
            <h3 className="text-sm font-semibold text-[var(--text-primary)]">
              {mode === 'single' ? '单段 AI 写作 · MiniMax-H3 导演台' : '长视频 1–3 段连续拆解写作'}
            </h3>
          </div>
          <button type="button" onClick={onClose} className="rounded-lg p-1 text-[var(--text-muted)] hover:text-[var(--text-primary)]"><X className="h-4 w-4" /></button>
        </div>
        <div className="flex-1 space-y-4 overflow-y-auto p-5">
          <div className="grid grid-cols-1 gap-2.5 text-xs sm:grid-cols-2">
            <label className="space-y-1">
              <span className="font-medium text-[var(--text-secondary)]">H3 官方模式（5 模式含 L2VA）</span>
              <select value={h3Mode} onChange={(e) => setH3Mode(e.target.value as H3WriteMode)} className="studio-input w-full rounded-lg px-2.5 py-1.5 text-xs">
                {H3_WRITE_MODES.map((m) => <option key={m.id} value={m.id}>{m.label} · {m.reqRefs}</option>)}
              </select>
            </label>
            <label className="space-y-1">
              <span className="font-medium text-[var(--text-secondary)]">广告创意策略</span>
              <select value={strategyId} onChange={(e) => setStrategyId(e.target.value)} className="studio-input w-full rounded-lg px-2.5 py-1.5 text-xs">
                {strategies.map((s) => <option key={s.id} value={s.id}>{s.category} · {s.title}</option>)}
              </select>
            </label>
          </div>
          {mode === 'long' && (
            <div className="grid grid-cols-1 gap-2.5 text-xs sm:grid-cols-2">
              <label className="space-y-1">
                <span className="font-medium text-[var(--text-secondary)]">分段长度</span>
                <select value={segmentDuration} onChange={(e) => { setSegmentDuration(Number(e.target.value) as 10 | 20); setLongSegments([]); }} className="studio-input w-full rounded-lg px-2.5 py-1.5 text-xs">
                  <option value={10}>每段 10 秒（本地原生直出）</option>
                  <option value={20}>每段 20 秒（自动拆 2×10s）</option>
                </select>
              </label>
              <label className="space-y-1">
                <span className="font-medium text-[var(--text-secondary)]">视频总时长 / 段数</span>
                <select value={segmentCount} onChange={(e) => { setSegmentCount(Number(e.target.value) as 1 | 2 | 3); setLongSegments([]); }} className="studio-input w-full rounded-lg px-2.5 py-1.5 text-xs">
                  {[1, 2, 3].map((n) => <option key={n} value={n}>{n * segmentDuration} 秒 · {n} 段</option>)}
                </select>
              </label>
            </div>
          )}
          {h3Mode !== 't2va' && (
            <div className="space-y-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-2.5 text-xs">
              <div className="flex items-center justify-between text-[11px]">
                <span className="font-medium text-[var(--text-secondary)]">参考图（{drawerRefs.length}/9）</span>
                <div className="flex gap-1.5">
                  <input ref={fileInputRef} type="file" accept="image/*" multiple className="hidden" onChange={(e) => { if (e.target.files) void handleUploadDrawerRefs(e.target.files); e.target.value = ''; }} />
                  <button type="button" onClick={() => fileInputRef.current?.click()} className="inline-flex items-center gap-1 rounded border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-0.5 text-[10px]"><ImagePlus className="h-3 w-3" />上传</button>
                  <button type="button" onClick={() => setPickerOpen(true)} className="inline-flex items-center gap-1 rounded border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-0.5 text-[10px] text-[var(--accent)]"><FolderOpen className="h-3 w-3" />素材库</button>
                </div>
              </div>
              {drawerRefs.length > 0 && (
                <div className="flex flex-wrap gap-1.5">
                  {drawerRefs.map((r, i) => (
                    <span key={r.id} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-1.5 py-0.5 text-[10px]">
                      <img src={r.url} alt={r.name} className="h-5 w-5 rounded object-cover" />
                      <span className="font-mono text-[var(--accent)]">图{i + 1}</span>
                      <button type="button" onClick={() => setDrawerRefs((p) => p.filter((x) => x.id !== r.id))}><X className="h-3 w-3" /></button>
                    </span>
                  ))}
                </div>
              )}
            </div>
          )}
          <div className="space-y-1.5 text-xs">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="font-medium text-[var(--text-secondary)]">创意主题 / 剧情简述（已绑定 {drawerRefs.length} 张参考图 · {aspectRatio}）</span>
              <PromptCraftTriggerButton
                label="插入表情/运镜词"
                defaultDomain="expression"
                moduleFilter="video-gen"
                onInsert={(txt) => setIdea((prev) => (prev.trim() ? `${prev.trim()}，${txt}` : txt))}
              />
            </div>
            <AtMentionComposer rows={3} value={idea} options={mentionOptions} uploadedMedia={uploadedMedia} onAttachMedia={handleAttachDrawerMedia} onChange={setIdea} placeholder="例如：雨夜霓虹咖啡馆，主理人手冲咖啡蒸汽升腾，镜头从特写缓慢拉远..." />
          </div>
          <AiWriteCraftPanel
            enabled={craftEnabled}
            emotionArcId={emotionArcId}
            cameraCraftId={cameraCraftId}
            threeAxis={threeAxis}
            onEnabledChange={setCraftEnabled}
            onEmotionArcChange={setEmotionArcId}
            onCameraCraftChange={setCameraCraftId}
            onThreeAxisChange={setThreeAxis}
          />
          <button type="button" disabled={loading || !idea.trim()} onClick={() => void handleGenerate()} className="inline-flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--accent)] py-2.5 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
            {loading ? <Loader2 className="h-4 w-4 animate-spin" /> : <Sparkles className="h-4 w-4" />}
            <span>{mode === 'single' ? '生成 H3 结构化导演提示词' : `生成 ${segmentCount} 条 · ${segmentCount} 段连续提示词`}</span>
            <PointsCostBadge pricingKey={mode === 'single' ? 'video_ai_write' : 'video_long_write'} variant="on-accent" />
          </button>
          {errorMsg && <p className="text-xs text-[var(--status-err)]">{errorMsg}</p>}
          <AiWriteResultPanel
            mode={mode}
            h3Mode={h3Mode}
            singleResult={singleResult}
            alignmentLine={alignmentLine}
            structuredH3={structuredH3}
            validationReport={validationReport}
            longSegments={longSegments}
            mentionOptions={mentionOptions}
            uploadedMedia={uploadedMedia}
            onSingleChange={setSingleResult}
            onLongSegmentChange={(i, p) => setLongSegments((prev) => prev.map((s, idx) => (idx === i ? { ...s, prompt: p } : s)))}
            onApplySingle={() => { onApplySingle(singleResult, { h3Mode, refs: drawerRefs }); onClose(); }}
            onSendLong={() => { onSendLongToDirector(longSegments, idea.slice(0, 32), { aspectRatio, h3Mode, refs: drawerRefs }); onClose(); }}
          />
        </div>
      </div>
    </div>
      <AssetLibraryPickerModal open={pickerOpen} title="选择 H3 参考图" category="image" onClose={() => setPickerOpen(false)} onSelect={(asset) => {
        if (drawerRefs.length >= 9 || drawerRefs.some((r) => r.assetId === asset.id)) return;
        setDrawerRefs((p) => [...p, { id: `dw_${asset.id}`, assetId: asset.id, name: asset.filename || asset.id, url: appendAssetAuthToken(asset.thumbnail_url || asset.url || `/api/v1/assets/${encodeURIComponent(asset.id)}/download?inline=1`), kind: 'image' }]);
      }} />
    </>
  );
};
