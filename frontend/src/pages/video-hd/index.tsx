import React, { useCallback, useEffect, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { RefreshCw, ShieldCheck, Sparkles } from 'lucide-react';
import { PageHeader } from '@/components/common/PageHeader';
import { SplitScrollGrid, SplitScrollPane } from '@/components/common/SplitScrollLayout';
import { useActiveTaskPolling, useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import { mergeTaskTimingFromEvent } from '@/lib/generationTiming';
import { subscribeWorkspaceEvents } from '@/lib/sse';
import type { TaskProgressEvent, TaskRecord } from '@/types/api';
import { HdPipelineSpecBar } from './HdPipelineSpecBar';
import { UpscaleForm } from './UpscaleForm';
import { UpscaleTaskQueue } from './UpscaleTaskQueue';
import { WatermarkReviewDesk } from './WatermarkReviewDesk';
import { extractTaskList, type VideoHdTask } from './types';

/** 11 视频高清处理模块独立页面入口（超分队列 + 强制无水印预览验收流） */
const VideoHdPage: React.FC = () => {
  const [searchParams, setSearchParams] = useSearchParams();
  const [activeTab, setActiveTab] = useState<'queue' | 'review'>(() =>
    searchParams.get('tab') === 'review' ? 'review' : 'queue',
  );
  const [tasks, setTasks] = useState<VideoHdTask[]>([]);
  const [loading, setLoading] = useState(true);
  const [selectedReviewId, setSelectedReviewId] = useState<string | null>(null);
  const [reuseParams, setReuseParams] = useState<Record<string, unknown> | null>(null);

  useEffect(() => {
    const t = searchParams.get('tab');
    if (t === 'queue' || t === 'review') setActiveTab(t);
  }, [searchParams]);

  const switchTab = (tab: 'queue' | 'review') => {
    setActiveTab(tab);
    setSearchParams({ tab }, { replace: true });
  };

  const loadTasks = useCallback(async (silent = false) => {
    if (!silent) setLoading(true);
    try {
      const res = await api.get<unknown>('/api/v1/tasks', { query: { module: 'upscale', page_size: 40 } });
      setTasks(extractTaskList(res));
    } catch {
      if (!silent) setTasks([]);
    } finally {
      if (!silent) setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadTasks();
  }, [loadTasks]);

  useAuthRefresh(() => void loadTasks());
  useActiveTaskPolling(tasks, () => loadTasks(true), { intervalMs: 2000 });

  useEffect(() => {
    const client = subscribeWorkspaceEvents(
      (eventName, raw) => {
        if (!eventName.startsWith('task.') || !raw || typeof raw !== 'object') return;
        const ev = raw as TaskProgressEvent;
        if (ev.module && ev.module !== 'upscale' && ev.module !== 'video_hd') return;
        let matched = false;
        setTasks((prev) => {
          const idx = prev.findIndex((t) => (t.id || t.task_id) === ev.task_id);
          if (idx === -1) return prev;
          matched = true;
          const next = [...prev];
          next[idx] = {
            ...next[idx],
            ...ev,
            ...mergeTaskTimingFromEvent(next[idx], ev),
            id: next[idx].id || ev.task_id,
          };
          return next;
        });
        if (
          !matched ||
          ev.status === 'pending_review' ||
          eventName === 'task.completed' ||
          eventName === 'task.failed' ||
          eventName === 'task.cancelled'
        ) {
          void loadTasks(true);
        }
      },
      { onOpen: () => void loadTasks(true) },
    );
    return () => client.close();
  }, [loadTasks]);

  const pendingReviewCount = tasks.filter((t) => t.status === 'pending_review').length;

  const postTaskAction = async (task: TaskRecord, action: 'cancel' | 'retry', mode: 'resume' | 'restart' = 'resume') => {
    const id = task.id || task.task_id;
    if (!id) return;
    try {
      await api.post(`/api/v1/tasks/${encodeURIComponent(id)}/${action}`, action === 'retry' ? { mode } : undefined);
    } finally {
      void loadTasks(true);
    }
  };

  const handleReuse = async (task: TaskRecord) => {
    const id = task.id || task.task_id;
    if (!id) return;
    const snap = await api.get<Record<string, unknown>>(`/api/v1/tasks/${encodeURIComponent(id)}/reuse`).catch(() => task.params_snapshot ?? null);
    setReuseParams(snap);
    switchTab('queue');
  };

  const handleConfirmed = (taskId: string, downloadUrl?: string) => {
    setTasks((prev) =>
      prev.map((t) => ((t.id || t.task_id) === taskId ? { ...t, status: 'completed', watermark_confirmed: true, output_url: downloadUrl || t.output_url } : t)),
    );
  };

  const handleRejected = () => {
    void loadTasks(true);
  };

  const handleDelete = async (task: TaskRecord) => {
    const id = task.id || task.task_id;
    if (!id) return;
    await api.delete(`/api/v1/tasks/${encodeURIComponent(id)}?delete_asset=1`);
    setTasks((prev) => prev.filter((x) => (x.id || x.task_id) !== id));
    if (selectedReviewId === id) setSelectedReviewId(null);
  };

  const tabCls = (active: boolean) =>
    `inline-flex items-center gap-1.5 rounded-lg border px-3.5 py-1.5 text-xs font-medium transition-colors ${
      active ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-transparent bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
    }`;

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="11 · VIDEO SUPER RESOLUTION"
        title="视频高清处理"
        subtitle="720P / 1080P / 4K（FFmpeg 4.2.4 多档超分降噪 + 可选 qwen2511-upscale-2k 关键帧精修），无水印预览确认后解锁无水印下载入库双步门禁。"
        actions={
          <button type="button" onClick={() => void loadTasks()} className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-3 py-1.5 text-xs font-medium text-[var(--text-secondary)] hover:text-[var(--text-primary)]">
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} /> 刷新队列
          </button>
        }
      />

      <HdPipelineSpecBar pendingCount={pendingReviewCount} onOpenReview={() => switchTab('review')} />

      <div className="flex flex-wrap items-center gap-2 border-b border-[var(--border-subtle)] pb-3">
        <button type="button" onClick={() => switchTab('queue')} className={tabCls(activeTab === 'queue')}>
          <Sparkles className="h-3.5 w-3.5" /> 超分队列
        </button>
        <button type="button" onClick={() => switchTab('review')} className={tabCls(activeTab === 'review')}>
          <ShieldCheck className="h-3.5 w-3.5" /> 无水印验收
          {pendingReviewCount > 0 && <span className="rounded-full bg-[var(--status-warn)] px-1.5 font-mono text-[10px] font-semibold text-[var(--accent-fg)]">{pendingReviewCount}</span>}
        </button>
      </div>

      {activeTab === 'queue' ? (
        <SplitScrollGrid breakpoint="lg" gap="5">
          <SplitScrollPane className="lg:col-span-5">
            <UpscaleForm onSubmitted={() => { setReuseParams(null); void loadTasks(); }} reuseParams={reuseParams} />
          </SplitScrollPane>
          <SplitScrollPane className="lg:col-span-7">
            <UpscaleTaskQueue
              tasks={tasks}
              pendingReviewCount={pendingReviewCount}
              onOpenReviewTab={() => switchTab('review')}
              onReviewTask={(t) => { setSelectedReviewId(t.id || t.task_id || null); switchTab('review'); }}
              onCancel={(t) => postTaskAction(t, 'cancel')}
              onRetry={(t, mode) => postTaskAction(t, 'retry', mode)}
              onReuse={handleReuse}
              onDelete={handleDelete}
            />
          </SplitScrollPane>
        </SplitScrollGrid>
      ) : (
        <WatermarkReviewDesk tasks={tasks} selectedTaskId={selectedReviewId} onSelectTask={setSelectedReviewId} onConfirmed={handleConfirmed} onRejected={handleRejected} onDelete={handleDelete} />
      )}
    </div>
  );
};

export default VideoHdPage;
