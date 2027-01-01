import { api } from '@/lib/api';
import type { PaginatedData, TaskRecord } from '@/types/api';
import type {
  AspectLockPolicy,
  CharacterSummary,
  CropRatio,
  CutPointCandidate,
  MotionSummary,
  OriginalAnalyzeResult,
} from './types';

export async function fetchReplicaResources(): Promise<{
  characters: CharacterSummary[];
  motions: MotionSummary[];
}> {
  const [charRes, motRes] = await Promise.allSettled([
    api.get<PaginatedData<CharacterSummary> | CharacterSummary[]>('/api/v1/characters', {
      query: { kind: 'portrait', page_size: 50 },
    }),
    api.get<PaginatedData<MotionSummary> | MotionSummary[]>('/api/v1/motion-templates', {
      query: { page_size: 50 },
    }),
  ]);
  const characters =
    charRes.status === 'fulfilled'
      ? Array.isArray(charRes.value)
        ? charRes.value
        : charRes.value?.items ?? []
      : [];
  const motions =
    motRes.status === 'fulfilled'
      ? Array.isArray(motRes.value)
        ? motRes.value
        : motRes.value?.items ?? []
      : [];
  return { characters, motions };
}

export async function fetchReplicaTasks(): Promise<TaskRecord[]> {
  const res = await api.get<PaginatedData<TaskRecord> | TaskRecord[]>('/api/v1/tasks', {
    query: { module: 'replica', page: 1, page_size: 20 },
  });
  return Array.isArray(res) ? res : res?.items ?? [];
}

export async function deleteReplicaTask(taskId: string): Promise<void> {
  await api.delete(`/api/v1/tasks/${encodeURIComponent(taskId)}?delete_asset=1`);
}

export interface WhiteModelReplicaPayload {
  prompt: string;
  prompt_normalized?: string;
  character_id?: string;
  character_asset_ids?: string[];
  motion_template_id?: string;
  white_model_asset_id?: string;
  audio_asset_id?: string;
  keep_motion_audio: boolean;
  aspect_policy: AspectLockPolicy;
  consistency_strength: number;
  seed: number;
  lora_id?: string;
  lora?: { name: string; local_path: string; scale: number };
}

export async function submitWhiteModelReplica(payload: WhiteModelReplicaPayload): Promise<TaskRecord> {
  const res = await api.post<TaskRecord>('/api/v1/replica/white-model', payload);
  const id = res?.id || res?.task_id;
  if (!id) throw new Error('提交白模动作迁移失败：服务端未返回有效任务 ID');
  return { ...res, id };
}

export async function analyzeOriginalVideo(payload: {
  source_asset_id?: string;
  source_name: string;
  portrait_asset_id?: string;
  crop_ratio: CropRatio;
}): Promise<OriginalAnalyzeResult> {
  const res = await api.post<OriginalAnalyzeResult>('/api/v1/replica/original/analyze', {
    source_video_asset_id: payload.source_asset_id,
    source_asset_id: payload.source_asset_id,
    source_name: payload.source_name,
    character_asset_id: payload.portrait_asset_id,
    portrait_asset_id: payload.portrait_asset_id,
    crop_ratio: payload.crop_ratio,
  });
  if (!res?.analysis_id) {
    throw new Error('分析失败：服务端未返回有效的分析结果与切点数据');
  }
  return {
    ...res,
    cut_points: Array.isArray(res.cut_points) ? res.cut_points : [],
  };
}

export interface StartOriginalReplicaPayload {
  analysis_id: string;
  source_asset_id?: string;
  source_name: string;
  portrait_asset_id?: string;
  character_id?: string;
  motion_template_id?: string;
  prompt?: string;
  prompt_normalized?: string;
  crop_ratio: CropRatio;
  cut_points: CutPointCandidate[];
  resume_from_task_id?: string;
  completed_segments?: number[];
  lora?: { name: string; local_path: string; scale: number };
}

export async function startOriginalReplica(payload: StartOriginalReplicaPayload): Promise<TaskRecord> {
  const res = await api.post<TaskRecord>('/api/v1/replica/original/start', payload);
  const id = res?.id || res?.task_id;
  if (!id) throw new Error('启动原视频单人替换失败：服务端未返回有效任务 ID');
  return { ...res, id };
}
