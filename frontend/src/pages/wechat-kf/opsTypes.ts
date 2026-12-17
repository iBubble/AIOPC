/** 短视频运营与个人微信绑定领域类型 */

export type ShortOpsSubTabId = 'studio' | 'accounts' | 'templates' | 'tasks';
export type SocialPlatform = 'douyin' | 'wechat_channels';
export type SocialAccountStatus = 'connected' | 'expired' | 'manual_only';
export type AudioMixMode = 'keep_original' | 'duck_original' | 'replace_original';
export type PublishTaskStatus =
  | 'queued' | 'rendering' | 'scheduled' | 'publishing'
  | 'published' | 'manual_export' | 'ready_to_publish' | 'failed';

export interface SocialAccount {
  id: string;
  platform: SocialPlatform;
  account_name: string;
  open_id: string;
  client_key?: string;
  has_token?: boolean;
  scopes?: string[];
  status: SocialAccountStatus;
  token_expires_at?: string;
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
}
