import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { Cloud, KeyRound, Loader2, Play, RefreshCw, Search, ShieldAlert } from 'lucide-react';
import { Link } from 'react-router-dom';
import { SplitScrollGrid, SplitScrollPane } from '@/components/common/SplitScrollLayout';
import { useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import { VolcSynthesizePanel } from './VolcSynthesizePanel';
import type { VolcVoiceItem } from './types';

interface VolcCatalogTabProps {
  onSynced: () => void;
  onNotify: (msg: string) => void;
}

interface VolcCatalogMeta {
  configured: boolean;
  hasAppId: boolean;
  maskedKey: string;
  authMode?: string;
  total: number;
  counts?: { tts2?: number; tts2_sichuan_variants?: number; tts1_dialect?: number };
}

function normalizeVolcCatalog(raw: unknown): { items: VolcVoiceItem[]; meta: VolcCatalogMeta } {
  const obj = raw && typeof raw === 'object' && !Array.isArray(raw) ? (raw as Record<string, unknown>) : {};
  const arr = Array.isArray(raw)
    ? raw
    : Array.isArray(obj.items)
      ? obj.items
      : Array.isArray(obj.voices)
        ? obj.voices
        : [];
  const items: VolcVoiceItem[] = arr.map((item, idx) => {
    const o = (item || {}) as Record<string, unknown>;
    const speakerId = String(o.speaker_id ?? o.voiceType ?? o.voice_type ?? o.id ?? `volc_${idx}`);
    const verRaw = String(o.tts_version ?? o.modelVersion ?? o.version ?? '2.0').replace(/^TTS\s*/i, '');
    return {
      id: String(o.id ?? speakerId),
      speakerId,
      name: String(o.name ?? o.label ?? speakerId),
      version: verRaw.includes('1.0') ? 'TTS 1.0' : 'TTS 2.0',
      resourceId: typeof o.resourceId === 'string' ? o.resourceId : typeof o.resource_id === 'string' ? o.resource_id : undefined,
      usage: String(o.use_case ?? o.usage ?? o.category ?? o.scene ?? '通用播报'),
      dialect: String(o.dialect ?? o.language ?? '普通话'),
      language: typeof o.language === 'string' ? o.language : undefined,
      gender: typeof o.gender === 'string' ? o.gender : undefined,
      recommended: Boolean(o.recommended),
      tags: Array.isArray(o.tags) ? o.tags.map(String) : [],
      sampleText: typeof o.sample_text === 'string' ? o.sample_text : undefined,
      previewUrl: typeof o.preview_url === 'string' ? o.preview_url : typeof o.sample_url === 'string' ? o.sample_url : undefined,
      description: typeof o.description === 'string' ? o.description : undefined,
    };
  });
  const countsObj = (obj.counts && typeof obj.counts === 'object' ? obj.counts : undefined) as VolcCatalogMeta['counts'];
  return {
    items,
    meta: {
      configured: Boolean(obj.configured),
      hasAppId: Boolean(obj.has_app_id),
      maskedKey: typeof obj.api_key_masked === 'string' ? obj.api_key_masked : '',
      authMode: typeof obj.auth_mode === 'string' ? obj.auth_mode : undefined,
      total: Number(obj.total ?? items.length),
      counts: countsObj,
    },
  };
}

/** 火山云音色 V3 目录：关键词 / 用途 / 方言 / 版本（TTS 1.0 & 2.0）检索 + 合成入库 */
export const VolcCatalogTab: React.FC<VolcCatalogTabProps> = ({ onSynced, onNotify }) => {
  const [items, setItems] = useState<VolcVoiceItem[]>([]);
  const [meta, setMeta] = useState<VolcCatalogMeta>({ configured: false, hasAppId: false, maskedKey: '', total: 0 });
  const [loading, setLoading] = useState(true);
  const [errorMsg, setErrorMsg] = useState('');
  const [keyword, setKeyword] = useState('');
  const [usage, setUsage] = useState('全部');
  const [dialect, setDialect] = useState('全部');
  const [version, setVersion] = useState<'all' | 'TTS 1.0' | 'TTS 2.0'>('all');
  const [selected, setSelected] = useState<VolcVoiceItem | null>(null);

  const loadCatalog = useCallback(async () => {
    setLoading(true);
    setErrorMsg('');
    try {
      const res = await api.get<unknown>('/api/v1/voices/volc-catalog');
      const parsed = normalizeVolcCatalog(res);
      setItems(parsed.items);
      setMeta(parsed.meta);
      setSelected((prev) => prev ?? parsed.items[0] ?? null);
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '加载火山豆包云音色 V3 目录失败');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadCatalog();
  }, [loadCatalog]);

  useAuthRefresh(() => void loadCatalog());

  const usageOptions = useMemo(() => ['全部', ...Array.from(new Set(items.map((i) => i.usage)))], [items]);
  const dialectOptions = useMemo(() => ['全部', ...Array.from(new Set(items.map((i) => i.dialect)))], [items]);

  const filtered = useMemo(() => {
    const q = keyword.trim().toLowerCase();
    return items.filter((item) => {
      if (usage !== '全部' && item.usage !== usage) return false;
      if (dialect !== '全部' && item.dialect !== dialect) return false;
      if (version !== 'all' && !item.version.toLowerCase().includes(version.replace('TTS ', '').toLowerCase())) return false;
      if (!q) return true;
      return `${item.name} ${item.speakerId} ${item.usage} ${item.dialect} ${(item.tags || []).join(' ')} ${item.description || ''}`
        .toLowerCase()
        .includes(q);
    });
  }, [items, keyword, usage, dialect, version]);

  return (
    <SplitScrollGrid breakpoint="lg" gap="5">
      <SplitScrollPane as="section" className="space-y-4 lg:col-span-8">
        {/* 双鉴权状态与官方目录统计提示栏 */}
        <div className="studio-card flex flex-wrap items-center justify-between gap-2.5 rounded-2xl px-4 py-3 text-xs">
          <div className="flex flex-wrap items-center gap-2">
            <span className={`inline-flex items-center gap-1 rounded-full px-2.5 py-0.5 font-medium ${meta.configured ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]'}`}>
              {meta.configured ? <KeyRound className="h-3 w-3" /> : <ShieldAlert className="h-3 w-3" />}
              <span>
                {meta.configured
                  ? `火山 V3 已配置（${meta.hasAppId ? '双字段 AppID + AccessKey' : '新版 x-api-key'} ${meta.maskedKey}）`
                  : '尚未配置火山凭据（支持新版 x-api-key 或旧版 X-Api-App-Id + X-Api-Access-Key 双鉴权）'}
              </span>
            </span>
            <span className="font-mono text-[11px] text-[var(--text-muted)]">
              显示 {filtered.length} / {items.length} 条
              {meta.counts ? `（2.0:${meta.counts.tts2 ?? 0} · 四川变体:${meta.counts.tts2_sichuan_variants ?? 0} · 1.0方言:${meta.counts.tts1_dialect ?? 0}）` : ''}
            </span>
          </div>
          <Link to="/api-config" className="text-[11px] font-medium text-[var(--accent)] hover:underline">
            前往 API 接入配置 →
          </Link>
        </div>

        <div className="studio-card space-y-3 rounded-2xl p-4">
          <div className="flex flex-wrap items-center gap-2">
            <div className="relative min-w-[180px] flex-1">
              <Search className="pointer-events-none absolute top-1/2 left-3 h-3.5 w-3.5 -translate-y-1/2 text-[var(--text-muted)]" />
              <input
                type="text"
                value={keyword}
                onChange={(e) => setKeyword(e.target.value)}
                placeholder="搜索火山音色名、Speaker ID 或场景..."
                className="studio-input w-full rounded-xl py-1.5 pr-3 pl-8 text-xs"
              />
            </div>
            <select value={usage} onChange={(e) => setUsage(e.target.value)} className="studio-input rounded-xl px-2.5 py-1.5 text-xs">
              {usageOptions.map((u) => <option key={u} value={u}>用途：{u}</option>)}
            </select>
            <select value={dialect} onChange={(e) => setDialect(e.target.value)} className="studio-input rounded-xl px-2.5 py-1.5 text-xs">
              {dialectOptions.map((d) => <option key={d} value={d}>方言：{d}</option>)}
            </select>
            <div className="flex items-center gap-1">
              {(['all', 'TTS 1.0', 'TTS 2.0'] as const).map((ver) => (
                <button
                  key={ver}
                  type="button"
                  onClick={() => setVersion(ver)}
                  className={`rounded-lg border px-2 py-1 font-mono text-[11px] ${
                    version === ver
                      ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                      : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
                  }`}
                >
                  {ver === 'all' ? '全部版本' : ver}
                </button>
              ))}
            </div>
            <button type="button" onClick={() => void loadCatalog()} className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-1.5 text-[var(--text-secondary)]">
              <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
            </button>
          </div>
        </div>

        {errorMsg && (
          <div className="rounded-xl border border-[var(--status-err)] bg-[var(--status-err-soft)] px-3.5 py-2 text-xs text-[var(--status-err)]">
            {errorMsg}
          </div>
        )}

        {loading && items.length === 0 ? (
          <div className="studio-card flex items-center justify-center rounded-2xl py-16 text-xs text-[var(--text-muted)]">
            <Loader2 className="mr-2 h-4 w-4 animate-spin text-[var(--accent)]" />
            正在拉取火山豆包云音色 V3 目录...
          </div>
        ) : filtered.length === 0 ? (
          <div className="studio-card rounded-2xl py-14 text-center text-xs text-[var(--text-muted)]">
            暂无匹配的火山 V3 音色，请调整筛选条件。
          </div>
        ) : (
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            {filtered.map((item) => {
              const isSelected = selected?.id === item.id;
              return (
                <button
                  key={item.id}
                  type="button"
                  onClick={() => setSelected(item)}
                  className={`studio-card flex flex-col justify-between gap-2 rounded-2xl p-4 text-left transition-colors ${
                    isSelected ? 'border-[var(--accent)] ring-1 ring-[var(--accent)]' : 'hover:border-[var(--border-strong)]'
                  }`}
                >
                  <div className="flex items-start justify-between gap-2">
                    <div className="flex items-center gap-2 min-w-0">
                      <Cloud className="h-4 w-4 shrink-0 text-[var(--accent)]" />
                      <span className="truncate text-sm font-semibold text-[var(--text-primary)]">{item.name}</span>
                    </div>
                    <span className="shrink-0 rounded-md bg-[var(--accent-soft)] px-2 py-0.5 font-mono text-[10px] font-medium text-[var(--accent)]">
                      {item.version}
                    </span>
                  </div>
                  <div className="flex flex-wrap gap-1.5 text-[11px] text-[var(--text-secondary)]">
                    <span className="rounded bg-[var(--bg-elevated)] px-2 py-0.5">{item.usage}</span>
                    <span className="rounded bg-[var(--bg-elevated)] px-2 py-0.5">{item.dialect}</span>
                    {item.gender && <span className="rounded bg-[var(--bg-elevated)] px-2 py-0.5">{item.gender === 'female' || item.gender === '女' ? '女声' : '男声'}</span>}
                    <span className="inline-flex items-center gap-0.5 text-[var(--accent)]">
                      <Play className="h-3 w-3" />
                      <span>选中试听</span>
                    </span>
                  </div>
                  <div className="truncate font-mono text-[10px] text-[var(--text-muted)]">{item.speakerId}</div>
                </button>
              );
            })}
          </div>
        )}
      </SplitScrollPane>

      <SplitScrollPane as="aside" className="lg:col-span-4">
        <VolcSynthesizePanel selected={selected} onSynced={onSynced} onNotify={onNotify} />
      </SplitScrollPane>
    </SplitScrollGrid>
  );
};
