export type PromptAdminTab = 'templates' | 'packs' | 'director-scripts';

export const PROMPT_ADMIN_TABS: { id: PromptAdminTab; label: string; hint: string }[] = [
  { id: 'templates', label: '大师提示词库', hint: '多模态模板 CRUD' },
  { id: 'packs', label: '全局导演包', hint: '公共示范与工作空间包' },
  { id: 'director-scripts', label: '导演分镜模板', hint: '剧本与分段 JSON 维护' },
];

export const MODALITY_FILTERS = [
  { id: 'all', label: '全部模态' },
  { id: 't2i', label: '文生图 (t2i)' },
  { id: 'i2i', label: '图生图 (i2i)' },
  { id: 'video', label: '视频生成 (video)' },
  { id: 'digital_human', label: '数字人 (digital_human)', isAvatar: true },
  { id: 'music', label: '音乐创作 (music)' },
] as const;

export const SCRIPT_KIND_OPTIONS = [
  { value: 'all', label: '全部剧本类型' },
  { value: 'template', label: 'template · 分镜模板' },
  { value: 'benchmark_work', label: 'benchmark_work · 标杆作品' },
  { value: 'generated', label: 'generated · AI 生成方案' },
] as const;

export const H3_MODE_OPTIONS = ['t2va', 'fl2va', 'ref2va'] as const;

export const ASPECT_RATIO_OPTIONS = ['9:16', '16:9', '1:1', '3:4', '4:3'] as const;

export const WORKFLOW_OPTIONS = [
  'DIRECTOR_TESTED8',
  'H3_T2VA_CINEMA',
  'H3_FL2VA_STORY',
  'H3_REF2VA_CAST',
  'WAN_DIRECT_FAST',
] as const;

export function formatLoraDisplay(lora: unknown): string {
  if (!lora) return '';
  if (typeof lora === 'string') return lora.trim();
  if (typeof lora === 'object') {
    const obj = lora as { name?: string; scale?: number };
    if (obj.name) return typeof obj.scale === 'number' ? `${obj.name} ×${obj.scale}` : obj.name;
  }
  return '';
}
