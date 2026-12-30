import { api } from '@/lib/api';
import type { MediaAsset, MentionOption, PaginatedData } from '@/types/api';

interface CharListItem {
  id: string;
  name: string;
  category?: string;
  view_angle?: string;
  image_path?: string;
  thumbnail_url?: string;
}

interface DirectorTplData {
  ad_profiles?: Array<{ id: string; title: string; category?: string; summary?: string }>;
  creative_profiles?: Array<{ id: string; title: string; category?: string; summary?: string }>;
  production_templates?: Array<{ id: string; title: string; category?: string }>;
}

function unwrapItems<T>(res: T[] | PaginatedData<T> | { items?: T[] } | null | undefined): T[] {
  if (!res) return [];
  if (Array.isArray(res)) return res;
  if (Array.isArray(res.items)) return res.items;
  return [];
}

/**
 * 加载工作空间素材、角色库与影视导演策略，供 AI 智能助手 @ 行内芯片即时引用
 */
export async function fetchAssistantMentions(): Promise<MentionOption[]> {
  const [assetRes, charRes, dirRes] = await Promise.allSettled([
    api.get<MediaAsset[] | PaginatedData<MediaAsset>>('/api/v1/assets', { query: { page: 1, page_size: 40 } }),
    api.get<CharListItem[] | PaginatedData<CharListItem>>('/api/v1/characters', { query: { page: 1, page_size: 40 } }),
    api.get<DirectorTplData>('/api/v1/director/templates'),
  ]);

  const out: MentionOption[] = [];

  if (charRes.status === 'fulfilled') {
    unwrapItems(charRes.value).forEach((c) => {
      out.push({
        id: c.id,
        type: 'character',
        label: c.name,
        subtitle: ['角色库', c.category, c.view_angle].filter(Boolean).join(' · '),
        thumbnail_url: c.thumbnail_url || c.image_path,
      });
    });
  }

  if (dirRes.status === 'fulfilled' && dirRes.value) {
    const profiles = dirRes.value.ad_profiles ?? dirRes.value.creative_profiles ?? [];
    profiles.forEach((p) => {
      out.push({
        id: `director_strategy:${p.id}`,
        type: 'asset',
        label: `导演策略·${p.title}`,
        subtitle: `导演策略 · ${p.category || '创意策略'}`,
      });
    });
    (dirRes.value.production_templates ?? []).forEach((t) => {
      out.push({
        id: `director_strategy:${t.id}`,
        type: 'asset',
        label: `导演母版·${t.title}`,
        subtitle: `生产母版 · ${t.category || '导演模板'}`,
      });
    });
  }

  if (assetRes.status === 'fulfilled') {
    unwrapItems(assetRes.value).forEach((a) => {
      out.push({
        id: a.id,
        type: 'asset',
        label: a.filename || a.id,
        subtitle: `工作空间素材 · ${a.category || a.mime_type}`,
        thumbnail_url: a.thumbnail_url || (a.mime_type?.startsWith('image/') ? a.url : undefined),
      });
    });
  }

  return out;
}

/** 将编辑器内的导演策略芯片标准化为后端约定格式 @[director_strategy:id|label] */
export function serializeAssistantPrompt(raw: string): string {
  return String(raw || '').replace(/@\[asset:director_strategy:([^|\]]+)\|([^\]]+)\]/g, '@[director_strategy:$1|$2]');
}
