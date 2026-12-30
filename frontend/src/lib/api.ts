import type { ApiEnvelope } from '@/types/api';

const TOKEN_STORAGE_KEY = 'opc-auth-token';

/** 全局认证状态变更事件名，供 SseClient 与各模块感知登录/登出/Token 刷新 */
export const AUTH_CHANGED_EVENT = 'opc:auth-changed';

/** 全局异步任务变更事件名，供右上角 GlobalTaskCenter 在任意 POST 提交后 0ms 立即同步 */
export const TASKS_CHANGED_EVENT = 'opc:tasks-changed';

/** 全局积分不足拦截事件（HTTP 402 / code=40201） */
export const POINTS_INSUFFICIENT_EVENT = 'opc:points-insufficient';

/** 全局积分余额变动事件，供 AuthContext 无感刷新顶栏余额 */
export const POINTS_CHANGED_EVENT = 'opc:points-changed';

export interface InsufficientPointsDetail {
  message: string;
  required_points?: number;
  current_balance?: number;
  shortfall?: number;
  pricing_key?: string;
  quantity?: number;
}

export function notifyPointsInsufficient(detail: InsufficientPointsDetail): void {
  try {
    window.dispatchEvent(new CustomEvent<InsufficientPointsDetail>(POINTS_INSUFFICIENT_EVENT, { detail }));
  } catch {
    // 非浏览器环境静默忽略
  }
}

export function subscribePointsInsufficient(
  listener: (detail: InsufficientPointsDetail) => void,
): () => void {
  const handler = (ev: Event) => {
    const detail = (ev as CustomEvent<InsufficientPointsDetail>).detail;
    if (detail) listener(detail);
  };
  window.addEventListener(POINTS_INSUFFICIENT_EVENT, handler);
  return () => window.removeEventListener(POINTS_INSUFFICIENT_EVENT, handler);
}

export function notifyPointsChanged(): void {
  try {
    window.dispatchEvent(new CustomEvent(POINTS_CHANGED_EVENT));
  } catch {
    // 非浏览器环境静默忽略
  }
}

export function subscribePointsChanged(listener: () => void): () => void {
  const handler = () => listener();
  window.addEventListener(POINTS_CHANGED_EVENT, handler);
  return () => window.removeEventListener(POINTS_CHANGED_EVENT, handler);
}

export function notifyTasksChanged(): void {
  try {
    window.dispatchEvent(new CustomEvent(TASKS_CHANGED_EVENT));
  } catch {
    // 非浏览器环境静默忽略
  }
}

export function subscribeTasksChanged(listener: () => void): () => void {
  const handler = () => listener();
  window.addEventListener(TASKS_CHANGED_EVENT, handler);
  return () => window.removeEventListener(TASKS_CHANGED_EVENT, handler);
}

export interface AuthChangedDetail {
  hasToken: boolean;
  token: string | null;
}

export function subscribeAuthChanged(
  listener: (detail: AuthChangedDetail) => void,
): () => void {
  const onCustom = (ev: Event) => {
    const detail = (ev as CustomEvent<AuthChangedDetail>).detail;
    if (detail) {
      listener(detail);
    } else {
      const token = getAuthToken();
      listener({ hasToken: Boolean(token), token });
    }
  };
  const onStorage = (ev: StorageEvent) => {
    if (ev.key === TOKEN_STORAGE_KEY) {
      const token = ev.newValue || null;
      listener({ hasToken: Boolean(token), token });
    }
  };
  window.addEventListener(AUTH_CHANGED_EVENT, onCustom);
  window.addEventListener('storage', onStorage);
  return () => {
    window.removeEventListener(AUTH_CHANGED_EVENT, onCustom);
    window.removeEventListener('storage', onStorage);
  };
}

/** 统一业务错误类，封装 HTTP 状态码与业务错误码 */
export class ApiError extends Error {
  public readonly code: number;
  public readonly status: number;
  public readonly details?: unknown;

  constructor(message: string, code: number, status: number, details?: unknown) {
    super(message);
    this.name = 'ApiError';
    this.code = code;
    this.status = status;
    this.details = details;
  }
}

type UnauthorizedListener = () => void;
const unauthorizedListeners = new Set<UnauthorizedListener>();

export function onUnauthorized(listener: UnauthorizedListener): () => void {
  unauthorizedListeners.add(listener);
  return () => {
    unauthorizedListeners.delete(listener);
  };
}

export function getAuthToken(): string | null {
  try {
    return window.localStorage.getItem(TOKEN_STORAGE_KEY);
  } catch {
    return null;
  }
}

export function setAuthToken(token: string | null): void {
  const normalized = token && token.trim() ? token.trim() : null;
  const prev = getAuthToken();
  try {
    if (normalized) {
      window.localStorage.setItem(TOKEN_STORAGE_KEY, normalized);
    } else {
      window.localStorage.removeItem(TOKEN_STORAGE_KEY);
    }
  } catch {
    // 隐私模式无法写入存储时静默降级
  }
  if (prev !== normalized || normalized !== null) {
    try {
      window.dispatchEvent(
        new CustomEvent<AuthChangedDetail>(AUTH_CHANGED_EVENT, {
          detail: { hasToken: Boolean(normalized), token: normalized },
        }),
      );
    } catch {
      // 非浏览器环境静默忽略
    }
  }
}

export interface RequestOptions extends Omit<RequestInit, 'body'> {
  body?: unknown;
  query?: Record<string, string | number | boolean | undefined | null>;
  skipAuth?: boolean;
}

function buildUrl(path: string, query?: RequestOptions['query']): string {
  const base = path.startsWith('http') ? path : path.startsWith('/') ? path : `/${path}`;
  if (!query) return base;
  const params = new URLSearchParams();
  Object.entries(query).forEach(([k, v]) => {
    if (v !== undefined && v !== null && v !== '') {
      params.set(k, String(v));
    }
  });
  const qs = params.toString();
  return qs ? `${base}${base.includes('?') ? '&' : '?'}${qs}` : base;
}

/** 统一 Fetch 封装：自动附加 JWT、解析 {code, data, message} */
export async function apiRequest<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const { body, query, skipAuth, headers: customHeaders, ...rest } = options;
  const headers = new Headers(customHeaders);

  const token = skipAuth ? null : getAuthToken();
  if (token && !headers.has('Authorization')) {
    headers.set('Authorization', `Bearer ${token}`);
  }

  let finalBody: BodyInit | undefined;
  if (body instanceof FormData || body instanceof Blob || body instanceof ArrayBuffer || typeof body === 'string') {
    finalBody = body;
  } else if (body !== undefined) {
    if (!headers.has('Content-Type')) {
      headers.set('Content-Type', 'application/json');
    }
    finalBody = JSON.stringify(body);
  }

  const response = await fetch(buildUrl(path, query), {
    ...rest,
    headers,
    body: finalBody,
  });

  if (response.status === 401 && !skipAuth) {
    unauthorizedListeners.forEach((fn) => fn());
  }

  const contentType = response.headers.get('content-type') || '';
  if (!contentType.includes('application/json')) {
    if (!response.ok) {
      throw new ApiError(`请求失败（HTTP ${response.status}）`, response.status, response.status);
    }
    return (await response.text()) as unknown as T;
  }

  const payload = (await response.json()) as ApiEnvelope<T>;
  if (!response.ok || (typeof payload.code === 'number' && payload.code !== 0)) {
    if (payload.code === 40201 || response.status === 402) {
      const dataObj =
        payload.data && typeof payload.data === 'object' ? (payload.data as Record<string, unknown>) : {};
      notifyPointsInsufficient({
        message: payload.message || '当前账号积分不足，请先充值或兑换会员卡密',
        required_points: typeof dataObj.required_points === 'number' ? dataObj.required_points : undefined,
        current_balance: typeof dataObj.current_balance === 'number' ? dataObj.current_balance : undefined,
        shortfall: typeof dataObj.shortfall === 'number' ? dataObj.shortfall : undefined,
        pricing_key: typeof dataObj.pricing_key === 'string' ? dataObj.pricing_key : undefined,
        quantity: typeof dataObj.quantity === 'number' ? dataObj.quantity : undefined,
      });
    }
    throw new ApiError(
      payload.message || `服务返回异常（HTTP ${response.status}）`,
      payload.code ?? response.status,
      response.status,
      payload.data,
    );
  }

  const method = String(rest.method ?? 'GET').toUpperCase();
  if (method === 'POST' || method === 'DELETE') {
    const dataObj = payload.data && typeof payload.data === 'object' ? (payload.data as Record<string, unknown>) : null;
    const hasTaskHint =
      Boolean(dataObj && (dataObj.task_id || dataObj.task || dataObj.project_id)) ||
      /\/(tasks|generate|submit|upscale|render|edit|from-video|decompose|cancel|retry)/i.test(path);
    if (hasTaskHint) {
      notifyTasksChanged();
    }
    if (method === 'POST' && !skipAuth) {
      notifyPointsChanged();
    }
  }

  return payload.data;
}

export const api = {
  get: <T>(path: string, options?: RequestOptions) => apiRequest<T>(path, { ...options, method: 'GET' }),
  post: <T>(path: string, body?: unknown, options?: RequestOptions) =>
    apiRequest<T>(path, { ...options, method: 'POST', body }),
  put: <T>(path: string, body?: unknown, options?: RequestOptions) =>
    apiRequest<T>(path, { ...options, method: 'PUT', body }),
  patch: <T>(path: string, body?: unknown, options?: RequestOptions) =>
    apiRequest<T>(path, { ...options, method: 'PATCH', body }),
  delete: <T>(path: string, options?: RequestOptions) => apiRequest<T>(path, { ...options, method: 'DELETE' }),
};
