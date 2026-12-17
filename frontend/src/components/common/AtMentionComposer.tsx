import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { measureTextareaCaretViewportRect, type CaretViewportRect } from '@/lib/textareaCaret';
import type { MentionOption } from '@/types/api';
import { AtMentionPopover, MENTION_TYPE_LABEL } from './AtMentionPopover';

const DEFAULT_MENTIONS: MentionOption[] = [
  { id: 'chr_studio_01', type: 'character', label: '主理人形象·林夏', subtitle: '角色库 · 正面半身' },
  { id: 'chr_studio_02', type: 'character', label: '商务讲师·陈墨', subtitle: '角色库 · 3/4 视角' },
  { id: 'mot_orbit_01', type: 'motion', label: '标准口播手势白模', subtitle: '动作库 · 12s 已验收' },
  { id: 'ast_prod_01', type: 'asset', label: '旗舰礼盒主图', subtitle: '素材库 · 2048×2048' },
  { id: 'voc_shared_01', type: 'voice', label: '磁性解说男声', subtitle: '共享音色库' },
];

const TOKEN_REGEX = /@\[(character|asset|motion|voice):([^|\]]+)\|([^\]]+)\]/g;

interface AtMentionComposerProps {
  value: string;
  onChange: (nextValue: string) => void;
  options?: MentionOption[];
  placeholder?: string;
  rows?: number;
  disabled?: boolean;
}

/**
 * 结构化 @ 资产引用编辑器：在 @ 光标处向上浮出 Portal 选单，插入 @[type:id|label] 令牌
 */
export const AtMentionComposer: React.FC<AtMentionComposerProps> = ({
  value,
  onChange,
  options = DEFAULT_MENTIONS,
  placeholder = '输入提示词，键入 @ 可快速引入角色库、素材库或白模动作资产...',
  rows = 4,
  disabled = false,
}) => {
  const textareaRef = useRef<HTMLTextAreaElement | null>(null);
  const popoverRef = useRef<HTMLDivElement | null>(null);
  const [mentionQuery, setMentionQuery] = useState<string | null>(null);
  const [triggerIndex, setTriggerIndex] = useState<number>(-1);
  const [activeIndex, setActiveIndex] = useState<number>(0);
  const [anchor, setAnchor] = useState<CaretViewportRect | null>(null);

  const filtered = useMemo(() => {
    if (mentionQuery === null) return [];
    const q = mentionQuery.trim().toLowerCase();
    if (!q) return options;
    return options.filter((o) =>
      `${o.label} ${o.subtitle ?? ''} ${MENTION_TYPE_LABEL[o.type]}`.toLowerCase().includes(q),
    );
  }, [mentionQuery, options]);

  const parsedTokens = useMemo(() => {
    const found: { type: MentionOption['type']; id: string; label: string }[] = [];
    for (const match of value.matchAll(TOKEN_REGEX)) {
      found.push({ type: match[1] as MentionOption['type'], id: match[2], label: match[3] });
    }
    return found;
  }, [value]);

  const updateAnchor = useCallback((atPos: number) => {
    const el = textareaRef.current;
    if (!el || atPos < 0) return;
    setAnchor(measureTextareaCaretViewportRect(el, atPos));
  }, []);

  const detectMention = useCallback(
    (text: string, caret: number) => {
      const before = text.slice(0, caret);
      const atPos = before.lastIndexOf('@');
      if (atPos < 0) {
        setMentionQuery(null);
        return;
      }
      const prevChar = atPos > 0 ? before[atPos - 1] : ' ';
      const fragment = before.slice(atPos + 1);
      if ((!/\s/.test(prevChar) && atPos !== 0) || /[\s[\]]/.test(fragment)) {
        setMentionQuery(null);
        return;
      }
      setTriggerIndex(atPos);
      setMentionQuery(fragment);
      setActiveIndex(0);
      window.requestAnimationFrame(() => updateAnchor(atPos));
    },
    [updateAnchor],
  );

  useEffect(() => {
    if (mentionQuery === null || triggerIndex < 0) return;
    const sync = () => updateAnchor(triggerIndex);
    const onMouseDown = (ev: MouseEvent) => {
      const target = ev.target as Node | null;
      if (textareaRef.current?.contains(target) || popoverRef.current?.contains(target)) return;
      setMentionQuery(null);
    };
    window.addEventListener('resize', sync);
    window.addEventListener('scroll', sync, true);
    document.addEventListener('mousedown', onMouseDown);
    return () => {
      window.removeEventListener('resize', sync);
      window.removeEventListener('scroll', sync, true);
      document.removeEventListener('mousedown', onMouseDown);
    };
  }, [mentionQuery, triggerIndex, updateAnchor]);

  const insertOption = (opt: MentionOption) => {
    const el = textareaRef.current;
    const caret = el?.selectionStart ?? value.length;
    const token = `@[${opt.type}:${opt.id}|${opt.label}] `;
    const start = triggerIndex >= 0 ? triggerIndex : caret;
    const next = `${value.slice(0, start)}${token}${value.slice(caret)}`;
    onChange(next);
    setMentionQuery(null);
    window.setTimeout(() => {
      if (!el) return;
      const pos = start + token.length;
      el.focus();
      el.setSelectionRange(pos, pos);
    }, 0);
  };

  const handleKeyDown = (ev: React.KeyboardEvent<HTMLTextAreaElement>) => {
    if (mentionQuery === null || filtered.length === 0) return;
    if (ev.key === 'ArrowDown') {
      ev.preventDefault();
      setActiveIndex((i) => (i + 1) % filtered.length);
    } else if (ev.key === 'ArrowUp') {
      ev.preventDefault();
      setActiveIndex((i) => (i - 1 + filtered.length) % filtered.length);
    } else if (ev.key === 'Enter' || ev.key === 'Tab') {
      ev.preventDefault();
      insertOption(filtered[activeIndex]);
    } else if (ev.key === 'Escape') {
      ev.preventDefault();
      setMentionQuery(null);
    }
  };

  return (
    <div className="relative">
      <textarea
        ref={textareaRef}
        rows={rows}
        disabled={disabled}
        value={value}
        placeholder={placeholder}
        onChange={(e) => {
          onChange(e.target.value);
          detectMention(e.target.value, e.target.selectionStart ?? e.target.value.length);
        }}
        onClick={(e) => {
          detectMention(e.currentTarget.value, e.currentTarget.selectionStart ?? e.currentTarget.value.length);
        }}
        onKeyUp={(e) => {
          if (['ArrowUp', 'ArrowDown', 'Enter', 'Tab', 'Escape'].includes(e.key)) return;
          detectMention(e.currentTarget.value, e.currentTarget.selectionStart ?? e.currentTarget.value.length);
        }}
        onScroll={() => {
          if (mentionQuery !== null && triggerIndex >= 0) updateAnchor(triggerIndex);
        }}
        onKeyDown={handleKeyDown}
        className="studio-input w-full resize-y rounded-xl px-3.5 py-2.5 text-sm leading-relaxed placeholder:text-[var(--text-muted)]"
      />

      {mentionQuery !== null && filtered.length > 0 && anchor && (
        <AtMentionPopover
          anchor={anchor}
          options={filtered}
          activeIndex={activeIndex}
          onSelect={insertOption}
          onHoverIndex={setActiveIndex}
          popoverRef={popoverRef}
        />
      )}

      {parsedTokens.length > 0 && (
        <div className="mt-2 flex flex-wrap gap-1.5">
          {parsedTokens.map((tok, i) => (
            <span
              key={`${tok.id}-${i}`}
              className="inline-flex items-center gap-1 rounded-md border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2 py-0.5 text-[11px] font-medium text-[var(--accent)]"
            >
              <span>@{MENTION_TYPE_LABEL[tok.type]}</span>
              <span className="text-[var(--text-primary)]">{tok.label}</span>
            </span>
          ))}
        </div>
      )}
    </div>
  );
};
