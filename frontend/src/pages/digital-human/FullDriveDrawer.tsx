import React, { useEffect, useState } from 'react';
import { CheckCircle2, Download, KeyRound, Loader2, Search, X } from 'lucide-react';
import { api, getAuthToken } from '@/lib/api';
import { useEscapeKey } from '@/lib/useEscapeKey';
import { normalizeMediaUrl, type AvatarChannel } from './types';

interface FullDriveDrawerProps {
  mode: 'channels' | 'lookup' | null;
  lastTaskId?: string;
  onClose: () => void;
}

export const FullDriveDrawer: React.FC<FullDriveDrawerProps> = ({ mode, lastTaskId, onClose }) => {
  const [mainUrl, setMainUrl] = useState('https://a.apivip.vip');
  const [mainProto, setMainProto] = useState<'chuangxiang_v2' | 'legacy_avatar'>('chuangxiang_v2');
  const [mainKey, setMainKey] = useState('');
  const [mainMask, setMainMask] = useState('');
  const [relayUrl, setRelayUrl] = useState('https://api.cnsora2.com');
  const [relayProto, setRelayProto] = useState<'chuangxiang_v2' | 'legacy_avatar'>('chuangxiang_v2');
  const [relayKey, setRelayKey] = useState('');
  const [relayMask, setRelayMask] = useState('');
  const [relayTtsUrl, setRelayTtsUrl] = useState('');
  const [relayTtsKey, setRelayTtsKey] = useState('');
  const [relayTtsMask, setRelayTtsMask] = useState('');
  const [clearRelayTtsKey, setClearRelayTtsKey] = useState(false);
  const [defaultCh, setDefaultCh] = useState<'main' | 'relay'>('main');
  const [saving, setSaving] = useState(false);
  const [savedMsg, setSavedMsg] = useState<string | null>(null);

  const [remoteId, setRemoteId] = useState('');
  const [lookupCh, setLookupCh] = useState<'' | 'main' | 'relay'>('');
  const [lookupLoading, setLookupLoading] = useState(false);
  const [lookupResult, setLookupResult] = useState<Record<string, unknown> | null>(null);
  const [lookupErr, setLookupErr] = useState<string | null>(null);

  useEscapeKey(Boolean(mode), onClose);

  useEffect(() => {
    if (mode === 'lookup' && !remoteId && lastTaskId) {
      setRemoteId(lastTaskId);
    }
  }, [mode, lastTaskId, remoteId]);

  useEffect(() => {
    if (mode !== 'channels') return;
    api
      .get<AvatarChannel[] | { channels?: AvatarChannel[]; items?: AvatarChannel[] }>('/api/v1/digital-human/channels')
      .then((res) => {
        const list = Array.isArray(res) ? res : res?.channels ?? res?.items ?? [];
        list.forEach((ch) => {
          if (ch.channel_type === 'main') {
            if (ch.base_url) setMainUrl(ch.base_url);
            if (ch.protocol) setMainProto(ch.protocol);
            setMainMask(ch.api_key_masked || (ch.has_api_key ? '已加密配置' : ''));
            if (ch.is_default) setDefaultCh('main');
          } else if (ch.channel_type === 'relay') {
            if (ch.base_url) setRelayUrl(ch.base_url);
            if (ch.protocol) setRelayProto(ch.protocol);
            setRelayMask(ch.api_key_masked || (ch.has_api_key ? '已加密配置' : ''));
            const ttsBase = ch.tts_base_url || (typeof ch.extra_config?.tts_base_url === 'string' ? ch.extra_config.tts_base_url : '');
            if (ttsBase) setRelayTtsUrl(ttsBase);
            setRelayTtsMask(ch.tts_api_key_masked || (ch.has_tts_api_key ? '已加密配置' : ''));
            setClearRelayTtsKey(false);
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
          { channel_type: 'main', protocol: mainProto, base_url: mainUrl.trim(), api_key: mainKey.trim(), is_default: defaultCh === 'main' },
          {
            channel_type: 'relay',
            protocol: relayProto,
            base_url: relayUrl.trim(),
            api_key: relayKey.trim(),
            is_default: defaultCh === 'relay',
            tts_base_url: relayTtsUrl.trim(),
            tts_api_key: relayTtsKey.trim(),
            clear_tts_key: clearRelayTtsKey,
            extra_config: { tts_base_url: relayTtsUrl.trim() },
          },
        ],
      });
      setMainKey('');
      setRelayKey('');
      setRelayTtsKey('');
      setClearRelayTtsKey(false);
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
        lookupCh ? { query: { channel_type: lookupCh } } : undefined,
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
              {mode === 'channels' ? '全驱数字人 API 渠道设置' : '我的任务（按任务编号查回与另存）'}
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
                支持「云端主通道」与「云端扩展通道」（可选配音与声纹独立密钥）双渠道加密托管；若未填写 Key，提交任务时将自动使用本地全驱引擎。
              </div>

              {([
                { key: 'main' as const, title: '云端主通道', url: mainUrl, setUrl: setMainUrl, proto: mainProto, setProto: setMainProto, secret: mainKey, setSecret: setMainKey, mask: mainMask },
                { key: 'relay' as const, title: '云端扩展通道', url: relayUrl, setUrl: setRelayUrl, proto: relayProto, setProto: setRelayProto, secret: relayKey, setSecret: setRelayKey, mask: relayMask },
              ]).map((ch) => (
                <div key={ch.key} className="space-y-2.5 rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-4">
                  <div className="flex items-center justify-between">
                    <span className="text-xs font-semibold text-[var(--text-primary)]">{ch.title}</span>
                    <label className="flex items-center gap-1.5 text-[11px] text-[var(--avatar-accent)]">
                      <input type="radio" checked={defaultCh === ch.key} onChange={() => setDefaultCh(ch.key)} className="accent-[var(--avatar-accent)]" />
                      <span>设为优先通道</span>
                    </label>
                  </div>
                  <select value={ch.proto} onChange={(e) => ch.setProto(e.target.value as 'chuangxiang_v2' | 'legacy_avatar')} className="studio-input w-full rounded-xl px-3 py-1.5 text-xs">
                    <option value="chuangxiang_v2">协议：云端标准 V2（/v1/videos · 推荐）</option>
                    <option value="legacy_avatar">协议：Legacy 兼容（/v1/avatar/tasks）</option>
                  </select>
                  <input type="url" value={ch.url} onChange={(e) => ch.setUrl(e.target.value)} placeholder="Base URL" className="studio-input w-full rounded-xl px-3 py-2 font-mono text-xs" />
                  <input type="password" value={ch.secret} onChange={(e) => ch.setSecret(e.target.value)} placeholder={ch.mask ? `当前已加密：${ch.mask}（留空保持原密钥）` : '输入 API Key（留空使用本地引擎）'} className="studio-input w-full rounded-xl px-3 py-2 font-mono text-xs" />
                  {ch.key === 'relay' && (
                    <div className="space-y-2 border-t border-[var(--border-subtle)] pt-2.5">
                      <div className="flex items-center justify-between text-[11px]">
                        <span className="font-medium text-[var(--text-secondary)]">可选：配音与声纹独立密钥</span>
                        {relayTtsMask && (
                          <button
                            type="button"
                            onClick={() => setClearRelayTtsKey((v) => !v)}
                            className={`text-[10px] ${clearRelayTtsKey ? 'font-semibold text-[var(--status-err)]' : 'text-[var(--text-muted)] hover:text-[var(--status-err)]'}`}
                          >
                            {clearRelayTtsKey ? '保存时清除配音密钥（点此取消）' : '清除独立密钥'}
                          </button>
                        )}
                      </div>
                      <input
                        type="url"
                        value={relayTtsUrl}
                        onChange={(e) => setRelayTtsUrl(e.target.value)}
                        placeholder="可选：配音/声纹服务 Base URL（留空复用扩展通道地址）"
                        className="studio-input w-full rounded-xl px-3 py-1.5 font-mono text-xs"
                      />
                      <input
                        type="password"
                        value={relayTtsKey}
                        onChange={(e) => { setRelayTtsKey(e.target.value); setClearRelayTtsKey(false); }}
                        placeholder={relayTtsMask ? `配音/声纹密钥已加密：${relayTtsMask}（留空保持原值）` : '可选：配音 / 声纹独立 API Key'}
                        className="studio-input w-full rounded-xl px-3 py-1.5 font-mono text-xs"
                      />
                    </div>
                  )}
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
              <div className="flex flex-wrap gap-2">
                <input type="text" value={remoteId} onChange={(e) => setRemoteId(e.target.value)} placeholder="如 tsk_xxxx 或 remote_id..." className="studio-input min-w-[160px] flex-1 rounded-xl px-3 py-2 font-mono text-xs" />
                <select value={lookupCh} onChange={(e) => setLookupCh(e.target.value as '' | 'main' | 'relay')} className="studio-input rounded-xl px-2.5 py-2 text-xs">
                  <option value="">自动通道</option>
                  <option value="main">云端主通道</option>
                  <option value="relay">云端扩展通道</option>
                </select>
                <button type="submit" disabled={lookupLoading} className="rounded-xl bg-[var(--avatar-accent)] px-4 py-2 text-xs font-semibold text-[var(--accent-fg)]">
                  {lookupLoading ? '查询中' : '反查'}
                </button>
              </div>
              {lookupErr && <div className="rounded-xl bg-[var(--status-err-soft)] px-3 py-2 text-xs text-[var(--status-err)]">{lookupErr}</div>}
              {lookupResult && (() => {
                const rawUrl = String(lookupResult.video_url || (lookupResult.result as Record<string, unknown> | undefined)?.video_url || '');
                const aid = String(lookupResult.output_asset_id || '');
                const baseVideo = normalizeMediaUrl(rawUrl) || (aid ? `/api/v1/assets/${encodeURIComponent(aid)}/download?inline=1` : '');
                const token = getAuthToken();
                const playUrl = baseVideo.startsWith('/api/v1/assets/') && token && !baseVideo.includes('token=')
                  ? `${baseVideo}${baseVideo.includes('?') ? '&' : '?'}token=${encodeURIComponent(token)}`
                  : baseVideo;
                const statusStr = String(lookupResult.status || (lookupResult.remote_data as Record<string, unknown> | undefined)?.status || 'unknown');
                const pct = Number(lookupResult.progress ?? (lookupResult.remote_data as Record<string, unknown> | undefined)?.progress ?? 0);
                return (
                  <div className="space-y-3">
                    <div className="flex items-center justify-between rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-2.5 text-xs">
                      <span className="font-medium text-[var(--text-primary)]">状态：{statusStr}</span>
                      <span className="font-mono text-[var(--avatar-accent)]">{pct}%</span>
                    </div>
                    {playUrl && (
                      <div className="space-y-2 rounded-xl border border-[var(--avatar-border)] bg-[var(--bg-elevated)] p-3">
                        <video src={playUrl} controls className="max-h-60 w-full rounded-lg bg-[var(--bg-input)] object-contain" />
                        <div className="flex items-center justify-between gap-2">
                          <span className="text-[11px] text-[var(--text-muted)]">云端链接有时效，请及时保存本地副本</span>
                          <a href={playUrl} download={`full-drive-${remoteId.trim() || 'video'}.mp4`} target="_blank" rel="noreferrer" className="inline-flex items-center gap-1 rounded-lg bg-[var(--avatar-accent)] px-3 py-1.5 text-xs font-semibold text-[var(--accent-fg)]">
                            <Download className="h-3.5 w-3.5" /> 打开成片并另存为
                          </a>
                        </div>
                      </div>
                    )}
                    <pre className="overflow-x-auto rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-3.5 font-mono text-[11px] text-[var(--text-primary)]">
                      {JSON.stringify(lookupResult, null, 2)}
                    </pre>
                  </div>
                );
              })()}
            </form>
          )}
        </div>
      </div>
    </div>
  );
};
