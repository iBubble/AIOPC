export type HistoryReportType =
  | 'all'
  | 'drama_decompose'
  | 'video_analysis'
  | 'video_replica'
  | 'prompt_extract';

export interface AssetLineageEdge {
  id: string;
  parent_asset_id: string;
  child_asset_id: string;
  edge_type: string;
  task_id?: string;
  meta?: Record<string, unknown>;
  created_at?: string;
}

export interface AssetLineageNode {
  id: string;
  label?: string;
  filename?: string;
  asset_type?: string;
  source_tag?: string;
  url?: string;
}

export interface DirectorThinkingPayload {
  core_conflict?: string;
  golden_hook?: string;
  emotion_curve?: string | string[];
  pacing_notes?: string;
  [key: string]: unknown;
}

export interface CharacterBibleEntry {
  name: string;
  role?: string;
  appearance?: string;
  overall_prompt?: string;
  front_prompt?: string;
  front_view_prompt?: string;
  side_prompt?: string;
  side_view_prompt?: string;
  back_prompt?: string;
  back_view_prompt?: string;
}

export interface StoryboardShot {
  shot_no?: number;
  time_range?: string;
  duration_sec?: number;
  shot_size?: string;
  camera?: string;
  camera_move?: string;
  visual?: string;
  action?: string;
  dialogue?: string;
  sound?: string;
  prompt_en?: string;
  h3_prompt?: string;
}

export interface HistoryReportPayload {
  director_thinking?: DirectorThinkingPayload;
  character_bible?: CharacterBibleEntry[];
  storyboard?: StoryboardShot[];
  analysis_summary?: Record<string, unknown>;
  extracted_prompts?: Array<{ title?: string; prompt_zh?: string; prompt_en?: string }>;
  [key: string]: unknown;
}

export interface HistoryReportItem {
  id: string;
  report_type: Exclude<HistoryReportType, 'all'> | string;
  ref_id?: string;
  title: string;
  duration_sec?: number;
  resolution?: string;
  summary?: string;
  report_payload?: HistoryReportPayload;
  lineage_edges?: AssetLineageEdge[];
  lineage_nodes?: AssetLineageNode[];
  started_at?: string | null;
  finished_at?: string | null;
  generation_duration_ms?: number | null;
  created_at?: string;
}

export const REPORT_TYPE_META: Record<
  string,
  { label: string; tone: 'accent' | 'ok' | 'avatar' | 'warn' }
> = {
  drama_decompose: { label: '短剧拆解', tone: 'accent' },
  video_analysis: { label: '视频分析', tone: 'ok' },
  video_replica: { label: '视频复刻', tone: 'warn' },
  prompt_extract: { label: '提示词提取', tone: 'avatar' },
};

export function formatDuration(sec?: number): string {
  if (!sec || sec <= 0) return '--';
  const total = Math.round(sec);
  const m = Math.floor(total / 60);
  const s = total % 60;
  return m > 0 ? `${m}m ${String(s).padStart(2, '0')}s` : `${s}s`;
}

export function formatDateTime(iso?: string): string {
  if (!iso) return '--';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString('zh-CN', { hour12: false });
}
