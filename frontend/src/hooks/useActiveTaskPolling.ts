import { useEffect, useRef, useState } from 'react';
import { useAuth } from '@/contexts/AuthContext';
import { getAuthToken } from '@/lib/api';
import { isSseOnline, subscribeSseStatus } from '@/lib/sse';

const ACTIVE_STATUS_SET = new Set([
  'queued',
  'running',
  'segmented',
  'processing',
  'analyzing',
  'rendering',
  'pending',
]);

export type ActivePollCandidate = {
  status?: string | null;
  checkpoint?: { auto_resume_pending?: boolean } | null;
  result_payload?: Record<string, unknown> | null;
};

/** 判断任务状态是否属于活跃执行中状态（含等待服务器重启自动恢复的中断任务） */
export function isActiveTaskStatus(status?: string | null): boolean {
  if (!status) return false;
  return ACTIVE_STATUS_SET.has(status.toLowerCase());
}

/** 判断任务/项目集合中是否存在任何活跃或待自动恢复任务 */
export function hasActiveTask(
  items: ReadonlyArray<ActivePollCandidate> | null | undefined,
): boolean {
  if (!items || items.length === 0) return false;
  return items.some((item) => {
    if (isActiveTaskStatus(item?.status)) return true;
    if (item?.status === 'failed') {
      return Boolean(item?.checkpoint?.auto_resume_pending || item?.result_payload?.auto_resume_pending === true);
    }
    return false;
  });
}

export interface ActiveTaskPollingOptions {
  /** 轮询间隔（毫秒），默认 2000ms */
  intervalMs?: number;
  /** SSE 在线时的低频兜底轮询间隔（毫秒），默认 20000ms */
  sseFallbackIntervalMs?: number;
  /** 额外开关，默认 true */
  enabled?: boolean;
}

/**
 * 通用活跃任务双保险轮询 Hook：
 * 只要存在 queued / running / segmented 活跃任务（且已登录、页面可见），
 * SSE 离线时按 intervalMs（默认 2s）高频刷新；SSE 在线时自动降频至 20s 兜底轮询。
 */
export function useActiveTaskPolling(
  source: boolean | ReadonlyArray<ActivePollCandidate>,
  onRefresh: () => void | Promise<unknown>,
  options: ActiveTaskPollingOptions = {},
): void {
  const { user } = useAuth();
  const { intervalMs = 2000, sseFallbackIntervalMs = 20000, enabled = true } = options;
  const hasActive = typeof source === 'boolean' ? source : hasActiveTask(source);
  const isAuthed = Boolean(user?.id) || Boolean(getAuthToken());
  const [sseOnline, setSseOnline] = useState<boolean>(() => isSseOnline());
  const effectiveIntervalMs = sseOnline
    ? Math.max(intervalMs, sseFallbackIntervalMs)
    : Math.max(500, intervalMs);

  const refreshRef = useRef(onRefresh);
  refreshRef.current = onRefresh;
  const inFlightRef = useRef(false);

  useEffect(() => subscribeSseStatus(setSseOnline), []);

  useEffect(() => {
    if (!enabled || !hasActive || !isAuthed) return;

    const tick = () => {
      if (typeof document !== 'undefined' && document.visibilityState === 'hidden') return;
      if (!getAuthToken() || inFlightRef.current) return;
      inFlightRef.current = true;
      Promise.resolve(refreshRef.current())
        .catch(() => undefined)
        .finally(() => {
          inFlightRef.current = false;
        });
    };

    const timer = window.setInterval(tick, effectiveIntervalMs);
    const onVisible = () => {
      if (document.visibilityState === 'visible') tick();
    };
    document.addEventListener('visibilitychange', onVisible);

    return () => {
      window.clearInterval(timer);
      document.removeEventListener('visibilitychange', onVisible);
    };
  }, [enabled, hasActive, isAuthed, effectiveIntervalMs]);
}

export interface AuthRefreshOptions {
  /** 是否在组件首次挂载时也执行一次，默认 false（仅响应后续登录/切换账号） */
  runOnMount?: boolean;
  /** 是否要求已登录后才执行，默认 true */
  requireAuth?: boolean;
}

/**
 * 登录态刷新 Hook：
 * 监听当前登录用户 ID 变化；当用户在当前页完成登录或切换账号时，
 * 立即自动拉取当前页的真实数据（历史任务、素材、会话、配置等）。
 */
export function useAuthRefresh(
  onRefresh: () => void | Promise<unknown>,
  options: AuthRefreshOptions = {},
): void {
  const { user } = useAuth();
  const { runOnMount = false, requireAuth = true } = options;
  const userId = user?.id ?? null;

  const refreshRef = useRef(onRefresh);
  refreshRef.current = onRefresh;
  const mountedRef = useRef(false);
  const prevUserIdRef = useRef<string | null>(userId);

  useEffect(() => {
    const prevId = prevUserIdRef.current;
    prevUserIdRef.current = userId;

    if (!mountedRef.current) {
      mountedRef.current = true;
      if (runOnMount && (!requireAuth || Boolean(userId))) {
        void Promise.resolve(refreshRef.current()).catch(() => undefined);
      }
      return;
    }

    if (userId !== prevId && (!requireAuth || Boolean(userId))) {
      void Promise.resolve(refreshRef.current()).catch(() => undefined);
    }
  }, [userId, runOnMount, requireAuth]);
}
