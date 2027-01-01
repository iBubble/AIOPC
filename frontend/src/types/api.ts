// 全量 API 协议基础类型定义（与 docs/API_SPEC.md 严格一致）

export interface ApiEnvelope<T = unknown> {
  code: number;
  data: T;
  message: string;
}

export interface PaginatedData<T> {
  items: T[];
  total: number;
  page: number;
  page_size: number;
}

export interface ComputeStatus {
  online: boolean;
  label?: string;
  npu_count?: number;
  active_models?: number;
  gateway_ok?: boolean;
}

export interface PointsPricingItem {
  module_key: string;
  display_name: string;
  category: string;
  cost_points: number;
  unit_desc: string;
  enabled: boolean;
  description?: string;
}

export interface BootstrapData {
  brand_name: string;
  brand_subtitle: string;
  copyright_text: string;
  version?: string;
  compute_status?: ComputeStatus;
  nav_switches?: Record<string, boolean>;
  allow_registration?: boolean;
  require_sms_verify?: boolean;
  allow_user_provider_override?: boolean;
  points_billing_enabled?: boolean;
  points_pricing?: Record<string, PointsPricingItem>;
}

export interface WorkspaceInfo {
  id: string;
  name: string;
  role?: string;
}

export interface AuthUser {
  id: string;
  username: string;
  nickname: string;
  email?: string;
  phone?: string;
  avatar_url?: string;
  role: 'admin' | 'creator' | string;
  roles?: { id: string; code: string; name: string }[];
  permissions?: string[];
  can_access_admin?: boolean;
  status?: string;
  workspace_id?: string;
  workspace?: WorkspaceInfo;
  plan_name?: string;
  credits?: number;
  points_balance?: number;
}

export interface AuthLoginResult {
  token: string;
  access_token?: string;
  user: AuthUser;
}

export type TaskStatus =
  | 'queued'
  | 'running'
  | 'segmented'
  | 'pending_review'
  | 'completed'
  | 'cancelled'
  | 'failed';

export type TaskRetryMode = 'resume' | 'restart';

export interface TaskCheckpointItem {
  index: number;
  label?: string;
  asset_id?: string;
  url?: string;
  status?: string;
  media_type?: 'image' | 'video' | 'audio' | string;
  duration_sec?: number;
}

export interface TaskCheckpointSummary {
  completed_count?: number;
  total_count?: number;
  unit?: string;
  can_resume?: boolean;
  can_restart?: boolean;
  interrupted?: boolean;
  interrupted_reason?: string;
  recoverable_fault?: boolean;
  auto_resume_pending?: boolean;
  auto_resume_attempts?: number;
  items?: TaskCheckpointItem[];
}

export interface TaskSegment {
  index: number;
  status: TaskStatus;
  progress?: number;
  message?: string;
}

export interface TaskRecord {
  id: string;
  task_id?: string;
  module: string;
  sub_mode?: string;
  engine?: string;
  title?: string;
  status: TaskStatus;
  progress: number;
  seg_idx?: number;
  seg_total?: number;
  stage?: string;
  message?: string;
  error_message?: string;
  output_asset_id?: string;
  output_url?: string;
  segments?: TaskSegment[];
  checkpoint?: TaskCheckpointSummary;
  params_snapshot?: Record<string, unknown>;
  result_payload?: Record<string, unknown>;
  started_at?: string | null;
  finished_at?: string | null;
  active_started_at?: string | null;
  active_duration_ms?: number;
  generation_duration_ms?: number;
  created_at?: string;
  updated_at?: string;
}

export type SseEventType =
  | 'task.created'
  | 'task.progress'
  | 'task.completed'
  | 'task.failed'
  | 'task.cancelled'
  | 'points.updated'
  | 'system.telemetry'
  | 'chat.delta'
  | 'kf.message';

export interface TaskProgressEvent {
  task_id: string;
  module: string;
  status: TaskStatus;
  progress: number;
  seg_idx?: number;
  seg_total?: number;
  stage?: string;
  message?: string;
  error_message?: string;
  output_asset_id?: string;
  output_url?: string;
  checkpoint?: TaskCheckpointSummary;
  result_payload?: Record<string, unknown>;
  started_at?: string | null;
  finished_at?: string | null;
  active_started_at?: string | null;
  active_duration_ms?: number;
  generation_duration_ms?: number;
  updated_at?: string;
}

export interface MediaAsset {
  id: string;
  filename: string;
  category: string;
  mime_type: string;
  size: number;
  width?: number;
  height?: number;
  duration?: number;
  url?: string;
  thumbnail_url?: string;
  started_at?: string | null;
  finished_at?: string | null;
  generation_duration_ms?: number | null;
  created_at?: string;
}

export interface UploadInitResponse {
  upload_id: string;
  chunk_size: number;
  total_chunks: number;
  uploaded_chunks: number[];
}

export interface MentionOption {
  id: string;
  type: 'character' | 'asset' | 'motion' | 'voice';
  label: string;
  subtitle?: string;
  thumbnail_url?: string;
}
