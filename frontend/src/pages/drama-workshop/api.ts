import { api } from '@/lib/api';
import type { PaginatedData } from '@/types/api';
import { SAMPLE_DRAMA_PROJECTS } from './sampleData';
import type { DramaInputType, DramaProjectDetail } from './types';

function isStub(val: unknown): boolean {
  if (!val || typeof val !== 'object') return true;
  const r = val as Record<string, unknown>;
  return r.stub === true || r.implemented === false;
}

function normalizeProject(raw: Partial<DramaProjectDetail>): DramaProjectDetail {
  const base = SAMPLE_DRAMA_PROJECTS[0];
  return {
    id: raw.id || `drm_${Date.now().toString(36)}`,
    title: raw.title || '未命名短剧拆解工程',
    input_type: raw.input_type === 'video_url' ? 'video_url' : 'local_video',
    source_asset_id: raw.source_asset_id,
    source_url: raw.source_url,
    target_segment_sec: raw.target_segment_sec ?? 8,
    status: raw.status || 'completed',
    director_thinking: raw.director_thinking?.core_conflict ? raw.director_thinking : base.director_thinking,
    character_bible: Array.isArray(raw.character_bible) && raw.character_bible.length > 0 ? raw.character_bible : base.character_bible,
    storyboard: Array.isArray(raw.storyboard) && raw.storyboard.length > 0 ? raw.storyboard : base.storyboard,
    created_at: raw.created_at || new Date().toLocaleString('zh-CN', { hour12: false }),
    is_demo: raw.is_demo,
  };
}

export async function fetchDramaProjects(): Promise<{ items: DramaProjectDetail[]; fallback: boolean }> {
  try {
    const res = await api.get<PaginatedData<DramaProjectDetail> | DramaProjectDetail[]>('/api/v1/drama/projects');
    if (!isStub(res)) {
      const list = Array.isArray(res) ? res : Array.isArray(res?.items) ? res.items : [];
      if (list.length > 0) return { items: list.map(normalizeProject), fallback: false };
    }
  } catch {
    // 后端未就绪或离线时降级展示示例工程
  }
  return { items: SAMPLE_DRAMA_PROJECTS, fallback: true };
}

export async function fetchDramaProjectDetail(
  id: string,
  cached?: DramaProjectDetail,
): Promise<{ project: DramaProjectDetail; fallback: boolean }> {
  try {
    const res = await api.get<DramaProjectDetail>(`/api/v1/drama/projects/${encodeURIComponent(id)}`);
    if (!isStub(res) && res.id) {
      return { project: normalizeProject(res), fallback: false };
    }
  } catch {
    // 使用缓存或示例工程平滑还原
  }
  const found = cached || SAMPLE_DRAMA_PROJECTS.find((p) => p.id === id) || SAMPLE_DRAMA_PROJECTS[0];
  return { project: found, fallback: true };
}

export interface SubmitDecomposePayload {
  title: string;
  input_type: DramaInputType;
  source_asset_id?: string;
  source_url?: string;
  target_segment_sec: number;
}

export async function submitDramaDecompose(
  payload: SubmitDecomposePayload,
): Promise<{ project: DramaProjectDetail; fallback: boolean }> {
  try {
    const res = await api.post<DramaProjectDetail>('/api/v1/drama/decompose', payload);
    if (!isStub(res) && res.id) {
      return { project: normalizeProject(res), fallback: false };
    }
  } catch {
    // 离线降级即时生成结构化导演拆解报告预览
  }

  const seg = Math.max(3, Math.min(30, payload.target_segment_sec));
  const tpl = SAMPLE_DRAMA_PROJECTS[0];
  const scaledStoryboard = tpl.storyboard.map((shot, idx) => ({
    ...shot,
    start_sec: idx * seg,
    end_sec: (idx + 1) * seg,
  }));

  return {
    fallback: true,
    project: {
      ...tpl,
      id: `drm_new_${Date.now().toString(36)}`,
      title: payload.title.trim() || '新建短剧智能拆解工程',
      input_type: payload.input_type,
      source_asset_id: payload.source_asset_id,
      source_url: payload.source_url,
      target_segment_sec: seg,
      status: 'completed',
      storyboard: scaledStoryboard,
      created_at: new Date().toLocaleString('zh-CN', { hour12: false }),
      is_demo: true,
    },
  };
}

export function downloadDramaProjectJson(project: DramaProjectDetail): void {
  const blob = new Blob([JSON.stringify(project, null, 2)], { type: 'application/json;charset=utf-8' });
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = `${project.id}_${project.title.replace(/[^\u4e00-\u9fa5\w-]+/g, '_')}.json`;
  document.body.appendChild(a);
  a.click();
  a.remove();
  URL.revokeObjectURL(url);
}
