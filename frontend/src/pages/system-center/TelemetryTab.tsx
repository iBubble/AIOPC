import React from 'react';
import { Activity, Cpu, Flame, HardDrive, MemoryStick, Radio, RefreshCw, Server, Zap } from 'lucide-react';
import type { HostTelemetry } from './types';

interface TelemetryTabProps {
  telemetry: HostTelemetry;
  loaded?: boolean;
  sseConnected: boolean;
  refreshing: boolean;
  onRefresh: () => void;
}

export const TelemetryTab: React.FC<TelemetryTabProps> = ({
  telemetry,
  loaded = true,
  sseConnected,
  refreshing,
  onRefresh,
}) => {
  if (!loaded) {
    return (
      <div className="space-y-5">
        <div className="studio-card flex flex-wrap items-center justify-between gap-3 rounded-2xl p-4">
          <div className="flex items-center gap-2.5 text-xs text-[var(--text-secondary)]">
            <Radio className="h-4 w-4 animate-pulse text-[var(--accent)]" />
            <span>正在建立本地实时算力遥测连接，等待首帧主机与 NPU 指标到达...</span>
          </div>
          <button
            type="button"
            onClick={onRefresh}
            disabled={refreshing}
            className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1.5 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--accent)]"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${refreshing ? 'animate-spin' : ''}`} />
            <span>立即拉取</span>
          </button>
        </div>
        <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
          {[0, 1, 2].map((i) => (
            <div key={i} className="studio-card space-y-3 rounded-2xl p-4">
              <div className="h-4 w-28 animate-pulse rounded bg-[var(--bg-elevated)]" />
              <div className="h-7 w-24 animate-pulse rounded bg-[var(--bg-elevated)]" />
              <div className="h-2 w-full animate-pulse rounded-full bg-[var(--bg-input)]" />
            </div>
          ))}
        </div>
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
          {Array.from({ length: 6 }).map((_, idx) => (
            <div key={idx} className="studio-card space-y-2.5 rounded-2xl p-4">
              <div className="h-4 w-20 animate-pulse rounded bg-[var(--bg-elevated)]" />
              <div className="h-5 w-32 animate-pulse rounded bg-[var(--bg-elevated)]" />
              <div className="h-1.5 w-full animate-pulse rounded-full bg-[var(--bg-input)]" />
            </div>
          ))}
        </div>
      </div>
    );
  }

  const memPct = Math.min(100, Math.round((telemetry.mem_used_gb / Math.max(1, telemetry.mem_total_gb)) * 100));
  const diskPct = Math.min(100, Math.round((telemetry.disk_used_tb / Math.max(0.1, telemetry.disk_total_tb)) * 100));
  const onlineCount = telemetry.srvor_models.filter((m) => m.online).length;
  const totalHbmGb = telemetry.npus.reduce((acc, item) => acc + (item.hbm_total_gb || 0), 0);

  return (
    <div className="space-y-5">
      <div className="studio-card flex flex-wrap items-center justify-between gap-3 rounded-2xl p-4">
        <div className="flex flex-wrap items-center gap-3">
          <span className={`inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-xs font-medium ${sseConnected ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]'}`}>
            <Radio className={`h-3.5 w-3.5 ${sseConnected ? 'animate-pulse' : ''}`} />
            <span>{sseConnected ? 'SSE 实时遥测流已连接' : 'SSE 重连中（展示最近快照）'}</span>
          </span>
          <span className="font-mono text-xs text-[var(--text-secondary)]">{telemetry.hostname} · {telemetry.arch}</span>
          <span className="rounded-md border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-0.5 font-mono text-[11px] text-[var(--text-muted)]">
            {telemetry.npu_isolation}
          </span>
        </div>
        <div className="flex items-center gap-2.5 text-xs text-[var(--text-muted)]">
          <span className="font-mono">更新于 {telemetry.updated_at}</span>
          <button type="button" onClick={onRefresh} disabled={refreshing} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1.5 font-medium text-[var(--text-primary)] hover:border-[var(--accent)]">
            <RefreshCw className={`h-3.5 w-3.5 ${refreshing ? 'animate-spin' : ''}`} />立即探活
          </button>
        </div>
      </div>

      <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
        <div className="studio-card rounded-2xl p-4">
          <div className="flex items-center justify-between text-xs text-[var(--text-secondary)]">
            <span className="inline-flex items-center gap-1.5 font-medium"><Cpu className="h-4 w-4 text-[var(--accent)]" />鲲鹏 ARM64 CPU</span>
            <span className="font-mono font-semibold text-[var(--text-primary)]">{telemetry.cpu_cores} 核</span>
          </div>
          <div className="mt-2 flex items-baseline justify-between">
            <span className="font-mono text-2xl font-semibold text-[var(--text-primary)]">{telemetry.cpu_usage_pct.toFixed(1)}%</span>
            <span className="font-mono text-[11px] text-[var(--text-muted)]">Load: {telemetry.load_avg}</span>
          </div>
          <div className="mt-2.5 h-2 overflow-hidden rounded-full bg-[var(--bg-input)]">
            <div className="h-full rounded-full bg-[var(--accent)] transition-[width] duration-300" style={{ width: `${Math.min(100, telemetry.cpu_usage_pct)}%` }} />
          </div>
        </div>

        <div className="studio-card rounded-2xl p-4">
          <div className="flex items-center justify-between text-xs text-[var(--text-secondary)]">
            <span className="inline-flex items-center gap-1.5 font-medium"><MemoryStick className="h-4 w-4 text-[var(--status-ok)]" />系统内存（1 TB）</span>
            <span className="font-mono font-semibold text-[var(--text-primary)]">{memPct}%</span>
          </div>
          <div className="mt-2 flex items-baseline justify-between">
            <span className="font-mono text-2xl font-semibold text-[var(--text-primary)]">{telemetry.mem_used_gb} GB</span>
            <span className="font-mono text-[11px] text-[var(--text-muted)]">/ {telemetry.mem_total_gb} GB</span>
          </div>
          <div className="mt-2.5 h-2 overflow-hidden rounded-full bg-[var(--bg-input)]">
            <div className="h-full rounded-full bg-[var(--status-ok)] transition-[width] duration-300" style={{ width: `${memPct}%` }} />
          </div>
        </div>

        <div className="studio-card rounded-2xl p-4">
          <div className="flex items-center justify-between text-xs text-[var(--text-secondary)]">
            <span className="inline-flex items-center gap-1.5 font-medium"><HardDrive className="h-4 w-4 text-[var(--status-warn)]" />数据盘 {telemetry.disk_mount}</span>
            <span className="font-mono font-semibold text-[var(--status-ok)]">余 {telemetry.disk_free_tb.toFixed(1)} TB</span>
          </div>
          <div className="mt-2 flex items-baseline justify-between">
            <span className="font-mono text-2xl font-semibold text-[var(--text-primary)]">{telemetry.disk_used_tb.toFixed(1)} TB</span>
            <span className="font-mono text-[11px] text-[var(--text-muted)]">/ {telemetry.disk_total_tb.toFixed(1)} TB ({diskPct}%)</span>
          </div>
          <div className="mt-2.5 h-2 overflow-hidden rounded-full bg-[var(--bg-input)]">
            <div className="h-full rounded-full bg-[var(--status-warn)] transition-[width] duration-300" style={{ width: `${diskPct}%` }} />
          </div>
        </div>
      </div>

      <div className="studio-card rounded-2xl p-5">
        <div className="mb-3.5 flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2 text-sm font-semibold text-[var(--text-primary)]">
            <Activity className="h-4 w-4 text-[var(--accent)]" />
            <span>{telemetry.npus.length}×昇腾 Ascend 910B4-1 NPU（NPU 2–7）显存 · 温度 · 功耗矩阵</span>
          </div>
          <span className="font-mono text-xs text-[var(--text-muted)]">只读采集 `npu-smi info`（NPU 0–1 宿主机隔离）· 总 HBM {totalHbmGb} GB</span>
        </div>
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
          {telemetry.npus.map((npu) => {
            const hbmPct = Math.min(100, Math.round((npu.hbm_used_gb / Math.max(1, npu.hbm_total_gb)) * 100));
            const hot = npu.temp_c >= 70;
            return (
              <div key={npu.index} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5">
                <div className="flex items-center justify-between text-xs">
                  <span className="font-mono font-semibold text-[var(--text-primary)]">NPU #{npu.index}</span>
                  <span className={`rounded-full px-2 py-0.5 font-mono text-[10px] font-medium ${npu.health === 'OK' ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : 'bg-[var(--status-err-soft)] text-[var(--status-err)]'}`}>
                    {npu.health}
                  </span>
                </div>
                <div className="mt-1 truncate text-[11px] text-[var(--text-muted)]">{npu.workload || npu.name}</div>
                <div className="mt-2.5">
                  <div className="flex justify-between font-mono text-[11px]">
                    <span className="text-[var(--text-secondary)]">HBM 显存</span>
                    <span className="text-[var(--text-primary)]">{npu.hbm_used_gb.toFixed(1)}/{npu.hbm_total_gb} GB</span>
                  </div>
                  <div className="mt-1 h-1.5 overflow-hidden rounded-full bg-[var(--bg-input)]">
                    <div className="h-full rounded-full bg-[var(--accent)]" style={{ width: `${hbmPct}%` }} />
                  </div>
                </div>
                <div className="mt-2.5 flex items-center justify-between font-mono text-[11px] text-[var(--text-secondary)]">
                  <span className={`inline-flex items-center gap-1 ${hot ? 'text-[var(--status-warn)]' : ''}`}><Flame className="h-3 w-3" />{npu.temp_c}°C</span>
                  <span className="inline-flex items-center gap-1"><Zap className="h-3 w-3 text-[var(--accent)]" />{npu.power_w}W</span>
                  <span>AI Core {npu.aicore_pct}%</span>
                </div>
              </div>
            );
          })}
        </div>
      </div>

      <div className="studio-card rounded-2xl p-5">
        <div className="mb-3.5 flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2 text-sm font-semibold text-[var(--text-primary)]">
            <Server className="h-4 w-4 text-[var(--status-ok)]" />
            <span>11 个 SRVOR 核心大模型实时探活健康矩阵</span>
          </div>
          <span className="rounded-full bg-[var(--status-ok-soft)] px-2.5 py-0.5 font-mono text-xs font-medium text-[var(--status-ok)]">
            {onlineCount}/{telemetry.srvor_models.length} 在线 · MediaWorker {telemetry.media_worker_online ? '在线' : '离线'}
          </span>
        </div>
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
          {telemetry.srvor_models.map((m) => (
            <div key={m.id} className="flex items-start justify-between gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
              <div className="min-w-0">
                <div className="flex items-center gap-2">
                  <span className={`h-2.5 w-2.5 shrink-0 rounded-full ${m.online ? 'bg-[var(--status-ok)]' : 'bg-[var(--status-err)]'}`} />
                  <span className="truncate text-xs font-semibold text-[var(--text-primary)]">{m.name}</span>
                </div>
                <div className="mt-1 font-mono text-[11px] text-[var(--text-muted)]">:{m.port} · {m.role}</div>
              </div>
              <span className="shrink-0 font-mono text-[11px] text-[var(--text-secondary)]">
                {m.online ? `${m.latency_ms ?? 18}ms` : '离线'}
              </span>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
};
