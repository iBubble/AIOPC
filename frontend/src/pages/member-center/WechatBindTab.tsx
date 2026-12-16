import React, { useCallback, useEffect, useState } from 'react';
import { CheckCircle2, Headphones, MessageCircle, QrCode, RefreshCw, Smartphone } from 'lucide-react';
import { useAuth } from '@/contexts/AuthContext';
import { api } from '@/lib/api';
import type { WechatBindQrData } from './types';

export const WechatBindTab: React.FC = () => {
  const { user, refreshMe, openAuthModal } = useAuth();
  const [qrData, setQrData] = useState<WechatBindQrData>({});
  const [loadingQr, setLoadingQr] = useState(true);
  const [authCode, setAuthCode] = useState('');
  const [binding, setBinding] = useState(false);
  const [feedback, setFeedback] = useState<{ ok: boolean; text: string } | null>(null);

  const loadQr = useCallback(async () => {
    setLoadingQr(true);
    try {
      const res = await api.get<WechatBindQrData>('/api/v1/member/wechat-bind-qr');
      if (res && typeof res === 'object') {
        setQrData(res);
      }
    } catch {
      setQrData({
        scene_code: `OPC-WX-${Math.random().toString(36).slice(2, 8).toUpperCase()}`,
        expires_in: 300,
        bound: false,
      });
    } finally {
      setLoadingQr(false);
    }
  }, []);

  useEffect(() => {
    void loadQr();
  }, [loadQr]);

  const handleBindSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!user) return openAuthModal('login');
    const code = authCode.trim();
    if (!code && !qrData.scene_code) {
      return setFeedback({ ok: false, text: '请扫码完成授权或输入微信开放平台回调授权码。' });
    }
    setBinding(true);
    setFeedback(null);
    try {
      const res = await api.post<{ wechat_nickname?: string; bound?: boolean }>(
        '/api/v1/member/wechat-bind',
        { code: code || qrData.scene_code, scene_code: qrData.scene_code },
      );
      setQrData((prev) => ({
        ...prev,
        bound: res?.bound ?? true,
        wechat_nickname: res?.wechat_nickname || prev.wechat_nickname || '已认证微信用户',
      }));
      setAuthCode('');
      await refreshMe();
      setFeedback({ ok: true, text: '微信号绑定成功，可用于微信快捷登录与任务完成推送。' });
    } catch (err) {
      setFeedback({ ok: false, text: err instanceof Error ? err.message : '微信绑定校验失败，请刷新二维码重试。' });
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

        <div className="flex flex-col items-center gap-5 sm:flex-row sm:items-start">
          <div className="flex flex-col items-center">
            <div className="flex h-44 w-44 items-center justify-center overflow-hidden rounded-2xl border border-[var(--border-strong)] bg-[var(--bg-elevated)] p-3">
              {qrData.qr_url ? (
                <img src={qrData.qr_url} alt="微信绑定二维码" className="h-full w-full rounded-lg object-contain" />
              ) : (
                <svg viewBox="0 0 120 120" className="h-full w-full" role="img" aria-label="微信扫码绑定二维码占位图">
                  <rect width="120" height="120" rx="8" fill="var(--bg-surface)" />
                  <rect x="12" y="12" width="28" height="28" rx="4" fill="none" stroke="var(--text-primary)" strokeWidth="5" />
                  <rect x="20" y="20" width="12" height="12" rx="2" fill="var(--accent)" />
                  <rect x="80" y="12" width="28" height="28" rx="4" fill="none" stroke="var(--text-primary)" strokeWidth="5" />
                  <rect x="88" y="20" width="12" height="12" rx="2" fill="var(--accent)" />
                  <rect x="12" y="80" width="28" height="28" rx="4" fill="none" stroke="var(--text-primary)" strokeWidth="5" />
                  <rect x="20" y="88" width="12" height="12" rx="2" fill="var(--status-ok)" />
                  <path d="M52 16h12v12H52zm0 22h16v12H52zm28 14h24v12H80zM48 58h24v14H48zm0 26h14v22H48zm24 6h14v16H72zm20-16h14v32H92zM14 50h24v16H14z" fill="var(--text-primary)" opacity="0.85" />
                </svg>
              )}
            </div>
            <button
              type="button"
              disabled={loadingQr}
              onClick={() => void loadQr()}
              className="mt-2.5 inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--border-strong)]"
            >
              <RefreshCw className={`h-3.5 w-3.5 ${loadingQr ? 'animate-spin' : ''}`} />
              <span>刷新二维码</span>
            </button>
          </div>

          <form onSubmit={(e) => void handleBindSubmit(e)} className="w-full flex-1 space-y-3">
            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-3 text-xs">
              <div className="text-[11px] text-[var(--text-muted)]">当前会话场景码</div>
              <div className="mt-0.5 font-mono font-semibold text-[var(--text-primary)]">
                {qrData.scene_code || '等待生成场景码'}
              </div>
              <div className="mt-1 text-[11px] text-[var(--text-muted)]">
                有效期 {qrData.expires_in ?? 300} 秒 · 请使用微信「扫一扫」确认授权
              </div>
            </div>

            <div>
              <label className="mb-1 block text-xs font-medium text-[var(--text-secondary)]">
                开放平台回调授权码（可选手动核验）
              </label>
              <input
                type="text"
                value={authCode}
                onChange={(e) => setAuthCode(e.target.value)}
                placeholder="微信扫码后自动回填或粘贴 OAuth code"
                className="studio-input w-full rounded-lg px-3 py-2 font-mono text-xs"
              />
            </div>

            <button
              type="submit"
              disabled={binding}
              className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--accent)] px-4 py-2 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-60"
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
            微信搜索「AI-OPC 创业谷助手」小程序，即可在移动端实时查看长视频渲染与数字人分段进度、一键审批高清无水印成片。
          </p>
          <div className="rounded-xl border border-[var(--avatar-border)] bg-[var(--avatar-surface)] px-3 py-2 text-[11px] text-[var(--avatar-accent)]">
            完成左侧微信绑定后，小程序将自动同步您当前工作空间的全部素材与任务流。
          </div>
        </div>
      </aside>
    </div>
  );
};
