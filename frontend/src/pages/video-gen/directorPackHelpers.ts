import { resolveWorkflowAdvancedPreset } from './constantsDirector';
import { appendAssetAuthToken, normalizeImportedSegments } from './helpers';
import type {
  DirectorAdvancedParams,
  DirectorEnhancements,
  DirectorSegment,
  IncomingDirectorPayload,
  UploadedMediaSlot,
} from './types';

function makeCommonSlot(kind: 'image' | 'video' | 'audio', aid: string, idx: number, name?: string, rawUrl?: string): UploadedMediaSlot {
  const labelPrefix = kind === 'video' ? '公共视频' : kind === 'audio' ? '公共音频' : '公共图';
  const fallbackUrl = `/api/v1/assets/${encodeURIComponent(aid)}/download?inline=1${kind === 'image' ? '&thumb=1' : ''}`;
  return {
    id: `pack_${kind}_${aid}_${idx}`,
    assetId: aid,
    name: name || `${labelPrefix}${idx + 1}`,
    url: appendAssetAuthToken(rawUrl || fallbackUrl),
    kind,
    uploading: false,
  };
}

/** 从导演包载荷中完整解析公共参数、公共/分段资产（含 asset_refs）与高级参数 */
export function parseDirectorPackPayload(pack: NonNullable<IncomingDirectorPayload['directorPack']>): {
  commonImages: UploadedMediaSlot[];
  commonVideos: UploadedMediaSlot[];
  commonAudios: UploadedMediaSlot[];
  commonPrompt?: string;
  negativePrompt?: string;
  commonEnabled: boolean;
  segments: DirectorSegment[];
  advanced?: Partial<DirectorAdvancedParams>;
  enhancements?: Partial<DirectorEnhancements>;
} {
  const cp = (pack.common_params ?? {}) as Record<string, unknown>;
  const readStrList = (raw: unknown): string[] =>
    Array.isArray(raw) ? raw.map((x) => String(x ?? '').trim()).filter(Boolean) : [];

  const imgIds = new Set<string>(readStrList(cp.image_asset_ids));
  const vidIds = new Set<string>(readStrList(cp.video_asset_ids));
  const audIds = new Set<string>(readStrList(cp.audio_asset_ids));

  const commonImages: UploadedMediaSlot[] = Array.from(imgIds).slice(0, 9).map((id, i) => makeCommonSlot('image', id, i));
  const commonVideos: UploadedMediaSlot[] = Array.from(vidIds).slice(0, 3).map((id, i) => makeCommonSlot('video', id, i));
  const commonAudios: UploadedMediaSlot[] = Array.from(audIds).slice(0, 3).map((id, i) => makeCommonSlot('audio', id, i));
  const segRefMap = new Map<number, UploadedMediaSlot[]>();

  // 兼容字符串数组与对象数组两种 asset_refs 结构，回填公共区与分段参考图
  for (const ref of Array.isArray(pack.asset_refs) ? pack.asset_refs : []) {
    if (typeof ref === 'string') {
      const aid = ref.trim();
      if (aid && !imgIds.has(aid) && commonImages.length < 9) {
        imgIds.add(aid);
        commonImages.push(makeCommonSlot('image', aid, commonImages.length));
      }
      continue;
    }
    if (!ref || typeof ref !== 'object') continue;
    const aid = String(ref.asset_id || ref.id || '').trim();
    if (!aid) continue;
    const kind = ref.kind === 'video' ? 'video' : ref.kind === 'audio' ? 'audio' : 'image';
    if (ref.scope === 'segment' && typeof ref.segment_index === 'number' && ref.segment_index >= 1) {
      const list = segRefMap.get(ref.segment_index - 1) ?? [];
      if (!list.some((x) => x.assetId === aid) && list.length < 4) {
        list.push({
          id: `pack_segref_${aid}_${list.length}`,
          assetId: aid,
          name: ref.name || `分段参考${list.length + 1}`,
          url: appendAssetAuthToken(ref.url || `/api/v1/assets/${encodeURIComponent(aid)}/download?inline=1`),
          kind: 'image',
          uploading: false,
        });
        segRefMap.set(ref.segment_index - 1, list);
      }
    } else if (kind === 'video' && !vidIds.has(aid) && commonVideos.length < 3) {
      vidIds.add(aid);
      commonVideos.push(makeCommonSlot('video', aid, commonVideos.length, ref.name, ref.url));
    } else if (kind === 'audio' && !audIds.has(aid) && commonAudios.length < 3) {
      audIds.add(aid);
      commonAudios.push(makeCommonSlot('audio', aid, commonAudios.length, ref.name, ref.url));
    } else if (kind === 'image' && !imgIds.has(aid) && commonImages.length < 9) {
      imgIds.add(aid);
      commonImages.push(makeCommonSlot('image', aid, commonImages.length, ref.name, ref.url));
    }
  }

  const baseSegments = Array.isArray(pack.segments) && pack.segments.length > 0
    ? normalizeImportedSegments({ segments: pack.segments })
    : [];
  const segments = baseSegments.map((seg, idx) => {
    const extraRefs = segRefMap.get(idx);
    if (!extraRefs || extraRefs.length === 0) return seg;
    const existing = seg.referenceAssets ?? [];
    const seen = new Set(existing.map((r) => r.assetId).filter(Boolean));
    const merged = [...existing, ...extraRefs.filter((r) => !seen.has(r.assetId))].slice(0, 4);
    return { ...seg, referenceAssets: merged };
  });

  const commonPrompt = typeof cp.common_prompt === 'string' ? cp.common_prompt : undefined;
  const negativePrompt = typeof cp.negative_prompt === 'string' ? cp.negative_prompt : undefined;
  const rawEnh = cp.enhancements && typeof cp.enhancements === 'object' ? (cp.enhancements as Partial<DirectorEnhancements>) : undefined;
  const enhancements: Partial<DirectorEnhancements> | undefined = rawEnh || typeof cp.tail_clip_inertia === 'boolean'
    ? { ...(rawEnh ?? {}), ...(typeof cp.tail_clip_inertia === 'boolean' ? { tailClipInertia: cp.tail_clip_inertia } : {}) }
    : undefined;

  const rawAdv = cp.advanced && typeof cp.advanced === 'object' ? (cp.advanced as Partial<DirectorAdvancedParams>) : {};
  // 若导演包指定了工作流但未显式保存步数等字段，先对齐工作流默认预设再叠加包内参数
  const adv: Partial<DirectorAdvancedParams> = pack.workflow_id
    ? { ...resolveWorkflowAdvancedPreset(pack.workflow_id), ...rawAdv }
    : { ...rawAdv };
  if (typeof cp.short_edge === 'number') adv.shortEdge = cp.short_edge;
  if (typeof cp.fps === 'number') adv.fps = cp.fps;
  if (typeof cp.cfg === 'number') adv.cfg = cp.cfg;
  if (typeof cp.steps === 'number') adv.steps = cp.steps;
  else if (typeof cp.num_inference_steps === 'number') adv.steps = cp.num_inference_steps;
  if (typeof cp.sampler_mode === 'string') adv.samplerMode = cp.sampler_mode;
  if (typeof cp.scheduler === 'string') adv.scheduler = cp.scheduler;
  if (typeof cp.flow_shift === 'number') adv.flowShift = cp.flow_shift;
  if (typeof cp.audio_flow_shift === 'number') adv.audioFlowShift = cp.audio_flow_shift;
  if (typeof cp.sound_mode === 'string') adv.soundMode = cp.sound_mode as DirectorAdvancedParams['soundMode'];
  if (typeof cp.anti_liquify === 'string') adv.antiLiquify = cp.anti_liquify as DirectorAdvancedParams['antiLiquify'];
  if (typeof cp.reference_fit_mode === 'string') adv.referenceFitMode = cp.reference_fit_mode as DirectorAdvancedParams['referenceFitMode'];
  if (typeof cp.seed === 'string') adv.seed = cp.seed;

  const commonEnabled = typeof cp.common_enabled === 'boolean'
    ? cp.common_enabled
    : Boolean(commonPrompt || negativePrompt || commonImages.length > 0 || commonVideos.length > 0 || commonAudios.length > 0 || cp.mode === 'r2v');

  return {
    commonImages, commonVideos, commonAudios, commonPrompt, negativePrompt, commonEnabled,
    segments, advanced: Object.keys(adv).length > 0 ? adv : undefined, enhancements,
  };
}
