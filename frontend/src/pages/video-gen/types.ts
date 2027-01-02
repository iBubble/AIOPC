export * from './typesDirector';

export type VideoGenTab = 'smart-video' | 'director-console';

export type SmartVideoMode = 'fast_t2v' | 't2va' | 'fl2va' | 'ref2va';
export type H3WriteMode = 't2va' | 'i2va' | 'fl2va' | 'l2va' | 'ref2va';
export type VideoEngineKind = 'minimax_h3_local' | 'external_video_api';
export type H3StepPreset = 'turbo_4' | 'turbo_8' | 'std_28';
export type VideoRefFitMode = 'auto' | 'outpaint' | 'smart_crop' | 'none';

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
  shortEdge: 0 | 512 | 544 | 768;
  loraId: string;
  loraScale: number;
  aspectRatio: '16:9' | '9:16' | '1:1' | '4:3' | '3:4';
  referenceFitMode: VideoRefFitMode;
  duration: number;
  fps: number;
  generateSound: boolean;
  prompt: string;
  firstFrame: UploadedMediaSlot | null;
  lastFrame: UploadedMediaSlot | null;
  refImages: UploadedMediaSlot[];
}

export interface CreativeStrategyOption {
  id: string;
  category: string;
  title: string;
  summary?: string;
}

export interface H3StructuredFields {
  mode?: string;
  mode_label?: string;
  alignment_line?: string;
  integrated_multimodal_description?: string;
  subject_definitions?: string;
  summary?: string;
  retention_analysis?: string;
  detailed_description?: string;
  overall_soundscape?: string;
  non_diegetic_music?: string;
  dialogue_tags?: string[];
}

export interface H3ValidationReport {
  valid?: boolean;
  mode?: string;
  duration_sec?: number;
  shot_count?: number;
  fields_order?: string[];
  repaired?: boolean;
  repair_attempts?: number;
  repair_notes?: string[];
  warnings?: string[];
  errors?: string[];
  dialogue_tag_count?: number;
}

export interface LongWriteSegment {
  index: number;
  duration_s: number;
  prompt: string;
  shot_size?: string;
  camera_movement?: string;
  structured_h3?: H3StructuredFields;
  validation_report?: H3ValidationReport;
}

export type GridQualityPreset = 'cinema_16' | 'cinema_21' | 'cinema_max' | 'pika_fast' | 'turbo_8';

export interface GridCellItem {
  id: string;
  index: number;
  url: string;
  asset_id?: string;
  width?: number;
  height?: number;
  durationSec: number;
  chainPrev: boolean;
  excluded: boolean;
  skipWriting: boolean;
  editPrompt: string;
  visualPrompt?: string;
  shotTitle?: string;
  inpaintPrompt?: string;
  writeError?: string;
  failedWriter?: string | null;
  needsReplacement?: boolean;
  badgeRemoved?: boolean;
  repairOriginal?: { url: string; asset_id?: string } | null;
  repairComplete?: boolean;
}
