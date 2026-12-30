import React, { useCallback, useEffect, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { Activity } from 'lucide-react';
import { PageHeader } from '@/components/common/PageHeader';
import { useActiveTaskPolling, useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import { SseClient } from '@/lib/sse';
import {
  DEFAULT_LORAS,
  DEFAULT_SERVICES,
  DEFAULT_TELEMETRY,
  DEFAULT_VERSION,
  DEFAULT_WORKFLOWS,
  SYSTEM_TABS,
} from './constants';
import { adaptServiceComponents, adaptTelemetryPayload, adaptWorkflowItems, buildSystemSummary } from './adapters';
import { TelemetryTab } from './TelemetryTab';
import { PluginsTab, WorkflowsTab } from './WorkflowsPluginsTab';
import { BrandVersionTab } from './BrandVersionTab';
import { VersionMatrixCard } from './VersionMatrixCard';
import type {
  HostTelemetry,
  LoraPluginItem,
  ServiceComponentItem,
  SystemTabId,
  VersionInfo,
  WorkflowItem,
} from './types';

const TAB_ALIAS: Record<string, SystemTabId> = {
  telemetry: 'telemetry',
  workflows: 'workflows',
  'workflows-plugins': 'workflows',
  plugins: 'plugins',
  'brand-version': 'brand-version',
};

/** 20 系统中心：实时 SSE 算力遥测 + 工作流方案 + LoRA 插件只读目录 + 管理员动态品牌配置 */
const SystemCenterPage: React.FC = () => {
  const [searchParams, setSearchParams] = useSearchParams();
  const activeTab: SystemTabId =
    (searchParams.get('tab') && TAB_ALIAS[searchParams.get('tab')!]) || 'telemetry';
  const [telemetry, setTelemetry] = useState<HostTelemetry>(DEFAULT_TELEMETRY);
  const [telemetryLoaded, setTelemetryLoaded] = useState(false);
  const [sseConnected, setSseConnected] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const [workflows, setWorkflows] = useState<WorkflowItem[]>(DEFAULT_WORKFLOWS);
  const [loras, setLoras] = useState<LoraPluginItem[]>(DEFAULT_LORAS);
  const [services, setServices] = useState<ServiceComponentItem[]>(DEFAULT_SERVICES);
  const [versionInfo, setVersionInfo] = useState<VersionInfo>(DEFAULT_VERSION);
  const [pluginsRaw, setPluginsRaw] = useState<Record<string, unknown> | null>(null);
  const [matrixRaw, setMatrixRaw] = useState<Record<string, unknown> | null>(null);

  const switchTab = (tab: SystemTabId) => {
    setSearchParams({ tab }, { replace: true });
  };

  const fetchTelemetry = useCallback(async (silent = false) => {
    if (!silent) setRefreshing(true);
    try {
      const data = await api.get<unknown>('/api/v1/system/telemetry');
      setTelemetry((prev) => adaptTelemetryPayload(prev, data));
      setTelemetryLoaded(true);
    } catch {
      // 未登录或暂未连通时保持加载态，不展示假硬件数据
    } finally {
      if (!silent) setRefreshing(false);
    }
  }, []);

  const loadAllSystemData = useCallback(() => {
    void fetchTelemetry();
    void api.get<{ items?: Record<string, unknown>[] } | Record<string, unknown>[]>('/api/v1/system/workflows')
      .then((res) => {
        const list = Array.isArray(res) ? res : res.items ?? [];
        if (list.length > 0) setWorkflows(adaptWorkflowItems(list));
      })
      .catch(() => undefined);
    void api.get<Record<string, unknown> & { peft_loras?: LoraPluginItem[]; loras?: LoraPluginItem[]; components?: Record<string, unknown>[]; services?: ServiceComponentItem[] }>('/api/v1/system/plugins')
      .then((res) => {
        setPluginsRaw(res);
        const nextLoras = res.peft_loras ?? res.loras;
        if (nextLoras && nextLoras.length > 0) setLoras(nextLoras);
        if (res.components && res.components.length > 0) setServices(adaptServiceComponents(res.components));
        else if (res.services && res.services.length > 0) setServices(res.services);
      })
      .catch(() => undefined);
    void api.get<Record<string, unknown>>('/api/v1/system/matrix')
      .then((res) => setMatrixRaw(res))
      .catch(() => undefined);
    void api.get<Record<string, unknown>>('/api/v1/system/version')
      .then((res) => {
        const rawLog = res.changelog;
        const parsedLog = Array.isArray(rawLog)
          ? (rawLog as VersionInfo['changelog'])
          : typeof rawLog === 'string' && rawLog.trim()
            ? [{ version: String(res.version ?? DEFAULT_VERSION.version), date: '实时读取', highlights: rawLog.split('\n').map((s) => s.replace(/^[-*#\s]+/, '').trim()).filter(Boolean).slice(0, 8) }]
            : undefined;
        setVersionInfo((prev) => ({
          ...prev,
          version: typeof res.version === 'string' ? res.version : prev.version,
          go_version: typeof res.go_version === 'string' ? res.go_version : prev.go_version,
          arch: typeof res.arch === 'string' ? res.arch : prev.arch,
          cpus: typeof res.cpus === 'number' ? res.cpus : prev.cpus,
          changelog: parsedLog ?? prev.changelog,
        }));
      })
      .catch(() => undefined);
  }, [fetchTelemetry]);

  useEffect(() => {
    loadAllSystemData();
  }, [loadAllSystemData]);

  useAuthRefresh(loadAllSystemData);
  useActiveTaskPolling(!sseConnected && activeTab === 'telemetry', () => fetchTelemetry(true), { intervalMs: 5000 });

  useEffect(() => {
    const client = new SseClient({
      url: '/api/v1/system/telemetry/stream',
      events: ['system.telemetry'],
      onOpen: () => {
        setSseConnected(true);
        void fetchTelemetry(true);
      },
      onError: () => setSseConnected(false),
      onMessage: (_evt, data) => {
        setSseConnected(true);
        setTelemetry((prev) => adaptTelemetryPayload(prev, data));
        setTelemetryLoaded(true);
      },
    });
    client.connect();
    return () => client.close();
  }, [fetchTelemetry]);

  return (
    <div className="space-y-5">
      <PageHeader
        eyebrow="20 · TELEMETRY & INFRASTRUCTURE"
        title="系统中心与算力遥测"
        subtitle="实时监控 192 核 CPU、1TB 内存、/mnt/data 存储、6×昇腾 910B4-1 NPU (NPU 2–7)、11 个 SRVOR 模型与 19+ LoRA 合规/血缘矩阵。"
        badge={
          <span className="inline-flex items-center gap-1 rounded-full bg-[var(--status-ok-soft)] px-2.5 py-0.5 font-mono text-[11px] font-medium text-[var(--status-ok)]">
            <Activity className="h-3 w-3" />{versionInfo.version || 'v2.0.0'} · 6×NPU (2–7)
          </span>
        }
      />

      <VersionMatrixCard
        summary={buildSystemSummary(pluginsRaw, matrixRaw, versionInfo.version, loras.length)}
        telemetry={telemetry}
      />

      <div role="tablist" aria-label="系统中心子视图" className="flex flex-wrap items-center gap-2 border-b border-[var(--border-subtle)] pb-3">
        {SYSTEM_TABS.map((t) => {
          const active = activeTab === t.id;
          return (
            <button
              key={t.id}
              type="button"
              role="tab"
              aria-selected={active}
              onClick={() => switchTab(t.id)}
              className={`inline-flex items-center gap-2 rounded-xl border px-3.5 py-2 text-xs font-medium transition-colors ${
                active
                  ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                  : 'border-transparent bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:border-[var(--border-subtle)] hover:text-[var(--text-primary)]'
              }`}
            >
              <span>{t.label}</span>
              <span className="hidden font-mono text-[10px] opacity-75 md:inline">{t.hint}</span>
            </button>
          );
        })}
      </div>

      {activeTab === 'telemetry' && (
        <TelemetryTab telemetry={telemetry} loaded={telemetryLoaded} sseConnected={sseConnected} refreshing={refreshing} onRefresh={() => void fetchTelemetry()} />
      )}
      {activeTab === 'workflows' && <WorkflowsTab workflows={workflows} />}
      {activeTab === 'plugins' && (
        <PluginsTab
          loras={loras}
          services={services}
          summary={buildSystemSummary(pluginsRaw, matrixRaw, versionInfo.version, loras.length)}
        />
      )}
      {activeTab === 'brand-version' && <BrandVersionTab versionInfo={versionInfo} />}
    </div>
  );
};

export default SystemCenterPage;
