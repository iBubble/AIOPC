import type { PickedLibraryAsset, UploadedMediaSlotItem } from '@/components/common/AtMentionComposer';
import type { MentionOption, TaskRecord } from '@/types/api';
import type { CharacterSummary, MotionSummary } from './types';

export interface ReferenceMappingItem {
  placeholder: string;
  type: 'character' | 'portrait' | 'motion' | 'source_video';
  id: string;
  label: string;
}

const TOKEN_RE = /@\[(character|asset|motion|voice|image|video|audio):([^|\]]+)\|([^\]]+)\]/gi;

export function toPickedReplicaOption(picked: PickedLibraryAsset): MentionOption {
  const refId = (picked.assetId || picked.id || '').trim();
  const type: MentionOption['type'] =
    picked.kind === 'video' ? 'motion' : picked.kind === 'audio' ? 'voice' : picked.type === 'character' ? 'character' : 'asset';
  return {
    id: refId,
    type,
    label: picked.label,
    subtitle: picked.subtitle || '工作空间/资产库引用',
    thumbnail_url: picked.thumbnailUrl || picked.url,
  };
}

export function mergeReplicaMentionOptions(base: MentionOption[], picked: MentionOption[]): MentionOption[] {
  const seen = new Set(base.map((o) => o.id));
  return [...base, ...picked.filter((o) => !seen.has(o.id))];
}

export function buildReplicaUploadedMedia(params: {
  character?: CharacterSummary | null;
  portrait?: { id?: string; name: string; url?: string } | null;
  motion?: MotionSummary | null;
  sourceVideo?: { id?: string; name: string; url?: string } | null;
  extraPicked?: UploadedMediaSlotItem[];
}): UploadedMediaSlotItem[] {
  const slots: UploadedMediaSlotItem[] = [];
  const seenImg = new Set<string>();
  const seenVid = new Set<string>();

  const pushImg = (item: Omit<UploadedMediaSlotItem, 'kind' | 'index'>) => {
    const key = (item.assetId || item.id || '').trim();
    if (!key || seenImg.has(key)) return;
    seenImg.add(key);
    slots.push({ ...item, kind: 'image', index: slots.filter((s) => s.kind === 'image').length });
  };
  const pushVid = (item: Omit<UploadedMediaSlotItem, 'kind' | 'index'>) => {
    const key = (item.assetId || item.id || '').trim();
    if (!key || seenVid.has(key)) return;
    seenVid.add(key);
    slots.push({ ...item, kind: 'video', index: slots.filter((s) => s.kind === 'video').length });
  };

  if (params.portrait?.name) {
    pushImg({
      id: params.portrait.id || 'portrait_0',
      assetId: params.portrait.id,
      label: `角色肖像·${params.portrait.name}`,
      thumbnailUrl: params.portrait.url,
    });
  } else if (params.character) {
    pushImg({
      id: params.character.id,
      assetId: params.character.id,
      label: `角色·${params.character.name}`,
      thumbnailUrl: params.character.thumbnail_url || params.character.preview_url || params.character.image_path,
    });
  }
  if (params.motion) {
    pushVid({
      id: params.motion.id,
      assetId: params.motion.output_asset_id || params.motion.id,
      label: `白模·${params.motion.name}`,
      thumbnailUrl: params.motion.thumbnail_url,
    });
  } else if (params.sourceVideo?.name) {
    pushVid({
      id: params.sourceVideo.id || 'src_video_0',
      assetId: params.sourceVideo.id,
      label: `源视频·${params.sourceVideo.name}`,
    });
  }
  (params.extraPicked ?? []).forEach((item) => {
    if (item.kind === 'video') pushVid(item);
    else if (item.kind === 'image') pushImg(item);
  });
  return slots;
}

export function normalizeReplicaPromptMapping(
  rawPrompt: string,
  slots: UploadedMediaSlotItem[],
): { promptNormalized: string; mappings: ReferenceMappingItem[] } {
  const mappings: ReferenceMappingItem[] = [];
  let picIdx = 0;
  let vidIdx = 0;
  const seen = new Set<string>();

  const pushMapping = (kind: 'image' | 'video', id: string, label: string) => {
    const key = `${kind}:${id}:${label}`;
    if (seen.has(key)) return null;
    seen.add(key);
    const placeholder = kind === 'image' ? `<Picture ${++picIdx}>` : `<Video ${++vidIdx}>`;
    mappings.push({
      placeholder,
      type: kind === 'image' ? 'character' : 'motion',
      id,
      label,
    });
    return placeholder;
  };

  slots.forEach((s) => {
    if (s.kind === 'image' || s.kind === 'video') {
      pushMapping(s.kind, s.assetId || s.id || s.label || '', s.label || '参考资产');
    }
  });

  const replaced = String(rawPrompt || '').replace(TOKEN_RE, (_m, rawType: string, id: string, label: string) => {
    const t = rawType.toLowerCase();
    const kind: 'image' | 'video' = t === 'motion' || t === 'video' ? 'video' : 'image';
    const existing = mappings.find((mp) => mp.id === id || mp.label === label);
    if (existing) return existing.placeholder;
    return pushMapping(kind, id, label) || (kind === 'image' ? '<Picture 1>' : '<Video 1>');
  });

  const prefixParts = mappings.map((m) => m.placeholder).filter((ph) => !replaced.includes(ph));
  const promptNormalized = [prefixParts.join(''), replaced.trim()].filter(Boolean).join(' ').trim();
  return { promptNormalized, mappings };
}

export function extractReplicaResumeInfo(task: TaskRecord): {
  completedSegments: number[];
  reusedCount: number;
  resumed: boolean;
} {
  const res = (task.result_payload ?? {}) as Record<string, unknown>;
  const snap = (task.params_snapshot ?? {}) as Record<string, unknown>;
  const rawArr = Array.isArray(res.completed_segments)
    ? res.completed_segments
    : Array.isArray(snap.completed_segments)
      ? snap.completed_segments
      : [];
  const completedSegments = rawArr.map((n) => Number(n)).filter((n) => Number.isFinite(n) && n > 0);
  if (completedSegments.length === 0 && typeof task.seg_idx === 'number' && task.seg_idx > 0) {
    for (let i = 1; i <= task.seg_idx; i++) completedSegments.push(i);
  }
  return {
    completedSegments,
    reusedCount: Number(res.reused_segments_count ?? snap.reused_segments_count ?? 0),
    resumed: Boolean(res.resumed ?? snap.resumed),
  };
}
