import React, { useCallback, useEffect, useState } from 'react';
import { Activity, Cpu, Loader2, RefreshCw, Server, ShieldAlert } from 'lucide-react';
import { api } from '@/lib/api';
import { useAuth } from '@/contexts/AuthContext';
import type { AdminDeviceItem, EngineHealthItem, MusicBackendStatus } from './types';

function parseBackendStatus(raw: Record<string, unknown>, isAdminUser: boolean): MusicBackendStatus {
  const enginesRaw = Array.isArray(raw.engines) ? raw.engines : [];
  const yueRaw = (raw.yue2 || raw.music_engine) as Record<string, unknown> | undefined;
  const sheetRaw = (raw.sheetsage2 || raw.transcribe_engine) as Record<string, unknown> | undefined;
  const serviceOffline = raw.online === false || raw.healthy === false;
  const queuedTotal = Number(raw.queued_count ?? raw.queued_total ?? raw.queued ?? raw.queue_size ?? 0);
  const runningTotal = Number(raw.running_count ?? raw.running_total ?? raw.running ?? (raw.busy ? 1 : 0));

  const engines: EngineHealthItem[] = enginesRaw.length
    ? enginesRaw.map((item) => {
        const o = item as Record<string, unknown>;
        return {
          name: String(o.name || o.engine || 'Music Engine'),
          model: String(o.model || ''),
          status: (o.status as EngineHealthItem['status']) || (o.online === false ? 'offline' : 'online'),
          queueDepth: Number(o.queue_depth ?? o.queued_count ?? o.queued ?? 0),
          runningCount: Number(o.running_count ?? o.running ?? o.active ?? 0),
          avgLatencySec: o.avg_duration_sec !== undefined ? Number(o.avg_duration_sec) : undefined,
          message: typeof o.message === 'string' ? o.message : undefined,
        };
      })
    : [
        {
          name: 'YuE2-3B 音乐生成引擎',
          model: 'YuE2-3B',
          status:
            (yueRaw?.status as EngineHealthItem['status']) ||
            (serviceOffline || raw.yue2_loaded === false ? 'offline' : runningTotal > 0 || raw.busy ? 'busy' : 'online'),
          queueDepth: Number(yueRaw?.queued ?? queuedTotal),
          runningCount: Number(yueRaw?.running ?? runningTotal),
          avgLatencySec: Number(yueRaw?.avg_duration_sec ?? raw.avg_duration_sec ?? 0) || undefined,
          message: typeof yueRaw?.message === 'string' ? yueRaw.message : '长序列人声/纯音乐异步编曲服务',
        },
        {
          name: 'SheetSage2 音频扒谱引擎',
          model: 'SheetSage2',
          status:
            (sheetRaw?.status as EngineHealthItem['status']) ||
            (serviceOffline || raw.sheetsage_online === false || raw.sheetsage_loaded === false ? 'offline' : 'online'),
          queueDepth: Number(sheetRaw?.queued ?? 0),
          runningCount: Number(sheetRaw?.running ?? 0),
          avgLatencySec: Number(sheetRaw?.avg_duration_sec ?? 0) || undefined,
          message: typeof sheetRaw?.message === 'string' ? sheetRaw.message : 'BPM / 调式 / 和弦 / ABC 乐谱解析服务',
        },
      ];

  const devRaw = Array.isArray(raw.devices)
    ? raw.devices
    : Array.isArray((raw.admin_details as Record<string, unknown> | undefined)?.devices)
      ? ((raw.admin_details as Record<string, unknown>).devices as unknown[])
      : [];
  const adminDevices: AdminDeviceItem[] = devRaw.map((d, idx) => {
    const o = d as Record<string, unknown>;
    return {
      id: String(o.id ?? `npu-${idx}`),
      name: String(o.name ?? o.device ?? `算力设备 #${idx}`),
      status: String(o.status ?? 'online'),
      memoryUsed: o.memory_used ? String(o.memory_used) : undefined,
      utilization: o.utilization ? String(o.utilization) : undefined,
      endpoint: o.endpoint ? String(o.endpoint) : undefined,
    };
  });
  if (adminDevices.length === 0 && isAdminUser && (typeof raw.device === 'string' || typeof raw.endpoint === 'string')) {
    adminDevices.push({
      id: 'music-npu-0',
      name: String(raw.device || 'Ascend 910B · YuE2'),
      status: serviceOffline ? 'offline' : 'online',
      memoryUsed: typeof raw.vram_used === 'string' ? raw.vram_used : undefined,
      endpoint: typeof raw.endpoint === 'string' ? raw.endpoint : undefined,
    });
  }

  return {
    engines,
    queuedTotal,
    runningTotal,
    completedToday: Number(raw.completed_today ?? raw.completed_total ?? 0),
    avgDurationSec: raw.avg_duration_sec !== undefined ? Number(raw.avg_duration_sec) : null,
    estimatedWaitSec: raw.estimated_wait_sec !== undefined ? Number(raw.estimated_wait_sec) : null,
    isAdminView: Boolean(raw.is_admin ?? (isAdminUser && (adminDevices.length > 0 || raw.admin_details || raw.device))),
    summaryNote: typeof raw.summary === 'string' ? raw.summary : typeof raw.note === 'string' ? raw.note : undefined,
    adminDevices,
    updatedAt: new Date().toLocaleTimeString(),
  };
}

/** 工作后台：监测 YuE2-3B / SheetSage2 健康状态、排队统计与管理员设备详情 */
export const BackendStatusTab: React.FC = () => {
  const { user } = useAuth();
  const isAdmin = user?.role === 'admin';
  const [status, setStatus] = useState<MusicBackendStatus | null>(null);
  const [loading, setLoading] = useState(true);
  const [errorMsg, setErrorMsg] = useState('');

  const fetchStatus = useCallback(async () => {
    setLoading(true);
    setErrorMsg('');
    try {
      const raw = await api.get<Record<string, unknown>>('/api/v1/music/backend-status');
      setStatus(parseBackendStatus(raw || {}, isAdmin));
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '无法获取音乐引擎后台状态');
    } finally {
      setLoading(false);
    }
  }, [isAdmin]);

  useEffect(() => {
    void fetchStatus();
  }, [fetchStatus]);

  const badgeStyle = (st: EngineHealthItem['status']) => {
    if (st === 'online') return { label: '在线就绪', color: 'var(--status-ok)', bg: 'var(--status-ok-soft)' };
    if (st === 'busy') return { label: '推理忙碌', color: 'var(--status-warn)', bg: 'var(--status-warn-soft)' };
    if (st === 'degraded') return { label: '降级运行', color: 'var(--status-warn)', bg: 'var(--status-warn-soft)' };
    return { label: '离线/维护', color: 'var(--status-err)', bg: 'var(--status-err-soft)' };
  };

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2 text-xs text-[var(--text-secondary)]">
          <Activity className="h-4 w-4 text-[var(--accent)]" />
          <span>最近刷新：{status?.updatedAt || '--'}</span>
        </div>
        <button
          type="button"
          onClick={() => void fetchStatus()}
          disabled={loading}
          className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-3 py-1.5 text-xs font-medium text-[var(--text-secondary)] hover:border-[var(--accent-border)] hover:text-[var(--accent)]"
        >
          <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
          <span>刷新引擎状态</span>
        </button>
      </div>

      {errorMsg && (
        <div className="rounded-xl border border-[var(--status-err)] bg-[var(--status-err-soft)] px-4 py-3 text-xs text-[var(--status-err)]">
          {errorMsg}
        </div>
      )}

      {loading && !status ? (
        <div className="studio-card flex items-center justify-center rounded-2xl py-16 text-xs text-[var(--text-muted)]">
          <Loader2 className="mr-2 h-4 w-4 animate-spin text-[var(--accent)]" />
          正在探测 YuE2-3B 与 SheetSage2 后端状态...
        </div>
      ) : status ? (
        <>
          <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
            {[
              { label: '当前排队任务', value: String(status.queuedTotal) },
              { label: '运行中任务', value: String(status.runningTotal) },
              { label: '平均成曲耗时', value: status.avgDurationSec ? `${Math.round(status.avgDurationSec)}s` : '--' },
              { label: '预计等待时间', value: status.estimatedWaitSec !== null ? `${Math.round(status.estimatedWaitSec)}s` : '即时' },
            ].map((m) => (
              <div key={m.label} className="studio-card rounded-xl p-4">
                <div className="text-xs text-[var(--text-muted)]">{m.label}</div>
                <div className="mt-1.5 font-mono text-2xl font-semibold text-[var(--text-primary)]">
                  {m.value}
                </div>
              </div>
            ))}
          </div>

          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            {status.engines.map((eng) => {
              const b = badgeStyle(eng.status);
              return (
                <div key={eng.name} className="studio-card space-y-3 rounded-2xl p-5">
                  <div className="flex items-start justify-between gap-2">
                    <div className="flex items-center gap-2.5">
                      <span className="flex h-9 w-9 items-center justify-center rounded-xl bg-[var(--accent-soft)] text-[var(--accent)]">
                        <Server className="h-4 w-4" />
                      </span>
                      <div>
                        <h3 className="text-sm font-semibold text-[var(--text-primary)]">{eng.name}</h3>
                        <p className="font-mono text-[11px] text-[var(--text-muted)]">{eng.model}</p>
                      </div>
                    </div>
                    <span className="rounded-full px-2.5 py-0.5 text-[11px] font-medium" style={{ color: b.color, backgroundColor: b.bg }}>
                      {b.label}
                    </span>
                  </div>
                  {eng.message && <p className="text-xs text-[var(--text-secondary)]">{eng.message}</p>}
                  <div className="grid grid-cols-3 gap-2 rounded-xl bg-[var(--bg-elevated)] p-3 text-center">
                    <div>
                      <div className="text-[10px] text-[var(--text-muted)]">排队</div>
                      <div className="font-mono text-sm font-semibold text-[var(--text-primary)]">{eng.queueDepth}</div>
                    </div>
                    <div>
                      <div className="text-[10px] text-[var(--text-muted)]">运行</div>
                      <div className="font-mono text-sm font-semibold text-[var(--accent)]">{eng.runningCount}</div>
                    </div>
                    <div>
                      <div className="text-[10px] text-[var(--text-muted)]">平均耗时</div>
                      <div className="font-mono text-sm font-semibold text-[var(--text-primary)]">
                        {eng.avgLatencySec ? `${Math.round(eng.avgLatencySec)}s` : '--'}
                      </div>
                    </div>
                  </div>
                </div>
              );
            })}
          </div>

          {/* 管理员设备详情 vs 普通用户脱敏队列摘要 */}
          <div className="studio-card rounded-2xl p-5">
            <div className="mb-3 flex items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                {status.isAdminView ? (
                  <Cpu className="h-4 w-4 text-[var(--accent)]" />
                ) : (
                  <ShieldAlert className="h-4 w-4 text-[var(--text-muted)]" />
                )}
                <h3 className="text-sm font-semibold text-[var(--text-primary)]">
                  {status.isAdminView ? '管理员只读算力设备详情' : '脱敏队列摘要视图'}
                </h3>
              </div>
              <span className="rounded-md border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-0.5 font-mono text-[10px] text-[var(--text-muted)]">
                {status.isAdminView ? 'ADMIN TELEMETRY' : 'PUBLIC SUMMARY'}
              </span>
            </div>

            {status.isAdminView && status.adminDevices.length > 0 ? (
              <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2 lg:grid-cols-3">
                {status.adminDevices.map((dev) => (
                  <div key={dev.id} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3 text-xs">
                    <div className="flex items-center justify-between">
                      <span className="font-semibold text-[var(--text-primary)]">{dev.name}</span>
                      <span className="font-mono text-[11px] text-[var(--status-ok)]">{dev.status}</span>
                    </div>
                    <div className="mt-1.5 flex flex-wrap gap-x-3 gap-y-1 font-mono text-[11px] text-[var(--text-secondary)]">
                      {dev.memoryUsed && <span>显存 {dev.memoryUsed}</span>}
                      {dev.utilization && <span>负载 {dev.utilization}</span>}
                      {dev.endpoint && <span className="truncate">{dev.endpoint}</span>}
                    </div>
                  </div>
                ))}
              </div>
            ) : (
              <p className="text-xs leading-relaxed text-[var(--text-secondary)]">
                {status.summaryNote ||
                  '当前以创作者脱敏视角展示共享音乐算力池状态。底层昇腾 NPU 卡位、内网端口与节点显存明细仅对管理员开放，您提交的音乐任务将按工作空间公平排队调度。'}
              </p>
            )}
          </div>
        </>
      ) : null}
    </div>
  );
};
