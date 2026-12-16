import type { MentionOption, TaskRecord } from '@/types/api';

export type ReplicaTabId = 'white-model' | 'person-replace';
export type AspectLockPolicy = 'follow_motion' | 'lock_9_16' | 'lock_16_9' | 'lock_1_1';
export type CropRatio = '1:1' | '3:4' | '9:16';

export interface CharacterSummary {
  id: string;
  name: string;
  category?: string;
  view_angle?: string;
  image_path?: string;
}

export interface MotionSummary {
  id: string;
  name: string;
  template_type?: string;
  duration_sec?: number;
  review_status?: string;
  has_audio?: boolean;
}

export interface CutPointCandidate {
  id: string;
  timestamp_sec: number;
  timecode: string;
  confidence: number;
  scene_label: string;
  reason: string;
  selected: boolean;
  manual?: boolean;
}

export interface OriginalAnalyzeResult {
  analysis_id: string;
  source_name: string;
  duration_sec: number;
  fps: number;
  width: number;
  height: number;
  subject_count: number;
  mask_confidence: number;
  cut_points: CutPointCandidate[];
  fallback?: boolean;
}

export const FALLBACK_CHARACTERS: CharacterSummary[] = [
  { id: 'chr_studio_01', name: '主理人形象·林夏', category: '都市穿搭', view_angle: '正面' },
  { id: 'chr_studio_02', name: '商务讲师·陈墨', category: '职场正装', view_angle: '斜侧' },
  { id: 'chr_studio_03', name: '新国风博主·苏璃', category: '新中式', view_angle: '正面' },
];

export const FALLBACK_MOTIONS: MotionSummary[] = [
  { id: 'mot_demo_01', name: '电商主播开场手势·白模序列', template_type: 'white_model', duration_sec: 12, review_status: 'approved', has_audio: true },
  { id: 'mot_demo_02', name: '街舞转身律动·人体白模', template_type: 'white_model', duration_sec: 9, review_status: 'pending_review', has_audio: true },
  { id: 'mot_demo_03', name: '室内推镜走位·时序黑白深度', template_type: 'depth', duration_sec: 15, review_status: 'approved', has_audio: false },
];

export const FALLBACK_ANALYZE_RESULT: OriginalAnalyzeResult = {
  analysis_id: 'anl_demo_01',
  source_name: '实拍口播样片_18s.mp4',
  duration_sec: 18,
  fps: 25,
  width: 1080,
  height: 1920,
  subject_count: 1,
  mask_confidence: 97.6,
  fallback: true,
  cut_points: [
    {
      id: 'cp_01',
      timestamp_sec: 4.2,
      timecode: '00:04.20',
      confidence: 0.96,
      scene_label: '中景 → 特写',
      reason: '镜头景别突变，建议切分以重置人脸锚点',
      selected: true,
    },
    {
      id: 'cp_02',
      timestamp_sec: 9.8,
      timecode: '00:09.80',
      confidence: 0.91,
      scene_label: '正面 → 侧面转身',
      reason: '头部偏转角 > 48°，适合独立分段推理',
      selected: true,
    },
    {
      id: 'cp_03',
      timestamp_sec: 13.5,
      timecode: '00:13.50',
      confidence: 0.74,
      scene_label: '手部短暂遮挡',
      reason: '手部经过面部区域，可按需取消合并',
      selected: false,
    },
  ],
};

export const FALLBACK_INTERRUPTED_TASK: TaskRecord = {
  id: 'tsk_rep_resume_01',
  module: 'replica',
  title: '原视频单人替换 · 实拍口播样片_18s.mp4（断点可续跑）',
  status: 'failed',
  progress: 50,
  seg_idx: 2,
  seg_total: 4,
  stage: '第 2/4 段推理中断（已完成第 1–2 段）',
  message: '上游算力节点短暂超时，已完成 2 个分段已安全落盘，点击「断点继续」免重复计算',
  params_snapshot: {
    mode: 'person_replace',
    analysis_id: 'anl_demo_01',
    completed_segments: [1, 2],
    crop_ratio: '3:4',
  },
  updated_at: '2026-12-16 16:40:00',
};

export function formatTimecode(sec: number): string {
  const safe = Math.max(0, sec);
  const mins = Math.floor(safe / 60);
  const rem = safe - mins * 60;
  return `${String(mins).padStart(2, '0')}:${rem.toFixed(2).padStart(5, '0')}`;
}

export function buildMentionOptions(
  characters: CharacterSummary[],
  motions: MotionSummary[],
): MentionOption[] {
  const charOpts: MentionOption[] = characters.map((c) => ({
    id: c.id,
    type: 'character',
    label: c.name,
    subtitle: [c.category, c.view_angle].filter(Boolean).join(' · ') || '角色资产',
  }));
  const motOpts: MentionOption[] = motions.map((m) => ({
    id: m.id,
    type: 'motion',
    label: m.name,
    subtitle: `${m.duration_sec ?? 8}s · ${m.review_status === 'approved' ? '已验收' : '待验收'}`,
  }));
  return [...charOpts, ...motOpts];
}
