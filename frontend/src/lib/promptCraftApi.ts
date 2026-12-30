import { api } from '@/lib/api';

export type PromptCraftDomain =
  | 'emotion_arc'
  | 'expression'
  | 'action_closeup'
  | 'camera_movement'
  | 'cinema_style'
  | 'performance_rule'
  | 'new_media_skill';

export interface PromptCraftItem {
  id: string;
  domain: PromptCraftDomain | string;
  category: string;
  sub_category: string;
  title: string;
  summary: string;
  prompt_zh: string;
  prompt_en: string;
  negative_prompt: string;
  applicable_modules: string[];
  tags: string[];
  meta: Record<string, unknown>;
  enabled: boolean;
  sort_order: number;
}

export interface PromptCraftDomainInfo {
  id: PromptCraftDomain | string;
  label: string;
  desc: string;
}

export interface PromptCraftSearchResult {
  items: PromptCraftItem[];
  total: number;
  page: number;
  page_size: number;
  domain_counts: Record<string, number>;
  categories_by_domain: Record<string, Record<string, number>>;
  domains: PromptCraftDomainInfo[];
}

export const PROMPT_CRAFT_DOMAIN_META: Record<
  PromptCraftDomain,
  { label: string; shortLabel: string; desc: string }
> = {
  emotion_arc: { label: '动态情绪弧线', shortLabel: '32组情绪弧线', desc: '逐秒微表情变化时间轴与表演洞察' },
  expression: { label: '喜怒哀乐表情词典', shortLabel: '101表情词典', desc: '中英双语精准表情控制词与肌肉信号' },
  action_closeup: { label: '动作特写与双人互动', shortLabel: '动作与特写', desc: '12组动作特写与手部/身体原子库' },
  camera_movement: { label: '电影运镜与漫剧镜头', shortLabel: '电影/漫剧运镜', desc: '推拉摇移、特效组合运镜与漫剧50模板' },
  cinema_style: { label: '影视风格与分镜构图', shortLabel: '电影风格/构图', desc: '300电影级影调质感、光影与分镜构图词' },
  performance_rule: { label: 'FACS 肌肉与表演铁律', shortLabel: 'FACS与负面约束', desc: 'FACS面部编码、情绪镜头表与防失真约束' },
  new_media_skill: { label: '新媒体与短剧智能体技能', shortLabel: '新媒体技能', desc: '爆款脚本、去AI味、违禁词与Seedance工作流' },
};

export const PROMPT_CRAFT_DOMAINS_ORDER: PromptCraftDomain[] = [
  'emotion_arc',
  'expression',
  'action_closeup',
  'camera_movement',
  'cinema_style',
  'performance_rule',
  'new_media_skill',
];

const listCache = new Map<string, { ts: number; data: PromptCraftSearchResult }>();

export async function fetchPromptCraftList(params?: {
  domain?: string;
  category?: string;
  module?: string;
  q?: string;
  page?: number;
  page_size?: number;
}): Promise<PromptCraftSearchResult> {
  const query = {
    domain: params?.domain && params.domain !== 'all' ? params.domain : undefined,
    category: params?.category?.trim() || undefined,
    module: params?.module && params.module !== 'all' ? params.module : undefined,
    q: params?.q?.trim() || undefined,
    page: params?.page ?? 1,
    page_size: params?.page_size ?? 24,
  };
  const key = JSON.stringify(query);
  const cached = listCache.get(key);
  if (cached && Date.now() - cached.ts < 60_000) {
    return cached.data;
  }
  const res = await api.get<Partial<PromptCraftSearchResult>>('/api/v1/prompt-library/craft', { query });
  const data: PromptCraftSearchResult = {
    items: Array.isArray(res?.items) ? res.items : [],
    total: Number(res?.total ?? 0),
    page: Number(res?.page ?? query.page),
    page_size: Number(res?.page_size ?? query.page_size),
    domain_counts: res?.domain_counts ?? {},
    categories_by_domain: res?.categories_by_domain ?? {},
    domains: Array.isArray(res?.domains) ? res.domains : [],
  };
  listCache.set(key, { ts: Date.now(), data });
  return data;
}

export function fetchPromptCraftDetail(id: string): Promise<PromptCraftItem> {
  return api.get<PromptCraftItem>(`/api/v1/prompt-library/craft/${encodeURIComponent(id)}`);
}

export function invalidatePromptCraftCache(): void {
  listCache.clear();
}
