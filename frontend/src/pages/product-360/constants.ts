import type { OrbitDirection, OrbitLighting, OrbitResolution, OrbitSpeed, OrbitSteps } from './types';

export const ORBIT_LIGHTING_OPTIONS: { id: OrbitLighting; label: string; desc: string }[] = [
  { id: 'studio_white', label: '纯白商拍棚光', desc: '无影柔光箱，适合电商白底主图视频' },
  { id: 'warm_gray', label: '高级暖灰渐变', desc: '极简轻奢质感，突出金属与玻璃高光' },
  { id: 'obsidian_luxury', label: '黑金轮廓光', desc: '暗调展台轮廓打光，适合腕表/数码' },
  { id: 'soft_daylight', label: '自然柔窗漫射', desc: '温和生活氛围，适合美妆/家居摆件' },
];

export const ORBIT_STEP_OPTIONS: { value: OrbitSteps; label: string; badge: string }[] = [
  { value: 4, label: '4 步极速', badge: '快速预览' },
  { value: 8, label: '8 步均衡', badge: '推荐默认' },
  { value: 28, label: '28 步精绘', badge: '高质感终稿' },
];

export const ORBIT_RESOLUTIONS: { value: OrbitResolution; label: string; desc: string }[] = [
  { value: '512x512', label: '512 × 512', desc: '轻量极速流转' },
  { value: '768x768', label: '768 × 768', desc: '高清商业展示' },
];

export const ORBIT_DIRECTIONS: { value: OrbitDirection; label: string }[] = [
  { value: 'clockwise', label: '顺时针 360°' },
  { value: 'counterclockwise', label: '逆时针 360°' },
];

export const ORBIT_SPEEDS: { value: OrbitSpeed; label: string }[] = [
  { value: 'slow', label: '舒缓慢转 (8s)' },
  { value: 'medium', label: '标准匀速 (6s)' },
  { value: 'fast', label: '灵动快转 (5s)' },
];
