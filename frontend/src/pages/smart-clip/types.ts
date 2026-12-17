export type SmartClipTabId =
  | 'auto-clip'
  | 'templates'
  | 'talking-clip'
  | 'tasks'
  | 'finished'
  | 'analytics';

export type ProcessingMode =
  | 'single_replay_slice'
  | 'multi_replay_best'
  | 'multi_asset_assemble';

export type FramingMode = 'keep_full' | 'crop_fill' | 'face_track' | 'dual_split';

export interface SourceAssetItem {
  asset_id: string;
  filename: string;
  role: 'primary' | 'broll' | 'screen_demo';
  duration_sec?: number;
  size?: number;
  srt_filename?: string;
}

export interface SubtitleCue {
  id: string;
  start_sec: number;
  end_sec: number;
  text: string;
}

export interface AudioBalanceConfig {
  voice_gain_db: number;
  bgm_gain_db: number;
  sfx_gain_db: number;
  normalize_lufs: number;
}

export interface ClipCandidate {
  id: string;
  project_id: string;
  title: string;
  start_frame: number;
  end_frame: number;
  fps: number;
  semantic_score: number;
  risk_flags: string[];
  subtitle_cues: SubtitleCue[];
  framing_mode: FramingMode;
  audio_config: AudioBalanceConfig;
  approval_status: 'pending' | 'approved' | 'rejected';
  output_asset_id?: string;
  output_url?: string;
  clean_asset_id?: string;
  clean_url?: string;
  srt_url?: string;
  source_video_url?: string;
}

export interface ClipVersion {
  id: string;
  project_id: string;
  version_no: number;
  note: string;
  created_at: string;
}

export interface MulticamTrackOffset {
  track_name: string;
  offset_ms: number;
  confidence: number;
}

export interface ClipProject {
  id: string;
  name: string;
  processing_mode: ProcessingMode;
  content_structure: string;
  template_id: string;
  aspect_ratio: string;
  resolution: string;
  status: 'draft' | 'analyzing' | 'reviewing' | 'rendering' | 'completed' | 'failed';
  source_assets: SourceAssetItem[];
  multicam_sync?: {
    enabled?: boolean;
    tracks?: MulticamTrackOffset[];
  };
  render_config?: Record<string, unknown>;
  output_asset_id?: string;
  output_url?: string;
  clean_asset_id?: string;
  clean_url?: string;
  srt_url?: string;
  created_at: string;
  updated_at?: string;
}

export interface TalkingTemplateSamplePoint {
  side?: string;
  badge?: string;
  title?: string;
  bullets?: string[];
  start_sec?: number;
  end_sec?: number;
}

export interface TalkingTemplate {
  id: string;
  code?: string;
  name: string;
  category: 'full_motion' | 'live_talking' | 'basic_pack' | 'short_ops' | string;
  aspect_ratio: string;
  description: string;
  supports_rmbg?: boolean;
  tags?: string[];
  sample_title?: string;
  sample_points?: Array<string | TalkingTemplateSamplePoint>;
  preview_image?: string;
  preview_url?: string;
  demo_video?: string;
  demo_url?: string;
}

export interface PublishAnalytic {
  id: string;
  clip_project_id?: string;
  asset_id?: string;
  platform: 'douyin' | 'bilibili' | 'xiaohongshu' | 'wechat_channels' | 'kuaishou';
  account_name: string;
  post_url: string;
  metric_scope: string;
  views: number;
  valid_views: number;
  watch_total_sec: number;
  likes: number;
  comments: number;
  shares: number;
  revenue_amount: number;
  revenue_currency: 'CNY' | 'USD' | 'HKD';
  notes: string;
  recorded_at: string;
}
