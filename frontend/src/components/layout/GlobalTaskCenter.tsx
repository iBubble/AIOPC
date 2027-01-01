import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { Clock, ListChecks, Loader2 } from 'lucide-react';
import { useAuth } from '@/contexts/AuthContext';
import { useActiveTaskPolling } from '@/hooks/useActiveTaskPolling';
import { api, getAuthToken, notifyPointsChanged, subscribeTasksChanged } from '@/lib/api';
import { mergeTaskTimingFromEvent } from '@/lib/generationTiming';
import { subscribeWorkspaceEvents } from '@/lib/sse';
import { summarizeActiveTasks } from '@/lib/taskQueueStatus';
import { useEscapeKey } from '@/lib/useEscapeKey';
import type { PaginatedData, TaskProgressEvent, TaskRecord, TaskStatus } from '@/types/api';
import { GlobalTaskPanel } from './GlobalTaskPanel';
import { GlobalTaskToasts, type TaskToastItem } from './GlobalTaskToasts';
import { isActiveTask, resolveTaskRoute } from './taskRouteMap';

function unwrapTasks(res: unknown): TaskRecord[] {
  if (Array.isArray(res)) return res as TaskRecord[];
  if (res && typeof res === 'object') {
    const obj = res as PaginatedData<TaskRecord> & { tasks?: TaskRecord[] };
    if (Array.isArray(obj.items)) return obj.items;
    if (Array.isArray(obj.tasks)) return obj.tasks;
  }
  return [];
}

/**
 * 右上角全局系统任务中心：
 * 实时汇聚全站排队/处理中与近期完成任务，支持 SSE + 3s 活跃轮询双保险、
 * 点击精准直达模块与子 Tab，以及任务新完成实时 Toast 提示。
 */
export const GlobalTaskCenter: React.FC = () => {
  const navigate = useNavigate();
  const { user } = useAuth();
  const [open, setOpen] = useState(false);
  const [tasks, setTasks] = useState<TaskRecord[]>([]);
  const [loading, setLoading] = useState(false);
  const [cancellingId, setCancellingId] = useState<string | null>(null);
  const [deletingId, setDeletingId] = useState<string | null>(null);
  const [unreadIds, setUnreadIds] = useState<Set<string>>(new Set());
  const [highlightIds, setHighlightIds] = useState<Set<string>>(new Set());
  const [toasts, setToasts] = useState<TaskToastItem[]>([]);
  const [nowMs, setNowMs] = useState(() => Date.now());

  const rootRef = useRef<HTMLDivElement | null>(null);
  const initializedRef = useRef(false);
  const prevStatusRef = useRef<Map<string, TaskStatus>>(new Map());
  const toastedTerminalRef = useRef<Set<string>>(new Set());

  useEscapeKey(open, () => setOpen(false));

  useEffect(() => {
    if (!open) return;
    const onMouseDown = (ev: MouseEvent) => {
      if (rootRef.current && !rootRef.current.contains(ev.target as Node)) setOpen(false);
    };
    document.addEventListener('mousedown', onMouseDown);
    return () => document.removeEventListener('mousedown', onMouseDown);
  }, [open]);

  const notifyTerminalTransition = useCallback((task: TaskRecord) => {
    const id = task.id || task.task_id;
    if (!id) return;
    const key = `${id}:${task.status}`;
    if (toastedTerminalRef.current.has(key)) return;
    toastedTerminalRef.current.add(key);

    const route = resolveTaskRoute(task);
    setUnreadIds((prev) => new Set(prev).add(id));
    setHighlightIds((prev) => new Set(prev).add(id));
    setToasts((prev) => [
      {
        id: `${key}:${Date.now()}`,
        taskId: id,
        status: task.status,
        moduleLabel: route.moduleLabel,
        title: task.title || `${route.moduleLabel} 异步任务`,
        route: route.path,
        detail: task.status === 'failed' ? task.error_message || task.message : task.stage || undefined,
      },
      ...prev.filter((x) => x.taskId !== id),
    ].slice(0, 2));
  }, []);

  const syncTaskSnapshots = useCallback(
    (nextList: TaskRecord[]) => {
      const sorted = [...nextList].sort((a, b) =>
        String(b.updated_at || b.created_at || '').localeCompare(String(a.updated_at || a.created_at || '')),
      );
      if (initializedRef.current) {
        for (const t of sorted) {
          const id = t.id || t.task_id;
          if (!id) continue;
          const prevSt = prevStatusRef.current.get(id);
          const becameTerminal = t.status === 'completed' || t.status === 'pending_review' || t.status === 'failed';
          if (prevSt && isActiveTask(prevSt) && becameTerminal) {
            notifyTerminalTransition(t);
          }
        }
      } else {
        initializedRef.current = true;
      }
      const nextMap = new Map<string, TaskStatus>();
      sorted.forEach((t) => {
        const id = t.id || t.task_id;
        if (id) nextMap.set(id, t.status);
      });
      prevStatusRef.current = nextMap;
      setTasks(sorted);
    },
    [notifyTerminalTransition],
  );

  const fetchTasks = useCallback(
    async (silent = false) => {
      if (!user || !getAuthToken()) return;
      if (!silent) setLoading(true);
      try {
        const res = await api.get<unknown>('/api/v1/tasks', { query: { page: 1, page_size: 20 } });
        syncTaskSnapshots(unwrapTasks(res));
      } catch {
        // 保持既有状态
      } finally {
        if (!silent) setLoading(false);
      }
    },
    [user, syncTaskSnapshots],
  );

  useEffect(() => {
    if (!user) {
      initializedRef.current = false;
      prevStatusRef.current.clear();
      toastedTerminalRef.current.clear();
      setTasks([]);
      setUnreadIds(new Set());
      setHighlightIds(new Set());
      setToasts([]);
      setOpen(false);
      return;
    }
    void fetchTasks();
  }, [user?.id, fetchTasks]);

  useActiveTaskPolling(tasks, () => fetchTasks(true), { intervalMs: 3000 });

  // 监听任意页面 POST/DELETE 任务接口即时派发的变更事件，实现提交 0ms 零延迟同步
  useEffect(() => {
    if (!user) return;
    return subscribeTasksChanged(() => {
      void fetchTasks(true);
    });
  }, [user?.id, fetchTasks]);

  useEffect(() => {
    if (!user) return;
    const client = subscribeWorkspaceEvents(
      (eventName, raw) => {
        if (eventName === 'points.updated') {
          notifyPointsChanged();
          return;
        }
        if (!eventName.startsWith('task.') || !raw || typeof raw !== 'object') return;
        const ev = raw as TaskProgressEvent;
        if (!ev.task_id) return;
        const prevSt = prevStatusRef.current.get(ev.task_id);
        let matchedTask: TaskRecord | null = null;
        setTasks((prev) => {
          const idx = prev.findIndex((t) => (t.id || t.task_id) === ev.task_id);
          if (idx === -1) return prev;
          const updated: TaskRecord = {
            ...prev[idx],
            ...mergeTaskTimingFromEvent(prev[idx], ev),
            status: ev.status,
            progress: ev.progress ?? prev[idx].progress,
            stage: ev.stage ?? prev[idx].stage,
            message: ev.message ?? prev[idx].message,
            error_message: ev.error_message ?? prev[idx].error_message,
            updated_at: ev.updated_at || new Date().toISOString(),
          };
          matchedTask = updated;
          const next = [...prev];
          next[idx] = updated;
          return next;
        });
        prevStatusRef.current.set(ev.task_id, ev.status);
        const becameTerminal =
          eventName === 'task.completed' ||
          eventName === 'task.failed' ||
          ev.status === 'pending_review';
        if (becameTerminal && (!prevSt || isActiveTask(prevSt))) {
          notifyTerminalTransition(
            matchedTask ?? {
              id: ev.task_id,
              task_id: ev.task_id,
              module: ev.module || 'system',
              status: ev.status,
              progress: ev.progress ?? 100,
              stage: ev.stage,
              message: ev.message,
              error_message: ev.error_message,
            },
          );
        }
        if (!matchedTask || eventName === 'task.created' || becameTerminal || eventName === 'task.cancelled') {
          void fetchTasks(true);
          notifyPointsChanged();
        }
      },
      { onOpen: () => void fetchTasks(true) },
    );
    return () => client.close();
  }, [user?.id, fetchTasks, notifyTerminalTransition]);

  const activeTasks = useMemo(() => tasks.filter((t) => isActiveTask(t.status)), [tasks]);
  const recentTasks = useMemo(() => tasks.filter((t) => !isActiveTask(t.status)), [tasks]);

  useEffect(() => {
    if (!open || activeTasks.length === 0) return;
    setNowMs(Date.now());
    const timer = window.setInterval(() => setNowMs(Date.now()), 1000);
    return () => window.clearInterval(timer);
  }, [open, activeTasks.length]);

  const handleToggle = () => {
    setOpen((prev) => {
      const next = !prev;
      if (next) {
        setUnreadIds(new Set());
        void fetchTasks(true);
      } else {
        setHighlightIds(new Set());
      }
      return next;
    });
  };

  const handleCancel = async (task: TaskRecord) => {
    const id = task.id || task.task_id;
    if (!id) return;
    setCancellingId(id);
    try {
      await api.post(`/api/v1/tasks/${encodeURIComponent(id)}/cancel`);
    } finally {
      setCancellingId(null);
      void fetchTasks(true);
    }
  };

  const handleDelete = async (task: TaskRecord) => {
    const id = task.id || task.task_id;
    if (!id) return;
    setDeletingId(id);
    try {
      await api.delete(`/api/v1/tasks/${encodeURIComponent(id)}?delete_asset=1`);
      setHighlightIds((prev) => { const n = new Set(prev); n.delete(id); return n; });
      setUnreadIds((prev) => { const n = new Set(prev); n.delete(id); return n; });
    } finally {
      setDeletingId(null);
      void fetchTasks(true);
    }
  };

  const handleNavigateTask = (task: TaskRecord) => {
    const route = resolveTaskRoute(task);
    setOpen(false);
    setHighlightIds(new Set());
    navigate(route.path);
  };

  if (!user) return null;

  const hasActive = activeTasks.length > 0;
  const unreadCount = unreadIds.size;
  const breakdown = useMemo(() => summarizeActiveTasks(activeTasks), [activeTasks]);
  const onlyQueued = hasActive && breakdown.generating === 0 && breakdown.queued > 0;
  const desktopLabel = hasActive
    ? onlyQueued
      ? `排队中 ${breakdown.queued}`
      : breakdown.queued > 0
        ? `生成中 ${breakdown.generating} · 排队 ${breakdown.queued}`
        : `生成中 ${breakdown.generating}`
    : '任务';

  return (
    <>
      <div ref={rootRef} className="relative">
        <button
          type="button"
          onClick={handleToggle}
          data-testid="global-task-center-btn"
          aria-expanded={open}
          aria-label="系统任务列表"
          title={hasActive ? `${breakdown.generating} 个生成中，${breakdown.queued} 个排队中` : '查看系统任务列表'}
          className={`relative inline-flex items-center gap-1.5 rounded-lg border px-2.5 py-1.5 text-xs font-medium transition-colors ${
            onlyQueued
              ? 'border-[var(--status-warn)] bg-[var(--status-warn-soft)] text-[var(--status-warn)]'
              : hasActive || open
                ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:border-[var(--border-strong)] hover:text-[var(--text-primary)]'
          }`}
        >
          {onlyQueued ? (
            <Clock className="h-3.5 w-3.5" />
          ) : hasActive ? (
            <Loader2 className="h-3.5 w-3.5 animate-spin" />
          ) : (
            <ListChecks className="h-3.5 w-3.5" />
          )}
          <span className="hidden xl:inline">{desktopLabel}</span>
          {hasActive && <span className="font-mono text-[11px] font-semibold xl:hidden">{activeTasks.length}</span>}
          {unreadCount > 0 && (
            <span className="absolute -right-1.5 -top-1.5 flex h-4 min-w-[16px] items-center justify-center rounded-full bg-[var(--status-ok)] px-1 font-mono text-[10px] font-bold text-[var(--accent-fg)]">
              {unreadCount > 9 ? '9+' : unreadCount}
            </span>
          )}
        </button>

        {open && (
          <GlobalTaskPanel
            activeTasks={activeTasks}
            recentTasks={recentTasks}
            highlightIds={highlightIds}
            loading={loading}
            cancellingId={cancellingId}
            deletingId={deletingId}
            nowMs={nowMs}
            onRefresh={() => void fetchTasks()}
            onCancelTask={(t) => void handleCancel(t)}
            onDeleteTask={(t) => handleDelete(t)}
            onNavigateTask={handleNavigateTask}
          />
        )}
      </div>

      <GlobalTaskToasts
        toasts={toasts}
        onNavigate={(toast) => {
          setToasts((prev) => prev.filter((x) => x.id !== toast.id));
          setUnreadIds((prev) => { const n = new Set(prev); n.delete(toast.taskId); return n; });
          navigate(toast.route);
        }}
        onDismiss={(id) => setToasts((prev) => prev.filter((x) => x.id !== id))}
      />
    </>
  );
};
