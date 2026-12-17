import React, { useCallback, useEffect, useState } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import {
  AlertCircle,
  CheckCircle2,
  ExternalLink,
  Headphones,
  MessageCircle,
  QrCode,
  RefreshCw,
  Settings,
  Smartphone,
} from 'lucide-react';
import { useAuth } from '@/contexts/AuthContext';
import { api } from '@/lib/api';
import type { WechatBindQrData } from './types';

export const WechatBindTab: React.FC = () => {
  const { user, refreshMe, openAuthModal } = useAuth();
  const [searchParams] = useSearchParams();
  const [qrData, setQrData] = useState<WechatBindQrData>({});
  const [loadingQr, setLoadingQr] = useState(false);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [authCode, setAuthCode] = useState(() => searchParams.get('code') || '');
  const [callbackState, setCallbackState] = useState(() => searchParams.get('wechat_bind_state') || searchParams.get('state') || '');
  const [binding, setBinding] = useState(false);
  const [feedback, setFeedback] = useState<{ ok: boolean; text: string } | null>(null);

  const loadQr = useCallback(async () => {
    if (!user) {
      setQrData({});
      setLoadError(null);
      setLoadingQr(false);
      return;
    }
    setLoadingQr(true);
    setLoadError(null);
    try {
      const res = await api.get<WechatBindQrData>('/api/v1/member/wechat-bind-qr');
      if (res && typeof res === 'object') {
        setQrData(res);
      } else {
        setQrData({});
      }
    } catch (err) {
      setQrData({});
      setLoadError(err instanceof Error ? err.message : '获取微信扫码绑定配置失败，请重试。');
    } finally {
      setLoadingQr(false);
    }
  }, [user]);

  useEffect(() => {
    void loadQr();
  }, [loadQr]);

  useEffect(() => {
    const urlCode = searchParams.get('code');
    const urlState = searchParams.get('wechat_bind_state') || searchParams.get('state');
    if (urlCode) setAuthCode(urlCode);
    if (urlState) setCallbackState(urlState);
  }, [searchParams]);

  const activeState = callbackState || qrData.state || '';
  const isConfigured = Boolean(qrData.configured && qrData.qr_url);

  const handleBindSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!user) return openAuthModal('login');
    const code = authCode.trim();
    if (!activeState) {
      return setFeedback({ ok: false, text: '尚未获取有效的服务端绑定会话 state，请先刷新授权状态。' });
    }
    if (!code) {
      return setFeedback({ ok: false, text: '请输入微信开放平台扫码授权回调返回的 OAuth code。' });
    }
    setBinding(true);
    setFeedback(null);
    try {
      const res = await api.post<{ wechat_nickname?: string; wechat_openid?: string; bound?: boolean }>(
        '/api/v1/member/wechat-bind',
        { state: activeState, code },
      );
      setQrData((prev) => ({
        ...prev,
        bound: res?.bound ?? true,
        wechat_nickname: res?.wechat_nickname || prev.wechat_nickname || '已认证微信用户',
        wechat_openid: res?.wechat_openid || prev.wechat_openid,
      }));
      setAuthCode('');
      setCallbackState('');
      await refreshMe();
      setFeedback({ ok: true, text: '微信号绑定成功，可用于微信快捷登录与任务完成推送。' });
    } catch (err) {
      setFeedback({ ok: false, text: err instanceof Error ? err.message : '微信绑定校验失败，请刷新授权会话重试。' });
    } finally {
      setBinding(false);
    }
  };

  return (
    <div className="grid grid-cols-1 gap-5 lg:grid-cols-12">
      {/* 微信开放平台网页扫码绑定 */}
      <section className="studio-card space-y-4 rounded-2xl p-5 lg:col-span-7">
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--border-subtle)] pb-3">
          <div>
            <h2 className="inline-flex items-center gap-1.5 text-sm font-semibold text-[var(--text-primary)]">
              <QrCode className="h-4 w-4 text-[var(--status-ok)]" />
              <span>微信开放平台网页扫码绑定</span>
            </h2>
            <p className="mt-0.5 text-xs text-[var(--text-secondary)]">
              绑定后支持微信扫码免密登录、长视频与高清任务完成实时通知。
            </p>
          </div>
          <span
            className={`inline-flex items-center gap-1 rounded-full px-2.5 py-0.5 text-[11px] font-medium ${
              qrData.bound
                ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]'
                : 'bg-[var(--bg-elevated)] text-[var(--text-muted)]'
            }`}
          >
            {qrData.bound && <CheckCircle2 className="h-3 w-3" />}
            <span>{qrData.bound ? `已绑定：${qrData.wechat_nickname || '微信账号'}` : '未绑定微信号'}</span>
          </span>
        </div>

        {feedback && (
          <div
            className={`rounded-xl border border-[var(--border-subtle)] px-3.5 py-2 text-xs ${
              feedback.ok
                ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]'
                : 'bg-[var(--status-err-soft)] text-[var(--status-err)]'
            }`}
          >
            {feedback.text}
          </div>
        )}

        {loadError && (
          <div className="rounded-xl border border-[var(--status-err)] bg-[var(--status-err-soft)] px-3.5 py-2 text-xs text-[var(--status-err)]">
            {loadError}
          </div>
        )}

        <div className="flex flex-col items-stretch gap-5 sm:flex-row sm:items-start">
          <div className="flex w-full flex-col items-center sm:w-52">
            <div className="flex min-h-44 w-full flex-col items-center justify-center gap-2.5 rounded-2xl border border-[var(--border-strong)] bg-[var(--bg-elevated)] p-4 text-center">
              {!user ? (
                <>
                  <AlertCircle className="h-7 w-7 text-[var(--text-muted)]" />
                  <div className="text-xs font-medium text-[var(--text-primary)]">请先登录账号</div>
                  <p className="text-[11px] text-[var(--text-muted)]">登录后可获取当前工作空间的微信开放平台绑定状态。</p>
                </>
              ) : loadingQr ? (
                <>
                  <RefreshCw className="h-6 w-6 animate-spin text-[var(--accent)]" />
                  <div className="text-xs text-[var(--text-muted)]">正在核验开放平台配置...</div>
                </>
              ) : isConfigured ? (
                <>
                  <div className="flex h-11 w-11 items-center justify-center rounded-xl bg-[var(--status-ok-soft)] text-[var(--status-ok)]">
                    <QrCode className="h-6 w-6" />
                  </div>
                  <div className="text-xs font-semibold text-[var(--text-primary)]">微信开放平台已就绪</div>
                  <div className="font-mono text-[10px] text-[var(--text-muted)]">AppID: {qrData.appid}</div>
                  <a
                    href={qrData.qr_url}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="mt-1 inline-flex items-center gap-1 rounded-lg bg-[var(--accent)] px-3 py-1.5 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
                  >
                    <span>前往微信扫码授权</span>
                    <ExternalLink className="h-3.5 w-3.5" />
                  </a>
                </>
              ) : (
                <>
                  <div className="flex h-11 w-11 items-center justify-center rounded-xl bg-[var(--status-warn-soft)] text-[var(--status-warn)]">
                    <AlertCircle className="h-6 w-6" />
                  </div>
                  <div className="text-xs font-semibold text-[var(--text-primary)]">未配置微信开放平台 AppID</div>
                  <p className="text-[11px] leading-relaxed text-[var(--text-muted)]">
                    {qrData.hint || '当前工作空间尚未配置微信开放平台 AppID / AppSecret，无法生成真实扫码授权链接。'}
                  </p>
                  <Link
                    to="/wechat-kf?tab=channel-config"
                    className="mt-1 inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-input)] px-2.5 py-1 text-[11px] font-medium text-[var(--accent)] hover:border-[var(--accent-border)]"
                  >
                    <Settings className="h-3 w-3" />
                    <span>前往渠道配置</span>
                  </Link>
                </>
              )}
            </div>
            <button
              type="button"
              disabled={loadingQr || !user}
              onClick={() => void loadQr()}
              className="mt-2.5 inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--border-strong)] disabled:opacity-50"
            >
              <RefreshCw className={`h-3.5 w-3.5 ${loadingQr ? 'animate-spin' : ''}`} />
              <span>刷新绑定会话</span>
            </button>
          </div>

          <form onSubmit={(e) => void handleBindSubmit(e)} className="w-full flex-1 space-y-3">
            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-3 text-xs">
              <div className="flex items-center justify-between gap-2 text-[11px] text-[var(--text-muted)]">
                <span>服务端防重放会话 state</span>
                <span className={isConfigured ? 'text-[var(--status-ok)]' : 'text-[var(--status-warn)]'}>
                  {isConfigured ? '已配置 AppID' : '未配置 AppID'}
                </span>
              </div>
              <div className="mt-0.5 break-all font-mono font-semibold text-[var(--text-primary)]">
                {activeState || '未获取（请登录后刷新）'}
              </div>
              <div className="mt-1 text-[11px] text-[var(--text-muted)]">
                有效期 {qrData.expires_in ?? 600} 秒 · 扫码回调后将自动携带 code 与 state 返回本页
              </div>
            </div>

            <div>
              <label className="mb-1 block text-xs font-medium text-[var(--text-secondary)]">
                开放平台 OAuth 授权码（code）
              </label>
              <input
                type="text"
                value={authCode}
                onChange={(e) => setAuthCode(e.target.value)}
                disabled={!isConfigured}
                placeholder={isConfigured ? '扫码回调自动回填或粘贴 OAuth code' : '请先配置微信开放平台 AppID/AppSecret'}
                className="studio-input w-full rounded-lg px-3 py-2 font-mono text-xs disabled:opacity-60"
              />
            </div>

            <button
              type="submit"
              disabled={binding || !isConfigured || !activeState || !authCode.trim()}
              className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--accent)] px-4 py-2 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
            >
              <MessageCircle className="h-3.5 w-3.5" />
              <span>{binding ? '确认绑定中...' : '确认完成微信绑定'}</span>
            </button>
          </form>
        </div>
      </section>

      {/* 专属客服与小程序入口指引 */}
      <aside className="space-y-4 lg:col-span-5">
        <div className="studio-card space-y-3 rounded-2xl p-5">
          <div className="flex items-center gap-2 text-sm font-semibold text-[var(--text-primary)]">
            <Headphones className="h-4 w-4 text-[var(--accent)]" />
            <span>企业微信专属客服与技术支持</span>
          </div>
          <p className="text-xs leading-relaxed text-[var(--text-secondary)]">
            如需批量采购卡密、升级企业级私有算力集群或配置企业微信智能客服公网回调，可直连专属技术顾问。
          </p>
          <div className="space-y-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3 text-xs">
            <div className="flex justify-between">
              <span className="text-[var(--text-muted)]">服务时段</span>
              <span className="font-medium text-[var(--text-primary)]">周一至周日 09:00 – 22:00</span>
            </div>
            <div className="flex justify-between">
              <span className="text-[var(--text-muted)]">响应 SLA</span>
              <span className="font-medium text-[var(--status-ok)]">Pro/Studio 15 分钟内响应</span>
            </div>
            <div className="flex justify-between">
              <span className="text-[var(--text-muted)]">企微客服号</span>
              <span className="font-mono text-[var(--text-primary)]">AI-OPC-SUPPORT</span>
            </div>
          </div>
        </div>

        <div className="studio-card space-y-3 rounded-2xl p-5">
          <div className="flex items-center gap-2 text-sm font-semibold text-[var(--text-primary)]">
            <Smartphone className="h-4 w-4 text-[var(--avatar-accent)]" />
            <span>AI-OPC 微信小程序创作伴侣</span>
          </div>
          <p className="text-xs leading-relaxed text-[var(--text-secondary)]">
            微信搜索「OPC工作站助手」小程序，即可在移动端实时查看长视频渲染与数字人分段进度、一键审批高清无水印成片。
          </p>
          <div className="rounded-xl border border-[var(--avatar-border)] bg-[var(--avatar-surface)] px-3 py-2 text-[11px] text-[var(--avatar-accent)]">
            完成左侧微信绑定后，小程序将自动同步您当前工作空间的全部素材与任务流。
          </div>
        </div>
      </aside>
    </div>
  );
};
