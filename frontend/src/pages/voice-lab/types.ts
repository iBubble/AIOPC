export type VoiceLabTabId = 'voice-library' | 'voice-clone' | 'volc-v3' | 'stt-tools';

export type VoiceSourceFilter = 'all' | 'system' | 'external_shared' | 'clone' | 'volc_v3';

export interface VoiceProfile {
  id: string;
  name: string;
  source: string;
  dialect: string;
  language: string;
  remoteVoiceId?: string;
  sampleUrl?: string;
  durationSec?: number;
  authorizedConfirmed?: boolean;
  cloneStatus?: string;
  description?: string;
  gender?: string;
  styleTag?: string;
  providerLabel?: string;
  isSystem: boolean;
}

export interface DialectItem {
  code: string;
  label: string;
  region?: string;
}

export interface VolcVoiceItem {
  id: string;
  speakerId: string;
  name: string;
  version: string;
  resourceId?: string;
  usage: string;
  dialect: string;
  language?: string;
  gender?: string;
  recommended?: boolean;
  tags?: string[];
  sampleText?: string;
  previewUrl?: string;
  description?: string;
  emotions?: string[];
}

/** 19 种中文普通话与方言完整兜底清单（与后端语音引擎 :29110/v1/dialects 实测 19 项严格一致） */
export const FALLBACK_DIALECTS: DialectItem[] = [
  { code: 'standard', label: '普通话', region: '标准' },
  { code: 'taiwan', label: '台湾话', region: '东南' },
  { code: 'sichuan', label: '四川话', region: '西南' },
  { code: 'yunnan', label: '云南话', region: '西南' },
  { code: 'guizhou', label: '贵州话', region: '西南' },
  { code: 'cantonese', label: '粤语', region: '华南' },
  { code: 'hunan', label: '湖南话', region: '华中' },
  { code: 'hubei', label: '湖北话', region: '华中' },
  { code: 'jiangxi', label: '江西话', region: '华中' },
  { code: 'minnan', label: '闽南话', region: '东南' },
  { code: 'shanghai', label: '上海话', region: '华东' },
  { code: 'dongbei', label: '东北话', region: '东北' },
  { code: 'shaanxi', label: '陕西话', region: '西北' },
  { code: 'shanxi', label: '山西话', region: '华北' },
  { code: 'henan', label: '河南话', region: '华中' },
  { code: 'shandong', label: '山东话', region: '华东' },
  { code: 'tianjin', label: '天津话', region: '华北' },
  { code: 'gansu', label: '甘肃话', region: '西北' },
  { code: 'ningxia', label: '宁夏话', region: '西北' },
];

export function classifyVoiceSource(source: string, isSystem?: boolean): 'system' | 'external_shared' | 'volc_v3' | 'clone' {
  if (isSystem || source === 'system' || source === 'builtin' || source === 'preset') return 'system';
  if (source === 'external_shared' || source === 'edge_neural' || source === 'kokoro_zh') return 'external_shared';
  if (source === 'volc_v3' || source === 'volc' || source.includes('volc')) return 'volc_v3';
  return 'clone';
}

export function sourceBadgeLabel(source: string, isSystem?: boolean): string {
  const kind = classifyVoiceSource(source, isSystem);
  if (kind === 'system') return '系统预置';
  if (kind === 'external_shared') return '外部精选';
  if (kind === 'volc_v3') return '火山 V3';
  return '克隆音色';
}

export function normalizeVoiceList(raw: unknown): VoiceProfile[] {
  const arr = Array.isArray(raw)
    ? raw
    : raw && typeof raw === 'object' && Array.isArray((raw as Record<string, unknown>).items)
      ? ((raw as Record<string, unknown>).items as unknown[])
      : raw && typeof raw === 'object' && Array.isArray((raw as Record<string, unknown>).voices)
        ? ((raw as Record<string, unknown>).voices as unknown[])
        : [];
  return arr.map((item, idx) => {
    const o = (item || {}) as Record<string, unknown>;
    const source = String(o.source ?? 'system');
    const isSystem = Boolean(o.is_system ?? o.is_builtin ?? (o.workspace_id === null || source === 'system'));
    const assetId = typeof o.sample_asset_id === 'string' ? o.sample_asset_id : '';
    const rawSample =
      (typeof o.sample_url === 'string' && o.sample_url.trim()) ||
      (typeof o.preview_url === 'string' && o.preview_url.trim()) ||
      (typeof o.sample_audio_url === 'string' && o.sample_audio_url.trim()) ||
      (assetId ? `/api/v1/assets/${encodeURIComponent(assetId)}/download` : '');
    const sampleUrl = rawSample
      ? /^(https?:\/\/|data:|blob:|\/)/i.test(rawSample)
        ? rawSample
        : `/${rawSample}`
      : '';
    return {
      id: String(o.id ?? o.voice_id ?? `voice-${idx}`),
      name: String(o.name ?? o.label ?? `音色 ${idx + 1}`),
      source,
      dialect: String(o.dialect ?? 'standard'),
      language: String(o.language ?? 'zh'),
      remoteVoiceId: typeof o.remote_voice_id === 'string' ? o.remote_voice_id : undefined,
      sampleUrl,
      durationSec: typeof o.duration_sec === 'number' ? o.duration_sec : undefined,
      authorizedConfirmed: Boolean(o.authorized_confirmed),
      cloneStatus: typeof o.clone_status === 'string' ? o.clone_status : 'ready',
      description: typeof o.description === 'string' ? o.description : undefined,
      gender: typeof o.gender === 'string' ? o.gender : undefined,
      styleTag: typeof o.style_tag === 'string' ? o.style_tag : undefined,
      providerLabel: typeof o.provider_label === 'string' ? o.provider_label : undefined,
      isSystem,
    };
  });
}

export function normalizeDialects(raw: unknown): { items: DialectItem[]; engineOnline: boolean } {
  const obj = raw && typeof raw === 'object' && !Array.isArray(raw) ? (raw as Record<string, unknown>) : {};
  const listRaw = Array.isArray(raw)
    ? raw
    : Array.isArray(obj.dialects)
      ? obj.dialects
      : Array.isArray(obj.items)
        ? obj.items
        : [];
  const parsed: DialectItem[] = listRaw
    .map((entry) => {
      if (typeof entry === 'string') return { code: entry, label: entry };
      const e = entry as Record<string, unknown>;
      return {
        code: String(e.code ?? e.id ?? e.value ?? ''),
        label: String(e.label ?? e.name ?? e.code ?? ''),
        region: typeof e.region === 'string' ? e.region : undefined,
      };
    })
    .filter((d) => d.code && d.label);
  const engineOnline = obj.cosyvoice_online !== false && obj.online !== false;
  return { items: parsed.length >= 19 ? parsed : FALLBACK_DIALECTS, engineOnline };
}
