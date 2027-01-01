import React, { useState } from 'react';
import {
  AlertTriangle, CheckCircle2, Clapperboard, ExternalLink,
  KeyRound, QrCode, RefreshCw, ShieldCheck, Trash2, Video,
} from 'lucide-react';
import { api } from '@/lib/api';
import { SplitScrollGrid, SplitScrollPane } from '@/components/common/SplitScrollLayout';
import { formatShortTime } from './utils';
import { launchDouyinOAuth, ShortOpsAccountForm, watchDouyinOAuthSession } from './ShortOpsAccountForm';
import type { NoticeState, SocialAccount } from './types';

interface ShortOpsAccountsSubTabProps {
  accounts: SocialAccount[];
  onAccountAdded: (account: SocialAccount) => void;
  onAccountDeleted: (id: string) => void;
  onRefreshAccounts?: () => void;
  onGoStudio?: () => void;
  onNotice: (n: NoticeState) => void;
}

export function getDouyinAuthState(acc: SocialAccount): {
  isExpired: boolean;
  hasPublishCap: boolean;
  scopes: string[];
} {
  const scopeSet = new Set<string>(Array.isArray(acc.scopes) ? acc.scopes : []);
  if (acc.oauth_scope) {
    acc.oauth_scope.split(/[\s,]+/).filter(Boolean).forEach((s) => scopeSet.add(s));
  }
  const scopes = Array.from(scopeSet);
  const expiredByTime = acc.token_expires_at ? new Date(acc.token_expires_at).getTime() <= Date.now() : false;
  const isExpired =
    acc.status === 'expired' ||
    acc.status === 'reauthorization_required' ||
    acc.auth_status === 'reauthorization_required' ||
    acc.auth_status === 'expired' ||
    expiredByTime;
  const hasPublishCap =
    !isExpired &&
    acc.status === 'connected' &&
    (Boolean(acc.publish_authorized) ||
      acc.capability === 'official_publish' ||
      Boolean(acc.official_publish) ||
      scopes.includes('video.create.bind') ||
      scopes.includes('official_publish'));
  return { isExpired, hasPublishCap, scopes };
}

/** 短视频运营 2.2：账号矩阵（抖音两阶段 OAuth 授权 / 失效重授权 / 视频号人工档案） */
export const ShortOpsAccountsSubTab: React.FC<ShortOpsAccountsSubTabProps> = ({
  accounts, onAccountAdded, onAccountDeleted, onRefreshAccounts, onGoStudio, onNotice,
}) => {
  const [confirmId, setConfirmId] = useState<string | null>(null);
  const [deletingId, setDeletingId] = useState<string | null>(null);
  const [authBusyId, setAuthBusyId] = useState<string | null>(null);

  const handleDelete = async (acc: SocialAccount) => {
    setDeletingId(acc.id);
    try {
      await api.delete(`/api/v1/ops/accounts/${encodeURIComponent(acc.id)}`);
      onAccountDeleted(acc.id);
      onNotice({ tone: 'ok', text: `已移除本机账号「${acc.account_name}」；如需撤销平台授权请到官方后台处理。` });
    } catch (err) {
      onNotice({ tone: 'err', text: err instanceof Error ? err.message : '移除账号失败' });
    } finally {
      setDeletingId(null);
      setConfirmId(null);
    }
  };

  const handleDouyinStageAuth = async (acc: SocialAccount, stage: 'login' | 'publish') => {
    setAuthBusyId(`${stage}-${acc.id}`);
    try {
      const { url, sessionId } = await launchDouyinOAuth({
        stage,
        accountId: acc.id,
        clientKey: acc.client_key,
        accountName: acc.account_name,
      });
      window.open(url, `douyin_oauth_${stage}`, 'width=640,height=720,noopener=no');
      onNotice({
        tone: 'ok',
        text: stage === 'publish'
          ? '已打开抖音官方发布授权升级页（video.create.bind），扫码完成后将自动更新权限状态。'
          : '已打开抖音官方重新扫码登录页，完成后将自动刷新账号状态。',
      });
      watchDouyinOAuthSession(sessionId, (ok, msg) => {
        onNotice({ tone: ok ? 'ok' : 'err', text: msg });
        if (ok) onRefreshAccounts?.();
      });
    } catch (err) {
      onNotice({ tone: 'err', text: err instanceof Error ? err.message : '无法启动抖音官方授权页' });
    } finally {
      setAuthBusyId(null);
    }
  };

  return (
    <SplitScrollGrid breakpoint="lg" gap="5">
      <SplitScrollPane className="space-y-3 lg:col-span-7">
        <div className="flex items-center justify-between">
          <span className="text-xs font-semibold text-[var(--text-primary)]">已连接运营账号 ({accounts.length})</span>
          {onRefreshAccounts && (
            <button type="button" onClick={onRefreshAccounts} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)]">
              <RefreshCw className="h-3 w-3" /><span>刷新账号状态</span>
            </button>
          )}
        </div>

        {accounts.length === 0 ? (
          <div className="studio-card rounded-2xl p-8 text-center text-xs text-[var(--text-muted)]">
            暂无运营矩阵账号，请在右侧发起抖音官方扫码登录或创建微信视频号人工发布档案。
          </div>
        ) : (
          accounts.map((acc) => {
            const isDouyin = acc.platform === 'douyin';
            const { isExpired, hasPublishCap, scopes } = getDouyinAuthState(acc);
            return (
              <div key={acc.id} className="studio-card space-y-3 rounded-2xl p-4">
                <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
                  <div className="space-y-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="inline-flex items-center gap-1 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-0.5 text-[11px] font-medium text-[var(--text-primary)]">
                        <Video className="h-3 w-3 text-[var(--accent)]" />
                        {isDouyin ? '抖音开放平台' : '微信视频号'}
                      </span>
                      <h4 className="text-sm font-semibold text-[var(--text-primary)]">{acc.account_name}</h4>
                    </div>
                    <div className="flex flex-wrap items-center gap-3 font-mono text-[11px] text-[var(--text-muted)]">
                      <span>OpenID: {acc.open_id || '待授权回填'}</span>
                      {acc.client_key && <span>ClientKey: {acc.client_key}</span>}
                      {acc.token_expires_at && <span>有效期至：{formatShortTime(acc.token_expires_at)}</span>}
                    </div>
                    {scopes.length > 0 && (
                      <div className="flex flex-wrap gap-1 pt-0.5">
                        {scopes.map((sc) => (
                          <span key={sc} className="rounded bg-[var(--bg-input)] px-1.5 py-0.5 font-mono text-[10px] text-[var(--text-secondary)]">
                            {sc}
                          </span>
                        ))}
                      </div>
                    )}
                  </div>

                  <div className="flex shrink-0 items-center gap-2">
                    {!isDouyin ? (
                      <span className="inline-flex items-center gap-1 rounded-full bg-[var(--status-warn-soft)] px-2.5 py-1 text-[11px] font-medium text-[var(--status-warn)]">
                        <KeyRound className="h-3.5 w-3.5" />人工发布档案
                      </span>
                    ) : isExpired ? (
                      <span className="inline-flex items-center gap-1 rounded-full bg-[var(--status-err-soft)] px-2.5 py-1 text-[11px] font-medium text-[var(--status-err)]">
                        <AlertTriangle className="h-3.5 w-3.5" />授权失效 · 需重授权
                      </span>
                    ) : hasPublishCap ? (
                      <span className="inline-flex items-center gap-1 rounded-full bg-[var(--status-ok-soft)] px-2.5 py-1 text-[11px] font-medium text-[var(--status-ok)]">
                        <CheckCircle2 className="h-3.5 w-3.5" />发布能力已就绪
                      </span>
                    ) : (
                      <span className="inline-flex items-center gap-1 rounded-full bg-[var(--accent-soft)] px-2.5 py-1 text-[11px] font-medium text-[var(--accent)]">
                        <ShieldCheck className="h-3.5 w-3.5" />已登录 · 待升级发布
                      </span>
                    )}
                  </div>
                </div>

                {isDouyin && isExpired && (
                  <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--status-err)] bg-[var(--status-err-soft)] px-3 py-2 text-xs text-[var(--status-err)]">
                    <span>令牌已过期或被平台吊销（reauthorization_required），请重新扫码恢复授权。</span>
                    <button type="button" disabled={authBusyId === `login-${acc.id}`} onClick={() => void handleDouyinStageAuth(acc, 'login')} className="inline-flex items-center gap-1 rounded-lg bg-[var(--status-err)] px-2.5 py-1 text-[11px] font-semibold text-[var(--accent-fg)]">
                      <QrCode className="h-3 w-3" /><span>重新扫码授权</span>
                    </button>
                  </div>
                )}

                <div className="flex flex-wrap items-center justify-between gap-2 border-t border-[var(--border-subtle)] pt-2.5">
                  <div className="flex flex-wrap gap-2">
                    {isDouyin && !isExpired && !hasPublishCap && (
                      <button type="button" disabled={authBusyId === `publish-${acc.id}`} onClick={() => void handleDouyinStageAuth(acc, 'publish')} className="inline-flex items-center gap-1 rounded-lg bg-[var(--accent)] px-3 py-1 text-[11px] font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
                        <QrCode className="h-3 w-3" /><span>升级发布授权（video.create.bind）</span>
                      </button>
                    )}
                    {!isDouyin && (
                      <>
                        {onGoStudio && (
                          <button type="button" onClick={onGoStudio} className="inline-flex items-center gap-1 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2.5 py-1 text-[11px] font-medium text-[var(--accent)]">
                            <Clapperboard className="h-3 w-3" /><span>制作发布包</span>
                          </button>
                        )}
                        <a href="https://channels.weixin.qq.com" target="_blank" rel="noopener noreferrer" className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-[11px] text-[var(--text-secondary)] hover:text-[var(--accent)]">
                          <span>打开视频号助手</span><ExternalLink className="h-3 w-3" />
                        </a>
                      </>
                    )}
                  </div>

                  {confirmId === acc.id ? (
                    <div className="inline-flex items-center gap-1">
                      <button type="button" disabled={deletingId === acc.id} onClick={() => void handleDelete(acc)} className="rounded-lg bg-[var(--status-err)] px-2.5 py-1 text-[11px] font-semibold text-[var(--accent-fg)] disabled:opacity-50">
                        {deletingId === acc.id ? '移除中' : '确认移除'}
                      </button>
                      <button type="button" onClick={() => setConfirmId(null)} className="rounded-lg border border-[var(--border-subtle)] px-2 py-1 text-[11px] text-[var(--text-secondary)]">取消</button>
                    </div>
                  ) : (
                    <button type="button" onClick={() => setConfirmId(acc.id)} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-1 text-[11px] text-[var(--text-muted)] hover:text-[var(--status-err)]">
                      <Trash2 className="h-3 w-3" /><span>移除本机账号</span>
                    </button>
                  )}
                </div>
              </div>
            );
          })
        )}
      </SplitScrollPane>

      <SplitScrollPane className="lg:col-span-5">
        <ShortOpsAccountForm onAccountAdded={onAccountAdded} onRefreshAccounts={onRefreshAccounts} onNotice={onNotice} />
      </SplitScrollPane>
    </SplitScrollGrid>
  );
};
