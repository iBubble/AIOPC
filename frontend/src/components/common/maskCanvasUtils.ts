import { getAuthToken } from '@/lib/api';

export interface NormalizedRegion {
  x: number;
  y: number;
  width: number;
  height: number;
}

export interface BrushPoint {
  x: number; // 归一化坐标 [0, 1]
  y: number;
}

export type MaskAction =
  | { type: 'brush'; points: BrushPoint[]; radiusRatio: number }
  | { type: 'rect'; region: NormalizedRegion };

/** 夹紧数值到 [0, 1] 区间 */
export function clamp01(v: number): number {
  return Math.max(0, Math.min(1, Number.isFinite(v) ? v : 0));
}

/** 根据两点计算归一化矩形选区 */
export function normalizeRect(a: BrushPoint, b: BrushPoint): NormalizedRegion | null {
  const x0 = clamp01(Math.min(a.x, b.x));
  const y0 = clamp01(Math.min(a.y, b.y));
  const x1 = clamp01(Math.max(a.x, b.x));
  const y1 = clamp01(Math.max(a.y, b.y));
  const width = x1 - x0;
  const height = y1 - y0;
  if (width < 0.005 || height < 0.005) return null;
  return { x: x0, y: y0, width, height };
}

/** 汇总所有画笔路径与矩形框选的最小外接归一化区域 region{x,y,width,height} */
export function computeCombinedRegion(actions: MaskAction[]): NormalizedRegion | null {
  if (actions.length === 0) return null;
  let minX = 1;
  let minY = 1;
  let maxX = 0;
  let maxY = 0;
  let hasAny = false;
  for (const act of actions) {
    if (act.type === 'rect') {
      const r = act.region;
      if (r.width <= 0 || r.height <= 0) continue;
      minX = Math.min(minX, r.x);
      minY = Math.min(minY, r.y);
      maxX = Math.max(maxX, r.x + r.width);
      maxY = Math.max(maxY, r.y + r.height);
      hasAny = true;
    } else if (act.points.length > 0) {
      const pad = Math.max(0.005, act.radiusRatio);
      for (const pt of act.points) {
        minX = Math.min(minX, pt.x - pad);
        minY = Math.min(minY, pt.y - pad);
        maxX = Math.max(maxX, pt.x + pad);
        maxY = Math.max(maxY, pt.y + pad);
        hasAny = true;
      }
    }
  }
  if (!hasAny) return null;
  const x = clamp01(minX);
  const y = clamp01(minY);
  const width = Math.max(0.01, Math.min(1 - x, clamp01(maxX) - x));
  const height = Math.max(0.01, Math.min(1 - y, clamp01(maxY) - y));
  return { x, y, width, height };
}

/** 携带 Bearer Token 加载图像为 ImageBitmap（避免跨域/鉴权导致的 Canvas 污染） */
export async function loadSecureImageBitmap(imageUrl: string): Promise<{ bitmap: ImageBitmap; blob: Blob }> {
  const url = imageUrl.trim();
  if (!url) throw new Error('缺少待编辑图片地址');
  if (url.startsWith('data:') || url.startsWith('blob:')) {
    const resp = await fetch(url);
    const blob = await resp.blob();
    const bitmap = await createImageBitmap(blob);
    return { bitmap, blob };
  }
  const headers = new Headers();
  const token = getAuthToken();
  if (token && url.startsWith('/')) {
    headers.set('Authorization', `Bearer ${token}`);
  }
  const resp = await fetch(url, { headers, credentials: 'same-origin' });
  if (!resp.ok) {
    throw new Error(`加载原图失败（HTTP ${resp.status}）`);
  }
  const blob = await resp.blob();
  const bitmap = await createImageBitmap(blob);
  return { bitmap, blob };
}

/** 在指定 Canvas 2D 上绘制 Mask 笔画与框选形状 */
export function paintMaskActions(
  ctx: CanvasRenderingContext2D,
  w: number,
  h: number,
  actions: MaskAction[],
  color: string,
  rectMode: 'fill' | 'stroke',
): void {
  const shortSide = Math.max(1, Math.min(w, h));
  for (const act of actions) {
    if (act.type === 'rect') {
      const rx = Math.round(act.region.x * w);
      const ry = Math.round(act.region.y * h);
      const rw = Math.max(1, Math.round(act.region.width * w));
      const rh = Math.max(1, Math.round(act.region.height * h));
      if (rectMode === 'fill') {
        ctx.fillStyle = color;
        ctx.fillRect(rx, ry, rw, rh);
      } else {
        ctx.strokeStyle = color;
        ctx.lineWidth = Math.max(2, Math.round(shortSide / 180));
        ctx.strokeRect(rx, ry, rw, rh);
      }
      continue;
    }
    if (act.points.length === 0) continue;
    const radiusPx = Math.max(2, act.radiusRatio * shortSide);
    ctx.fillStyle = color;
    ctx.strokeStyle = color;
    ctx.lineCap = 'round';
    ctx.lineJoin = 'round';
    ctx.lineWidth = radiusPx * 2;
    if (act.points.length === 1) {
      ctx.beginPath();
      ctx.arc(act.points[0].x * w, act.points[0].y * h, radiusPx, 0, Math.PI * 2);
      ctx.fill();
    } else {
      ctx.beginPath();
      ctx.moveTo(act.points[0].x * w, act.points[0].y * h);
      for (let i = 1; i < act.points.length; i += 1) {
        ctx.lineTo(act.points[i].x * w, act.points[i].y * h);
      }
      ctx.stroke();
    }
  }
}

/**
 * 导出与原图完全同尺寸的 PNG Alpha 遮罩图：
 * 待重绘涂抹/框选区域为不透明白色 (alpha=255)，其余保留区域为透明 (alpha=0)，
 * 与后端 validateImageEditMask 与 media-worker inpaint-prepare/composite 100% 对齐。
 */
export function exportSameSizeMaskPng(width: number, height: number, actions: MaskAction[]): string {
  const canvas = document.createElement('canvas');
  canvas.width = Math.min(8192, Math.max(1, width));
  canvas.height = Math.min(8192, Math.max(1, height));
  const ctx = canvas.getContext('2d');
  if (!ctx) throw new Error('浏览器不支持 2D Canvas 上下文');
  ctx.clearRect(0, 0, canvas.width, canvas.height);
  paintMaskActions(ctx, canvas.width, canvas.height, actions, '#ffffff', 'fill');
  return canvas.toDataURL('image/png');
}

/** 导出原图与红框/涂抹高亮标注图（<= 1280px JPEG，供 AI 诊断请求使用） */
export function exportDiagnosticImages(
  bitmap: ImageBitmap,
  actions: MaskAction[],
): { origDataUrl: string; annotatedDataUrl: string } {
  const scale = Math.min(1, 1280 / Math.max(bitmap.width, bitmap.height));
  const w = Math.max(1, Math.round(bitmap.width * scale));
  const h = Math.max(1, Math.round(bitmap.height * scale));
  const c = document.createElement('canvas');
  c.width = w;
  c.height = h;
  const ctx = c.getContext('2d');
  if (!ctx) throw new Error('无法创建诊断画布');
  ctx.drawImage(bitmap, 0, 0, w, h);
  const origDataUrl = c.toDataURL('image/jpeg', 0.9);
  if (actions.length > 0) {
    paintMaskActions(ctx, w, h, actions, 'rgba(255, 32, 32, 0.34)', 'fill');
    paintMaskActions(ctx, w, h, actions, '#ff2020', 'stroke');
    const combined = computeCombinedRegion(actions);
    if (combined) {
      ctx.strokeStyle = '#ff2020';
      ctx.lineWidth = Math.max(2, Math.round(Math.min(w, h) / 160));
      ctx.strokeRect(
        Math.round(combined.x * w),
        Math.round(combined.y * h),
        Math.max(2, Math.round(combined.width * w)),
        Math.max(2, Math.round(combined.height * h)),
      );
    }
  }
  const annotatedDataUrl = c.toDataURL('image/jpeg', 0.9);
  return { origDataUrl, annotatedDataUrl };
}

/** 将图像 URL 缩放导出为 <= maxSide 的 JPEG DataURL（供 AI 复审前后对比使用） */
export async function exportReviewJpegDataUrl(imageUrl: string, maxSide = 768): Promise<string> {
  const { bitmap } = await loadSecureImageBitmap(imageUrl);
  try {
    const scale = Math.min(1, maxSide / Math.max(bitmap.width, bitmap.height));
    const w = Math.max(1, Math.round(bitmap.width * scale));
    const h = Math.max(1, Math.round(bitmap.height * scale));
    const c = document.createElement('canvas');
    c.width = w;
    c.height = h;
    const ctx = c.getContext('2d');
    if (!ctx) throw new Error('无法创建复审画布');
    ctx.drawImage(bitmap, 0, 0, w, h);
    return c.toDataURL('image/jpeg', 0.9);
  } finally {
    bitmap.close();
  }
}

/** 将非 PNG 或任意图片 Blob/Bitmap 转为完整原尺寸 PNG DataURL（当后端无 asset_id 时兜底用） */
export function bitmapToPngDataUrl(bitmap: ImageBitmap): string {
  const c = document.createElement('canvas');
  c.width = Math.min(8192, Math.max(1, bitmap.width));
  c.height = Math.min(8192, Math.max(1, bitmap.height));
  const ctx = c.getContext('2d');
  if (!ctx) throw new Error('无法创建原图画布');
  ctx.drawImage(bitmap, 0, 0, c.width, c.height);
  return c.toDataURL('image/png');
}

