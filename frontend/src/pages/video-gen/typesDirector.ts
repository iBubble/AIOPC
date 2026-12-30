import type { UploadedMediaSlot } from './types';

export type DirectorMode = 't2v' | 'i2v' | 'fl2v' | 'v2v' | 'rv2v' | 'r2v';

export type DirectorWorkflowId =
  | 'DIRECTOR_TESTED8'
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
  soundMode: 'generate' | 'original' | 'mute';
  contextFrames: 5 | 22 | 39 | 56;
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
  first_frame_asset_id?: string;
  first_frame_url?: string;
  reference_asset_ids?: string[];
  referenceAssets?: UploadedMediaSlot[];
}

export interface IncomingDirectorPayload {
  tab?: 'smart-video' | 'director-console';
  title?: string;
  aspectRatio?: string;
  aspect_ratio?: string;
  mode?: DirectorMode;
  h3Mode?: string;
  workflowId?: DirectorWorkflowId;
  segments?: IncomingSegmentLike[];
  directorPayload?: {
    title?: string;
    aspectRatio?: string;
    h3Mode?: string;
    mode?: DirectorMode;
    workflowId?: DirectorWorkflowId;
    assetBible?: string[];
    segments?: IncomingSegmentLike[];
  };
  directorPack?: {
    id?: string;
    name?: string;
    workflow_id?: DirectorWorkflowId;
    common_params?: { mode?: DirectorMode; aspect_ratio?: string };
    segments?: IncomingSegmentLike[];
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
    title?: string;
    prompt_zh?: string;
    prompt_en?: string;
    modality?: string;
    recommended_lora?: string | { name?: string; scale?: number };
  };
  openGridAssetId?: string;
  gridFrames?: {
    firstFrame: { assetId: string; name: string; url: string };
    lastFrame?: { assetId: string; name: string; url: string };
    prompt?: string;
    aspectRatio?: string;
  };
}
