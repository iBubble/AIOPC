export type GridStoryboardCount = 6 | 9 | 18 | 25;

export interface GridBoardLayoutSpec {
  count: GridStoryboardCount;
  rows: number;
  cols: number;
  seconds: number;
  longShots: number[];
}

export const GRID_BOARD_META_MAP: Record<GridStoryboardCount, GridBoardLayoutSpec> = {
  6: { count: 6, rows: 2, cols: 3, seconds: 10, longShots: [1, 2, 4, 6] },
  9: { count: 9, rows: 3, cols: 3, seconds: 15, longShots: [1, 2, 4, 6, 7, 9] },
  18: { count: 18, rows: 3, cols: 6, seconds: 20, longShots: [3, 4] },
  25: { count: 25, rows: 5, cols: 5, seconds: 30, longShots: [1, 6, 11, 16, 25] },
};

export interface GridCharacterBinding {
  ref_index?: number;
  name?: string;
  design?: string;
  prop?: string;
}

export interface GridVisualLock {
  art_style?: string;
  character_design?: string;
  characters?: GridCharacterBinding[];
  primary_scene?: string;
  lighting_palette?: string;
  key_props?: string;
}

export const GRID_ART_STYLE_OPTIONS: { value: string; label: string }[] = [
  { value: '', label: '自动画风（默认电影实拍）' },
  { value: '写实电影实拍摄影质感，35mm自然胶片纹理，真实人体比例与自然光影', label: '写实电影实拍摄影' },
  { value: '统一3D电影级CG写实渲染风格，PBR物理材质与立体光影', label: '3D 电影级写实 CG' },
  { value: '精致日系二次元电影动画质感，统一细腻赛璐璐平涂上色与光影', label: '日系精绘二次元动漫' },
  { value: '东方传统水墨与国风电影美学风格，统一笔触质感与氛围留白', label: '国风东方美学电影' },
  { value: '复古胶片纪实摄影风格，统一胶片颗粒感与自然高光过渡', label: '复古胶片纪实摄影' },
];

export const GRID_SHOT_DURATION_OPTIONS = [1, 2, 3, 4, 5, 6, 8, 10] as const;

export interface GridStoryboardShot {
  index: number;
  asset_id?: string;
  url?: string;
  title: string;
  story_beat?: string;
  shot_size: string;
  camera_movement: string;
  duration_sec: number;
  continuous_with_prev?: boolean;
  has_protagonist?: boolean;
  active_ref_indices?: number[];
  scene_zone?: string;
  visual_prompt: string;
  motion_prompt: string;
}

export interface GridStoryboardSheetItem {
  id: string;
  filename: string;
  url: string;
  thumbnail_url: string;
  width: number;
  height: number;
  source_tag?: string;
  started_at?: string | null;
  finished_at?: string | null;
  generation_duration_ms?: number | null;
  created_at?: string;
  updated_at?: number;
  is_storyboard_sheet: boolean;
  grid_count: GridStoryboardCount | number;
  cols?: number;
  rows?: number;
  aspect_ratio: string;
  title: string;
  story_prompt: string;
  style_bible?: string;
  art_style?: string;
  visual_lock?: GridVisualLock;
  reference_asset_ids?: string[];
  consistency_anchor?: boolean;
  layout_mode?: 'seamless' | 'annotated' | string;
  recommended_duration_sec?: number;
  shots_count?: number;
  shots: GridStoryboardShot[];
}

export interface GridStoryboardIncomingSeed {
  title?: string;
  storyPrompt?: string;
  aspectRatio?: string;
  styleBible?: string;
  shots?: Partial<GridStoryboardShot>[];
}

export interface GridRefSlot {
  id: string;
  assetId: string;
  name: string;
  previewUrl: string;
  uploading?: boolean;
}
