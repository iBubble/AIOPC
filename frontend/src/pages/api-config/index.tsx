import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { BookOpen, KeyRound, RefreshCw, Shield } from 'lucide-react';
import { PageHeader } from '@/components/common/PageHeader';
import { useAuth } from '@/contexts/AuthContext';
import { useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import { LocalFirstPolicyBanner } from './LocalFirstPolicyBanner';
import { LocalReferencePanel } from './LocalReferencePanel';
import { ProviderCard } from './ProviderCard';
import {
  PROVIDER_CARD_SPECS,
  type ProviderCardConfig,
  type ProviderCardType,
} from './types';

type ApiConfigTab = 'provider-cards' | 'local-reference';

function normalizeProviders(data: unknown): {
  map: Record<string, ProviderCardConfig>;
  allowOverride?: boolean;
} {
  const obj = data && typeof data === 'object' ? (data as Record<string, unknown>) : null;
  const list: ProviderCardConfig[] = Array.isArray(data)
    ? (data as ProviderCardConfig[])
    : obj && Array.isArray(obj.items)
      ? (obj.items as ProviderCardConfig[])
      : obj && Array.isArray(obj.providers)
        ? (obj.providers as ProviderCardConfig[])
        : [];
  const map: Record<string, ProviderCardConfig> = {};
  list.forEach((item) => {
    if (item?.card_type) map[item.card_type] = item;
  });
  const allowOverride =
    typeof obj?.allow_user_override === 'boolean' ? obj.allow_user_override : undefined;
  return { map, allowOverride };
}

const ApiConfigPage: React.FC = () => {
  const { user, bootstrap } = useAuth();
  const [searchParams, setSearchParams] = useSearchParams();
  const activeTab: ApiConfigTab =
    searchParams.get('tab') === 'local-reference' ? 'local-reference' : 'provider-cards';

  const [configMap, setConfigMap] = useState<Record<string, ProviderCardConfig>>({});
  const [allowUserOverride, setAllowUserOverride] = useState<boolean>(
    bootstrap.allow_user_provider_override !== false,
  );
  const [loading, setLoading] = useState(true);

  const loadProviders = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.get<unknown>('/api/v1/providers');
      const parsed = normalizeProviders(res);
      setConfigMap(parsed.map);
      if (typeof parsed.allowOverride === 'boolean') {
        setAllowUserOverride(parsed.allowOverride);
      }
    } catch {
      // 未配置或服务暂离线时展示 8 张默认本机 SRVOR 卡片
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadProviders();
  }, [loadProviders]);

  useAuthRefresh(() => void loadProviders());

  const configuredCount = useMemo(
    () =>
      PROVIDER_CARD_SPECS.filter((s) => {
        const cfg = configMap[s.card_type];
        return Boolean(cfg?.enabled && (cfg?.has_api_key || cfg?.api_key_masked || cfg?.base_url));
      }).length,
    [configMap],
  );
  const isAdmin = Boolean(user?.role === 'admin' || user?.can_access_admin);

  const switchTab = (tab: ApiConfigTab) => {
    setSearchParams({ tab }, { replace: true });
  };

  const handleCardSaved = (updated: ProviderCardConfig) => {
    setConfigMap((prev) => ({ ...prev, [updated.card_type]: updated }));
  };

  return (
    <div className="space-y-5">
      <PageHeader
        eyebrow="14 · PROVIDERS & ENCRYPTED KEYS"
        title="API 接入"
        subtitle="8 类外部模型与渠道卡片独立加密托管（AES-256-GCM 留空保原值），支持动态拉取远端模型、连接探活测速与开放 API 文档。"
        badge={
          <span className="inline-flex items-center gap-1 rounded-md border border-[var(--border-subtle)] bg-[var(--status-ok-soft)] px-2 py-0.5 font-mono text-[11px] font-medium text-[var(--status-ok)]">
            <Shield className="h-3 w-3" />
            已配置 {configuredCount} / {PROVIDER_CARD_SPECS.length} 渠道
          </span>
        }
        actions={
          <button
            type="button"
            onClick={() => void loadProviders()}
            className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--border-strong)]"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
            <span>同步渠道状态</span>
          </button>
        }
      />

      <div
        role="tablist"
        aria-label="API 接入子视图"
        className="flex flex-wrap items-center gap-2 border-b border-[var(--border-subtle)] pb-3"
      >
        <button
          type="button"
          role="tab"
          aria-selected={activeTab === 'provider-cards'}
          onClick={() => switchTab('provider-cards')}
          className={`inline-flex items-center gap-1.5 rounded-lg border px-3.5 py-1.5 text-xs font-medium transition-colors ${
            activeTab === 'provider-cards'
              ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
              : 'border-transparent bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:border-[var(--border-subtle)] hover:text-[var(--text-primary)]'
          }`}
        >
          <KeyRound className="h-3.5 w-3.5" />
          <span>模型渠道配置 (8)</span>
        </button>

        <button
          type="button"
          role="tab"
          aria-selected={activeTab === 'local-reference'}
          onClick={() => switchTab('local-reference')}
          className={`inline-flex items-center gap-1.5 rounded-lg border px-3.5 py-1.5 text-xs font-medium transition-colors ${
            activeTab === 'local-reference'
              ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
              : 'border-transparent bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:border-[var(--border-subtle)] hover:text-[var(--text-primary)]'
          }`}
        >
          <BookOpen className="h-3.5 w-3.5" />
          <span>开放 API 参考</span>
        </button>
      </div>

      {activeTab === 'provider-cards' ? (
        <div className="space-y-5">
          <LocalFirstPolicyBanner
            externalActiveCount={configuredCount}
            totalCards={PROVIDER_CARD_SPECS.length}
            allowUserOverride={allowUserOverride}
            isAdmin={isAdmin}
          />
          <div className="grid grid-cols-1 gap-5 xl:grid-cols-2">
            {PROVIDER_CARD_SPECS.map((spec) => (
              <ProviderCard
                key={spec.card_type}
                spec={spec}
                initialConfig={configMap[spec.card_type as ProviderCardType]}
                allowOverride={allowUserOverride || isAdmin}
                onSaved={handleCardSaved}
              />
            ))}
          </div>
        </div>
      ) : (
        <LocalReferencePanel />
      )}
    </div>
  );
};

export default ApiConfigPage;
