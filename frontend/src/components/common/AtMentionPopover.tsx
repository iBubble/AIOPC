import React, { useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { AtSign, Film, FolderKanban, Mic, UserRound } from 'lucide-react';
import { toThumbnailUrl } from '@/lib/mediaUrl';
import type { CaretViewportRect } from '@/lib/textareaCaret';
import type { MentionOption } from '@/types/api';

export const MENTION_TYPE_LABEL: Record<MentionOption['type'], string> = {
  character: '角色',
  asset: '素材',
  motion: '动作白模',
  voice: '音色',
};

interface AtMentionPopoverProps {
  anchor: CaretViewportRect;
  options: MentionOption[];
  activeIndex: number;
  onSelect: (opt: MentionOption) => void;
  onHoverIndex: (idx: number) => void;
  popoverRef: React.MutableRefObject<HTMLDivElement | null>;
}

const MentionThumb: React.FC<{ option: MentionOption }> = ({ option }) => {
  const [failed, setFailed] = useState(false);
  const raw = (option.thumbnail_url ?? '').trim();
  const normalized = raw ? (/^(https?:\/\/|data:|blob:|\/)/i.test(raw) ? raw : `/${raw}`) : '';
  const src = normalized ? toThumbnailUrl(normalized) : '';
  if (src && !failed) {
    return (
      <img
        src={src}
        alt={option.label}
        loading="lazy"
        onError={() => setFailed(true)}
        className="h-7 w-7 shrink-0 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-input)] object-cover"
      />
    );
  }
  const icon =
    option.type === 'character' ? (
      <UserRound className="h-3.5 w-3.5 text-[var(--avatar-accent)]" />
    ) : option.type === 'motion' ? (
      <Film className="h-3.5 w-3.5 text-[var(--accent)]" />
    ) : option.type === 'voice' ? (
      <Mic className="h-3.5 w-3.5 text-[var(--status-ok)]" />
    ) : (
      <FolderKanban className="h-3.5 w-3.5 text-[var(--status-warn)]" />
    );
  return (
    <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-md border border-[var(--border-subtle)] bg-[var(--bg-elevated)]">
      {icon}
    </span>
  );
};

/** 挂载于 document.body 的 Portal @ 提及浮层：精准锚定 @ 光标处，默认向上扩展不被底边裁剪 */
export const AtMentionPopover: React.FC<AtMentionPopoverProps> = ({
  anchor,
  options,
  activeIndex,
  onSelect,
  onHoverIndex,
  popoverRef,
}) => {
  const itemRefs = useRef<Array<HTMLButtonElement | null>>([]);

  useEffect(() => {
    itemRefs.current[activeIndex]?.scrollIntoView({ block: 'nearest' });
  }, [activeIndex, options.length]);

  const vw = typeof window !== 'undefined' ? window.innerWidth : 1280;
  const vh = typeof window !== 'undefined' ? window.innerHeight : 800;
  const popupWidth = Math.min(360, Math.max(240, vw - 24));
  const left = Math.max(12, Math.min(anchor.left, vw - popupWidth - 12));
  const openUpward = anchor.top >= 180;

  const style: React.CSSProperties = openUpward
    ? {
        position: 'fixed',
        zIndex: 9999,
        left,
        width: popupWidth,
        bottom: Math.max(12, vh - anchor.top + 8),
        maxHeight: Math.min(320, Math.max(120, anchor.top - 20)),
      }
    : {
        position: 'fixed',
        zIndex: 9999,
        left,
        width: popupWidth,
        top: Math.min(vh - 140, anchor.bottom + 6),
        maxHeight: Math.min(320, Math.max(120, vh - anchor.bottom - 16)),
      };

  return createPortal(
    <div
      ref={popoverRef}
      style={style}
      role="listbox"
      aria-label="@ 资产引用候选项"
      className="flex flex-col overflow-hidden rounded-xl border border-[var(--border-strong)] bg-[var(--bg-surface)] shadow-[var(--shadow-popover)]"
    >
      <div className="flex shrink-0 items-center justify-between gap-2 border-b border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1.5 text-[11px] font-medium text-[var(--text-muted)]">
        <span className="inline-flex items-center gap-1.5">
          <AtSign className="h-3 w-3 text-[var(--accent)]" />
          <span>引用角色 / 素材 / 白模</span>
        </span>
        <span className="font-mono text-[10px]">↑↓ Enter</span>
      </div>
      <div className="flex-1 overflow-y-auto p-1.5 space-y-0.5">
        {options.map((opt, idx) => (
          <button
            key={`${opt.type}:${opt.id}`}
            ref={(el) => {
              itemRefs.current[idx] = el;
            }}
            type="button"
            role="option"
            aria-selected={idx === activeIndex}
            onMouseEnter={() => onHoverIndex(idx)}
            onMouseDown={(ev) => {
              ev.preventDefault();
              onSelect(opt);
            }}
            className={`flex w-full items-center gap-2.5 rounded-lg px-2 py-1.5 text-left text-xs transition-colors ${
              idx === activeIndex
                ? 'bg-[var(--accent-soft)] text-[var(--text-primary)]'
                : 'text-[var(--text-secondary)] hover:bg-[var(--bg-hover)]'
            }`}
          >
            <MentionThumb option={opt} />
            <div className="min-w-0 flex-1">
              <div className="flex items-center gap-1.5">
                <span className="truncate font-medium text-[var(--text-primary)]">{opt.label}</span>
                <span className="shrink-0 rounded bg-[var(--bg-elevated)] px-1.5 py-0.5 text-[10px] text-[var(--text-muted)]">
                  {MENTION_TYPE_LABEL[opt.type]}
                </span>
              </div>
              {opt.subtitle && (
                <div className="truncate text-[10px] text-[var(--text-muted)]">{opt.subtitle}</div>
              )}
            </div>
          </button>
        ))}
      </div>
    </div>,
    document.body,
  );
};
