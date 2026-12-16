import React, { useState } from 'react';
import { PlusCircle } from 'lucide-react';
import { api } from '@/lib/api';
import { isGracefulFallbackError } from './demoData';
import type { NoticeState, SocialAccount, SocialPlatform } from './types';

interface ShortOpsAccountFormProps {
  onAccountAdded: (account: SocialAccount) => void;
  onNotice: (n: NoticeState) => void;
}

/** 新增抖音 OAuth 账号或微信视频号人工档案表单 */
export const ShortOpsAccountForm: React.FC<ShortOpsAccountFormProps> = ({ onAccountAdded, onNotice }) => {
  const [platform, setPlatform] = useState<SocialPlatform>('douyin');
  const [accountName, setAccountName] = useState('');
  const [openId, setOpenId] = useState('');
  const [clientKey, setClientKey] = useState('');
  const [submitting, setSubmitting] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!accountName.trim()) { onNotice({ tone: 'warn', text: '请输入运营账号名称' }); return; }
    setSubmitting(true);
    const payload = {
      platform,
      account_name: accountName.trim(),
      open_id: openId.trim(),
      client_key: platform === 'douyin' ? clientKey.trim() : '',
      status: platform === 'douyin' ? 'connected' : 'manual_only',
    };
    const defaultScopes = platform === 'douyin' ? ['video.create', 'user_info'] : ['manual_package_export'];
    const defaultStatus = platform === 'douyin' ? 'connected' : 'manual_only';
    try {
      const created = await api.post<Partial<SocialAccount>>('/api/v1/ops/accounts', payload);
      onAccountAdded({
        id: created.id || `acc_${Date.now()}`, platform, account_name: payload.account_name,
        open_id: payload.open_id || `open_${Date.now()}`, client_key: payload.client_key,
        scopes: created.scopes ?? defaultScopes, status: created.status || defaultStatus,
        token_expires_at: created.token_expires_at,
      });
      setAccountName(''); setOpenId(''); setClientKey('');
      onNotice({ tone: 'ok', text: `已成功登记${platform === 'douyin' ? '抖音' : '视频号'}运营账号` });
    } catch (err) {
      if (isGracefulFallbackError(err)) {
        onAccountAdded({
          id: `acc_demo_${Date.now()}`, platform, account_name: payload.account_name,
          open_id: payload.open_id || `demo_${Date.now().toString().slice(-6)}`,
          client_key: payload.client_key, scopes: defaultScopes, status: defaultStatus,
        });
        setAccountName(''); setOpenId(''); setClientKey('');
        onNotice({ tone: 'warn', text: '账号接口未联机，已在当前矩阵列表追加演示账号。' });
      } else {
        onNotice({ tone: 'err', text: err instanceof Error ? err.message : '新增账号失败' });
      }
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={(e) => void handleSubmit(e)} className="studio-card space-y-4 rounded-2xl p-5 lg:col-span-5">
      <div className="flex items-center gap-2">
        <PlusCircle className="h-4 w-4 text-[var(--accent)]" />
        <h3 className="text-sm font-semibold text-[var(--text-primary)]">新增运营矩阵账号</h3>
      </div>

      <div className="flex gap-2">
        {([
          { id: 'douyin', label: '抖音 OAuth 账号' },
          { id: 'wechat_channels', label: '视频号人工档案' },
        ] as const).map((item) => (
          <button
            key={item.id}
            type="button"
            onClick={() => setPlatform(item.id)}
            className={`flex-1 rounded-lg border py-1.5 text-xs font-medium ${
              platform === item.id
                ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
            }`}
          >
            {item.label}
          </button>
        ))}
      </div>

      <div>
        <label className="mb-1 block text-xs font-medium text-[var(--text-secondary)]">账号展示名称</label>
        <input
          type="text"
          value={accountName}
          onChange={(e) => setAccountName(e.target.value)}
          placeholder={platform === 'douyin' ? '例如：AI-OPC 矩阵主号' : '例如：品牌官方视频号'}
          className="studio-input w-full rounded-xl px-3 py-2 text-xs"
        />
      </div>

      <div>
        <label className="mb-1 block text-xs font-medium text-[var(--text-secondary)]">
          {platform === 'douyin' ? '抖音 OpenID（授权后自动回填或手动录入）' : '视频号档案标识 / 微信号'}
        </label>
        <input
          type="text"
          value={openId}
          onChange={(e) => setOpenId(e.target.value)}
          placeholder="例如：dy_open_xxx 或 sph_brand_01"
          className="studio-input w-full rounded-xl px-3 py-2 font-mono text-xs"
        />
      </div>

      {platform === 'douyin' && (
        <div>
          <label className="mb-1 block text-xs font-medium text-[var(--text-secondary)]">开放平台 Client Key</label>
          <input
            type="text"
            value={clientKey}
            onChange={(e) => setClientKey(e.target.value)}
            placeholder="抖音开放平台应用 Client Key"
            className="studio-input w-full rounded-xl px-3 py-2 font-mono text-xs"
          />
        </div>
      )}

      <button
        type="submit"
        disabled={submitting}
        className="w-full rounded-xl bg-[var(--accent)] py-2 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
      >
        {submitting ? '保存中...' : platform === 'douyin' ? '保存并绑定抖音账号' : '创建视频号人工档案'}
      </button>
    </form>
  );
};
