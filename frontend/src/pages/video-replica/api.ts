import { api } from '@/lib/api';
import type { PaginatedData, TaskRecord } from '@/types/api';
import {
  FALLBACK_ANALYZE_RESULT,
  FALLBACK_CHARACTERS,
  FALLBACK_INTERRUPTED_TASK,
  FALLBACK_MOTIONS,
  type AspectLockPolicy,
  type CharacterSummary,
  type CropRatio,
  type CutPointCandidate,
  type MotionSummary,
  type OriginalAnalyzeResult,
} from './types';

function isStub(val: unknown): boolean {
  if (!val || typeof val !== 'object') return true;
  const r = val as Record<string, unknown>;
  return r.stub === true || r.implemented === false;
}

export async function fetchReplicaResources(): Promise<{
  characters: CharacterSummary[];
  motions: MotionSummary[];
  fallback: boolean;
}> {
  let characters = FALLBACK_CHARACTERS;
  let motions = FALLBACK_MOTIONS;
  let fallback = false;

  try {
    const res = await api.get<PaginatedData<CharacterSummary> | CharacterSummary[]>('/api/v1/characters');
    const list = !isStub(res) ? (Array.isArray(res) ? res : res.items || []) : [];
    if (list.length > 0) characters = list;
    else fallback = true;
  } catch {
    fallback = true;
  }

  try {
    const res = await api.get<PaginatedData<MotionSummary> | MotionSummary[]>('/api/v1/motion-templates');
    const list = !isStub(res) ? (Array.isArray(res) ? res : res.items || []) : [];
    if (list.length > 0) motions = list;
    else fallback = true;
  } catch {
    fallback = true;
  }

  return { characters, motions, fallback };
}

export async function fetchReplicaTasks(): Promise<{ items: TaskRecord[]; fallback: boolean }> {
  try {
    const res = await api.get<PaginatedData<TaskRecord> | TaskRecord[]>('/api/v1/tasks', {
      query: { module: 'replica', page: 1, page_size: 20 },
    });
    const list = !isStub(res) ? (Array.isArray(res) ? res : res.items || []) : [];
    if (list.length > 0) return { items: list, fallback: false };
  } catch {
    // 使用内置含断点示例的任务队列便于演练
  }
  return { items: [FALLBACK_INTERRUPTED_TASK], fallback: true };
}

export interface WhiteModelReplicaPayload {
  prompt: string;
  character_id?: string;
  motion_template_id?: string;
  keep_motion_audio: boolean;
  aspect_policy: AspectLockPolicy;
  consistency_strength: number;
  seed: number;
}

export async function submitWhiteModelReplica(
  payload: WhiteModelReplicaPayload,
): Promise<{ task: TaskRecord; fallback: boolean }> {
  try {
    const res = await api.post<TaskRecord>('/api/v1/replica/white-model', payload);
    if (!isStub(res) && (res.id || res.task_id)) {
      return { task: { ...res, id: res.id || res.task_id || '' }, fallback: false };
    }
  } catch {
    // 离线降级为分段演示任务
  }
  return {
    fallback: true,
    task: {
      id: `tsk_wm_${Date.now().toString(36)}`,
      module: 'replica',
      title: `白模动作迁移 · ${payload.motion_template_id || '自定义动作'}`,
      status: 'segmented',
      progress: 38,
      seg_idx: 2,
      seg_total: 5,
      stage: '白模骨架迁移采样',
      message: `一致性 ${payload.consistency_strength.toFixed(2)} · 种子 ${payload.seed}（演示队列）`,
      params_snapshot: { ...payload, mode: 'white_model' },
      updated_at: new Date().toISOString(),
    },
  };
}

export async function analyzeOriginalVideo(payload: {
  source_asset_id?: string;
  source_name: string;
  portrait_asset_id?: string;
  crop_ratio: CropRatio;
}): Promise<OriginalAnalyzeResult> {
  try {
    const res = await api.post<OriginalAnalyzeResult>('/api/v1/replica/original/analyze', payload);
    if (!isStub(res) && res.analysis_id && Array.isArray(res.cut_points)) {
      return { ...res, fallback: false };
    }
  } catch {
    // 离线返回交互式遮罩与切点复核结构
  }
  return {
    ...FALLBACK_ANALYZE_RESULT,
    analysis_id: `anl_${Date.now().toString(36)}`,
    source_name: payload.source_name,
    fallback: true,
  };
}

export interface StartOriginalReplicaPayload {
  analysis_id: string;
  source_asset_id?: string;
  source_name: string;
  portrait_asset_id?: string;
  crop_ratio: CropRatio;
  cut_points: CutPointCandidate[];
  resume_from_task_id?: string;
  completed_segments?: number[];
}

export async function startOriginalReplica(
  payload: StartOriginalReplicaPayload,
): Promise<{ task: TaskRecord; fallback: boolean }> {
  try {
    const res = await api.post<TaskRecord>('/api/v1/replica/original/start', payload);
    if (!isStub(res) && (res.id || res.task_id)) {
      return { task: { ...res, id: res.id || res.task_id || '' }, fallback: false };
    }
  } catch {
    // 离线演示分段替换启动
  }
  const segTotal = Math.max(1, payload.cut_points.filter((c) => c.selected).length + 1);
  const doneCount = payload.completed_segments?.length ?? 0;
  return {
    fallback: true,
    task: {
      id: payload.resume_from_task_id || `tsk_org_${Date.now().toString(36)}`,
      module: 'replica',
      title: `原视频单人替换 · ${payload.source_name}`,
      status: 'segmented',
      progress: Math.min(95, Math.round(((doneCount + 1) / segTotal) * 100)),
      seg_idx: Math.min(segTotal, doneCount + 1),
      seg_total: segTotal,
      stage: doneCount > 0 ? `已跳过已完成 ${doneCount} 段，从第 ${doneCount + 1} 段续跑` : '分段人物重绘中',
      message: `肖像裁切 ${payload.crop_ratio} · 已确认 ${segTotal - 1} 个换镜切点`,
      params_snapshot: { ...payload, mode: 'person_replace' },
      updated_at: new Date().toISOString(),
    },
  };
}
