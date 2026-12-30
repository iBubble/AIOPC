import React, { useEffect, useState } from 'react';
import { Activity, Eye, EyeOff, Save } from 'lucide-react';
import { api } from '@/lib/api';
import { CALLBACK_PUBLIC_URL } from './constants';
import { NoticeBanner } from './NoticeBanner';
import { ChannelCallbackBar } from './ChannelCallbackBar';
import type { KfChannelConfig, KfChannelTestResult, KfChannelUpdatePayload, NoticeState } from './types';

interface ChannelConfigTabProps {
  config: KfChannelConfig;
  saving: boolean;
  onSave: (patch: KfChannelUpdatePayload) => Promise<void>;
}

/** 02-4 渠道接入：公网回调展示、企业微信加密凭据表单与连接探活测试 */
export const ChannelConfigTab: React.FC<ChannelConfigTabProps> = ({ config, saving, onSave }) => {
  const [corpId, setCorpId] = useState(config.corp_id);
  const [openKfId, setOpenKfId] = useState(config.open_kfid);
  const [wechatOpenAppId, setWechatOpenAppId] = useState(config.wechat_open_appid ?? '');
  const [wechatOpenSecret, setWechatOpenSecret] = useState('');
  const [secret, setSecret] = useState('');
  const [callbackToken, setCallbackToken] = useState('');
  const [aesKey, setAesKey] = useState('');
  const [showSecrets, setShowSecrets] = useState(false);
  const [testing, setTesting] = useState(false);
  const [testResult, setTestResult] = useState<KfChannelTestResult | null>(null);
  const [notice, setNotice] = useState<NoticeState | null>(null);

  useEffect(() => {
    setCorpId(config.corp_id);
    setOpenKfId(config.open_kfid);
    setWechatOpenAppId(config.wechat_open_appid ?? '');
  }, [config.corp_id, config.open_kfid, config.wechat_open_appid]);
  const aesValid = aesKey.trim() === '' || aesKey.trim().length === 43;

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!aesValid) { setNotice({ tone: 'err', text: 'EncodingAESKey 长度必须严格为 43 位字符（或留空保持原值）' }); return; }
    await onSave({
      corp_id: corpId.trim(),
      open_kfid: openKfId.trim(),
      wechat_open_appid: wechatOpenAppId.trim(),
      ...(wechatOpenSecret.trim() ? { wechat_open_secret: wechatOpenSecret.trim() } : {}),
      ...(secret.trim() ? { secret: secret.trim() } : {}),
      ...(callbackToken.trim() ? { callback_token: callbackToken.trim() } : {}),
      ...(aesKey.trim() ? { encoding_aes_key: aesKey.trim() } : {}),
    });
    setSecret(''); setCallbackToken(''); setAesKey(''); setWechatOpenSecret('');
  };

  const handleTest = async () => {
    setTesting(true);
    const start = performance.now();
    try {
      // 遵循说明书 p.13：「测试微信连接」先保存当前设置再验证企业官方凭证
      await onSave({
        corp_id: corpId.trim(),
        open_kfid: openKfId.trim(),
        wechat_open_appid: wechatOpenAppId.trim(),
        ...(wechatOpenSecret.trim() ? { wechat_open_secret: wechatOpenSecret.trim() } : {}),
        ...(secret.trim() ? { secret: secret.trim() } : {}),
        ...(callbackToken.trim() ? { callback_token: callbackToken.trim() } : {}),
        ...(aesKey.trim() ? { encoding_aes_key: aesKey.trim() } : {}),
      });
      setSecret(''); setCallbackToken(''); setAesKey(''); setWechatOpenSecret('');
      const res = await api.post<KfChannelTestResult>('/api/v1/kf/channel/test', { corp_id: corpId.trim(), open_kfid: openKfId.trim() });
      const latency = res.latency_ms ?? Math.round(performance.now() - start);
      const isOk = Boolean(res.connected ?? res.ok);
      const detail = res.error || res.message || (res.errmsg && res.errmsg !== 'ok' ? `${res.errmsg} (${res.errcode ?? ''})` : isOk ? '企业微信凭证校验通过，回调通道畅通' : '企业微信鉴权校验未通过');
      setTestResult({ ok: isOk, latency_ms: latency, message: detail });
      setNotice({ tone: isOk ? 'ok' : 'err', text: `测试微信连接完成（${latency}ms）：${detail}` });
    } catch (err) {
      const latency = Math.round(performance.now() - start);
      const msg = err instanceof Error ? err.message : '连接测试失败';
      setTestResult({ ok: false, latency_ms: latency, message: msg });
      setNotice({ tone: 'err', text: msg });
    } finally {
      setTesting(false);
    }
  };

  const pwdType = showSecrets ? 'text' : 'password';

  return (
    <div className="space-y-4">
      <NoticeBanner notice={notice} onClose={() => setNotice(null)} />
      <ChannelCallbackBar callbackUrl={config.callback_url || CALLBACK_PUBLIC_URL} onCopyFailed={() => setNotice({ tone: 'warn', text: '剪贴板受限，请手动选中回调地址复制' })} />

      <form onSubmit={(e) => void handleSubmit(e)} className="studio-card space-y-4 rounded-2xl p-5">
        <div className="flex items-center justify-between">
          <h3 className="text-sm font-semibold text-[var(--text-primary)]">企业微信凭证配置（AES-256-GCM 密文托管）</h3>
          <button type="button" onClick={() => setShowSecrets((v) => !v)} className="inline-flex items-center gap-1 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)]">
            {showSecrets ? <EyeOff className="h-3.5 w-3.5" /> : <Eye className="h-3.5 w-3.5" />}
            <span>{showSecrets ? '隐藏密钥输入' : '显示密钥输入'}</span>
          </button>
        </div>

        <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
          <div>
            <label className="mb-1 block text-xs font-medium text-[var(--text-secondary)]">企业 ID（CorpID）</label>
            <input type="text" value={corpId} onChange={(e) => setCorpId(e.target.value)} placeholder="wwxxxxxxxxxxxxxxxx" className="studio-input w-full rounded-xl px-3 py-2 font-mono text-xs" />
          </div>
          <div>
            <label className="mb-1 block text-xs font-medium text-[var(--text-secondary)]">客服账号 ID（OpenKFID）</label>
            <input type="text" value={openKfId} onChange={(e) => setOpenKfId(e.target.value)} placeholder="wkxxxxxxxxxxxxxxxx" className="studio-input w-full rounded-xl px-3 py-2 font-mono text-xs" />
          </div>
          <div>
            <label className="mb-1 flex items-center justify-between text-xs font-medium text-[var(--text-secondary)]">
              <span>客服应用 Secret</span>
              {config.has_secret && <span className="text-[11px] text-[var(--status-ok)]">已配置（{config.secret_masked || '****'}）</span>}
            </label>
            <input type={pwdType} value={secret} onChange={(e) => setSecret(e.target.value)} placeholder={config.has_secret ? '已配置，留空保持原值' : '请输入企业微信客服应用 Secret'} className="studio-input w-full rounded-xl px-3 py-2 font-mono text-xs" />
          </div>
          <div>
            <label className="mb-1 flex items-center justify-between text-xs font-medium text-[var(--text-secondary)]">
              <span>回调验签 Token（Callback Token）</span>
              {config.has_callback_token && <span className="text-[11px] text-[var(--status-ok)]">已配置</span>}
            </label>
            <input type={pwdType} value={callbackToken} onChange={(e) => setCallbackToken(e.target.value)} placeholder={config.has_callback_token ? '已配置，留空保持原值' : '请输入企业微信后台生成的 Token'} className="studio-input w-full rounded-xl px-3 py-2 font-mono text-xs" />
          </div>
        </div>

        <div>
          <label className="mb-1 flex items-center justify-between text-xs font-medium text-[var(--text-secondary)]">
            <span>消息加解密密钥（EncodingAESKey · 严格 43 位）</span>
            <span className={`font-mono text-[11px] ${aesValid ? 'text-[var(--text-muted)]' : 'text-[var(--status-err)]'}`}>
              {aesKey ? `${aesKey.trim().length} / 43 位` : config.has_encoding_aes_key ? '已配置，留空保持原值' : '43 位字母数字'}
            </span>
          </label>
          <input type={pwdType} value={aesKey} onChange={(e) => setAesKey(e.target.value)} placeholder={config.has_encoding_aes_key ? '已配置，留空保持原值' : '请输入 43 位 EncodingAESKey'} className="studio-input w-full rounded-xl px-3 py-2 font-mono text-xs" />
        </div>

        <div className="grid grid-cols-1 gap-4 border-t border-[var(--border-subtle)] pt-4 md:grid-cols-2">
          <div>
            <label className="mb-1 block text-xs font-medium text-[var(--text-secondary)]">微信开放平台 AppID（供网页扫码绑定）</label>
            <input type="text" value={wechatOpenAppId} onChange={(e) => setWechatOpenAppId(e.target.value)} placeholder="wxxxxxxxxxxxxxxxxx" className="studio-input w-full rounded-xl px-3 py-2 font-mono text-xs" />
          </div>
          <div>
            <label className="mb-1 flex items-center justify-between text-xs font-medium text-[var(--text-secondary)]">
              <span>微信开放平台 AppSecret</span>
              {config.has_wechat_open_secret && <span className="text-[11px] text-[var(--status-ok)]">已配置</span>}
            </label>
            <input type={pwdType} value={wechatOpenSecret} onChange={(e) => setWechatOpenSecret(e.target.value)} placeholder={config.has_wechat_open_secret ? '已配置，留空保持原值' : '请输入开放平台网站应用 AppSecret'} className="studio-input w-full rounded-xl px-3 py-2 font-mono text-xs" />
          </div>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-3 pt-2">
          {testResult ? (
            <div className={`inline-flex items-center gap-2 rounded-lg px-3 py-1.5 text-xs ${testResult.ok ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]'}`}>
              <Activity className="h-3.5 w-3.5" /><span>{testResult.message}（{testResult.latency_ms ?? 0}ms）</span>
            </div>
          ) : (
            <span className="text-xs text-[var(--text-muted)]">
              所有敏感凭据留空提交将保留加密原值
              {config.last_sync_at ? ` · 最近同步：${config.last_sync_at}` : ''}
            </span>
          )}
          <div className="flex items-center gap-2">
            <button type="button" disabled={testing || !aesValid} onClick={() => void handleTest()} className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border-strong)] bg-[var(--bg-elevated)] px-3.5 py-2 text-xs font-medium text-[var(--text-primary)] disabled:opacity-50">
              <Activity className="h-3.5 w-3.5 text-[var(--accent)]" /><span>{testing ? '测试中...' : '测试微信连接'}</span>
            </button>
            <button type="submit" disabled={saving || !aesValid} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
              <Save className="h-3.5 w-3.5" /><span>{saving ? '保存中...' : '保存渠道配置'}</span>
            </button>
          </div>
        </div>
      </form>
    </div>
  );
};
