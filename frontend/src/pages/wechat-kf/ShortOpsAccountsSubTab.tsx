import React, { useState } from 'react';
import { CheckCircle2, KeyRound, ShieldAlert, Trash2, Video } from 'lucide-react';
import { api } from '@/lib/api';
import { formatShortTime } from './utils';
import { ShortOpsAccountForm } from './ShortOpsAccountForm';
import type { NoticeState, SocialAccount } from './types';

interface ShortOpsAccountsSubTabProps {
  accounts: SocialAccount[];
  onAccountAdded: (account: SocialAccount) => void;
  onAccountDeleted: (id: string) => void;
  onNotice: (n: NoticeState) => void;
}

/** 短视频运营 2.2：账号矩阵（抖音 OAuth 授权状态与微信视频号人工档案卡片） */
export const ShortOpsAccountsSubTab: React.FC<ShortOpsAccountsSubTabProps> = ({
  accounts, onAccountAdded, onAccountDeleted, onNotice,
}) => {
  const [confirmId, setConfirmId] = useState<string | null>(null);
  const [deletingId, setDeletingId] = useState<string | null>(null);

  const handleDelete = async (acc: SocialAccount) => {
    setDeletingId(acc.id);
    try {
      await api.delete(`/api/v1/ops/accounts/${encodeURIComponent(acc.id)}`);
      onAccountDeleted(acc.id);
      onNotice({ tone: 'ok', text: `已删除运营账号「${acc.account_name}」` });
    } catch (err) {
      onNotice({ tone: 'err', text: err instanceof Error ? err.message : '删除运营账号失败' });
    } finally {
      setDeletingId(null);
      setConfirmId(null);
    }
  };

  return (
  <div className="grid grid-cols-1 gap-5 lg:grid-cols-12">
    <div className="space-y-3 lg:col-span-7">
      {accounts.length === 0 ? (
        <div className="studio-card rounded-2xl p-8 text-center text-xs text-[var(--text-muted)]">
          暂无运营矩阵账号，请在右侧表单新建抖音开放平台账号或微信视频号人工档案。
        </div>
      ) : (
        accounts.map((acc) => {
        const isDouyin = acc.platform === 'douyin';
        return (
          <div key={acc.id} className="studio-card flex flex-col gap-3 rounded-2xl p-4 sm:flex-row sm:items-center sm:justify-between">
            <div className="space-y-1">
              <div className="flex flex-wrap items-center gap-2">
                <span className="inline-flex items-center gap-1 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-0.5 text-[11px] font-medium text-[var(--text-primary)]">
                  <Video className="h-3 w-3 text-[var(--accent)]" />
                  {isDouyin ? '抖音开放平台' : '微信视频号'}
                </span>
                <h4 className="text-sm font-semibold text-[var(--text-primary)]">{acc.account_name}</h4>
              </div>
              <div className="flex flex-wrap items-center gap-3 font-mono text-[11px] text-[var(--text-muted)]">
                <span>OpenID: {acc.open_id || '未填写'}</span>
                {acc.client_key && <span>ClientKey: {acc.client_key}</span>}
                {acc.token_expires_at && <span>授权有效期至：{formatShortTime(acc.token_expires_at)}</span>}
              </div>
              {acc.scopes && acc.scopes.length > 0 && (
                <div className="flex flex-wrap gap-1 pt-0.5">
                  {acc.scopes.map((sc) => (
                    <span key={sc} className="rounded bg-[var(--bg-input)] px-1.5 py-0.5 font-mono text-[10px] text-[var(--text-secondary)]">
                      {sc}
                    </span>
                  ))}
                </div>
              )}
            </div>

            <div className="flex shrink-0 items-center gap-2">
              {acc.status === 'connected' ? (
                <span className="inline-flex items-center gap-1 rounded-full bg-[var(--status-ok-soft)] px-2.5 py-1 text-[11px] font-medium text-[var(--status-ok)]">
                  <CheckCircle2 className="h-3.5 w-3.5" />OAuth 已授权
                </span>
              ) : acc.status === 'expired' ? (
                <span className="inline-flex items-center gap-1 rounded-full bg-[var(--status-err-soft)] px-2.5 py-1 text-[11px] font-medium text-[var(--status-err)]">
                  <ShieldAlert className="h-3.5 w-3.5" />Token 已过期
                </span>
              ) : (
                <span className="inline-flex items-center gap-1 rounded-full bg-[var(--status-warn-soft)] px-2.5 py-1 text-[11px] font-medium text-[var(--status-warn)]">
                  <KeyRound className="h-3.5 w-3.5" />人工发布档案
                </span>
              )}
              {confirmId === acc.id ? (
                <div className="inline-flex items-center gap-1">
                  <button
                    type="button"
                    disabled={deletingId === acc.id}
                    onClick={() => void handleDelete(acc)}
                    className="rounded-lg bg-[var(--status-err)] px-2.5 py-1 text-[11px] font-semibold text-[var(--accent-fg)] disabled:opacity-50"
                  >
                    {deletingId === acc.id ? '删除中' : '确认删除'}
                  </button>
                  <button
                    type="button"
                    onClick={() => setConfirmId(null)}
                    className="rounded-lg border border-[var(--border-subtle)] px-2 py-1 text-[11px] text-[var(--text-secondary)]"
                  >
                    取消
                  </button>
                </div>
              ) : (
                <button
                  type="button"
                  onClick={() => setConfirmId(acc.id)}
                  className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-1.5 text-[var(--text-muted)] hover:text-[var(--status-err)]"
                  aria-label={`删除账号 ${acc.account_name}`}
                >
                  <Trash2 className="h-3.5 w-3.5" />
                </button>
              )}
            </div>
          </div>
        );
      })
      )}
    </div>

    <ShortOpsAccountForm onAccountAdded={onAccountAdded} onNotice={onNotice} />
  </div>
  );
};
