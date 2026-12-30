import { api, getAuthToken } from '@/lib/api';
import type { MentionOption, TaskRecord } from '@/types/api';
import type { AspectRatioId, GeneratedImageItem, ImageChannelId, LoraItem, RefImageSlot } from './types';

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
  const regex = /@\[(character|asset|motion|voice|image|video|audio):([^|\]]+)\|([^\]]+)\]/g;
  const list: { type: string; id: string; label: string }[] = [];
  for (const m of prompt.matchAll(regex)) {
    list.push({ type: m[1], id: m[2], label: m[3] });
  }
  return list;
}

/** 为站内 /api/v1/assets/ 下载与缩略图链路附带登录 token（避免 img 加载受阻） */
export function appendAssetAuthToken(url: string): string {
  const raw = (url ?? '').trim();
  if (!raw) return '';
  if (!raw.startsWith('/api/v1/assets/') || raw.includes('token=')) return raw;
  const token = getAuthToken();
  if (!token) return raw;
  return `${raw}${raw.includes('?') ? '&' : '?'}token=${encodeURIComponent(token)}`;
}

/** 根据复用快照中的参考资产 ID 列表还原全部参考图槽位（最多 9 张） */
export function buildRefSlotsFromIds(
  assetIds: string[],
  mentionOptions: MentionOption[] = [],
  savedSlots?: Array<{ id?: string; assetId?: string; name?: string; previewUrl?: string }>,
): RefImageSlot[] {
  const seen = new Set<string>();
  const out: RefImageSlot[] = [];
  for (const rawId of assetIds) {
    const id = String(rawId ?? '').trim();
    if (!id || seen.has(id) || out.length >= 9) continue;
    seen.add(id);
    const saved = savedSlots?.find((s) => s.assetId === id || s.id === id);
    const opt = mentionOptions.find((o) => o.id === id);
    const rawThumb = saved?.previewUrl || opt?.thumbnail_url || `/api/v1/assets/${encodeURIComponent(id)}/download?inline=1`;
    const normalized = /^(https?:\/\/|data:|blob:|\/)/i.test(rawThumb) ? rawThumb : `/${rawThumb}`;
    out.push({
      id: `reuse_${id}_${out.length}`,
      assetId: id,
      name: saved?.name || opt?.label || id,
      previewUrl: appendAssetAuthToken(normalized),
      uploading: false,
      progress: 100,
      source: opt ? 'character' : 'upload',
    });
  }
  return out;
}

/** 异步补全复用参考图槽位的真实文件名与缩略图元数据 */
export async function hydrateReuseSlotNames(
  slots: RefImageSlot[],
  onHydrated: (nextSlots: RefImageSlot[]) => void,
): Promise<void> {
  if (slots.length === 0) return;
  const updated = await Promise.all(
    slots.map(async (slot) => {
      if (!slot.assetId || slot.source === 'character') return slot;
      try {
        const asset = await api.get<{ id?: string; filename?: string; url?: string; thumbnail_url?: string }>(
          `/api/v1/assets/${encodeURIComponent(slot.assetId)}`,
        );
        const rawUrl = asset.thumbnail_url || asset.url || '';
        return {
          ...slot,
          name: asset.filename || slot.name,
          previewUrl: rawUrl ? appendAssetAuthToken(rawUrl) : slot.previewUrl,
        };
      } catch {
        return slot;
      }
    }),
  );
  onHydrated(updated);
}

const ASSET_DOWNLOAD_PATH_RE = /\/api\/v1\/assets\/([^/?#]+)\/download/;

/** 从永久资产下载链接中提取资产 ID */
export function extractAssetIdFromUrl(url: string): string {
  const match = url.trim().match(ASSET_DOWNLOAD_PATH_RE);
  if (!match?.[1]) return '';
  try {
    return decodeURIComponent(match[1]).trim();
  } catch {
    return match[1].trim();
  }
}

function resolveAssetEntry(item: unknown): { url: string; assetId: string } {
  if (typeof item === 'string') {
    const url = item.trim();
    return { url, assetId: extractAssetIdFromUrl(url) };
  }
  if (!item || typeof item !== 'object') return { url: '', assetId: '' };
  const obj = item as Record<string, unknown>;
  const rawAssetId = String(obj.id ?? obj.asset_id ?? '').trim();
  const assetId = rawAssetId && !rawAssetId.startsWith('tsk_') ? rawAssetId : '';
  const rawUrl = typeof obj.url === 'string' ? obj.url.trim() : '';
  const resolvedId = assetId || extractAssetIdFromUrl(rawUrl);
  if (assetId && (!rawUrl || rawUrl.includes('/media/s/'))) {
    return {
      url: `/api/v1/assets/${encodeURIComponent(assetId)}/download?inline=1`,
      assetId: resolvedId,
    };
  }
  return { url: rawUrl, assetId: resolvedId };
}

/** 将已完成图片任务转换为作品画廊项（支持多张输出及单张标识定位） */
export function taskToGalleryItems(task: TaskRecord): GeneratedImageItem[] {
  const snap = (task.params_snapshot ?? {}) as Record<string, unknown>;
  const raw = task as unknown as Record<string, unknown>;
  const payload = (raw.result_payload ?? {}) as Record<string, unknown>;

  const assetSources = Array.isArray(payload.assets)
    ? payload.assets
    : Array.isArray(payload.images)
      ? payload.images
      : [];
  const entries = assetSources
    .map((it, idx) => {
      const resolved = resolveAssetEntry(it);
      return { url: resolved.url, assetId: resolved.assetId, assetIndex: idx };
    })
    .filter((entry) => Boolean(entry.url));

  const topOutputUrl = typeof payload.output_url === 'string' ? payload.output_url.trim() : '';
  const taskOutputUrl = typeof task.output_url === 'string' ? task.output_url.trim() : '';
  if (entries.length === 1 && entries[0].url.includes('/media/s/') && task.output_asset_id) {
    entries[0].url = `/api/v1/assets/${encodeURIComponent(task.output_asset_id)}/download?inline=1`;
    entries[0].assetId = entries[0].assetId || task.output_asset_id;
  }
  if (entries.length === 0) {
    let fallbackUrl = '';
    if (topOutputUrl && !topOutputUrl.includes('/media/s/')) {
      fallbackUrl = topOutputUrl;
    } else if (taskOutputUrl && !taskOutputUrl.includes('/media/s/')) {
      fallbackUrl = taskOutputUrl;
    } else if (task.output_asset_id) {
      fallbackUrl = `/api/v1/assets/${encodeURIComponent(task.output_asset_id)}/download?inline=1`;
    } else if (topOutputUrl) {
      fallbackUrl = topOutputUrl;
    } else if (taskOutputUrl) {
      fallbackUrl = taskOutputUrl;
    }
    if (fallbackUrl) {
      entries.push({
        url: fallbackUrl,
        assetId: (task.output_asset_id || extractAssetIdFromUrl(fallbackUrl)).trim(),
        assetIndex: 0,
      });
    }
  }

  const taskId = task.id || task.task_id || '';
  const prompt = String(snap.prompt ?? task.title ?? '');
  const negativePrompt = typeof snap.negative_prompt === 'string' ? snap.negative_prompt : undefined;
  const rawChannel = String(snap.channel ?? task.engine ?? 'z_image_turbo');
  const channel = normalizeImageChannel(rawChannel, 'z_image_turbo');
  const aspectRatio = (snap.aspect_ratio as AspectRatioId) || '3:4';
  const count = typeof snap.n === 'number' && snap.n > 0 ? Math.min(5, Math.round(snap.n)) : Math.max(1, entries.length);
  const loraId = typeof snap.lora_id === 'string' ? snap.lora_id : undefined;
  const loraScale = typeof snap.lora_scale === 'number' ? snap.lora_scale : undefined;
  const referenceAssetIds = Array.isArray(snap.reference_asset_ids)
    ? snap.reference_asset_ids.map((x) => String(x ?? '').trim()).filter(Boolean)
    : [];
  const mentions = Array.isArray(snap.mentions)
    ? snap.mentions
        .filter((m): m is { type: string; id: string; label: string } => Boolean(m && typeof m === 'object'))
        .map((m) => ({ type: String(m.type ?? ''), id: String(m.id ?? ''), label: String(m.label ?? '') }))
    : undefined;
  const batchTotal = entries.length;

  return entries.map((entry) => ({
    id: entry.assetId ? `${taskId}:${entry.assetId}` : `${taskId}-${entry.assetIndex}`,
    taskId,
    assetId: entry.assetId || undefined,
    assetIndex: entry.assetIndex,
    batchTotal,
    url: entry.url,
    prompt,
    negativePrompt,
    channel,
    aspectRatio,
    count,
    loraId,
    loraScale,
    referenceAssetIds,
    mentions,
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
