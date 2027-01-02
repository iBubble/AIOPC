import type {
  CreativeStrategyOption,
  H3StepPreset,
  H3WriteMode,
  SmartVideoMode,
  VideoLoraOption,
} from './types';

export * from './constantsDirector';

export const SMART_VIDEO_MODES: { id: SmartVideoMode; label: string; badge: string; desc: string }[] = [
  { id: 'fast_t2v', label: '极速文生（17s）', badge: 'fast_t2v · 推荐', desc: 'Z-Image 首帧 + H3 4步，~17s 极速出片' },
  { id: 't2va', label: '标准文生（25步）', badge: 't2va', desc: '纯提示词 25 步电影精绘 + 同步原生音效' },
  { id: 'fl2va', label: '图生 / 首尾帧', badge: 'fl2va', desc: '单首帧动画化或首尾过渡，默认 Turbo 4步 (~15s)' },
  { id: 'ref2va', label: '多图参考', badge: 'ref2va', desc: '2–9 张主体/场景图锁定，默认 Turbo 8步 (~25s)' },
];

export const H3_STEP_PRESETS: {
  id: H3StepPreset;
  label: string;
  steps: number;
  turboMode: string;
  note: string;
  supportedModes: SmartVideoMode[];
}[] = [
  { id: 'turbo_4', label: 'Turbo 4 步极速', steps: 5, turboMode: 'fl2v_turbo4', note: '极速文生 / 首尾帧 · ~15-17s', supportedModes: ['fast_t2v', 'fl2va'] },
  { id: 'turbo_8', label: 'Turbo 8 步均衡', steps: 9, turboMode: 'ref2v_turbo8', note: '首尾帧 / 多图参考 · 9步均衡', supportedModes: ['fl2va', 'ref2va'] },
  { id: 'std_28', label: '标准 25 步精绘', steps: 25, turboMode: '', note: '标准文生首选 · 电影光影', supportedModes: ['t2va', 'fl2va', 'ref2va'] },
];

export const H3_WRITE_MODES: { id: H3WriteMode; label: string; reqRefs: string }[] = [
  { id: 't2va', label: 'T2VA 文生视频', reqRefs: '0 张参考图' },
  { id: 'i2va', label: 'I2VA 图生视频', reqRefs: '需 1 张首帧图' },
  { id: 'fl2va', label: 'FL2VA 首尾帧生视频', reqRefs: '需 2 张首尾图' },
  { id: 'l2va', label: 'L2VA 尾帧生视频', reqRefs: '需 1 张尾帧图' },
  { id: 'ref2va', label: 'Ref2VA 全参考视频', reqRefs: '需 2–9 张参考图' },
];

export const CREATIVE_STRATEGIES_FALLBACK: CreativeStrategyOption[] = [
  { id: 'general-director', category: '通用', title: '通用导演写作', summary: '保留原有导演思维与 H3 格式，不强加广告结构' },
  { id: 'thai-emotional-turn', category: '泰式广告', title: '泰式情感反转', summary: '普通人小行动触发细节反转，再让品牌价值自然落地' },
  { id: 'thai-comic-contrast', category: '泰式广告', title: '泰式喜剧反差', summary: '言行欲望与结果反差制造笑点，自然回到产品价值' },
  { id: 'product-visible-proof', category: '产品宣传', title: '产品可见实证', summary: '每段只证明一个真实卖点，用接触与状态变化替代空话' },
  { id: 'brand-human-mechanism', category: '品牌宣传', title: '全球品牌价值片', summary: '把品牌能力接到人物目标与场景机制，用结果证明承诺' },
  { id: 'kinetic-match-cut', category: '全球广告', title: '动作匹配与节奏剪辑', summary: '用动作方向、构图尺度与声音重拍连接不同场景' },
  { id: 'sensory-feature-metaphor', category: '全球广告', title: '功能感官可视化', summary: '把可核验功能转为空间、光线或声音变化，保留使用证据' },
  { id: 'micro-expression-drama', category: '表演驱动', title: '真人感微表情表演（FACS 三轴控制）', summary: '用内在压力/外在幅度/自我控制三轴与肌肉微动作呈现真实戏剧张力' },
  { id: 'cinema-camera-choreography', category: '镜头驱动', title: '电影级运镜与漫剧叙事调度', summary: '按景别递进、轴线连续与情绪驱动运镜法则编排镜头序列' },
];

export const GRID_PRESET_MAP: Record<6 | 9 | 18 | 25, { count: 6 | 9 | 18 | 25; rows: number; cols: number; seconds: number; longShots: number[] }> = {
  6: { count: 6, rows: 2, cols: 3, seconds: 10, longShots: [1, 2, 4, 6] },
  9: { count: 9, rows: 3, cols: 3, seconds: 15, longShots: [1, 2, 4, 6, 7, 9] },
  18: { count: 18, rows: 3, cols: 6, seconds: 20, longShots: [3, 4] },
  25: { count: 25, rows: 5, cols: 5, seconds: 30, longShots: [1, 6, 11, 16, 25] },
};

/** MiniMax-H3 本地实测 4 款运镜与写实 LoRA */
export const H3_VIDEO_LORAS: VideoLoraOption[] = [
  { id: 'h3-realism-slider', label: '皮肤写实滑块', desc: '消除磨皮感，还原电影自然肤质', defaultScale: 1.2, min: 0.25, max: 2.0 },
  { id: 'h3-locked-stab', label: '主体锁定防抖', desc: '保持主角在画面中心高稳定跟拍', defaultScale: 0.85, min: 0, max: 1.5 },
  { id: 'h3-bullet-time', label: '子弹时间环绕', desc: '时间凝滞 360° 戏剧环绕运镜', defaultScale: 0.9, min: 0, max: 1.5 },
  { id: 'h3-age-slider', label: '角色年龄演变', desc: '正负权重控制单镜头跨时空变老/回春', defaultScale: 1.0, min: -2.0, max: 2.0 },
];
