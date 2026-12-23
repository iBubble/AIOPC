import { getAuthToken } from '@/lib/api';
import type { TaskRecord } from '@/types/api';
import type { AspectRatioId, GeneratedImageItem, ImageChannelId, LoraItem } from './types';

const VALID_IMAGE_CHANNELS: Set<string> = new Set([
  'z_image_turbo',
  'qwen_image_edit',
  'h3_image_4k',
  'image_std',
  'image_26',
  'image_async',
]);

/** 归一化后端快照中的图片通道标识（如 srvor_local -> z_image_turbo） */
export function normalizeImageChannel(raw: unknown, fallback: ImageChannelId = 'z_image_turbo'): ImageChannelId {
  const val = String(raw ?? '').trim();
  if (!val || val === 'srvor_local' || val === 'Z-Image-Turbo') return 'z_image_turbo';
  if (val === 'Qwen-Image-Edit-2511' || val === 'qwen_edit') return 'qwen_image_edit';
  if (val === 'MiniMax-H3-Image') return 'h3_image_4k';
  return VALID_IMAGE_CHANNELS.has(val) ? (val as ImageChannelId) : fallback;
}

/** 校验指定 LoRA 是否与目标图片通道引擎兼容 */
export function isLoraCompatibleWithChannel(loraId: string, loras: LoraItem[], channel: ImageChannelId): boolean {
  const id = loraId.trim();
  if (!id) return true;
  const lora = loras.find((l) => l.id === id || l.name === id);
  if (channel === 'z_image_turbo') {
    return lora ? lora.target === 't2i' || lora.engine === 'Z-Image-Turbo' : id.startsWith('zit-');
  }
  if (channel === 'qwen_image_edit') {
    return lora ? lora.target === 'i2i' || lora.engine === 'Qwen-Image-Edit-2511' : id.startsWith('qwen');
  }
  if (channel === 'h3_image_4k') {
    return lora ? lora.target === 'image' || lora.engine === 'MiniMax-H3-Image' : id.startsWith('h3img-');
  }
  // 外部商业生图通道不挂载本地 PEFT LoRA
  return false;
}

/** 兼容分页对象 { items } 或直接数组的列表解包 */
export function unwrapList<T>(res: unknown): T[] {
  if (Array.isArray(res)) return res as T[];
  if (res && typeof res === 'object') {
    const obj = res as Record<string, unknown>;
    if (Array.isArray(obj.items)) return obj.items as T[];
    if (Array.isArray(obj.loras)) return obj.loras as T[];
    if (Array.isArray(obj.platforms)) return obj.platforms as T[];
    if (Array.isArray(obj.templates)) return obj.templates as T[];
    if (Array.isArray(obj.projects)) return obj.projects as T[];
    if (Array.isArray(obj.data)) return obj.data as T[];
  }
  return [];
}

/** 从提示词提取 @[type:id|label] 结构化引用列表 */
export function extractMentions(prompt: string): { type: string; id: string; label: string }[] {
  const regex = /@\[(character|asset|motion|voice):([^|\]]+)\|([^\]]+)\]/g;
  const list: { type: string; id: string; label: string }[] = [];
  for (const m of prompt.matchAll(regex)) {
    list.push({ type: m[1], id: m[2], label: m[3] });
  }
  return list;
}

function resolveAssetItemUrl(item: unknown): string {
  if (typeof item === 'string') return item.trim();
  if (!item || typeof item !== 'object') return '';
  const obj = item as Record<string, unknown>;
  const assetId = String(obj.id ?? obj.asset_id ?? '').trim();
  const rawUrl = typeof obj.url === 'string' ? obj.url.trim() : '';
  if (assetId && (!rawUrl || rawUrl.includes('/media/s/'))) {
    return `/api/v1/assets/${encodeURIComponent(assetId)}/download?inline=1`;
  }
  return rawUrl;
}

/** 将已完成图片任务转换为作品画廊项（支持多张输出） */
export function taskToGalleryItems(task: TaskRecord): GeneratedImageItem[] {
  const snap = (task.params_snapshot ?? {}) as Record<string, unknown>;
  const raw = task as unknown as Record<string, unknown>;
  const payload = (raw.result_payload ?? {}) as Record<string, unknown>;

  const urls: string[] = [];
  const assetSources = Array.isArray(payload.assets)
    ? payload.assets
    : Array.isArray(payload.images)
      ? payload.images
      : [];
  assetSources.forEach((it) => {
    const resolved = resolveAssetItemUrl(it);
    if (resolved) urls.push(resolved);
  });
  const topOutputUrl = typeof payload.output_url === 'string' ? payload.output_url.trim() : '';
  const taskOutputUrl = typeof task.output_url === 'string' ? task.output_url.trim() : '';
  if (urls.length === 1 && urls[0].includes('/media/s/') && task.output_asset_id) {
    urls[0] = `/api/v1/assets/${encodeURIComponent(task.output_asset_id)}/download?inline=1`;
  }
  if (urls.length === 0) {
    if (topOutputUrl && !topOutputUrl.includes('/media/s/')) {
      urls.push(topOutputUrl);
    } else if (taskOutputUrl && !taskOutputUrl.includes('/media/s/')) {
      urls.push(taskOutputUrl);
    } else if (task.output_asset_id) {
      urls.push(`/api/v1/assets/${encodeURIComponent(task.output_asset_id)}/download?inline=1`);
    } else if (topOutputUrl) {
      urls.push(topOutputUrl);
    } else if (taskOutputUrl) {
      urls.push(taskOutputUrl);
    }
  }

  const prompt = String(snap.prompt ?? task.title ?? '');
  const rawChannel = String(snap.channel ?? task.engine ?? 'z_image_turbo');
  const channel = (rawChannel === 'srvor_local' ? 'z_image_turbo' : rawChannel) as ImageChannelId;
  const aspectRatio = (snap.aspect_ratio as AspectRatioId) || '3:4';
  const loraId = typeof snap.lora_id === 'string' ? snap.lora_id : undefined;
  const loraScale = typeof snap.lora_scale === 'number' ? snap.lora_scale : undefined;

  return urls.map((url, idx) => ({
    id: `${task.id || task.task_id}-${idx}`,
    taskId: task.id || task.task_id || '',
    url,
    prompt,
    channel,
    aspectRatio,
    loraId,
    loraScale,
    createdAt: task.updated_at || task.created_at || new Date().toISOString(),
    task,
  }));
}

/** 携带 Bearer Token 触发二进制文件/ZIP 浏览器下载 */
export async function downloadWithAuth(url: string, filename: string): Promise<void> {
  const token = getAuthToken();
  const headers = new Headers();
  if (token) headers.set('Authorization', `Bearer ${token}`);
  const resp = await fetch(url, { headers, credentials: 'same-origin' });
  if (!resp.ok) {
    throw new Error(`下载失败（HTTP ${resp.status}）`);
  }
  const blob = await resp.blob();
  const blobUrl = window.URL.createObjectURL(blob);
  const anchor = document.createElement('a');
  anchor.href = blobUrl;
  anchor.download = filename;
  document.body.appendChild(anchor);
  anchor.click();
  anchor.remove();
  window.setTimeout(() => window.URL.revokeObjectURL(blobUrl), 2000);
}

/** 根据宽高比返回预览比例 CSS 数值 */
export function ratioToAspectClass(ratio: AspectRatioId): string {
  const map: Record<AspectRatioId, string> = {
    '1:1': 'aspect-square',
    '3:4': 'aspect-[3/4]',
    '4:3': 'aspect-[4/3]',
    '9:16': 'aspect-[9/16]',
    '16:9': 'aspect-video',
    '21:9': 'aspect-[21/9]',
  };
  return map[ratio] ?? 'aspect-square';
}
