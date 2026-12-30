import { getAuthToken } from '@/lib/api';
import { toThumbnailUrl } from '@/lib/mediaUrl';
import type { MentionOption } from '@/types/api';

export type AtMentionLibraryKind = 'pose' | 'outfit' | 'portrait' | 'white' | 'depth' | 'asset_lib';

export interface UploadedMediaSlotItem {
  kind: 'image' | 'video' | 'audio';
  index: number;
  id?: string;
  assetId?: string;
  label?: string;
  tag?: string;
  thumbnailUrl?: string;
  url?: string;
  shared?: boolean;
  aliases?: string[];
}

export interface ResolvedMentionRef {
  type: MentionOption['type'] | 'image' | 'video' | 'audio';
  id: string;
  label: string;
  kind?: 'image' | 'video' | 'audio';
  missing?: boolean;
  unbound?: boolean;
  rawToken: string;
}

export interface PickedLibraryAsset {
  library: AtMentionLibraryKind;
  id: string;
  type: MentionOption['type'] | 'image' | 'video' | 'audio';
  kind: 'image' | 'video' | 'audio';
  label: string;
  subtitle?: string;
  thumbnailUrl?: string;
  url?: string;
  assetId?: string;
  prompt?: string;
}

export interface LibraryEntryMeta {
  library: AtMentionLibraryKind;
  label: string;
  badge: string;
  description: string;
  aliases: string;
}

export const LIBRARY_ENTRIES: LibraryEntryMeta[] = [
  { library: 'pose', label: '姿态库', badge: '角色姿态', description: '选择动作、身体朝向与 5 大视角', aliases: '姿态 姿势 动作 视角 pose' },
  { library: 'outfit', label: '服饰库', badge: '穿搭材质', description: '选择服装品类、材质与色系', aliases: '服饰 服装 穿搭 outfit costume' },
  { library: 'portrait', label: '人像库', badge: '角色脸库', description: '选择人物面部特征、地区与发型', aliases: '人像 脸库 角色 人物 portrait face' },
  { library: 'white', label: '白模视频库', badge: '动作白模', description: '选择已提取或已导入的人物白模动作视频', aliases: '白模 白膜 动作视频 white clay mannequin motion' },
  { library: 'depth', label: '黑白深度视频库', badge: '深度控制', description: '选择黑白深度视频控制动作与空间结构', aliases: '深度 深度视频 黑白深度 depth' },
  { library: 'asset_lib', label: '我的素材库', badge: '工作空间', description: '从个人与团队已上传素材库可视化选图', aliases: '素材 素材库 我的素材 library asset' },
];

export const DEFAULT_MENTIONS: MentionOption[] = [
  { id: 'chr_studio_01', type: 'character', label: '主理人形象·林夏', subtitle: '角色库 · 正面半身' },
  { id: 'chr_studio_02', type: 'character', label: '商务讲师·陈墨', subtitle: '角色库 · 3/4 视角' },
  { id: 'mot_orbit_01', type: 'motion', label: '标准口播手势白模', subtitle: '动作库 · 12s 已验收' },
  { id: 'ast_prod_01', type: 'asset', label: '旗舰礼盒主图', subtitle: '素材库 · 2048×2048' },
  { id: 'voc_shared_01', type: 'voice', label: '磁性解说男声', subtitle: '共享音色库' },
];

export const MENTION_TYPE_LABEL: Record<string, string> = {
  character: '角色',
  asset: '素材',
  motion: '动作白模',
  voice: '音色',
  image: '参考图',
  video: '参考视频',
  audio: '参考音频',
};

/** 兼容新旧两代格式：@[type:id|label] 与 <Picture N>/<Video N>/<Audio N> */
const COMBINED_TOKEN_RE = /@\[(character|asset|motion|voice|image|video|audio):([^|\]]+)\|([^\]]+)\]|<(Picture|Video|Audio)\s+(\d+)\s*>/gi;

/** 清洗提及标签中的分隔符与换行，防止破坏 @[type:id|label] 解析 */
export function sanitizeMentionLabel(raw: string): string {
  return String(raw ?? '')
    .replace(/[|[\]\r\n]+/g, ' ')
    .replace(/\s+/g, ' ')
    .trim();
}

export interface NormalizedUploadedMedia extends UploadedMediaSlotItem {
  tag: string;
  label: string;
  slotCode: string;
  aliases: string[];
  resolvedThumb: string;
}

export function resolveMediaThumbUrl(raw?: string): string {
  const s = (raw ?? '').trim();
  if (!s) return '';
  if (s.startsWith('blob:') || s.startsWith('data:')) return s;
  const normalized = /^(https?:\/\/|\/)/i.test(s) ? s : `/${s}`;
  let out = toThumbnailUrl(normalized);
  if (out.startsWith('/api/v1/assets/') && !out.includes('token=')) {
    const token = getAuthToken();
    if (token) out += `${out.includes('?') ? '&' : '?'}token=${encodeURIComponent(token)}`;
  }
  return out;
}

export function formatAngleTag(kind: 'image' | 'video' | 'audio', index: number): string {
  const prefix = kind === 'video' ? 'Video' : kind === 'audio' ? 'Audio' : 'Picture';
  return `<${prefix} ${index + 1}>`;
}

export function formatSlotCode(kind: 'image' | 'video' | 'audio', index: number): string {
  const unit = kind === 'video' ? '视频' : kind === 'audio' ? '音频' : '图';
  return `${unit}${index + 1}`;
}

export function normalizeUploadedMediaList(items: UploadedMediaSlotItem[] = []): NormalizedUploadedMedia[] {
  return items.map((item) => {
    const index = Math.max(0, Number(item.index) || 0);
    const kind = item.kind || 'image';
    const angleTag = formatAngleTag(kind, index);
    const slotCode = formatSlotCode(kind, index);
    const unitFull = kind === 'video' ? `视频${index + 1}` : kind === 'audio' ? `音频${index + 1}` : `图片${index + 1}`;
    const label = item.label || (item.shared ? `公共·${slotCode}` : unitFull);
    const refId = (item.assetId || item.id || '').trim();
    const tag = item.tag || (refId ? `@[${kind}:${refId}|${label}]` : angleTag);
    const aliases = [
      slotCode,
      unitFull,
      angleTag,
      ...(item.shared ? ['公共', `公共${slotCode}`, `公共${unitFull}`] : []),
      ...(kind === 'image' && index === 0 ? ['场景图', '首图'] : []),
      ...(item.aliases ?? []),
    ];
    return {
      ...item,
      kind,
      index,
      tag,
      label,
      slotCode,
      aliases,
      resolvedThumb: resolveMediaThumbUrl(item.thumbnailUrl || item.url),
    };
  });
}

export interface ParsedMentionToken {
  type: MentionOption['type'] | 'image' | 'video' | 'audio';
  id: string;
  label: string;
  kind: 'image' | 'video' | 'audio';
  rawToken: string;
  thumbnailUrl: string;
  slotBadge?: string;
  missing: boolean;
  unbound?: boolean;
}

export type ValueSegment =
  | { kind: 'text'; text: string }
  | { kind: 'chip'; token: ParsedMentionToken };

const PERSISTENT_ASSET_ID_RE = /^(?:ast|pose|outfit|portrait|chr|mot|voc|rg|gallery|seed|pub|ref_face|ref_pose|ref_costume)_/i;

function isPersistentAssetId(id: string): boolean {
  return PERSISTENT_ASSET_ID_RE.test(id.trim());
}

function kindFromRawType(rawType: string): 'image' | 'video' | 'audio' {
  const lower = rawType.toLowerCase();
  if (lower === 'motion' || lower === 'video') return 'video';
  if (lower === 'voice' || lower === 'audio') return 'audio';
  return 'image';
}

export function resolveTokenMetadata(
  rawType: string,
  id: string,
  rawLabel: string,
  rawToken: string,
  uploadedMedia: NormalizedUploadedMedia[],
  options: MentionOption[],
  hasUploadedContext: boolean,
): ParsedMentionToken {
  const typeLower = rawType.toLowerCase() as ParsedMentionToken['type'];
  const kind = kindFromRawType(typeLower);

  // 1. 先检查 <Picture N> / <Video N> / <Audio N> 槽位协议（未上传到第 N 个槽位时呈温和待绑定态，绝不误报已失效）
  if (rawToken.startsWith('<')) {
    const idx = Math.max(0, Number(id) - 1);
    const hit = uploadedMedia.find((m) => m.kind === kind && m.index === idx);
    if (hit) {
      return {
        type: kind,
        id: hit.assetId || hit.id || id,
        label: hit.label || formatSlotCode(kind, idx),
        kind,
        rawToken,
        thumbnailUrl: hit.resolvedThumb || '',
        slotBadge: formatSlotCode(kind, idx),
        missing: false,
        unbound: false,
      };
    }
    const code = formatSlotCode(kind, idx);
    return {
      type: kind,
      id,
      label: hasUploadedContext ? '待绑定' : code,
      kind,
      rawToken,
      thumbnailUrl: '',
      slotBadge: hasUploadedContext ? code : undefined,
      missing: false,
      unbound: true,
    };
  }

  // 2. 匹配本页已上传素材槽位
  const uploadedHit = uploadedMedia.find(
    (m) => (m.assetId && m.assetId === id) || (m.id && m.id === id) || m.tag === rawToken,
  );
  if (uploadedHit) {
    return {
      type: typeLower,
      id,
      label: uploadedHit.label || rawLabel,
      kind: uploadedHit.kind,
      rawToken,
      thumbnailUrl: uploadedHit.resolvedThumb,
      slotBadge: uploadedHit.slotCode,
      missing: false,
      unbound: false,
    };
  }

  // 3. 匹配常用选项；跨库持久语义类型（character/asset/motion/voice）不误标红，持久化 ID 的未挂载槽位呈温和待挂载态
  const optHit = options.find((o) => o.id === id);
  const isSlotBoundType = typeLower === 'image' || typeLower === 'video' || typeLower === 'audio';
  let missing = false;
  let unbound = false;
  if (hasUploadedContext && isSlotBoundType && !optHit) {
    if (isPersistentAssetId(id)) {
      unbound = true;
    } else {
      missing = true;
    }
  }

  return {
    type: typeLower,
    id,
    label: optHit?.label || rawLabel,
    kind,
    rawToken,
    thumbnailUrl: resolveMediaThumbUrl(optHit?.thumbnail_url),
    missing,
    unbound,
  };
}

export function parseValueToSegments(
  value: string,
  uploadedMedia: NormalizedUploadedMedia[],
  options: MentionOption[],
  hasUploadedContext: boolean,
): ValueSegment[] {
  const src = String(value ?? '');
  const segments: ValueSegment[] = [];
  let lastIdx = 0;
  COMBINED_TOKEN_RE.lastIndex = 0;
  let m: RegExpExecArray | null;
  while ((m = COMBINED_TOKEN_RE.exec(src)) !== null) {
    if (m.index > lastIdx) {
      segments.push({ kind: 'text', text: src.slice(lastIdx, m.index) });
    }
    const rawToken = m[0];
    const isAngle = Boolean(m[4]);
    const rawType = isAngle ? kindFromRawType(m[4]) : m[1];
    const id = isAngle ? m[5] : m[2];
    const rawLabel = isAngle ? formatSlotCode(kindFromRawType(m[4]), Number(m[5]) - 1) : m[3];
    segments.push({
      kind: 'chip',
      token: resolveTokenMetadata(rawType, id, rawLabel, rawToken, uploadedMedia, options, hasUploadedContext),
    });
    lastIdx = m.index + rawToken.length;
  }
  if (lastIdx < src.length) {
    segments.push({ kind: 'text', text: src.slice(lastIdx) });
  }
  return segments;
}

export function extractStructuredMentions(
  value: string,
  uploadedMedia: NormalizedUploadedMedia[],
  options: MentionOption[],
  hasUploadedContext: boolean,
): ResolvedMentionRef[] {
  return parseValueToSegments(value, uploadedMedia, options, hasUploadedContext)
    .filter((s): s is { kind: 'chip'; token: ParsedMentionToken } => s.kind === 'chip')
    .map(({ token }) => ({
      type: token.type,
      id: token.id,
      label: token.label,
      kind: token.kind,
      missing: token.missing,
      unbound: token.unbound,
      rawToken: token.rawToken,
    }));
}

/** 1:1 序列化 contentEditable 内部节点为规范文本（芯片还原为 data-mention-tag） */
export function serializeEditorDom(root: HTMLElement): string {
  let out = '';
  const walk = (node: Node) => {
    if (node.nodeType === Node.TEXT_NODE) {
      out += node.textContent || '';
      return;
    }
    if (node.nodeType !== Node.ELEMENT_NODE) return;
    const el = node as HTMLElement;
    if (el.dataset?.mentionTag) {
      out += el.dataset.mentionTag;
      return;
    }
    if (el.tagName === 'BR') {
      out += '\n';
      return;
    }
    if (el !== root && (el.tagName === 'DIV' || el.tagName === 'P') && out && !out.endsWith('\n')) {
      out += '\n';
    }
    node.childNodes.forEach(walk);
  };
  root.childNodes.forEach(walk);
  return out;
}

function measureOffsetToNode(root: HTMLElement, targetNode: Node, targetOffset: number): number {
  if (!root.contains(targetNode)) return serializeEditorDom(root).length;
  const range = document.createRange();
  range.selectNodeContents(root);
  try {
    range.setEnd(targetNode, targetOffset);
  } catch {
    return serializeEditorDom(root).length;
  }
  const probe = document.createElement('div');
  probe.appendChild(range.cloneContents());
  return serializeEditorDom(probe).length;
}

/** 读取当前选区在规范序列化字符串中的起止字符偏移 */
export function getEditorCaretOffsets(root: HTMLElement): { start: number; end: number } {
  const sel = window.getSelection();
  const total = serializeEditorDom(root).length;
  if (!sel || sel.rangeCount === 0 || !sel.anchorNode || !root.contains(sel.anchorNode)) {
    return { start: total, end: total };
  }
  const range = sel.getRangeAt(0);
  let start = measureOffsetToNode(root, range.startContainer, range.startOffset);
  let end = range.collapsed ? start : measureOffsetToNode(root, range.endContainer, range.endOffset);
  if (end < start) [start, end] = [end, start];
  return { start, end };
}

/** 按规范字符偏移精准恢复 contentEditable 光标位置 */
export function setEditorCaretOffset(root: HTMLElement, charOffset: number): void {
  const sel = window.getSelection();
  if (!sel) return;
  const range = document.createRange();
  const target = Math.max(0, charOffset);
  let passed = 0;

  const placeAt = (node: Node, offset: number) => {
    range.setStart(node, offset);
    range.collapse(true);
    sel.removeAllRanges();
    sel.addRange(range);
  };

  const visit = (node: Node): boolean => {
    if (node.nodeType === Node.TEXT_NODE) {
      const len = (node.textContent || '').length;
      if (passed + len >= target) {
        placeAt(node, target - passed);
        return true;
      }
      passed += len;
      return false;
    }
    if (node.nodeType !== Node.ELEMENT_NODE) return false;
    const el = node as HTMLElement;
    if (el.dataset?.mentionTag) {
      const len = el.dataset.mentionTag.length;
      if (passed + len >= target) {
        range.setStartAfter(el);
        range.collapse(true);
        sel.removeAllRanges();
        sel.addRange(range);
        return true;
      }
      passed += len;
      return false;
    }
    if (el.tagName === 'BR') {
      if (passed + 1 >= target) {
        range.setStartAfter(el);
        range.collapse(true);
        sel.removeAllRanges();
        sel.addRange(range);
        return true;
      }
      passed += 1;
      return false;
    }
    for (const child of Array.from(node.childNodes)) {
      if (visit(child)) return true;
    }
    return false;
  };

  for (const child of Array.from(root.childNodes)) {
    if (visit(child)) return;
  }
  range.selectNodeContents(root);
  range.collapse(false);
  sel.removeAllRanges();
  sel.addRange(range);
}

/** 获取当前光标在浏览器视口中的矩形区域（空行/折叠区间兜底探测） */
export function measureEditorCaretRect(root: HTMLElement): { left: number; top: number; bottom: number; width: number } {
  const base = root.getBoundingClientRect();
  const sel = window.getSelection();
  if (sel && sel.rangeCount > 0 && sel.anchorNode && root.contains(sel.anchorNode)) {
    const r = sel.getRangeAt(0).cloneRange();
    r.collapse(true);
    const rect = r.getBoundingClientRect();
    if (rect.width > 0 || rect.height > 0) {
      return { left: rect.left, top: rect.top, bottom: rect.bottom, width: base.width };
    }
    const rects = r.getClientRects();
    if (rects.length > 0 && (rects[0].width > 0 || rects[0].height > 0)) {
      return { left: rects[0].left, top: rects[0].top, bottom: rects[0].bottom, width: base.width };
    }
  }
  return { left: base.left + 12, top: base.top + 12, bottom: base.top + 34, width: base.width };
}


