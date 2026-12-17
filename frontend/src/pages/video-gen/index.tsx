import React, { useCallback, useEffect, useState } from 'react';
import { Clapperboard, Video } from 'lucide-react';
import { useLocation } from 'react-router-dom';
import { PageHeader } from '@/components/common/PageHeader';
import { useActiveTaskPolling, useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import { subscribeWorkspaceEvents } from '@/lib/sse';
import type { MentionOption, TaskProgressEvent, TaskRecord } from '@/types/api';
import { createDefaultSegment } from './constants';
import { DirectorConsoleTab } from './DirectorConsoleTab';
import { normalizeImportedSegments, unwrapVideoList } from './helpers';
import { SmartVideoTab } from './SmartVideoTab';
import type {
  DirectorMode,
  DirectorSegment,
  DirectorWorkflowId,
  IncomingDirectorPayload,
  LongWriteSegment,
  VideoGenTab,
} from './types';

/** 04 视频生成与全功能导演台独立入口 */
const VideoGenPage: React.FC = () => {
  const location = useLocation();
  const [activeTab, setActiveTab] = useState<VideoGenTab>('smart-video');
  const [tasks, setTasks] = useState<TaskRecord[]>([]);
  const [mentionOptions, setMentionOptions] = useState<MentionOption[]>([]);

  const [directorTitle, setDirectorTitle] = useState('');
  const [directorMode, setDirectorMode] = useState<DirectorMode>('t2v');
  const [directorWorkflow, setDirectorWorkflow] = useState<DirectorWorkflowId>('DIRECTOR_TESTED8');
  const [directorRatio, setDirectorRatio] = useState('16:9');
  const [directorSegments, setDirectorSegments] = useState<DirectorSegment[]>([createDefaultSegment(1)]);

  // 接收 07 导演分镜或 18 提示词库导演包一键送入导演台 payload
  useEffect(() => {
    const queryTab = new URLSearchParams(location.search).get('tab');
    if (queryTab === 'director-console' || queryTab === 'smart-video') setActiveTab(queryTab);
    const state = location.state as IncomingDirectorPayload | null;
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
    if (nextMode) setDirectorMode(nextMode);
    else if (h3Mode === 'fl2va') setDirectorMode('fl2v');
    else if (h3Mode === 'ref2va') setDirectorMode('r2v');
    const nextWf = inner?.workflowId ?? pack?.workflow_id ?? state?.workflowId;
    if (nextWf) setDirectorWorkflow(nextWf);
    const nextRatio = inner?.aspectRatio ?? pack?.common_params?.aspect_ratio ?? state?.aspectRatio ?? state?.aspect_ratio;
    if (nextRatio) setDirectorRatio(nextRatio);
    if (segs && segs.length > 0) {
      setDirectorSegments(normalizeImportedSegments({ segments: segs }));
    }
  }, [location.search, location.state]);

  const fetchTasks = useCallback(async () => {
    try {
      const [vRes, dRes] = await Promise.all([
        api.get<unknown>('/api/v1/tasks', { query: { module: 'video', page_size: 25 } }).catch(() => []),
        api.get<unknown>('/api/v1/tasks', { query: { module: 'director', page_size: 25 } }).catch(() => []),
      ]);
      const merged = [...unwrapVideoList<TaskRecord>(vRes), ...unwrapVideoList<TaskRecord>(dRes)];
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

  const handleSendLongToDirector = (segs: LongWriteSegment[], title: string) => {
    setDirectorTitle(title || '长视频 AI 拆段工程');
    setDirectorSegments(normalizeImportedSegments({ segments: segs }));
    setActiveTab('director-console');
  };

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
              onClick={() => setActiveTab('smart-video')}
              className={`inline-flex items-center gap-1.5 rounded-lg px-3.5 py-1.5 text-xs font-semibold transition-colors ${
                activeTab === 'smart-video' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
              }`}
            >
              <Video className="h-3.5 w-3.5" />
              <span>智能生成</span>
            </button>
            <button
              type="button"
              onClick={() => setActiveTab('director-console')}
              className={`inline-flex items-center gap-1.5 rounded-lg px-3.5 py-1.5 text-xs font-semibold transition-colors ${
                activeTab === 'director-console' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
              }`}
            >
              <Clapperboard className="h-3.5 w-3.5" />
              <span>全功能导演台</span>
            </button>
          </div>
        }
      />

      {activeTab === 'smart-video' ? (
        <SmartVideoTab
          tasks={tasks}
          mentionOptions={mentionOptions}
          onRefreshTasks={() => void fetchTasks()}
          onTaskCreated={(t) => setTasks((prev) => [t, ...prev.filter((x) => x.id !== t.id)])}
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
