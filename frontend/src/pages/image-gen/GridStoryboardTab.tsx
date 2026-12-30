import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { ImageCompareLightboxModal, type CompareLightboxItem } from '@/components/common/ImageCompareLightboxModal';
import { api } from '@/lib/api';
import type { MentionOption, TaskRecord } from '@/types/api';
import { GridStoryboardHistoryStrip } from './GridStoryboardHistoryStrip';
import { GridStoryboardPlannerForm } from './GridStoryboardPlannerForm';
import { GridStoryboardResultCard } from './GridStoryboardResultCard';
import { GridStoryboardShotEditor } from './GridStoryboardShotEditor';
import type { GridRefSlot, GridStoryboardCount, GridStoryboardIncomingSeed, GridStoryboardSheetItem, GridStoryboardShot } from './gridStoryboardTypes';
import { appendAssetAuthToken, unwrapList } from './helpers';
import type { LoraItem } from './types';

interface GridStoryboardTabProps {
  loras: LoraItem[];
  mentionOptions: MentionOption[];
  tasks: TaskRecord[];
  incomingSeed?: GridStoryboardIncomingSeed | null;
  onRefreshTasks: () => void;
  onTaskCreated: (task: TaskRecord) => void;
}

/** 03-3 宫格分镜图主工作台：剧情拆镜 -> 逐格高清生成 -> 动作词保存 -> 3 路直通视频/首尾帧 */
export const GridStoryboardTab: React.FC<GridStoryboardTabProps> = ({ loras, mentionOptions, tasks, incomingSeed, onRefreshTasks, onTaskCreated }) => {
  const navigate = useNavigate();
  const [title, setTitle] = useState('');
  const [storyPrompt, setStoryPrompt] = useState('');
  const [styleBible, setStyleBible] = useState('');
  const [gridCount, setGridCount] = useState<GridStoryboardCount>(9);
  const [aspectRatio, setAspectRatio] = useState('16:9');
  const [layoutMode, setLayoutMode] = useState<'seamless' | 'annotated'>('seamless');
  const [consistencyAnchor, setConsistencyAnchor] = useState(false);
  const [loraId, setLoraId] = useState('');
  const [refImages, setRefImages] = useState<GridRefSlot[]>([]);
  const [shots, setShots] = useState<GridStoryboardShot[]>([]);
  const [activeSheet, setActiveSheet] = useState<GridStoryboardSheetItem | null>(null);
  const [history, setHistory] = useState<GridStoryboardSheetItem[]>([]);
  const [loadingHist, setLoadingHist] = useState(false);
  const [planning, setPlanning] = useState(false);
  const [activeTaskId, setActiveTaskId] = useState('');
  const [regeneratingIdx, setRegeneratingIdx] = useState<number | null>(null);
  const [savingShots, setSavingShots] = useState(false);
  const [firstFrameIdx, setFirstFrameIdx] = useState<number | null>(1);
  const [lastFrameIdx, setLastFrameIdx] = useState<number | null>(null);
  const [statusMsg, setStatusMsg] = useState('');
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [cacheNonce, setCacheNonce] = useState(0);
  const [lightbox, setLightbox] = useState<{ open: boolean; items: CompareLightboxItem[]; index: number }>({ open: false, items: [], index: 0 });

  const loadHistory = useCallback(async () => {
    setLoadingHist(true);
    try {
      const res = await api.get<unknown>('/api/v1/images/grid-storyboard/library', { query: { page_size: 24 } });
      setHistory(unwrapList<GridStoryboardSheetItem>(res));
    } catch { /* ignore */ } finally {
      setLoadingHist(false);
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
        camera_movement: s.camera_movement || '推镜', duration_sec: s.duration_sec === 1 ? 1 : 2,
        visual_prompt: s.visual_prompt || '', motion_prompt: s.motion_prompt || '',
      })));
    }
  }, [incomingSeed]);

  const activeTask = useMemo(() => tasks.find((t) => (t.id || t.task_id) === activeTaskId) ?? null, [tasks, activeTaskId]);
  useEffect(() => {
    if (!activeTask) return;
    const rp = (activeTask.result_payload || {}) as Record<string, unknown>;
    if (Array.isArray(rp.shots) && rp.shots.length > 0 && activeTask.status === 'running') {
      const partial = rp.shots as GridStoryboardShot[];
      setShots((prev) => prev.map((s) => partial.find((p) => p.index === s.index) ?? s));
    }
    if (activeTask.status === 'completed') {
      const sa = rp.sheet_asset as GridStoryboardSheetItem | undefined;
      const doneShots = Array.isArray(rp.shots) ? (rp.shots as GridStoryboardShot[]) : [];
      if (sa?.id) {
        setActiveSheet({ ...sa, grid_count: Number(rp.grid_count || gridCount), aspect_ratio: String(rp.aspect_ratio || aspectRatio), title: String(rp.title || title || sa.filename), story_prompt: String(rp.story_prompt || storyPrompt), shots: doneShots });
        if (doneShots.length > 0) setShots(doneShots);
        setFirstFrameIdx(1);
        setLastFrameIdx(doneShots.length > 1 ? doneShots.length : null);
      }
      setActiveTaskId('');
      setStatusMsg('宫格分镜整图及全部分镜动作提示词已生成并保存！');
      void loadHistory();
    } else if (activeTask.status === 'failed' || activeTask.status === 'cancelled') {
      setActiveTaskId('');
      setErrorMsg(activeTask.error_message || '宫格分镜整图生成失败');
    }
  }, [activeTask, aspectRatio, gridCount, loadHistory, storyPrompt, title]);

  const handlePlan = async () => {
    setPlanning(true);
    setErrorMsg(null);
    setStatusMsg('正在按时间线剧情发展编排分镜节拍，并生成每镜画面词与首尾帧动作提示词...');
    try {
      const res = await api.post<{ title?: string; style_bible?: string; used_fallback?: boolean; repaired?: boolean; shots?: GridStoryboardShot[] }>('/api/v1/images/grid-storyboard/plan', {
        title: title.trim(), story_prompt: storyPrompt.trim(), grid_count: gridCount, aspect_ratio: aspectRatio, style_notes: styleBible.trim(),
      });
      if (res.title && !title.trim()) setTitle(res.title);
      if (res.style_bible) setStyleBible(res.style_bible);
      if (Array.isArray(res.shots)) setShots(res.shots);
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
    try {
      const res = await api.post<{ task_id?: string; title?: string; shots?: GridStoryboardShot[] }>('/api/v1/images/grid-storyboard/generate', {
        title: title.trim(), story_prompt: storyPrompt.trim(), style_bible: styleBible.trim(), grid_count: gridCount, aspect_ratio: aspectRatio, layout_mode: layoutMode, consistency_anchor: consistencyAnchor,
        reference_asset_ids: refImages.map((r) => r.assetId).filter(Boolean), lora_id: loraId || undefined, shots: shots.length === gridCount ? shots : undefined,
      });
      if (Array.isArray(res.shots)) setShots(res.shots);
      if (res.task_id) {
        setActiveTaskId(res.task_id);
        onTaskCreated({ id: res.task_id, module: 'image', sub_mode: 'grid_storyboard', title: res.title || `${gridCount}宫格分镜`, status: 'queued', progress: 5, stage: '排队生成宫格分镜整图' });
        onRefreshTasks();
      }
    } catch (e) { setErrorMsg(e instanceof Error ? e.message : '提交宫格生成任务失败'); }
  };

  const handleRegenerateCell = async (shot: GridStoryboardShot) => {
    if (!activeSheet) return;
    setRegeneratingIdx(shot.index);
    setErrorMsg(null);
    try {
      const res = await api.post<{ shots?: GridStoryboardShot[]; width?: number; height?: number; updated_at?: number }>(`/api/v1/images/grid-storyboard/${encodeURIComponent(activeSheet.id)}/regenerate-cell`, {
        shot_index: shot.index, visual_prompt: shot.visual_prompt, motion_prompt: shot.motion_prompt, use_anchor: consistencyAnchor, lora_id: loraId || undefined,
      });
      if (Array.isArray(res.shots)) {
        setShots(res.shots);
        setActiveSheet((p) => (p ? { ...p, shots: res.shots!, width: res.width ?? p.width, height: res.height ?? p.height, updated_at: res.updated_at } : p));
      }
      setCacheNonce(Date.now());
      setStatusMsg(`第 #${shot.index} 镜已重绘并更新整张拼图！`);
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
    <div className="space-y-5">
      <GridStoryboardPlannerForm title={title} storyPrompt={storyPrompt} styleBible={styleBible} gridCount={gridCount} aspectRatio={aspectRatio} layoutMode={layoutMode} consistencyAnchor={consistencyAnchor} loraId={loraId} refImages={refImages} loras={loras} mentionOptions={mentionOptions} planning={planning} generating={Boolean(activeTaskId)} onTitleChange={setTitle} onStoryPromptChange={setStoryPrompt} onStyleBibleChange={setStyleBible} onGridCountChange={setGridCount} onAspectRatioChange={setAspectRatio} onLayoutModeChange={setLayoutMode} onConsistencyAnchorChange={setConsistencyAnchor} onLoraIdChange={setLoraId} onRefImagesChange={setRefImages} onPlan={() => void handlePlan()} onGenerate={() => void handleGenerate()} />

      {activeTask && (
        <div className="studio-card space-y-2 rounded-2xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-4 py-3 text-xs">
          <div className="flex justify-between font-medium text-[var(--text-primary)]"><span>{activeTask.stage || '正在绘制宫格分镜...'}</span><span className="font-mono">{activeTask.progress ?? 0}%</span></div>
          <div className="h-1.5 w-full overflow-hidden rounded-full bg-[var(--bg-surface)]"><div className="h-full bg-[var(--accent)] transition-all" style={{ width: `${activeTask.progress ?? 10}%` }} /></div>
        </div>
      )}
      {statusMsg && !errorMsg && <p className="text-xs font-medium text-[var(--status-ok)]">{statusMsg}</p>}
      {errorMsg && <p className="text-xs text-[var(--status-err)]">{errorMsg}</p>}

      {activeSheet && (
        <GridStoryboardResultCard
          sheet={activeSheet}
          firstFrameShot={firstShot}
          lastFrameShot={lastShot}
          cacheNonce={cacheNonce}
          onZoomSheet={() => setLightbox({ open: true, items: [{ url: appendAssetAuthToken(activeSheet.url) + (cacheNonce ? `&v=${cacheNonce}` : ''), label: `${activeSheet.title} (${activeSheet.grid_count}宫格)` }], index: 0 })}
          onSendToGridDrawer={() => navigate(`/video-gen?tab=smart-video&openGrid=${encodeURIComponent(activeSheet.id)}`, { state: { tab: 'smart-video', openGridAssetId: activeSheet.id } })}
          onSendFramesToVideo={() => firstShot?.asset_id && navigate('/video-gen?tab=smart-video', { state: { tab: 'smart-video', gridFrames: { firstFrame: { assetId: firstShot.asset_id, name: firstShot.title, url: firstShot.url || '' }, lastFrame: lastShot?.asset_id ? { assetId: lastShot.asset_id, name: lastShot.title, url: lastShot.url || '' } : undefined, prompt: [firstShot.motion_prompt, lastShot?.motion_prompt].filter(Boolean).join(' '), aspectRatio } } })}
          onSendToDirectorConsole={() => navigate('/video-gen?tab=director-console', { state: { tab: 'director-console', directorPayload: { title: activeSheet.title, aspectRatio: activeSheet.aspect_ratio || aspectRatio, mode: 'i2v', segments: shots.map((s) => ({ duration_sec: Math.max(4, s.duration_sec * 2), prompt: s.motion_prompt || s.visual_prompt, shot_size: s.shot_size, camera_movement: s.camera_movement, first_frame_asset_id: s.asset_id, first_frame_url: s.url, enabled: true })) } } })}
        />
      )}

      <GridStoryboardShotEditor shots={shots} sheetAssetId={activeSheet?.id || ''} firstFrameIndex={firstFrameIdx} lastFrameIndex={lastFrameIdx} regeneratingIndex={regeneratingIdx} savingShots={savingShots} cacheNonce={cacheNonce} busy={busy} onPatchShot={(idx, patch) => setShots((p) => p.map((s) => (s.index === idx ? { ...s, ...patch } : s)))} onSetFirstFrame={(idx) => setFirstFrameIdx((p) => (p === idx ? null : idx))} onSetLastFrame={(idx) => setLastFrameIdx((p) => (p === idx ? null : idx))} onRegenerateCell={(s) => void handleRegenerateCell(s)} onSaveShots={() => void handleSaveShots()} onPreviewShot={(idx) => setLightbox({ open: true, index: idx, items: shots.filter((s) => s.url).map((s) => ({ url: appendAssetAuthToken(s.url!) + (cacheNonce ? `&v=${cacheNonce}` : ''), label: `第 #${s.index} 镜 · ${s.title}`, caption: s.motion_prompt })) })} />

      <GridStoryboardHistoryStrip items={history} loading={loadingHist} activeId={activeSheet?.id || ''} onRefresh={() => void loadHistory()} onSelect={(item) => { setActiveSheet(item); setTitle(item.title || ''); setStoryPrompt(item.story_prompt || ''); setStyleBible(item.style_bible || ''); if ([6, 9, 18, 25].includes(Number(item.grid_count))) setGridCount(Number(item.grid_count) as GridStoryboardCount); if (item.aspect_ratio) setAspectRatio(item.aspect_ratio); if (Array.isArray(item.shots)) { setShots(item.shots); setFirstFrameIdx(1); setLastFrameIdx(item.shots.length > 1 ? item.shots.length : null); } }} onSendToGridVideo={(item) => navigate(`/video-gen?tab=smart-video&openGrid=${encodeURIComponent(item.id)}`, { state: { tab: 'smart-video', openGridAssetId: item.id } })} />

      <ImageCompareLightboxModal open={lightbox.open} title="宫格分镜高清大图" items={lightbox.items} initialIndex={lightbox.index} onClose={() => setLightbox((p) => ({ ...p, open: false }))} />
    </div>
  );
};
