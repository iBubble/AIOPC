import { api } from '@/lib/api';
import type { MediaAsset, PaginatedData, TaskRecord } from '@/types/api';
import {
  BUILTIN_OPEN_DATASETS,
  BUILTIN_OPEN_MODELS,
  type ExtractType,
  type HardwareCapabilityItem,
  type LongSideOption,
  type MotionTemplateItem,
  type OpenDatasetItem,
  type OpenModelItem,
  type ReplicaAlgo,
  type ReviewChecklist,
  type WindowSecOption,
} from './types';
import { DEFAULT_HARDWARE_CAPABILITIES } from './fourDimHelper';

export async function fetchAnalysisTasks(): Promise<TaskRecord[]> {
  const res = await api.get<PaginatedData<TaskRecord> | TaskRecord[]>('/api/v1/tasks', {
    query: { module: 'analysis', page: 1, page_size: 20 },
  });
  return Array.isArray(res) ? res : Array.isArray(res?.items) ? res.items : [];
}

export async function deleteAnalysisTask(taskId: string): Promise<void> {
  await api.delete(`/api/v1/tasks/${encodeURIComponent(taskId)}?delete_asset=1`);
}

export async function fetchVideoAssets(): Promise<MediaAsset[]> {
  try {
    const res = await api.get<PaginatedData<MediaAsset> | MediaAsset[]>('/api/v1/assets', {
      query: { category: 'video', page: 1, page_size: 20 },
    });
    return Array.isArray(res) ? res : Array.isArray(res?.items) ? res.items : [];
  } catch {
    return [];
  }
}

export interface SubmitExtractPayload {
  source_asset_id?: string;
  source_name: string;
  extract_type: ExtractType;
  mode?: 'clay_white_model' | 'subject_clay';
  long_side: LongSideOption;
  window_sec: WindowSecOption;
}

export async function submitExtractTask(payload: SubmitExtractPayload): Promise<TaskRecord> {
  const res = await api.post<TaskRecord>('/api/v1/analysis/extract', payload);
  const id = res?.id || res?.task_id;
  if (!id) throw new Error('提交提取任务失败：服务端未返回有效任务 ID');
  return { ...res, id };
}

export async function fetchMotionTemplates(query?: {
  template_type?: string;
  review_status?: string;
}): Promise<MotionTemplateItem[]> {
  const res = await api.get<PaginatedData<MotionTemplateItem> | MotionTemplateItem[]>(
    '/api/v1/motion-templates',
    { query },
  );
  return Array.isArray(res) ? res : Array.isArray(res?.items) ? res.items : [];
}

export async function importMotionTemplate(payload: {
  name: string;
  template_type: ExtractType;
  output_asset_id?: string;
  long_side: LongSideOption;
  window_sec: WindowSecOption;
}): Promise<MotionTemplateItem> {
  const res = await api.post<MotionTemplateItem>('/api/v1/motion-templates/import', payload);
  if (!res?.id) throw new Error('导入动作模板失败：服务端未返回模板记录');
  return res;
}

export async function approveMotionTemplate(
  id: string,
  checklist: ReviewChecklist,
  note: string,
): Promise<void> {
  await api.post<unknown>(`/api/v1/motion-templates/${encodeURIComponent(id)}/approve`, {
    approved: checklist.subject_clear && checklist.motion_smooth && checklist.no_ghosting,
    checklist,
    note,
  });
}

export async function deleteMotionTemplate(id: string): Promise<void> {
  await api.delete(`/api/v1/motion-templates/${encodeURIComponent(id)}`);
}

export interface SubmitMotionReplicaPayload {
  source_asset_id?: string;
  source_name: string;
  reference_views: { view: 'front' | 'side' | 'back'; asset_id?: string; filename: string }[];
  algorithm: ReplicaAlgo;
  aspect_ratio: '9:16' | '16:9' | '1:1';
  steps: number;
  lora_id?: string;
}

export async function submitMotionReplica(payload: SubmitMotionReplicaPayload): Promise<TaskRecord> {
  const res = await api.post<TaskRecord>('/api/v1/analysis/motion-replica', payload);
  const id = res?.id || res?.task_id;
  if (!id) throw new Error('提交原片动作复刻失败：服务端未返回有效任务 ID');
  return { ...res, id };
}

interface RawOpenModel extends Partial<OpenModelItem> {
  commercial_allowed?: boolean;
  capability_zh?: string;
  deployment_status_local?: string;
  organization?: string;
  repo_url?: string;
  recommended_modules?: string[];
}

interface RawOpenDataset extends Partial<OpenDatasetItem> {
  commercial_allowed?: boolean;
  description_zh?: string;
  use_in_opc?: string;
  category?: string;
  format?: string;
  source_url?: string;
}

function resolveCommercialFlag(rawFlag: unknown, legacyFlag: unknown, license?: string): boolean {
  if (typeof rawFlag === 'boolean') return rawFlag;
  if (typeof legacyFlag === 'boolean') return legacyFlag;
  const lic = (license || '').toLowerCase();
  if (!lic) return false;
  if (/non-commercial|research-only|academic|\bnc\b|非商|学术/.test(lic)) return false;
  return /cc-by-4\.0|apache-2\.0|\bmit\b|bsd/.test(lic);
}

interface OpenLicensesResponse {
  models?: RawOpenModel[];
  related_models?: RawOpenModel[];
  datasets?: RawOpenDataset[];
  hardware_capabilities?: HardwareCapabilityItem[];
}

export async function fetchOpenDatasets(): Promise<{
  models: OpenModelItem[];
  datasets: OpenDatasetItem[];
  hardwareCapabilities: HardwareCapabilityItem[];
  fallback: boolean;
}> {
  try {
    let res: OpenLicensesResponse | null = null;
    try {
      res = await api.get<OpenLicensesResponse>('/api/v1/analysis/open-licenses');
    } catch {
      res = await api.get<OpenLicensesResponse>('/api/v1/motion-templates/open-datasets');
    }
    const rawModels = res?.models?.length ? res.models : res?.related_models ?? [];
    const normalizedModels: OpenModelItem[] = rawModels.length
      ? rawModels.map((m, idx) => {
          const commercialOk = resolveCommercialFlag(m.commercial_allowed, m.commercial_ok, m.license);
          return {
            id: m.id || `model_${idx}`,
            name: m.name || '未命名模型',
            category: m.category || '开源动作与分割模型',
            organization: m.organization || '',
            repo_url: m.repo_url || '',
            license: m.license || '以发行方协议为准',
            commercial_ok: commercialOk,
            commercial_note:
              m.commercial_note ||
              (commercialOk
                ? '开源协议支持商业化部署，上线前请按协议保留版权与授权声明。'
                : '存在学术或非商用条款约束，严禁直接用于未授权商用权重分发。'),
            srvor_mapping: m.srvor_mapping || m.deployment_status_local || '本地推理映射参考',
            local_path: m.local_path || '',
            summary: m.summary || m.capability_zh || '',
            recommended_modules: Array.isArray(m.recommended_modules) ? m.recommended_modules : [],
          };
        })
      : BUILTIN_OPEN_MODELS;
    const normalizedDatasets: OpenDatasetItem[] = res?.datasets?.length
      ? res.datasets.map((d, idx) => {
          const commercialOk = resolveCommercialFlag(d.commercial_allowed, d.commercial_ok, d.license);
          return {
            id: d.id || `ds_${idx}`,
            name: d.name || '未命名数据集',
            category: d.category || '',
            format: d.format || '',
            license: d.license || '以数据集许可协议为准',
            commercial_ok: commercialOk,
            commercial_note:
              d.commercial_note ||
              d.use_in_opc ||
              (commercialOk ? '遵循开源署名协议可商用或二次开发。' : '严格限学术与非商业评测参考。'),
            scale: d.scale || '开源公开基准集',
            usage_scope: d.usage_scope || d.use_in_opc || '',
            description: d.description || d.description_zh || '',
            source_url: d.source_url || '',
          };
        })
      : BUILTIN_OPEN_DATASETS;
    const caps = Array.isArray(res?.hardware_capabilities) && res.hardware_capabilities.length > 0
      ? res.hardware_capabilities
      : DEFAULT_HARDWARE_CAPABILITIES;
    return { models: normalizedModels, datasets: normalizedDatasets, hardwareCapabilities: caps, fallback: false };
  } catch {
    return {
      models: BUILTIN_OPEN_MODELS,
      datasets: BUILTIN_OPEN_DATASETS,
      hardwareCapabilities: DEFAULT_HARDWARE_CAPABILITIES,
      fallback: true,
    };
  }
}
