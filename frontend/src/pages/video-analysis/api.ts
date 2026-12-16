import { api } from '@/lib/api';
import type { MediaAsset, PaginatedData, TaskRecord } from '@/types/api';
import {
  BUILTIN_OPEN_DATASETS,
  BUILTIN_OPEN_MODELS,
  FALLBACK_MOTION_TEMPLATES,
  type ExtractType,
  type LongSideOption,
  type MotionTemplateItem,
  type OpenDatasetItem,
  type OpenModelItem,
  type ReplicaAlgo,
  type ReviewChecklist,
  type WindowSecOption,
} from './types';

function isStubObject(val: unknown): boolean {
  if (!val || typeof val !== 'object') return true;
  const rec = val as Record<string, unknown>;
  return rec.stub === true || rec.implemented === false;
}

export async function fetchAnalysisTasks(): Promise<{ items: TaskRecord[]; fallback: boolean }> {
  try {
    const res = await api.get<PaginatedData<TaskRecord> | TaskRecord[]>('/api/v1/tasks', {
      query: { module: 'analysis', page: 1, page_size: 20 },
    });
    const list = Array.isArray(res) ? res : Array.isArray(res?.items) ? res.items : [];
    return { items: list, fallback: false };
  } catch {
    return { items: [], fallback: true };
  }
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
  long_side: LongSideOption;
  window_sec: WindowSecOption;
}

export async function submitExtractTask(
  payload: SubmitExtractPayload,
): Promise<{ task: TaskRecord; fallback: boolean }> {
  try {
    const res = await api.post<TaskRecord>('/api/v1/analysis/extract', payload);
    if (!isStubObject(res) && (res.id || res.task_id)) {
      return { task: { ...res, id: res.id || res.task_id || '' }, fallback: false };
    }
  } catch {
    // 后端未就绪或离线时优雅降级为本地演示任务
  }
  const nowId = `tsk_ext_${Date.now().toString(36)}`;
  const typeLabel = payload.extract_type === 'white_model' ? '人体白模' : '时序黑白深度';
  return {
    fallback: true,
    task: {
      id: nowId,
      module: 'analysis',
      title: `${payload.source_name} · ${typeLabel} (${payload.long_side}px / ${payload.window_sec}s)`,
      status: 'completed',
      progress: 100,
      stage: '离线预览提取完成',
      message: '后端推理服务暂未响应，已生成交互式对比预览帧',
      params_snapshot: { ...payload },
      updated_at: new Date().toISOString(),
    },
  };
}

export async function fetchMotionTemplates(query?: {
  template_type?: string;
  review_status?: string;
}): Promise<{ items: MotionTemplateItem[]; fallback: boolean }> {
  try {
    const res = await api.get<PaginatedData<MotionTemplateItem> | MotionTemplateItem[]>(
      '/api/v1/motion-templates',
      { query },
    );
    if (!isStubObject(res)) {
      const list = Array.isArray(res) ? res : Array.isArray(res?.items) ? res.items : [];
      if (list.length > 0) return { items: list, fallback: false };
    }
  } catch {
    // 降级到预置动作素材样例
  }
  return { items: FALLBACK_MOTION_TEMPLATES, fallback: true };
}

export async function importMotionTemplate(payload: {
  name: string;
  template_type: ExtractType;
  output_asset_id?: string;
  long_side: LongSideOption;
  window_sec: WindowSecOption;
}): Promise<{ item: MotionTemplateItem; fallback: boolean }> {
  try {
    const res = await api.post<MotionTemplateItem>('/api/v1/motion-templates/import', payload);
    if (!isStubObject(res) && res.id) {
      return { item: res, fallback: false };
    }
  } catch {
    // 离线降级创建本地预览条目
  }
  return {
    fallback: true,
    item: {
      id: `mot_imp_${Date.now().toString(36)}`,
      name: payload.name,
      template_type: payload.template_type,
      source_type: 'imported',
      output_asset_id: payload.output_asset_id,
      long_side: payload.long_side,
      window_sec: payload.window_sec,
      duration_sec: payload.window_sec,
      review_status: 'pending_review',
      review_checklist: { subject_clear: false, motion_smooth: false, no_ghosting: false },
      created_at: new Date().toLocaleString('zh-CN', { hour12: false }),
    },
  };
}

export async function approveMotionTemplate(
  id: string,
  checklist: ReviewChecklist,
  note: string,
): Promise<{ fallback: boolean }> {
  try {
    const res = await api.post<unknown>(`/api/v1/motion-templates/${encodeURIComponent(id)}/approve`, {
      approved: checklist.subject_clear && checklist.motion_smooth && checklist.no_ghosting,
      checklist,
      note,
    });
    if (!isStubObject(res)) return { fallback: false };
  } catch {
    // 离线降级更新本地验收态
  }
  return { fallback: true };
}

export interface SubmitMotionReplicaPayload {
  source_asset_id?: string;
  source_name: string;
  reference_views: { view: 'front' | 'side' | 'back'; asset_id?: string; filename: string }[];
  algorithm: ReplicaAlgo;
  aspect_ratio: '9:16' | '16:9' | '1:1';
  steps: number;
}

export async function submitMotionReplica(
  payload: SubmitMotionReplicaPayload,
): Promise<{ task: TaskRecord; fallback: boolean }> {
  try {
    const res = await api.post<TaskRecord>('/api/v1/analysis/motion-replica', payload);
    if (!isStubObject(res) && (res.id || res.task_id)) {
      return { task: { ...res, id: res.id || res.task_id || '' }, fallback: false };
    }
  } catch {
    // 离线降级任务
  }
  return {
    fallback: true,
    task: {
      id: `tsk_mrep_${Date.now().toString(36)}`,
      module: 'analysis',
      title: `${payload.algorithm} 多视图复刻 · ${payload.source_name}`,
      status: 'running',
      progress: 42,
      seg_idx: 2,
      seg_total: 4,
      stage: '多视图姿态绑定',
      message: `${payload.reference_views.length} 视角参考图已对齐 · ${payload.steps} 步采样（预览队列）`,
      params_snapshot: { ...payload },
      updated_at: new Date().toISOString(),
    },
  };
}

export async function fetchOpenDatasets(): Promise<{
  models: OpenModelItem[];
  datasets: OpenDatasetItem[];
  fallback: boolean;
}> {
  try {
    const res = await api.get<{ models?: OpenModelItem[]; datasets?: OpenDatasetItem[] }>(
      '/api/v1/motion-templates/open-datasets',
    );
    if (!isStubObject(res) && (res.models?.length || res.datasets?.length)) {
      return {
        models: res.models?.length ? res.models : BUILTIN_OPEN_MODELS,
        datasets: res.datasets?.length ? res.datasets : BUILTIN_OPEN_DATASETS,
        fallback: false,
      };
    }
  } catch {
    // 使用内置合规基准数据
  }
  return { models: BUILTIN_OPEN_MODELS, datasets: BUILTIN_OPEN_DATASETS, fallback: true };
}
