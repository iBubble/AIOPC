import React from 'react';
import { ArrowUpRight, CheckCircle2, Clock, Eye, ListChecks, Loader2, RefreshCw, Slash, Timer, XCircle } from 'lucide-react';
import { GenerationTimingBar } from '@/components/common/GenerationTimingBar';
import { InlineDeleteConfirm } from '@/components/common/InlineDeleteConfirm';
import { computeNetDurationMs, formatGenDuration } from '@/lib/generationTiming';
import { isTaskQueued, resolveTaskStatusLabel, summarizeActiveTasks } from '@/lib/taskQueueStatus';
import type { TaskRecord } from '@/types/api';
import { formatShortTime, resolveTaskRoute } from './taskRouteMap';

interface GlobalTaskPanelProps {
  activeTasks: TaskRecord[];
  recentTasks: TaskRecord[];
  highlightIds: Set<string>;
  loading: boolean;
  cancellingId: string | null;
  deletingId?: string | null;
  nowMs: number;
  onRefresh: () => void;
  onCancelTask: (task: TaskRecord) => void;
  onDeleteTask?: (task: TaskRecord) => Promise<void> | void;
  onNavigateTask: (task: TaskRecord) => void;
}

/** 右上角系统任务中心悬浮面板：分区展示活跃任务（进度/耗时/取消）与近期终态（新完成高亮/直达/删除） */
export const GlobalTaskPanel: React.FC<GlobalTaskPanelProps> = ({
  activeTasks,
  recentTasks,
  highlightIds,
  loading,
  cancellingId,
  deletingId,
  nowMs,
  onRefresh,
  onCancelTask,
  onDeleteTask,
  onNavigateTask,
}) => {
  const totalCount = activeTasks.length + recentTasks.length;
  const breakdown = summarizeActiveTasks(activeTasks);

  return (
    <div
      role="dialog"
      aria-label="系统任务列表"
      className="studio-card absolute right-0 top-full z-[65] mt-2 flex max-h-[75vh] w-[min(92vw,420px)] flex-col overflow-hidden rounded-2xl border border-[var(--border-strong)] shadow-[var(--shadow-popover)]"
    >
      <div className="flex items-center justify-between gap-2 border-b border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-4 py-3">
        <div className="flex flex-wrap items-center gap-1.5">
          <ListChecks className="h-4 w-4 text-[var(--accent)]" />
          <span className="text-xs font-semibold text-[var(--text-primary)]">系统任务中心</span>
          {(breakdown.generating > 0 || breakdown.total === 0) && (
            <span className="rounded-full bg-[var(--accent-soft)] px-2 py-0.5 font-mono text-[10px] font-semibold text-[var(--accent)]">
              生成中 {breakdown.generating}
            </span>
          )}
          {breakdown.queued > 0 && (
            <span className="rounded-full border border-[var(--status-warn)] bg-[var(--status-warn-soft)] px-2 py-0.5 font-mono text-[10px] font-semibold text-[var(--status-warn)]">
              排队中 {breakdown.queued}
            </span>
          )}
        </div>
        <button
          type="button"
          onClick={onRefresh}
          disabled={loading}
          title="刷新系统任务"
          className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-1 text-[11px] text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
        >
          <RefreshCw className={`h-3 w-3 ${loading ? 'animate-spin' : ''}`} />
          <span>刷新</span>
        </button>
      </div>

      <div className="flex-1 space-y-3 overflow-y-auto p-3">
        {totalCount === 0 ? (
          <div className="flex flex-col items-center justify-center py-10 text-center">
            <ListChecks className="h-7 w-7 text-[var(--text-muted)] opacity-50" />
            <p className="mt-2 text-xs font-medium text-[var(--text-secondary)]">暂无系统后台任务</p>
            <p className="mt-0.5 text-[11px] text-[var(--text-muted)]">在任意创作模块发起异步任务后将在此实时追踪</p>
          </div>
        ) : (
          <>
            {/* 分区 1：正在处理 / 排队中 */}
            <section className="space-y-2">
              <div className="flex items-center justify-between px-1 text-[11px] font-semibold text-[var(--text-muted)]">
                <span>正在处理 / 排队中 ({activeTasks.length})</span>
                {activeTasks.length > 0 && <span className="font-mono text-[10px] text-[var(--accent)]">实时同步中</span>}
              </div>

              {activeTasks.length === 0 ? (
                <div className="rounded-xl border border-dashed border-[var(--border-subtle)] py-3 text-center text-[11px] text-[var(--text-muted)]">
                  当前无排队或渲染中的任务
                </div>
              ) : (
                activeTasks.map((task) => {
                  const id = task.id || task.task_id || '';
                  const route = resolveTaskRoute(task);
                  const pct = Math.max(0, Math.min(100, Math.round(task.progress ?? 0)));
                  const netMs = computeNetDurationMs(task, nowMs);
                  const queued = isTaskQueued(task.status);
                  const statusBadge = resolveTaskStatusLabel(task);
                  const elapsed = queued
                    ? (netMs && netMs > 0 ? `累计${formatGenDuration(netMs)}` : '')
                    : (netMs != null ? formatGenDuration(netMs) : '');
                  return (
                    <div
                      key={id}
                      role="button"
                      tabIndex={0}
                      onClick={() => onNavigateTask(task)}
                      onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); onNavigateTask(task); } }}
                      className={`cursor-pointer rounded-xl border bg-[var(--bg-elevated)] p-3 transition-colors ${
                        queued
                          ? 'border-[var(--status-warn)]/45 hover:border-[var(--status-warn)]'
                          : 'border-[var(--accent-border)] hover:border-[var(--accent)]'
                      }`}
                    >
                      <div className="flex items-center justify-between gap-2">
                        <div className="flex min-w-0 items-center gap-1.5">
                          {queued ? (
                            <Clock className="h-3.5 w-3.5 shrink-0 text-[var(--status-warn)]" />
                          ) : (
                            <Loader2 className="h-3.5 w-3.5 shrink-0 animate-spin text-[var(--accent)]" />
                          )}
                          <span className="shrink-0 rounded bg-[var(--bg-surface)] px-1.5 py-0.5 text-[10px] font-medium text-[var(--text-secondary)]">
                            {route.moduleLabel}
                          </span>
                          <span
                            className={`shrink-0 rounded-full px-1.5 py-0.5 text-[10px] font-semibold ${
                              queued ? 'border border-[var(--status-warn)]' : ''
                            }`}
                            style={{
                              color: queued ? 'var(--status-warn)' : 'var(--accent)',
                              backgroundColor: queued ? 'var(--status-warn-soft)' : 'var(--accent-soft)',
                            }}
                          >
                            {statusBadge}
                          </span>
                          {elapsed && (
                            <span className="inline-flex shrink-0 items-center gap-0.5 font-mono text-[10px] text-[var(--text-muted)]">
                              <Timer className="h-2.5 w-2.5" /> {elapsed}
                            </span>
                          )}
                        </div>
                        <div className="flex shrink-0 items-center gap-1.5">
                          <span
                            className="font-mono text-[11px] font-semibold"
                            style={{ color: queued ? 'var(--status-warn)' : 'var(--accent)' }}
                          >
                            {pct}%
                          </span>
                          <button
                            type="button"
                            disabled={cancellingId === id}
                            onClick={(e) => {
                              e.stopPropagation();
                              onCancelTask(task);
                            }}
                            title="取消该任务"
                            className="rounded-md border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-1.5 py-0.5 text-[10px] text-[var(--text-secondary)] hover:border-[var(--status-err)] hover:text-[var(--status-err)] disabled:opacity-45"
                          >
                            {cancellingId === id ? '取消中' : '取消'}
                          </button>
                        </div>
                      </div>
                      <div className="mt-1.5 flex items-center justify-between gap-2">
                        <span className="truncate text-xs font-semibold text-[var(--text-primary)]">
                          {task.title || `${route.moduleLabel} 任务`}
                        </span>
                        <ArrowUpRight className="h-3.5 w-3.5 shrink-0 text-[var(--text-muted)]" />
                      </div>
                      {(task.stage || task.message) && (
                        <p className="mt-0.5 truncate text-[11px] text-[var(--text-secondary)]">
                          {[task.stage, task.message].filter(Boolean).join(' · ')}
                        </p>
                      )}
                      <div className="mt-2 h-1.5 w-full overflow-hidden rounded-full bg-[var(--bg-input)]">
                        <div
                          className="h-full rounded-full transition-[width] duration-300"
                          style={{
                            width: `${pct}%`,
                            backgroundColor: queued ? 'var(--status-warn)' : 'var(--accent)',
                          }}
                        />
                      </div>
                      <GenerationTimingBar
                        startedAt={task.started_at}
                        finishedAt={task.finished_at}
                        activeStartedAt={task.active_started_at}
                        activeDurationMs={task.active_duration_ms}
                        generationDurationMs={task.generation_duration_ms}
                        status={task.status}
                        variant="compact"
                      />
                    </div>
                  );
                })
              )}
            </section>

            {/* 分区 2：最近完成 / 待验收 / 失败 */}
            {recentTasks.length > 0 && (
              <section className="space-y-1.5 border-t border-[var(--border-subtle)] pt-2.5">
                <div className="px-1 text-[11px] font-semibold text-[var(--text-muted)]">
                  最近完成 / 待验收 / 失败 ({recentTasks.length})
                </div>
                {recentTasks.slice(0, 12).map((task) => {
                  const id = task.id || task.task_id || '';
                  const route = resolveTaskRoute(task);
                  const isNew = highlightIds.has(id);
                  const isDone = task.status === 'completed';
                  const isReview = task.status === 'pending_review';
                  const isFail = task.status === 'failed';
                  const toneColor = isFail ? 'var(--status-err)' : isReview ? 'var(--status-warn)' : isDone ? 'var(--status-ok)' : 'var(--text-muted)';
                  const toneBg = isFail ? 'var(--status-err-soft)' : isReview ? 'var(--status-warn-soft)' : isDone ? 'var(--status-ok-soft)' : 'var(--bg-elevated)';
                  const Icon = isFail ? XCircle : isReview ? Eye : isDone ? CheckCircle2 : task.status === 'cancelled' ? Slash : Clock;
                  const statusLabel = isFail ? '失败' : isReview ? '待验收' : isDone ? '已完成' : '已取消';
                  return (
                    <div
                      key={id}
                      role="button"
                      tabIndex={0}
                      onClick={() => onNavigateTask(task)}
                      onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); onNavigateTask(task); } }}
                      className={`flex w-full cursor-pointer items-start gap-2.5 rounded-xl border p-2.5 text-left transition-colors hover:border-[var(--border-strong)] ${
                        isNew ? 'border-[var(--status-ok)] bg-[var(--status-ok-soft)]' : 'border-[var(--border-subtle)] bg-[var(--bg-surface)]'
                      }`}
                    >
                      <span className="mt-0.5 flex h-6 w-6 shrink-0 items-center justify-center rounded-lg" style={{ backgroundColor: toneBg, color: toneColor }}>
                        <Icon className="h-3.5 w-3.5" />
                      </span>
                      <div className="min-w-0 flex-1">
                        <div className="flex items-center justify-between gap-1.5">
                          <div className="flex min-w-0 items-center gap-1.5">
                            <span className="rounded bg-[var(--bg-elevated)] px-1.5 py-0.5 text-[10px] font-medium text-[var(--text-secondary)]">
                              {route.moduleLabel}
                            </span>
                            <span className="text-[10px] font-semibold" style={{ color: toneColor }}>{statusLabel}</span>
                            {isNew && (
                              <span className="rounded-full bg-[var(--status-ok)] px-1.5 py-0.2 text-[9px] font-semibold text-[var(--accent-fg)]">
                                新完成
                              </span>
                            )}
                          </div>
                          <span className="shrink-0 font-mono text-[10px] text-[var(--text-muted)]">
                            {formatShortTime(task.updated_at || task.created_at)}
                          </span>
                        </div>
                        <div className="mt-1 truncate text-xs font-medium text-[var(--text-primary)]">
                          {task.title || `${route.moduleLabel} 产出`}
                        </div>
                        {isFail && (task.error_message || task.message) && (
                          <p className="mt-0.5 line-clamp-1 font-mono text-[10px] text-[var(--status-err)]">
                            {task.error_message || task.message}
                          </p>
                        )}
                        <GenerationTimingBar
                          startedAt={task.started_at}
                          finishedAt={task.finished_at}
                          activeStartedAt={task.active_started_at}
                          activeDurationMs={task.active_duration_ms}
                          generationDurationMs={task.generation_duration_ms}
                          status={task.status}
                          variant="compact"
                        />
                      </div>
                      <div className="mt-0.5 flex shrink-0 items-center gap-1" onClick={(e) => e.stopPropagation()}>
                        {onDeleteTask && (
                          <InlineDeleteConfirm
                            compact
                            title="删除该任务记录"
                            disabled={deletingId === id}
                            onConfirm={() => onDeleteTask(task)}
                          />
                        )}
                        <ArrowUpRight className="h-3.5 w-3.5 text-[var(--text-muted)]" />
                      </div>
                    </div>
                  );
                })}
              </section>
            )}
          </>
        )}
      </div>
    </div>
  );
};
