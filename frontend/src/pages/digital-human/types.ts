export type DhMode =
  | 'text-avatar'
  | 'long-audio'
  | 'video-avatar'
  | 'faceless-dubbing'
  | 'hd-fixed'
  | 'full-drive';

export type LocalLivingEngine = 'echomimic_v3' | 'ditto_fullhead';
export type LivingAvatarEngine = LocalLivingEngine | 'h3_ref2va';

export const TEXT_AVATAR_ENGINES: Array<{ id: LivingAvatarEngine; label: string }> = [
  { id: 'echomimic_v3', label: 'EchoMimicV3 活体半身手势（旗舰推荐 · 头动/眨眼/手势/精准口型）' },
  { id: 'ditto_fullhead', label: 'Ditto 6DoF 全头驱动（极速 ~27s · 转头点头/眨眼/表情）' },
  { id: 'h3_ref2va', label: 'MiniMax-H3 电影级动态（长时采样 · 大幅肢体动作）' },
];

export const LOCAL_LIVING_ENGINES: Array<{ id: LocalLivingEngine; label: string; desc: string }> = [
  {
    id: 'echomimic_v3',
    label: 'EchoMimicV3 活体半身手势（旗舰）',
    desc: '自然转头、眨眼、上半身呼吸与手势律动 · 跨窗无缝续接',
  },
  {
    id: 'ditto_fullhead',
    label: 'Ditto 6DoF 极速全头（~27s）',
    desc: '完整 6DoF 转头点头与自然眨眼表情 · 极速出片',
  },
];

export function normalizeDriverEngine(raw: unknown): LivingAvatarEngine {
  const val = String(raw ?? '').trim().toLowerCase();
  if (val === 'h3_ref2va') return 'h3_ref2va';
  if (val === 'ditto_fullhead' || val === 'ditto_liveportrait' || val === 'ditto') return 'ditto_fullhead';
  return 'echomimic_v3';
}

export interface VoiceItem {
  id: string;
  name: string;
  source?: string;
  dialect?: string;
  language?: string;
  gender?: string;
  sample_url?: string;
  preview_url?: string;
  sample_asset_id?: string;
  is_system?: boolean;
}

/** 归一化 /api/v1/voices 列表，保留并规范化 sample_url 供一键秒播试听 */
export function normalizeDhVoices(raw: unknown): VoiceItem[] {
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
      const source = typeof o.source === 'string' ? o.source : 'system';
      const isSystem = Boolean(o.is_system ?? o.is_builtin ?? (o.workspace_id === null || source === 'system'));
      const assetId = typeof o.sample_asset_id === 'string' ? o.sample_asset_id : '';
      const rawSample =
        (typeof o.sample_url === 'string' && o.sample_url.trim()) ||
        (typeof o.preview_url === 'string' && o.preview_url.trim()) ||
        (typeof o.sample_audio_url === 'string' && o.sample_audio_url.trim()) ||
        (assetId ? `/api/v1/assets/${encodeURIComponent(assetId)}/download` : '') ||
        (id && !id.startsWith('default_') ? `/api/v1/voices/${encodeURIComponent(id)}/sample` : '');
      return {
        id,
        name: String(o.name ?? o.label ?? `音色 ${idx + 1}`),
        source,
        dialect: typeof o.dialect === 'string' ? o.dialect : undefined,
        language: typeof o.language === 'string' ? o.language : undefined,
        gender: typeof o.gender === 'string' ? o.gender : undefined,
        sample_url: normalizeMediaUrl(rawSample) || undefined,
        sample_asset_id: assetId || undefined,
        is_system: isSystem,
      };
    });
}

const FEMALE_AVATAR_IDS = new Set([
  'beauty_host',
  'fitness_coach',
  'finance_blogger',
  'home_blogger',
  'education_blogger',
  'tea_master',
]);
const MALE_AVATAR_IDS = new Set(['tech_reviewer', 'bilingual_founder']);

/** 从公共主播/自定义角色/人像文件名推断性别（female | male | null） */
export function inferAvatarGender(meta?: {
  id?: string;
  name?: string;
  gender?: string;
  role_tag?: string;
  recommended_voice?: string;
} | null): 'female' | 'male' | null {
  if (!meta) return null;
  const g = (meta.gender ?? '').trim().toLowerCase();
  if (g === '女' || g === '女性' || g === 'female' || g === 'f') return 'female';
  if (g === '男' || g === '男性' || g === 'male' || g === 'm') return 'male';

  const rec = (meta.recommended_voice ?? '').trim();
  if (rec.includes('女')) return 'female';
  if (rec.includes('男')) return 'male';

  const id = (meta.id ?? '').trim().toLowerCase();
  if (FEMALE_AVATAR_IDS.has(id)) return 'female';
  if (MALE_AVATAR_IDS.has(id)) return 'male';

  const hay = `${meta.id ?? ''} ${meta.name ?? ''} ${meta.role_tag ?? ''}`;
  if (/女|美妆|知识女|带货主播|茶艺师|甜美|知性|温柔|female|avatar_0[1-5]|avatar_07/i.test(hay)) return 'female';
  if (/男|极客|高管|先生|总裁|male|avatar_06|avatar_08/i.test(hay)) return 'male';
  return null;
}

function isVoiceGender(v: VoiceItem, target: 'female' | 'male'): boolean {
  const g = (v.gender ?? '').trim().toLowerCase();
  if (target === 'female') {
    return g === '女' || g === '女性' || g === 'female' || g === 'f' || v.name.includes('女');
  }
  return g === '男' || g === '男性' || g === 'male' || g === 'm' || v.name.includes('男');
}

/** 根据主播性别优先挑选匹配的标准普通话音色（女声优先 preset_02，男声优先 preset_01/preset_03） */
export function pickVoiceForGender(voices: VoiceItem[], target: 'female' | 'male' | null): VoiceItem | null {
  if (voices.length === 0) return null;
  if (target === 'female') {
    return (
      voices.find((v) => v.id === 'preset_02') ||
      voices.find((v) => isVoiceGender(v, 'female') && (!v.dialect || v.dialect === 'standard')) ||
      voices.find((v) => isVoiceGender(v, 'female')) ||
      voices[0]
    );
  }
  if (target === 'male') {
    return (
      voices.find((v) => v.id === 'preset_01' || v.id === 'preset_03') ||
      voices.find((v) => isVoiceGender(v, 'male') && (!v.dialect || v.dialect === 'standard')) ||
      voices.find((v) => isVoiceGender(v, 'male')) ||
      voices[0]
    );
  }
  return voices[0];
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
  { id: 'text-avatar', label: '文字口播', desc: 'EchoMimicV3 活体手势 + ≤200字智能时长' },
  { id: 'long-audio', label: '长音频分段', desc: 'EchoMimicV3 跨窗无缝续接 + 100% 原声' },
  { id: 'video-avatar', label: '视频人物口播', desc: '原片动作参考 ≤5s / 首帧分段' },
  { id: 'faceless-dubbing', label: '不露脸解说', desc: '画面循环/截短自动对齐解说音轨' },
  { id: 'hd-fixed', label: '高清固定镜头', desc: 'EchoMimicV3 720p 固定机位 · 零乱码' },
  { id: 'full-drive', label: '全驱数字人 · API', desc: 'EchoMimicV3 活体手势旗舰 · 三步向导', isPurple: true },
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
