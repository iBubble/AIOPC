import React, { useEffect, useRef, useState } from 'react';
import { ExternalLink, KeyRound, PlusCircle, QrCode, ShieldAlert } from 'lucide-react';
import { api } from '@/lib/api';
import type { NoticeState, SocialAccount, SocialPlatform } from './types';

interface ShortOpsAccountFormProps {
  onAccountAdded: (account: SocialAccount) => void;
  onRefreshAccounts?: () => void;
  onNotice: (n: NoticeState) => void;
}

interface DouyinAuthStartRes {
  session_id?: string;
  authorization_url?: string;
  authorizationUrl?: string;
  authorize_url?: string;
  url?: string;
}

/** 发起抖音官方两阶段 OAuth2 授权（阶段 1: user_info / 阶段 2: video.create.bind） */
export async function launchDouyinOAuth(params: {
  stage: 'login' | 'publish';
  accountId?: string;
  clientKey?: string;
  clientSecret?: string;
  redirectUri?: string;
  accountName?: string;
}): Promise<{ url: string; sessionId: string }> {
  const payload = {
    client_key: params.clientKey,
    client_secret: params.clientSecret,
    redirect_uri: params.redirectUri,
    account_name: params.accountName,
  };
  const endpoint =
    params.stage === 'publish' && params.accountId
      ? `/api/v1/short-ops/oauth/douyin/${encodeURIComponent(params.accountId)}/authorize-publish`
      : `/api/v1/short-ops/oauth/douyin/authorize`;

  const res = await api.post<DouyinAuthStartRes>(endpoint, payload);
  const url = res.authorization_url || res.authorizationUrl || res.authorize_url || res.url || '';
  if (!url) throw new Error('服务未返回抖音官方授权地址');
  return { url, sessionId: res.session_id || '' };
}

/** 轮询抖音 OAuth2 会话状态，或监听官方回调页面 postMessage 自动刷新 */
export function watchDouyinOAuthSession(
  sessionId: string,
  onComplete: (ok: boolean, message: string) => void,
): () => void {
  let stopped = false;
  const finish = (ok: boolean, message: string) => {
    if (stopped) return;
    stopped = true;
    window.removeEventListener('message', onMessage);
    window.clearInterval(timer);
    onComplete(ok, message);
  };
  const onMessage = (ev: MessageEvent) => {
    const d = ev.data as { type?: string; ok?: boolean; purpose?: string; error?: string } | null;
    if (!d || d.type !== 'douyin_oauth_callback') return;
    finish(Boolean(d.ok), d.ok ? '抖音官方扫码授权已完成并入库' : d.error || '抖音扫码授权未通过');
  };
  window.addEventListener('message', onMessage);
  const timer = window.setInterval(() => {
    if (!sessionId) return;
    api
      .get<{ status?: string; error_message?: string }>(`/api/v1/short-ops/oauth/douyin/sessions/${encodeURIComponent(sessionId)}`)
      .then((res) => {
        if (res.status === 'completed') finish(true, '抖音官方扫码授权已完成并刷新账号矩阵');
        else if (res.status === 'failed' || res.status === 'denied' || res.status === 'expired') {
          finish(false, res.error_message || `抖音授权状态：${res.status}`);
        }
      })
      .catch(() => undefined);
  }, 2000);
  return () => {
    stopped = true;
    window.removeEventListener('message', onMessage);
    window.clearInterval(timer);
  };
}

/** 新增抖音两阶段 OAuth 账号或微信视频号人工发布档案表单 */
export const ShortOpsAccountForm: React.FC<ShortOpsAccountFormProps> = ({
  onAccountAdded, onRefreshAccounts, onNotice,
}) => {
  const [platform, setPlatform] = useState<SocialPlatform>('douyin');
  const [accountName, setAccountName] = useState('');
  const [openId, setOpenId] = useState('');
  const [clientKey, setClientKey] = useState('');
  const [clientSecret, setClientSecret] = useState('');
  const [redirectUri, setRedirectUri] = useState(() =>
    typeof window !== 'undefined' ? `${window.location.origin}/api/v1/short-ops/oauth/douyin/callback` : '',
  );
  const [manualMode, setManualMode] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const cleanupWatchRef = useRef<(() => void) | null>(null);

  useEffect(() => () => cleanupWatchRef.current?.(), []);

  const handleDouyinOfficialLogin = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!clientKey.trim()) { onNotice({ tone: 'warn', text: '请先填写抖音开放平台 Client Key' }); return; }
    setSubmitting(true);
    try {
      const { url, sessionId } = await launchDouyinOAuth({
        stage: 'login', clientKey: clientKey.trim(),
        clientSecret: clientSecret.trim() || undefined,
        redirectUri: redirectUri.trim() || undefined,
        accountName: accountName.trim() || undefined,
      });
      setClientSecret('');
      window.open(url, 'douyin_oauth_login', 'width=640,height=720,noopener=no');
      onNotice({ tone: 'ok', text: '已打开抖音官方身份登录页（仅申请 user_info），扫码完成后将自动回写账号。' });
      cleanupWatchRef.current?.();
      cleanupWatchRef.current = watchDouyinOAuthSession(sessionId, (ok, msg) => {
        onNotice({ tone: ok ? 'ok' : 'err', text: msg });
        if (ok) onRefreshAccounts?.();
      });
    } catch (err) {
      onNotice({ tone: 'err', text: err instanceof Error ? err.message : '启动抖音官方身份登录失败' });
    } finally { setSubmitting(false); }
  };

  const handleManualOrChannelsSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!accountName.trim()) { onNotice({ tone: 'warn', text: platform === 'douyin' ? '请输入抖音账号名称' : '请输入视频号档案名称' }); return; }
    setSubmitting(true);
    try {
      const payload = {
        platform, account_name: accountName.trim(), open_id: openId.trim(),
        client_key: platform === 'douyin' ? clientKey.trim() : '',
        scopes: platform === 'douyin' ? ['user_info'] : ['manual_package_export'],
      };
      const created = await api.post<Partial<SocialAccount>>('/api/v1/ops/accounts', payload);
      onAccountAdded({
        id: created.id || `acc_${Date.now()}`, platform, account_name: payload.account_name,
        open_id: created.open_id || payload.open_id, client_key: payload.client_key,
        scopes: created.scopes ?? payload.scopes, status: created.status || (platform === 'douyin' ? 'connected' : 'manual_only'),
        token_expires_at: created.token_expires_at,
      });
      setAccountName(''); setOpenId('');
      onNotice({ tone: 'ok', text: platform === 'douyin' ? '已登记抖音账号，可在左侧升级发布授权' : '已添加微信视频号人工发布档案' });
    } catch (err) {
      onNotice({ tone: 'err', text: err instanceof Error ? err.message : '保存运营账号失败' });
    } finally { setSubmitting(false); }
  };

  return (
    <div className="studio-card space-y-4 rounded-2xl p-5 lg:col-span-5">
      <div className="flex items-center gap-2"><PlusCircle className="h-4 w-4 text-[var(--accent)]" /><h3 className="text-sm font-semibold text-[var(--text-primary)]">接入运营矩阵账号</h3></div>
      <div className="flex gap-2">
        {([{ id: 'douyin', label: '抖音两阶段 OAuth' }, { id: 'wechat_channels', label: '视频号人工档案' }] as const).map((item) => (
          <button key={item.id} type="button" onClick={() => setPlatform(item.id)} className={`flex-1 rounded-lg border py-1.5 text-xs font-medium ${platform === item.id ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'}`}>{item.label}</button>
        ))}
      </div>
      {platform === 'douyin' ? (
        <form onSubmit={(e) => void (manualMode ? handleManualOrChannelsSubmit(e) : handleDouyinOfficialLogin(e))} className="space-y-3">
          <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3 text-[11px] leading-relaxed text-[var(--text-secondary)]">
            <div className="font-semibold text-[var(--text-primary)]">阶段 1：身份登录（user_info）→ 阶段 2：发布能力升级（video.create.bind）</div>
            <p className="mt-1">基础登录只申请身份信息；扫码完成后在左侧账号卡升级发布授权。</p>
          </div>
          <input type="text" value={clientKey} onChange={(e) => setClientKey(e.target.value)} placeholder="抖音开放平台 Client Key *" className="studio-input w-full rounded-xl px-3 py-2 font-mono text-xs" />
          {!manualMode && (
            <>
              <input type="password" value={clientSecret} onChange={(e) => setClientSecret(e.target.value)} placeholder="Client Secret（提交服务端 AES 加密，不回显）" className="studio-input w-full rounded-xl px-3 py-2 font-mono text-xs" />
              <input type="url" value={redirectUri} onChange={(e) => setRedirectUri(e.target.value)} placeholder="公网 HTTPS 回调地址" className="studio-input w-full rounded-xl px-3 py-2 font-mono text-xs" />
            </>
          )}
          <input type="text" value={accountName} onChange={(e) => setAccountName(e.target.value)} placeholder="账号备注名称（可选，如：品牌主号）" className="studio-input w-full rounded-xl px-3 py-2 text-xs" />
          {manualMode && <input type="text" value={openId} onChange={(e) => setOpenId(e.target.value)} placeholder="手动 OpenID（无回调时测试建档用）" className="studio-input w-full rounded-xl px-3 py-2 font-mono text-xs" />}
          <button type="submit" disabled={submitting} className="inline-flex w-full items-center justify-center gap-1.5 rounded-xl bg-[var(--accent)] py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
            <QrCode className="h-3.5 w-3.5" /><span>{submitting ? '准备授权页...' : manualMode ? '保存本机登记记录' : '打开官方身份登录'}</span>
          </button>
          <button type="button" onClick={() => setManualMode((v) => !v)} className="w-full text-center text-[11px] text-[var(--text-muted)] hover:text-[var(--accent)]">{manualMode ? '切回官方扫码 OAuth 登录' : '暂无公网回调？切换本机手动建档'}</button>
        </form>
      ) : (
        <form onSubmit={(e) => void handleManualOrChannelsSubmit(e)} className="space-y-3">
          <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3 text-[11px] leading-relaxed text-[var(--text-secondary)]">
            <div className="flex items-center gap-1.5 font-semibold text-[var(--text-primary)]"><ShieldAlert className="h-3.5 w-3.5 text-[var(--status-warn)]" /><span>视频号人工发布档案</span></div>
            <p className="mt-1">不保存微信登录凭据；制作成片与发布清单后由运营人员在视频号助手确认发布。</p>
          </div>
          <input type="text" value={accountName} onChange={(e) => setAccountName(e.target.value)} placeholder="运营档案名称 *（如：官方视频号）" className="studio-input w-full rounded-xl px-3 py-2 text-xs" />
          <input type="text" value={openId} onChange={(e) => setOpenId(e.target.value)} placeholder="视频号 ID 或门店备注（可选）" className="studio-input w-full rounded-xl px-3 py-2 font-mono text-xs" />
          <button type="submit" disabled={submitting} className="inline-flex w-full items-center justify-center gap-1.5 rounded-xl bg-[var(--accent)] py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
            <KeyRound className="h-3.5 w-3.5" /><span>{submitting ? '创建中...' : '添加人工发布档案'}</span>
          </button>
          <a href="https://channels.weixin.qq.com" target="_blank" rel="noopener noreferrer" className="inline-flex w-full items-center justify-center gap-1 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] py-1.5 text-xs text-[var(--text-secondary)] hover:text-[var(--accent)]"><span>打开视频号助手</span><ExternalLink className="h-3 w-3" /></a>
        </form>
      )}
    </div>
  );
};
