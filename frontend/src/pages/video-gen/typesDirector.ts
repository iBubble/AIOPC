import type { GridStoryboardIncomingSeed } from '../image-gen/gridStoryboardTypes';
import type { UploadedMediaSlot } from './types';

export type DirectorMode = 't2v' | 'i2v' | 'fl2v' | 'v2v' | 'rv2v' | 'r2v';

export type DirectorWorkflowId =
  | 'DIRECTOR_TESTED8'
  | 'DIRECTOR_CINEMA_16'
  | 'DIRECTOR_CINEMA_21'
  | 'TURBO_8'
  | 'VIDEO_REPLICA'
  | 'V8_STREAM_1080P'
  | 'DIRECTOR_COOPERATIVE8';

export interface DirectorSegment {
  id: string;
  enabled: boolean;
  durationSec: number;
  prompt: string;
  negativePrompt?: string;
  shotSize: string;
  cameraMovement: string;
  chainLastFrame?: boolean;
  referenceAssets?: UploadedMediaSlot[];
  seed?: string;
}

export interface DirectorEnhancements {
  selfLift: boolean;
  semanticBridge: boolean;
  semanticBridgeStrength: number;
  faceRefine: boolean;
  livePreview: boolean;
  cleanVram: boolean;
  runSelectEnabled: boolean;
  audioSync: boolean;
  antiCrop: boolean;
  /** V3 动态尾片惯性接力（实验开关，默认关闭，待 V3 A/B 实测后统一决定） */
  tailClipInertia?: boolean;
}

export interface DirectorAdvancedParams {
  shortEdge: number;
  fps: number;
  cfg: number;
  steps: number;
  samplerMode: string;
  scheduler: string;
  flowShift: number;
  audioFlowShift: number;
  soundMode: 'ambient' | 'generate' | 'original' | 'mute';
  antiLiquify: 'off' | 'balanced' | 'max';
  contextFrames: 5 | 22 | 39 | 56;
  referenceFitMode: 'auto' | 'outpaint' | 'smart_crop' | 'none';
  seed: string;
}

export interface CommonAssetsState {
  enabled: boolean;
  commonPrompt: string;
  negativePrompt: string;
  images: UploadedMediaSlot[];
  videos: UploadedMediaSlot[];
  audios: UploadedMediaSlot[];
}

export interface CompletedSegmentMedia {
  index: number;
  assetId: string;
  url: string;
  durationSec?: number;
}

export interface IncomingSegmentLike {
  id?: string;
  asset_id?: string;
  duration?: number;
  duration_s?: number;
  duration_sec?: number;
  durationSec?: number;
  prompt?: string;
  prompt_zh?: string;
  promptZh?: string;
  prompt_en?: string;
  negative_prompt?: string;
  shot_size?: string;
  camera?: string;
  camera_movement?: string;
  enabled?: boolean;
  chain_last_frame?: boolean;
  first_frame_asset_id?: string;
  first_frame_url?: string;
  reference_asset_ids?: string[];
  reference_assets?: Array<{ asset_id?: string; id?: string; name?: string; url?: string }>;
  referenceAssets?: UploadedMediaSlot[];
}

export interface DirectorPackAssetRef {
  kind?: string;
  asset_id?: string;
  id?: string;
  name?: string;
  scope?: string;
  segment_index?: number;
  url?: string;
}

export interface IncomingDirectorPayload {
  tab?: 'smart-video' | 'grid-storyboard' | 'director-console';
  gridStoryboardSeed?: GridStoryboardIncomingSeed;
  title?: string;
  brief?: string;
  aspectRatio?: string;
  aspect_ratio?: string;
  mode?: DirectorMode;
  h3Mode?: string;
  soundMode?: 'ambient' | 'generate' | 'original' | 'mute';
  workflowId?: DirectorWorkflowId;
  segments?: IncomingSegmentLike[];
  refAsset?: {
    id: string;
    name: string;
    imageUrl?: string;
    type?: 'character' | 'asset';
    prompt?: string;
  };
  directorPayload?: {
    title?: string;
    aspectRatio?: string;
    h3Mode?: string;
    mode?: DirectorMode;
    soundMode?: 'ambient' | 'generate' | 'original' | 'mute';
    workflowId?: DirectorWorkflowId;
    commonPrompt?: string;
    negativePrompt?: string;
    assetBible?: string[];
    segments?: IncomingSegmentLike[];
  };
  directorPack?: {
    id?: string;
    name?: string;
    workflow_id?: DirectorWorkflowId;
    common_params?: Record<string, unknown> & {
      mode?: DirectorMode;
      aspect_ratio?: string;
      common_enabled?: boolean;
      common_prompt?: string;
      negative_prompt?: string;
      image_asset_ids?: string[];
      video_asset_ids?: string[];
      audio_asset_ids?: string[];
      enhancements?: Partial<DirectorEnhancements>;
      advanced?: Partial<DirectorAdvancedParams>;
      tail_clip_inertia?: boolean;
    };
    segments?: IncomingSegmentLike[];
    asset_refs?: Array<string | DirectorPackAssetRef>;
  };
  fromDramaProject?: {
    id?: string;
    title?: string;
    target_segment_sec?: number;
    storyboard?: Array<{
      shot_no?: number;
      start_sec?: number;
      end_sec?: number;
      shot_size?: string;
      camera_movement?: string;
      visual_desc?: string;
      h3_prompt?: string;
    }>;
  };
  masterPrompt?: {
    id?: string;
    domain?: string;
    title?: string;
    prompt_zh?: string;
    prompt_en?: string;
    negative_prompt?: string;
    modality?: string;
    recommended_lora?: string | { name?: string; scale?: number };
  };
  craftItem?: {
    id?: string;
    domain?: string;
    title?: string;
    prompt_zh?: string;
    prompt_en?: string;
    negative_prompt?: string;
  };
  openGridAssetId?: string;
  gridFrames?: {
    firstFrame: { assetId: string; name: string; url: string };
    lastFrame?: { assetId: string; name: string; url: string };
    prompt?: string;
    aspectRatio?: string;
  };
}
