import React, { useCallback, useEffect, useRef, useState } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import {
  AlertCircle, CheckCircle2, ExternalLink, Headphones,
  MessageCircle, QrCode, RefreshCw, Settings, Smartphone, Unlink,
} from 'lucide-react';
import { useAuth } from '@/contexts/AuthContext';
import { SplitScrollGrid, SplitScrollPane } from '@/components/common/SplitScrollLayout';
import { api } from '@/lib/api';
import type { WechatBindQrData } from './types';

export const WechatBindTab: React.FC = () => {
  const { user, refreshMe, openAuthModal } = useAuth();
  const [searchParams, setSearchParams] = useSearchParams();
  const [qrData, setQrData] = useState<WechatBindQrData>({});
  const [loadingQr, setLoadingQr] = useState(false);
  const [polling, setPolling] = useState(false);
  const [unbinding, setUnbinding] = useState(false);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [feedback, setFeedback] = useState<{ ok: boolean; text: string } | null>(null);
  const handledCallbackRef = useRef(false);
  const popupRef = useRef<Window | null>(null);

  const loadQr = useCallback(async (silent = false): Promise<WechatBindQrData | null> => {
    if (!user) { setQrData({}); setLoadError(null); setLoadingQr(false); return null; }
    if (!silent) setLoadingQr(true);
    setLoadError(null);
    try {
      const res = await api.get<WechatBindQrData>('/api/v1/member/wechat-bind-qr');
      const next = res && typeof res === 'object' ? res : {};
      setQrData(next);
      return next;
    } catch (err) {
      if (!silent) setLoadError(err instanceof Error ? err.message : '获取微信绑定状态失败，请重试。');
      return null;
    } finally {
      if (!silent) setLoadingQr(false);
    }
  }, [user]);

  useEffect(() => { void loadQr(); }, [loadQr]);

  // 自动处理微信 OAuth 重定向回调（免手贴 code）
  useEffect(() => {
    const code = searchParams.get('code')?.trim();
    const st = (searchParams.get('wechat_bind_state') || searchParams.get('state') || '').trim();
    if (!user || !code || !st || handledCallbackRef.current) return;
    handledCallbackRef.current = true;
    setPolling(true);
    api.post<{ bound?: boolean; wechat_nickname?: string; wechat_openid?: string }>('/api/v1/member/wechat-bind', { state: st, code })
      .then(async (res) => {
        setQrData((p) => ({ ...p, bound: res?.bound ?? true, wechat_nickname: res?.wechat_nickname || p.wechat_nickname, wechat_openid: res?.wechat_openid || p.wechat_openid }));
        await refreshMe();
        setFeedback({ ok: true, text: '微信扫码回调已自动完成绑定！' });
        if (window.opener && !window.opener.closed) {
          window.opener.postMessage({ type: 'opc_wechat_bind_done', ok: true }, window.location.origin);
          window.close();
        }
      })
      .catch((err) => setFeedback({ ok: false, text: err instanceof Error ? err.message : '微信自动回调绑定失败' }))
      .finally(() => {
        setPolling(false);
        const next = new URLSearchParams(searchParams);
        next.delete('code'); next.delete('state'); next.delete('wechat_bind_state');
        next.set('tab', 'wechat');
        setSearchParams(next, { replace: true });
      });
  }, [user, searchParams, setSearchParams, refreshMe]);

  // 弹窗开启后自动轮询绑定结果与 postMessage
  useEffect(() => {
    if (!polling || !user) return;
    const onMsg = (ev: MessageEvent) => {
      const d = ev.data as { type?: string; ok?: boolean } | null;
      if (d && (d.type === 'opc-wechat-bind-complete' || d.type === 'opc_wechat_bind_done')) {
        setPolling(false);
        void loadQr(true);
        void refreshMe();
        setFeedback({ ok: d.ok !== false, text: d.ok === false ? '微信扫码未完成或已被取消' : '微信官方扫码绑定成功，资料已自动刷新。' });
      }
    };
    window.addEventListener('message', onMsg);
    const timer = window.setInterval(async () => {
      const next = await loadQr(true);
      if (next?.bound) {
        setPolling(false);
        await refreshMe();
        try { popupRef.current?.close(); } catch { /* ignore */ }
        setFeedback({ ok: true, text: `已成功绑定微信「${next.wechat_nickname || '已认证微信'}」` });
      }
    }, 2000);
    return () => { window.removeEventListener('message', onMsg); window.clearInterval(timer); };
  }, [polling, user, loadQr, refreshMe]);

  const handleOpenOfficialPopup = async () => {
    if (!user) return openAuthModal('login');
    setFeedback(null);
    const fresh = await loadQr(true);
    const url = fresh?.qr_url || qrData.qr_url;
    if (!url) { setFeedback({ ok: false, text: '请先在微信客服渠道配置开放平台 AppID 与 AppSecret。' }); return; }
    popupRef.current = window.open(url, 'opc_wechat_oauth_bind', 'width=620,height=680,noopener=no');
    setPolling(true);
    setFeedback({ ok: true, text: '已打开微信官方扫码授权弹窗，请在手机端确认，完成后本页将自动刷新。' });
  };

  const handleUnbind = async () => {
    if (!user) return openAuthModal('login');
    setUnbinding(true);
    setFeedback(null);
    try {
      await api.post('/api/v1/member/wechat-unbind');
      setQrData((p) => ({ ...p, bound: false, wechat_nickname: '', wechat_openid: '' }));
      await refreshMe();
      await loadQr(true);
      setFeedback({ ok: true, text: '已解除个人微信绑定。' });
    } catch (err) {
      setFeedback({ ok: false, text: err instanceof Error ? err.message : '解除微信绑定失败' });
    } finally { setUnbinding(false); }
  };

  const isConfigured = Boolean(qrData.configured && qrData.qr_url);
  const isBound = Boolean(qrData.bound || (user as { wechat_bound?: boolean } | null)?.wechat_bound);
  const wxNick = qrData.wechat_nickname || (user as { wechat_nickname?: string } | null)?.wechat_nickname;

  return (
    <SplitScrollGrid breakpoint="lg" gap="5">
      <SplitScrollPane className="lg:col-span-7">
        <section className="studio-card space-y-4 rounded-2xl p-5">
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--border-subtle)] pb-3">
          <div>
            <h2 className="inline-flex items-center gap-1.5 text-sm font-semibold text-[var(--text-primary)]">
              <QrCode className="h-4 w-4 text-[var(--status-ok)]" /><span>微信开放平台网页扫码绑定</span>
            </h2>
            <p className="mt-0.5 text-xs text-[var(--text-secondary)]">官方弹窗扫码确认后自动回调刷新状态，无需手动复制粘贴授权码。</p>
          </div>
          <span className={`inline-flex items-center gap-1 rounded-full px-2.5 py-0.5 text-[11px] font-medium ${isBound ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : 'bg-[var(--bg-elevated)] text-[var(--text-muted)]'}`}>
            {isBound && <CheckCircle2 className="h-3 w-3" />}
            <span>{isBound ? `已绑定：${wxNick || '微信账号'}` : polling ? '等待官方回调...' : '未绑定微信号'}</span>
          </span>
        </div>

        {feedback && <div className={`rounded-xl border border-[var(--border-subtle)] px-3.5 py-2 text-xs ${feedback.ok ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : 'bg-[var(--status-err-soft)] text-[var(--status-err)]'}`}>{feedback.text}</div>}
        {loadError && <div className="rounded-xl border border-[var(--status-err)] bg-[var(--status-err-soft)] px-3.5 py-2 text-xs text-[var(--status-err)]">{loadError}</div>}

        <div className="flex flex-col items-center justify-center gap-3 rounded-2xl border border-[var(--border-strong)] bg-[var(--bg-elevated)] p-6 text-center">
          {!user ? (
            <><AlertCircle className="h-7 w-7 text-[var(--text-muted)]" /><p className="text-xs text-[var(--text-secondary)]">请先登录后查看或绑定微信号</p></>
          ) : isBound ? (
            <>
              <CheckCircle2 className="h-10 w-10 text-[var(--status-ok)]" />
              <div className="text-sm font-semibold text-[var(--text-primary)]">{wxNick || '已认证微信账号'}</div>
              {qrData.wechat_openid && <div className="font-mono text-[11px] text-[var(--text-muted)]">OpenID: {qrData.wechat_openid}</div>}
              <div className="mt-2 flex flex-wrap justify-center gap-2">
                <button type="button" disabled={loadingQr} onClick={() => void loadQr()} className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-3 py-1.5 text-xs text-[var(--text-primary)]"><RefreshCw className={`h-3.5 w-3.5 ${loadingQr ? 'animate-spin' : ''}`} /><span>刷新资料</span></button>
                <button type="button" disabled={unbinding} onClick={() => void handleUnbind()} className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--status-err)] bg-[var(--status-err-soft)] px-3 py-1.5 text-xs font-medium text-[var(--status-err)] disabled:opacity-50"><Unlink className="h-3.5 w-3.5" /><span>{unbinding ? '解绑中...' : '一键解绑'}</span></button>
              </div>
            </>
          ) : isConfigured ? (
            <>
              <div className="flex h-12 w-12 items-center justify-center rounded-xl bg-[var(--status-ok-soft)] text-[var(--status-ok)]"><QrCode className="h-6 w-6" /></div>
              <div className="text-xs font-semibold text-[var(--text-primary)]">微信开放平台官方扫码授权就绪</div>
              <div className="font-mono text-[10px] text-[var(--text-muted)]">AppID: {qrData.appid} · 授权只用于会员身份确认</div>
              <div className="mt-1 flex flex-wrap justify-center gap-2">
                <button type="button" onClick={() => void handleOpenOfficialPopup()} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]">
                  <span>{polling ? '重新打开官方扫码弹窗' : '打开官方扫码弹窗绑定'}</span><ExternalLink className="h-3.5 w-3.5" />
                </button>
                <button type="button" disabled={loadingQr} onClick={() => void loadQr()} className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-3 py-2 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)]">
                  <RefreshCw className={`h-3.5 w-3.5 ${loadingQr ? 'animate-spin' : ''}`} /><span>刷新状态</span>
                </button>
              </div>
            </>
          ) : (
            <>
              <AlertCircle className="h-8 w-8 text-[var(--status-warn)]" />
              <div className="text-xs font-semibold text-[var(--text-primary)]">未配置微信开放平台 AppID</div>
              <p className="max-w-md text-[11px] text-[var(--text-muted)]">{qrData.hint || '请先在「微信智能客服 → 渠道接入」填写微信开放平台 AppID 与 AppSecret。'}</p>
              <Link to="/wechat-kf?tab=channel" className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-3 py-1.5 text-xs font-medium text-[var(--accent)]"><Settings className="h-3.5 w-3.5" /><span>前往渠道配置</span></Link>
            </>
          )}
        </div>
        </section>
      </SplitScrollPane>

      <SplitScrollPane as="aside" className="space-y-4 lg:col-span-5">
        <div className="studio-card space-y-3 rounded-2xl p-5">
          <div className="flex items-center gap-2 text-sm font-semibold text-[var(--text-primary)]"><Headphones className="h-4 w-4 text-[var(--accent)]" /><span>企业微信专属客服与技术支持</span></div>
          <p className="text-xs leading-relaxed text-[var(--text-secondary)]">如需批量采购卡密、升级企业算力配额或咨询企微客服回调接入，可联系技术支持。</p>
          <div className="space-y-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3 text-xs">
            <div className="flex justify-between"><span className="text-[var(--text-muted)]">服务时段</span><span className="font-medium text-[var(--text-primary)]">周一至周日 09:00 – 22:00</span></div>
            <div className="flex justify-between"><span className="text-[var(--text-muted)]">企微客服号</span><span className="font-mono text-[var(--text-primary)]">AI-OPC-SUPPORT</span></div>
          </div>
        </div>
        <div className="studio-card space-y-2 rounded-2xl p-5">
          <div className="flex items-center gap-2 text-sm font-semibold text-[var(--text-primary)]"><Smartphone className="h-4 w-4 text-[var(--avatar-accent)]" /><span>AI-OPC 微信小程序</span></div>
          <p className="text-xs leading-relaxed text-[var(--text-secondary)]">绑定微信后可同步查看任务进度并接收数字人、长视频成片完成通知。</p>
          <div className="rounded-xl border border-[var(--avatar-border)] bg-[var(--avatar-surface)] px-3 py-2 text-[11px] text-[var(--avatar-accent)]"><MessageCircle className="mr-1 inline h-3.5 w-3.5" />绑定仅用于会员身份核验，不读取好友或私聊。</div>
        </div>
      </SplitScrollPane>
    </SplitScrollGrid>
  );
};
