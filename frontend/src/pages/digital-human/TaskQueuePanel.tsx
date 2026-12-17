import React, { useMemo, useState } from 'react';
import { Download, Film, RefreshCw } from 'lucide-react';
import { TaskProgressCard } from '@/components/common/TaskProgressCard';
import { getAuthToken } from '@/lib/api';
import type { TaskRecord } from '@/types/api';
import { normalizeMediaUrl } from './types';

interface TaskQueuePanelProps {
  tasks: TaskRecord[];
  loading: boolean;
  onRefresh: () => void;
  onCancel: (task: TaskRecord) => void | Promise<unknown>;
  onRetry: (task: TaskRecord) => void | Promise<unknown>;
  onReuse: (task: TaskRecord) => void | Promise<unknown>;
  onDelete?: (task: TaskRecord) => void | Promise<unknown>;
}

export const TaskQueuePanel: React.FC<TaskQueuePanelProps> = ({
  tasks,
  loading,
  onRefresh,
  onCancel,
  onRetry,
  onReuse,
  onDelete,
}) => {
  const [selectedId, setSelectedId] = useState<string | null>(null);

  const activeTask = useMemo(() => {
    if (selectedId) {
      const found = tasks.find((t) => (t.id || t.task_id) === selectedId);
      if (found) return found;
    }
    return tasks.find((t) => t.status === 'completed' && (t.output_url || t.output_asset_id)) ?? tasks[0] ?? null;
  }, [tasks, selectedId]);

  const videoSrc = useMemo(() => {
    if (!activeTask) return null;
    if (activeTask.output_url) return normalizeMediaUrl(activeTask.output_url);
    if (activeTask.output_asset_id) {
      const token = getAuthToken();
      const q = token ? `?token=${encodeURIComponent(token)}` : '';
      return `/api/v1/assets/${encodeURIComponent(activeTask.output_asset_id)}/download${q}`;
    }
    return null;
  }, [activeTask]);

  return (
    <div className="space-y-4">
      <div className="studio-card overflow-hidden rounded-2xl">
        <div className="flex items-center justify-between border-b border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-4 py-3">
          <div className="flex items-center gap-2">
            <Film className="h-4 w-4 text-[var(--avatar-accent)]" />
            <span className="text-xs font-semibold text-[var(--text-primary)]">数字人成片实时预览台</span>
          </div>
          {videoSrc && activeTask?.status === 'completed' && (
            <a
              href={videoSrc}
              download
              className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1 text-[11px] font-medium text-[var(--text-primary)] hover:border-[var(--accent-border)]"
            >
              <Download className="h-3 w-3" />
              <span>下载成片</span>
            </a>
          )}
        </div>

        <div className="flex aspect-video w-full items-center justify-center bg-[var(--bg-input)]">
          {videoSrc && activeTask?.status === 'completed' ? (
            <video key={videoSrc} src={videoSrc} controls playsInline className="h-full w-full object-contain" />
          ) : (
            <div className="px-6 text-center">
              <Film className="mx-auto h-9 w-9 text-[var(--text-muted)] opacity-50" />
              <p className="mt-2 text-xs font-medium text-[var(--text-secondary)]">
                {activeTask && activeTask.status !== 'completed'
                  ? `任务「${activeTask.title || activeTask.id}」处理中（${activeTask.progress ?? 0}%）`
                  : '提交数字人任务后，分段采样进度与最终成片将在此实时呈现'}
              </p>
            </div>
          )}
        </div>
      </div>

      <div className="studio-card rounded-2xl p-4">
        <div className="mb-3 flex items-center justify-between">
          <div>
            <h3 className="text-xs font-semibold text-[var(--text-primary)]">实时分段采样队列 ({tasks.length})</h3>
            <p className="text-[11px] text-[var(--text-muted)]">SSE 实时推送第 X/Y 段采样状态，刷新页面自动恢复</p>
          </div>
          <button
            type="button"
            onClick={onRefresh}
            disabled={loading}
            className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
            <span>刷新</span>
          </button>
        </div>

        {tasks.length === 0 ? (
          <div className="rounded-xl border border-dashed border-[var(--border-subtle)] py-10 text-center text-xs text-[var(--text-muted)]">
            暂无数字人任务，请在左侧配置参数后点击生成
          </div>
        ) : (
          <div className="max-h-[460px] space-y-3 overflow-y-auto pr-1">
            {tasks.map((task) => {
              const tid = task.id || task.task_id || '';
              const active = tid === (activeTask?.id || activeTask?.task_id);
              return (
                <div
                  key={tid}
                  onClick={() => setSelectedId(tid)}
                  className={`cursor-pointer rounded-xl transition-all ${active ? 'ring-2 ring-[var(--avatar-border)]' : ''}`}
                >
                  <TaskProgressCard
                    task={task}
                    onCancel={onCancel}
                    onRetry={onRetry}
                    onReuse={onReuse}
                    onDelete={onDelete}
                  />
                </div>
              );
            })}
          </div>
        )}
      </div>
    </div>
  );
};
