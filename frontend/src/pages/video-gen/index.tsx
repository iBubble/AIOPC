import React, { useCallback, useEffect, useState } from 'react';
import { Clapperboard, Video } from 'lucide-react';
import { useLocation, useSearchParams } from 'react-router-dom';
import { PageHeader } from '@/components/common/PageHeader';
import { useActiveTaskPolling, useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import { subscribeWorkspaceEvents } from '@/lib/sse';
import type { MentionOption, TaskProgressEvent, TaskRecord } from '@/types/api';
import { createDefaultSegment } from './constants';
import { DirectorConsoleTab } from './DirectorConsoleTab';
import { appendAssetAuthToken, normalizeImportedSegments, unwrapVideoList } from './helpers';
import { SmartVideoTab } from './SmartVideoTab';
import type {
  DirectorMode,
  DirectorSegment,
  DirectorWorkflowId,
  IncomingDirectorPayload,
  LongWriteSegment,
  UploadedMediaSlot,
  VideoGenTab,
} from './types';

/** 04 视频生成与全功能导演台独立入口 */
const VideoGenPage: React.FC = () => {
  const location = useLocation();
  const [searchParams, setSearchParams] = useSearchParams();
  const [activeTab, setActiveTab] = useState<VideoGenTab>(() =>
    searchParams.get('tab') === 'director-console' ? 'director-console' : 'smart-video',
  );
  const [tasks, setTasks] = useState<TaskRecord[]>([]);
  const [mentionOptions, setMentionOptions] = useState<MentionOption[]>([]);
  const [incomingPrompt, setIncomingPrompt] = useState<{
    prompt: string;
    modality?: string;
    loraId?: string;
    loraScale?: number;
    seq: number;
  } | null>(null);
  const [incomingGridAssetId, setIncomingGridAssetId] = useState('');
  const [incomingGridFrames, setIncomingGridFrames] = useState<{
    firstFrame: { assetId: string; name: string; url: string };
    lastFrame?: { assetId: string; name: string; url: string };
    prompt?: string;
    aspectRatio?: string;
    seq: number;
  } | null>(null);

  const [directorTitle, setDirectorTitle] = useState('');
  const [directorMode, setDirectorMode] = useState<DirectorMode>('t2v');
  const [directorWorkflow, setDirectorWorkflow] = useState<DirectorWorkflowId>('DIRECTOR_TESTED8');
  const [directorRatio, setDirectorRatio] = useState('16:9');
  const [directorSegments, setDirectorSegments] = useState<DirectorSegment[]>([createDefaultSegment(1)]);
  const [incomingCommonImages, setIncomingCommonImages] = useState<UploadedMediaSlot[]>([]);
  const [incomingCommonSeq, setIncomingCommonSeq] = useState(0);

  const switchTab = (tab: VideoGenTab) => {
    setActiveTab(tab);
    const next = new URLSearchParams(searchParams);
    next.set('tab', tab);
    setSearchParams(next, { replace: true });
  };

  const applyDirectorPack = useCallback((pack: NonNullable<IncomingDirectorPayload['directorPack']>) => {
    setActiveTab('director-console');
    if (pack.name) setDirectorTitle(pack.name);
    if (pack.common_params?.mode) setDirectorMode(pack.common_params.mode);
    if (pack.workflow_id) setDirectorWorkflow(pack.workflow_id);
    if (pack.common_params?.aspect_ratio) setDirectorRatio(pack.common_params.aspect_ratio);
    const commonIds = Array.isArray((pack.common_params as Record<string, unknown> | undefined)?.image_asset_ids)
      ? ((pack.common_params as Record<string, unknown>).image_asset_ids as unknown[])
          .map((x) => String(x ?? '').trim())
          .filter(Boolean)
      : [];
    if (commonIds.length > 0) {
      setIncomingCommonImages(
        commonIds.slice(0, 9).map((aid, idx) => ({
          id: `pack_img_${aid}_${idx}`,
          assetId: aid,
          name: `公共图${idx + 1}`,
          url: appendAssetAuthToken(`/api/v1/assets/${encodeURIComponent(aid)}/download?inline=1&thumb=1`),
          kind: 'image',
          uploading: false,
        })),
      );
      setIncomingCommonSeq(Date.now());
    }
    if (Array.isArray(pack.segments) && pack.segments.length > 0) {
      setDirectorSegments(normalizeImportedSegments({ segments: pack.segments }));
    }
  }, []);

  // 统一接收 4 条跨页链路：07 导演分镜、18 提示词库(大师词/导演包/?pack=)、19 短剧工坊，以及 ?tab= 双向同步
  useEffect(() => {
    const queryTab = searchParams.get('tab');
    const packIdFromQuery = searchParams.get('pack');
    const openGridQuery = searchParams.get('openGrid');
    if (queryTab === 'director-console' || queryTab === 'smart-video') setActiveTab(queryTab);

    const state = location.state as IncomingDirectorPayload | null;
    const gridTargetId = (openGridQuery || state?.openGridAssetId || '').trim();
    if (gridTargetId) {
      setActiveTab('smart-video');
      setIncomingGridAssetId(gridTargetId);
      if (openGridQuery) {
        const next = new URLSearchParams(searchParams);
        next.delete('openGrid');
        setSearchParams(next, { replace: true });
      }
    }
    if (state?.gridFrames?.firstFrame?.assetId) {
      setActiveTab('smart-video');
      setIncomingGridFrames({ ...state.gridFrames, seq: Date.now() });
    }

    // 1. 18 提示词库大师提示词 -> 智能视频生成
    let mp = state?.masterPrompt;
    if (!mp) {
      try {
        const raw = window.sessionStorage.getItem('opc-selected-prompt');
        if (raw) {
          const parsed = JSON.parse(raw) as IncomingDirectorPayload['masterPrompt'];
          if (parsed && (!parsed.modality || parsed.modality === 't2v' || parsed.modality === 'i2v' || parsed.modality === 'video')) {
            mp = parsed;
            window.sessionStorage.removeItem('opc-selected-prompt');
          }
        }
      } catch {
        // 忽略存储异常
      }
    } else {
      try { window.sessionStorage.removeItem('opc-selected-prompt'); } catch { /* ignore */ }
    }
    if (mp && (mp.prompt_zh || mp.prompt_en)) {
      const loraObj = typeof mp.recommended_lora === 'object' && mp.recommended_lora ? mp.recommended_lora : null;
      const loraId = typeof mp.recommended_lora === 'string' ? mp.recommended_lora : loraObj?.name;
      setActiveTab('smart-video');
      setIncomingPrompt({
        prompt: mp.prompt_zh || mp.prompt_en || '',
        modality: mp.modality,
        loraId,
        loraScale: typeof loraObj?.scale === 'number' ? loraObj.scale : undefined,
        seq: Date.now(),
      });
    }

    // 2. 19 短剧复刻工坊 -> 全功能导演台
    if (state?.fromDramaProject) {
      const drama = state.fromDramaProject;
      setActiveTab('director-console');
      if (drama.title) setDirectorTitle(drama.title);
      if (Array.isArray(drama.storyboard) && drama.storyboard.length > 0) {
        const mapped = drama.storyboard.map((s) => {
          const diff =
            typeof s.end_sec === 'number' && typeof s.start_sec === 'number' && s.end_sec > s.start_sec
              ? Math.round(s.end_sec - s.start_sec)
              : drama.target_segment_sec || 8;
          return {
            duration_sec: Math.min(10, Math.max(3, diff)),
            prompt: s.h3_prompt || s.visual_desc || '',
            shot_size: s.shot_size || '中景',
            camera_movement: s.camera_movement || '平稳推进',
            enabled: true,
          };
        });
        setDirectorSegments(normalizeImportedSegments({ segments: mapped }));
      }
      return;
    }

    // 3. 07 导演分镜 / 18 导演包 state 传入
    const pack = state?.directorPack;
    const inner = state?.directorPayload;
    const segs = inner?.segments ?? pack?.segments ?? state?.segments;
    if (state?.tab === 'director-console' || pack || (segs && segs.length > 0)) {
      setActiveTab('director-console');
    }
    const nextTitle = inner?.title ?? pack?.name ?? state?.title;
    if (nextTitle) setDirectorTitle(nextTitle);
    const nextMode = inner?.mode ?? pack?.common_params?.mode ?? state?.mode;
    const h3Mode = inner?.h3Mode ?? state?.h3Mode;
    let resolvedMode: DirectorMode | undefined = nextMode;
    if (!resolvedMode) {
      if (h3Mode === 't2va') resolvedMode = 't2v';
      else if (h3Mode === 'i2va') resolvedMode = 'i2v';
      else if (h3Mode === 'fl2va' || h3Mode === 'l2va') resolvedMode = 'fl2v';
      else if (h3Mode === 'ref2va') resolvedMode = 'r2v';
    }
    const nextWf = inner?.workflowId ?? pack?.workflow_id ?? state?.workflowId;
    if (nextWf) setDirectorWorkflow(nextWf);
    const nextRatio = inner?.aspectRatio ?? pack?.common_params?.aspect_ratio ?? state?.aspectRatio ?? state?.aspect_ratio;
    if (nextRatio) setDirectorRatio(nextRatio);
    if (segs && segs.length > 0) {
      const biblePrefix =
        Array.isArray(inner?.assetBible) && inner.assetBible.length > 0
          ? `[资产圣经: ${inner.assetBible.slice(0, 4).join('；')}] `
          : '';
      const enriched = biblePrefix
        ? segs.map((s, i) => (i === 0 ? { ...s, prompt: `${biblePrefix}${s.prompt || s.prompt_zh || s.prompt_en || ''}` } : s))
        : segs;
      const imported = normalizeImportedSegments({ segments: enriched });
      const hasSegmentKeyframes = imported.some((s) => (s.referenceAssets?.length ?? 0) > 0);
      if (hasSegmentKeyframes && (!resolvedMode || resolvedMode === 't2v')) {
        resolvedMode = 'i2v';
      }
      if (resolvedMode) setDirectorMode(resolvedMode);
      setDirectorSegments(imported);
      return;
    }
    if (resolvedMode) setDirectorMode(resolvedMode);

    // 4. URL ?pack=<id> 直链/刷新恢复导演包
    if (packIdFromQuery && !pack) {
      setActiveTab('director-console');
      try {
        const cached = window.sessionStorage.getItem('opc-director-pack-payload');
        if (cached) {
          const parsed = JSON.parse(cached) as NonNullable<IncomingDirectorPayload['directorPack']>;
          if (parsed && parsed.id === packIdFromQuery) {
            applyDirectorPack(parsed);
            return;
          }
        }
      } catch {
        // 忽略存储异常
      }
      api
        .get<unknown>('/api/v1/prompt-library/packs')
        .then((res) => {
          const list = unwrapVideoList<NonNullable<IncomingDirectorPayload['directorPack']>>(res);
          const found = list.find((p) => p.id === packIdFromQuery);
          if (found) applyDirectorPack(found);
        })
        .catch(() => undefined);
    }
  }, [searchParams, location.state, applyDirectorPack]);

  const fetchTasks = useCallback(async () => {
    try {
      const [vRes, dRes] = await Promise.all([
        api.get<unknown>('/api/v1/tasks', { query: { module: 'video', page_size: 50 } }).catch(() => []),
        api.get<unknown>('/api/v1/tasks', { query: { module: 'director', page_size: 30 } }).catch(() => []),
      ]);
      const rawMerged = [...unwrapVideoList<TaskRecord>(vRes), ...unwrapVideoList<TaskRecord>(dRes)];
      const seen = new Set<string>();
      const merged = rawMerged.filter((item) => {
        const key = item.id || item.task_id;
        if (!key || seen.has(key)) return false;
        seen.add(key);
        return true;
      });
      merged.sort((a, b) => String(b.created_at ?? '').localeCompare(String(a.created_at ?? '')));
      setTasks(merged);
    } catch {
      // 保留本地乐观列表
    }
  }, []);

  const loadInitialData = useCallback(() => {
    void fetchTasks();
    api
      .get<unknown>('/api/v1/characters', { query: { page_size: 40 } })
      .then((res) => {
        const list = unwrapVideoList<{ id: string; name: string; kind?: string; category?: string }>(res);
        if (list.length > 0) {
          setMentionOptions(
            list.map((c) => ({
              id: c.id,
              type: 'character',
              label: c.name,
              subtitle: [c.kind, c.category].filter(Boolean).join(' · '),
            })),
          );
        }
      })
      .catch(() => undefined);
  }, [fetchTasks]);

  useEffect(() => {
    loadInitialData();
  }, [loadInitialData]);

  useAuthRefresh(loadInitialData);
  useActiveTaskPolling(tasks, fetchTasks, { intervalMs: 2000 });

  useEffect(() => {
    const client = subscribeWorkspaceEvents(
      (eventName, raw) => {
        if (!eventName.startsWith('task.') || !raw || typeof raw !== 'object') return;
        const ev = raw as TaskProgressEvent;
        if (ev.module && ev.module !== 'video' && ev.module !== 'director') return;
        let matched = false;
        setTasks((prev) => {
          const exists = prev.some((t) => t.id === ev.task_id || t.task_id === ev.task_id);
          matched = exists;
          if (!exists) return prev;
          return prev.map((t) =>
            t.id === ev.task_id || t.task_id === ev.task_id
              ? {
                  ...t,
                  status: ev.status,
                  progress: ev.progress,
                  seg_idx: ev.seg_idx,
                  seg_total: ev.seg_total,
                  stage: ev.stage,
                  message: ev.message,
                  error_message: ev.error_message ?? t.error_message,
                  output_asset_id: ev.output_asset_id || t.output_asset_id,
                  output_url: ev.output_url || t.output_url,
                  result_payload: ev.result_payload || t.result_payload,
                }
              : t,
          );
        });
        if (!matched || eventName === 'task.completed' || eventName === 'task.failed' || eventName === 'task.cancelled') {
          void fetchTasks();
        }
      },
      { onOpen: () => void fetchTasks() },
    );
    return () => client.close();
  }, [fetchTasks]);

  const handleSendLongToDirector = (
    segs: LongWriteSegment[],
    title: string,
    extra?: { aspectRatio?: string; h3Mode?: string; refs?: UploadedMediaSlot[] },
  ) => {
    setDirectorTitle(title || '长视频 AI 拆段工程');
    if (extra?.aspectRatio) setDirectorRatio(extra.aspectRatio);
    if (extra?.h3Mode === 'i2va') setDirectorMode('i2v');
    else if (extra?.h3Mode === 'fl2va' || extra?.h3Mode === 'l2va') setDirectorMode('fl2v');
    else if (extra?.h3Mode === 'ref2va') setDirectorMode('r2v');
    else if (extra?.h3Mode === 't2va') setDirectorMode('t2v');
    if (extra?.refs && extra.refs.length > 0) {
      setIncomingCommonImages(extra.refs.slice(0, 9));
      setIncomingCommonSeq(Date.now());
    }
    setDirectorSegments(normalizeImportedSegments({ segments: segs }));
    switchTab('director-console');
  };

  const handleDeleteTask = async (task: TaskRecord) => {
    const id = task.id || task.task_id;
    if (!id) return;
    await api.delete(`/api/v1/tasks/${encodeURIComponent(id)}?delete_asset=1`);
    setTasks((prev) => prev.filter((x) => (x.id || x.task_id) !== id));
  };

  const isDirectorTask = (t: TaskRecord): boolean =>
    t.module === 'director' ||
    String(t.sub_mode || '').toLowerCase().startsWith('director_') ||
    String(t.title || '').includes('导演台');
  const directorTasks = tasks.filter(isDirectorTask);
  const smartVideoTasks = tasks.filter((t) => !isDirectorTask(t));

  return (
    <div className="mx-auto max-w-[1440px] pb-10">
      <PageHeader
        eyebrow="04 · VIDEO & DIRECTOR CONSOLE"
        title="视频生成与全功能导演台"
        subtitle="MiniMax-H3 本地 Turbo 4/8/28 步视频采样、4 款运镜 LoRA、宫格分镜静音硬切，以及 6 模式多段导演控制台。"
        actions={
          <div className="inline-flex rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-1 shadow-[var(--shadow-card)]">
            <button
              type="button"
              onClick={() => switchTab('smart-video')}
              className={`inline-flex items-center gap-1.5 rounded-lg px-3.5 py-1.5 text-xs font-semibold transition-colors ${
                activeTab === 'smart-video' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
              }`}
            >
              <Video className="h-3.5 w-3.5" />
              <span>智能生成</span>
            </button>
            <button
              type="button"
              onClick={() => switchTab('director-console')}
              className={`inline-flex items-center gap-1.5 rounded-lg px-3.5 py-1.5 text-xs font-semibold transition-colors ${
                activeTab === 'director-console' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
              }`}
            >
              <Clapperboard className="h-3.5 w-3.5" />
              <span>全功能导演台</span>
              {directorTasks.length > 0 && (
                <span className="rounded-full bg-[var(--bg-elevated)] px-1.5 py-0.5 font-mono text-[10px] text-[var(--text-primary)]">
                  {directorTasks.length}
                </span>
              )}
            </button>
          </div>
        }
      />

      {activeTab === 'smart-video' ? (
        <SmartVideoTab
          tasks={smartVideoTasks}
          mentionOptions={mentionOptions}
          incomingPrompt={incomingPrompt}
          incomingGridAssetId={incomingGridAssetId}
          onConsumedGridAsset={() => setIncomingGridAssetId('')}
          incomingGridFrames={incomingGridFrames}
          onRefreshTasks={() => void fetchTasks()}
          onTaskCreated={(t) => setTasks((prev) => [t, ...prev.filter((x) => x.id !== t.id)])}
          onDeleteTask={handleDeleteTask}
          onSendLongToDirector={handleSendLongToDirector}
        />
      ) : (
        <DirectorConsoleTab
          title={directorTitle}
          mode={directorMode}
          workflowId={directorWorkflow}
          aspectRatio={directorRatio}
          segments={directorSegments}
          baseMentions={mentionOptions}
          directorTasks={directorTasks}
          initialCommonImages={incomingCommonImages}
          initialCommonSeq={incomingCommonSeq}
          onRefreshTasks={() => void fetchTasks()}
          onDeleteTask={handleDeleteTask}
          onTitleChange={setDirectorTitle}
          onModeChange={setDirectorMode}
          onWorkflowChange={setDirectorWorkflow}
          onAspectRatioChange={setDirectorRatio}
          onSegmentsChange={setDirectorSegments}
          onSubmitted={(t) => {
            setTasks((prev) => [t, ...prev.filter((x) => x.id !== t.id)]);
            void fetchTasks();
          }}
        />
      )}
    </div>
  );
};

export default VideoGenPage;
