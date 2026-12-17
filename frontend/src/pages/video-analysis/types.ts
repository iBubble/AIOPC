export type AnalysisTabId = 'extract' | 'motion-lib' | 'motion-replica' | 'open-models';

export type ExtractType = 'white_model' | 'depth';
export type LongSideOption = 512 | 768;
export type WindowSecOption = 5 | 8;
export type ReviewStatus = 'pending_review' | 'approved' | 'rejected';
export type ReplicaAlgo = 'SCAIL-2' | 'Wan-Animate-2';

export interface ReviewChecklist {
  subject_clear: boolean;
  motion_smooth: boolean;
  no_ghosting: boolean;
}

export interface MotionTemplateItem {
  id: string;
  workspace_id?: string;
  is_public?: boolean;
  approved?: boolean;
  name: string;
  template_type: ExtractType;
  source_type: 'extracted' | 'imported' | 'open_dataset';
  source_video_asset_id?: string;
  source_audio_asset_id?: string;
  output_asset_id?: string;
  long_side: number;
  window_sec: number;
  duration_sec?: number;
  review_status: ReviewStatus;
  review_checklist?: Partial<ReviewChecklist>;
  thumbnail_url?: string;
  video_url?: string;
  source_video_url?: string;
  preview_url?: string;
  source_preview_url?: string;
  has_audio?: boolean;
  created_at: string;
}

export interface OpenModelItem {
  id: string;
  name: string;
  category: string;
  organization?: string;
  repo_url?: string;
  license: string;
  commercial_ok: boolean;
  commercial_note: string;
  srvor_mapping: string;
  local_path?: string;
  summary: string;
  recommended_modules?: string[];
}

export interface OpenDatasetItem {
  id: string;
  name: string;
  category?: string;
  format?: string;
  license: string;
  commercial_ok: boolean;
  commercial_note: string;
  scale: string;
  usage_scope: string;
  description?: string;
  source_url?: string;
}

export interface ShotSubjectAnalysis {
  shot_count: number;
  subject_count: number;
  skeleton_confidence: number;
  view_match_score: number;
  camera_motion: string;
  recommendation: string;
}

export const BUILTIN_OPEN_MODELS: OpenModelItem[] = [
  {
    id: 'scail-2',
    name: 'SCAIL-2',
    category: '角色动作迁移 / 换角复刻',
    license: 'Apache-2.0（代码）；权重按发行条款',
    commercial_ok: true,
    commercial_note: '代码开源可商用；上线前需核验权重商用许可与人物肖像授权。',
    srvor_mapping: 'srvor://motion/scail-2 (NPU 卡组 2-3)',
    local_path: '/mnt/data/srvor/weights/motion/SCAIL-2',
    summary: '面向工作室级人物动作迁移与视角一致性保持，适合白模驱动与多视图复刻。',
  },
  {
    id: 'wan-animate-2',
    name: 'Wan-Animate-2',
    category: '单图/多视图角色动画驱动',
    license: 'Apache-2.0',
    commercial_ok: true,
    commercial_note: '支持商业化视频生成与人物替换部署，需标注 AI 合成标识。',
    srvor_mapping: 'srvor://motion/wan-animate-2 (NPU 卡组 4-5)',
    local_path: '/mnt/data/srvor/weights/motion/Wan-Animate-2',
    summary: '支持单图或 1–3 张多视图参考结合动作序列生成高保真人物动态与替换。',
  },
  {
    id: 'depth-anything-v2',
    name: 'Depth-Anything-V2 / Video Depth Anything',
    category: '时序一致黑白深度提取',
    license: 'Apache-2.0 (Small) / CC-BY-NC-4.0 (Base/Large)',
    commercial_ok: false,
    commercial_note: '商业项目必须锁定 Apache-2.0 的 V2-Small 权重，严禁混用 NC 权重。',
    srvor_mapping: 'srvor://analysis/depth-v2-small (NPU 卡 0)',
    local_path: '/mnt/data/srvor/weights/analysis/depth-anything-v2-small',
    summary: '逐帧时序防闪烁黑白深度图估计，适配 512 / 768 长边与 5s / 8s 滑窗。',
  },
  {
    id: 'dwpose-smplx',
    name: 'DWPose + SMPL-X 白模提取链',
    category: '人体白模与全身骨骼估计',
    license: 'Apache-2.0 (DWPose) / SMPL-X Academic License',
    commercial_ok: false,
    commercial_note: 'DWPose 可直接商用；SMPL-X 参数化网格如需商用须另购商业授权。',
    srvor_mapping: 'srvor://analysis/dwpose-whitemodel (NPU 卡 1)',
    local_path: '/mnt/data/srvor/weights/analysis/dwpose',
    summary: '提取高精度人体全身+手部+面部白模序列，为下游动作复刻提供干净骨架信号。',
  },
];

export const BUILTIN_OPEN_DATASETS: OpenDatasetItem[] = [
  {
    id: 'amass',
    name: 'AMASS (Archive of Motion Capture As Surface Shapes)',
    license: 'AMASS Academic / Research-Only',
    commercial_ok: false,
    commercial_note: '严格限学术与非商业研究评测，禁止直接用于商用模型权重再分发。',
    scale: '40+ 小时光学动捕 · 300+ 受试者 · 11,000+ 动作片段',
    usage_scope: '人体白模运动先验基准测试',
  },
  {
    id: 'humanml3d',
    name: 'HumanML3D',
    license: 'MIT（脚本）/ AMASS & KIT 学术非商业许可（动作数据）',
    commercial_ok: false,
    commercial_note: '文本-动作对齐评测集，动作底层受 AMASS 非商用条款约束。',
    scale: '14,616 条 3D 动作序列 · 44,970 条文本描述（28.6 小时）',
    usage_scope: '动作语义检索与白模标签对齐',
  },
  {
    id: 'sa-v',
    name: 'SA-V (Segment Anything Video Dataset)',
    license: 'CC-BY-4.0',
    commercial_ok: true,
    commercial_note: '署名即可合法商用与二次开发，适合视频人物分割与遮罩追踪微调。',
    scale: '50,900 段实拍视频 · 642,600 条时空 Masklet 轨迹',
    usage_scope: '单人视频分割遮罩与边缘精细化',
  },
  {
    id: 'aist-pp',
    name: 'AIST++ Dance Motion Dataset',
    license: 'CC-BY-4.0（音乐音频遵循原 AIST 条款）',
    commercial_ok: true,
    commercial_note: '3D 舞蹈动作与多视角标注支持署名商用，背景音乐须独立核验版权。',
    scale: '1,408 条 3D 舞蹈序列 · 10 舞种 · 9 机位同步',
    usage_scope: '多视角人物动作一致性基准验证',
  },
];
