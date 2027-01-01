import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { CopyCheck, UserRoundCog } from 'lucide-react';
import { useActiveTaskPolling, useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import { mergeTaskTimingFromEvent } from '@/lib/generationTiming';
import { subscribeWorkspaceEvents } from '@/lib/sse';
import { PageHeader } from '@/components/common/PageHeader';
import type { TaskProgressEvent, TaskRecord } from '@/types/api';
import { deleteReplicaTask, fetchReplicaTasks } from './api';
import { PersonReplaceTab } from './PersonReplaceTab';
import type { ReplicaTabId } from './types';
import { WhiteModelTab } from './WhiteModelTab';

const TABS: { id: ReplicaTabId; label: string; icon: React.ComponentType<{ className?: string }> }[] = [
  { id: 'white-model', label: '白模动作迁移', icon: CopyCheck },
  { id: 'person-replace', label: '原视频单人替换', icon: UserRoundCog },
];

function normalizeTab(raw: string | null): ReplicaTabId {
  return raw === 'person-replace' ? 'person-replace' : 'white-model';
}

function isWhiteModelTask(task: TaskRecord): boolean {
  const sub = (task.sub_mode || '').toLowerCase();
  if (sub.includes('white_model') || sub.includes('motion_transfer')) return true;
  if (
    sub.includes('original_replace') ||
    sub.includes('person_replace') ||
    sub.includes('replace') ||
    sub.includes('analyze')
  ) {
    return false;
  }
  const title = task.title || '';
  if (title.includes('单人替换') || title.includes('角色替换') || title.includes('原视频')) {
    return false;
  }
  return true;
}

function isPersonReplaceTask(task: TaskRecord): boolean {
  const sub = (task.sub_mode || '').toLowerCase();
  if (sub.includes('original_replace') || sub.includes('person_replace') || sub.includes('replace')) {
    return true;
  }
  if (sub.includes('white_model') || sub.includes('motion_transfer')) return false;
  const title = task.title || '';
  return title.includes('单人替换') || title.includes('角色替换') || title.includes('原视频');
}

/** 16 视频复刻模块：白模动作迁移与原视频单人替换（蓝遮罩 + 切点复核 + 断点续跑） */
const VideoReplicaPage: React.FC = () => {
  const [searchParams, setSearchParams] = useSearchParams();
  const activeTab: ReplicaTabId = normalizeTab(searchParams.get('tab'));
  const motionFromUrl = searchParams.get('motion') || undefined;
  const [tasks, setTasks] = useState<TaskRecord[]>([]);
  const [actionError, setActionError] = useState<string | null>(null);

  const loadTasks = useCallback(async () => {
    try {
      const list = await fetchReplicaTasks();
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
        if (ev.module !== 'replica' && ev.module !== 'video_replica') return;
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

  const switchTab = (tabId: ReplicaTabId) => {
    const nextParams = new URLSearchParams(searchParams);
    nextParams.set('tab', tabId);
    setSearchParams(nextParams, { replace: true });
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
      await deleteReplicaTask(id);
      setTasks((prev) => prev.filter((t) => (t.id || t.task_id) !== id));
    } catch (err) {
      setActionError(err instanceof Error ? err.message : '删除复刻任务失败');
    }
  };

  const whiteModelTasks = useMemo(() => tasks.filter(isWhiteModelTask), [tasks]);
  const personReplaceTasks = useMemo(() => tasks.filter(isPersonReplaceTask), [tasks]);

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="16 · VIDEO REPLICA ENGINE"
        title="视频复刻"
        subtitle="组合 @角色 与 @白模 执行全身动作迁移，或在原视频中进行单人蓝遮罩分割、换镜切点复核与断点续跑。"
      />

      <div
        role="tablist"
        aria-label="视频复刻模式"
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

      {activeTab === 'white-model' ? (
        <WhiteModelTab
          initialMotionId={motionFromUrl}
          tasks={whiteModelTasks}
          onTaskCreated={handleTaskCreated}
          onCancelTask={handleCancelTask}
          onRetryTask={handleRetryTask}
          onDeleteTask={handleDeleteTask}
        />
      ) : (
        <PersonReplaceTab
          tasks={personReplaceTasks}
          onTaskCreated={handleTaskCreated}
          onCancelTask={handleCancelTask}
          onRetryTask={handleRetryTask}
          onDeleteTask={handleDeleteTask}
        />
      )}
    </div>
  );
};

export default VideoReplicaPage;
