import React, { useMemo, useState } from 'react';
import { Activity, CheckCircle2, DownloadCloud, Edit3, Plus, Search, ShieldCheck, Star, XCircle } from 'lucide-react';
import type { SystemModelProviderItem } from '@/types/adminSettings';
import { InlineDeleteConfirm } from '@/components/common/InlineDeleteConfirm';
import type { ModelProviderTestResult } from '../api/modelsApi';
import { ADMIN_CARD_TYPES, getCardTypeSpec } from './constants';

interface ProviderTablePanelProps {
  providers: SystemModelProviderItem[];
  activeCardType: string;
  canManage: boolean;
  onSelectCardType: (cardType: string) => void;
  onCreate: () => void;
  onEdit: (item: SystemModelProviderItem) => void;
  onDelete: (id: string) => Promise<void>;
  onTest: (id: string) => Promise<ModelProviderTestResult>;
  onFetchModels: (id: string) => Promise<string[]>;
  onApplyModelId: (item: SystemModelProviderItem, modelId: string) => Promise<void>;
}

/** 全局模型与全驱渠道池列表与筛选面板 */
export const ProviderTablePanel: React.FC<ProviderTablePanelProps> = ({
  providers,
  activeCardType,
  canManage,
  onSelectCardType,
  onCreate,
  onEdit,
  onDelete,
  onTest,
  onFetchModels,
  onApplyModelId,
}) => {
  const [keyword, setKeyword] = useState('');
  const [testingId, setTestingId] = useState<string | null>(null);
  const [fetchingId, setFetchingId] = useState<string | null>(null);
  const [testMap, setTestMap] = useState<Record<string, ModelProviderTestResult>>({});
  const [modelsMap, setModelsMap] = useState<Record<string, string[]>>({});

  const counts = useMemo(() => {
    const map: Record<string, number> = {};
    providers.forEach((p) => { map[p.card_type] = (map[p.card_type] ?? 0) + 1; });
    return map;
  }, [providers]);

  const filtered = useMemo(() => {
    const q = keyword.trim().toLowerCase();
    return providers.filter((p) => {
      if (activeCardType !== 'all' && p.card_type !== activeCardType) return false;
      if (!q) return true;
      return `${p.display_name} ${p.card_type} ${p.model_id} ${p.base_url} ${p.provider_vendor}`.toLowerCase().includes(q);
    });
  }, [providers, activeCardType, keyword]);

  const handleTest = async (id: string) => {
    setTestingId(id);
    try {
      const res = await onTest(id);
      setTestMap((prev) => ({ ...prev, [id]: res }));
    } finally {
      setTestingId(null);
    }
  };

  const handleFetch = async (id: string) => {
    setFetchingId(id);
    try {
      const list = await onFetchModels(id);
      setModelsMap((prev) => ({ ...prev, [id]: list }));
    } finally {
      setFetchingId(null);
    }
  };

  return (
    <section className="studio-card space-y-4 rounded-2xl p-5">
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--border-subtle)] pb-3.5">
        <div>
          <h2 className="text-sm font-semibold text-[var(--text-primary)]">全局模型与全驱渠道池（10 大模态通道）</h2>
          <p className="mt-0.5 text-xs text-[var(--text-muted)]">支持多渠道优先级排序、单类唯一默认标记、探活测速与远端模型回填</p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <div className="relative">
            <Search className="pointer-events-none absolute top-2.5 left-2.5 h-3.5 w-3.5 text-[var(--text-muted)]" />
            <input value={keyword} onChange={(e) => setKeyword(e.target.value)} placeholder="搜索名称 / Model ID / URL..." className="studio-input rounded-xl py-1.5 pr-3 pl-8 text-xs" />
          </div>
          {canManage && (
            <button type="button" onClick={onCreate} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]">
              <Plus className="h-3.5 w-3.5" /><span>新建渠道</span>
            </button>
          )}
        </div>
      </div>

      <div className="flex flex-wrap gap-1.5">
        <button type="button" onClick={() => onSelectCardType('all')} className={`rounded-lg border px-2.5 py-1 text-xs font-medium transition-colors ${activeCardType === 'all' ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'}`}>
          全部 ({providers.length})
        </button>
        {ADMIN_CARD_TYPES.map((ct) => {
          const active = activeCardType === ct.card_type;
          return (
            <button key={ct.card_type} type="button" onClick={() => onSelectCardType(ct.card_type)} className={`rounded-lg border px-2.5 py-1 text-xs font-medium transition-colors ${active ? ct.isAvatar ? 'border-[var(--avatar-border)] bg-[var(--avatar-surface)] text-[var(--avatar-accent)]' : 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'}`}>
              {ct.label} ({counts[ct.card_type] ?? 0})
            </button>
          );
        })}
      </div>

      {filtered.length === 0 ? (
        <div className="rounded-xl border border-dashed border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-4 py-10 text-center text-xs text-[var(--text-muted)]">
          当前筛选条件下暂无全局外部渠道配置，系统将默认回落本机 SRVOR 算力底座。
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-3.5 lg:grid-cols-2">
          {filtered.map((item) => {
            const spec = getCardTypeSpec(item.card_type);
            const testRes = testMap[item.id];
            const remoteModels = modelsMap[item.id] ?? [];
            return (
              <article key={item.id} className="flex flex-col justify-between rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-4">
                <div className="space-y-2.5">
                  <div className="flex flex-wrap items-start justify-between gap-2">
                    <div className="min-w-0">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <span className={`rounded-md px-2 py-0.5 font-mono text-[10px] font-semibold ${spec?.isAvatar ? 'bg-[var(--avatar-surface)] text-[var(--avatar-accent)]' : 'bg-[var(--accent-soft)] text-[var(--accent)]'}`}>
                          {spec?.label || item.card_type}
                        </span>
                        {item.is_default && (
                          <span className="inline-flex items-center gap-0.5 rounded-full bg-[var(--status-ok-soft)] px-2 py-0.5 text-[10px] font-semibold text-[var(--status-ok)]">
                            <Star className="h-2.5 w-2.5 fill-current" />默认通道
                          </span>
                        )}
                        <span className={`rounded-full px-2 py-0.5 text-[10px] font-medium ${item.enabled ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]'}`}>
                          {item.enabled ? '已启用' : '已停用'}
                        </span>
                      </div>
                      <h3 className="mt-1.5 truncate text-sm font-semibold text-[var(--text-primary)]">{item.display_name}</h3>
                    </div>
                    <span className="rounded-md border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-0.5 font-mono text-[10px] text-[var(--text-muted)]">
                      P{item.priority} · {item.protocol}
                    </span>
                  </div>

                  <div className="space-y-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-2.5 font-mono text-[11px] text-[var(--text-secondary)]">
                    <div className="truncate">URL：{item.base_url || '（默认/未填）'}</div>
                    <div className="truncate text-[var(--text-primary)]">Model：{item.model_id || '--'}</div>
                    <div className="flex items-center justify-between gap-2 text-[10px]">
                      <span className="inline-flex items-center gap-1 text-[var(--status-ok)]">
                        <ShieldCheck className="h-3 w-3" />
                        {item.has_api_key || item.api_key_masked ? `密钥：${item.api_key_masked || '已加密托管'}` : '未配置密钥'}
                      </span>
                      <span className="text-[var(--text-muted)]">{item.provider_vendor}</span>
                    </div>
                  </div>

                  {remoteModels.length > 0 && (
                    <select
                      disabled={!canManage}
                      value={remoteModels.includes(item.model_id) ? item.model_id : ''}
                      onChange={(e) => { if (e.target.value) void onApplyModelId(item, e.target.value); }}
                      className="studio-input w-full rounded-lg px-2.5 py-1.5 font-mono text-xs"
                    >
                      <option value="">已拉取 {remoteModels.length} 个远端模型，选择直接应用 Model ID...</option>
                      {remoteModels.map((m) => <option key={m} value={m}>{m}</option>)}
                    </select>
                  )}

                  {testRes && (
                    <div className={`flex items-center justify-between gap-2 rounded-lg border px-2.5 py-1.5 text-[11px] ${testRes.online ? 'border-[var(--status-ok)] bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : 'border-[var(--status-err)] bg-[var(--status-err-soft)] text-[var(--status-err)]'}`}>
                      <span className="inline-flex min-w-0 items-center gap-1.5">
                        {testRes.online ? <CheckCircle2 className="h-3.5 w-3.5 shrink-0" /> : <XCircle className="h-3.5 w-3.5 shrink-0" />}
                        <span className="truncate">{testRes.message}</span>
                      </span>
                      <span className="shrink-0 font-mono font-semibold">{testRes.latency_ms ?? '--'} ms</span>
                    </div>
                  )}
                </div>

                {canManage && (
                  <div className="mt-3 flex flex-wrap items-center justify-end gap-1.5 border-t border-[var(--border-subtle)] pt-3">
                    <button type="button" disabled={testingId === item.id} onClick={() => void handleTest(item.id)} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--border-strong)] disabled:opacity-50">
                      <Activity className={`h-3.5 w-3.5 text-[var(--accent)] ${testingId === item.id ? 'animate-pulse' : ''}`} />
                      <span>{testingId === item.id ? '测试中...' : '测试连通'}</span>
                    </button>
                    <button type="button" disabled={fetchingId === item.id} onClick={() => void handleFetch(item.id)} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--border-strong)] disabled:opacity-50">
                      <DownloadCloud className={`h-3.5 w-3.5 text-[var(--accent)] ${fetchingId === item.id ? 'animate-pulse' : ''}`} />
                      <span>{fetchingId === item.id ? '拉取中...' : '拉取远端模型'}</span>
                    </button>
                    <button type="button" onClick={() => onEdit(item)} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--accent)]">
                      <Edit3 className="h-3.5 w-3.5" /><span>编辑</span>
                    </button>
                    <InlineDeleteConfirm onConfirm={() => onDelete(item.id)} title="删除渠道" label="删除" />
                  </div>
                )}
              </article>
            );
          })}
        </div>
      )}
    </section>
  );
};
