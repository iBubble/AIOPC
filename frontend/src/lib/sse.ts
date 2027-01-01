import { getAuthToken, subscribeAuthChanged } from './api';
import type { SseEventType } from '@/types/api';

const SSE_STATUS_EVENT = 'opc:sse-status-changed';
const onlineClients = new Set<object>();

function setClientOnline(client: object, online: boolean): void {
  const wasOnline = onlineClients.size > 0;
  if (online) onlineClients.add(client);
  else onlineClients.delete(client);
  const nowOnline = onlineClients.size > 0;
  if (wasOnline !== nowOnline && typeof window !== 'undefined') {
    window.dispatchEvent(new CustomEvent<{ online: boolean }>(SSE_STATUS_EVENT, { detail: { online: nowOnline } }));
  }
}

/** 查询当前全局是否至少存在一条已建连成功的 SSE 长连接 */
export function isSseOnline(): boolean {
  return onlineClients.size > 0;
}

/** 订阅全局 SSE 在线状态变更，供轮询 Hook 动态降频使用 */
export function subscribeSseStatus(listener: (online: boolean) => void): () => void {
  if (typeof window === 'undefined') return () => undefined;
  const handler = (ev: Event) => {
    const detail = (ev as CustomEvent<{ online?: boolean }>).detail;
    listener(typeof detail?.online === 'boolean' ? detail.online : isSseOnline());
  };
  window.addEventListener(SSE_STATUS_EVENT, handler);
  return () => window.removeEventListener(SSE_STATUS_EVENT, handler);
}

export interface SseClientOptions {
  /** 订阅路径，如 /api/v1/events/stream 或 /api/v1/tasks/{id}/stream */
  url: string;
  /** 关注的事件类型列表 */
  events?: SseEventType[];
  /** 初始重连间隔（毫秒），默认 1500ms */
  initialRetryMs?: number;
  /** 最大重连间隔（毫秒），默认 30000ms */
  maxRetryMs?: number;
  /** 最大重连次数，默认无限重连 */
  maxRetries?: number;
  /** 是否要求已登录（持有 Token）才建立连接，默认 true */
  requireAuth?: boolean;
  onOpen?: () => void;
  onMessage?: (eventName: string, data: unknown) => void;
  onError?: (err: Event) => void;
}

const DEFAULT_EVENTS: SseEventType[] = [
  'task.created',
  'task.progress',
  'task.completed',
  'task.failed',
  'task.cancelled',
  'system.telemetry',
  'chat.delta',
  'kf.message',
];

/**
 * 带认证感知、页面恢复快连与指数退避重连的 SSE（Server-Sent Events）客户端
 */
export class SseClient {
  private readonly options: SseClientOptions;
  private source: EventSource | null = null;
  private retryTimer: number | null = null;
  private retries = 0;
  private closed = false;
  private unsubAuth: (() => void) | null = null;
  private boundRecover: (() => void) | null = null;

  constructor(options: SseClientOptions) {
    this.options = options;
  }

  public connect(): void {
    this.closed = false;
    this.attachLifecycleListeners();
    this.openNow();
  }

  public reconnectNow(): void {
    if (this.closed) return;
    this.retries = 0;
    this.openNow();
  }

  public close(): void {
    this.closed = true;
    this.detachLifecycleListeners();
    this.clearTimer();
    this.closeSource();
  }

  private openNow(): void {
    if (this.closed) return;
    this.clearTimer();
    this.closeSource();

    const requireAuth = this.options.requireAuth ?? true;
    const token = getAuthToken();
    if (requireAuth && !token) {
      // 未登录时不发起必然 401 的无效连接，静默等待 opc:auth-changed 事件触发建连
      return;
    }

    const sep = this.options.url.includes('?') ? '&' : '?';
    const targetUrl = token
      ? `${this.options.url}${sep}token=${encodeURIComponent(token)}`
      : this.options.url;

    const es = new EventSource(targetUrl);
    this.source = es;

    es.onopen = () => {
      if (this.closed || this.source !== es) return;
      this.retries = 0;
      setClientOnline(this, true);
      this.options.onOpen?.();
    };

    const handleEvent = (eventName: string) => (ev: MessageEvent) => {
      if (!ev.data) return;
      try {
        const parsed: unknown = JSON.parse(ev.data);
        this.options.onMessage?.(eventName, parsed);
      } catch {
        this.options.onMessage?.(eventName, ev.data);
      }
    };

    es.onmessage = handleEvent('message');
    const eventNames = this.options.events ?? DEFAULT_EVENTS;
    eventNames.forEach((evt) => {
      es.addEventListener(evt, handleEvent(evt) as EventListener);
    });

    es.onerror = (err) => {
      if (this.source !== es) return;
      this.options.onError?.(err);
      this.closeSource();
      const requireToken = this.options.requireAuth ?? true;
      if (!this.closed && (!requireToken || Boolean(getAuthToken()))) {
        this.scheduleReconnect();
      }
    };
  }

  private attachLifecycleListeners(): void {
    if (!this.unsubAuth) {
      this.unsubAuth = subscribeAuthChanged(({ hasToken }) => {
        if (this.closed) return;
        this.clearTimer();
        this.retries = 0;
        if (hasToken) {
          this.openNow();
        } else if (this.options.requireAuth ?? true) {
          this.closeSource();
        }
      });
    }
    if (!this.boundRecover && typeof window !== 'undefined') {
      this.boundRecover = () => {
        if (this.closed || document.visibilityState === 'hidden') return;
        if ((this.options.requireAuth ?? true) && !getAuthToken()) return;
        if (!this.source || this.source.readyState === EventSource.CLOSED) {
          this.retries = 0;
          this.openNow();
        }
      };
      document.addEventListener('visibilitychange', this.boundRecover);
      window.addEventListener('online', this.boundRecover);
    }
  }

  private detachLifecycleListeners(): void {
    if (this.unsubAuth) {
      this.unsubAuth();
      this.unsubAuth = null;
    }
    if (this.boundRecover && typeof window !== 'undefined') {
      document.removeEventListener('visibilitychange', this.boundRecover);
      window.removeEventListener('online', this.boundRecover);
      this.boundRecover = null;
    }
  }

  private scheduleReconnect(): void {
    const maxRetries = this.options.maxRetries ?? Number.POSITIVE_INFINITY;
    if (this.retries >= maxRetries) return;
    const base = this.options.initialRetryMs ?? 1500;
    const cap = this.options.maxRetryMs ?? 30000;
    const delay = Math.min(cap, base * Math.pow(2, this.retries));
    this.retries += 1;
    this.retryTimer = window.setTimeout(() => {
      if (!this.closed) this.openNow();
    }, delay);
  }

  private closeSource(): void {
    setClientOnline(this, false);
    if (this.source) {
      this.source.close();
      this.source = null;
    }
  }

  private clearTimer(): void {
    if (this.retryTimer !== null) {
      window.clearTimeout(this.retryTimer);
      this.retryTimer = null;
    }
  }
}

export interface SubscribeHelperOptions {
  onOpen?: () => void;
  onError?: (err: Event) => void;
  events?: SseEventType[];
}

export function subscribeWorkspaceEvents(
  onMessage: (eventName: string, data: unknown) => void,
  options?: SubscribeHelperOptions,
): SseClient {
  const client = new SseClient({
    url: '/api/v1/events/stream',
    onMessage,
    onOpen: options?.onOpen,
    onError: options?.onError,
    events: options?.events,
  });
  client.connect();
  return client;
}

export function subscribeTaskEvents(
  taskId: string,
  onMessage: (eventName: string, data: unknown) => void,
  options?: SubscribeHelperOptions,
): SseClient {
  const client = new SseClient({
    url: `/api/v1/tasks/${encodeURIComponent(taskId)}/stream`,
    onMessage,
    onOpen: options?.onOpen,
    onError: options?.onError,
    events: options?.events,
  });
  client.connect();
  return client;
}
