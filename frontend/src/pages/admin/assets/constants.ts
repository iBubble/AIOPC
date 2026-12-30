export type AssetsAdminTab = 'media' | 'characters' | 'motions' | 'voices-avatars' | 'talking' | 'director';

export const ASSETS_ADMIN_TABS: { id: AssetsAdminTab; label: string; hint: string }[] = [
  { id: 'media', label: '用户上传素材库', hint: '原始上传与参考素材' },
  { id: 'characters', label: '角色与 4,070 参考库', hint: 'pose / outfit / face & 敏感开关' },
  { id: 'motions', label: '动作白模库', hint: '审核通过/驳回' },
  { id: 'voices-avatars', label: '共享音色与公共主播', hint: '音色与数字人形象' },
  { id: 'talking', label: '19+ 口播动效模板', hint: '19 套官方与扩展口播' },
  { id: 'director', label: '导演策略与母版', hint: '7 策略 · 9 母版 · 5 原则' },
];

export const MEDIA_TYPE_OPTIONS = [
  { value: 'all', label: '全部类型' },
  { value: 'video', label: '视频 (video)' },
  { value: 'image', label: '图片 (image)' },
  { value: 'audio', label: '音频 (audio)' },
] as const;

export const MATERIAL_SOURCE_OPTIONS = [
  { value: 'all', label: '全部素材来源' },
  { value: 'upload', label: '用户手动上传' },
  { value: 'digital_human', label: '数字人参考底图/干声' },
  { value: 'motion_source', label: '动作提取原片' },
  { value: 'ecommerce_master', label: '电商商品母图' },
  { value: 'voice', label: '声音克隆样音' },
] as const;

export const OUTPUT_MODULE_OPTIONS = [
  { value: 'all', label: '全部来源模块' },
  { value: 'image', label: '图片生成' },
  { value: 'ecommerce', label: '电商制图' },
  { value: 'video', label: '视频生成 / 导演台' },
  { value: 'orbit_360', label: '360°商品展示' },
  { value: 'digital_human', label: '数字人' },
  { value: 'music', label: '音乐创作' },
  { value: 'voice', label: '语音实验室' },
  { value: 'upscale', label: '视频高清处理' },
  { value: 'clip', label: '智能剪辑 / 短视频' },
  { value: 'analysis', label: '视频分析与白模' },
  { value: 'replica', label: '视频复刻' },
  { value: 'drama', label: '短剧复刻工坊' },
] as const;

export const MEDIA_SOURCE_OPTIONS = [
  { value: 'all', label: '全部来源' },
  { value: 'upload', label: '用户上传' },
  { value: 'gen_image', label: '图片生成' },
  { value: 'gen_video', label: '视频生成' },
  { value: 'digital_human', label: '数字人' },
  { value: 'upscale_hd', label: '高清超分' },
  { value: 'clip_output', label: '智能剪辑' },
  { value: 'ecommerce', label: '电商制图' },
  { value: 'music', label: '音乐创作' },
  { value: 'voice', label: '语音实验室' },
] as const;

export const CHARACTER_KIND_OPTIONS = [
  { value: 'all', label: '全部类别' },
  { value: 'pose', label: '姿态库 (pose)' },
  { value: 'outfit', label: '服饰库 (outfit)' },
  { value: 'portrait', label: '人像库 (portrait)' },
] as const;

export const MOTION_REVIEW_OPTIONS = [
  { value: 'all', label: '全部审核状态' },
  { value: 'pending_review', label: '待审核 (pending_review)' },
  { value: 'approved', label: '已通过 (approved)' },
  { value: 'rejected', label: '已驳回 (rejected)' },
] as const;

export const VOICE_SOURCE_OPTIONS = [
  { value: 'all', label: '全部来源' },
  { value: 'system', label: '系统预置 (system)' },
  { value: 'srvor_voiceclone', label: 'SRVOR 克隆' },
  { value: 'xtts_local', label: 'XTTS 本地' },
  { value: 'volc_v3', label: '火山音色 V3' },
  { value: 'cloud_clone', label: '云端克隆' },
] as const;

export const TALKING_CATEGORY_OPTIONS = [
  { value: 'all', label: '全部分类' },
  { value: 'full_motion', label: '全动效口播 (full_motion)' },
  { value: 'live_talking', label: '真人实拍口播 (live_talking)' },
  { value: 'talking_real', label: '真人出镜 (talking_real)' },
  { value: 'basic_pack', label: '基础字幕包装 (basic_pack)' },
  { value: 'short_ops', label: '短视频运营 (short_ops)' },
  { value: 'candidate_motion', label: '候选动效 (candidate_motion)' },
] as const;

export const DIALECT_OPTIONS = [
  { value: 'standard', label: '普通话' },
  { value: 'taiwan', label: '台湾话' },
  { value: 'sichuan', label: '四川话' },
  { value: 'cantonese', label: '粤语' },
  { value: 'dongbei', label: '东北话' },
  { value: 'shanghai', label: '上海话' },
  { value: 'minnan', label: '闽南话' },
  { value: 'hunan', label: '湖南话' },
  { value: 'shaanxi', label: '陕西话' },
] as const;
