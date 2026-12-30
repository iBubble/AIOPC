import type {
  HostTelemetry,
  NpuTelemetryCard,
  ServiceComponentItem,
  SrvorModelHealth,
  SystemComplianceLineageSummary,
  WorkflowItem,
} from './types';

const SRVOR_KEY_MAP: Record<string, string> = {
  gateway: 'gateway',
  qwen38: 'llm_qwen',
  z_image: 't2i_zimage',
  qwen_edit: 'i2i_qwen',
  minimax_h3: 'video_h3',
  music_yue2: 'music_yue2',
  voice_clone: 'voiceclone',
  cosy_voice3: 'cosyvoice3',
  subtitle_rmbg: 'subtitle',
  lipsync: 'lipsync',
  avatar_engine: 'avatar_engine',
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
      index: Number(d.id ?? idx + 2),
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

export function buildSystemSummary(
  pluginsRes: Record<string, unknown> | null,
  matrixRes: Record<string, unknown> | null,
  versionStr: string,
  loraLen: number,
): SystemComplianceLineageSummary {
  const sum = (pluginsRes?.summary ?? {}) as Record<string, unknown>;
  const openModels = Array.isArray(pluginsRes?.open_source_models) ? pluginsRes.open_source_models : [];
  const openDatasets = Array.isArray(pluginsRes?.open_motion_datasets) ? pluginsRes.open_motion_datasets : [];
  const lin = (matrixRes?.lineage_summary ?? {}) as Record<string, unknown>;
  const comp = (matrixRes?.compliance_summary ?? {}) as Record<string, unknown>;
  const h3Loras = Array.isArray(matrixRes?.tested_h3_loras) ? matrixRes.tested_h3_loras : [];
  const boundaries = Array.isArray(matrixRes?.hardware_boundaries)
    ? matrixRes.hardware_boundaries.map((b) => (typeof b === 'string' ? b : JSON.stringify(b)))
    : [
        'NPU 0–1 宿主机主业务严格隔离，OPC 仅调度/监控 NPU 2–7 (6×910B4-1)',
        ':29102 MiniMax-H3 仅支持 input_references + 单 lora 对象，禁用 images[]/loras[]',
        ':29196 Depth-Anything-V2-Small ONNX 与 CPU 降级双态无缝切换',
      ];
  const caps = Array.isArray(matrixRes?.capability_matrix)
    ? matrixRes.capability_matrix.slice(0, 6).map((c) => (typeof c === 'string' ? c : String((c as { name?: string })?.name ?? '')))
    : [];
  return {
    version: String(matrixRes?.version ?? versionStr ?? 'v2.0.0') || 'v2.0.0',
    peftLoraCount: Math.max(loraLen, Number(sum.peft_lora_count ?? 19)),
    verifiedLoraCount: Number(sum.verified_peft_lora_count ?? 15),
    turboCount: Number(sum.turbo_accelerator_count ?? 2),
    testedH3LoraCount: h3Loras.length || 11,
    openModelsCount: openModels.length || 17,
    openDatasetsCount: openDatasets.length || 6,
    commercialModelsCount: Number(comp.commercial_models_count ?? 10),
    lineageEdgesTotal: Number(lin.total_edges ?? lin.edges_count ?? 0),
    complianceMode: String(comp.mode ?? 'Local-First · AES-256-GCM · 纯 CPU 隔离'),
    hardwareBoundaries: boundaries.filter(Boolean),
    capabilityHighlights: caps.filter(Boolean),
  };
}
