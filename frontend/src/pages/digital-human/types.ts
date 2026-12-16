export type DhMode =
  | 'text-avatar'
  | 'long-audio'
  | 'video-avatar'
  | 'faceless-dubbing'
  | 'hd-fixed'
  | 'full-drive';

export interface VoiceItem {
  id: string;
  name: string;
  source?: string;
  dialect?: string;
  language?: string;
  sample_url?: string;
}

export interface PublicAvatar {
  id: string;
  code?: string;
  name: string;
  role_tag?: string;
  scene?: string;
  gender?: string;
  recommended_voice?: string;
  image_url?: string;
  image_path?: string;
}

export interface CustomRole {
  id: string;
  name: string;
  scene_desc?: string;
  asset_id?: string;
  image_url?: string;
  image_path?: string;
  public_image_url?: string;
}

/** 归一化后端媒体路径：保留 http(s)/data/blob 与已带 / 的路径，其余补全前导 / */
export function normalizeMediaUrl(raw?: string | null): string {
  const s = (raw ?? '').trim();
  if (!s) return '';
  if (/^(https?:\/\/|data:|blob:|\/)/i.test(s)) return s;
  return `/${s}`;
}

export interface AvatarChannel {
  channel_type: 'main' | 'relay';
  base_url: string;
  has_api_key?: boolean;
  api_key_masked?: string;
  is_default?: boolean;
}

export interface TimelineCue {
  id: string;
  start_sec: number;
  end_sec: number;
  action: string;
}

export const DH_TABS: { id: DhMode; label: string; desc: string; isPurple?: boolean }[] = [
  { id: 'text-avatar', label: '文字口播', desc: '共享音色 + ≤200字智能推荐时长' },
  { id: 'long-audio', label: '长音频分段', desc: '切段采样延续动作 + 100% 保留原声' },
  { id: 'video-avatar', label: '视频人物口播', desc: '原片动作参考 ≤5s / 首帧分段' },
  { id: 'faceless-dubbing', label: '不露脸解说', desc: '画面循环/截短自动对齐解说音轨' },
  { id: 'hd-fixed', label: '高清固定镜头', desc: '主图+侧脸辅助 · 3-12s 24fps' },
  { id: 'full-drive', label: '全驱数字人 · API', desc: '紫韵三步向导 · 8 主播与自定义时间轴', isPurple: true },
];

export const LANGUAGES_8 = [
  { code: 'zh', label: '中文（普通话）' },
  { code: 'en', label: '英语 English' },
  { code: 'ja', label: '日语 日本語' },
  { code: 'ko', label: '韩语 한국어' },
  { code: 'fr', label: '法语 Français' },
  { code: 'ru', label: '俄语 Русский' },
  { code: 'th', label: '泰语 ไทย（MMS 适配）', hint: '泰语通道由 MMS 多语种声学模型驱动，建议停顿清晰。' },
  { code: 'ar', label: '阿拉伯语 العربية' },
];

export const FALLBACK_PUBLIC_AVATARS: PublicAvatar[] = [
  { id: 'beauty_host', code: 'AVT-001', name: '美妆主播', role_tag: '美妆护肤 · 种草直播', scene: '明亮书房直播间', recommended_voice: '甜美清亮女声', image_path: 'output/avatars/avatar_01_beauty_host.png' },
  { id: 'fitness_coach', code: 'AVT-002', name: '健身教练', role_tag: '运动健康 · 体态指导', scene: '轻奢健身工作室', recommended_voice: '元气干练女声', image_path: 'output/avatars/avatar_02_fitness_coach.png' },
  { id: 'finance_blogger', code: 'AVT-003', name: '财经博主', role_tag: '财经评论 · 商业分析', scene: '大理石演播室', recommended_voice: '知性沉稳女声', image_path: 'output/avatars/avatar_03_finance_blogger.png' },
  { id: 'home_blogger', code: 'AVT-004', name: '居家博主', role_tag: '好物分享 · 生活方式', scene: '奶油风暖阳客厅', recommended_voice: '温柔亲和女声', image_path: 'output/avatars/avatar_04_home_blogger.png' },
  { id: 'education_blogger', code: 'AVT-005', name: '教育博主', role_tag: '知识科普 · 课程讲师', scene: '原木书架书房', recommended_voice: '清晰儒雅女声', image_path: 'output/avatars/avatar_05_education_blogger.png' },
  { id: 'tech_reviewer', code: 'AVT-006', name: '科技极客评测官', role_tag: '数码评测 · AI科技科普', scene: '现代冷光工作室', recommended_voice: '磁性清晰青年男声', image_path: 'output/avatars/avatar_06_tech_reviewer.png' },
  { id: 'tea_master', code: 'AVT-007', name: '新中式国风茶艺师', role_tag: '国风文化 · 茶道美学', scene: '原木禅意茶室', recommended_voice: '温润古韵女声', image_path: 'output/avatars/avatar_07_tea_master.png' },
  { id: 'bilingual_founder', code: 'AVT-008', name: '跨境职场双语主理人', role_tag: '出海商业 · 双语高管访谈', scene: '都会高层办公室', recommended_voice: '沉稳中英双语男声', image_path: 'output/avatars/avatar_08_bilingual_founder.png' },
];
