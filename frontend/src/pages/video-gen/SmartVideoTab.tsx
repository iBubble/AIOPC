import React, { useEffect, useMemo, useState } from 'react';
import { ExternalLink, Grid3X3, LayoutGrid, ListTree, PersonStanding, Wand2 } from 'lucide-react';
import { useNavigate } from 'react-router-dom';
import type { PickedLibraryAsset, UploadedMediaSlotItem } from '@/components/common/AtMentionComposer';
import { SplitScrollGrid, SplitScrollPane } from '@/components/common/SplitScrollLayout';
import { api } from '@/lib/api';
import { revokeBlobUrl } from '@/lib/mediaUrl';
import type { MentionOption, TaskRecord } from '@/types/api';
import { AiWriteDrawer } from './AiWriteDrawer';
import { H3_STEP_PRESETS } from './constants';
import { GridStoryboardDrawer } from './GridStoryboardDrawer';
import { appendAssetAuthToken, toUploadedMediaItems } from './helpers';
import { SmartVideoForm } from './SmartVideoForm';
import { SmartVideoQueue } from './SmartVideoQueue';
import type { H3WriteMode, LongWriteSegment, SmartVideoFormState, UploadedMediaSlot } from './types';

interface GridFrameTransferPayload {
  firstFrame: { assetId: string; name: string; url: string };
  lastFrame?: { assetId: string; name: string; url: string };
  prompt?: string;
  aspectRatio?: string;
}

interface SmartVideoTabProps {
  tasks: TaskRecord[];
  mentionOptions: MentionOption[];
  incomingPrompt?: { prompt: string; modality?: string; loraId?: string; loraScale?: number; seq: number } | null;
  incomingGridAssetId?: string;
  onConsumedGridAsset?: () => void;
  incomingGridFrames?: (GridFrameTransferPayload & { seq: number }) | null;
  onRefreshTasks: () => void;
  onTaskCreated: (task: TaskRecord) => void;
  onDeleteTask: (task: TaskRecord) => Promise<void>;
  activeGridTaskCount?: number;
  onOpenGridMaker?: () => void;
  onSendLongToDirector: (segments: LongWriteSegment[], title: string, extra?: { aspectRatio?: string; h3Mode?: H3WriteMode; refs?: UploadedMediaSlot[] }) => void;
}

const INITIAL_SMART_VIDEO_FORM: SmartVideoFormState = {
  mode: 'fast_t2v',
  engine: 'minimax_h3_local',
  externalModel: '',
  stepPreset: 'turbo_4',
  shortEdge: 544,
  loraId: '',
  loraScale: 1.0,
  aspectRatio: '16:9',
  referenceFitMode: 'auto',
  duration: 6,
  fps: 24,
  generateSound: true,
  prompt: '',
  firstFrame: null,
  lastFrame: null,
  refImages: [],
};

/** 智能视频生成标签页：默认极速文生 17s + 4 大工具抽屉 + 实时首帧/成片队列 */
export const SmartVideoTab: React.FC<SmartVideoTabProps> = ({
  tasks,
  mentionOptions,
  incomingPrompt,
  incomingGridAssetId,
  onConsumedGridAsset,
  incomingGridFrames,
  onRefreshTasks,
  onTaskCreated,
  onDeleteTask,
  activeGridTaskCount = 0,
  onOpenGridMaker,
  onSendLongToDirector,
}) => {
  const navigate = useNavigate();
  const [aiDrawer, setAiDrawer] = useState<'single' | 'long' | null>(null);
  const [gridOpen, setGridOpen] = useState(false);
  const [reuseGridTask, setReuseGridTask] = useState<TaskRecord | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [extraMentions, setExtraMentions] = useState<MentionOption[]>([]);

  const reusableGridTasks = useMemo(
    () =>
      tasks.filter((t) => {
        if (t.sub_mode !== 'grid_storyboard_compose') return false;
        const segs = (t.result_payload as Record<string, unknown> | undefined)?.completed_segments;
        return Array.isArray(segs) && segs.length > 0;
      }),
    [tasks],
  );

  const [form, setForm] = useState<SmartVideoFormState>({ ...INITIAL_SMART_VIDEO_FORM, refImages: [] });

  useEffect(() => {
    if (!incomingPrompt?.prompt) return;
    setForm((prev) => ({
      ...prev,
      prompt: incomingPrompt.prompt,
      mode: incomingPrompt.modality === 'i2v' ? 'fl2va' : prev.mode,
      stepPreset: incomingPrompt.modality === 'i2v' ? 'turbo_4' : prev.stepPreset,
      loraId: incomingPrompt.loraId || prev.loraId,
      loraScale: incomingPrompt.loraScale ?? prev.loraScale,
    }));
  }, [incomingPrompt]);

  const applyGridFrames = (gf: GridFrameTransferPayload) => {
    const validRatio = (['16:9', '9:16', '1:1', '4:3', '3:4'] as const).includes(gf.aspectRatio as SmartVideoFormState['aspectRatio'])
      ? (gf.aspectRatio as SmartVideoFormState['aspectRatio'])
      : undefined;
    const toSlot = (f: { assetId: string; name: string; url: string }, tag: string): UploadedMediaSlot => ({
      id: `${tag}_${f.assetId}_${Date.now()}`,
      assetId: f.assetId,
      name: f.name,
      url: appendAssetAuthToken(f.url || `/api/v1/assets/${encodeURIComponent(f.assetId)}/download?inline=1`),
      kind: 'image',
      uploading: false,
    });
    setForm((p) => ({
      ...p,
      mode: 'fl2va',
      stepPreset: 'std_28',
      shortEdge: 768,
      aspectRatio: validRatio ?? p.aspectRatio,
      prompt: gf.prompt?.trim() ? gf.prompt.trim() : p.prompt,
      firstFrame: toSlot(gf.firstFrame, 'grid_ff'),
      lastFrame: gf.lastFrame?.assetId ? toSlot(gf.lastFrame, 'grid_lf') : null,
    }));
  };

  useEffect(() => {
    if (incomingGridAssetId) setGridOpen(true);
  }, [incomingGridAssetId]);

  useEffect(() => {
    if (!incomingGridFrames?.firstFrame?.assetId) return;
    applyGridFrames(incomingGridFrames);
  }, [incomingGridFrames]);

  const currentRefSlots = useMemo<UploadedMediaSlot[]>(() => {
    if (form.mode === 'fl2va') return [form.firstFrame, form.lastFrame].filter((x): x is UploadedMediaSlot => Boolean(x));
    if (form.mode === 'ref2va') return form.refImages;
    return [];
  }, [form.mode, form.firstFrame, form.lastFrame, form.refImages]);

  const uploadedMedia = useMemo<UploadedMediaSlotItem[]>(
    () => toUploadedMediaItems(currentRefSlots),
    [currentRefSlots],
  );

  const handleAttachLibraryAsset = (picked: PickedLibraryAsset): UploadedMediaSlotItem | void => {
    const refId = (picked.assetId || picked.id || '').trim();
    if (!refId) return undefined;
    const url = appendAssetAuthToken(picked.thumbnailUrl || picked.url || `/api/v1/assets/${encodeURIComponent(refId)}/download?inline=1`);
    if (picked.kind === 'image' && form.mode === 'fl2va') {
      const slot: UploadedMediaSlot = { id: `lib_${refId}_${Date.now()}`, assetId: refId, name: picked.label, url, kind: 'image', uploading: false };
      if (!form.firstFrame) {
        setForm((p) => ({ ...p, firstFrame: slot }));
        return { kind: 'image', index: 0, id: slot.id, assetId: refId, label: `图1·${slot.name}`, thumbnailUrl: url };
      }
      if (!form.lastFrame) {
        setForm((p) => ({ ...p, lastFrame: slot }));
        return { kind: 'image', index: 1, id: slot.id, assetId: refId, label: `图2·${slot.name}`, thumbnailUrl: url };
      }
    }
    if (picked.kind === 'image' && form.mode === 'ref2va' && form.refImages.length < 9) {
      const idx = form.refImages.length;
      const slot: UploadedMediaSlot = { id: `lib_${refId}_${Date.now()}`, assetId: refId, name: picked.label, url, kind: 'image', uploading: false };
      setForm((p) => ({ ...p, refImages: [...p.refImages, slot] }));
      return { kind: 'image', index: idx, id: slot.id, assetId: refId, label: `图${idx + 1}·${slot.name}`, thumbnailUrl: url };
    }
    const optType: MentionOption['type'] =
      picked.kind === 'video' ? 'motion' : picked.kind === 'audio' ? 'voice' : picked.type === 'character' ? 'character' : 'asset';
    setExtraMentions((prev) =>
      prev.some((m) => m.id === refId)
        ? prev
        : [...prev, { id: refId, type: optType, label: picked.label, subtitle: picked.subtitle, thumbnail_url: url }],
    );
    return undefined;
  };

  const mergedMentions = useMemo<MentionOption[]>(() => {
    const localRefs: MentionOption[] = currentRefSlots.map((slot, idx) => ({
      id: slot.assetId || slot.id,
      type: 'asset',
      label: `图${idx + 1}·${slot.name}`,
      subtitle: '本页参考图',
      thumbnail_url: slot.url,
    }));
    return [...localRefs, ...extraMentions, ...mentionOptions];
  }, [currentRefSlots, extraMentions, mentionOptions]);

  const defaultWriteMode: H3WriteMode =
    form.mode === 'fl2va' ? (form.lastFrame ? 'fl2va' : 'i2va') : form.mode === 'ref2va' ? 'ref2va' : 't2va';

  const handleSubmit = async () => {
    if (!form.prompt.trim()) return;
    setSubmitting(true);
    setErrorMsg(null);
    try {
      const rawPreset = H3_STEP_PRESETS.find((p) => p.id === form.stepPreset) ?? H3_STEP_PRESETS[2];
      const preset = rawPreset.supportedModes.includes(form.mode) ? rawPreset : H3_STEP_PRESETS[2];
      const inputAssetIds = currentRefSlots.map((i) => i.assetId).filter(Boolean);
      const resolvedTurboMode =
        preset.id === 'turbo_8'
          ? form.mode === 'fl2va'
            ? 'fl2v_turbo8'
            : 'ref2v_turbo8'
          : preset.turboMode;
      const payload = {
        task: form.mode,
        mode: form.mode,
        channel: form.engine === 'external_video_api' ? 'video_api' : 'srvor_local',
        model: form.engine === 'external_video_api' ? form.externalModel || undefined : 'MiniMax-H3',
        prompt: form.prompt.trim(),
        aspect_ratio: form.aspectRatio,
        short_edge: form.shortEdge || undefined,
        duration: form.duration,
        duration_sec: form.duration,
        fps: form.fps,
        generate_sound: form.generateSound,
        num_inference_steps: preset.steps,
        turbo_mode: resolvedTurboMode || undefined,
        sampler_mode: resolvedTurboMode ? undefined : 'res_multistep',
        lora_id: form.loraId || undefined,
        lora_scale: form.loraId ? form.loraScale : undefined,
        reference_asset_ids: inputAssetIds,
        reference_fit_mode: form.referenceFitMode,
      };
      const res = await api.post<{ task?: TaskRecord; task_id?: string }>('/api/v1/videos/generate', payload);
      onTaskCreated(
        res.task ?? {
          id: res.task_id || `tsk_vid_${Date.now()}`,
          module: 'video',
          sub_mode: form.mode,
          title: form.prompt.slice(0, 36),
          status: 'queued',
          progress: 5,
          stage: form.mode === 'fast_t2v' ? 'Z-Image 首帧与 H3 4步排队中' : 'MiniMax-H3 视频任务排队中',
          params_snapshot: payload,
          created_at: new Date().toISOString(),
        },
      );
      [form.firstFrame, form.lastFrame, ...form.refImages].forEach((slot) => revokeBlobUrl(slot?.url));
      setForm({ ...INITIAL_SMART_VIDEO_FORM, refImages: [] });
      setExtraMentions([]);
      setErrorMsg(null);
      onRefreshTasks();
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '提交视频生成任务失败');
    } finally {
      setSubmitting(false);
    }
  };

  const handleReuseTask = (task: TaskRecord) => {
    const snap = (task.params_snapshot ?? {}) as Record<string, unknown>;
    setForm((prev) => {
      const rawMode = String(snap.mode ?? snap.task ?? prev.mode).toLowerCase();
      const nextMode: SmartVideoFormState['mode'] =
        rawMode === 'fast_t2v' || rawMode === 't2va' || rawMode === 'fl2va' || rawMode === 'ref2va'
          ? rawMode
          : prev.mode;
      const rawTurbo = String(snap.turbo_mode ?? '');
      const rawSteps = Number(snap.num_inference_steps ?? 0);
      const nextPreset: SmartVideoFormState['stepPreset'] =
        nextMode === 'fast_t2v' || rawTurbo === 'fl2v_turbo4'
          ? 'turbo_4'
          : rawTurbo === 'ref2v_turbo8' || rawTurbo === 'fl2v_turbo8'
            ? 'turbo_8'
            : nextMode === 't2va' || rawSteps >= 20
              ? 'std_28'
              : nextMode === 'fl2va'
                ? 'turbo_4'
                : 'turbo_8';
      const rawEdge = Number(snap.short_edge ?? prev.shortEdge);
      const nextEdge: SmartVideoFormState['shortEdge'] =
        rawEdge === 512 || rawEdge === 544 || rawEdge === 768 ? rawEdge : prev.shortEdge;
      const rawIds = Array.isArray(snap.reference_asset_ids)
        ? snap.reference_asset_ids.map((x) => String(x ?? '').trim()).filter(Boolean)
        : [];
      const toSlot = (aid: string, idx: number): UploadedMediaSlot => ({
        id: `reuse_${aid}_${idx}`,
        assetId: aid,
        name: `参考图${idx + 1}`,
        url: appendAssetAuthToken(`/api/v1/assets/${encodeURIComponent(aid)}/download?inline=1&thumb=1`),
        kind: 'image',
        uploading: false,
      });
      const restoredSlots = rawIds.map(toSlot);
      const ffId = typeof snap.first_frame_asset_id === 'string' ? snap.first_frame_asset_id.trim() : '';
      const lfId = typeof snap.last_frame_asset_id === 'string' ? snap.last_frame_asset_id.trim() : '';
      const rawFit = String(snap.reference_fit_mode ?? 'auto');
      const nextFit: SmartVideoFormState['referenceFitMode'] =
        rawFit === 'outpaint' || rawFit === 'smart_crop' || rawFit === 'none' ? rawFit : 'auto';
      return {
        ...prev,
        prompt: String(snap.prompt ?? prev.prompt),
        mode: nextMode,
        stepPreset: nextPreset,
        shortEdge: nextEdge,
        aspectRatio: (snap.aspect_ratio as SmartVideoFormState['aspectRatio']) || prev.aspectRatio,
        referenceFitMode: nextFit,
        duration: Number(snap.duration_sec ?? snap.duration ?? prev.duration) || prev.duration,
        fps: Number(snap.fps ?? prev.fps) || prev.fps,
        generateSound: typeof snap.generate_sound === 'boolean' ? snap.generate_sound : prev.generateSound,
        loraId: typeof snap.lora_id === 'string' ? snap.lora_id : prev.loraId,
        loraScale: typeof snap.lora_scale === 'number' ? snap.lora_scale : prev.loraScale,
        refImages: restoredSlots.length > 0 ? restoredSlots.slice(0, 9) : prev.refImages,
        firstFrame:
          nextMode === 'fl2va'
            ? (ffId ? toSlot(ffId, 0) : restoredSlots[0] ?? prev.firstFrame)
            : prev.firstFrame,
        lastFrame:
          nextMode === 'fl2va'
            ? (lfId ? toSlot(lfId, 1) : restoredSlots[1] ?? prev.lastFrame)
            : prev.lastFrame,
      };
    });
  };

  return (
    <div className="space-y-5">
      <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-5">
        <button type="button" onClick={() => setAiDrawer('single')} className="studio-card flex items-center gap-3 rounded-xl px-3.5 py-3 text-left hover:border-[var(--accent)]">
          <Wand2 className="h-4 w-4 shrink-0 text-[var(--accent)]" />
          <div className="min-w-0">
            <div className="text-xs font-semibold text-[var(--text-primary)]">单段 AI 写作</div>
            <div className="truncate text-[11px] text-[var(--text-muted)]">H3 五模式结构化输出与策略润色</div>
          </div>
        </button>
        <button type="button" onClick={() => setAiDrawer('long')} className="studio-card flex items-center gap-3 rounded-xl px-3.5 py-3 text-left hover:border-[var(--accent)]">
          <ListTree className="h-4 w-4 shrink-0 text-[var(--accent)]" />
          <div className="min-w-0">
            <div className="text-xs font-semibold text-[var(--text-primary)]">长视频 1–3 段拆解</div>
            <div className="truncate text-[11px] text-[var(--text-muted)]">10s/20s/30s 连续拆段送入导演台</div>
          </div>
        </button>
        <button type="button" onClick={() => (onOpenGridMaker ? onOpenGridMaker() : navigate('/video-gen?tab=grid-storyboard'))} className="studio-card flex items-center gap-3 rounded-xl px-3.5 py-3 text-left hover:border-[var(--accent)]">
          <LayoutGrid className="h-4 w-4 shrink-0 text-[var(--accent)]" />
          <div className="min-w-0 flex-1">
            <div className="flex items-center gap-1.5 text-xs font-semibold text-[var(--text-primary)]">
              <span>宫格分镜图制作</span>
              {activeGridTaskCount > 0 && (
                <span className="rounded-full bg-[var(--accent-soft)] px-1.5 py-0.5 font-mono text-[10px] font-semibold text-[var(--accent)]">
                  {activeGridTaskCount}
                </span>
              )}
            </div>
            <div className="truncate text-[11px] text-[var(--text-muted)]">6/9/18/25 宫格拆镜生图 · 单格重绘</div>
          </div>
        </button>
        <button type="button" onClick={() => setGridOpen(true)} className="studio-card flex items-center gap-3 rounded-xl px-3.5 py-3 text-left hover:border-[var(--accent)]">
          <Grid3X3 className="h-4 w-4 shrink-0 text-[var(--accent)]" />
          <div className="min-w-0">
            <div className="text-xs font-semibold text-[var(--text-primary)]">宫格分镜拆格器</div>
            <div className="truncate text-[11px] text-[var(--text-muted)]">6/9/18/25 宫格看图写词 · 框选修图</div>
          </div>
        </button>
        <div className="studio-card flex items-center justify-between gap-2 rounded-xl px-3.5 py-2.5">
          <div className="flex min-w-0 items-center gap-2.5">
            <PersonStanding className="h-4 w-4 shrink-0 text-[var(--accent)]" />
            <div className="min-w-0">
              <div className="text-xs font-semibold text-[var(--text-primary)]">白模动作复刻</div>
              <div className="mt-0.5 flex items-center gap-2 text-[11px]">
                <button type="button" onClick={() => navigate('/video-replica')} className="inline-flex items-center gap-0.5 text-[var(--accent)] hover:underline">
                  <span>视频复刻</span><ExternalLink className="h-2.5 w-2.5" />
                </button>
                <button type="button" onClick={() => navigate('/character-lib', { state: { tab: 'motion-templates' } })} className="inline-flex items-center gap-0.5 text-[var(--text-secondary)] hover:text-[var(--accent)]">
                  <span>动作库</span><ExternalLink className="h-2.5 w-2.5" />
                </button>
              </div>
            </div>
          </div>
        </div>
      </div>

      <SplitScrollGrid breakpoint="xl" gap="6">
        <SplitScrollPane className="xl:col-span-6">
          <SmartVideoForm
            form={form}
            mentionOptions={mergedMentions}
            uploadedMedia={uploadedMedia}
            submitting={submitting}
            errorMsg={errorMsg}
            onAttachMedia={handleAttachLibraryAsset}
            onChange={(patch) =>
              setForm((p) => {
                const next = { ...p, ...patch };
                if (patch.mode === 'ref2va' && next.refImages.length === 0) {
                  const carried = [p.firstFrame, p.lastFrame].filter((x): x is UploadedMediaSlot => Boolean(x));
                  if (carried.length > 0) next.refImages = carried;
                } else if (patch.mode === 'fl2va' && !next.firstFrame && !next.lastFrame && p.refImages.length > 0) {
                  next.firstFrame = p.refImages[0] ?? null;
                  next.lastFrame = p.refImages[1] ?? null;
                }
                return next;
              })
            }
            onSubmit={() => void handleSubmit()}
          />
        </SplitScrollPane>
        <SplitScrollPane className="xl:col-span-6">
          <SmartVideoQueue
            tasks={tasks}
            onRefresh={onRefreshTasks}
            onReuseTask={handleReuseTask}
            onPartialRerunGridTask={(t) => {
              setReuseGridTask(t);
              setGridOpen(true);
            }}
            onDeleteTask={onDeleteTask}
          />
        </SplitScrollPane>
      </SplitScrollGrid>

      <AiWriteDrawer
        mode={aiDrawer}
        initialH3Mode={defaultWriteMode}
        initialIdea={form.prompt}
        aspectRatio={form.aspectRatio}
        durationSec={form.duration}
        refSlots={currentRefSlots}
        mentionOptions={mergedMentions}
        onClose={() => setAiDrawer(null)}
        onApplySingle={(prompt, meta) =>
          setForm((p) => {
            const refs = meta?.refs ?? [];
            const hm = meta?.h3Mode;
            const next: SmartVideoFormState = { ...p, prompt };
            if (hm === 'ref2va' || (refs.length >= 2 && hm !== 'fl2va')) {
              next.mode = 'ref2va';
              next.stepPreset = 'turbo_8';
              if (refs.length > 0) next.refImages = refs.slice(0, 9);
            } else if (hm === 'fl2va') {
              next.mode = 'fl2va';
              next.stepPreset = 'turbo_4';
              if (refs.length > 0) {
                next.firstFrame = refs[0] ?? null;
                next.lastFrame = refs[1] ?? null;
                next.refImages = refs.slice(0, 9);
              }
            } else if (hm === 'i2va') {
              next.mode = 'fl2va';
              next.stepPreset = 'turbo_4';
              if (refs.length > 0) {
                next.firstFrame = refs[0] ?? null;
                next.lastFrame = null;
                next.refImages = refs.slice(0, 9);
              }
            } else if (hm === 'l2va') {
              next.mode = 'fl2va';
              next.stepPreset = 'turbo_4';
              if (refs.length > 0) {
                next.firstFrame = null;
                next.lastFrame = refs[0] ?? null;
                next.refImages = refs.slice(0, 9);
              }
            }
            return next;
          })
        }
        onSendLongToDirector={(segs, title, extra) =>
          onSendLongToDirector(segs, title, {
            ...extra,
            refs: extra?.refs && extra.refs.length > 0 ? extra.refs : currentRefSlots,
          })
        }
      />
      <GridStoryboardDrawer
        open={gridOpen}
        initialAssetId={incomingGridAssetId}
        onConsumedInitialAsset={onConsumedGridAsset}
        reusableGridTasks={reusableGridTasks}
        initialReuseTask={reuseGridTask}
        onConsumedReuseTask={() => setReuseGridTask(null)}
        onClose={() => {
          setReuseGridTask(null);
          setGridOpen(false);
        }}
        onOpenGridMaker={onOpenGridMaker}
        onTaskCreated={onTaskCreated}
        onSendFramesToSmartVideo={applyGridFrames}
      />
    </div>
  );
};
