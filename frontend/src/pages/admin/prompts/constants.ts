export type PromptAdminTab = 'templates' | 'packs' | 'director-scripts' | 'craft';

export const PROMPT_ADMIN_TABS: { id: PromptAdminTab; label: string; hint: string }[] = [
  { id: 'templates', label: '大师提示词库', hint: '多模态模板 CRUD' },
  { id: 'packs', label: '全局导演包', hint: '公共示范与工作空间包' },
  { id: 'director-scripts', label: '导演分镜模板', hint: '剧本与分段 JSON 维护' },
  { id: 'craft', label: '表演与运镜技法库', hint: '情绪/表情/运镜/风格/技能 CRUD' },
];

export const CRAFT_DOMAIN_FILTERS = [
  { id: 'all', label: '全部技法' },
  { id: 'emotion_arc', label: '动态情绪弧线' },
  { id: 'expression', label: '喜怒哀乐表情' },
  { id: 'action_closeup', label: '动作与特写' },
  { id: 'camera_movement', label: '电影与漫剧运镜' },
  { id: 'cinema_style', label: '影视风格/构图' },
  { id: 'performance_rule', label: 'FACS与负面约束' },
  { id: 'new_media_skill', label: '新媒体技能指令' },
] as const;

export const APPLICABLE_MODULE_OPTIONS = [
  { id: 'video-gen', label: '视频生成' },
  { id: 'image-gen', label: '图片生成' },
  { id: 'grid-storyboard', label: '宫格分镜' },
  { id: 'director-storyboard', label: '导演分镜' },
  { id: 'digital-human', label: '数字人' },
  { id: 'ai-assistant', label: 'AI 助手' },
  { id: 'drama-workshop', label: '短剧工坊' },
  { id: 'wechat-kf', label: '客服运营' },
] as const;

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
