import React, { useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { AtSign, Film, FolderKanban, Image as ImageIcon, Library, Mic, Sparkles, UserRound } from 'lucide-react';
import type { MentionOption } from '@/types/api';
import {
  MENTION_TYPE_LABEL,
  resolveMediaThumbUrl,
  type AtMentionLibraryKind,
  type LibraryEntryMeta,
  type NormalizedUploadedMedia,
} from './atMentionUtils';

export { MENTION_TYPE_LABEL };

export type PopoverFlatEntry =
  | { section: 'uploaded'; key: string; media: NormalizedUploadedMedia }
  | { section: 'library'; key: string; lib: LibraryEntryMeta }
  | { section: 'option'; key: string; option: MentionOption };

interface AtMentionPopoverProps {
  anchor: { left: number; top: number; bottom: number; width: number };
  uploadedItems: NormalizedUploadedMedia[];
  libraryEntries: LibraryEntryMeta[];
  optionItems: MentionOption[];
  activeIndex: number;
  query: string;
  onSelectUploaded: (item: NormalizedUploadedMedia) => void;
  onSelectLibrary: (lib: AtMentionLibraryKind) => void;
  onSelectOption: (opt: MentionOption) => void;
  onHoverIndex: (idx: number) => void;
  popoverRef: React.MutableRefObject<HTMLDivElement | null>;
}

const ItemThumb: React.FC<{ src?: string; kind: 'image' | 'video' | 'audio'; type?: string }> = ({ src, kind, type }) => {
  const [failed, setFailed] = useState(false);
  const resolved = resolveMediaThumbUrl(src);
  if (resolved && !failed && kind !== 'audio') {
    return (
      <img
        src={resolved}
        alt=""
        loading="lazy"
        onError={() => setFailed(true)}
        className="h-7 w-7 shrink-0 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-input)] object-cover"
      />
    );
  }
  const Icon =
    type === 'character'
      ? UserRound
      : kind === 'video' || type === 'motion'
        ? Film
        : kind === 'audio' || type === 'voice'
          ? Mic
          : type === 'asset'
            ? FolderKanban
            : ImageIcon;
  return (
    <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-md border border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--accent)]">
      <Icon className="h-3.5 w-3.5" />
    </span>
  );
};

/** 三区融合 @ 提及浮层：① 本页已上传素材 ② 六大资产库直达入口 ③ 常用角色/素材 */
export const AtMentionPopover: React.FC<AtMentionPopoverProps> = ({
  anchor,
  uploadedItems,
  libraryEntries,
  optionItems,
  activeIndex,
  query,
  onSelectUploaded,
  onSelectLibrary,
  onSelectOption,
  onHoverIndex,
  popoverRef,
}) => {
  const itemRefs = useRef<Array<HTMLButtonElement | null>>([]);
  const totalCount = uploadedItems.length + libraryEntries.length + optionItems.length;

  useEffect(() => {
    itemRefs.current[activeIndex]?.scrollIntoView({ block: 'nearest' });
  }, [activeIndex, totalCount]);

  const vw = typeof window !== 'undefined' ? window.innerWidth : 1280;
  const vh = typeof window !== 'undefined' ? window.innerHeight : 800;
  const popupWidth = Math.min(390, Math.max(280, vw - 24));
  const left = Math.max(12, Math.min(anchor.left, vw - popupWidth - 12));
  const spaceBelow = vh - anchor.bottom;
  const openUpward = spaceBelow < 240 && anchor.top >= 200;

  const style: React.CSSProperties = openUpward
    ? {
        position: 'fixed',
        zIndex: 9999,
        left,
        width: popupWidth,
        bottom: Math.max(12, vh - anchor.top + 6),
        maxHeight: Math.min(360, Math.max(140, anchor.top - 18)),
      }
    : {
        position: 'fixed',
        zIndex: 9999,
        left,
        width: popupWidth,
        top: Math.min(vh - 150, anchor.bottom + 6),
        maxHeight: Math.min(360, Math.max(140, vh - anchor.bottom - 18)),
      };

  let runningIdx = -1;

  return createPortal(
    <div
      ref={popoverRef}
      style={style}
      role="listbox"
      aria-label="@ 资产引用三区选单"
      className="flex flex-col overflow-hidden rounded-xl border border-[var(--border-strong)] bg-[var(--bg-surface)] shadow-[var(--shadow-popover)]"
    >
      <div className="flex shrink-0 items-center justify-between gap-2 border-b border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-[11px] font-medium text-[var(--text-muted)]">
        <span className="inline-flex items-center gap-1.5 text-[var(--text-primary)]">
          <AtSign className="h-3.5 w-3.5 text-[var(--accent)]" />
          <span>引用素材与六大资产库</span>
          {query && <span className="rounded bg-[var(--accent-soft)] px-1.5 py-0.5 font-mono text-[10px] text-[var(--accent)]">{query}</span>}
        </span>
        <span className="font-mono text-[10px]">↑↓ Enter / Esc</span>
      </div>

      <div className="flex-1 space-y-2 overflow-y-auto p-1.5">
        {uploadedItems.length > 0 && (
          <div className="space-y-0.5">
            <div className="px-2 py-0.5 text-[10px] font-semibold uppercase tracking-wider text-[var(--text-muted)]">
              ① 本页已上传素材 ({uploadedItems.length})
            </div>
            {uploadedItems.map((m) => {
              const idx = ++runningIdx;
              const active = idx === activeIndex;
              return (
                <button
                  key={`up-${m.kind}-${m.index}-${m.assetId ?? m.id ?? idx}`}
                  ref={(el) => {
                    itemRefs.current[idx] = el;
                  }}
                  type="button"
                  role="option"
                  aria-selected={active}
                  onMouseEnter={() => onHoverIndex(idx)}
                  onMouseDown={(ev) => {
                    ev.preventDefault();
                    onSelectUploaded(m);
                  }}
                  className={`flex w-full items-center gap-2.5 rounded-lg px-2 py-1.5 text-left text-xs transition-colors ${
                    active ? 'bg-[var(--accent-soft)] text-[var(--text-primary)]' : 'text-[var(--text-secondary)] hover:bg-[var(--bg-hover)]'
                  }`}
                >
                  <ItemThumb src={m.resolvedThumb} kind={m.kind} />
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-1.5">
                      <span className="shrink-0 rounded bg-[var(--accent-soft)] px-1.5 py-0.5 font-mono text-[10px] font-semibold text-[var(--accent)]">
                        {m.slotCode}
                      </span>
                      <span className="truncate font-medium text-[var(--text-primary)]">{m.label}</span>
                    </div>
                  </div>
                </button>
              );
            })}
          </div>
        )}

        {libraryEntries.length > 0 && (
          <div className="space-y-0.5">
            <div className="flex items-center gap-1 px-2 py-0.5 text-[10px] font-semibold uppercase tracking-wider text-[var(--text-muted)]">
              <Library className="h-3 w-3 text-[var(--accent)]" />
              <span>② 六大资产库直达选图</span>
            </div>
            {libraryEntries.map((lib) => {
              const idx = ++runningIdx;
              const active = idx === activeIndex;
              return (
                <button
                  key={`lib-${lib.library}`}
                  ref={(el) => {
                    itemRefs.current[idx] = el;
                  }}
                  type="button"
                  role="option"
                  aria-selected={active}
                  onMouseEnter={() => onHoverIndex(idx)}
                  onMouseDown={(ev) => {
                    ev.preventDefault();
                    onSelectLibrary(lib.library);
                  }}
                  className={`flex w-full items-center justify-between gap-2 rounded-lg px-2 py-1.5 text-left text-xs transition-colors ${
                    active ? 'bg-[var(--accent-soft)] text-[var(--text-primary)]' : 'text-[var(--text-secondary)] hover:bg-[var(--bg-hover)]'
                  }`}
                >
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-1.5">
                      <span className="font-semibold text-[var(--text-primary)]">{lib.label}</span>
                      <span className="rounded bg-[var(--bg-elevated)] px-1.5 py-0.5 text-[10px] text-[var(--accent)]">{lib.badge}</span>
                    </div>
                    <div className="truncate text-[10px] text-[var(--text-muted)]">{lib.description}</div>
                  </div>
                  <span className="shrink-0 font-mono text-[10px] text-[var(--text-muted)]">打开 →</span>
                </button>
              );
            })}
          </div>
        )}

        {optionItems.length > 0 && (
          <div className="space-y-0.5">
            <div className="flex items-center gap-1 px-2 py-0.5 text-[10px] font-semibold uppercase tracking-wider text-[var(--text-muted)]">
              <Sparkles className="h-3 w-3 text-[var(--accent)]" />
              <span>③ 常用角色与素材 ({optionItems.length})</span>
            </div>
            {optionItems.map((opt) => {
              const idx = ++runningIdx;
              const active = idx === activeIndex;
              const kind = opt.type === 'motion' ? 'video' : opt.type === 'voice' ? 'audio' : 'image';
              return (
                <button
                  key={`opt-${opt.type}-${opt.id}`}
                  ref={(el) => {
                    itemRefs.current[idx] = el;
                  }}
                  type="button"
                  role="option"
                  aria-selected={active}
                  onMouseEnter={() => onHoverIndex(idx)}
                  onMouseDown={(ev) => {
                    ev.preventDefault();
                    onSelectOption(opt);
                  }}
                  className={`flex w-full items-center gap-2.5 rounded-lg px-2 py-1.5 text-left text-xs transition-colors ${
                    active ? 'bg-[var(--accent-soft)] text-[var(--text-primary)]' : 'text-[var(--text-secondary)] hover:bg-[var(--bg-hover)]'
                  }`}
                >
                  <ItemThumb src={opt.thumbnail_url} kind={kind} type={opt.type} />
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-1.5">
                      <span className="truncate font-medium text-[var(--text-primary)]">{opt.label}</span>
                      <span className="shrink-0 rounded bg-[var(--bg-elevated)] px-1.5 py-0.5 text-[10px] text-[var(--text-muted)]">
                        {MENTION_TYPE_LABEL[opt.type] ?? opt.type}
                      </span>
                    </div>
                    {opt.subtitle && <div className="truncate text-[10px] text-[var(--text-muted)]">{opt.subtitle}</div>}
                  </div>
                </button>
              );
            })}
          </div>
        )}

        {totalCount === 0 && (
          <div className="px-3 py-5 text-center text-xs text-[var(--text-muted)]">
            未找到匹配「{query}」的素材或资产库，可更换关键词或先上传参考素材。
          </div>
        )}
      </div>
    </div>,
    document.body,
  );
};
