import type { TaskRecord } from '@/types/api';

export type ImageGenTab = 'smart-image' | 'ecommerce';

export type ImageChannelId = 'z_image_turbo' | 'qwen_image_edit';

export type AspectRatioId = '1:1' | '3:4' | '4:3' | '9:16' | '16:9' | '21:9';

export interface LoraItem {
  id: string;
  name: string;
  display_name: string;
  engine: string;
  target: string;
  category: string;
  default_scale: number;
  min_scale: number;
  max_scale: number;
  recommended_steps?: number;
  description_zh?: string;
  trigger_prompts?: string[];
  verified?: boolean;
}

export interface RefImageSlot {
  id: string;
  assetId: string;
  name: string;
  previewUrl: string;
  uploading?: boolean;
  progress?: number;
  source?: 'upload' | 'character' | 'library';
}

export interface SmartImageParams {
  prompt: string;
  negativePrompt: string;
  channel: ImageChannelId;
  aspectRatio: AspectRatioId;
  count: number;
  loraId: string;
  loraScale: number;
  refImages: RefImageSlot[];
  craftItemIds?: string[];
}

export interface GeneratedImageItem {
  id: string;
  taskId: string;
  assetId?: string;
  assetIndex: number;
  batchTotal?: number;
  url: string;
  thumbnailUrl?: string;
  prompt: string;
  negativePrompt?: string;
  channel: ImageChannelId;
  aspectRatio: AspectRatioId;
  count?: number;
  width?: number;
  height?: number;
  loraId?: string;
  loraScale?: number;
  referenceAssetIds?: string[];
  mentions?: Array<{ type: string; id: string; label: string }>;
  startedAt?: string | null;
  finishedAt?: string | null;
  generationDurationMs?: number | null;
  createdAt: string;
  task?: TaskRecord;
}

export interface IncomingRefAsset {
  id: string;
  name: string;
  imageUrl?: string;
  type?: 'character' | 'asset';
  prompt?: string;
}

export type EcommerceTierId = 'v3_lite' | 'v2_standard' | 'v1_flagship';

export interface EcommerceTemplate {
  id: string;
  name: string;
  badge: string;
  ratio: string;
  desc: string;
}

export interface EcommerceSlotItem {
  id?: string;
  index?: number;
  category: 'main' | 'detail' | 'buyer_show' | 'long_poster' | 'social_long';
  title: string;
  status: 'queued' | 'running' | 'completed' | 'failed';
  asset_url?: string;
  image_url?: string;
  asset_id?: string;
  started_at?: string | null;
  finished_at?: string | null;
  generation_duration_ms?: number | null;
  error?: string;
  error_message?: string;
}

export interface EcommerceProject {
  id: string;
  product_name: string;
  platform_template: string;
  delivery_tier: EcommerceTierId;
  master_asset_id?: string;
  master_image_url?: string;
  status: string;
  core_selling_points?: string;
  target_audience?: string;
  style_notes?: string;
  copy_intro?: string;
  copy_detail?: string;
  copy_specs?: string;
  slots: EcommerceSlotItem[];
  started_at?: string | null;
  finished_at?: string | null;
  active_duration_ms?: number;
  generation_duration_ms?: number | null;
  created_at?: string;
  updated_at?: string;
}

export interface CharacterBrief {
  id: string;
  name: string;
  kind?: string;
  category?: string;
  view_angle?: string;
  image_url?: string;
  image_path?: string;
  prompt_zh?: string;
}
