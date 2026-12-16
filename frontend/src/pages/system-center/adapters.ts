import type {
  HostTelemetry,
  NpuTelemetryCard,
  ServiceComponentItem,
  SrvorModelHealth,
  WorkflowItem,
} from './types';

const SRVOR_KEY_MAP: Record<string, string> = {
  qwen38: 'llm_qwen',
  deepseek_r1: 'llm_deepseek',
  z_image: 't2i_zimage',
  qwen_edit: 'i2i_qwen',
  minimax_h3: 'video_h3',
  voice_clone: 'voiceclone',
  cosy_voice3: 'cosyvoice3',
  subtitle_rmbg: 'subtitle',
};

export function adaptTelemetryPayload(prev: HostTelemetry, raw: unknown): HostTelemetry {
  if (!raw || typeof raw !== 'object') return prev;
  const obj = raw as Record<string, unknown>;
  const host = (obj.host as Record<string, unknown> | undefined) ?? {};

  const memTotalMb = Number(host.memory_total_mb ?? 0);
  const memAvailMb = Number(host.memory_available_mb ?? 0);
  const memTotalGb = memTotalMb > 0 ? Math.round(memTotalMb / 1024) : Number(host.mem_total_gb ?? prev.mem_total_gb);
  const memUsedGb = memTotalMb > 0 ? Math.max(0, Math.round((memTotalMb - memAvailMb) / 1024)) : Number(host.mem_used_gb ?? prev.mem_used_gb);

  const diskTotalGb = Number(host.disk_total_gb ?? 0);
  const diskFreeGb = Number(host.disk_free_gb ?? 0);
  const diskTotalTb = diskTotalGb > 0 ? Number((diskTotalGb / 1024).toFixed(2)) : prev.disk_total_tb;
  const diskFreeTb = diskTotalGb > 0 ? Number((diskFreeGb / 1024).toFixed(2)) : prev.disk_free_tb;
  const diskUsedTb = diskTotalGb > 0 ? Math.max(0, Number(((diskTotalGb - diskFreeGb) / 1024).toFixed(2))) : prev.disk_used_tb;

  const load1 = typeof host.load_1m === 'number' ? host.load_1m : null;
  const load5 = typeof host.load_5m === 'number' ? host.load_5m : null;
  const load15 = typeof host.load_15m === 'number' ? host.load_15m : null;
  const cpuCores = Number(host.cpu_cores ?? host.go_cpus ?? prev.cpu_cores) || prev.cpu_cores;
  const cpuPct =
    typeof host.cpu_usage_pct === 'number'
      ? host.cpu_usage_pct
      : load1 !== null
        ? Math.min(100, Number(((load1 / Math.max(1, cpuCores)) * 100).toFixed(1)))
        : prev.cpu_usage_pct;

  const npuObj = obj.npu as { devices?: Record<string, unknown>[] } | undefined;
  let npus: NpuTelemetryCard[] = prev.npus;
  if (Array.isArray(npuObj?.devices) && npuObj.devices.length > 0) {
    npus = npuObj.devices.map((d, idx) => ({
      index: Number(d.id ?? idx),
      name: String(d.name ?? 'Ascend 910B4-1'),
      health: String(d.health ?? 'OK'),
      power_w: Number(d.power_w ?? 0),
      temp_c: Number(d.temp_c ?? 0),
      hbm_used_gb: Number(((Number(d.hbm_used_mb ?? 0)) / 1024).toFixed(1)),
      hbm_total_gb: Math.max(1, Math.round(Number(d.hbm_total_mb ?? 65536) / 1024)),
      aicore_pct: Number(d.aicore_percent ?? d.aicore_pct ?? 0),
      workload: typeof d.assigned_service === 'string' ? d.assigned_service : undefined,
    }));
  }

  let srvorModels: SrvorModelHealth[] = prev.srvor_models;
  const srvorObj = obj.srvor as { services?: Record<string, { online?: boolean; latency_ms?: number }> } | undefined;
  const svcMap = srvorObj?.services ?? (obj.srvor as Record<string, { online?: boolean; latency_ms?: number }> | undefined);
  if (svcMap && typeof svcMap === 'object') {
    srvorModels = prev.srvor_models.map((m) => {
      const hit = svcMap[SRVOR_KEY_MAP[m.id] ?? m.id] ?? svcMap[m.id];
      if (!hit || typeof hit !== 'object') return m;
      return { ...m, online: Boolean(hit.online), latency_ms: hit.latency_ms ?? m.latency_ms };
    });
  }

  const mediaObj = obj.media_worker as { online?: boolean } | undefined;
  return {
    ...prev,
    arch: host.os && host.arch ? `${String(host.os)}/${String(host.arch)}` : prev.arch,
    cpu_cores: cpuCores,
    cpu_usage_pct: cpuPct,
    load_avg: load1 !== null && load5 !== null && load15 !== null ? `${load1.toFixed(2)} / ${load5.toFixed(2)} / ${load15.toFixed(2)}` : prev.load_avg,
    mem_used_gb: memUsedGb,
    mem_total_gb: memTotalGb,
    disk_mount: typeof host.disk_path === 'string' && host.disk_path ? host.disk_path : prev.disk_mount,
    disk_used_tb: diskUsedTb,
    disk_free_tb: diskFreeTb,
    disk_total_tb: diskTotalTb,
    npu_isolation: host.npu_isolation === 'pure_cpu_mode' ? 'ASCEND_RT_VISIBLE_DEVICES=""（纯 CPU 隔离）' : prev.npu_isolation,
    npus,
    srvor_models: srvorModels,
    media_worker_online: mediaObj?.online ?? prev.media_worker_online,
    updated_at: new Date().toLocaleTimeString('zh-CN', { hour12: false }),
  };
}

export function adaptWorkflowItems(rawItems: Record<string, unknown>[]): WorkflowItem[] {
  return rawItems.map((w, idx) => ({
    id: String(w.id ?? `wf_${idx}`),
    name: String(w.name ?? '未命名工作流'),
    module: String(w.module ?? w.category ?? '通用'),
    engine: String(w.engine ?? 'SRVOR'),
    status: w.status === 'ready' || w.ready === true ? 'ready' : w.ready === false ? 'offline' : 'ready',
    description: String(w.description ?? w.desc ?? ''),
    tags: Array.isArray(w.tags) ? (w.tags as string[]) : w.steps ? [`${String(w.steps)} 步推理`] : [],
  }));
}

export function adaptServiceComponents(rawItems: Record<string, unknown>[]): ServiceComponentItem[] {
  return rawItems.map((c) => ({
    name: String(c.name ?? '服务组件'),
    endpoint: String(c.endpoint ?? c.type ?? 'local'),
    status: c.online === false ? 'offline' : 'online',
    mode: c.readonly ? 'Read-Only' : String(c.mode ?? 'Active'),
    note: String(c.note ?? (c.online ? '节点运行正常' : '暂未连接')),
  }));
}
