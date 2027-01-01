import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { AlertTriangle, FolderOpen, Play, RotateCcw, ScanFace, Trash2, Upload } from 'lucide-react';
import { uploadFileChunked } from '@/lib/uploader';
import { AssetLibraryPicker } from '@/components/common/AssetLibraryPicker';
import { AtMentionComposer, type PickedLibraryAsset, type UploadedMediaSlotItem } from '@/components/common/AtMentionComposer';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { SplitScrollGrid, SplitScrollPane } from '@/components/common/SplitScrollLayout';
import { TaskProgressCard } from '@/components/common/TaskProgressCard';
import { useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import type { MentionOption, TaskRecord } from '@/types/api';
import { analyzeOriginalVideo, fetchReplicaResources, startOriginalReplica } from './api';
import { CutPointsReviewBar } from './CutPointsReviewBar';
import { MaskCanvasPlayer } from './MaskCanvasPlayer';
import { PortraitCropPreview } from './PortraitCropPreview';
import { RefMappingPreviewBar } from './RefMappingPreviewBar';
import { buildReplicaUploadedMedia, extractReplicaResumeInfo, mergeReplicaMentionOptions, normalizeReplicaPromptMapping, toPickedReplicaOption } from './refMappingUtils';
import {
  buildMentionOptions,
  type CharacterSummary,
  type CropRatio,
  type CutPointCandidate,
  type MotionSummary,
  type OriginalAnalyzeResult,
} from './types';

interface PersonReplaceTabProps {
  tasks: TaskRecord[];
  onTaskCreated: (task: TaskRecord) => void;
  onCancelTask: (task: TaskRecord) => void;
  onRetryTask: (task: TaskRecord, mode?: 'resume' | 'restart') => void;
  onDeleteTask: (task: TaskRecord) => Promise<void>;
}

export const PersonReplaceTab: React.FC<PersonReplaceTabProps> = ({
  tasks,
  onTaskCreated,
  onCancelTask,
  onRetryTask,
  onDeleteTask,
}) => {
  const [sourceMode, setSourceMode] = useState<'upload' | 'library'>('upload');
  const [sourceName, setSourceName] = useState('');
  const [sourceAssetId, setSourceAssetId] = useState<string | undefined>(undefined);
  const [videoUrl, setVideoUrl] = useState<string | undefined>(undefined);
  const [uploading, setUploading] = useState(false);

  const [cropRatio, setCropRatio] = useState<CropRatio>('3:4');
  const [portraitName, setPortraitName] = useState('');
  const [portraitAssetId, setPortraitAssetId] = useState<string | undefined>(undefined);
  const [portraitUrl, setPortraitUrl] = useState<string | undefined>(undefined);
  const [characters, setCharacters] = useState<CharacterSummary[]>([]);
  const [motions, setMotions] = useState<MotionSummary[]>([]);
  const [selectedCharId, setSelectedCharId] = useState('');
  const [selectedMotionId, setSelectedMotionId] = useState('');
  const [pickedOptions, setPickedOptions] = useState<MentionOption[]>([]);
  const [pickedMedia, setPickedMedia] = useState<UploadedMediaSlotItem[]>([]);
  const [prompt, setPrompt] = useState('');

  const loadResources = useCallback(() => {
    void fetchReplicaResources().then((res) => {
      setCharacters(res.characters);
      setMotions(res.motions);
    });
  }, []);

  useEffect(() => {
    loadResources();
  }, [loadResources]);

  useAuthRefresh(loadResources);

  const mentionOptions = useMemo(
    () => mergeReplicaMentionOptions(buildMentionOptions(characters, motions), pickedOptions),
    [characters, motions, pickedOptions],
  );
  const selectedCharacter = useMemo(
    () => characters.find((c) => c.id === selectedCharId) ?? null,
    [characters, selectedCharId],
  );
  const selectedMotion = useMemo(
    () => motions.find((m) => m.id === selectedMotionId) ?? null,
    [motions, selectedMotionId],
  );
  const uploadedMedia = useMemo(
    () =>
      buildReplicaUploadedMedia({
        character: selectedCharacter,
        portrait: portraitAssetId ? { id: portraitAssetId, name: portraitName || '人物肖像', url: portraitUrl } : null,
        motion: selectedMotion,
        sourceVideo: sourceAssetId ? { id: sourceAssetId, name: sourceName || '源视频', url: videoUrl } : null,
        extraPicked: pickedMedia,
      }),
    [selectedCharacter, portraitAssetId, portraitName, portraitUrl, selectedMotion, sourceAssetId, sourceName, videoUrl, pickedMedia],
  );
  const { promptNormalized, mappings } = useMemo(
    () => normalizeReplicaPromptMapping(prompt, uploadedMedia),
    [prompt, uploadedMedia],
  );

  const handleAttachLibraryAsset = (picked: PickedLibraryAsset): UploadedMediaSlotItem | void => {
    const refId = (picked.assetId || picked.id || '').trim();
    if (!refId || picked.kind === 'audio') return undefined;
    const opt = toPickedReplicaOption(picked);
    setPickedOptions((prev) => (prev.some((o) => o.id === opt.id) ? prev : [...prev, opt]));
    const slot: UploadedMediaSlotItem = {
      kind: picked.kind === 'video' ? 'video' : 'image',
      index: uploadedMedia.filter((m) => m.kind === (picked.kind === 'video' ? 'video' : 'image')).length,
      id: refId,
      assetId: refId,
      label: picked.label,
      thumbnailUrl: picked.thumbnailUrl || picked.url,
    };
    setPickedMedia((prev) => (prev.some((m) => m.assetId === refId || m.id === refId) ? prev : [...prev, slot]));
    if (picked.kind === 'video') {
      setSelectedMotionId(refId);
    } else {
      setSelectedCharId(refId);
      if (!portraitAssetId) {
        setPortraitAssetId(refId);
        setPortraitName(picked.label);
        setPortraitUrl(picked.thumbnailUrl || picked.url);
      }
    }
    return slot;
  };

  const [analysis, setAnalysis] = useState<OriginalAnalyzeResult | null>(null);
  const [cutPoints, setCutPoints] = useState<CutPointCandidate[]>([]);
  const [currentTime, setCurrentTime] = useState<number>(0);
  const [analyzing, setAnalyzing] = useState(false);
  const [starting, setStarting] = useState(false);
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);
  const [confirmDeleteId, setConfirmDeleteId] = useState<string | null>(null);
  const [deletingId, setDeletingId] = useState<string | null>(null);

  const resumableTasks = tasks.filter((t) => t.status === 'failed' || t.status === 'cancelled');

  const handleVideoUpload = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    setUploading(true);
    setNotice(null);
    try {
      const asset = await uploadFileChunked({ file, category: 'replica_source_video' });
      setSourceAssetId(asset.id);
      setSourceName(asset.filename || file.name);
      setVideoUrl(asset.url || `/api/v1/assets/${encodeURIComponent(asset.id)}/download?inline=1`);
      setAnalysis(null);
      setCutPoints([]);
      setNotice({ ok: true, text: `源视频「${file.name}」上传完成，请点击「1. 分析遮罩与切点」。` });
    } catch (err) {
      setNotice({ ok: false, text: err instanceof Error ? err.message : '源视频上传失败，请检查登录状态后重试' });
    } finally {
      setUploading(false);
    }
  };

  const handleAnalyze = async () => {
    if (!sourceAssetId) {
      setNotice({ ok: false, text: '请先上传待替换源视频，再执行人物分割与切点分析。' });
      return;
    }
    setAnalyzing(true);
    setNotice(null);
    try {
      const res = await analyzeOriginalVideo({
        source_asset_id: sourceAssetId,
        source_name: sourceName,
        portrait_asset_id: portraitAssetId,
        crop_ratio: cropRatio,
      });
      setAnalysis(res);
      setCutPoints(res.cut_points);
      if (res.cut_points[0]) setCurrentTime(res.cut_points[0].timestamp_sec);
      setNotice({
        ok: true,
        text: `分析完成：识别 ${res.subject_count} 位主体与 ${res.cut_points.length} 处候选切点${res.overlay_url ? '，已叠加真实 RMBG 人物遮罩' : ''}`,
      });
    } catch (err) {
      setAnalysis(null);
      setNotice({ ok: false, text: err instanceof Error ? err.message : '分析源视频遮罩与切点失败' });
    } finally {
      setAnalyzing(false);
    }
  };

  const handleStart = async (resumeTask?: TaskRecord) => {
    if (!resumeTask && !sourceAssetId) {
      setNotice({ ok: false, text: '请先上传源视频并完成分析。' });
      return;
    }
    if (!resumeTask && !analysis?.analysis_id) {
      setNotice({ ok: false, text: '请先点击「1. 分析遮罩与切点」生成真实分析任务与切点。' });
      return;
    }
    setStarting(true);
    setNotice(null);
    try {
      const resumeInfo = resumeTask ? extractReplicaResumeInfo(resumeTask) : null;
      const doneSegs = resumeInfo?.completedSegments.length ? resumeInfo.completedSegments : undefined;
      const task = await startOriginalReplica({
        analysis_id: analysis?.analysis_id || String(resumeTask?.params_snapshot?.analysis_id || resumeTask?.id || ''),
        source_asset_id: sourceAssetId,
        source_name: sourceName || resumeTask?.title || '原视频替换任务',
        portrait_asset_id: portraitAssetId || selectedCharId || undefined,
        character_id: selectedCharId || undefined,
        motion_template_id: selectedMotionId || undefined,
        prompt: prompt.trim() || undefined,
        prompt_normalized: promptNormalized || undefined,
        crop_ratio: cropRatio,
        cut_points: cutPoints,
        resume_from_task_id: resumeTask?.id,
        completed_segments: doneSegs,
      });
      onTaskCreated(task);
      if (!resumeTask) {
        setSourceAssetId(undefined);
        setSourceName('');
        setVideoUrl(undefined);
        setPortraitAssetId(undefined);
        setPortraitName('');
        setPortraitUrl(undefined);
        setSelectedCharId('');
        setSelectedMotionId('');
        setPickedOptions([]);
        setPickedMedia([]);
        setPrompt('');
        setCropRatio('3:4');
        setAnalysis(null);
        setCutPoints([]);
        setCurrentTime(0);
      }
      setNotice({
        ok: true,
        text: resumeTask
          ? `已从断点恢复任务 ${resumeTask.id}（跳过已完成分段）`
          : `分段替换任务 ${task.id} 已启动，输入已重置`,
      });
    } catch (err) {
      setNotice({ ok: false, text: err instanceof Error ? err.message : '启动分段替换失败' });
    } finally {
      setStarting(false);
    }
  };

  return (
    <div className="space-y-5">
      {/* 显著中断任务断点继续提示横幅 */}
      {resumableTasks.length > 0 && (
        <div className="studio-card flex flex-wrap items-center justify-between gap-3 rounded-2xl border-[var(--status-warn)] bg-[var(--status-warn-soft)] p-4">
          <div className="flex items-start gap-2.5">
            <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0 text-[var(--status-warn)]" />
            <div className="text-xs">
              <div className="font-semibold text-[var(--text-primary)]">
                检测到 {resumableTasks.length} 个中断/失败的分段替换任务可断点续跑
              </div>
              <div className="mt-0.5 text-[var(--text-secondary)]">
                {resumableTasks[0].title} · {resumableTasks[0].stage || '已完成前置分段已落盘'}
              </div>
            </div>
          </div>
          <div className="flex items-center gap-2">
            <button
              type="button"
              disabled={starting}
              onClick={() => handleStart(resumableTasks[0])}
              className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
            >
              <RotateCcw className="h-3.5 w-3.5" />
              <span>断点继续（保留已完成分段）</span>
            </button>
          </div>
        </div>
      )}

      {/* 上半区：左侧上传与裁切 + 右侧人物遮罩叠加播放器 */}
      <SplitScrollGrid mode="section" breakpoint="lg" gap="5">
        <SplitScrollPane as="section" className="space-y-4 lg:col-span-5">
          <div className="studio-card rounded-2xl p-4 space-y-3.5">
            <div className="flex items-center justify-between gap-2">
              <span className="text-xs font-semibold text-[var(--text-primary)]">待替换源视频</span>
              <div className="inline-flex rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-input)] p-0.5 text-[11px]">
                <button
                  type="button"
                  onClick={() => setSourceMode('upload')}
                  className={`rounded-md px-2 py-0.5 font-medium ${
                    sourceMode === 'upload' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'
                  }`}
                >
                  本地上传
                </button>
                <button
                  type="button"
                  onClick={() => setSourceMode('library')}
                  className={`inline-flex items-center gap-1 rounded-md px-2 py-0.5 font-medium ${
                    sourceMode === 'library' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'
                  }`}
                >
                  <FolderOpen className="h-3 w-3" />素材库选取
                </button>
              </div>
            </div>

            {sourceMode === 'upload' ? (
              <label className="flex cursor-pointer items-center gap-3 rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-input)] px-3.5 py-3 hover:border-[var(--accent)]">
                <Upload className="h-4 w-4 shrink-0 text-[var(--accent)]" />
                <div className="min-w-0 flex-1">
                  <div className="truncate text-xs font-semibold text-[var(--text-primary)]">
                    {sourceName || '请上传待替换源视频（MP4 / MOV）'}
                  </div>
                  <div className="text-[11px] text-[var(--text-muted)]">
                    {uploading ? '源视频分片上传中...' : sourceName ? '点击可替换为其他源视频' : '支持 10MB 分片断点上传'}
                  </div>
                </div>
                <input type="file" accept="video/*" onChange={handleVideoUpload} className="hidden" />
              </label>
            ) : (
              <AssetLibraryPicker
                category="video"
                selectedId={sourceAssetId ?? null}
                onSelect={(asset) => {
                  setSourceAssetId(asset.id);
                  setSourceName(asset.filename || asset.id);
                  setVideoUrl(asset.url || `/api/v1/assets/${encodeURIComponent(asset.id)}/download?inline=1`);
                  setAnalysis(null);
                  setCutPoints([]);
                  setNotice({ ok: true, text: `已从素材库选用源视频「${asset.filename || asset.id}」，请点击「1. 分析遮罩与切点」。` });
                }}
                gridClassName="grid-cols-2"
                maxHeightClass="max-h-56"
                emptyText="素材库暂无视频，请切回本地上传"
              />
            )}

            <PortraitCropPreview
              cropRatio={cropRatio}
              onCropRatioChange={setCropRatio}
              portraitName={portraitName || '请上传目标替换人物肖像（PNG / JPG）'}
              portraitUrl={portraitUrl}
              onPortraitUploaded={({ assetId, filename, previewUrl }) => {
                setPortraitAssetId(assetId);
                setPortraitName(filename);
                setPortraitUrl(previewUrl);
              }}
            />

            <div className="space-y-2">
              <label className="block text-xs font-medium text-[var(--text-secondary)]">
                @角色 + @白模 替换要求（自动规范化 &lt;Picture i&gt;&lt;Video 1&gt;）
              </label>
              <AtMentionComposer
                value={prompt}
                onChange={(next, refs) => {
                  setPrompt(next);
                  const charRef = refs?.find(
                    (r) => !r.missing && (r.type === 'character' || r.type === 'image' || (r.type === 'asset' && r.kind !== 'video')),
                  );
                  const motRef = refs?.find((r) => !r.missing && (r.type === 'motion' || r.type === 'video'));
                  if (charRef && charRef.id !== selectedCharId) setSelectedCharId(charRef.id);
                  if (motRef && motRef.id !== selectedMotionId) setSelectedMotionId(motRef.id);
                }}
                options={mentionOptions}
                uploadedMedia={uploadedMedia}
                onAttachMedia={handleAttachLibraryAsset}
                rows={2}
                placeholder="键入 @ 选用替换角色与参考白模/源视频，描述替换融合与服装光线要求..."
              />
              <RefMappingPreviewBar
                mappings={mappings}
                promptNormalized={promptNormalized}
                onInsertNormalizedPrefix={() => {
                  const prefix = mappings.map((m) => m.placeholder).join('');
                  if (prefix && !prompt.includes(prefix)) {
                    setPrompt((prev) => `${prefix} ${prev.trim()}`.trim());
                  }
                }}
              />
            </div>

            {notice && (
              <div
                className={`rounded-xl border px-3 py-2 text-xs ${
                  notice.ok
                    ? 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
                    : 'border-[var(--status-err)] bg-[var(--status-err-soft)] text-[var(--status-err)]'
                }`}
              >
                {notice.text}
              </div>
            )}

            <div className="flex gap-2">
              <button
                type="button"
                disabled={analyzing || uploading}
                onClick={handleAnalyze}
                className="inline-flex flex-1 items-center justify-center gap-1.5 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3.5 py-2 text-xs font-medium text-[var(--accent)] hover:opacity-90 disabled:opacity-50"
              >
                <ScanFace className="h-4 w-4" />
                <span>{analyzing ? '分割分析中...' : '1. 分析遮罩与切点'}</span>
                <PointsCostBadge pricingKey="replica_analyze" variant="pill" />
              </button>
              <button
                type="button"
                disabled={starting || uploading}
                onClick={() => handleStart()}
                className="inline-flex flex-1 items-center justify-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-2 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
              >
                <Play className="h-4 w-4" />
                <span>{starting ? '启动中...' : '2. 启动分段替换'}</span>
                <PointsCostBadge pricingKey="replica_replace" variant="on-accent" />
              </button>
            </div>
          </div>
        </SplitScrollPane>

        <SplitScrollPane as="section" className="lg:col-span-7">
          <MaskCanvasPlayer
            videoUrl={videoUrl}
            overlayUrl={analysis?.overlay_url}
            durationSec={analysis?.duration_sec ?? 15}
            currentTime={currentTime}
            maskConfidence={analysis?.mask_confidence ?? 0}
            onTimeChange={setCurrentTime}
          />
        </SplitScrollPane>
      </SplitScrollGrid>

      {/* 中间核心交互区：候选换镜切点复核勾选条 */}
      <CutPointsReviewBar
        durationSec={analysis?.duration_sec ?? 15}
        currentTime={currentTime}
        cutPoints={cutPoints}
        onChange={setCutPoints}
        onSeek={setCurrentTime}
      />

      {/* 下方分段替换任务队列 */}
      <section className="space-y-3">
        <div className="text-xs font-semibold text-[var(--text-primary)]">分段替换任务记录（{tasks.length}）</div>
        {tasks.length === 0 ? (
          <div className="studio-card rounded-2xl p-6 text-center text-xs text-[var(--text-muted)]">
            暂无分段替换任务，请上传源视频与目标人物肖像并点击「1. 分析遮罩与切点」。
          </div>
        ) : (
          <div className="grid grid-cols-1 gap-3 lg:grid-cols-2">
            {tasks.map((task) => {
              const tid = task.id || task.task_id || '';
              const resumeMeta = extractReplicaResumeInfo(task);
              const canResumeSeg = task.status === 'failed' || task.status === 'cancelled';
              return (
                <div key={tid} className="space-y-1.5">
                  <TaskProgressCard
                    task={task}
                    onCancel={onCancelTask}
                    onRetry={onRetryTask}
                  />
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex items-center gap-1.5 text-[10px] text-[var(--text-muted)]">
                      {resumeMeta.reusedCount > 0 && (
                        <span className="rounded bg-[var(--status-ok-soft)] px-1.5 py-0.5 font-mono text-[var(--status-ok)]">
                          已复用 {resumeMeta.reusedCount} 段
                        </span>
                      )}
                      {canResumeSeg && (
                        <button
                          type="button"
                          disabled={starting}
                          onClick={() => void handleStart(task)}
                          className="inline-flex items-center gap-1 rounded-md border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2 py-0.5 text-[11px] font-medium text-[var(--accent)] hover:opacity-90"
                        >
                          <RotateCcw className="h-3 w-3" />
                          <span>断点续跑重试</span>
                        </button>
                      )}
                    </div>
                    {confirmDeleteId === tid ? (
                      <>
                        <button
                          type="button"
                          disabled={deletingId === tid}
                          onClick={async () => {
                            setDeletingId(tid);
                            try {
                              await onDeleteTask(task);
                            } finally {
                              setDeletingId(null);
                              setConfirmDeleteId(null);
                            }
                          }}
                          className="rounded-md bg-[var(--status-err)] px-2 py-0.5 text-[11px] font-semibold text-[var(--accent-fg)] disabled:opacity-50"
                        >
                          {deletingId === tid ? '删除中...' : '确认删除'}
                        </button>
                        <button
                          type="button"
                          onClick={() => setConfirmDeleteId(null)}
                          className="rounded-md border border-[var(--border-subtle)] px-2 py-0.5 text-[11px] text-[var(--text-secondary)]"
                        >
                          取消
                        </button>
                      </>
                    ) : (
                      <button
                        type="button"
                        onClick={() => setConfirmDeleteId(tid)}
                        className="inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-[11px] text-[var(--text-muted)] hover:text-[var(--status-err)]"
                      >
                        <Trash2 className="h-3 w-3" />
                        <span>删除任务</span>
                      </button>
                    )}
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </section>
    </div>
  );
};
