import React, { useState } from 'react';
import { Download, Film, Layers, RefreshCw } from 'lucide-react';
import { TaskProgressCard } from '@/components/common/TaskProgressCard';
import { api } from '@/lib/api';
import type { TaskRecord } from '@/types/api';
import { downloadVideoWithAuth, resolveCompletedSegments, resolveVideoUrl } from './helpers';

interface DirectorQueueSectionProps {
  tasks: TaskRecord[];
  activeReuseTaskId: string;
  onRefresh?: () => void;
  onDeleteTask?: (task: TaskRecord) => Promise<void>;
  onSelectReuseTask: (task: TaskRecord) => void;
}

const DirectorTaskCard: React.FC<{
  task: TaskRecord;
  isReuseTarget: boolean;
  onRefresh?: () => void;
  onDeleteTask?: (task: TaskRecord) => Promise<void>;
  onSelectReuseTask: (task: TaskRecord) => void;
}> = ({ task, isReuseTarget, onRefresh, onDeleteTask, onSelectReuseTask }) => {
  const taskId = task.id || task.task_id || '';
  const completedSegs = resolveCompletedSegments(task);
  const fullVideoUrl = task.status === 'completed' ? resolveVideoUrl(task) : null;
  const [selectedView, setSelectedView] = useState<string>('auto');

  const activeSeg =
    selectedView !== 'full' && selectedView !== 'auto'
      ? completedSegs.find((s) => String(s.index) === selectedView)
      : selectedView === 'auto' && !fullVideoUrl
        ? completedSegs[completedSegs.length - 1]
        : undefined;

  const activeVideoUrl = activeSeg?.url || fullVideoUrl || null;
  const showCustomPlayer = completedSegs.length > 0 || Boolean(fullVideoUrl);

  return (
    <div className={`space-y-2 rounded-2xl ${isReuseTarget ? 'ring-2 ring-[var(--accent)]' : ''}`}>
      <TaskProgressCard
        task={task}
        hideMediaPreview={showCustomPlayer}
        onCancel={async (t) => {
          try {
            await api.post(`/api/v1/tasks/${encodeURIComponent(t.id || t.task_id || '')}/cancel`);
          } finally {
            onRefresh?.();
          }
        }}
        onRetry={async (t) => {
          try {
            await api.post(`/api/v1/tasks/${encodeURIComponent(t.id || t.task_id || '')}/retry`);
          } finally {
            onRefresh?.();
          }
        }}
        onDelete={onDeleteTask}
      />

      {showCustomPlayer && (
        <div className="studio-card space-y-2.5 rounded-xl p-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex flex-wrap items-center gap-1.5">
              {completedSegs.map((seg) => {
                const active = activeSeg?.index === seg.index;
                return (
                  <button
                    key={seg.index}
                    type="button"
                    onClick={() => setSelectedView(String(seg.index))}
                    className={`rounded-lg border px-2 py-0.5 font-mono text-[11px] font-medium ${
                      active
                        ? 'border-[var(--accent)] bg-[var(--accent-soft)] text-[var(--accent)]'
                        : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
                    }`}
                  >
                    第 {seg.index} 段{seg.durationSec ? ` (${seg.durationSec}s)` : ''}
                  </button>
                );
              })}
              {fullVideoUrl && (
                <button
                  type="button"
                  onClick={() => setSelectedView('full')}
                  className={`rounded-lg border px-2 py-0.5 text-[11px] font-semibold ${
                    !activeSeg
                      ? 'border-[var(--status-ok)] bg-[var(--status-ok-soft)] text-[var(--status-ok)]'
                      : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
                  }`}
                >
                  全片成片
                </button>
              )}
            </div>
            <div className="flex items-center gap-1.5">
              <button
                type="button"
                onClick={() => onSelectReuseTask(task)}
                className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-1 text-[11px] text-[var(--accent)] hover:border-[var(--accent)]"
              >
                <Layers className="h-3 w-3" />
                <span>局部重跑</span>
              </button>
              {activeVideoUrl && (
                <button
                  type="button"
                  onClick={() => void downloadVideoWithAuth(activeVideoUrl, `director-${taskId}-${activeSeg ? `seg${activeSeg.index}` : 'full'}.mp4`)}
                  className="inline-flex items-center gap-1 rounded-lg bg-[var(--accent)] px-2.5 py-1 text-[11px] font-semibold text-[var(--accent-fg)]"
                >
                  <Download className="h-3 w-3" />
                  <span>下载</span>
                </button>
              )}
            </div>
          </div>
          {activeVideoUrl && (
            <video key={activeVideoUrl} src={activeVideoUrl} controls playsInline className="max-h-64 w-full rounded-lg bg-[var(--bg-input)] object-contain" />
          )}
        </div>
      )}
    </div>
  );
};

/** 导演台成品与分段实时预览队列（支持单段出炉即刻切换播放，无需等待全片拼接） */
export const DirectorQueueSection: React.FC<DirectorQueueSectionProps> = ({
  tasks,
  activeReuseTaskId,
  onRefresh,
  onDeleteTask,
  onSelectReuseTask,
}) => (
  <section className="space-y-3 pt-1">
    <div className="flex flex-wrap items-center justify-between gap-2">
      <div className="flex flex-wrap items-center gap-2">
        <h3 className="text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)]">
          导演台成品与实时分段点播 ({tasks.length})
        </h3>
        {tasks.length > 0 && (
          <span className="rounded-full bg-[var(--status-ok-soft)] px-2 py-0.5 font-mono text-[11px] font-medium text-[var(--status-ok)]">
            已完成 {tasks.filter((t) => t.status === 'completed').length}
          </span>
        )}
      </div>
      {onRefresh && (
        <button type="button" onClick={onRefresh} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)]">
          <RefreshCw className="h-3.5 w-3.5" />
          <span>刷新队列</span>
        </button>
      )}
    </div>

    {tasks.length === 0 ? (
      <div className="studio-card flex flex-col items-center justify-center rounded-2xl px-6 py-10 text-center">
        <div className="flex h-10 w-10 items-center justify-center rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--accent)]">
          <Film className="h-5 w-5" />
        </div>
        <p className="mt-2.5 text-sm font-semibold text-[var(--text-primary)]">暂无导演台成品与渲染任务</p>
        <p className="mt-1 max-w-md text-xs text-[var(--text-secondary)]">
          提交全功能导演台任务后，每段完成即刻可在此切换播放器预览单段成片，不必干等全片拼接。
        </p>
      </div>
    ) : (
      <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
        {tasks.map((t) => (
          <DirectorTaskCard
            key={t.id || t.task_id}
            task={t}
            isReuseTarget={(t.id || t.task_id) === activeReuseTaskId}
            onRefresh={onRefresh}
            onDeleteTask={onDeleteTask}
            onSelectReuseTask={onSelectReuseTask}
          />
        ))}
      </div>
    )}
  </section>
);
