import { api } from '@/lib/api';
import type { PaginatedData } from '@/types/api';
import { SAMPLE_DRAMA_PROJECTS } from './sampleData';
import type {
  CharacterBibleItem,
  DirectorThinking,
  DramaInputType,
  DramaProjectDetail,
  EmotionPoint,
  StoryboardShot,
} from './types';

function isStub(val: unknown): boolean {
  if (!val || typeof val !== 'object') return true;
  const r = val as Record<string, unknown>;
  return r.stub === true || r.implemented === false;
}

const EMPTY_THINKING: DirectorThinking = {
  core_conflict: '',
  golden_hook_3s: '',
  narrative_rhythm: '',
  visual_tone: '',
  emotion_curve: [],
};

function normalizeEmotionCurve(raw: unknown, segSec: number): EmotionPoint[] {
  if (!Array.isArray(raw)) return [];
  return raw.map((item, idx) => {
    if (typeof item === 'string') {
      const pct = Math.min(96, 35 + Math.round(((idx + 1) / Math.max(1, raw.length)) * 55));
      return { time_sec: idx * segSec, label: item, intensity: pct, beat: item };
    }
    const o = (item || {}) as Record<string, unknown>;
    return {
      time_sec: Number(o.time_sec ?? idx * segSec),
      label: String(o.label ?? o.stage ?? `节点 ${idx + 1}`),
      intensity: Number(o.intensity ?? 60),
      beat: String(o.beat ?? o.note ?? o.label ?? ''),
    };
  });
}

function normalizeThinking(raw: unknown, segSec: number): DirectorThinking {
  if (!raw || typeof raw !== 'object') return { ...EMPTY_THINKING };
  const t = raw as Record<string, unknown>;
  return {
    core_conflict: String(t.core_conflict ?? t.conflict ?? ''),
    golden_hook_3s: String(t.golden_hook_3s ?? t.golden_hook ?? t.hook ?? ''),
    narrative_rhythm: String(t.narrative_rhythm ?? t.pacing_notes ?? t.pacing ?? ''),
    visual_tone: String(t.visual_tone ?? t.style_tone ?? t.visual_style ?? ''),
    emotion_curve: normalizeEmotionCurve(t.emotion_curve, segSec),
  };
}

function normalizeCharacters(raw: unknown): CharacterBibleItem[] {
  if (!Array.isArray(raw)) return [];
  return raw.map((item, idx) => {
    const c = (item || {}) as Record<string, unknown>;
    return {
      id: String(c.id ?? `chr_${idx + 1}`),
      name: String(c.name ?? `角色 ${idx + 1}`),
      role: String(c.role ?? '核心角色'),
      appearance: String(c.appearance ?? c.overall_prompt ?? ''),
      costume_props: String(c.costume_props ?? c.costume ?? ''),
      front_prompt: String(c.front_prompt ?? c.front_view_prompt ?? ''),
      side_prompt: String(c.side_prompt ?? c.side_view_prompt ?? ''),
      back_prompt: String(c.back_prompt ?? c.back_view_prompt ?? ''),
    };
  });
}

function parseTimeRange(raw: unknown, idx: number, segSec: number): [number, number] {
  if (typeof raw === 'string' && raw.includes('-')) {
    const parsePart = (p: string) => {
      const m = p.trim().match(/^(\d+):(\d+)$/);
      return m ? Number(m[1]) * 60 + Number(m[2]) : Number.NaN;
    };
    const [a, b] = raw.split('-').map(parsePart);
    if (Number.isFinite(a) && Number.isFinite(b) && b >= a) return [a, b];
  }
  return [idx * segSec, (idx + 1) * segSec];
}

function normalizeStoryboard(raw: unknown, segSec: number): StoryboardShot[] {
  if (!Array.isArray(raw)) return [];
  return raw.map((item, idx) => {
    const s = (item || {}) as Record<string, unknown>;
    const [fallbackStart, fallbackEnd] = parseTimeRange(s.time_range, idx, Number(s.duration_sec) || segSec);
    const dialogueParts = [s.dialogue, s.sound].filter((v) => typeof v === 'string' && v.trim()).join(' · ');
    return {
      shot_no: Number(s.shot_no ?? idx + 1),
      start_sec: s.start_sec !== undefined ? Number(s.start_sec) : fallbackStart,
      end_sec: s.end_sec !== undefined ? Number(s.end_sec) : fallbackEnd,
      shot_size: String(s.shot_size ?? '中景'),
      camera_movement: String(s.camera_movement ?? s.camera_move ?? '平稳推进'),
      visual_desc: String(s.visual_desc ?? s.action ?? ''),
      dialogue_sfx: String(s.dialogue_sfx ?? dialogueParts),
      h3_prompt: String(s.h3_prompt ?? s.prompt ?? ''),
    };
  });
}

function normalizeProject(raw: Record<string, unknown>): DramaProjectDetail {
  const segSec = Number(raw.target_segment_sec ?? 8) || 8;
  const statusRaw = String(raw.status ?? 'completed');
  const status: DramaProjectDetail['status'] =
    statusRaw === 'queued' || statusRaw === 'running' || statusRaw === 'failed' || statusRaw === 'completed'
      ? statusRaw
      : 'completed';
  return {
    id: String(raw.id ?? raw.project_id ?? `drm_${Date.now().toString(36)}`),
    title: String(raw.title ?? '未命名短剧拆解工程'),
    input_type: raw.input_type === 'video_url' ? 'video_url' : 'local_video',
    source_asset_id: typeof raw.source_asset_id === 'string' ? raw.source_asset_id : undefined,
    source_url: typeof raw.source_url === 'string' ? raw.source_url : undefined,
    target_segment_sec: segSec,
    status,
    director_thinking: normalizeThinking(raw.director_thinking, segSec),
    character_bible: normalizeCharacters(raw.character_bible),
    storyboard: normalizeStoryboard(raw.storyboard, segSec),
    created_at: String(raw.created_at ?? new Date().toLocaleString('zh-CN', { hour12: false })),
    is_demo: Boolean(raw.is_demo),
  };
}

export async function fetchDramaProjects(): Promise<{ items: DramaProjectDetail[]; fallback: boolean }> {
  try {
    const res = await api.get<PaginatedData<Record<string, unknown>> | Record<string, unknown>[]>('/api/v1/drama/projects');
    if (!isStub(res)) {
      const list = Array.isArray(res) ? res : Array.isArray(res?.items) ? res.items : [];
      if (list.length > 0) return { items: list.map(normalizeProject), fallback: false };
      return { items: [], fallback: false };
    }
  } catch {
    // 未登录或离线时降级展示示例工程
  }
  return { items: SAMPLE_DRAMA_PROJECTS, fallback: true };
}

export async function fetchDramaProjectDetail(
  id: string,
  cached?: DramaProjectDetail,
): Promise<{ project: DramaProjectDetail; fallback: boolean }> {
  try {
    const res = await api.get<Record<string, unknown>>(`/api/v1/drama/projects/${encodeURIComponent(id)}`);
    if (!isStub(res) && (res.id || res.project_id)) {
      return { project: normalizeProject(res), fallback: false };
    }
  } catch {
    // 保留已有缓存状态
  }
  const found = cached || SAMPLE_DRAMA_PROJECTS.find((p) => p.id === id) || SAMPLE_DRAMA_PROJECTS[0];
  return { project: found, fallback: Boolean(found.is_demo) };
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
  const res = await api.post<Record<string, unknown>>('/api/v1/drama/decompose', payload);
  if (!isStub(res) && (res.id || res.project_id)) {
    return { project: normalizeProject({ ...payload, ...res }), fallback: false };
  }
  throw new Error('服务端未返回有效拆解工程编号');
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
