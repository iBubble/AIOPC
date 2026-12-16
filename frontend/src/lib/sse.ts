import { getAuthToken } from './api';
import type { SseEventType } from '@/types/api';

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
 * 带指数退避断线重连的 SSE（Server-Sent Events）订阅客户端
 * 支持通过 Query ?token=<JWT> 传递鉴权令牌，兼容 EventSource 规范
 */
export class SseClient {
  private readonly options: SseClientOptions;
  private source: EventSource | null = null;
  private retryTimer: number | null = null;
  private retries = 0;
  private closed = false;

  constructor(options: SseClientOptions) {
    this.options = options;
  }

  public connect(): void {
    this.closed = false;
    this.clearTimer();
    this.closeSource();

    const token = getAuthToken();
    const sep = this.options.url.includes('?') ? '&' : '?';
    const targetUrl = token
      ? `${this.options.url}${sep}token=${encodeURIComponent(token)}`
      : this.options.url;

    const es = new EventSource(targetUrl);
    this.source = es;

    es.onopen = () => {
      this.retries = 0;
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
      this.options.onError?.(err);
      this.closeSource();
      if (!this.closed) {
        this.scheduleReconnect();
      }
    };
  }

  public close(): void {
    this.closed = true;
    this.clearTimer();
    this.closeSource();
  }

  private scheduleReconnect(): void {
    const maxRetries = this.options.maxRetries ?? Number.POSITIVE_INFINITY;
    if (this.retries >= maxRetries) return;

    const base = this.options.initialRetryMs ?? 1500;
    const cap = this.options.maxRetryMs ?? 30000;
    const delay = Math.min(cap, base * Math.pow(2, this.retries));
    this.retries += 1;

    this.retryTimer = window.setTimeout(() => {
      if (!this.closed) {
        this.connect();
      }
    }, delay);
  }

  private closeSource(): void {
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

export function subscribeWorkspaceEvents(
  onMessage: (eventName: string, data: unknown) => void,
): SseClient {
  const client = new SseClient({
    url: '/api/v1/events/stream',
    onMessage,
  });
  client.connect();
  return client;
}

export function subscribeTaskEvents(
  taskId: string,
  onMessage: (eventName: string, data: unknown) => void,
): SseClient {
  const client = new SseClient({
    url: `/api/v1/tasks/${encodeURIComponent(taskId)}/stream`,
    onMessage,
  });
  client.connect();
  return client;
}
