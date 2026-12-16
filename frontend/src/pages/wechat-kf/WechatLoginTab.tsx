import React, { useCallback, useEffect, useState } from 'react';
import { CheckCircle2, Clock, QrCode, RefreshCw, ShieldCheck, Smartphone } from 'lucide-react';
import { api } from '@/lib/api';
import { isGracefulFallbackError } from './demoData';
import { NoticeBanner } from './NoticeBanner';
import type { NoticeState, WechatBindQrData } from './types';

const OPEN_PLATFORM_STEPS = [
  '登录微信开放平台（open.weixin.qq.com）创建「网站应用」并完成企业资质认证。',
  '将授权回调域配置为 opc.liukun.com（仅填域名，不含协议头）。',
  '在服务端配置 WECHAT_OPEN_APPID 与 AES 加密托管的 WECHAT_OPEN_SECRET。',
  '绑定成功后支持个人微信扫码免密登录工作台，并接收人工接管提醒。',
];

/** 02-3 个人微信登录：网页扫码登录/绑定状态面板、倒计时与开放平台配置提示 */
export const WechatLoginTab: React.FC = () => {
  const [qrData, setQrData] = useState<WechatBindQrData | null>(null);
  const [countdown, setCountdown] = useState(120);
  const [loading, setLoading] = useState(false);
  const [confirming, setConfirming] = useState(false);
  const [codeInput, setCodeInput] = useState('');
  const [notice, setNotice] = useState<NoticeState | null>(null);

  const fetchQr = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.get<WechatBindQrData>('/api/v1/member/wechat-bind-qr');
      setQrData(res); setCountdown(res.expires_in ?? 120);
    } catch (err) {
      if (isGracefulFallbackError(err)) {
        setQrData({ state: `wx_state_${Date.now().toString().slice(-6)}`, expires_in: 120, bound: false });
        setCountdown(120);
        setNotice({ tone: 'info', text: '微信绑定接口暂未联机，已生成本地演示扫码状态（配置 AppID 后输出正式二维码）。' });
      } else setNotice({ tone: 'err', text: err instanceof Error ? err.message : '获取微信扫码二维码失败' });
    } finally { setLoading(false); }
  }, []);

  useEffect(() => { void fetchQr(); }, [fetchQr]);

  useEffect(() => {
    if (!qrData || qrData.bound || countdown <= 0) return;
    const timer = window.setInterval(() => setCountdown((p) => (p > 0 ? p - 1 : 0)), 1000);
    return () => window.clearInterval(timer);
  }, [qrData, countdown]);

  const handleConfirmBind = async () => {
    if (!qrData) return;
    setConfirming(true);
    try {
      const res = await api.post<Partial<WechatBindQrData>>('/api/v1/member/wechat-bind', { state: qrData.state, code: codeInput.trim() || undefined });
      setQrData((prev) => ({ ...(prev ?? { state: '' }), ...res, bound: res.bound ?? true, wechat_nickname: res.wechat_nickname || '已认证微信创作者', wechat_openid: res.wechat_openid || 'oWx****892a' }));
      setNotice({ tone: 'ok', text: '个人微信扫码绑定已确认生效' });
    } catch (err) {
      if (isGracefulFallbackError(err)) {
        setQrData((prev) => ({ ...(prev ?? { state: '' }), bound: true, wechat_nickname: '演示创作者（本地模拟）', wechat_openid: 'oDemo****6109' }));
        setNotice({ tone: 'warn', text: '绑定接口未联机，已切换为本地已绑定演示状态。' });
      } else {
        setNotice({ tone: 'err', text: err instanceof Error ? err.message : '扫码绑定确认失败' });
      }
    } finally {
      setConfirming(false);
    }
  };

  const expired = !qrData?.bound && countdown <= 0;
  const badgeCls = qrData?.bound ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : expired ? 'bg-[var(--status-err-soft)] text-[var(--status-err)]' : 'bg-[var(--accent-soft)] text-[var(--accent)]';

  return (
    <div className="space-y-4">
      <NoticeBanner notice={notice} onClose={() => setNotice(null)} />
      <div className="grid grid-cols-1 gap-5 lg:grid-cols-12">
        <section className="studio-card flex flex-col items-center rounded-2xl p-6 text-center lg:col-span-6">
          <div className="mb-3 flex w-full items-center justify-between">
            <h3 className="text-sm font-semibold text-[var(--text-primary)]">个人微信网页扫码登录 / 绑定</h3>
            <span className={`inline-flex items-center gap-1 rounded-full px-2.5 py-0.5 text-[11px] font-medium ${badgeCls}`}>
              {qrData?.bound ? <CheckCircle2 className="h-3 w-3" /> : <Clock className="h-3 w-3" />}
              <span>{qrData?.bound ? '已绑定个人微信' : expired ? '二维码已过期' : `等待扫码 · ${countdown}s`}</span>
            </span>
          </div>

          <div className="relative my-3 flex h-52 w-52 items-center justify-center overflow-hidden rounded-2xl border border-[var(--border-strong)] bg-[var(--bg-elevated)] p-4">
            {qrData?.bound ? (
              <div className="space-y-2 text-center">
                <CheckCircle2 className="mx-auto h-12 w-12 text-[var(--status-ok)]" />
                <div className="text-sm font-semibold text-[var(--text-primary)]">{qrData.wechat_nickname}</div>
                <div className="font-mono text-[11px] text-[var(--text-muted)]">{qrData.wechat_openid}</div>
              </div>
            ) : qrData?.qr_url && (qrData.qr_url.startsWith('data:image') || /\.(png|jpe?g|svg|webp)(\?|$)/i.test(qrData.qr_url)) ? (
              <img src={qrData.qr_url} alt="微信扫码绑定二维码" className="h-full w-full rounded-lg object-contain" />
            ) : (
              <div className="flex flex-col items-center gap-2 text-[var(--text-secondary)]">
                <QrCode className="h-24 w-24 text-[var(--text-primary)] opacity-85" />
                <span className="font-mono text-[10px] text-[var(--text-muted)]">STATE: {qrData?.state || 'loading'}</span>
                {qrData?.qr_url && (
                  <a href={qrData.qr_url} target="_blank" rel="noreferrer" className="rounded-lg bg-[var(--accent-soft)] px-2 py-0.5 text-[10px] font-medium text-[var(--accent)] hover:underline">
                    打开微信官方扫码页 ↗
                  </a>
                )}
              </div>
            )}
            {expired && (
              <div className="absolute inset-0 flex items-center justify-center bg-[var(--bg-overlay)] backdrop-blur-[1px]">
                <button type="button" onClick={() => void fetchQr()} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-2 text-xs font-medium text-[var(--accent-fg)]">
                  <RefreshCw className="h-3.5 w-3.5" />点击刷新二维码
                </button>
              </div>
            )}
          </div>

          <div className="mt-2 flex w-full max-w-sm flex-col gap-2">
            {!qrData?.bound && (
              <input type="text" value={codeInput} onChange={(e) => setCodeInput(e.target.value)} placeholder="可选：手动粘贴微信 OAuth 回调授权码（code）" className="studio-input w-full rounded-xl px-3 py-2 font-mono text-xs" />
            )}
            <div className="flex gap-2">
              <button type="button" disabled={loading} onClick={() => void fetchQr()} className="inline-flex flex-1 items-center justify-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] py-2 text-xs font-medium text-[var(--text-primary)] disabled:opacity-50">
                <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} /><span>{qrData?.bound ? '重新生成绑定码' : '刷新二维码'}</span>
              </button>
              {!qrData?.bound && (
                <button type="button" disabled={confirming || expired} onClick={() => void handleConfirmBind()} className="inline-flex flex-1 items-center justify-center gap-1.5 rounded-xl bg-[var(--accent)] py-2 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
                  <Smartphone className="h-3.5 w-3.5" /><span>{confirming ? '确认中...' : '确认已完成扫码'}</span>
                </button>
              )}
            </div>
          </div>
        </section>

        <aside className="studio-card space-y-4 rounded-2xl p-6 lg:col-span-6">
          <div className="flex items-center gap-2"><ShieldCheck className="h-4 w-4 text-[var(--accent)]" /><h3 className="text-sm font-semibold text-[var(--text-primary)]">微信开放平台网站应用配置提示</h3></div>
          <ol className="list-decimal space-y-2.5 pl-4 text-xs leading-relaxed text-[var(--text-secondary)]">{OPEN_PLATFORM_STEPS.map((s) => <li key={s}>{s}</li>)}</ol>
          <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5 text-xs text-[var(--text-muted)]">
            {qrData?.hint || '安全机制：所有 OpenID 与 UnionID 仅用于当前工作空间身份核验，严禁明文下发开放平台 AppSecret。'}
          </div>
        </aside>
      </div>
    </div>
  );
};
