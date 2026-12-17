import type {
  DirectorMode,
  DirectorSegment,
  DirectorWorkflowId,
  H3StepPreset,
  SmartVideoMode,
  VideoLoraOption,
} from './types';

export const SMART_VIDEO_MODES: { id: SmartVideoMode; label: string; badge: string; desc: string }[] = [
  { id: 't2va', label: '文生视频', badge: 't2va', desc: '纯提示词生成带同步原生音效短片' },
  { id: 'fl2va', label: '图生 / 首尾帧', badge: 'fl2va', desc: '单首帧动画化，或首尾双帧无缝过渡' },
  { id: 'ref2va', label: '多图参考', badge: 'ref2va', desc: '多主体/场景参考图锁定一致性生成' },
];

export const H3_STEP_PRESETS: {
  id: H3StepPreset;
  label: string;
  steps: number;
  turboMode: string;
  note: string;
  supportedModes: SmartVideoMode[];
}[] = [
  { id: 'turbo_4', label: 'Turbo 4 步极速', steps: 5, turboMode: 'fl2v_turbo4', note: '图生/首尾帧 · 约 15s', supportedModes: ['fl2va'] },
  { id: 'turbo_8', label: 'Turbo 8 步均衡', steps: 9, turboMode: 'ref2v_turbo8', note: '多图参考推荐 · 9-sigma', supportedModes: ['ref2va'] },
  { id: 'std_28', label: '标准 25 步精绘', steps: 25, turboMode: '', note: '文生首选 · 电影光影', supportedModes: ['t2va', 'fl2va', 'ref2va'] },
];

/** MiniMax-H3 本地实测 4 款运镜与写实 LoRA */
export const H3_VIDEO_LORAS: VideoLoraOption[] = [
  { id: 'h3-realism-slider', label: '皮肤写实滑块', desc: '消除磨皮感，还原电影自然肤质', defaultScale: 1.2, min: 0.25, max: 2.0 },
  { id: 'h3-locked-stab', label: '主体锁定防抖', desc: '保持主角在画面中心高稳定跟拍', defaultScale: 0.85, min: 0, max: 1.5 },
  { id: 'h3-bullet-time', label: '子弹时间环绕', desc: '时间凝滞 360° 戏剧环绕运镜', defaultScale: 0.9, min: 0, max: 1.5 },
  { id: 'h3-age-slider', label: '角色年龄演变', desc: '正负权重控制单镜头跨时空变老/回春', defaultScale: 1.0, min: -2.0, max: 2.0 },
];

export const DIRECTOR_MODES: { id: DirectorMode; label: string; desc: string }[] = [
  { id: 't2v', label: 'T2V 文生', desc: '文本直出连续镜头' },
  { id: 'i2v', label: 'I2V 单图', desc: '单张定帧驱动运镜' },
  { id: 'fl2v', label: 'FL2V 首尾帧', desc: '首尾帧精准起落' },
  { id: 'v2v', label: 'V2V 视频转绘', desc: '视频风格/重绘迁移' },
  { id: 'rv2v', label: 'RV2V 参考视频', desc: '参考动作+主体控制' },
  { id: 'r2v', label: 'R2V 全模态参考', desc: '多图+视频+音频协同' },
];

export const DIRECTOR_WORKFLOWS: { id: DirectorWorkflowId; name: string; desc: string }[] = [
  { id: 'DIRECTOR_TESTED8', name: 'DIRECTOR_TESTED8（实测主力 8 步）', desc: 'KUNGONG 实测稳定，兼顾音画同步与出片速度' },
  { id: 'TURBO_8', name: 'TURBO_8（8 步高速流畅）', desc: '快速生成多镜头串联预演，高吞吐优先' },
  { id: 'VIDEO_REPLICA', name: 'VIDEO_REPLICA（动作与参考复刻）', desc: '强化参考视频/动作白模与多主体锁定' },
  { id: 'V8_STREAM_1080P', name: 'V8_STREAM_1080P（25 步高清精绘）', desc: '1080P 高动态电影材质细节，适合商业终稿' },
  { id: 'DIRECTOR_COOPERATIVE8', name: 'DIRECTOR_COOPERATIVE8（多段协同）', desc: '强语义桥接，强化跨镜头角色与场景连续性' },
];

export function createDefaultSegment(index: number): DirectorSegment {
  return {
    id: `seg_${Date.now()}_${index}_${Math.random().toString(36).slice(2, 6)}`,
    enabled: true,
    durationSec: 6,
    prompt: '',
    shotSize: '中景',
    cameraMovement: '缓慢前推 Dolly-in',
  };
}
