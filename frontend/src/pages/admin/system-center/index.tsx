import React, { useCallback, useEffect, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { Activity, Settings, Sliders } from 'lucide-react';
import { PageHeader } from '@/components/common/PageHeader';
import { useAuth } from '@/contexts/AuthContext';
import { useActiveTaskPolling, useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import { SseClient } from '@/lib/sse';
import { TelemetryTab } from '@/pages/system-center/TelemetryTab';
import { PluginsTab, WorkflowsTab } from '@/pages/system-center/WorkflowsPluginsTab';
import { adaptServiceComponents, adaptTelemetryPayload, adaptWorkflowItems } from '@/pages/system-center/adapters';
import { DEFAULT_LORAS, DEFAULT_SERVICES, DEFAULT_TELEMETRY, DEFAULT_VERSION, DEFAULT_WORKFLOWS } from '@/pages/system-center/constants';
import type { HostTelemetry, LoraPluginItem, ServiceComponentItem, SystemTabId, VersionInfo, WorkflowItem } from '@/pages/system-center/types';
import { hasAdminPermission } from '../adminNav';
import { VersionChangelogTab } from './VersionChangelogTab';

const ADMIN_SYSTEM_TABS: { id: SystemTabId; label: string; hint: string }[] = [
  { id: 'telemetry', label: '实时算力遥测', hint: 'SSE · 8×昇腾 910B4-1' },
  { id: 'workflows', label: '工作流方案', hint: '全模态推理编排' },
  { id: 'plugins', label: 'LoRA 与组件', hint: '只读权重与服务目录' },
  { id: 'brand-version', label: '版本演进日志', hint: '运行环境与更新记录' },
];

/** 后台管理 · 系统中心（无缝复用实时 SSE 遥测、工作流与 LoRA 插件目录） */
export const AdminSystemCenterPage: React.FC = () => {
  const navigate = useNavigate();
  const { user } = useAuth();
  const [searchParams, setSearchParams] = useSearchParams();
  const rawTab = searchParams.get('tab') as SystemTabId | null;
  const activeTab: SystemTabId = rawTab && ADMIN_SYSTEM_TABS.some((t) => t.id === rawTab) ? rawTab : 'telemetry';

  const [telemetry, setTelemetry] = useState<HostTelemetry>(DEFAULT_TELEMETRY);
  const [telemetryLoaded, setTelemetryLoaded] = useState(false);
  const [sseConnected, setSseConnected] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const [workflows, setWorkflows] = useState<WorkflowItem[]>(DEFAULT_WORKFLOWS);
  const [loras, setLoras] = useState<LoraPluginItem[]>(DEFAULT_LORAS);
  const [services, setServices] = useState<ServiceComponentItem[]>(DEFAULT_SERVICES);
  const [versionInfo, setVersionInfo] = useState<VersionInfo>(DEFAULT_VERSION);

  const canViewSettings = hasAdminPermission(user, 'admin:settings:view');
  const canViewModels = hasAdminPermission(user, 'admin:models:view');

  const fetchTelemetry = useCallback(async (silent = false) => {
    if (!silent) setRefreshing(true);
    try {
      const data = await api.get<unknown>('/api/v1/system/telemetry');
      setTelemetry((prev) => adaptTelemetryPayload(prev, data));
      setTelemetryLoaded(true);
    } catch {
      // 保持优雅降级状态
    } finally {
      if (!silent) setRefreshing(false);
    }
  }, []);

  const loadAll = useCallback(() => {
    void fetchTelemetry();
    void api.get<{ items?: Record<string, unknown>[] } | Record<string, unknown>[]>('/api/v1/system/workflows')
      .then((res) => {
        const list = Array.isArray(res) ? res : res.items ?? [];
        if (list.length > 0) setWorkflows(adaptWorkflowItems(list));
      })
      .catch(() => undefined);
    void api.get<{ peft_loras?: LoraPluginItem[]; loras?: LoraPluginItem[]; components?: Record<string, unknown>[]; services?: ServiceComponentItem[] }>('/api/v1/system/plugins')
      .then((res) => {
        const nextLoras = res.peft_loras ?? res.loras;
        if (nextLoras && nextLoras.length > 0) setLoras(nextLoras);
        if (res.components && res.components.length > 0) setServices(adaptServiceComponents(res.components));
        else if (res.services && res.services.length > 0) setServices(res.services);
      })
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
    loadAll();
  }, [loadAll]);

  useAuthRefresh(loadAll);
  useActiveTaskPolling(!sseConnected && activeTab === 'telemetry', () => fetchTelemetry(true), { intervalMs: 5000 });

  useEffect(() => {
    const client = new SseClient({
      url: '/api/v1/system/telemetry/stream',
      events: ['system.telemetry'],
      onOpen: () => { setSseConnected(true); void fetchTelemetry(true); },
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
        eyebrow="ADMIN · INFRA TELEMETRY"
        title="系统中心与算力遥测"
        subtitle="实时监测宿主机资源、8×昇腾 910B4-1 NPU 算力负载、工作流编排与只读 LoRA 插件目录。"
        badge={
          <span className="inline-flex items-center gap-1 rounded-full bg-[var(--status-ok-soft)] px-2.5 py-0.5 font-mono text-[11px] font-medium text-[var(--status-ok)]">
            <Activity className="h-3 w-3" />8×Ascend 910B4-1
          </span>
        }
        actions={
          <div className="flex flex-wrap items-center gap-2">
            {canViewSettings && (
              <button type="button" onClick={() => navigate('/admin/settings')} className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--accent)]">
                <Settings className="h-3.5 w-3.5 text-[var(--accent)]" /><span>系统设置</span>
              </button>
            )}
            {canViewModels && (
              <button type="button" onClick={() => navigate('/admin/models')} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]">
                <Sliders className="h-3.5 w-3.5" /><span>大模型设置</span>
              </button>
            )}
          </div>
        }
      />

      <div role="tablist" aria-label="后台系统中心子视图" className="flex flex-wrap items-center gap-2 border-b border-[var(--border-subtle)] pb-3">
        {ADMIN_SYSTEM_TABS.map((t) => {
          const active = activeTab === t.id;
          return (
            <button
              key={t.id}
              type="button"
              role="tab"
              aria-selected={active}
              onClick={() => setSearchParams({ tab: t.id }, { replace: true })}
              className={`inline-flex items-center gap-2 rounded-xl border px-3.5 py-2 text-xs font-medium transition-colors ${active ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-transparent bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:border-[var(--border-subtle)] hover:text-[var(--text-primary)]'}`}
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
      {activeTab === 'plugins' && <PluginsTab loras={loras} services={services} />}
      {activeTab === 'brand-version' && <VersionChangelogTab versionInfo={versionInfo} />}
    </div>
  );
};

export default AdminSystemCenterPage;
