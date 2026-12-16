export type OrbitSteps = 4 | 8 | 28;
export type OrbitResolution = '512x512' | '768x768';
export type OrbitDirection = 'clockwise' | 'counterclockwise';
export type OrbitSpeed = 'slow' | 'medium' | 'fast';
export type OrbitLighting = 'studio_white' | 'warm_gray' | 'obsidian_luxury' | 'soft_daylight';

export interface Product360FormState {
  assetId: string;
  previewUrl: string;
  filename: string;
  naturalWidth: number;
  naturalHeight: number;
  subjectDesc: string;
  lighting: OrbitLighting;
  steps: OrbitSteps;
  resolution: OrbitResolution;
  direction: OrbitDirection;
  speed: OrbitSpeed;
}
