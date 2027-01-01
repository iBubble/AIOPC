export type MusicTabId = 'compose' | 'transcribe' | 'backend-status';

export interface MusicTempAudioRef {
  assetId: string;
  filename: string;
  size: number;
  previewUrl?: string;
}

export interface MusicComposeForm {
  title: string;
  style: string;
  lyrics: string;
  instrumental: boolean;
  durationSec: number;
  seed: string;
  cot: 'full' | 'melody' | 'off';
  outputFormat: 'mp3' | 'wav';
  voiceSource: 'auto' | 'shared' | 'system' | 'temp';
  voiceId: string;
  tempAudio: MusicTempAudioRef | null;
}

export interface PolishStyleResult {
  originalStyle: string;
  polishedStyle: string;
  tags: string[];
  notes?: string;
}

export interface MusicChordEvent {
  chord: string;
  startSec: number;
  endSec?: number;
  measure?: number;
}

export interface TranscribeResult {
  bpm: number | null;
  key: string;
  timeSignature: string;
  chords: MusicChordEvent[];
  abcNotation: string;
  melodyOnly: boolean;
  durationSec?: number;
}

export interface EngineHealthItem {
  name: string;
  model: string;
  status: 'online' | 'busy' | 'offline' | 'degraded';
  queueDepth: number;
  runningCount: number;
  avgLatencySec?: number;
  message?: string;
}

export interface AdminDeviceItem {
  id: string;
  name: string;
  status: string;
  memoryUsed?: string;
  utilization?: string;
  endpoint?: string;
}

export interface MusicBackendStatus {
  engines: EngineHealthItem[];
  queuedTotal: number;
  runningTotal: number;
  completedToday: number;
  avgDurationSec: number | null;
  estimatedWaitSec: number | null;
  isAdminView: boolean;
  summaryNote?: string;
  adminDevices: AdminDeviceItem[];
  updatedAt: string;
}

export interface MusicPresetItem {
  id: string;
  label: string;
  title: string;
  style: string;
  lyrics: string;
  instrumental: boolean;
  durationSec: number;
}

export const LYRIC_STRUCTURE_TAGS = [
  '[Intro]',
  '[Verse]',
  '[Chorus]',
  '[Bridge]',
  '[Outro]',
  '[Instrumental]',
] as const;

export const STYLE_QUICK_TAGS: string[] = [
  'Mandarin Pop',
  'City Pop',
  'R&B 都市深夜',
  '新中式国风',
  '燃向流行摇滚',
  'Synthwave 赛博',
  'Lo-Fi 治愈',
  '电影原声史诗',
  '清澈女声',
  '磁性男声',
  '90 BPM',
  '124 BPM',
];

export const MUSIC_PRESETS: MusicPresetItem[] = [
  {
    id: 'guofeng',
    label: '国风治愈女声',
    title: '烟雨江南',
    style: 'Mandarin, neo-Chinese guofeng pop, airy clear female vocal, 84 BPM, guzheng, bamboo dizi flute, warm piano, soft strings',
    lyrics: '[Intro]\n[Instrumental]\n\n[Verse]\n青石巷口微雨落下来\n纸伞轻转晕开一抹白\n\n[Chorus]\n听风拂过江南的眉黛\n一盏清茶敬岁月留白\n\n[Outro]\n[Instrumental]',
    instrumental: false,
    durationSec: 120,
  },
  {
    id: 'anthem',
    label: '品牌燃向摇滚',
    title: '破晓星火',
    style: 'Mandarin, uplifting pop rock, energetic passionate male vocal, 124 BPM, crisp electric guitar, driving bassline, punchy drums',
    lyrics: '[Intro]\n[Instrumental]\n\n[Verse]\n深夜屏幕微光映在眼底\n用代码和光影写下奇迹\n\n[Chorus]\n燃起属于我们的星火\n单枪匹马也能成银河\n\n[Outro]\n[Instrumental]',
    instrumental: false,
    durationSec: 120,
  },
  {
    id: 'bgm',
    label: '极简科技纯音',
    title: '星轨序曲',
    style: 'Instrumental, modern ambient electronic, 102 BPM, warm analog synth pad, subtle pulse arpeggio, crisp minimalist percussion',
    lyrics: '[Intro]\n[Instrumental]\n\n[Bridge]\n[Instrumental]\n\n[Outro]\n[Instrumental]',
    instrumental: true,
    durationSec: 90,
  },
];

export function formatDuration(sec: number): string {
  const safe = Math.max(0, Math.floor(Number.isFinite(sec) ? sec : 0));
  const m = Math.floor(safe / 60);
  const s = safe % 60;
  return `${m}:${s.toString().padStart(2, '0')}`;
}

export function resolveMusicAudioUrl(task: { output_url?: string; output_asset_id?: string; params_snapshot?: Record<string, unknown> }): string {
  if (task.output_url) return task.output_url;
  const snap = task.params_snapshot;
  if (snap && typeof snap.output_url === 'string' && snap.output_url) return snap.output_url;
  if (task.output_asset_id) return `/api/v1/assets/${encodeURIComponent(task.output_asset_id)}/download`;
  return '';
}
