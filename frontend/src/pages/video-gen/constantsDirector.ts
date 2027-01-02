import type {
  DirectorAdvancedParams,
  DirectorEnhancements,
  DirectorMode,
  DirectorSegment,
  DirectorWorkflowId,
} from './typesDirector';

export const DIRECTOR_MODES: { id: DirectorMode; label: string; desc: string }[] = [
  { id: 't2v', label: 'T2V 文生', desc: '文本直出连续镜头' },
  { id: 'i2v', label: 'I2V 单图', desc: '单张定帧驱动运镜' },
  { id: 'fl2v', label: 'FL2V 首尾帧', desc: '首尾帧精准起落' },
  { id: 'v2v', label: 'V2V 视频转绘', desc: '视频风格/重绘迁移' },
  { id: 'rv2v', label: 'RV2V 参考视频', desc: '参考动作+主体控制' },
  { id: 'r2v', label: 'R2V 全模态参考', desc: '多图+视频+音频协同' },
];

export const DIRECTOR_WORKFLOWS: { id: DirectorWorkflowId; name: string; desc: string }[] = [
  { id: 'DIRECTOR_CINEMA_16', name: 'DIRECTOR_CINEMA_16（16 步全稠密均衡 · 默认推荐）', desc: '16 步原生 res_multistep · 768px · anti_liquify=max，实测较 21 步提速 ~25%–28% 且五官五指清晰无损' },
  { id: 'DIRECTOR_CINEMA_21', name: 'DIRECTOR_CINEMA_21（21 步极致保留）', desc: '21 步原生 res_multistep · 768px · anti_liquify=max，复杂运镜与商业精修极致保留' },
  { id: 'DIRECTOR_TESTED8', name: 'DIRECTOR_TESTED8（v1.2 8步均衡加速）', desc: '升级 Turbo v1.2 8 步均衡 + 反液化保护，兼顾音画质量与出片速度' },
  { id: 'TURBO_8', name: 'TURBO_8（8 步高速流畅）', desc: '快速生成多镜头串联预演，高吞吐优先' },
  { id: 'VIDEO_REPLICA', name: 'VIDEO_REPLICA（动作与参考复刻）', desc: '强化参考视频/动作白模与多主体锁定' },
  { id: 'V8_STREAM_1080P', name: 'V8_STREAM_1080P（25 步高清精绘）', desc: '1080P 高动态电影材质细节，适合商业终稿' },
  { id: 'DIRECTOR_COOPERATIVE8', name: 'DIRECTOR_COOPERATIVE8（多段协同）', desc: '强化跨镜头角色与场景连续性' },
];

export const SHORT_EDGE_OPTIONS: { value: number; label: string; mpLabel: string }[] = [
  { value: 512, label: '512px · 0.25 MP 预览', mpLabel: '0.25MP' },
  { value: 544, label: '544px · 0.4 MP 推荐', mpLabel: '0.4MP' },
  { value: 768, label: '768px · 0.6 MP 均衡', mpLabel: '0.6MP' },
  { value: 1080, label: '1080px · 高清成片', mpLabel: '1.0MP' },
];

export const SAMPLER_OPTIONS = [
  'res_multistep',
  'res_multistep_cfg_pp',
  'euler',
  'euler_ancestral',
  'heun',
  'dpmpp_2m',
  'dpmpp_2m_sde',
  'ddim',
  'uni_pc',
];

export const SCHEDULER_OPTIONS = [
  'simple',
  'sgm_uniform',
  'karras',
  'exponential',
  'ddim_uniform',
  'beta',
  'normal',
];

export const CONTEXT_FRAME_OPTIONS: (5 | 22 | 39 | 56)[] = [5, 22, 39, 56];

export const SEMANTIC_BRIDGE_MODES: DirectorMode[] = ['t2v', 'i2v', 'fl2v'];

export const DEFAULT_DIRECTOR_ENHANCEMENTS: DirectorEnhancements = {
  selfLift: false,
  semanticBridge: false,
  semanticBridgeStrength: 0.1,
  faceRefine: false,
  livePreview: false,
  cleanVram: true,
  runSelectEnabled: false,
  audioSync: true,
  antiCrop: false,
  tailClipInertia: false,
};

/** 导演台默认高级参数（对齐默认推荐档位 DIRECTOR_CINEMA_16：16 步 / 768px / res_multistep / anti_liquify=max） */
export const DEFAULT_DIRECTOR_ADVANCED: DirectorAdvancedParams = {
  shortEdge: 768,
  fps: 24,
  cfg: 1.0,
  steps: 16,
  samplerMode: 'res_multistep',
  scheduler: 'simple',
  flowShift: 12.0,
  audioFlowShift: 3.0,
  soundMode: 'ambient',
  antiLiquify: 'max',
  contextFrames: 22,
  referenceFitMode: 'auto',
  seed: '-1',
};

export function createDefaultSegment(index: number): DirectorSegment {
  return {
    id: `seg_${Date.now()}_${index}_${Math.random().toString(36).slice(2, 6)}`,
    enabled: true,
    durationSec: 6,
    prompt: '',
    negativePrompt: '',
    shotSize: '中景',
    cameraMovement: '缓慢前推 Dolly-in',
    referenceAssets: [],
  };
}

/** 根据导演台工作流档位解析推荐步数、采样器与防液化预设 */
export function resolveWorkflowAdvancedPreset(
  workflowId?: DirectorWorkflowId | string,
): Partial<DirectorAdvancedParams> {
  if (workflowId === 'DIRECTOR_CINEMA_16') {
    return {
      steps: 16,
      flowShift: 12.0,
      audioFlowShift: 3.0,
      samplerMode: 'res_multistep',
      antiLiquify: 'max',
      shortEdge: 768,
    };
  }
  if (workflowId === 'DIRECTOR_CINEMA_21') {
    return {
      steps: 21,
      flowShift: 12.0,
      audioFlowShift: 3.0,
      samplerMode: 'res_multistep',
      antiLiquify: 'max',
      shortEdge: 768,
    };
  }
  if (workflowId === 'V8_STREAM_1080P') {
    return {
      steps: 25,
      flowShift: 12.0,
      samplerMode: 'res_multistep',
      antiLiquify: 'max',
      shortEdge: 768,
    };
  }
  return {
    steps: 9,
    flowShift: 6.0,
    samplerMode: 'euler',
    antiLiquify: 'max',
    shortEdge: 768,
  };
}
