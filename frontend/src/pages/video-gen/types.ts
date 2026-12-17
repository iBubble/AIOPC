export type VideoGenTab = 'smart-video' | 'director-console';

export type SmartVideoMode = 't2va' | 'fl2va' | 'ref2va';
export type VideoEngineKind = 'minimax_h3_local' | 'external_video_api';
export type H3StepPreset = 'turbo_4' | 'turbo_8' | 'std_28';

export type DirectorMode = 't2v' | 'i2v' | 'fl2v' | 'v2v' | 'rv2v' | 'r2v';
export type DirectorWorkflowId =
  | 'DIRECTOR_TESTED8'
  | 'TURBO_8'
  | 'VIDEO_REPLICA'
  | 'V8_STREAM_1080P'
  | 'DIRECTOR_COOPERATIVE8';

export interface UploadedMediaSlot {
  id: string;
  assetId: string;
  name: string;
  url: string;
  kind: 'image' | 'video' | 'audio';
  uploading?: boolean;
  progress?: number;
}

export interface VideoLoraOption {
  id: string;
  label: string;
  desc: string;
  defaultScale: number;
  min: number;
  max: number;
}

export interface SmartVideoFormState {
  mode: SmartVideoMode;
  engine: VideoEngineKind;
  externalModel: string;
  stepPreset: H3StepPreset;
  loraId: string;
  loraScale: number;
  aspectRatio: '16:9' | '9:16' | '1:1' | '4:3' | '3:4';
  duration: number;
  fps: number;
  generateSound: boolean;
  prompt: string;
  firstFrame: UploadedMediaSlot | null;
  lastFrame: UploadedMediaSlot | null;
  refImages: UploadedMediaSlot[];
}

export interface LongWriteSegment {
  index: number;
  duration_s: number;
  prompt: string;
  shot_size?: string;
  camera_movement?: string;
}

export interface GridCellItem {
  id: string;
  index: number;
  url: string;
  asset_id?: string;
  selected: boolean;
  editPrompt: string;
  inpaintPrompt?: string;
}

export interface DirectorSegment {
  id: string;
  enabled: boolean;
  durationSec: number;
  prompt: string;
  shotSize: string;
  cameraMovement: string;
}

export interface DirectorEnhancements {
  qualityEnhance: boolean;
  audioSync: boolean;
  deflicker: boolean;
  antiCrop: boolean;
}

export interface CommonAssetsState {
  images: UploadedMediaSlot[];
  videos: UploadedMediaSlot[];
  audios: UploadedMediaSlot[];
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
  shot_size?: string;
  camera?: string;
  camera_movement?: string;
  enabled?: boolean;
}

export interface IncomingDirectorPayload {
  tab?: VideoGenTab;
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
}
