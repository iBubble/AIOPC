import React, { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState } from 'react';
import { api, getAuthToken, onUnauthorized, setAuthToken, subscribeAuthChanged, subscribePointsChanged } from '@/lib/api';
import type { AuthLoginResult, AuthUser, BootstrapData } from '@/types/api';

export type AuthModalTab = 'login' | 'register' | 'reset';
export type SmsScene = 'register' | 'reset_password';

const DEFAULT_BOOTSTRAP: BootstrapData = {
  brand_name: 'OPC工作站',
  brand_subtitle: '新媒体 Agent 智能工作台',
  copyright_text: '© 2026 OPC工作站 · 全模态 AI 创作平台',
  version: 'v1.0.0',
  compute_status: {
    online: true,
    label: '本地算力就绪',
    npu_count: 6,
    gateway_ok: true,
  },
};

export interface RegisterPayload {
  username: string;
  password: string;
  confirm_password?: string;
  nickname?: string;
  phone: string;
  sms_code: string;
}

export interface CaptchaVerifyPayload {
  captcha_id: string;
  captcha_code: string;
}

export interface SendSmsResult {
  sent: boolean;
  scene?: SmsScene;
  phone_masked?: string;
  cooldown_seconds?: number;
  expires_in?: number;
}

export interface ResetPasswordPayload {
  phone: string;
  sms_code: string;
  new_password: string;
  confirm_password: string;
}

export interface ResetPasswordResult {
  password_reset: boolean;
  phone_masked?: string;
  username?: string;
  session_version?: number;
  message?: string;
}

interface AuthContextValue {
  bootstrap: BootstrapData;
  bootstrapLoaded: boolean;
  user: AuthUser | null;
  loadingUser: boolean;
  authModalOpen: boolean;
  authModalTab: AuthModalTab;
  openAuthModal: (tab?: AuthModalTab) => void;
  closeAuthModal: () => void;
  login: (username: string, password: string) => Promise<AuthUser>;
  register: (payload: RegisterPayload) => Promise<AuthUser>;
  sendSmsCode: (phone: string, scene: SmsScene, captcha: CaptchaVerifyPayload) => Promise<SendSmsResult>;
  sendRegisterSmsCode: (phone: string, captcha: CaptchaVerifyPayload) => Promise<SendSmsResult>;
  resetPasswordBySms: (payload: ResetPasswordPayload) => Promise<ResetPasswordResult>;
  logout: () => Promise<void>;
  refreshBootstrap: () => Promise<void>;
  refreshMe: () => Promise<void>;
}

const AuthContext = createContext<AuthContextValue | null>(null);

/**
 * 全局引导配置与身份认证上下文
 * 自动对接 /api/v1/public/bootstrap 与 /api/v1/auth/me
 */
export const AuthProvider: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const [bootstrap, setBootstrap] = useState<BootstrapData>(DEFAULT_BOOTSTRAP);
  const [bootstrapLoaded, setBootstrapLoaded] = useState(false);
  const [user, setUser] = useState<AuthUser | null>(null);
  const [loadingUser, setLoadingUser] = useState(Boolean(getAuthToken()));
  const [authModalOpen, setAuthModalOpen] = useState(false);
  const [authModalTab, setAuthModalTab] = useState<AuthModalTab>('login');

  const refreshBootstrap = useCallback(async () => {
    try {
      const data = await api.get<Partial<BootstrapData>>('/api/v1/public/bootstrap', { skipAuth: true });
      setBootstrap((prev) => ({
        ...prev,
        ...data,
        compute_status: {
          ...prev.compute_status,
          ...(data.compute_status ?? {}),
          online: data.compute_status?.online ?? prev.compute_status?.online ?? true,
        },
      }));
    } catch {
      // 后端离线或未启动时优雅保留默认品牌配置
    } finally {
      setBootstrapLoaded(true);
    }
  }, []);

  const refreshMe = useCallback(async () => {
    if (!getAuthToken()) {
      setUser(null);
      setLoadingUser(false);
      return;
    }
    setLoadingUser(true);
    try {
      const me = await api.get<AuthUser>('/api/v1/auth/me');
      setUser(me);
    } catch {
      setUser(null);
    } finally {
      setLoadingUser(false);
    }
  }, []);

  const refreshMeSilent = useCallback(async () => {
    if (!getAuthToken()) return;
    try {
      const me = await api.get<AuthUser>('/api/v1/auth/me');
      setUser(me);
    } catch {
      // 静默刷新失败时保留现有登录状态
    }
  }, []);

  const pointsTimerRef = useRef<number | null>(null);

  useEffect(() => {
    const name = bootstrap.brand_name?.trim() || 'OPC工作站';
    const sub = bootstrap.brand_subtitle?.trim();
    document.title = sub ? `${name} · ${sub}` : name;
  }, [bootstrap.brand_name, bootstrap.brand_subtitle]);

  useEffect(() => {
    void refreshBootstrap();
    void refreshMe();
    const unsubUnauth = onUnauthorized(() => {
      setAuthToken(null);
      setUser(null);
    });
    const unsubStorage = subscribeAuthChanged(({ hasToken }) => {
      if (!hasToken) {
        setUser(null);
      }
    });
    const unsubPoints = subscribePointsChanged(() => {
      if (pointsTimerRef.current !== null) {
        window.clearTimeout(pointsTimerRef.current);
      }
      pointsTimerRef.current = window.setTimeout(() => {
        pointsTimerRef.current = null;
        void refreshMeSilent();
      }, 300);
    });
    return () => {
      unsubUnauth();
      unsubStorage();
      unsubPoints();
      if (pointsTimerRef.current !== null) {
        window.clearTimeout(pointsTimerRef.current);
      }
    };
  }, [refreshBootstrap, refreshMe, refreshMeSilent]);

  const login = useCallback(async (username: string, password: string): Promise<AuthUser> => {
    const res = await api.post<AuthLoginResult>(
      '/api/v1/auth/login',
      { username, password },
      { skipAuth: true },
    );
    const token = res.token || res.access_token || '';
    if (token) setAuthToken(token);
    setUser(res.user);
    setAuthModalOpen(false);
    return res.user;
  }, []);

  const register = useCallback(async (payload: RegisterPayload): Promise<AuthUser> => {
    const res = await api.post<AuthLoginResult>('/api/v1/auth/register', payload, { skipAuth: true });
    const token = res.token || res.access_token || '';
    if (token) setAuthToken(token);
    setUser(res.user);
    setAuthModalOpen(false);
    return res.user;
  }, []);

  const sendSmsCode = useCallback(
    async (phone: string, scene: SmsScene, captcha: CaptchaVerifyPayload): Promise<SendSmsResult> => {
      return api.post<SendSmsResult>(
        '/api/v1/auth/sms/send',
        {
          phone: phone.trim(),
          scene,
          captcha_id: captcha.captcha_id,
          captcha_code: captcha.captcha_code,
        },
        { skipAuth: true },
      );
    },
    [],
  );

  const sendRegisterSmsCode = useCallback(
    async (phone: string, captcha: CaptchaVerifyPayload): Promise<SendSmsResult> => {
      return sendSmsCode(phone, 'register', captcha);
    },
    [sendSmsCode],
  );

  const resetPasswordBySms = useCallback(async (payload: ResetPasswordPayload): Promise<ResetPasswordResult> => {
    return api.post<ResetPasswordResult>('/api/v1/auth/password/reset', payload, { skipAuth: true });
  }, []);

  const logout = useCallback(async () => {
    try {
      await api.post('/api/v1/auth/logout');
    } catch {
      // 即使网络异常也确保清理本地会话
    } finally {
      setAuthToken(null);
      setUser(null);
    }
  }, []);

  const openAuthModal = useCallback((tab: AuthModalTab = 'login') => {
    setAuthModalTab(tab);
    setAuthModalOpen(true);
  }, []);

  const closeAuthModal = useCallback(() => setAuthModalOpen(false), []);

  const value = useMemo<AuthContextValue>(
    () => ({
      bootstrap,
      bootstrapLoaded,
      user,
      loadingUser,
      authModalOpen,
      authModalTab,
      openAuthModal,
      closeAuthModal,
      login,
      register,
      sendSmsCode,
      sendRegisterSmsCode,
      resetPasswordBySms,
      logout,
      refreshBootstrap,
      refreshMe,
    }),
    [
      bootstrap,
      bootstrapLoaded,
      user,
      loadingUser,
      authModalOpen,
      authModalTab,
      openAuthModal,
      closeAuthModal,
      login,
      register,
      sendSmsCode,
      sendRegisterSmsCode,
      resetPasswordBySms,
      logout,
      refreshBootstrap,
      refreshMe,
    ],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
};

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) {
    throw new Error('useAuth 必须在 AuthProvider 内部使用');
  }
  return ctx;
}
