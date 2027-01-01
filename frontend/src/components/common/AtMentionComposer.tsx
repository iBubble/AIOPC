import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { AtSign } from 'lucide-react';
import type { MentionOption } from '@/types/api';
import { AtMentionPickerModal } from './AtMentionPickerModal';
import { AtMentionPopover } from './AtMentionPopover';
import {
  DEFAULT_MENTIONS,
  extractStructuredMentions,
  formatAngleTag,
  getEditorCaretOffsets,
  LIBRARY_ENTRIES,
  measureEditorCaretRect,
  MENTION_TYPE_LABEL,
  normalizeUploadedMediaList,
  parseValueToSegments,
  resolveMediaThumbUrl,
  sanitizeMentionLabel,
  serializeEditorDom,
  setEditorCaretOffset,
  type AtMentionLibraryKind,
  type NormalizedUploadedMedia,
  type ParsedMentionToken,
  type PickedLibraryAsset,
  type ResolvedMentionRef,
  type UploadedMediaSlotItem,
} from './atMentionUtils';

export type { AtMentionLibraryKind, PickedLibraryAsset, ResolvedMentionRef, UploadedMediaSlotItem };

export interface AtMentionComposerProps {
  value: string;
  onChange: (nextValue: string, mentions?: ResolvedMentionRef[]) => void;
  options?: MentionOption[];
  placeholder?: string;
  rows?: number;
  disabled?: boolean;
  className?: string;
  ariaLabel?: string;
  uploadedMedia?: UploadedMediaSlotItem[];
  preferAngleTags?: boolean;
  onAttachMedia?: (picked: PickedLibraryAsset) => UploadedMediaSlotItem | void | Promise<UploadedMediaSlotItem | void>;
  onOpenLibraryPicker?: (
    library: AtMentionLibraryKind,
    insertCallback: (pickedOrToken: PickedLibraryAsset | string) => void,
  ) => void;
  enabledLibraries?: AtMentionLibraryKind[];
  showChips?: boolean;
}

function mergeUploadedSlots(
  base: NormalizedUploadedMedia[],
  extra?: NormalizedUploadedMedia[],
): NormalizedUploadedMedia[] {
  if (!extra || extra.length === 0) return base;
  const merged = [...base];
  for (const item of extra) {
    const dup = merged.some(
      (m) =>
        (item.assetId && m.assetId === item.assetId) ||
        (item.id && m.id === item.id) ||
        (m.kind === item.kind && m.index === item.index),
    );
    if (!dup) merged.push(item);
  }
  return merged;
}

function appendTextWithBreaks(container: HTMLElement, text: string): void {
  const lines = String(text).split('\n');
  lines.forEach((line, idx) => {
    if (line) container.appendChild(document.createTextNode(line));
    if (idx < lines.length - 1) container.appendChild(document.createElement('br'));
  });
}

function buildMentionChipElement(token: ParsedMentionToken): HTMLSpanElement {
  const chip = document.createElement('span');
  chip.contentEditable = 'false';
  chip.dataset.mentionTag = token.rawToken;
  chip.dataset.mentionKind = token.kind;
  const baseCls =
    'prompt-mention-chip mx-0.5 inline-flex max-w-[210px] select-none items-center gap-1 rounded-full border px-2 py-0.5 align-baseline text-xs font-medium leading-tight whitespace-nowrap';
  const toneCls = token.missing
    ? 'missing border-dashed border-[var(--status-err)] bg-[var(--status-err-soft)] text-[var(--status-err)]'
    : token.unbound
      ? 'unbound border-dashed border-[var(--border-strong)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
      : token.kind === 'video'
        ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--text-primary)]'
        : token.kind === 'audio'
          ? 'border-[var(--status-ok)]/40 bg-[var(--status-ok-soft)] text-[var(--text-primary)]'
          : 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--text-primary)]';
  chip.className = `${baseCls} ${toneCls}`;
  chip.title = token.missing
    ? `引用素材已从参考槽位移除：${token.label}（可退格删除或重新上传）`
    : token.unbound
      ? `协议占位 ${token.rawToken} 尚未挂载到本页对应参考槽位，上传或引入参考素材后将自动关联`
      : token.label;

  if (token.thumbnailUrl && token.kind !== 'audio') {
    const img = document.createElement('img');
    img.src = token.thumbnailUrl;
    img.alt = '';
    img.className = 'h-4 w-4 shrink-0 rounded object-cover bg-[var(--bg-input)]';
    img.onerror = () => {
      img.style.display = 'none';
    };
    chip.appendChild(img);
  }
  const fallbackBadge = token.slotBadge || MENTION_TYPE_LABEL[token.type] || '引用';
  const badgeText = token.missing ? '已移除' : fallbackBadge;
  const badge = document.createElement('span');
  badge.className = token.missing
    ? 'font-mono text-[10px] font-semibold text-[var(--status-err)]'
    : 'font-mono text-[10px] font-semibold text-[var(--accent)]';
  badge.textContent = `@${badgeText}`;
  chip.appendChild(badge);

  if (!token.unbound || (token.label && token.label !== badgeText)) {
    const labelEl = document.createElement('span');
    labelEl.className = 'truncate';
    labelEl.textContent = token.label;
    chip.appendChild(labelEl);
  }
  return chip;
}

/**
 * 富文本 @ 提示词编辑器：contentEditable 行内原子芯片（缩略图+名称）、中文句中零空格触发、三区融合浮层
 */
export const AtMentionComposer: React.FC<AtMentionComposerProps> = ({
  value,
  onChange,
  options,
  placeholder = '输入提示词，在任意位置键入 @ 可引用本页素材、六大资产库或角色（支持中文句中零空格触发）...',
  rows = 4,
  disabled = false,
  className = '',
  ariaLabel = '提示词编辑器',
  uploadedMedia,
  preferAngleTags = false,
  onAttachMedia,
  onOpenLibraryPicker,
  enabledLibraries,
  showChips = false,
}) => {
  const editorRef = useRef<HTMLDivElement | null>(null);
  const popoverRef = useRef<HTMLDivElement | null>(null);
  const composingRef = useRef(false);
  const triggerPosRef = useRef<{ start: number; end: number }>({ start: -1, end: -1 });
  const pickedThumbMapRef = useRef<Map<string, string>>(new Map());
  const lastRenderSigRef = useRef('');

  const [mentionQuery, setMentionQuery] = useState<string | null>(null);
  const [activeIndex, setActiveIndex] = useState(0);
  const [anchor, setAnchor] = useState<{ left: number; top: number; bottom: number; width: number } | null>(null);
  const [pickerLibrary, setPickerLibrary] = useState<AtMentionLibraryKind | null>(null);

  const effectiveOptions = options ?? DEFAULT_MENTIONS;
  const hasUploadedContext = uploadedMedia !== undefined;
  const normalizedUploaded = useMemo(() => normalizeUploadedMediaList(uploadedMedia ?? []), [uploadedMedia]);
  const mediaSignature = useMemo(
    () => normalizedUploaded.map((m) => `${m.kind}:${m.index}:${m.assetId ?? m.id ?? ''}:${m.label}:${m.resolvedThumb}`).join('|'),
    [normalizedUploaded],
  );
  const optionsSignature = useMemo(
    () => effectiveOptions.map((o) => `${o.type}:${o.id}:${o.label}:${o.thumbnail_url ?? ''}`).join('|'),
    [effectiveOptions],
  );
  const renderSignature = `${mediaSignature}||${optionsSignature}`;

  const latestUploadedRef = useRef(normalizedUploaded);
  const latestOptionsRef = useRef(effectiveOptions);
  const latestHasUploadedContextRef = useRef(hasUploadedContext);
  const latestOnChangeRef = useRef(onChange);
  latestUploadedRef.current = normalizedUploaded;
  latestOptionsRef.current = effectiveOptions;
  latestHasUploadedContextRef.current = hasUploadedContext;
  latestOnChangeRef.current = onChange;

  const emitChange = useCallback((nextVal: string, extraSlots?: NormalizedUploadedMedia[]) => {
    const mergedUploaded = mergeUploadedSlots(latestUploadedRef.current, extraSlots);
    const refs = extractStructuredMentions(
      nextVal,
      mergedUploaded,
      latestOptionsRef.current,
      latestHasUploadedContextRef.current,
    );
    latestOnChangeRef.current(nextVal, refs);
  }, []);

  const renderDomFromValue = useCallback(
    (rawVal: string, restoreCaret: number | null = null, extraSlots?: NormalizedUploadedMedia[]) => {
      const el = editorRef.current;
      if (!el) return;
      el.textContent = '';
      const mergedUploaded = mergeUploadedSlots(latestUploadedRef.current, extraSlots);
      const segments = parseValueToSegments(
        rawVal,
        mergedUploaded,
        latestOptionsRef.current,
        latestHasUploadedContextRef.current,
      );
      for (const seg of segments) {
        if (seg.kind === 'text') {
          appendTextWithBreaks(el, seg.text);
        } else {
          const thumb =
            seg.token.thumbnailUrl ||
            (!seg.token.missing ? pickedThumbMapRef.current.get(seg.token.id) || '' : '');
          el.appendChild(buildMentionChipElement({ ...seg.token, thumbnailUrl: thumb }));
        }
      }
      if (restoreCaret !== null) {
        setEditorCaretOffset(el, restoreCaret);
      }
    },
    [],
  );

  useEffect(() => {
    const el = editorRef.current;
    if (!el || composingRef.current) return;
    const normalizedVal = String(value ?? '');
    if (normalizedVal === '') {
      setMentionQuery(null);
      setActiveIndex(0);
    }
    if (serializeEditorDom(el) !== normalizedVal || lastRenderSigRef.current !== renderSignature) {
      const focused = document.activeElement === el;
      const caret = focused ? getEditorCaretOffsets(el).start : null;
      renderDomFromValue(normalizedVal, caret);
      lastRenderSigRef.current = renderSignature;
    }
  }, [value, renderSignature, renderDomFromValue]);

  const queryLower = (mentionQuery ?? '').trim().toLowerCase();

  const uploadedFiltered = useMemo(() => {
    if (mentionQuery === null) return [];
    if (!queryLower) return normalizedUploaded;
    return normalizedUploaded.filter((m) =>
      [m.label, m.tag, m.slotCode, ...m.aliases].join(' ').toLowerCase().includes(queryLower),
    );
  }, [mentionQuery, queryLower, normalizedUploaded]);

  const librariesFiltered = useMemo(() => {
    if (mentionQuery === null) return [];
    const base =
      enabledLibraries && enabledLibraries.length > 0
        ? LIBRARY_ENTRIES.filter((l) => enabledLibraries.includes(l.library))
        : LIBRARY_ENTRIES;
    const cleanQ = queryLower.replace(/^角色(?:资源)?库$/, '库');
    if (!cleanQ) return base;
    return base.filter((l) => `${l.label} ${l.badge} ${l.description} ${l.aliases}`.toLowerCase().includes(cleanQ));
  }, [mentionQuery, queryLower, enabledLibraries]);

  const optionsFiltered = useMemo(() => {
    if (mentionQuery === null) return [];
    const uploadedIds = new Set(normalizedUploaded.map((m) => m.assetId || m.id).filter(Boolean));
    const base = effectiveOptions.filter((o) => !uploadedIds.has(o.id));
    if (!queryLower) return base;
    return base.filter((o) =>
      `${o.label} ${o.subtitle ?? ''} ${MENTION_TYPE_LABEL[o.type] ?? ''}`.toLowerCase().includes(queryLower),
    );
  }, [mentionQuery, queryLower, effectiveOptions, normalizedUploaded]);

  const closePopover = useCallback(() => {
    setMentionQuery(null);
    setActiveIndex(0);
    triggerPosRef.current = { start: -1, end: -1 };
  }, []);

  const syncAnchor = useCallback(() => {
    const el = editorRef.current;
    if (!el) return;
    setAnchor(measureEditorCaretRect(el));
  }, []);

  const detectMention = useCallback(() => {
    const el = editorRef.current;
    if (!el || composingRef.current) return;
    const { start } = getEditorCaretOffsets(el);
    const beforeText = serializeEditorDom(el).slice(0, start);
    const match = beforeText.match(/@([^\s@<]*)$/);
    if (!match) {
      closePopover();
      return;
    }
    triggerPosRef.current = { start: start - match[0].length, end: start };
    setMentionQuery(match[1]);
    setActiveIndex(0);
    window.requestAnimationFrame(syncAnchor);
  }, [closePopover, syncAnchor]);

  const pendingRangeRef = useRef<{ start: number; end: number }>({ start: -1, end: -1 });

  const insertTokenAt = useCallback(
    (token: string, range?: { start: number; end: number }, extraSlots?: NormalizedUploadedMedia[]) => {
      const el = editorRef.current;
      const current = el ? serializeEditorDom(el) : String(value ?? '');
      const fallbackPos = el ? getEditorCaretOffsets(el) : { start: current.length, end: current.length };
      const start = range && range.start >= 0 ? Math.min(range.start, current.length) : fallbackPos.start;
      const end = range && range.end >= start ? Math.min(range.end, current.length) : fallbackPos.end;
      const next = `${current.slice(0, start)}${token} ${current.slice(end)}`;
      const nextCaret = start + token.length + 1;
      // 置空渲染签名，确保下次 commit 使用最新 props 再次校验对齐 DOM，防止旧闭包锁死红色 chips
      lastRenderSigRef.current = '';
      emitChange(next, extraSlots);
      if (el) {
        renderDomFromValue(next, nextCaret, extraSlots);
        window.requestAnimationFrame(() => {
          if (el.isConnected) {
            el.focus();
            setEditorCaretOffset(el, nextCaret);
          }
        });
      }
      closePopover();
    },
    [value, emitChange, renderDomFromValue, closePopover],
  );

  const handleSelectUploaded = (media: NormalizedUploadedMedia) => {
    const token = preferAngleTags ? formatAngleTag(media.kind, media.index) : media.tag;
    insertTokenAt(token, triggerPosRef.current);
  };

  const handleSelectOption = (opt: MentionOption) => {
    const safeLabel = sanitizeMentionLabel(opt.label) || opt.id;
    insertTokenAt(`@[${opt.type}:${opt.id}|${safeLabel}]`, triggerPosRef.current);
  };

  const applyPickedAsset = async (picked: PickedLibraryAsset) => {
    const saved = { ...pendingRangeRef.current };
    pendingRangeRef.current = { start: -1, end: -1 };
    const safePickedLabel = sanitizeMentionLabel(picked.label) || picked.id;
    const thumb = resolveMediaThumbUrl(picked.thumbnailUrl || picked.url);
    if (thumb) {
      pickedThumbMapRef.current.set(picked.id, thumb);
      if (picked.assetId) pickedThumbMapRef.current.set(picked.assetId, thumb);
    }
    let token = `@[${picked.type}:${picked.id}|${safePickedLabel}]`;
    let pendingSlots: NormalizedUploadedMedia[] | undefined;
    if (onAttachMedia) {
      const maybePromise = onAttachMedia(picked);
      const attached =
        maybePromise && typeof (maybePromise as PromiseLike<UploadedMediaSlotItem | void>).then === 'function'
          ? await maybePromise
          : (maybePromise as UploadedMediaSlotItem | void);
      if (attached) {
        const idx = Math.max(0, Number(attached.index) || 0);
        const kind = attached.kind || picked.kind;
        const refId = (attached.assetId || attached.id || picked.assetId || picked.id).trim();
        const safeLabel =
          sanitizeMentionLabel(attached.label || `图${idx + 1}·${safePickedLabel}`) || safePickedLabel;
        const attachedThumb = resolveMediaThumbUrl(attached.thumbnailUrl || attached.url || thumb);
        if (attachedThumb && refId) pickedThumbMapRef.current.set(refId, attachedThumb);
        const tokenType = picked.type || kind;
        pendingSlots = normalizeUploadedMediaList([
          { ...attached, kind, index: idx, assetId: refId || attached.assetId, label: safeLabel },
        ]);
        token = preferAngleTags
          ? formatAngleTag(kind, idx)
          : attached.tag || (refId ? `@[${tokenType}:${refId}|${safeLabel}]` : formatAngleTag(kind, idx));
      }
    }
    insertTokenAt(token, saved, pendingSlots);
  };

  const handleSelectLibrary = (lib: AtMentionLibraryKind) => {
    const el = editorRef.current;
    const fallback = el ? getEditorCaretOffsets(el) : { start: 0, end: 0 };
    const saved = triggerPosRef.current.start >= 0 ? { ...triggerPosRef.current } : fallback;
    pendingRangeRef.current = saved;
    closePopover();
    if (onOpenLibraryPicker) {
      onOpenLibraryPicker(lib, (res) => {
        if (typeof res === 'string') {
          insertTokenAt(res, pendingRangeRef.current);
          pendingRangeRef.current = { start: -1, end: -1 };
        } else {
          void applyPickedAsset(res);
        }
      });
      return;
    }
    setPickerLibrary(lib);
  };

  const handleKeyDown = (ev: React.KeyboardEvent<HTMLDivElement>) => {
    if (composingRef.current) return;
    const total = uploadedFiltered.length + librariesFiltered.length + optionsFiltered.length;
    if (mentionQuery !== null && total > 0) {
      if (ev.key === 'ArrowDown' || ev.key === 'ArrowUp') {
        ev.preventDefault();
        setActiveIndex((i) => (i + (ev.key === 'ArrowDown' ? 1 : -1) + total) % total);
        return;
      }
      if (ev.key === 'Enter' || ev.key === 'Tab') {
        ev.preventDefault();
        if (activeIndex < uploadedFiltered.length) {
          handleSelectUploaded(uploadedFiltered[activeIndex]);
        } else if (activeIndex < uploadedFiltered.length + librariesFiltered.length) {
          handleSelectLibrary(librariesFiltered[activeIndex - uploadedFiltered.length].library);
        } else {
          const opt = optionsFiltered[activeIndex - uploadedFiltered.length - librariesFiltered.length];
          if (opt) handleSelectOption(opt);
        }
        return;
      }
      if (ev.key === 'Escape') {
        ev.preventDefault();
        closePopover();
        return;
      }
    }
    if ((ev.key === 'Backspace' || ev.key === 'Delete') && editorRef.current) {
      const sel = window.getSelection();
      if (sel && sel.rangeCount > 0 && sel.isCollapsed) {
        const { anchorNode, anchorOffset } = sel;
        let targetChip: HTMLElement | null = null;
        if (ev.key === 'Backspace') {
          if (anchorNode === editorRef.current && anchorOffset > 0) {
            const prev = editorRef.current.childNodes[anchorOffset - 1] as HTMLElement | undefined;
            if (prev?.dataset?.mentionTag) targetChip = prev;
          } else if (anchorNode?.nodeType === Node.TEXT_NODE && anchorOffset === 0) {
            const prev = anchorNode.previousSibling as HTMLElement | null;
            if (prev?.dataset?.mentionTag) targetChip = prev;
          }
        } else {
          if (anchorNode === editorRef.current && anchorOffset < editorRef.current.childNodes.length) {
            const next = editorRef.current.childNodes[anchorOffset] as HTMLElement | undefined;
            if (next?.dataset?.mentionTag) targetChip = next;
          } else if (
            anchorNode?.nodeType === Node.TEXT_NODE &&
            anchorOffset === (anchorNode.textContent || '').length
          ) {
            const next = anchorNode.nextSibling as HTMLElement | null;
            if (next?.dataset?.mentionTag) targetChip = next;
          }
        }
        if (targetChip) {
          ev.preventDefault();
          targetChip.remove();
          const next = serializeEditorDom(editorRef.current);
          emitChange(next);
          detectMention();
          return;
        }
      }
    }
    if ((ev.ctrlKey || ev.metaKey) && ['v', 'c', 'x'].includes(ev.key.toLowerCase())) {
      ev.stopPropagation();
    }
  };

  const handlePaste = (ev: React.ClipboardEvent<HTMLDivElement>) => {
    ev.preventDefault();
    const el = editorRef.current;
    if (!el) return;
    const plain = ev.clipboardData.getData('text/plain').replace(/\r\n/g, '\n');
    const { start, end } = getEditorCaretOffsets(el);
    const current = serializeEditorDom(el);
    const next = `${current.slice(0, start)}${plain}${current.slice(end)}`;
    emitChange(next);
    renderDomFromValue(next, start + plain.length);
    detectMention();
  };

  const parsedRefs = useMemo(
    () => (showChips ? extractStructuredMentions(value, normalizedUploaded, effectiveOptions, hasUploadedContext) : []),
    [showChips, value, normalizedUploaded, effectiveOptions, hasUploadedContext],
  );

  const hasPopoverItems = uploadedFiltered.length + librariesFiltered.length + optionsFiltered.length > 0;
  const fixedHeightPx = Math.max(2, rows) * 22 + 18;

  return (
    <div className={`relative min-w-0 ${className}`}>
      <div
        ref={editorRef}
        contentEditable={!disabled}
        suppressContentEditableWarning
        role="textbox"
        aria-label={ariaLabel}
        aria-disabled={disabled}
        aria-multiline="true"
        data-placeholder={placeholder}
        style={{ height: `${fixedHeightPx}px`, minHeight: `${fixedHeightPx}px`, maxHeight: `${fixedHeightPx}px` }}
        onCompositionStart={() => {
          composingRef.current = true;
        }}
        onCompositionEnd={() => {
          composingRef.current = false;
          const el = editorRef.current;
          if (!el) return;
          const next = serializeEditorDom(el);
          emitChange(next);
          detectMention();
        }}
        onInput={() => {
          const el = editorRef.current;
          if (!el || composingRef.current) return;
          const next = serializeEditorDom(el);
          if (!next && el.childNodes.length > 0) {
            el.textContent = '';
          }
          emitChange(next);
          detectMention();
        }}
        onClick={() => !disabled && detectMention()}
        onKeyUp={(ev) => {
          if (!disabled && ['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(ev.key)) detectMention();
        }}
        onKeyDown={(ev) => !disabled && handleKeyDown(ev)}
        onPaste={(ev) => !disabled && handlePaste(ev)}
        onScroll={() => {
          if (mentionQuery !== null) syncAnchor();
        }}
        className={`studio-input w-full overflow-y-auto rounded-xl px-3.5 py-2.5 text-sm leading-relaxed whitespace-pre-wrap break-words outline-none [&:empty]:before:pointer-events-none [&:empty]:before:text-[var(--text-muted)] [&:empty]:before:content-[attr(data-placeholder)] ${
          disabled ? 'cursor-not-allowed opacity-60' : ''
        }`}
      />

      <div className="mt-1 flex items-center gap-1 text-[11px] text-[var(--text-muted)]">
        <AtSign className="h-3 w-3 shrink-0 text-[var(--accent)]" />
        <span className="truncate">输入 @ 随时插入本页参考素材、六大资产库（姿态/服饰/人像/白模/深度/素材库）或常用角色，芯片支持退格整块删除</span>
      </div>

      {mentionQuery !== null && anchor && (hasPopoverItems || queryLower.length > 0) && (
        <AtMentionPopover
          anchor={anchor}
          uploadedItems={uploadedFiltered}
          libraryEntries={librariesFiltered}
          optionItems={optionsFiltered}
          activeIndex={activeIndex}
          query={mentionQuery}
          onSelectUploaded={handleSelectUploaded}
          onSelectLibrary={handleSelectLibrary}
          onSelectOption={handleSelectOption}
          onHoverIndex={setActiveIndex}
          popoverRef={popoverRef}
        />
      )}

      {showChips && parsedRefs.length > 0 && (
        <div className="mt-1.5 flex flex-wrap gap-1.5">
          {parsedRefs.map((tok, i) => (
            <span
              key={`${tok.id}-${i}`}
              className={`inline-flex items-center gap-1 rounded-md border px-2 py-0.5 text-[11px] font-medium ${
                tok.missing
                  ? 'border-dashed border-[var(--status-err)] bg-[var(--status-err-soft)] text-[var(--status-err)]'
                  : tok.unbound
                    ? 'border-dashed border-[var(--border-strong)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
                    : 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
              }`}
            >
              <span>@{tok.missing ? '已移除' : MENTION_TYPE_LABEL[tok.type] ?? tok.type}</span>
              <span className="text-[var(--text-primary)]">{tok.label}</span>
            </span>
          ))}
        </div>
      )}

      <AtMentionPickerModal
        open={pickerLibrary !== null}
        initialLibrary={pickerLibrary ?? 'pose'}
        allowedLibraries={enabledLibraries}
        onClose={() => {
          setPickerLibrary(null);
          window.requestAnimationFrame(() => editorRef.current?.focus());
        }}
        onSelect={(picked) => {
          setPickerLibrary(null);
          void applyPickedAsset(picked);
        }}
      />
    </div>
  );
};


