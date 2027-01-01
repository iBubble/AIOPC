import React, { useMemo, useState } from 'react';
import { BookmarkPlus, CheckCircle2, Clapperboard, Loader2, Plus, X } from 'lucide-react';
import type { UploadedMediaSlotItem } from '@/components/common/AtMentionComposer';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { SplitScrollGrid, SplitScrollPane } from '@/components/common/SplitScrollLayout';
import { api } from '@/lib/api';
import { revokeBlobUrl } from '@/lib/mediaUrl';
import type { MentionOption, TaskRecord } from '@/types/api';
import { CommonAssetsBar } from './CommonAssetsBar';
import { DEFAULT_DIRECTOR_ADVANCED, DEFAULT_DIRECTOR_ENHANCEMENTS, SEMANTIC_BRIDGE_MODES, createDefaultSegment, resolveWorkflowAdvancedPreset } from './constants';
import { DirectorQueueSection } from './DirectorQueueSection';
import { DirectorSegmentCard } from './DirectorSegmentCard';
import { DirectorToolbarCard } from './DirectorToolbarCard';
import { normalizeImportedSegments, toUploadedMediaItems, appendAssetAuthToken } from './helpers';
import { SaveDirectorPackModal } from './SaveDirectorPackModal';
import type { CommonAssetsState, DirectorAdvancedParams, DirectorEnhancements, DirectorMode, DirectorSegment, DirectorWorkflowId, IncomingSegmentLike } from './types';

interface DirectorConsoleTabProps {
  title: string;
  mode: DirectorMode;
  workflowId: DirectorWorkflowId;
  aspectRatio: string;
  segments: DirectorSegment[];
  baseMentions: MentionOption[];
  directorTasks?: TaskRecord[];
  initialCommonImages?: import('./types').UploadedMediaSlot[];
  initialCommonVideos?: import('./types').UploadedMediaSlot[];
  initialCommonAudios?: import('./types').UploadedMediaSlot[];
  initialCommonPrompt?: string;
  initialNegativePrompt?: string;
  initialCommonEnabled?: boolean;
  initialCommonSeq?: number;
  initialAdvanced?: Partial<DirectorAdvancedParams>;
  initialEnhancements?: Partial<DirectorEnhancements>;
  initialConfigSeq?: number;
  initialSoundMode?: DirectorAdvancedParams['soundMode'];
  initialSoundSeq?: number;
  onRefreshTasks?: () => void;
  onDeleteTask?: (task: TaskRecord) => Promise<void>;
  onTitleChange: (v: string) => void;
  onModeChange: (m: DirectorMode) => void;
  onWorkflowChange: (w: DirectorWorkflowId) => void;
  onAspectRatioChange: (r: string) => void;
  onSegmentsChange: React.Dispatch<React.SetStateAction<DirectorSegment[]>>;
  onSubmitted: (task: TaskRecord) => void;
}

function composeDirectorSegmentPrompt(seg: DirectorSegment): string {
  const raw = seg.prompt.trim();
  if (!raw) return '';
  if (/integrated_multimodal_description:|overall_soundscape:/i.test(raw)) return raw;
  const asciiLetters = (raw.match(/[A-Za-z]/g) ?? []).length;
  const cjkChars = (raw.match(/[\u4e00-\u9fff]/g) ?? []).length;
  if (asciiLetters >= 24 && asciiLetters > cjkChars * 2) return raw;
  return [seg.shotSize, seg.cameraMovement, raw].filter(Boolean).join('，');
}

/** 全功能导演台：9图/3视频/3音频公共区 + 局部重跑 + 节点参数/新版增强 + 分段即刻预览 */
export const DirectorConsoleTab: React.FC<DirectorConsoleTabProps> = ({
  title, mode, workflowId, aspectRatio, segments, baseMentions, directorTasks = [],
  initialCommonImages, initialCommonVideos, initialCommonAudios, initialCommonPrompt,
  initialNegativePrompt, initialCommonEnabled, initialCommonSeq,
  initialAdvanced, initialEnhancements, initialConfigSeq, initialSoundMode, initialSoundSeq,
  onRefreshTasks, onDeleteTask, onTitleChange, onModeChange, onWorkflowChange, onAspectRatioChange, onSegmentsChange, onSubmitted,
}) => {
  const [assets, setAssets] = useState<CommonAssetsState>({ enabled: mode === 'r2v', commonPrompt: '', negativePrompt: '', images: [], videos: [], audios: [] });

  // 同步外部导入的公共提示词、负向约束及公共多模态资产
  React.useEffect(() => {
    if (!initialCommonSeq) return;
    setAssets((prev) => ({
      enabled: initialCommonEnabled ?? true,
      commonPrompt: initialCommonPrompt !== undefined ? initialCommonPrompt : prev.commonPrompt,
      negativePrompt: initialNegativePrompt !== undefined ? initialNegativePrompt : prev.negativePrompt,
      images: initialCommonImages ? initialCommonImages.slice(0, 9) : prev.images,
      videos: initialCommonVideos ? initialCommonVideos.slice(0, 3) : prev.videos,
      audios: initialCommonAudios ? initialCommonAudios.slice(0, 3) : prev.audios,
    }));
  }, [initialCommonSeq, initialCommonEnabled, initialCommonPrompt, initialNegativePrompt, initialCommonImages, initialCommonVideos, initialCommonAudios]);
  const [enhancements, setEnhancements] = useState<DirectorEnhancements>(DEFAULT_DIRECTOR_ENHANCEMENTS);
  const [advanced, setAdvanced] = useState<DirectorAdvancedParams>(DEFAULT_DIRECTOR_ADVANCED);
  // 还原导演包内保存的高级与增强参数，不触发工作流默认预设覆盖
  React.useEffect(() => {
    if (!initialConfigSeq) return;
    if (initialEnhancements) {
      setEnhancements((prev) => ({ ...prev, ...initialEnhancements }));
    }
    if (initialAdvanced) {
      setAdvanced((prev) => ({ ...prev, ...initialAdvanced }));
    }
  }, [initialConfigSeq, initialEnhancements, initialAdvanced]);
  // 仅在用户主动切换工作流下拉框时联动同步推荐步数、采样器与防液化强度
  const handleWorkflowSelect = (nextWf: DirectorWorkflowId) => {
    onWorkflowChange(nextWf);
    setAdvanced((prev) => ({ ...prev, ...resolveWorkflowAdvancedPreset(nextWf) }));
  };
  React.useEffect(() => {
    if (!initialSoundSeq || !initialSoundMode) return;
    setAdvanced((prev) => ({ ...prev, soundMode: initialSoundMode }));
  }, [initialSoundSeq, initialSoundMode]);
  const [reuseTaskId, setReuseTaskId] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [packModalOpen, setPackModalOpen] = useState(false);
  const [notice, setNotice] = useState<{ kind: 'ok' | 'err'; text: string } | null>(null);

  const combinedMentions = useMemo<MentionOption[]>(() => [
    ...assets.images.map((a, i) => ({ id: a.assetId || a.id, type: 'asset' as const, label: `公共图${i + 1}·${a.name}`, subtitle: '导演台共享图', thumbnail_url: a.url })),
    ...assets.videos.map((a, i) => ({ id: a.assetId || a.id, type: 'motion' as const, label: `参考视频${i + 1}·${a.name}`, subtitle: '导演台共享视频' })),
    ...assets.audios.map((a, i) => ({ id: a.assetId || a.id, type: 'voice' as const, label: `参考音频${i + 1}·${a.name}`, subtitle: '导演台共享音频' })),
    ...baseMentions,
  ], [assets, baseMentions]);

  const commonUploadedMedia = useMemo<UploadedMediaSlotItem[]>(
    () => (assets.enabled ? toUploadedMediaItems([...assets.images, ...assets.videos, ...assets.audios], true) : []),
    [assets.enabled, assets.images, assets.videos, assets.audios],
  );

  const nonEmptySegments = useMemo(() => segments.filter((s) => s.prompt.trim().length > 0), [segments]);
  const effectiveSegments = useMemo(() => nonEmptySegments.filter((s) => s.enabled), [nonEmptySegments]);
  const isPartialReuse = enhancements.runSelectEnabled && Boolean(reuseTaskId) && effectiveSegments.length < nonEmptySegments.length;
  const selectedIndices = useMemo(() => nonEmptySegments.map((s, idx) => (s.enabled ? idx + 1 : -1)).filter((i) => i > 0), [nonEmptySegments]);
  const hasInvalidDuration = useMemo(() => effectiveSegments.some((s) => s.durationSec > 10 || s.durationSec < 1), [effectiveSegments]);
  const totalSec = useMemo(() => effectiveSegments.reduce((acc, s) => acc + Math.max(0, s.durationSec), 0), [effectiveSegments]);
  const totalFrames = Math.round(totalSec * advanced.fps);

  const handleModeChange = (nextMode: DirectorMode) => {
    onModeChange(nextMode);
    if (!SEMANTIC_BRIDGE_MODES.includes(nextMode) && enhancements.semanticBridge) {
      setEnhancements((p) => ({ ...p, semanticBridge: false }));
    }
    if (nextMode === 'r2v') setAssets((p) => ({ ...p, enabled: true }));
  };

  const handleSubmit = async () => {
    if (effectiveSegments.length === 0 || hasInvalidDuration) return;
    setSubmitting(true);
    setNotice(null);
    const seedNum = Number(advanced.seed);
    try {
      const targetList = isPartialReuse ? nonEmptySegments : effectiveSegments;
      const payload = {
        title: title.trim() || `导演台多段工程 (${effectiveSegments.length} 段)`,
        workflow_id: workflowId,
        selected_segment_indices: isPartialReuse ? selectedIndices : undefined,
        reuse_task_id: isPartialReuse ? reuseTaskId : undefined,
        common_params: {
          common_prompt: assets.enabled ? assets.commonPrompt.trim() : '',
          negative_prompt: assets.enabled ? assets.negativePrompt.trim() : '',
          image_asset_ids: assets.enabled ? assets.images.map((a) => a.assetId).filter(Boolean) : [],
          video_asset_ids: assets.enabled ? assets.videos.map((a) => a.assetId).filter(Boolean) : [],
          audio_asset_ids: assets.enabled ? assets.audios.map((a) => a.assetId).filter(Boolean) : [],
          aspect_ratio: aspectRatio,
          short_edge: advanced.shortEdge,
          fps: advanced.fps,
          cfg: advanced.cfg,
          num_inference_steps: advanced.steps,
          steps: advanced.steps,
          sampler_mode: advanced.samplerMode,
          scheduler: advanced.scheduler,
          flow_shift: advanced.flowShift,
          audio_flow_shift: advanced.audioFlowShift,
          context_frames: advanced.contextFrames,
          sound_mode: advanced.soundMode,
          anti_liquify: advanced.antiLiquify,
          reference_fit_mode: advanced.referenceFitMode,
          self_lift: enhancements.selfLift,
          semantic_bridge: enhancements.semanticBridge ? enhancements.semanticBridgeStrength : 0,
          semantic_bridge_strength: enhancements.semanticBridge ? enhancements.semanticBridgeStrength : 0,
          face_refine: enhancements.faceRefine,
          tail_clip_inertia: Boolean(enhancements.tailClipInertia),
          live_preview: enhancements.livePreview,
          anti_crop: enhancements.antiCrop,
          clean_vram: enhancements.cleanVram,
        },
        segments: targetList.map((s, idx) => ({
          index: idx + 1,
          enabled: true,
          run: s.enabled,
          selected: s.enabled,
          mode,
          duration_sec: s.durationSec,
          prompt: composeDirectorSegmentPrompt(s),
          reference_asset_ids: (s.referenceAssets ?? []).map((r) => r.assetId).filter(Boolean),
          chain_last_frame: typeof s.chainLastFrame === 'boolean' ? s.chainLastFrame : (s.referenceAssets?.length ?? 0) === 0 && idx > 0,
          seed: Number.isFinite(seedNum) && seedNum >= 0 ? seedNum : undefined,
        })),
      };
      const res = await api.post<{ task?: TaskRecord; task_id?: string }>('/api/v1/videos/director/submit', payload);
      onSubmitted(res.task ?? { id: res.task_id || `tsk_dir_${Date.now()}`, module: 'video', sub_mode: `director_${workflowId.toLowerCase()}`, title: payload.title, status: 'segmented', progress: 5, seg_idx: 1, seg_total: effectiveSegments.length, stage: `${workflowId} 多段导演流水线已提交`, params_snapshot: payload });
      [...assets.images, ...assets.videos, ...assets.audios].forEach((a) => revokeBlobUrl(a.url));
      segments.forEach((s) => (s.referenceAssets ?? []).forEach((r) => revokeBlobUrl(r.url)));
      setAssets({ enabled: false, commonPrompt: '', negativePrompt: '', images: [], videos: [], audios: [] });
      setEnhancements(DEFAULT_DIRECTOR_ENHANCEMENTS);
      setAdvanced(DEFAULT_DIRECTOR_ADVANCED);
      setReuseTaskId('');
      setNotice({ kind: 'ok', text: `已提交 ${effectiveSegments.length} 段 · ${totalSec} 秒导演台任务，参数已重置` });
    } catch (err) {
      setNotice({ kind: 'err', text: err instanceof Error ? err.message : '提交导演台任务失败' });
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <>
      <SplitScrollGrid breakpoint="xl" gap="6">
        <SplitScrollPane innerScroll className="flex flex-col xl:col-span-7">
          <div className="min-h-0 flex-1 space-y-4 xl:overflow-y-auto xl:overscroll-y-contain xl:pr-1.5 xl:pb-3">
            <DirectorToolbarCard title={title} mode={mode} workflowId={workflowId} aspectRatio={aspectRatio} enhancements={enhancements} advanced={advanced} onTitleChange={onTitleChange} onModeChange={handleModeChange} onWorkflowChange={handleWorkflowSelect} onAspectRatioChange={onAspectRatioChange} onEnhancementsChange={(patch) => setEnhancements((p) => ({ ...p, ...patch }))} onAdvancedChange={(patch) => setAdvanced((p) => ({ ...p, ...patch }))} />
            <CommonAssetsBar assets={assets} mentionOptions={combinedMentions} onChange={setAssets} />
            {reuseTaskId && (
              <div className="flex items-center justify-between rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3.5 py-2 text-xs text-[var(--text-primary)]">
                <span>局部重跑已锚定任务 <strong className="font-mono">{reuseTaskId}</strong>：未勾选段落将直接复用已完成段成片并重拼接。</span>
                <button type="button" onClick={() => setReuseTaskId('')} className="rounded p-1 hover:bg-[var(--bg-hover)]"><X className="h-3.5 w-3.5" /></button>
              </div>
            )}
            <div className="space-y-3">
              <div className="flex items-center justify-between">
                <h3 className="text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)]">分段分镜轨道（单段强制 ≤10s · {advanced.fps}fps · 空白提示词不计入提交）</h3>
                <button type="button" onClick={() => onSegmentsChange((prev) => [...prev, createDefaultSegment(prev.length + 1)])} className="inline-flex items-center gap-1 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-1 text-xs font-semibold text-[var(--accent)]"><Plus className="h-3.5 w-3.5" /><span>新增分段</span></button>
              </div>
              {segments.map((seg, idx) => (
                <DirectorSegmentCard
                  key={seg.id}
                  segment={seg}
                  index={idx}
                  total={segments.length}
                  fps={advanced.fps}
                  runSelectEnabled={enhancements.runSelectEnabled}
                  mentionOptions={combinedMentions}
                  commonUploadedMedia={commonUploadedMedia}
                  onChange={(patch) => onSegmentsChange((prev) => prev.map((s) => (s.id === seg.id ? { ...s, ...patch } : s)))}
                  onMove={(d) => onSegmentsChange((prev) => {
                    const curIdx = prev.findIndex((s) => s.id === seg.id);
                    const t = curIdx + d;
                    if (curIdx < 0 || t < 0 || t >= prev.length) return prev;
                    const n = [...prev];
                    [n[curIdx], n[t]] = [n[t], n[curIdx]];
                    return n;
                  })}
                  onDelete={() => onSegmentsChange((prev) => prev.filter((s) => s.id !== seg.id))}
                />
              ))}
            </div>
          </div>

          <div className="shrink-0 pt-2.5 max-xl:sticky max-xl:bottom-0 max-xl:z-20 max-xl:bg-[var(--bg-canvas)] max-xl:pb-2">
            <div className="studio-card flex flex-wrap items-center justify-between gap-3 rounded-2xl px-4 py-3 shadow-[var(--shadow-popover)]">
              <div className="flex flex-wrap items-center gap-3 text-xs">
                <span className="font-mono font-semibold text-[var(--text-primary)]">实际提交：{effectiveSegments.length} 段 · {totalSec} 秒 · {totalFrames} 帧</span>
                <span className="text-[11px] text-[var(--text-muted)]">({advanced.shortEdge}px · {advanced.steps} steps · {enhancements.cleanVram ? '段间清显存' : '保留显存'})</span>
                {hasInvalidDuration && <span className="font-medium text-[var(--status-err)]">存在超 10s 分段，请修正</span>}
                {notice && <span className={`inline-flex items-center gap-1 font-medium ${notice.kind === 'ok' ? 'text-[var(--status-ok)]' : 'text-[var(--status-err)]'}`}>{notice.kind === 'ok' && <CheckCircle2 className="h-3.5 w-3.5" />}<span>{notice.text}</span></span>}
              </div>
              <div className="flex items-center gap-2">
                <button type="button" onClick={() => setPackModalOpen(true)} className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-2 text-xs font-semibold text-[var(--text-primary)] hover:border-[var(--accent)]"><BookmarkPlus className="h-3.5 w-3.5 text-[var(--accent)]" /><span>保存为导演包</span></button>
                <button type="button" disabled={submitting || effectiveSegments.length === 0 || hasInvalidDuration} onClick={() => void handleSubmit()} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-45">{submitting ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Clapperboard className="h-3.5 w-3.5" />}<span>提交全功能导演台渲染</span><PointsCostBadge pricingKey="video_director" quantity={Math.max(1, effectiveSegments.length)} variant="on-accent" /></button>
              </div>
            </div>
          </div>
        </SplitScrollPane>

        <SplitScrollPane className="xl:col-span-5">
          <DirectorQueueSection tasks={directorTasks} activeReuseTaskId={reuseTaskId} onRefresh={onRefreshTasks} onDeleteTask={onDeleteTask} onSelectReuseTask={(task) => {
            setReuseTaskId(task.id || task.task_id || '');
            setEnhancements((p) => ({ ...p, runSelectEnabled: true }));
            const snap = task.params_snapshot as { segments?: IncomingSegmentLike[]; common_params?: Record<string, unknown> } | undefined;
            const cp = snap?.common_params;
            if (cp && typeof cp === 'object') {
              const imgIds = Array.isArray(cp.image_asset_ids)
                ? cp.image_asset_ids.map((x) => String(x ?? '').trim()).filter(Boolean)
                : [];
              const cpPrompt = typeof cp.common_prompt === 'string' ? cp.common_prompt : '';
              const cpNeg = typeof cp.negative_prompt === 'string' ? cp.negative_prompt : '';
              if (imgIds.length > 0 || cpPrompt || cpNeg) {
                setAssets((prev) => ({
                  ...prev,
                  enabled: true,
                  commonPrompt: cpPrompt || prev.commonPrompt,
                  negativePrompt: cpNeg || prev.negativePrompt,
                  images:
                    imgIds.length > 0
                      ? imgIds.slice(0, 9).map((aid, idx) => ({
                          id: `reuse_cm_${aid}_${idx}`,
                          assetId: aid,
                          name: `公共图${idx + 1}`,
                          url: appendAssetAuthToken(`/api/v1/assets/${encodeURIComponent(aid)}/download?inline=1&thumb=1`),
                          kind: 'image' as const,
                          uploading: false,
                        }))
                      : prev.images,
                }));
              }
            }
            const snapSegs = snap?.segments;
            if (segments.length === 1 && !segments[0].prompt.trim() && Array.isArray(snapSegs) && snapSegs.length > 0) {
              onSegmentsChange(normalizeImportedSegments({ segments: snapSegs }));
            }
          }} />
        </SplitScrollPane>
      </SplitScrollGrid>
      <SaveDirectorPackModal open={packModalOpen} defaultName={title || '未命名导演包'} mode={mode} workflowId={workflowId} aspectRatio={aspectRatio} enhancements={enhancements} advanced={advanced} assets={assets} segments={segments} onClose={() => setPackModalOpen(false)} onSaved={(name) => setNotice({ kind: 'ok', text: `导演包「${name}」已保存至提示词库` })} />
    </>
  );
};
