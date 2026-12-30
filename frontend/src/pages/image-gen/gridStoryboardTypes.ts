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

export interface GridStoryboardShot {
  index: number;
  asset_id?: string;
  url?: string;
  title: string;
  story_beat?: string;
  shot_size: string;
  camera_movement: string;
  duration_sec: number;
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
  created_at?: string;
  updated_at?: number;
  is_storyboard_sheet: boolean;
  grid_count: GridStoryboardCount | number;
  aspect_ratio: string;
  title: string;
  story_prompt: string;
  style_bible?: string;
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
