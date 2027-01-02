import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Loader2 } from 'lucide-react';
import { useNavigate } from 'react-router-dom';
import { SplitScrollGrid, SplitScrollPane } from '@/components/common/SplitScrollLayout';
import { extractPageTotal } from '@/components/common/assetPickerUtils';
import { TaskProgressCard } from '@/components/common/TaskProgressCard';
import { api } from '@/lib/api';
import { revokeBlobUrl } from '@/lib/mediaUrl';
import type { MentionOption, TaskRecord, TaskRetryMode } from '@/types/api';
import { GridStoryboardHistoryStrip } from './GridStoryboardHistoryStrip';
import { GridStoryboardLightboxModal } from './GridStoryboardLightboxModal';
import { GridStoryboardPlannerForm } from './GridStoryboardPlannerForm';
import { GridStoryboardResultCard } from './GridStoryboardResultCard';
import { GridStoryboardShotEditor } from './GridStoryboardShotEditor';
import type { GridRefSlot, GridStoryboardCount, GridStoryboardIncomingSeed, GridStoryboardSheetItem, GridStoryboardShot, GridVisualLock } from './gridStoryboardTypes';
import { appendAssetAuthToken, unwrapList } from './helpers';
import type { LoraItem } from './types';

function buildRestoredRefSlots(
  refIds: string[] | undefined,
  promptText: string | undefined,
  mentionOptions: MentionOption[],
): GridRefSlot[] {
  const orderedIds: string[] = [];
  const labelById = new Map<string, string>();
  const addId = (rawId: string, label?: string) => {
    const id = rawId.trim();
    if (!id) return;
    if (label && !labelById.has(id)) labelById.set(id, label.trim());
    if (!orderedIds.includes(id)) orderedIds.push(id);
  };
  (refIds || []).forEach((id) => addId(id));
  if (promptText) {
    const re = /@\[(?:image|character|asset|pose|clothing|depth|base_model):([^|\]]+)(?:\|([^\]]+))?\]/g;
    for (const m of promptText.matchAll(re)) {
      addId(m[1] || '', m[2]);
    }
  }
  return orderedIds.slice(0, 3).map((assetId) => {
    const matched = mentionOptions.find((o) => o.id === assetId);
    const rawUrl = matched?.thumbnail_url || `/api/v1/assets/${encodeURIComponent(assetId)}/download?inline=1`;
    return {
      id: `restored_${assetId}`,
      assetId,
      name: matched?.label || labelById.get(assetId) || assetId,
      previewUrl: appendAssetAuthToken(rawUrl),
    };
  });
}

interface GridStoryboardTabProps {
  loras: LoraItem[];
  mentionOptions: MentionOption[];
  tasks: TaskRecord[];
  incomingSeed?: GridStoryboardIncomingSeed | null;
  inModal?: boolean;
  onCloseModal?: () => void;
  onRefreshTasks: () => void;
  onTaskCreated: (task: TaskRecord) => void;
}

const GridWorkspaceLayout: React.FC<{ inModal?: boolean; children: React.ReactNode }> = ({ inModal, children }) =>
  inModal ? (
    <div className="grid h-full min-h-0 grid-cols-1 gap-5 max-xl:overflow-y-auto xl:grid-cols-12 xl:overflow-hidden">
      {children}
    </div>
  ) : (
    <SplitScrollGrid breakpoint="xl" gap="6">
      {children}
    </SplitScrollGrid>
  );

const GridWorkspacePane: React.FC<{ inModal?: boolean; colClass: string; children: React.ReactNode }> = ({ inModal, colClass, children }) =>
  inModal ? (
    <div className={`min-w-0 space-y-5 xl:h-full xl:min-h-0 xl:overflow-y-auto xl:overscroll-y-contain xl:pr-1.5 xl:pb-2 ${colClass}`}>
      {children}
    </div>
  ) : (
    <SplitScrollPane className={`space-y-5 ${colClass}`}>{children}</SplitScrollPane>
  );

/** 03-3 宫格分镜图主工作台：剧情拆镜 -> 逐格高清生成 -> 动作词保存 -> 3 路直通视频/首尾帧 */
export const GridStoryboardTab: React.FC<GridStoryboardTabProps> = ({ loras, mentionOptions, tasks, incomingSeed, inModal = false, onCloseModal, onRefreshTasks, onTaskCreated }) => {
  const navigate = useNavigate();
  const [title, setTitle] = useState('');
  const [storyPrompt, setStoryPrompt] = useState('');
  const [styleBible, setStyleBible] = useState('');
  const [gridCount, setGridCount] = useState<GridStoryboardCount>(9);
  const [aspectRatio, setAspectRatio] = useState('16:9');
  const [layoutMode, setLayoutMode] = useState<'seamless' | 'annotated'>('seamless');
  const [artStyle, setArtStyle] = useState('');
  const [visualLock, setVisualLock] = useState<GridVisualLock | null>(null);
  const [consistencyAnchor, setConsistencyAnchor] = useState(true);
  const [loraId, setLoraId] = useState('');
  const [refImages, setRefImages] = useState<GridRefSlot[]>([]);
  const [plannedRefIds, setPlannedRefIds] = useState<string[]>([]);
  const [hasPlanned, setHasPlanned] = useState(false);
  const [shots, setShots] = useState<GridStoryboardShot[]>([]);
  const [activeSheet, setActiveSheet] = useState<GridStoryboardSheetItem | null>(null);
  const [history, setHistory] = useState<GridStoryboardSheetItem[]>([]);
  const [historyPage, setHistoryPage] = useState(1);
  const [historyTotal, setHistoryTotal] = useState(0);
  const [loadingHist, setLoadingHist] = useState(false);
  const [loadingMoreHist, setLoadingMoreHist] = useState(false);
  const [planning, setPlanning] = useState(false);
  const [activeTaskId, setActiveTaskId] = useState('');
  const [regeneratingIdx, setRegeneratingIdx] = useState<number | null>(null);
  const [savingShots, setSavingShots] = useState(false);
  const [firstFrameIdx, setFirstFrameIdx] = useState<number | null>(1);
  const [lastFrameIdx, setLastFrameIdx] = useState<number | null>(null);
  const [statusMsg, setStatusMsg] = useState('');
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [cacheNonce, setCacheNonce] = useState(0);
  const [lightbox, setLightbox] = useState<{ open: boolean; mode: 'sheet' | 'cell'; shotIndex: number }>({ open: false, mode: 'sheet', shotIndex: 1 });
  const submittedMetaRef = useRef<{ gridCount: GridStoryboardCount; aspectRatio: string; title: string; storyPrompt: string; styleBible: string; artStyle: string; visualLock: GridVisualLock | null; refAssetIds: string[] }>({
    gridCount: 9,
    aspectRatio: '16:9',
    title: '',
    storyPrompt: '',
    styleBible: '',
    artStyle: '',
    visualLock: null,
    refAssetIds: [],
  });

  const loadHistory = useCallback(async (targetPage = 1, append = false) => {
    if (append) setLoadingMoreHist(true);
    else setLoadingHist(true);
    try {
      const res = await api.get<unknown>('/api/v1/images/grid-storyboard/library', { query: { page: targetPage, page_size: 24 } });
      const list = unwrapList<GridStoryboardSheetItem>(res);
      setHistoryTotal(extractPageTotal(res, list.length));
      setHistoryPage(targetPage);
      setHistory((prev) => {
        if (!append) return list;
        const seen = new Set(prev.map((x) => x.id));
        return [...prev, ...list.filter((x) => !seen.has(x.id))];
      });
    } catch { /* ignore */ } finally {
      setLoadingHist(false);
      setLoadingMoreHist(false);
    }
  }, []);

  useEffect(() => { void loadHistory(); }, [loadHistory]);

  useEffect(() => {
    if (!incomingSeed) return;
    if (incomingSeed.title) setTitle(incomingSeed.title);
    if (incomingSeed.storyPrompt) setStoryPrompt(incomingSeed.storyPrompt);
    if (incomingSeed.aspectRatio) setAspectRatio(incomingSeed.aspectRatio);
    if (incomingSeed.styleBible) setStyleBible(incomingSeed.styleBible);
    if (incomingSeed.shots?.length) {
      const len = incomingSeed.shots.length;
      const g: GridStoryboardCount = len <= 6 ? 6 : len <= 9 ? 9 : len <= 18 ? 18 : 25;
      setGridCount(g);
      setShots(incomingSeed.shots.map((s, i) => ({
        index: i + 1, title: s.title || `第 ${i + 1} 镜`, story_beat: s.story_beat || '', shot_size: s.shot_size || '中景',
        camera_movement: s.camera_movement || '推镜', duration_sec: Math.min(10, Math.max(1, Math.round(Number(s.duration_sec) || 4))),
        continuous_with_prev: i > 0 ? s.continuous_with_prev : false,
        visual_prompt: s.visual_prompt || '', motion_prompt: s.motion_prompt || '',
      })));
    }
  }, [incomingSeed]);

  const gridTasks = useMemo(
    () => tasks.filter((t) => t.module === 'image' && t.sub_mode === 'grid_storyboard' && t.status !== 'completed'),
    [tasks],
  );
  const activeTask = useMemo(() => tasks.find((t) => (t.id || t.task_id) === activeTaskId) ?? null, [tasks, activeTaskId]);
  useEffect(() => {
    if (!activeTask) return;
    const rp = (activeTask.result_payload || {}) as Record<string, unknown>;
    if (
      Array.isArray(rp.shots) &&
      rp.shots.length > 0 &&
      (activeTask.status === 'running' || activeTask.status === 'segmented')
    ) {
      const partial = rp.shots as GridStoryboardShot[];
      setShots((prev) =>
        prev.length > 0
          ? prev.map((s) => partial.find((p) => p.index === s.index) ?? s)
          : partial,
      );
    }
    if (activeTask.status === 'completed') {
      const sa = rp.sheet_asset as GridStoryboardSheetItem | undefined;
      const doneShots = Array.isArray(rp.shots) ? (rp.shots as GridStoryboardShot[]) : [];
      if (sa?.id) {
        const meta = submittedMetaRef.current;
        setActiveSheet({
          ...sa,
          grid_count: Number(rp.grid_count || meta.gridCount || gridCount),
          cols: Number(rp.cols || sa.cols || 0) || undefined,
          rows: Number(rp.rows || sa.rows || 0) || undefined,
          aspect_ratio: String(rp.aspect_ratio || meta.aspectRatio || aspectRatio),
          title: String(rp.title || meta.title || sa.filename),
          story_prompt: String(rp.story_prompt || meta.storyPrompt),
          style_bible: String(rp.style_bible || meta.styleBible || ''),
          art_style: String(rp.art_style || meta.artStyle || ''),
          visual_lock: (rp.visual_lock as GridVisualLock | undefined) || meta.visualLock || undefined,
          reference_asset_ids: Array.isArray(rp.reference_asset_ids) ? (rp.reference_asset_ids as string[]) : meta.refAssetIds,
          shots: doneShots,
        });
        if (doneShots.length > 0) setShots(doneShots);
        setCacheNonce(Number(sa.updated_at || Date.now()));
        setFirstFrameIdx(1);
        setLastFrameIdx(doneShots.length > 1 ? doneShots.length : null);
      }
      setActiveTaskId('');
      setStatusMsg('宫格分镜整图及全部分镜动作提示词已生成并保存！');
      void loadHistory();
    } else if (activeTask.status === 'failed') {
      if (Boolean(rp.auto_resume_pending)) {
        setErrorMsg(null);
        setStatusMsg('检测到服务更新恢复中，系统将自动从断点继续生成剩余分镜…');
      } else {
        setActiveTaskId('');
        setErrorMsg(activeTask.error_message || '宫格分镜整图生成失败');
      }
    } else if (activeTask.status === 'cancelled') {
      setActiveTaskId('');
      setErrorMsg(activeTask.error_message || '宫格分镜整图生成失败');
    }
  }, [activeTask, aspectRatio, gridCount, loadHistory, storyPrompt, title]);

  useEffect(() => {
    if (activeTaskId) return;
    const running = gridTasks.find((t) => t.status === 'running' || t.status === 'queued' || t.status === 'segmented');
    if (running) {
      const tid = running.id || running.task_id || '';
      if (tid) {
        setActiveTaskId(tid);
        setErrorMsg(null);
      }
    }
  }, [activeTaskId, gridTasks]);

  const currentRefIds = useMemo(() => refImages.map((r) => r.assetId).filter(Boolean), [refImages]);
  const refChangedSincePlan = useMemo(() => {
    if (!hasPlanned || shots.length === 0) return false;
    const a = [...currentRefIds].sort().join(',');
    const b = [...plannedRefIds].sort().join(',');
    return a !== b;
  }, [currentRefIds, hasPlanned, plannedRefIds, shots.length]);

  const handlePlan = async () => {
    setPlanning(true);
    setErrorMsg(null);
    setStatusMsg('正在按时间线剧情发展编排分镜节拍，并生成每镜画面词与首尾帧动作提示词...');
    const snapRefIds = refImages.map((r) => r.assetId).filter(Boolean);
    try {
      const res = await api.post<{ title?: string; style_bible?: string; visual_lock?: GridVisualLock; used_fallback?: boolean; repaired?: boolean; shots?: GridStoryboardShot[] }>('/api/v1/images/grid-storyboard/plan', {
        title: title.trim(),
        story_prompt: storyPrompt.trim(),
        grid_count: gridCount,
        aspect_ratio: aspectRatio,
        style_notes: styleBible.trim(),
        art_style: artStyle,
        reference_asset_ids: snapRefIds,
      });
      if (res.title && !title.trim()) setTitle(res.title);
      if (res.style_bible) setStyleBible(res.style_bible);
      if (res.visual_lock) setVisualLock(res.visual_lock);
      if (Array.isArray(res.shots)) setShots(res.shots);
      setPlannedRefIds(snapRefIds);
      setHasPlanned(true);
      setStatusMsg(
        res.used_fallback
          ? '已完成时间线规则拆镜，可点击上方②一键生图。'
          : res.repaired
            ? '已完成 AI 剧情时间线拆镜（起承转合）并通过防重复自修校验！'
            : '已完成 AI 剧情时间线拆镜（起承转合）与防重复校验，可微调后一键生图！',
      );
    } catch (e) { setErrorMsg(e instanceof Error ? e.message : '拆镜规划失败'); } finally { setPlanning(false); }
  };

  const handleGenerate = async () => {
    setErrorMsg(null);
    setStatusMsg('已提交宫格分镜整图任务，正在逐格高清出图与无缝拼接...');
    const submittingRefs = [...refImages];
    const submittingRefIds = submittingRefs.map((r) => r.assetId).filter(Boolean);
    const shouldReplanForRef = refChangedSincePlan && submittingRefIds.length > 0;
    const submittedTitle = title.trim();
    const submittedPrompt = storyPrompt.trim();
    const submittedBible = shouldReplanForRef ? '' : styleBible.trim();
    const submittedLock = shouldReplanForRef ? undefined : (visualLock ?? undefined);
    const submittedCount = gridCount;
    const submittedRatio = aspectRatio;
    try {
      const res = await api.post<{ task_id?: string; title?: string; visual_lock?: GridVisualLock; shots?: GridStoryboardShot[] }>('/api/v1/images/grid-storyboard/generate', {
        title: submittedTitle,
        story_prompt: submittedPrompt,
        style_bible: submittedBible,
        art_style: artStyle,
        visual_lock: submittedLock,
        grid_count: submittedCount,
        aspect_ratio: submittedRatio,
        layout_mode: layoutMode,
        consistency_anchor: submittingRefIds.length > 0 ? true : consistencyAnchor,
        reference_asset_ids: submittingRefIds,
        planned_ref_asset_ids: hasPlanned ? plannedRefIds : undefined,
        lora_id: loraId || undefined,
        shots: !shouldReplanForRef && shots.length === submittedCount ? shots : undefined,
      });
      submittedMetaRef.current = {
        gridCount: submittedCount,
        aspectRatio: submittedRatio,
        title: res.title || submittedTitle || `${submittedCount}宫格分镜`,
        storyPrompt: submittedPrompt,
        styleBible: submittedBible,
        artStyle,
        visualLock: res.visual_lock ?? submittedLock ?? null,
        refAssetIds: submittingRefIds,
      };
      submittingRefs.forEach((slot) => revokeBlobUrl(slot.previewUrl));
      setTitle('');
      setStoryPrompt('');
      setStyleBible('');
      setArtStyle('');
      setVisualLock(null);
      setPlannedRefIds([]);
      setHasPlanned(false);
      setGridCount(9);
      setAspectRatio('16:9');
      setLayoutMode('seamless');
      setConsistencyAnchor(true);
      setLoraId('');
      setRefImages([]);
      setShots([]);
      setFirstFrameIdx(1);
      setLastFrameIdx(null);
      if (res.task_id) {
        setActiveTaskId(res.task_id);
        onTaskCreated({ id: res.task_id, module: 'image', sub_mode: 'grid_storyboard', title: submittedMetaRef.current.title, status: 'queued', progress: 5, stage: '排队生成宫格分镜整图' });
        onRefreshTasks();
      }
    } catch (e) { setErrorMsg(e instanceof Error ? e.message : '提交宫格生成任务失败'); }
  };

  const handleRegenerateCell = async (shot: GridStoryboardShot) => {
    if (!activeSheet) return;
    setRegeneratingIdx(shot.index);
    setErrorMsg(null);
    try {
      const res = await api.post<{ shots?: GridStoryboardShot[]; width?: number; height?: number; updated_at?: number; url?: string; thumbnail_url?: string }>(`/api/v1/images/grid-storyboard/${encodeURIComponent(activeSheet.id)}/regenerate-cell`, {
        shot_index: shot.index, visual_prompt: shot.visual_prompt, motion_prompt: shot.motion_prompt, has_protagonist: shot.has_protagonist, use_anchor: consistencyAnchor, lora_id: loraId || undefined,
      });
      const nextVer = Number(res.updated_at || Date.now());
      const nextShots = Array.isArray(res.shots) ? res.shots : shots;
      if (Array.isArray(res.shots)) {
        setShots(res.shots);
      }
      setActiveSheet((p) => (p ? {
        ...p,
        shots: nextShots,
        width: res.width ?? p.width,
        height: res.height ?? p.height,
        updated_at: nextVer,
        url: res.url ?? p.url,
        thumbnail_url: res.thumbnail_url ?? p.thumbnail_url,
      } : p));
      setHistory((prev) => prev.map((it) => (it.id === activeSheet.id ? {
        ...it,
        shots: nextShots,
        shots_count: nextShots.length,
        width: res.width ?? it.width,
        height: res.height ?? it.height,
        updated_at: nextVer,
        url: res.url ?? it.url,
        thumbnail_url: res.thumbnail_url ?? it.thumbnail_url,
      } : it)));
      setCacheNonce(nextVer);
      setStatusMsg(`第 #${shot.index} 镜已重绘并更新整张拼图！`);
      void loadHistory();
    } catch (e) { setErrorMsg(e instanceof Error ? e.message : '单格重绘失败'); } finally { setRegeneratingIdx(null); }
  };

  const handleSaveShots = async () => {
    if (!activeSheet) return;
    setSavingShots(true);
    setErrorMsg(null);
    try {
      const res = await api.patch<{ shots?: GridStoryboardShot[] }>(`/api/v1/images/grid-storyboard/${encodeURIComponent(activeSheet.id)}/shots`, { title: title.trim(), story_prompt: storyPrompt.trim(), shots });
      if (Array.isArray(res.shots)) setShots(res.shots);
      setStatusMsg('已持久化保存全部单镜画面与动作提示词！');
      void loadHistory();
    } catch (e) { setErrorMsg(e instanceof Error ? e.message : '保存提示词失败'); } finally { setSavingShots(false); }
  };

  const busy = planning || Boolean(activeTaskId) || regeneratingIdx !== null;
  const firstShot = shots.find((s) => s.index === firstFrameIdx) ?? null;
  const lastShot = shots.find((s) => s.index === lastFrameIdx) ?? null;

  return (
    <>
      <GridWorkspaceLayout inModal={inModal}>
        <GridWorkspacePane inModal={inModal} colClass="xl:col-span-7">
          <GridStoryboardPlannerForm title={title} storyPrompt={storyPrompt} styleBible={styleBible} artStyle={artStyle} visualLock={visualLock} refChangedSincePlan={refChangedSincePlan} gridCount={gridCount} aspectRatio={aspectRatio} layoutMode={layoutMode} consistencyAnchor={consistencyAnchor} loraId={loraId} refImages={refImages} loras={loras} mentionOptions={mentionOptions} planning={planning} generating={Boolean(activeTaskId)} onTitleChange={setTitle} onStoryPromptChange={setStoryPrompt} onStyleBibleChange={setStyleBible} onArtStyleChange={setArtStyle} onGridCountChange={setGridCount} onAspectRatioChange={setAspectRatio} onLayoutModeChange={setLayoutMode} onConsistencyAnchorChange={setConsistencyAnchor} onLoraIdChange={setLoraId} onRefImagesChange={setRefImages} onPlan={() => void handlePlan()} onGenerate={() => void handleGenerate()} />

          {statusMsg && !errorMsg && (
            <div className="flex items-center gap-2 rounded-xl border border-[var(--status-ok)]/25 bg-[var(--status-ok)]/10 px-3.5 py-2.5 text-xs font-medium text-[var(--status-ok)]">
              {planning && <Loader2 className="h-3.5 w-3.5 shrink-0 animate-spin" />}
              <span>{statusMsg}</span>
            </div>
          )}
          {errorMsg && (
            <div className="rounded-xl border border-[var(--status-err)]/30 bg-[var(--status-err)]/10 px-3.5 py-2.5 text-xs font-medium text-[var(--status-err)]">
              {errorMsg}
            </div>
          )}

          <GridStoryboardShotEditor shots={shots} sheetAssetId={activeSheet?.id || ''} firstFrameIndex={firstFrameIdx} lastFrameIndex={lastFrameIdx} regeneratingIndex={regeneratingIdx} savingShots={savingShots} cacheNonce={cacheNonce} busy={busy} onPatchShot={(idx, patch) => setShots((p) => p.map((s) => (s.index === idx ? { ...s, ...patch } : s)))} onSetFirstFrame={(idx) => setFirstFrameIdx((p) => (p === idx ? null : idx))} onSetLastFrame={(idx) => setLastFrameIdx((p) => (p === idx ? null : idx))} onRegenerateCell={(s) => void handleRegenerateCell(s)} onSaveShots={() => void handleSaveShots()} onPreviewShot={(idx) => setLightbox({ open: true, mode: 'cell', shotIndex: shots[idx]?.index || idx + 1 })} />
        </GridWorkspacePane>

        <GridWorkspacePane inModal={inModal} colClass="xl:col-span-5">
          {gridTasks.length > 0 && (
            <div className="space-y-3">
              <div className="flex items-center justify-between">
                <h3 className="text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)]">
                  实时渲染队列 ({gridTasks.slice(0, 3).length})
                </h3>
              </div>
              {gridTasks.slice(0, 3).map((t) => {
            const tid = t.id || t.task_id || '';
            const taskRp = (t.result_payload || {}) as Record<string, unknown>;
            const liveShots = Array.isArray(taskRp.shots)
              ? (taskRp.shots as GridStoryboardShot[]).filter((s) => Boolean(s.asset_id || s.url))
              : [];
            const retryIdx = Number(taskRp.retrying_shot_index || 0);
            const totalCells = Number(taskRp.grid_count || t.seg_total || gridCount || 6);
            const liveMediaSlot =
              liveShots.length > 0 || retryIdx > 0 ? (
                <div className="space-y-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-2.5">
                  <div className="flex items-center justify-between text-[11px] text-[var(--text-secondary)]">
                    <span className="font-medium text-[var(--text-primary)]">
                      实时单格出图预览 · {liveShots.length} / {totalCells} 格
                    </span>
                    {retryIdx > 0 && (
                      <span className="text-[10px] font-medium text-[var(--accent)]">
                        第 {retryIdx} 格一致性精修重绘中…
                      </span>
                    )}
                  </div>
                  {liveShots.length > 0 ? (
                    <div className="grid grid-cols-3 gap-1.5">
                      {liveShots.map((s) => {
                        const cellUrl = appendAssetAuthToken(
                          s.url || `/api/v1/assets/${encodeURIComponent(s.asset_id || '')}/download?inline=1`,
                        );
                        return (
                          <button
                            key={s.index}
                            type="button"
                            onClick={() => {
                              setShots((prev) =>
                                prev.length > 0
                                  ? prev.map((x) => (x.index === s.index ? { ...x, ...s } : x))
                                  : liveShots,
                              );
                              setLightbox({ open: true, mode: 'cell', shotIndex: s.index });
                            }}
                            className="group relative overflow-hidden rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-left"
                            title={`查看第 ${s.index} 格高清图`}
                          >
                            <img
                              src={cellUrl}
                              alt={`第 ${s.index} 格成图`}
                              className="aspect-video w-full object-cover transition-transform group-hover:scale-105"
                            />
                            <span className="absolute left-1 top-1 rounded bg-black/70 px-1 py-0.5 font-mono text-[9px] text-white">
                              #{String(s.index).padStart(2, '0')}
                            </span>
                          </button>
                        );
                      })}
                    </div>
                  ) : (
                    <p className="text-[11px] text-[var(--text-muted)]">
                      第 {retryIdx} 格首绘已生成，AI 检测到人物或道具细节偏差，正在自动精修重绘（完成后即刻展示）。
                    </p>
                  )}
                </div>
              ) : undefined;
            return (
              <TaskProgressCard
                key={tid}
                task={t}
                mediaSlot={liveMediaSlot}
                onCancel={async () => {
                  try {
                    await api.post(`/api/v1/tasks/${encodeURIComponent(tid)}/cancel`);
                  } finally {
                    onRefreshTasks();
                  }
                }}
                onRetry={async (_task, mode: TaskRetryMode = 'resume') => {
                  setErrorMsg(null);
                  setActiveTaskId(tid);
                  try {
                    await api.post(`/api/v1/tasks/${encodeURIComponent(tid)}/retry`, { mode });
                  } finally {
                    onRefreshTasks();
                  }
                }}
                onDelete={async () => {
                  try {
                    await api.delete(`/api/v1/tasks/${encodeURIComponent(tid)}?delete_asset=1`);
                    if (activeTaskId === tid) setActiveTaskId('');
                    setStatusMsg('已删除该宫格任务记录');
                  } finally {
                    onRefreshTasks();
                  }
                }}
              />
            );
          })}
        </div>
      )}

      {activeSheet && (
        <GridStoryboardResultCard
          sheet={activeSheet}
          shots={shots}
          firstFrameShot={firstShot}
          lastFrameShot={lastShot}
          cacheNonce={cacheNonce}
          onZoomSheet={() => setLightbox({ open: true, mode: 'sheet', shotIndex: shots[0]?.index || 1 })}
          onReusePrompt={() => {
            if (activeSheet.title) setTitle(activeSheet.title);
            if (activeSheet.story_prompt) setStoryPrompt(activeSheet.story_prompt);
            if (activeSheet.style_bible) setStyleBible(activeSheet.style_bible);
            if (activeSheet.art_style || activeSheet.visual_lock?.art_style) setArtStyle(activeSheet.art_style || activeSheet.visual_lock?.art_style || '');
            if (activeSheet.visual_lock) setVisualLock(activeSheet.visual_lock);
            const restoredRefs = buildRestoredRefSlots(activeSheet.reference_asset_ids, activeSheet.story_prompt, mentionOptions);
            setRefImages(restoredRefs);
            setPlannedRefIds(restoredRefs.map((r) => r.assetId));
            setHasPlanned(Array.isArray(shots) && shots.length > 0);
            setStatusMsg('已将原始提示词、参考图与全片视觉锁回填到上方编辑表单！');
          }}
          onSendToGridDrawer={() => { onCloseModal?.(); navigate(`/video-gen?tab=smart-video&openGrid=${encodeURIComponent(activeSheet.id)}`, { state: { tab: 'smart-video', openGridAssetId: activeSheet.id } }); }}
          onSendFramesToVideo={() => { if (!firstShot?.asset_id) return; onCloseModal?.(); navigate('/video-gen?tab=smart-video', { state: { tab: 'smart-video', gridFrames: { firstFrame: { assetId: firstShot.asset_id, name: firstShot.title, url: firstShot.url || '' }, lastFrame: lastShot?.asset_id ? { assetId: lastShot.asset_id, name: lastShot.title, url: lastShot.url || '' } : undefined, prompt: [firstShot.motion_prompt, lastShot?.motion_prompt].filter(Boolean).join(' '), aspectRatio } } }); }}
          onSendToDirectorConsole={() => {
            onCloseModal?.();
            navigate('/video-gen?tab=director-console', {
              state: {
                tab: 'director-console',
                directorPayload: {
                  title: activeSheet.title,
                  aspectRatio: activeSheet.aspect_ratio || aspectRatio,
                  mode: 'fl2v',
                  workflowId: 'DIRECTOR_CINEMA_16',
                  soundMode: 'ambient',
                  segments: shots.map((s, idx) => {
                    const chainFromPrev = idx > 0 && s.continuous_with_prev !== false;
                    const nextShot = idx + 1 < shots.length ? shots[idx + 1] : null;
                    const chainToNext = Boolean(nextShot && nextShot.continuous_with_prev !== false && nextShot.asset_id);
                    const toSlot = (it: GridStoryboardShot, tag: string) =>
                      it.asset_id
                        ? { id: `dir_${tag}_${it.asset_id}_${idx}`, assetId: it.asset_id, name: it.title || `第${it.index}镜`, url: it.url || '', kind: 'image' as const }
                        : null;
                    const refs = [] as Array<{ id: string; assetId: string; name: string; url: string; kind: 'image' }>;
                    if (!chainFromPrev) {
                      const curSlot = toSlot(s, 'start');
                      if (curSlot) refs.push(curSlot);
                    }
                    if (chainToNext && nextShot) {
                      const nxtSlot = toSlot(nextShot, 'end');
                      if (nxtSlot) refs.push(nxtSlot);
                    }
                    const basePrompt = (s.motion_prompt || s.visual_prompt || '').replace(/camera\s+(remains|stays)\s+still\.?/gi, 'smooth continuous motion').trim();
                    return {
                      duration_sec: Math.min(10, Math.max(4, Math.round(Number(s.duration_sec) || 4))),
                      prompt: chainToNext ? `${basePrompt} (smoothly bridging into next frame)` : basePrompt,
                      shot_size: s.shot_size,
                      camera_movement: s.camera_movement,
                      referenceAssets: refs,
                      chain_last_frame: chainFromPrev,
                      enabled: true,
                    };
                  }),
                },
              },
            });
          }}
        />
      )}

      <GridStoryboardHistoryStrip items={history} total={historyTotal} loading={loadingHist} loadingMore={loadingMoreHist} activeId={activeSheet?.id || ''} activeCacheNonce={cacheNonce} onRefresh={() => void loadHistory(1, false)} onLoadMore={() => void loadHistory(historyPage + 1, true)} onSelect={(item) => { setActiveSheet(item); setCacheNonce(Number(item.updated_at || Date.now())); setTitle(item.title || ''); setStoryPrompt(item.story_prompt || ''); setStyleBible(item.style_bible || ''); setArtStyle(item.art_style || item.visual_lock?.art_style || ''); setVisualLock(item.visual_lock ?? null); setConsistencyAnchor(item.consistency_anchor ?? true); const restoredRefs = buildRestoredRefSlots(item.reference_asset_ids, item.story_prompt, mentionOptions); setRefImages(restoredRefs); setPlannedRefIds(restoredRefs.map((r) => r.assetId)); setHasPlanned(Array.isArray(item.shots) && item.shots.length > 0); if ([6, 9, 18, 25].includes(Number(item.grid_count))) setGridCount(Number(item.grid_count) as GridStoryboardCount); if (item.aspect_ratio) setAspectRatio(item.aspect_ratio); if (Array.isArray(item.shots)) { setShots(item.shots); setFirstFrameIdx(1); setLastFrameIdx(item.shots.length > 1 ? item.shots.length : null); } }} onSendToGridVideo={(item) => { onCloseModal?.(); navigate(`/video-gen?tab=smart-video&openGrid=${encodeURIComponent(item.id)}`, { state: { tab: 'smart-video', openGridAssetId: item.id } }); }} />
        </GridWorkspacePane>
      </GridWorkspaceLayout>

      <GridStoryboardLightboxModal
        open={lightbox.open}
        initialMode={lightbox.mode}
        initialShotIndex={lightbox.shotIndex}
        sheet={activeSheet}
        shots={shots}
        cacheNonce={cacheNonce}
        regeneratingIndex={regeneratingIdx}
        savingShots={savingShots}
        busy={busy}
        statusMsg={statusMsg}
        errorMsg={errorMsg}
        firstFrameIndex={firstFrameIdx}
        lastFrameIndex={lastFrameIdx}
        onClose={() => setLightbox((p) => ({ ...p, open: false }))}
        onPatchShot={(idx, patch) => setShots((p) => p.map((s) => (s.index === idx ? { ...s, ...patch } : s)))}
        onSaveShots={() => void handleSaveShots()}
        onRegenerateCell={(s) => void handleRegenerateCell(s)}
        onSetFirstFrame={(idx) => setFirstFrameIdx((p) => (p === idx ? null : idx))}
        onSetLastFrame={(idx) => setLastFrameIdx((p) => (p === idx ? null : idx))}
      />
    </>
  );
};
