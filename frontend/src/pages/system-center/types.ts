export type SystemTabId = 'telemetry' | 'workflows' | 'plugins' | 'brand-version';

export interface NpuTelemetryCard {
  index: number;
  name: string;
  health: 'OK' | 'WARN' | 'ERR' | string;
  power_w: number;
  temp_c: number;
  hbm_used_gb: number;
  hbm_total_gb: number;
  aicore_pct: number;
  workload?: string;
}

export interface SrvorModelHealth {
  id: string;
  name: string;
  port: number;
  role: string;
  online: boolean;
  latency_ms?: number;
}

export interface HostTelemetry {
  hostname: string;
  arch: string;
  cpu_cores: number;
  cpu_usage_pct: number;
  load_avg: string;
  mem_used_gb: number;
  mem_total_gb: number;
  disk_mount: string;
  disk_used_tb: number;
  disk_free_tb: number;
  disk_total_tb: number;
  npu_isolation: string;
  npus: NpuTelemetryCard[];
  srvor_models: SrvorModelHealth[];
  media_worker_online: boolean;
  updated_at: string;
}

export interface WorkflowItem {
  id: string;
  name: string;
  module: string;
  engine: string;
  status: 'ready' | 'beta' | 'offline';
  max_duration_sec?: number;
  description: string;
  tags?: string[];
}

export interface LoraPluginItem {
  id: string;
  display_name: string;
  engine: string;
  category: string;
  default_scale: number;
  size_mb: number;
  verified: boolean;
  description_zh: string;
  local_path?: string;
  verify_note?: string;
}

export interface SystemComplianceLineageSummary {
  version: string;
  peftLoraCount: number;
  verifiedLoraCount: number;
  turboCount: number;
  testedH3LoraCount: number;
  openModelsCount: number;
  openDatasetsCount: number;
  commercialModelsCount: number;
  lineageEdgesTotal: number;
  complianceMode: string;
  hardwareBoundaries: string[];
  capabilityHighlights: string[];
}

export interface ServiceComponentItem {
  name: string;
  endpoint: string;
  status: 'online' | 'degraded' | 'offline';
  mode: string;
  note: string;
}

export interface VersionInfo {
  version: string;
  go_version: string;
  arch: string;
  cpus: number;
  changelog?: { version: string; date: string; highlights: string[] }[];
}
