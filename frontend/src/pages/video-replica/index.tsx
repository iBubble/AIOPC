import React, { useCallback, useEffect, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { CopyCheck, UserRoundCog } from 'lucide-react';
import { useActiveTaskPolling, useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import { subscribeWorkspaceEvents } from '@/lib/sse';
import { PageHeader } from '@/components/common/PageHeader';
import type { TaskProgressEvent, TaskRecord } from '@/types/api';
import { fetchReplicaTasks } from './api';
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

/** 16 视频复刻模块：白模动作迁移与原视频单人替换（蓝遮罩 + 切点复核 + 断点续跑） */
const VideoReplicaPage: React.FC = () => {
  const [searchParams, setSearchParams] = useSearchParams();
  const [activeTab, setActiveTab] = useState<ReplicaTabId>(() => normalizeTab(searchParams.get('tab')));
  const motionFromUrl = searchParams.get('motion') || undefined;
  const [tasks, setTasks] = useState<TaskRecord[]>([]);

  useEffect(() => {
    setActiveTab(normalizeTab(searchParams.get('tab')));
  }, [searchParams]);

  const loadTasks = useCallback(async () => {
    const res = await fetchReplicaTasks();
    setTasks(res.items);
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
    setActiveTab(tabId);
    const nextParams = new URLSearchParams(searchParams);
    nextParams.set('tab', tabId);
    setSearchParams(nextParams, { replace: true });
  };

  const handleTaskCreated = (task: TaskRecord) => {
    setTasks((prev) => [task, ...prev.filter((t) => t.id !== task.id)]);
  };

  const handleCancelTask = async (task: TaskRecord) => {
    try {
      await api.post(`/api/v1/tasks/${encodeURIComponent(task.id)}/cancel`);
    } catch {
      // 离线本地同步取消状态
    }
    setTasks((prev) => prev.map((t) => (t.id === task.id ? { ...t, status: 'cancelled', message: '任务已取消' } : t)));
  };

  const handleRetryTask = async (task: TaskRecord) => {
    try {
      await api.post(`/api/v1/tasks/${encodeURIComponent(task.id)}/retry`);
    } catch {
      // 离线本地同步恢复状态
    }
    setTasks((prev) =>
      prev.map((t) =>
        t.id === task.id
          ? { ...t, status: 'segmented', progress: Math.max(t.progress, 55), message: '已触发断点重试' }
          : t,
      ),
    );
  };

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

      {activeTab === 'white-model' ? (
        <WhiteModelTab
          initialMotionId={motionFromUrl}
          tasks={tasks}
          onTaskCreated={handleTaskCreated}
          onCancelTask={handleCancelTask}
          onRetryTask={handleRetryTask}
        />
      ) : (
        <PersonReplaceTab
          tasks={tasks}
          onTaskCreated={handleTaskCreated}
          onCancelTask={handleCancelTask}
          onRetryTask={handleRetryTask}
        />
      )}
    </div>
  );
};

export default VideoReplicaPage;
