import React, { useCallback, useEffect, useState } from 'react';
import { RefreshCw, ShieldCheck, Sparkles } from 'lucide-react';
import { PageHeader } from '@/components/common/PageHeader';
import { useActiveTaskPolling, useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import { subscribeWorkspaceEvents } from '@/lib/sse';
import type { TaskProgressEvent, TaskRecord } from '@/types/api';
import { UpscaleForm } from './UpscaleForm';
import { UpscaleTaskQueue } from './UpscaleTaskQueue';
import { WatermarkReviewDesk } from './WatermarkReviewDesk';
import { extractTaskList, type VideoHdTask } from './types';

/** 11 视频高清处理模块独立页面入口（超分队列 + 强制无水印预览验收流） */
const VideoHdPage: React.FC = () => {
  const [activeTab, setActiveTab] = useState<'queue' | 'review'>('queue');
  const [tasks, setTasks] = useState<VideoHdTask[]>([]);
  const [loading, setLoading] = useState(true);
  const [selectedReviewId, setSelectedReviewId] = useState<string | null>(null);
  const [reuseParams, setReuseParams] = useState<Record<string, unknown> | null>(null);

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
          next[idx] = { ...next[idx], ...ev, id: next[idx].id || ev.task_id };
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

  const postTaskAction = async (task: TaskRecord, action: 'cancel' | 'retry') => {
    const id = task.id || task.task_id;
    if (!id) return;
    await api.post(`/api/v1/tasks/${encodeURIComponent(id)}/${action}`).catch(() => undefined);
    void loadTasks();
  };

  const handleReuse = async (task: TaskRecord) => {
    const id = task.id || task.task_id;
    if (!id) return;
    const snap = await api.get<Record<string, unknown>>(`/api/v1/tasks/${encodeURIComponent(id)}/reuse`).catch(() => task.params_snapshot ?? null);
    setReuseParams(snap);
    setActiveTab('queue');
  };

  const handleConfirmed = (taskId: string, downloadUrl?: string) => {
    setTasks((prev) =>
      prev.map((t) => ((t.id || t.task_id) === taskId ? { ...t, status: 'completed', watermark_confirmed: true, output_url: downloadUrl || t.output_url } : t)),
    );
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
        subtitle="720P / 1080P / 4K 多档位超分增强队列，强制执行双屏无水印预览人工验收后解锁正式下载与入库。"
        actions={
          <button type="button" onClick={() => void loadTasks()} className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-3 py-1.5 text-xs font-medium text-[var(--text-secondary)] hover:text-[var(--text-primary)]">
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} /> 刷新队列
          </button>
        }
      />

      <div className="flex flex-wrap items-center gap-2 border-b border-[var(--border-subtle)] pb-3">
        <button type="button" onClick={() => setActiveTab('queue')} className={tabCls(activeTab === 'queue')}>
          <Sparkles className="h-3.5 w-3.5" /> 超分队列
        </button>
        <button type="button" onClick={() => setActiveTab('review')} className={tabCls(activeTab === 'review')}>
          <ShieldCheck className="h-3.5 w-3.5" /> 无水印验收
          {pendingReviewCount > 0 && <span className="rounded-full bg-[var(--status-warn)] px-1.5 font-mono text-[10px] font-semibold text-[var(--accent-fg)]">{pendingReviewCount}</span>}
        </button>
      </div>

      {activeTab === 'queue' ? (
        <div className="grid grid-cols-1 gap-5 lg:grid-cols-12">
          <div className="lg:col-span-5">
            <UpscaleForm onSubmitted={() => void loadTasks()} reuseParams={reuseParams} />
          </div>
          <div className="lg:col-span-7">
            <UpscaleTaskQueue
              tasks={tasks}
              pendingReviewCount={pendingReviewCount}
              onOpenReviewTab={() => setActiveTab('review')}
              onReviewTask={(t) => { setSelectedReviewId(t.id || t.task_id || null); setActiveTab('review'); }}
              onCancel={(t) => void postTaskAction(t, 'cancel')}
              onRetry={(t) => void postTaskAction(t, 'retry')}
              onReuse={(t) => void handleReuse(t)}
            />
          </div>
        </div>
      ) : (
        <WatermarkReviewDesk tasks={tasks} selectedTaskId={selectedReviewId} onSelectTask={setSelectedReviewId} onConfirmed={handleConfirmed} />
      )}
    </div>
  );
};

export default VideoHdPage;
