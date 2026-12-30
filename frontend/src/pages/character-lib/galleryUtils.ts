import { getAuthToken } from '@/lib/api';
import type { CharacterItem, CharacterKind } from './types';

export interface GalleryAngleMeta {
  key: string;
  label: string;
}

export const POSE_ANGLES_5: GalleryAngleMeta[] = [
  { key: 'front', label: '正面' },
  { key: 'diagonal', label: '斜侧' },
  { key: 'side', label: '侧面' },
  { key: 'high', label: '俯视' },
  { key: 'low', label: '仰视' },
];

export const COSTUME_COLORS_22: Array<{ key: string; label: string; hex: string }> = [
  { key: 'black', label: '黑色', hex: '#1F2937' },
  { key: 'white', label: '白色', hex: '#F8FAFC' },
  { key: 'ivory', label: '象牙白', hex: '#FFFFF0' },
  { key: 'cream', label: '奶油色', hex: '#FFFDD0' },
  { key: 'beige', label: '米色', hex: '#E6D5B8' },
  { key: 'brown', label: '棕色', hex: '#7C4A2D' },
  { key: 'grey', label: '灰色', hex: '#94A3B8' },
  { key: 'red', label: '红色', hex: '#EF4444' },
  { key: 'burgundy', label: '酒红', hex: '#7F1D1D' },
  { key: 'pink', label: '粉色', hex: '#F472B6' },
  { key: 'lavender', label: '淡紫', hex: '#C4B5FD' },
  { key: 'purple', label: '紫色', hex: '#8B5CF6' },
  { key: 'blue', label: '蓝色', hex: '#3B82F6' },
  { key: 'navy', label: '藏蓝', hex: '#1E3A8A' },
  { key: 'mint', label: '薄荷色', hex: '#6EE7B7' },
  { key: 'green', label: '绿色', hex: '#22C55E' },
  { key: 'olive', label: '橄榄绿', hex: '#65A30D' },
  { key: 'khaki', label: '卡其', hex: '#C3B091' },
  { key: 'yellow', label: '黄色', hex: '#EAB308' },
  { key: 'orange', label: '橙色', hex: '#F97316' },
  { key: 'gold', label: '金色', hex: '#D4AF37' },
  { key: 'silver', label: '银色', hex: '#CBD5E1' },
];

export const PORTRAIT_SECTIONS_2 = [
  { key: '全部', label: '全部分区' },
  { key: 'face', label: '脸部' },
  { key: 'styling', label: '造型' },
];

export const PORTRAIT_HAIRS_4 = [
  { key: '全部', label: '全部发型' },
  { key: 'short', label: '短发' },
  { key: 'medium', label: '中发' },
  { key: 'semilong', label: '中长发' },
  { key: 'long', label: '长发' },
];

export function buildGalleryProxyUrl(id: string, angle = '', variant: 'thumb' | 'full' = 'full'): string {
  const params = new URLSearchParams({ id, variant, inline: '1' });
  if (angle) params.set('angle', angle);
  const token = getAuthToken();
  if (token) params.set('token', token);
  return `/api/v1/characters/gallery/image?${params.toString()}`;
}

function normImg(raw?: unknown): string {
  const s = typeof raw === 'string' ? raw.trim() : '';
  if (!s) return '';
  const path = /^(https?:\/\/|data:|blob:|\/)/i.test(s) ? s : `/${s}`;
  const token = getAuthToken();
  if (path.startsWith('/api/v1/') && token && !path.includes('token=')) {
    return `${path}${path.includes('?') ? '&' : '?'}token=${encodeURIComponent(token)}`;
  }
  return path;
}

export function normalizeGalleryItems(rawList: unknown[], fallbackKind: CharacterKind, activeAngle = 'front'): CharacterItem[] {
  return rawList
    .filter((x): x is Record<string, unknown> => Boolean(x && typeof x === 'object'))
    .map((r) => {
      const id = String(r.id ?? '');
      const rawType = String(r.type ?? r.kind ?? fallbackKind);
      const kind: CharacterKind = rawType === 'costume' || rawType === 'outfit' ? 'outfit' : rawType === 'face' || rawType === 'portrait' ? 'portrait' : 'pose';
      const variantsRaw = Array.isArray(r.variants) ? (r.variants as Array<Record<string, unknown>>) : [];
      const variants = variantsRaw.map((v) => {
        const angle = String(v.angle ?? 'reference');
        return {
          angle,
          label: String(v.angle_label ?? v.label ?? angle),
          thumbUrl: normImg(v.local_thumb_url || v.proxy_thumb_url) || buildGalleryProxyUrl(id, angle, 'thumb'),
          imageUrl: normImg(v.local_image_url || v.proxy_image_url) || buildGalleryProxyUrl(id, angle, 'full'),
        };
      });
      const pickedVar = variants.find((v) => v.angle === activeAngle) || variants[0];
      const thumbUrl = pickedVar?.thumbUrl || normImg(r.local_thumb_url || r.proxy_thumb_url) || buildGalleryProxyUrl(id, activeAngle, 'thumb');
      const fullUrl = pickedVar?.imageUrl || normImg(r.local_image_url || r.proxy_image_url) || buildGalleryProxyUrl(id, activeAngle, 'full');
      return {
        id,
        rawId: String(r.raw_id ?? id),
        kind,
        source: 'gallery',
        code: String(r.code ?? r.raw_id ?? ''),
        name: String(r.name ?? id),
        category: String(r.category_label ?? r.category ?? r.section_label ?? ''),
        series: String(r.series_label ?? r.series ?? ''),
        group: String(r.group_label ?? r.group ?? ''),
        section: String(r.section_label ?? r.section ?? ''),
        view_angle: pickedVar?.label || (kind === 'pose' ? activeAngle : undefined),
        color_tone: String(r.color_label ?? r.color_tone ?? r.color ?? ''),
        region: String(r.section_label ?? r.section ?? ''),
        hairstyle: String(r.hair_label ?? r.hairstyle ?? r.hair ?? ''),
        gender: String(r.gender ?? ''),
        thumbUrl,
        imageUrl: fullUrl,
        promptZh: String(r.prompt_zh ?? [r.name, r.category_label, r.group_label, r.color_label, r.hair_label].filter(Boolean).join(' · ')),
        promptEn: String(r.name_en ?? ''),
        skeletonSummary: String(r.series_label ?? (Array.isArray(r.tags) ? r.tags.slice(0, 5).join(' / ') : '')),
        isPublic: true,
        nsfw_flag: Boolean(r.nsfw_flag),
        variants,
        tags: Array.isArray(r.tags) ? r.tags.map(String) : [],
      };
    });
}

export interface ParsedFacetEntry {
  key: string;
  label: string;
  count?: number;
}

export function normalizeFacetArray(raw: unknown, allLabel = '全部'): ParsedFacetEntry[] {
  if (!Array.isArray(raw)) return [{ key: '全部', label: allLabel }];
  const out: ParsedFacetEntry[] = [{ key: '全部', label: allLabel }];
  for (const item of raw) {
    if (typeof item === 'string') {
      out.push({ key: item, label: item });
      continue;
    }
    if (!item || typeof item !== 'object') continue;
    const o = item as Record<string, unknown>;
    const key = String(o.key ?? o.value ?? o.label ?? o.zh ?? '');
    if (!key) continue;
    const names = (o.names && typeof o.names === 'object' ? o.names : {}) as Record<string, unknown>;
    const label = String(o.label ?? o.zh ?? names.zh ?? key);
    const count = typeof o.count === 'number' ? o.count : undefined;
    out.push({ key, label, count });
  }
  return out;
}
