export type H3ModeValue = 't2va' | 'i2va' | 'fl2va' | 'l2va' | 'ref2va';

export type DirectorTabKey = 'director-desk' | 'templates' | 'works' | 'method';

export interface DirectorAdProfile {
  id: string;
  title: string;
  category: string;
  summary: string;
  beatStrategy: string;
  shotLanguage: string;
  cameraLanguage: string;
  soundEdit: string;
  claimPolicy: string;
  sourceIds?: string[];
  legacyIds?: string[];
}

export interface DirectorProductionTemplate {
  id: string;
  title: string;
  category: string;
  defaultCreativeProfileId?: string;
  purpose: string;
  summary: string;
  tags: string[];
  defaultSpec: {
    totalDuration: number;
    segmentDuration: number;
    aspectRatio: string;
    mode: H3ModeValue;
  };
  directingStrategy: string;
  requiredInputs: string[];
  masterPrompt: string;
  qualityChecks: string[];
}

export interface DirectorShot {
  id?: string;
  start_s?: number;
  end_s?: number;
  startS?: number;
  endS?: number;
  start_ms?: number;
  end_ms?: number;
  startMs?: number;
  endMs?: number;
  durationMs?: number;
  start_timecode?: string;
  end_timecode?: string;
  startTimecode?: string;
  endTimecode?: string;
  narrative_purpose?: string;
  narrativePurpose?: string;
  composition?: string;
  camera?: string;
  action?: string;
  audio?: string;
  entryState?: string;
  exitState?: string;
}

export interface DirectorSegment {
  index?: number;
  id?: string;
  purpose?: string;
  time_range?: string;
  editRange?: string;
  duration_s?: number;
  duration?: number;
  shot_size?: string;
  camera_movement?: string;
  action?: string;
  dialogue?: string;
  audio_bgm?: string;
  audio_edit?: string;
  audioEdit?: string;
  entry_state?: string;
  entryState?: string;
  start_state?: string;
  exit_state?: string;
  exitState?: string;
  end_state?: string;
  hero_frame_prompt?: string;
  keyframePrompt?: string;
  video_prompt?: string;
  videoPrompt?: string;
  negative_constraints?: string[];
  negativePrompt?: string;
  retry_instruction?: string;
  prompt_zh?: string;
  prompt_en?: string;
  mode?: string;
  shots?: DirectorShot[];
}

export interface DirectorSourceLedgerItem {
  id: string;
  role: string;
  origin: string;
  status: string;
  allowed_use?: string;
  allowedUse?: string;
  risk?: string;
}

export interface DirectorSegmentValidation {
  segment_id: string;
  index: number;
  duration_s: number;
  shot_count: number;
  timeline_valid: boolean;
  offset_corrected: boolean;
  h3_valid: boolean;
  h3_repaired: boolean;
  errors?: string[];
}

export interface DirectorValidationReport {
  valid: boolean;
  model_used?: string;
  creative_strategy_id?: string;
  production_template_id?: string;
  expected_segments: number;
  actual_segments: number;
  actual_story_beats: number;
  story_beats_matched: boolean;
  timeline_normalized: boolean;
  offset_corrected_segments?: string[];
  shot_coverage_ok: boolean;
  h3_validated: boolean;
  h3_repaired: boolean;
  repair_attempted: boolean;
  repair_succeeded: boolean;
  truncation_retried: boolean;
  max_tokens_used?: number;
  segment_reports?: DirectorSegmentValidation[];
  errors?: string[];
  warnings?: string[];
  quality_checks?: string[];
}

export interface AssetBible {
  characters?: string | string[];
  scenes?: string | string[];
  locations?: string | string[];
  props?: string | string[];
  lighting?: string | string[];
  visual?: string | string[];
  sound_rules?: string | string[];
  sound?: string | string[];
}

export interface DirectorBriefInfo {
  communication_goal?: string;
  communicationGoal?: string;
  audience_response?: string;
  audienceResponse?: string;
  genre_contract?: string;
  genreContract?: string;
  point_of_view?: string;
  pointOfView?: string;
  emotional_curve?: string;
  emotionalCurve?: string;
  delivery_boundary?: string;
  deliveryBoundary?: string;
}

export interface StoryBeatItem {
  segment_id?: string;
  segmentId?: string;
  start_s?: number;
  startS?: number;
  end_s?: number;
  endS?: number;
  beat?: string;
  before?: string;
  event?: string;
  change?: string;
  after?: string;
  goal?: string;
}

export interface DirectorScript {
  id: string;
  workspace_id?: string;
  script_kind?: string;
  title: string;
  category?: string;
  production_template?: string;
  creative_strategy?: string;
  total_duration_sec?: number;
  duration_s?: number;
  segment_duration_sec?: number;
  segment_duration_s?: number;
  aspect_ratio: string;
  h3_mode: string;
  hook_strategy?: string;
  creative_thesis?: string;
  assumptions?: string[];
  director_brief?: DirectorBriefInfo;
  story_beats?: StoryBeatItem[];
  asset_bible?: AssetBible;
  segments: DirectorSegment[];
  continuity_ledger?: string[];
  generation_order?: string[];
  quality_checks?: string[];
  source_ledger?: DirectorSourceLedgerItem[];
  validation_report?: DirectorValidationReport;
  qc?: { status?: string; checks?: string[]; risks?: string[] };
  tags?: string[];
  model_used?: string;
  created_at?: string;
}

export interface TeachingMethodStep {
  step: string;
  title: string;
  deliverable: string;
}

export interface LearningSourceItem {
  sourceId: string;
  lesson: string;
}

export interface DirectorTeachingWork {
  id: string;
  title: string;
  category: string;
  summary: string;
  status?: string;
  cover?: { eyebrow?: string; gradient?: string };
  cover_image?: string;
  eyebrow?: string;
  badge?: string;
  tags?: string[];
  bucket_sec?: number;
  segment_sec?: number;
  segments_count?: number;
  total_sec?: number;
  duration?: string;
  aspect_ratio?: string;
  h3_mode?: string;
  local_split_note?: string;
  spec?: {
    totalDuration?: number;
    segmentDuration?: number;
    aspectRatio?: string;
    model?: string;
    mode?: string;
    audio?: string;
  };
  creativeThesis?: string;
  sourceLedger?: DirectorSourceLedgerItem[];
  method?: TeachingMethodStep[];
  customizationTips?: string[];
  learningSources?: LearningSourceItem[];
  assetBible?: AssetBible;
  segments: DirectorSegment[];
  generationOrder?: string[];
  qc?: string[];
  teaching_sections?: {
    learned?: {
      creative_thesis?: string;
      method?: TeachingMethodStep[];
      learning_sources?: LearningSourceItem[];
      qc?: string[];
    };
    adapt_guide?: string[];
    sources?: DirectorSourceLedgerItem[];
    generation_order?: string[];
    segment_packs?: DirectorSegment[];
  };
}

export interface ResearchSourceItem {
  id: string;
  title: string;
  name?: string;
  url?: string;
  license?: string;
  status?: string;
  resourceType?: string;
  type?: string;
  featuredInTemplates?: boolean;
  studiedPattern?: string;
  application?: string;
  boundary?: string;
  desc?: string;
}

export interface DirectorCatalogData {
  principles: string[];
  adProfiles: DirectorAdProfile[];
  productionTemplates: DirectorProductionTemplate[];
  referenceTemplates: DirectorTeachingWork[];
  scripts: DirectorScript[];
  works: DirectorTeachingWork[];
  researchSources: ResearchSourceItem[];
  writingMethod: string;
  localDirectorNote: string;
}

export interface SegmentKeyframeState {
  assetId?: string;
  imageUrl: string;
  prompt: string;
  generating?: boolean;
  error?: string;
  review?: {
    decision: 'pass' | 'fail' | 'uncertain';
    reason: string;
  } | null;
}

