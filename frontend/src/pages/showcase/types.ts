import { getAuthToken } from '@/lib/api';

export type ShowcaseMediaKind = 'video' | 'image' | 'audio' | 'json' | 'text' | 'archive' | 'other';
export type ShowcaseWaveKey = 'all' | 'wave_a' | 'wave_b' | 'wave_c';
export type ShowcaseKindFilter = 'all' | 'video' | 'image' | 'audio' | 'doc';

export interface ShowcaseMediaFile {
  rel_path: string;
  filename: string;
  is_primary: boolean;
  kind: ShowcaseMediaKind;
  size_bytes: number;
  url: string;
  thumb_url?: string;
  download_url: string;
}

export interface ShowcaseArtifactItem {
  id: string;
  wave: 'wave_a' | 'wave_b' | 'wave_c' | string;
  module: string;
  endpoint?: string;
  file?: string;
  related_files?: string[];
  media_files?: ShowcaseMediaFile[];
  size_bytes?: number;
  model?: string;
  models?: string[];
  engine?: string;
  renderer?: string;
  platform?: string;
  theme?: string;
  verified?: Record<string, unknown>;
  ffprobe?: Record<string, unknown>;
  pillow?: Record<string, unknown>;
  pillow_after?: Record<string, unknown>;
  pillow_2k?: Record<string, unknown>;
  [key: string]: unknown;
}

export interface ShowcaseWaveSummary {
  version: string;
  milestone: string;
  status: string;
  compute_mode: string;
  artifacts_count: number;
  files_count: number;
}

export interface ShowcaseManifest {
  schema_version: string;
  system: string;
  generated_at: string;
  total_artifacts?: number;
  total_files?: number;
  waves: Record<string, ShowcaseWaveSummary>;
  artifacts: ShowcaseArtifactItem[];
}

/** 为受鉴权的展厅媒体直链附加 JWT Query 参数，确保 <img>/<video>/<audio> 原生标签正常加载 */
export function appendTokenIfShowcase(url?: string | null): string {
  if (!url) return '';
  if (!url.startsWith('/api/v1/showcase/files/')) return url;
  if (url.includes('token=')) return url;
  const token = getAuthToken();
  if (!token) return url;
  return `${url}${url.includes('?') ? '&' : '?'}token=${encodeURIComponent(token)}`;
}
