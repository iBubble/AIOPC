import { api } from '@/lib/api';
import type {
  AudioBalanceConfig,
  ClipCandidate,
  ClipProject,
  ClipVersion,
  FramingMode,
  MulticamTrackOffset,
  ProcessingMode,
  PublishAnalytic,
  SourceAssetItem,
  SubtitleCue,
} from './types';

export type {
  AudioBalanceConfig,
  ClipCandidate,
  ClipProject,
  ClipVersion,
  FramingMode,
  MulticamTrackOffset,
  ProcessingMode,
  PublishAnalytic,
  SourceAssetItem,
  SubtitleCue,
};

export type FramingModeV2 = FramingMode | 'portrait_follow';

export interface FramingOptionV2 {
  id: FramingModeV2;
  label: string;
  desc: string;
}

export const FRAMING_OPTIONS_V2: FramingOptionV2[] = [
  { id: 'face_track', label: '人脸跟随', desc: 'OpenCV 动态追踪主讲人面部中心' },
  { id: 'portrait_follow', label: '人像跟随', desc: '半身/全身主体构图平滑追踪' },
  { id: 'dual_split', label: '双人分屏', desc: '访谈双视角上下或左右联动分屏' },
  { id: 'crop_fill', label: '居中填充', desc: '满屏等比裁切无黑边适配目标画幅' },
  { id: 'keep_full', label: '保留全画幅', desc: '完整保留原片比例不裁切画面' },
];

export type SourceAssetRoleV2 = SourceAssetItem['role'] | 'demo';

export interface SourceAssetItemV2 extends Omit<SourceAssetItem, 'role'> {
  role: SourceAssetRoleV2;
  label?: string;
  keywords?: string[];
  order?: number;
  selected?: boolean;
}

export interface WordTimestampToken {
  word: string;
  start_sec: number;
  end_sec: number;
  confidence?: number;
  is_highlight?: boolean;
  is_risk?: boolean;
  risk_level?: string;
  risk_reason?: string;
}

export interface RiskWordItem {
  word: string;
  category?: string;
  severity?: 'yellow' | 'red' | string;
  suggestion?: string;
  start_sec?: number;
  end_sec?: number;
}

export interface SubtitleCueV2 extends SubtitleCue {
  index?: number;
  words?: WordTimestampToken[];
  risk_words?: RiskWordItem[];
  highlight_words?: string[];
  has_risk?: boolean;
  highlight_color?: string;
  is_highlight?: boolean;
}

export interface CandidateRangeItem {
  id: string;
  asset_id?: string;
  start_frame: number;
  end_frame: number;
  start_sec?: number;
  end_sec?: number;
  fps?: number;
  framing_mode?: FramingModeV2;
  volume?: number;
  label?: string;
}

export interface FaceTrackMeta {
  enabled?: boolean;
  mode?: FramingModeV2;
  smoothing_alpha?: number;
  deadzone_px?: number;
  detected_faces?: number;
  [key: string]: unknown;
}

export interface MulticamOffsetItem {
  track_index?: number;
  asset_id?: string;
  track_name?: string;
  filename?: string;
  offset_ms: number;
  confidence: number;
  is_valid?: boolean;
  error?: string;
}

export interface MulticamSyncReportV2 {
  enabled?: boolean;
  reference_index?: number;
  reference_asset_id?: string;
  offsets?: MulticamOffsetItem[];
  tracks?: MulticamOffsetItem[];
}

export interface AudioBalanceConfigV2 extends Partial<AudioBalanceConfig> {
  volume?: number;
  gain_db?: number;
  denoise?: boolean;
  loudnorm?: boolean;
  multicam_offset_ms?: number;
  voice_gain_db: number;
  bgm_gain_db: number;
  sfx_gain_db: number;
  normalize_lufs: number;
}

export interface ClipCandidateV2 extends Omit<ClipCandidate, 'framing_mode' | 'subtitle_cues' | 'audio_config'> {
  framing_mode: FramingModeV2;
  subtitle_cues: SubtitleCueV2[];
  audio_config: AudioBalanceConfigV2;
  ranges_json?: CandidateRangeItem[];
  face_track_meta?: FaceTrackMeta;
  review_notes?: string;
  version_tag?: string;
  risk_highlights?: unknown[];
  start_sec?: number;
  end_sec?: number;
  duration_sec?: number;
  source_video_asset_id?: string;
  srt_asset_id?: string;
}

export interface VersionDiffChange {
  candidate_id: string;
  title?: string;
  change_type: string;
  fields?: string[];
}

export interface VersionDiffSummary {
  prev_version_no?: number;
  candidate_count?: number;
  added_count?: number;
  removed_count?: number;
  modified_count?: number;
  approved_count?: number;
  rejected_count?: number;
  pending_count?: number;
  changed_fields?: string[];
  changes?: VersionDiffChange[];
  summary_text?: string;
}

export interface ClipVersionV2 extends ClipVersion {
  snapshot?: Record<string, unknown>;
  diff_summary?: VersionDiffSummary;
  created_by?: string;
}

export interface ExportHistoryItem {
  id?: string;
  format: string;
  filename?: string;
  asset_id?: string;
  download_url?: string;
  bundle_media?: boolean;
  clip_count?: number;
  created_by?: string;
  created_at?: string;
}

export interface AsrTranscriptV2 {
  source?: string;
  cue_count?: number;
  cues?: SubtitleCueV2[];
  words?: WordTimestampToken[];
  risk_summary?: { total_risks?: number; words?: string[] };
  engine?: string;
  model?: string;
}

export interface ClipProjectV2 extends Omit<ClipProject, 'source_assets' | 'multicam_sync'> {
  source_assets: SourceAssetItemV2[];
  multicam_sync?: MulticamSyncReportV2;
  asr_transcript?: AsrTranscriptV2;
  project_meta?: Record<string, unknown>;
  export_history?: ExportHistoryItem[];
  asset_count?: number;
  candidate_count?: number;
  srt_asset_id?: string;
  candidates?: ClipCandidateV2[];
  versions?: ClipVersionV2[];
}

export interface AnalyticsActionItem {
  priority?: string;
  target?: string;
  suggestion?: string;
  expected_impact?: string;
}

export interface AnalyticsDiagnosis {
  overall_score?: number;
  health_level?: string;
  hook_diagnosis?: string;
  retention_diagnosis?: string;
  conversion_diagnosis?: string;
  bottleneck_stage?: string;
  strengths?: string[];
  issues?: string[];
  action_items?: Array<string | AnalyticsActionItem>;
  next_clip_params?: Record<string, unknown>;
  model?: string;
  engine?: string;
  diagnosed_at?: string;
}

export interface AnalyticsLineageInfo {
  clip_project_id?: string;
  project_name?: string;
  asset_id?: string;
  clip_project?: { id?: string; name?: string; output_url?: string; clean_url?: string; srt_url?: string };
  lineage_edges?: Array<{ id?: string; parent_asset_id?: string; child_asset_id?: string; edge_type?: string }>;
  edges?: Array<{ id?: string; parent_asset_id?: string; child_asset_id?: string; edge_type?: string }>;
  [key: string]: unknown;
}

export interface PublishAnalyticV2 extends PublishAnalytic {
  project_name?: string;
  ctr_rate?: number;
  completion_rate?: number;
  conversion_count?: number;
  diagnosis_json?: AnalyticsDiagnosis;
  created_at?: string;
}

export interface AnalyzeProjectResponse {
  task_id: string;
  project_id: string;
  status: string;
  engine?: string;
  model?: string;
}

export interface RenderProjectPayload {
  candidate_id?: string;
  candidate_ids?: string[];
  range_ids?: string[];
  quality?: 'draft' | 'standard' | 'high';
  aspect_ratio?: string;
  resolution?: string;
  fps?: number;
  denoise?: boolean;
  loudnorm?: boolean;
  bgm_asset_id?: string;
  bgm_volume?: number;
}

export function normalizeFramingModeV2(raw?: string | null): FramingModeV2 {
  switch ((raw || '').trim()) {
    case 'face_track':
    case 'portrait_follow':
    case 'dual_split':
    case 'crop_fill':
    case 'keep_full':
      return raw!.trim() as FramingModeV2;
    default:
      return 'keep_full';
  }
}

export function normalizeAudioBalanceV2(raw?: Partial<AudioBalanceConfigV2> | null): AudioBalanceConfigV2 {
  const voice = typeof raw?.voice_gain_db === 'number' ? raw.voice_gain_db : 0;
  return {
    voice_gain_db: voice,
    bgm_gain_db: typeof raw?.bgm_gain_db === 'number' ? raw.bgm_gain_db : -16,
    sfx_gain_db: typeof raw?.sfx_gain_db === 'number' ? raw.sfx_gain_db : -6,
    normalize_lufs: typeof raw?.normalize_lufs === 'number' ? raw.normalize_lufs : -14,
    volume: typeof raw?.volume === 'number' ? raw.volume : 1,
    gain_db: typeof raw?.gain_db === 'number' ? raw.gain_db : voice,
    denoise: raw?.denoise ?? true,
    loudnorm: raw?.loudnorm ?? false,
    multicam_offset_ms: typeof raw?.multicam_offset_ms === 'number' ? raw.multicam_offset_ms : undefined,
  };
}

export function normalizeCandidateRanges(cand: ClipCandidateV2): CandidateRangeItem[] {
  const fps = cand.fps > 0 ? cand.fps : 30;
  const raw = Array.isArray(cand.ranges_json) ? cand.ranges_json : [];
  if (raw.length > 0) {
    return raw.map((r, idx) => {
      const sf = Math.max(0, Math.round(r.start_frame ?? (r.start_sec ?? 0) * fps));
      const ef = Math.max(sf + 1, Math.round(r.end_frame ?? (r.end_sec ?? sf / fps + 1) * fps));
      return {
        id: r.id || `rng_${idx + 1}`,
        asset_id: r.asset_id || cand.source_video_asset_id || undefined,
        start_frame: sf,
        end_frame: ef,
        start_sec: Number((sf / fps).toFixed(3)),
        end_sec: Number((ef / fps).toFixed(3)),
        fps,
        framing_mode: normalizeFramingModeV2(r.framing_mode || cand.framing_mode),
        volume: typeof r.volume === 'number' ? Math.max(0, Math.min(4, r.volume)) : cand.audio_config?.volume ?? 1,
        label: r.label || `区间 #${idx + 1}`,
      };
    });
  }
  const sf = Math.max(0, cand.start_frame || 0);
  const ef = Math.max(sf + 1, cand.end_frame || sf + fps * 5);
  return [{
    id: 'rng_1',
    asset_id: cand.source_video_asset_id,
    start_frame: sf,
    end_frame: ef,
    start_sec: Number((sf / fps).toFixed(3)),
    end_sec: Number((ef / fps).toFixed(3)),
    fps,
    framing_mode: normalizeFramingModeV2(cand.framing_mode),
    volume: cand.audio_config?.volume ?? 1,
    label: cand.title || '主切片区间',
  }];
}

export function normalizeMulticamOffsets(sync?: MulticamSyncReportV2 | null): MulticamOffsetItem[] {
  if (!sync) return [];
  if (Array.isArray(sync.offsets) && sync.offsets.length > 0) return sync.offsets;
  if (Array.isArray(sync.tracks) && sync.tracks.length > 0) return sync.tracks;
  return [];
}

export const clipV2Api = {
  listProjects: () => api.get<{ items?: ClipProjectV2[] } | ClipProjectV2[]>('/api/v1/clips/projects'),
  getProject: (id: string) => api.get<ClipProjectV2>(`/api/v1/clips/projects/${encodeURIComponent(id)}`),
  createProject: (body: Record<string, unknown>) => api.post<ClipProjectV2>('/api/v1/clips/projects', body),
  analyzeProject: (id: string, body: Record<string, unknown>) =>
    api.post<AnalyzeProjectResponse>(`/api/v1/clips/projects/${encodeURIComponent(id)}/analyze`, body),
  deleteProject: (id: string) => api.delete(`/api/v1/clips/projects/${encodeURIComponent(id)}`),
  listCandidates: (projectId: string) =>
    api.get<{ items?: ClipCandidateV2[] } | ClipCandidateV2[]>(`/api/v1/clips/projects/${encodeURIComponent(projectId)}/candidates`),
  createCandidate: (projectId: string, body: Record<string, unknown>) =>
    api.post<ClipCandidateV2>(`/api/v1/clips/projects/${encodeURIComponent(projectId)}/candidates`, body),
  patchCandidate: (cid: string, body: Record<string, unknown>) =>
    api.patch<ClipCandidateV2>(`/api/v1/clips/candidates/${encodeURIComponent(cid)}`, body),
  splitCandidate: (cid: string, body: { split_frame?: number; split_sec?: number }) =>
    api.post<{ candidates?: ClipCandidateV2[] }>(`/api/v1/clips/candidates/${encodeURIComponent(cid)}/split`, body),
  mergeCandidates: (projectId: string, body: { candidate_ids: string[]; title?: string }) =>
    api.post<ClipCandidateV2>(`/api/v1/clips/projects/${encodeURIComponent(projectId)}/candidates/merge`, body),
  deleteCandidate: (cid: string) => api.delete(`/api/v1/clips/candidates/${encodeURIComponent(cid)}`),
  listVersions: (projectId: string) =>
    api.get<{ items?: ClipVersionV2[] } | ClipVersionV2[]>(`/api/v1/clips/projects/${encodeURIComponent(projectId)}/versions`),
  createVersion: (projectId: string, body: { action: 'create'; note: string; snapshot?: Record<string, unknown> }) =>
    api.post<ClipVersionV2>(`/api/v1/clips/projects/${encodeURIComponent(projectId)}/versions`, body),
  restoreVersion: (projectId: string, versionId: string) =>
    api.post<{ restored: boolean; version_no: number; diff_summary?: VersionDiffSummary }>(
      `/api/v1/clips/projects/${encodeURIComponent(projectId)}/versions/${encodeURIComponent(versionId)}/restore`,
      {},
    ),
  renderProject: (projectId: string, body: RenderProjectPayload) =>
    api.post<{ task_id?: string; mode?: string }>(
      `/api/v1/clips/projects/${encodeURIComponent(projectId)}/render`,
      {
        ...body,
        config: {
          quality: body.quality ?? 'high',
          denoise: body.denoise,
          loudnorm: body.loudnorm,
          bgm_asset_id: body.bgm_asset_id,
          bgm_volume: body.bgm_volume,
          range_ids: body.range_ids,
        },
      },
    ),
  listAnalytics: (query?: Record<string, string>) =>
    api.get<{ items?: PublishAnalyticV2[] } | PublishAnalyticV2[]>('/api/v1/clips/analytics', { query }),
  getAnalytic: (id: string) =>
    api.get<PublishAnalyticV2 & { lineage?: AnalyticsLineageInfo }>(`/api/v1/clips/analytics/${encodeURIComponent(id)}`),
  createAnalytic: (body: Record<string, unknown>) => api.post<PublishAnalyticV2>('/api/v1/clips/analytics', body),
  patchAnalytic: (id: string, body: Record<string, unknown>) =>
    api.patch<PublishAnalyticV2>(`/api/v1/clips/analytics/${encodeURIComponent(id)}`, body),
  deleteAnalytic: (id: string) => api.delete(`/api/v1/clips/analytics/${encodeURIComponent(id)}`),
  diagnoseAnalytic: (id: string, body?: { use_external?: boolean }) =>
    api.post<{ id: string; diagnosis?: AnalyticsDiagnosis; diagnosis_json?: AnalyticsDiagnosis; lineage?: AnalyticsLineageInfo }>(
      `/api/v1/clips/analytics/${encodeURIComponent(id)}/diagnose`,
      body ?? { use_external: false },
    ),
};

export interface RenderedCueSegment {
  text: string;
  kind: 'normal' | 'risk' | 'highlight';
  suggestion?: string;
}

export function tokenizeCueSegments(
  cue: SubtitleCueV2,
  extraRiskWords: string[] = [],
  extraHighlightWords: string[] = [],
): RenderedCueSegment[] {
  if (Array.isArray(cue.words) && cue.words.length > 0) {
    return cue.words.map((w) => ({
      text: w.word,
      kind: w.is_risk || w.risk_level ? 'risk' : w.is_highlight ? 'highlight' : 'normal',
      suggestion: w.risk_reason,
    }));
  }
  const text = cue.text || '';
  if (!text) return [];
  const riskMap = new Map<string, string>();
  for (const rw of cue.risk_words ?? []) {
    if (rw.word?.trim()) riskMap.set(rw.word.trim(), rw.suggestion || rw.category || '风险词');
  }
  for (const w of extraRiskWords) {
    if (w.trim() && !riskMap.has(w.trim())) riskMap.set(w.trim(), '风险提示词');
  }
  const hiSet = new Set([...(cue.highlight_words ?? []), ...extraHighlightWords].map((x) => x.trim()).filter(Boolean));
  const tokens = Array.from(new Set([...riskMap.keys(), ...hiSet])).sort((a, b) => b.length - a.length);
  if (tokens.length === 0) {
    return [{ text, kind: cue.has_risk ? 'risk' : cue.is_highlight ? 'highlight' : 'normal' }];
  }
  const out: RenderedCueSegment[] = [];
  let cursor = 0;
  while (cursor < text.length) {
    const matched = tokens.find((tk) => text.startsWith(tk, cursor));
    if (matched) {
      out.push({
        text: matched,
        kind: riskMap.has(matched) ? 'risk' : 'highlight',
        suggestion: riskMap.get(matched),
      });
      cursor += matched.length;
    } else {
      const prev = out[out.length - 1];
      if (prev && prev.kind === 'normal') prev.text += text[cursor];
      else out.push({ text: text[cursor], kind: 'normal' });
      cursor += 1;
    }
  }
  return out;
}

export function normalizeSubtitleCuesV2(raw?: SubtitleCueV2[] | null): SubtitleCueV2[] {
  if (!Array.isArray(raw)) return [];
  return raw.map((c, idx) => ({
    ...c,
    id: c.id && String(c.id).trim() ? String(c.id) : `cue_${c.index ?? idx + 1}_${idx}`,
  }));
}
