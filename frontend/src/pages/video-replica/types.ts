import type { MentionOption } from '@/types/api';

export type ReplicaTabId = 'white-model' | 'person-replace';
export type AspectLockPolicy = 'follow_motion' | 'lock_9_16' | 'lock_16_9' | 'lock_1_1';
export type CropRatio = '1:1' | '3:4' | '9:16';

export interface CharacterSummary {
  id: string;
  name: string;
  category?: string;
  view_angle?: string;
  image_path?: string;
  thumbnail_url?: string;
  preview_url?: string;
  asset_url?: string;
}

export interface MotionSummary {
  id: string;
  name: string;
  template_type?: string;
  duration_sec?: number;
  review_status?: string;
  has_audio?: boolean;
  preview_url?: string;
  thumbnail_url?: string;
  video_url?: string;
  source_preview_url?: string;
  output_asset_id?: string;
}

export function resolveCharacterThumb(c?: CharacterSummary | null): string {
  if (!c) return '';
  const raw = (c.thumbnail_url || c.preview_url || c.asset_url || c.image_path || '').trim();
  if (!raw) return '';
  return /^(https?:|data:|blob:|\/)/i.test(raw) ? raw : `/${raw}`;
}

export function resolveMotionVideoUrl(m?: MotionSummary | null): string {
  if (!m) return '';
  const direct = (m.video_url || m.preview_url || m.source_preview_url || '').trim();
  if (direct && !/\.(png|jpe?g|webp|svg)(\?|$)/i.test(direct)) {
    return /^(https?:|data:|blob:|\/)/i.test(direct) ? direct : `/${direct}`;
  }
  if (m.output_asset_id) {
    return `/api/v1/assets/${encodeURIComponent(m.output_asset_id)}/download?inline=1`;
  }
  return '';
}

export function resolveMotionThumbUrl(m?: MotionSummary | null): string {
  if (!m) return '';
  const thumb = (m.thumbnail_url || '').trim();
  if (thumb) return /^(https?:|data:|blob:|\/)/i.test(thumb) ? thumb : `/${thumb}`;
  const preview = (m.preview_url || '').trim();
  if (preview && /\.(png|jpe?g|webp|svg)(\?|$)/i.test(preview)) {
    return /^(https?:|data:|blob:|\/)/i.test(preview) ? preview : `/${preview}`;
  }
  return '';
}

export interface CutPointCandidate {
  id: string;
  timestamp_sec: number;
  timecode: string;
  confidence: number;
  scene_label: string;
  reason: string;
  selected: boolean;
  manual?: boolean;
}

export interface OriginalAnalyzeResult {
  analysis_id: string;
  source_name: string;
  overlay_asset_id?: string;
  overlay_url?: string;
  duration_sec: number;
  fps: number;
  width: number;
  height: number;
  subject_count: number;
  mask_confidence: number;
  cut_points: CutPointCandidate[];
}

export function formatTimecode(sec: number): string {
  const safe = Math.max(0, sec);
  const mins = Math.floor(safe / 60);
  const rem = safe - mins * 60;
  return `${String(mins).padStart(2, '0')}:${rem.toFixed(2).padStart(5, '0')}`;
}

export function buildMentionOptions(
  characters: CharacterSummary[],
  motions: MotionSummary[],
): MentionOption[] {
  const charOpts: MentionOption[] = characters.map((c) => ({
    id: c.id,
    type: 'character',
    label: c.name,
    subtitle: [c.category, c.view_angle].filter(Boolean).join(' · ') || '角色资产',
    thumbnail_url: resolveCharacterThumb(c) || undefined,
  }));
  const motOpts: MentionOption[] = motions.map((m) => ({
    id: m.id,
    type: 'motion',
    label: m.name,
    subtitle: `${m.duration_sec ?? 8}s · ${m.review_status === 'approved' ? '已验收' : '待验收'}`,
    thumbnail_url: resolveMotionThumbUrl(m) || undefined,
  }));
  return [...charOpts, ...motOpts];
}
