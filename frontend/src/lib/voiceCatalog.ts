export type VoiceLibraryCategory = 'shared' | 'system';
export type VoiceOriginKind = 'workspace_clone' | 'volc_v3' | 'external_shared' | 'system_preset';
export type VoiceLangBucket = 'all' | 'zh' | 'en' | 'ja_ko' | 'global';

export function getVoiceLangBucket(
  v: Pick<CatalogVoiceItem, 'language' | 'dialect' | 'name'>,
): Exclude<VoiceLangBucket, 'all'> {
  const lang = (v.language ?? '').trim().toLowerCase();
  const dialect = (v.dialect ?? '').trim().toLowerCase();
  if (lang === 'zh' || lang === 'yue' || (dialect && dialect !== 'standard')) {
    return 'zh';
  }
  if (lang === 'en') {
    return 'en';
  }
  if (lang === 'ja' || lang === 'ko') {
    return 'ja_ko';
  }
  return 'global';
}

export interface CatalogVoiceItem {
  id: string;
  name: string;
  source: string;
  library_category: VoiceLibraryCategory;
  origin: VoiceOriginKind;
  origin_label: string;
  provider_label?: string;
  external_voice_code?: string;
  dialect: string;
  language: string;
  gender?: string;
  age_group?: string;
  style_tag?: string;
  description?: string;
  pitch_label?: string;
  duration_sec?: number;
  remote_voice_id?: string;
  sample_asset_id?: string;
  sample_url?: string;
  is_system: boolean;
  deletable: boolean;
}

function normalizeUrl(raw?: string): string {
  const s = (raw ?? '').trim();
  if (!s) return '';
  if (/^(https?:\/\/|data:|blob:|\/)/i.test(s)) return s;
  return `/${s}`;
}

export function inferVoiceOrigin(rawSource: string, libraryCategory?: string, isSystemFlag?: boolean): {
  category: VoiceLibraryCategory;
  origin: VoiceOriginKind;
  originLabel: string;
} {
  const src = rawSource.trim().toLowerCase();
  if (libraryCategory === 'system' || isSystemFlag || src === 'system' || src === 'preset' || src === 'builtin') {
    return { category: 'system', origin: 'system_preset', originLabel: '系统预置' };
  }
  if (src === 'external_shared' || src === 'edge_neural' || src === 'kokoro_zh') {
    return { category: 'shared', origin: 'external_shared', originLabel: '外部精选' };
  }
  if (src === 'volc_v3' || src.includes('volc')) {
    return { category: 'shared', origin: 'volc_v3', originLabel: '火山 V3' };
  }
  return { category: 'shared', origin: 'workspace_clone', originLabel: '我的克隆' };
}

/** 归一化 /api/v1/voices 响应，严格保持 shared（共享音色库）与 system（系统预置）互斥 */
export function normalizeVoiceCatalog(raw: unknown): CatalogVoiceItem[] {
  const arr = Array.isArray(raw)
    ? raw
    : raw && typeof raw === 'object' && Array.isArray((raw as Record<string, unknown>).items)
      ? ((raw as Record<string, unknown>).items as unknown[])
      : raw && typeof raw === 'object' && Array.isArray((raw as Record<string, unknown>).voices)
        ? ((raw as Record<string, unknown>).voices as unknown[])
        : [];
  return arr
    .filter((x): x is Record<string, unknown> => Boolean(x && typeof x === 'object'))
    .map((o, idx) => {
      const id = String(o.id ?? o.voice_id ?? `voice-${idx}`);
      const source = String(o.source ?? 'system');
      const rawCat = typeof o.library_category === 'string' ? o.library_category : undefined;
      const wsEmpty = o.workspace_id === null || o.workspace_id === '';
      const rawSys = typeof o.is_system === 'boolean' ? o.is_system : wsEmpty && source === 'system';
      const inferred = inferVoiceOrigin(source, rawCat, rawSys);
      const assetId = typeof o.sample_asset_id === 'string' ? o.sample_asset_id : '';
      const rawSample =
        (typeof o.sample_url === 'string' && o.sample_url.trim()) ||
        (typeof o.preview_url === 'string' && o.preview_url.trim()) ||
        (typeof o.sample_audio_url === 'string' && o.sample_audio_url.trim()) ||
        (assetId ? `/api/v1/assets/${encodeURIComponent(assetId)}/download` : '') ||
        (id && !id.startsWith('default_') ? `/api/v1/voices/${encodeURIComponent(id)}/sample` : '');
      const origin = (typeof o.origin === 'string' ? o.origin : inferred.origin) as VoiceOriginKind;
      const originLabel =
        typeof o.origin_label === 'string' && o.origin_label.trim() ? o.origin_label : inferred.originLabel;
      const dur = typeof o.duration_sec === 'number' ? o.duration_sec : undefined;
      return {
        id,
        name: String(o.name ?? o.label ?? `音色 ${idx + 1}`),
        source,
        library_category: inferred.category,
        origin,
        origin_label: originLabel,
        provider_label: typeof o.provider_label === 'string' ? o.provider_label : undefined,
        external_voice_code: typeof o.external_voice_code === 'string' ? o.external_voice_code : undefined,
        dialect: String(o.dialect ?? 'standard'),
        language: String(o.language ?? 'zh'),
        gender: typeof o.gender === 'string' ? o.gender : undefined,
        age_group: typeof o.age_group === 'string' ? o.age_group : undefined,
        style_tag: typeof o.style_tag === 'string' ? o.style_tag : undefined,
        description: typeof o.description === 'string' ? o.description : undefined,
        pitch_label: typeof o.pitch_label === 'string' ? o.pitch_label : undefined,
        duration_sec: dur,
        remote_voice_id: typeof o.remote_voice_id === 'string' ? o.remote_voice_id : undefined,
        sample_asset_id: assetId || undefined,
        sample_url: normalizeUrl(rawSample) || undefined,
        is_system: inferred.category === 'system',
        deletable: Boolean(o.deletable),
      };
    });
}

export function filterVoicesByCategory(
  voices: CatalogVoiceItem[],
  category: VoiceLibraryCategory,
): CatalogVoiceItem[] {
  return voices.filter((v) => v.library_category === category);
}

export function countVoicesByCategory(voices: CatalogVoiceItem[]): {
  total: number;
  shared: number;
  system: number;
} {
  let shared = 0;
  let system = 0;
  for (const v of voices) {
    if (v.library_category === 'system') system++;
    else shared++;
  }
  return { total: voices.length, shared, system };
}

export function findVoiceCategory(
  voices: CatalogVoiceItem[],
  voiceId?: string | null,
): VoiceLibraryCategory | null {
  if (!voiceId) return null;
  const matched = voices.find((v) => v.id === voiceId);
  return matched ? matched.library_category : null;
}

export function isVoiceFemale(v: Pick<CatalogVoiceItem, 'gender' | 'name'>): boolean {
  const g = (v.gender ?? '').trim().toLowerCase();
  return g === '女' || g === '女性' || g === 'female' || g === 'f' || v.name.includes('女');
}

export function isVoiceMale(v: Pick<CatalogVoiceItem, 'gender' | 'name'>): boolean {
  const g = (v.gender ?? '').trim().toLowerCase();
  return g === '男' || g === '男性' || g === 'male' || g === 'm' || v.name.includes('男');
}
