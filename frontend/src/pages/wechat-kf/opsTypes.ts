/** 短视频运营与个人微信绑定领域类型 */

export type ShortOpsSubTabId = 'studio' | 'accounts' | 'templates' | 'tasks';
export type SocialPlatform = 'douyin' | 'wechat_channels';
export type SocialAccountStatus = 'connected' | 'expired' | 'reauthorization_required' | 'manual_only' | string;
export type AudioMixMode = 'keep_original' | 'duck_original' | 'replace_original';
export type PublishTaskStatus =
  | 'queued' | 'rendering' | 'scheduled' | 'publishing'
  | 'submitted_for_review' | 'published' | 'manual_export' | 'ready_to_publish' | 'failed';

export interface SocialAccount {
  id: string;
  platform: SocialPlatform;
  account_name: string;
  open_id: string;
  external_id_masked?: string;
  client_key?: string;
  has_token?: boolean;
  has_refresh_token?: boolean;
  scopes?: string[];
  oauth_scope?: string;
  auth_status?: SocialAccountStatus;
  status: SocialAccountStatus;
  token_expires_at?: string;
  refresh_expires_at?: string;
  capability?: 'official_publish' | 'permission_required' | 'manual_export' | string;
  publish_authorized?: boolean;
  official_publish?: boolean;
  meta?: Record<string, unknown>;
}

export interface OpsTemplate {
  id: string;
  code?: string;
  name: string;
  aspect_ratio: string;
  target_fps?: number;
  base_preset?: string;
  badge?: string;
  category?: string;
  preview_image?: string;
  preview_url?: string;
  description: string;
  highlights?: string[];
}

export interface PublishAccountDelivery {
  account_id?: string;
  accountId?: string;
  account_name?: string;
  accountName?: string;
  platform?: SocialPlatform | string;
  status?: PublishTaskStatus | string;
  remote_item_id?: string;
  error?: string;
  error_message?: string;
}

export interface PublishTask {
  id: string;
  account_id?: string;
  account_name?: string;
  platform: SocialPlatform;
  title: string;
  tags: string[];
  source_asset_id?: string;
  rendered_asset_id?: string;
  video_asset_id?: string;
  video_url?: string;
  template_id: string;
  audio_mix_mode: AudioMixMode;
  schedule_at?: string;
  status: PublishTaskStatus;
  remote_item_id?: string;
  package_asset_id?: string;
  package_download_url?: string;
  error_message?: string;
  source_content_sha256?: string;
  deliveries?: PublishAccountDelivery[];
  results?: PublishAccountDelivery[];
  targets?: PublishAccountDelivery[];
  meta?: Record<string, unknown>;
  created_at?: string;
}

export interface WechatBindQrData {
  state: string;
  configured?: boolean;
  appid?: string;
  redirect_uri?: string;
  qr_url?: string;
  expires_in?: number;
  hint?: string;
  bound?: boolean;
  wechat_nickname?: string;
  wechat_openid?: string;
  avatar_url?: string;
}
