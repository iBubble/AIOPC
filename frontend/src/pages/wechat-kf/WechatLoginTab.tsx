import React, { useCallback, useEffect, useRef, useState } from 'react';
import { AlertCircle, CheckCircle2, Clock, ExternalLink, QrCode, RefreshCw, ShieldCheck, Unlink } from 'lucide-react';
import { SplitScrollGrid, SplitScrollPane } from '@/components/common/SplitScrollLayout';
import { api } from '@/lib/api';
import { NoticeBanner } from './NoticeBanner';
import type { NoticeState, WechatBindQrData } from './types';

const OPEN_PLATFORM_STEPS = [
  '登录微信开放平台（open.weixin.qq.com）创建「网站应用」并完成企业资质认证。',
  '将授权回调域配置为 opc.liukun.com（仅填域名，不含协议头）。',
  '在「渠道接入」填写微信开放平台 AppID 与 AES 加密托管的 AppSecret。',
  '点击官方弹窗扫码授权后本页将自动回调刷新身份，无需手动粘贴 OAuth code。',
];

/** 02-3 个人微信登录：官方弹窗自动回调刷新 + 刷新身份 + 一键解除绑定 */
export const WechatLoginTab: React.FC = () => {
  const [qrData, setQrData] = useState<WechatBindQrData | null>(null);
  const [countdown, setCountdown] = useState(600);
  const [loading, setLoading] = useState(false);
  const [polling, setPolling] = useState(false);
  const [unbinding, setUnbinding] = useState(false);
  const [notice, setNotice] = useState<NoticeState | null>(null);
  const popupRef = useRef<Window | null>(null);

  const fetchQr = useCallback(async (silent = false): Promise<WechatBindQrData | null> => {
    if (!silent) setLoading(true);
    try {
      const res = await api.get<WechatBindQrData>('/api/v1/member/wechat-bind-qr');
      setQrData(res);
      setCountdown(res.expires_in ?? 600);
      return res;
    } catch (err) {
      if (!silent) {
        setQrData(null);
        setNotice({ tone: 'err', text: err instanceof Error ? err.message : '获取微信绑定状态失败，请登录后重试' });
      }
      return null;
    } finally { if (!silent) setLoading(false); }
  }, []);

  useEffect(() => { void fetchQr(); }, [fetchQr]);

  useEffect(() => {
    if (!qrData || qrData.bound || !qrData.configured || countdown <= 0) return;
    const timer = window.setInterval(() => setCountdown((p) => (p > 0 ? p - 1 : 0)), 1000);
    return () => window.clearInterval(timer);
  }, [qrData, countdown]);

  useEffect(() => {
    if (!polling) return;
    const onMsg = (ev: MessageEvent) => {
      const d = ev.data as { type?: string; ok?: boolean } | null;
      if (d && (d.type === 'opc-wechat-bind-complete' || d.type === 'opc_wechat_bind_done')) {
        setPolling(false);
        void fetchQr(true);
        setNotice({ tone: d.ok === false ? 'err' : 'ok', text: d.ok === false ? '微信扫码未完成或已被取消' : '个人微信官方扫码绑定已完成并刷新' });
      }
    };
    window.addEventListener('message', onMsg);
    const timer = window.setInterval(async () => {
      const res = await fetchQr(true);
      if (res?.bound) {
        setPolling(false);
        try { popupRef.current?.close(); } catch { /* ignore */ }
        setNotice({ tone: 'ok', text: `个人微信「${res.wechat_nickname || '已认证'}」绑定成功` });
      }
    }, 2000);
    return () => { window.removeEventListener('message', onMsg); window.clearInterval(timer); };
  }, [polling, fetchQr]);

  const handleStartPopup = async () => {
    const res = await fetchQr(true);
    const url = res?.qr_url || qrData?.qr_url;
    if (!url) { setNotice({ tone: 'warn', text: '请先在「渠道接入」配置微信开放平台 AppID 与 AppSecret' }); return; }
    popupRef.current = window.open(url, 'opc_wechat_login_popup', 'width=620,height=680,noopener=no');
    setPolling(true);
    setNotice({ tone: 'info', text: '已打开微信官方扫码页，手机端确认后本页将自动刷新身份。' });
  };

  const handleUnbind = async () => {
    setUnbinding(true);
    try {
      await api.post('/api/v1/member/wechat-unbind');
      setQrData((p) => (p ? { ...p, bound: false, wechat_nickname: '', wechat_openid: '' } : p));
      await fetchQr(true);
      setNotice({ tone: 'ok', text: '已解除个人微信绑定' });
    } catch (err) {
      setNotice({ tone: 'err', text: err instanceof Error ? err.message : '解除绑定失败' });
    } finally { setUnbinding(false); }
  };

  const isConfigured = Boolean(qrData?.configured && qrData?.qr_url);
  const expired = Boolean(isConfigured && !qrData?.bound && countdown <= 0);
  const badgeCls = qrData?.bound ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : !isConfigured ? 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]' : expired ? 'bg-[var(--status-err-soft)] text-[var(--status-err)]' : 'bg-[var(--accent-soft)] text-[var(--accent)]';

  return (
    <div className="space-y-4">
      <NoticeBanner notice={notice} onClose={() => setNotice(null)} />
      <SplitScrollGrid breakpoint="lg" gap="5">
        <SplitScrollPane className="lg:col-span-6">
          <section className="studio-card flex flex-col items-center rounded-2xl p-6 text-center">
          <div className="mb-3 flex w-full items-center justify-between">
            <h3 className="text-sm font-semibold text-[var(--text-primary)]">个人微信网页扫码登录 / 绑定</h3>
            <span className={`inline-flex items-center gap-1 rounded-full px-2.5 py-0.5 text-[11px] font-medium ${badgeCls}`}>
              {qrData?.bound ? <CheckCircle2 className="h-3 w-3" /> : <Clock className="h-3 w-3" />}
              <span>{qrData?.bound ? '已绑定个人微信' : !isConfigured ? '未配置开放平台 AppID' : expired ? '会话已过期' : polling ? '等待回调中...' : `就绪 · ${countdown}s`}</span>
            </span>
          </div>

          <div className="relative my-3 flex min-h-48 w-full max-w-sm flex-col items-center justify-center overflow-hidden rounded-2xl border border-[var(--border-strong)] bg-[var(--bg-elevated)] p-5">
            {qrData?.bound ? (
              <div className="space-y-2 text-center">
                <CheckCircle2 className="mx-auto h-12 w-12 text-[var(--status-ok)]" />
                <div className="text-sm font-semibold text-[var(--text-primary)]">{qrData.wechat_nickname || '已绑定微信账号'}</div>
                <div className="font-mono text-[11px] text-[var(--text-muted)]">{qrData.wechat_openid}</div>
              </div>
            ) : isConfigured ? (
              <div className="flex flex-col items-center gap-2.5 text-[var(--text-secondary)]">
                <div className="flex h-12 w-12 items-center justify-center rounded-xl bg-[var(--status-ok-soft)] text-[var(--status-ok)]"><QrCode className="h-6 w-6" /></div>
                <div className="text-xs font-semibold text-[var(--text-primary)]">微信开放平台官方扫码就绪</div>
                <span className="font-mono text-[10px] text-[var(--text-muted)]">AppID: {qrData?.appid}</span>
                <button type="button" onClick={() => void handleStartPopup()} className="inline-flex items-center gap-1 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]">
                  <span>开始微信扫码授权</span><ExternalLink className="h-3.5 w-3.5" />
                </button>
              </div>
            ) : (
              <div className="flex flex-col items-center gap-2 text-center">
                <AlertCircle className="h-8 w-8 text-[var(--status-warn)]" />
                <div className="text-xs font-semibold text-[var(--text-primary)]">尚未配置微信开放平台 AppID</div>
                <p className="text-[11px] leading-relaxed text-[var(--text-muted)]">{qrData?.hint || '请先在「渠道接入」中填写微信开放平台 AppID 与 AppSecret。'}</p>
              </div>
            )}
          </div>

          <div className="mt-2 flex w-full max-w-sm gap-2">
            <button type="button" disabled={loading} onClick={() => void fetchQr()} className="inline-flex flex-1 items-center justify-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] py-2 text-xs font-medium text-[var(--text-primary)] disabled:opacity-50">
              <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} /><span>刷新身份</span>
            </button>
            {qrData?.bound && (
              <button type="button" disabled={unbinding} onClick={() => void handleUnbind()} className="inline-flex flex-1 items-center justify-center gap-1.5 rounded-xl border border-[var(--status-err)] bg-[var(--status-err-soft)] py-2 text-xs font-medium text-[var(--status-err)] disabled:opacity-50">
                <Unlink className="h-3.5 w-3.5" /><span>{unbinding ? '解绑中...' : '解除绑定'}</span>
              </button>
            )}
          </div>
          </section>
        </SplitScrollPane>

        <SplitScrollPane className="lg:col-span-6">
          <aside className="studio-card space-y-4 rounded-2xl p-6">
            <div className="flex items-center gap-2"><ShieldCheck className="h-4 w-4 text-[var(--accent)]" /><h3 className="text-sm font-semibold text-[var(--text-primary)]">微信开放平台网站应用配置提示</h3></div>
            <ol className="list-decimal space-y-2.5 pl-4 text-xs leading-relaxed text-[var(--text-secondary)]">{OPEN_PLATFORM_STEPS.map((s) => <li key={s}>{s}</li>)}</ol>
            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5 text-xs text-[var(--text-muted)]">
              授权页只用于会员身份核验，不能读取好友、通讯录或私聊群聊。接待企业客户请使用「渠道接入」。
            </div>
          </aside>
        </SplitScrollPane>
      </SplitScrollGrid>
    </div>
  );
};
