import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { BookOpenCheck, Film, Layers, ScanSearch } from 'lucide-react';
import { useActiveTaskPolling, useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import { mergeTaskTimingFromEvent } from '@/lib/generationTiming';
import { subscribeWorkspaceEvents } from '@/lib/sse';
import { PageHeader } from '@/components/common/PageHeader';
import type { TaskProgressEvent, TaskRecord } from '@/types/api';
import { deleteAnalysisTask, fetchAnalysisTasks } from './api';
import { ExtractTab } from './ExtractTab';
import { MotionLibTab } from './MotionLibTab';
import { MotionReplicaTab } from './MotionReplicaTab';
import { OpenModelsTab } from './OpenModelsTab';
import type { AnalysisTabId } from './types';

const TABS: { id: AnalysisTabId; label: string; icon: React.ComponentType<{ className?: string }> }[] = [
  { id: 'extract', label: '提取深度/白模', icon: ScanSearch },
  { id: 'motion-lib', label: '动作素材库', icon: Layers },
  { id: 'motion-replica', label: '原片动作复刻', icon: Film },
  { id: 'open-models', label: '开源模型与许可', icon: BookOpenCheck },
];

function normalizeTab(raw: string | null): AnalysisTabId {
  if (raw === 'open-licenses') return 'open-models';
  if (raw === 'extract' || raw === 'motion-lib' || raw === 'motion-replica' || raw === 'open-models') {
    return raw;
  }
  return 'extract';
}

/** 15 视频分析模块：提取深度/白模、动作素材库、原片动作复刻、开源模型与许可 */
const VideoAnalysisPage: React.FC = () => {
  const [searchParams, setSearchParams] = useSearchParams();
  const activeTab: AnalysisTabId = normalizeTab(searchParams.get('tab'));
  const [tasks, setTasks] = useState<TaskRecord[]>([]);
  const [actionError, setActionError] = useState<string | null>(null);

  const loadTasks = useCallback(async () => {
    try {
      const list = await fetchAnalysisTasks();
      setTasks(list);
    } catch {
      setTasks([]);
    }
  }, []);

  useEffect(() => {
    void loadTasks();
  }, [loadTasks]);

  useAuthRefresh(loadTasks);
  useActiveTaskPolling(tasks, loadTasks, { intervalMs: 2000 });

  useEffect(() => {
    const client = subscribeWorkspaceEvents(
      (eventName, data) => {
        if (!eventName.startsWith('task.') || !data || typeof data !== 'object') return;
        const ev = data as TaskProgressEvent;
        if (ev.module !== 'analysis' && ev.module !== 'video_analysis') return;
        let matched = false;
        setTasks((prev) => {
          const idx = prev.findIndex((t) => t.id === ev.task_id || t.task_id === ev.task_id);
          if (idx < 0) return prev;
          matched = true;
          const next = [...prev];
          next[idx] = {
            ...next[idx],
            ...mergeTaskTimingFromEvent(next[idx], ev),
            status: ev.status,
            progress: ev.progress,
            seg_idx: ev.seg_idx,
            seg_total: ev.seg_total,
            stage: ev.stage,
            message: ev.message,
            error_message: ev.error_message ?? next[idx].error_message,
            output_asset_id: ev.output_asset_id || next[idx].output_asset_id,
            output_url: ev.output_url || next[idx].output_url,
            result_payload: ev.result_payload || next[idx].result_payload,
            updated_at: ev.updated_at,
          };
          return next;
        });
        if (!matched || eventName === 'task.completed' || eventName === 'task.failed' || eventName === 'task.cancelled') {
          void loadTasks();
        }
      },
      { onOpen: () => void loadTasks() },
    );

    return () => client.close();
  }, [loadTasks]);

  const switchTab = (tabId: AnalysisTabId) => {
    setSearchParams({ tab: tabId }, { replace: true });
  };

  const handleTaskCreated = (task: TaskRecord) => {
    setTasks((prev) => [task, ...prev.filter((t) => t.id !== task.id)]);
  };

  const handleCancelTask = async (task: TaskRecord) => {
    setActionError(null);
    try {
      await api.post(`/api/v1/tasks/${encodeURIComponent(task.id)}/cancel`);
      await loadTasks();
    } catch (err) {
      setActionError(err instanceof Error ? err.message : '取消任务失败');
    }
  };

  const handleRetryTask = async (task: TaskRecord, mode: 'resume' | 'restart' = 'resume') => {
    setActionError(null);
    try {
      await api.post(`/api/v1/tasks/${encodeURIComponent(task.id)}/retry`, { mode });
      await loadTasks();
    } catch (err) {
      setActionError(err instanceof Error ? err.message : '恢复生成失败');
    }
  };

  const handleDeleteTask = async (task: TaskRecord) => {
    setActionError(null);
    const id = task.id || task.task_id;
    if (!id) return;
    try {
      await deleteAnalysisTask(id);
      setTasks((prev) => prev.filter((t) => (t.id || t.task_id) !== id));
    } catch (err) {
      setActionError(err instanceof Error ? err.message : '删除任务失败');
    }
  };

  const extractTasks = useMemo(
    () =>
      tasks.filter((t) => {
        const sub = (t.sub_mode || '').toLowerCase();
        if (sub.includes('motion_replica')) return false;
        if (sub === 'white_model' || sub === 'depth' || sub.includes('extract')) return true;
        return !(t.title || '').includes('动作复刻');
      }),
    [tasks],
  );

  const motionReplicaTasks = useMemo(
    () =>
      tasks.filter((t) => {
        const sub = (t.sub_mode || '').toLowerCase();
        if (sub.includes('motion_replica')) return true;
        if (sub === 'white_model' || sub === 'depth' || sub.includes('extract')) return false;
        return (t.title || '').includes('动作复刻');
      }),
    [tasks],
  );

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="15 · DEPTH & MOTION ANALYSIS"
        title="视频分析"
        subtitle="提取时序黑白深度与人体白模、归档质量验收动作素材库、多视图原片动作复刻与开源合规清单。"
      />

      <div
        role="tablist"
        aria-label="视频分析子功能"
        className="flex flex-wrap items-center gap-2 border-b border-[var(--border-subtle)] pb-3"
      >
        {TABS.map((tab) => {
          const Icon = tab.icon;
          const selected = tab.id === activeTab;
          return (
            <button
              key={tab.id}
              type="button"
              role="tab"
              aria-selected={selected}
              onClick={() => switchTab(tab.id)}
              className={`inline-flex items-center gap-1.5 rounded-xl border px-3.5 py-2 text-xs font-medium transition-colors ${
                selected
                  ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                  : 'border-transparent bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:border-[var(--border-subtle)] hover:text-[var(--text-primary)]'
              }`}
            >
              <Icon className="h-3.5 w-3.5" />
              <span>{tab.label}</span>
            </button>
          );
        })}
      </div>

      {actionError && (
        <div className="rounded-xl border border-[var(--status-err)] bg-[var(--status-err-soft)] px-4 py-2 text-xs text-[var(--status-err)]">
          {actionError}
        </div>
      )}

      {activeTab === 'extract' && (
        <ExtractTab
          tasks={extractTasks}
          onTaskCreated={handleTaskCreated}
          onCancelTask={handleCancelTask}
          onRetryTask={handleRetryTask}
          onDeleteTask={handleDeleteTask}
        />
      )}
      {activeTab === 'motion-lib' && <MotionLibTab />}
      {activeTab === 'motion-replica' && (
        <MotionReplicaTab
          tasks={motionReplicaTasks}
          onTaskCreated={handleTaskCreated}
          onCancelTask={handleCancelTask}
          onRetryTask={handleRetryTask}
          onDeleteTask={handleDeleteTask}
        />
      )}
      {activeTab === 'open-models' && <OpenModelsTab />}
    </div>
  );
};

export default VideoAnalysisPage;
