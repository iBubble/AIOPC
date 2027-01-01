// 后台内容资产管理类型定义：提示词、导演包、剧本与各类素材资源

export interface AdminMasterPromptItem {
  id: string;
  modality: string;
  title: string;
  category?: string;
  sub_category?: string;
  engine?: string;
  aspect_ratio?: string;
  prompt_zh?: string;
  prompt_en?: string;
  style?: string;
  lyrics?: string;
  duration_preset?: string;
  mood?: string;
  genre?: string;
  negative_prompt?: string;
  recommended_lora?: string | Record<string, unknown> | null;
  tags?: string[];
  is_public?: boolean;
  enabled?: boolean;
  sort_order?: number;
  created_at?: string;
  updated_at?: string;
}

export interface AdminPromptCraftItem {
  id: string;
  domain: string;
  category: string;
  sub_category: string;
  title: string;
  summary: string;
  prompt_zh: string;
  prompt_en: string;
  negative_prompt: string;
  applicable_modules: string[];
  tags: string[];
  meta: Record<string, unknown>;
  enabled: boolean;
  sort_order: number;
  created_at?: string;
  updated_at?: string;
}

export interface AdminDirectorPackItem {
  id: string;
  workspace_id?: string;
  name: string;
  description?: string;
  workflow_id: string;
  common_params?: Record<string, unknown>;
  segments: { index?: number; duration_sec: number; prompt: string; camera?: string }[];
  asset_refs?: string[];
  is_builtin?: boolean;
  is_public?: boolean;
  created_at?: string;
  updated_at?: string;
}

export interface AdminDirectorScriptItem {
  id: string;
  workspace_id?: string;
  script_kind?: string;
  title: string;
  category?: string;
  production_template?: string;
  creative_strategy?: string;
  total_duration_sec?: number;
  segment_duration_sec?: number;
  aspect_ratio: string;
  h3_mode: string;
  hook_strategy?: string;
  asset_bible?: Record<string, unknown>;
  segments: Record<string, unknown>[];
  tags?: string[];
  is_public?: boolean;
  created_at?: string;
  updated_at?: string;
}

export interface AdminMediaAssetItem {
  id: string;
  workspace_id?: string;
  user_id?: string;
  username?: string;
  asset_type: string;
  source_tag?: string;
  filename: string;
  mime_type: string;
  file_size: number;
  width?: number;
  height?: number;
  duration_sec?: number;
  url?: string;
  thumbnail_url?: string;
  is_public?: boolean;
  ref_count?: number;
  created_at?: string;
  library_scope?: 'material' | 'output' | string;
  module?: string;
  module_label?: string;
  sub_mode?: string;
  sub_mode_label?: string;
  engine?: string;
  task_id?: string;
  task_title?: string;
  prompt?: string;
  negative_prompt?: string;
  started_at?: string | null;
  finished_at?: string | null;
  generation_duration_ms?: number | null;
}

export interface AdminCharacterItem {
  id: string;
  workspace_id?: string;
  kind: 'pose' | 'outfit' | 'portrait' | string;
  code?: string;
  name: string;
  category?: string;
  view_angle?: string;
  color_tone?: string;
  region?: string;
  hairstyle?: string;
  gender?: string;
  image_url?: string;
  image_path?: string;
  prompt_zh?: string;
  prompt_en?: string;
  is_public: boolean;
  tags?: string[];
  created_at?: string;
}

export interface AdminMotionTemplateItem {
  id: string;
  workspace_id?: string;
  name: string;
  template_type: string;
  source_type: string;
  long_side: number;
  window_sec: number;
  review_status: 'pending_review' | 'approved' | 'rejected' | string;
  is_public?: boolean;
  preview_url?: string;
  video_url?: string;
  thumbnail_url?: string;
  category?: string;
  duration_sec?: number;
  description?: string;
  started_at?: string | null;
  finished_at?: string | null;
  generation_duration_ms?: number | null;
  created_at?: string;
}

export interface AdminVoiceProfileItem {
  id: string;
  workspace_id?: string;
  name: string;
  source: string;
  dialect: string;
  language: string;
  gender?: string;
  remote_voice_id?: string;
  sample_url?: string;
  duration_sec?: number;
  authorized_confirmed?: boolean;
  clone_status?: string;
  description?: string;
  is_system: boolean;
  is_public?: boolean;
  created_at?: string;
}

export interface AdminAvatarRoleItem {
  id: string;
  workspace_id?: string;
  code?: string;
  name: string;
  role_tag?: string;
  scene?: string;
  scene_desc?: string;
  gender?: string;
  recommended_voice?: string;
  framing?: string;
  image_url?: string;
  image_path?: string;
  public_image_url?: string;
  is_public?: boolean;
  is_custom?: boolean;
  created_at?: string;
}

export interface AdminTalkingTemplateItem {
  id: string;
  code?: string;
  name: string;
  category: string;
  aspect_ratio: string;
  description: string;
  supports_rmbg?: boolean;
  tags?: string[];
  sample_title?: string;
  sample_points?: unknown[];
  preview_url?: string;
  demo_url?: string;
  enabled?: boolean;
  sort_order?: number;
  created_at?: string;
}
