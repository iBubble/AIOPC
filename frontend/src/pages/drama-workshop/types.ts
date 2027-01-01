export type DramaInputType = 'local_video' | 'video_url';

export interface EmotionPoint {
  time_sec: number;
  label: string;
  intensity: number; // 0..100
  beat: string;
}

export interface DirectorThinking {
  core_conflict: string;
  golden_hook_3s: string;
  narrative_rhythm: string;
  visual_tone: string;
  emotion_curve: EmotionPoint[];
}

export interface CharacterBibleItem {
  id: string;
  name: string;
  role: string;
  appearance: string;
  costume_props: string;
  front_prompt: string;
  side_prompt: string;
  back_prompt: string;
}

export interface StoryboardShot {
  shot_no: number;
  start_sec: number;
  end_sec: number;
  shot_size: string;
  camera_movement: string;
  visual_desc: string;
  dialogue_sfx: string;
  h3_prompt: string;
}

export interface DramaSourceMeta {
  extractor?: string;
  platform?: string;
  title?: string;
  duration_sec?: number;
  resolution?: string;
  webpage_url?: string;
}

export interface DramaProjectDetail {
  id: string;
  title: string;
  input_type: DramaInputType;
  source_asset_id?: string;
  source_url?: string;
  source_meta?: DramaSourceMeta;
  target_segment_sec: number;
  status: 'queued' | 'running' | 'completed' | 'failed';
  error_message?: string;
  shot_count?: number;
  director_thinking: DirectorThinking;
  character_bible: CharacterBibleItem[];
  storyboard: StoryboardShot[];
  started_at?: string | null;
  finished_at?: string | null;
  active_duration_ms?: number;
  generation_duration_ms?: number | null;
  created_at: string;
}

export function formatSecRange(start: number, end: number): string {
  const fmt = (s: number) => {
    const m = Math.floor(s / 60);
    const r = Math.round(s % 60);
    return `${String(m).padStart(2, '0')}:${String(r).padStart(2, '0')}`;
  };
  return `${fmt(start)} – ${fmt(end)} (${Math.max(1, Math.round(end - start))}s)`;
}
