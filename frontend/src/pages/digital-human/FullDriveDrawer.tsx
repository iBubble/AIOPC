import React, { useEffect, useState } from 'react';
import { CheckCircle2, KeyRound, Loader2, Search, X } from 'lucide-react';
import { api } from '@/lib/api';
import { useEscapeKey } from '@/lib/useEscapeKey';
import type { AvatarChannel } from './types';

interface FullDriveDrawerProps {
  mode: 'channels' | 'lookup' | null;
  onClose: () => void;
}

export const FullDriveDrawer: React.FC<FullDriveDrawerProps> = ({ mode, onClose }) => {
  const [mainUrl, setMainUrl] = useState('https://a.apivip.vip');
  const [mainKey, setMainKey] = useState('');
  const [mainMask, setMainMask] = useState('');
  const [relayUrl, setRelayUrl] = useState('https://api.cnsora2.com');
  const [relayKey, setRelayKey] = useState('');
  const [relayMask, setRelayMask] = useState('');
  const [defaultCh, setDefaultCh] = useState<'main' | 'relay'>('main');
  const [saving, setSaving] = useState(false);
  const [savedMsg, setSavedMsg] = useState<string | null>(null);

  const [remoteId, setRemoteId] = useState('');
  const [lookupLoading, setLookupLoading] = useState(false);
  const [lookupResult, setLookupResult] = useState<Record<string, unknown> | null>(null);
  const [lookupErr, setLookupErr] = useState<string | null>(null);

  useEscapeKey(Boolean(mode), onClose);

  useEffect(() => {
    if (mode !== 'channels') return;
    api
      .get<AvatarChannel[] | { channels?: AvatarChannel[]; items?: AvatarChannel[] }>('/api/v1/digital-human/channels')
      .then((res) => {
        const list = Array.isArray(res) ? res : res?.channels ?? res?.items ?? [];
        list.forEach((ch) => {
          if (ch.channel_type === 'main') {
            if (ch.base_url) setMainUrl(ch.base_url);
            setMainMask(ch.api_key_masked || (ch.has_api_key ? '已加密配置' : ''));
            if (ch.is_default) setDefaultCh('main');
          } else if (ch.channel_type === 'relay') {
            if (ch.base_url) setRelayUrl(ch.base_url);
            setRelayMask(ch.api_key_masked || (ch.has_api_key ? '已加密配置' : ''));
            if (ch.is_default) setDefaultCh('relay');
          }
        });
      })
      .catch(() => {
        // 首次使用保持默认地址
      });
  }, [mode]);

  if (!mode) return null;

  const saveChannels = async (ev: React.FormEvent) => {
    ev.preventDefault();
    setSaving(true);
    setSavedMsg(null);
    try {
      await api.put('/api/v1/digital-human/channels', {
        channels: [
          { channel_type: 'main', base_url: mainUrl.trim(), api_key: mainKey.trim(), is_default: defaultCh === 'main' },
          { channel_type: 'relay', base_url: relayUrl.trim(), api_key: relayKey.trim(), is_default: defaultCh === 'relay' },
        ],
      });
      setMainKey('');
      setRelayKey('');
      setSavedMsg('渠道配置已通过 AES-256-GCM 加密保存（留空字段已保留原密钥）');
    } catch (e) {
      setSavedMsg(e instanceof Error ? e.message : '保存渠道配置失败');
    } finally {
      setSaving(false);
    }
  };

  const runLookup = async (ev: React.FormEvent) => {
    ev.preventDefault();
    if (!remoteId.trim()) return;
    setLookupLoading(true);
    setLookupErr(null);
    setLookupResult(null);
    try {
      const data = await api.get<Record<string, unknown>>(
        `/api/v1/digital-human/full-drive/tasks/${encodeURIComponent(remoteId.trim())}`,
      );
      setLookupResult(data);
    } catch (e) {
      setLookupErr(e instanceof Error ? e.message : '未查询到该云端任务号');
    } finally {
      setLookupLoading(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex justify-end bg-[var(--bg-overlay)] backdrop-blur-xs">
      <div className="flex h-full w-full max-w-md flex-col border-l border-[var(--border-subtle)] bg-[var(--bg-surface)] shadow-[var(--shadow-popover)]">
        <div className="flex items-center justify-between border-b border-[var(--border-subtle)] px-5 py-4">
          <div className="flex items-center gap-2">
            {mode === 'channels' ? <KeyRound className="h-4 w-4 text-[var(--avatar-accent)]" /> : <Search className="h-4 w-4 text-[var(--avatar-accent)]" />}
            <h3 className="text-sm font-semibold text-[var(--text-primary)]">
              {mode === 'channels' ? '全驱数字人 API 渠道设置' : '我的任务反查（Remote Task ID）'}
            </h3>
          </div>
          <button type="button" onClick={onClose} className="rounded-lg p-1 text-[var(--text-muted)] hover:bg-[var(--bg-hover)]">
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="flex-1 overflow-y-auto p-5">
          {mode === 'channels' ? (
            <form onSubmit={saveChannels} className="space-y-4">
              <div className="rounded-xl border border-[var(--avatar-border)] bg-[var(--avatar-surface)] p-3 text-xs text-[var(--text-secondary)]">
                支持主站（a.apivip.vip）与中转站（api.cnsora2.com）双渠道加密托管；若未填写 Key，提交任务时将自动使用本地全驱引擎。
              </div>

              {([
                { key: 'main' as const, title: '官方主站渠道', url: mainUrl, setUrl: setMainUrl, secret: mainKey, setSecret: setMainKey, mask: mainMask },
                { key: 'relay' as const, title: '高速中转站渠道', url: relayUrl, setUrl: setRelayUrl, secret: relayKey, setSecret: setRelayKey, mask: relayMask },
              ]).map((ch) => (
                <div key={ch.key} className="space-y-2.5 rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-4">
                  <div className="flex items-center justify-between">
                    <span className="text-xs font-semibold text-[var(--text-primary)]">{ch.title}</span>
                    <label className="flex items-center gap-1.5 text-[11px] text-[var(--avatar-accent)]">
                      <input type="radio" checked={defaultCh === ch.key} onChange={() => setDefaultCh(ch.key)} className="accent-[var(--avatar-accent)]" />
                      <span>设为优先渠道</span>
                    </label>
                  </div>
                  <input type="url" value={ch.url} onChange={(e) => ch.setUrl(e.target.value)} placeholder="Base URL" className="studio-input w-full rounded-xl px-3 py-2 font-mono text-xs" />
                  <input type="password" value={ch.secret} onChange={(e) => ch.setSecret(e.target.value)} placeholder={ch.mask ? `当前已加密：${ch.mask}（留空保持原密钥）` : '输入 API Key（留空使用本地引擎）'} className="studio-input w-full rounded-xl px-3 py-2 font-mono text-xs" />
                </div>
              ))}

              {savedMsg && (
                <div className="flex items-center gap-2 rounded-xl bg-[var(--status-ok-soft)] px-3 py-2 text-xs text-[var(--status-ok)]">
                  <CheckCircle2 className="h-4 w-4 shrink-0" />
                  <span>{savedMsg}</span>
                </div>
              )}

              <button type="submit" disabled={saving} className="flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--avatar-accent)] py-2.5 text-xs font-semibold text-[var(--accent-fg)] disabled:opacity-50">
                {saving && <Loader2 className="h-4 w-4 animate-spin" />}
                <span>加密保存渠道设置</span>
              </button>
            </form>
          ) : (
            <form onSubmit={runLookup} className="space-y-4">
              <p className="text-xs text-[var(--text-secondary)]">
                输入全驱任务编号（云端 Remote ID 或本地任务 ID），实时同步最新渲染状态与成片下载地址。
              </p>
              <div className="flex gap-2">
                <input type="text" value={remoteId} onChange={(e) => setRemoteId(e.target.value)} placeholder="如 tsk_xxxx 或 remote_id..." className="studio-input flex-1 rounded-xl px-3 py-2 font-mono text-xs" />
                <button type="submit" disabled={lookupLoading} className="rounded-xl bg-[var(--avatar-accent)] px-4 py-2 text-xs font-semibold text-[var(--accent-fg)]">
                  {lookupLoading ? '查询中' : '反查'}
                </button>
              </div>
              {lookupErr && <div className="rounded-xl bg-[var(--status-err-soft)] px-3 py-2 text-xs text-[var(--status-err)]">{lookupErr}</div>}
              {lookupResult && (
                <pre className="overflow-x-auto rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-3.5 font-mono text-xs text-[var(--text-primary)]">
                  {JSON.stringify(lookupResult, null, 2)}
                </pre>
              )}
            </form>
          )}
        </div>
      </div>
    </div>
  );
};
