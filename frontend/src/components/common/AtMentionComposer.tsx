import React, { useMemo, useRef, useState } from 'react';
import { AtSign, Film, FolderKanban, Mic, UserRound } from 'lucide-react';
import type { MentionOption } from '@/types/api';

const DEFAULT_MENTIONS: MentionOption[] = [
  { id: 'chr_studio_01', type: 'character', label: '主理人形象·林夏', subtitle: '角色库 · 正面半身' },
  { id: 'chr_studio_02', type: 'character', label: '商务讲师·陈墨', subtitle: '角色库 · 3/4 视角' },
  { id: 'mot_orbit_01', type: 'motion', label: '标准口播手势白模', subtitle: '动作库 · 12s 已验收' },
  { id: 'ast_prod_01', type: 'asset', label: '旗舰礼盒主图', subtitle: '素材库 · 2048×2048' },
  { id: 'voc_shared_01', type: 'voice', label: '磁性解说男声', subtitle: '共享音色库' },
];

const TYPE_LABEL: Record<MentionOption['type'], string> = {
  character: '角色',
  asset: '素材',
  motion: '动作白模',
  voice: '音色',
};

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
 * 结构化 @ 资产引用编辑器：键入 @ 弹出角色/素材/动作白模选择器，插入 @[type:id|label] 令牌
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
  const [mentionQuery, setMentionQuery] = useState<string | null>(null);
  const [triggerIndex, setTriggerIndex] = useState<number>(-1);
  const [activeIndex, setActiveIndex] = useState<number>(0);

  const filtered = useMemo(() => {
    if (mentionQuery === null) return [];
    const q = mentionQuery.trim().toLowerCase();
    if (!q) return options;
    return options.filter((o) => `${o.label} ${o.subtitle ?? ''} ${TYPE_LABEL[o.type]}`.toLowerCase().includes(q));
  }, [mentionQuery, options]);

  const parsedTokens = useMemo(() => {
    const found: { type: MentionOption['type']; id: string; label: string }[] = [];
    for (const match of value.matchAll(TOKEN_REGEX)) {
      found.push({ type: match[1] as MentionOption['type'], id: match[2], label: match[3] });
    }
    return found;
  }, [value]);

  const detectMention = (text: string, caret: number) => {
    const before = text.slice(0, caret);
    const atPos = before.lastIndexOf('@');
    if (atPos < 0) {
      setMentionQuery(null);
      return;
    }
    const prevChar = atPos > 0 ? before[atPos - 1] : ' ';
    const fragment = before.slice(atPos + 1);
    if ((!/\s/.test(prevChar) && atPos !== 0) || /[\s\[\]]/.test(fragment)) {
      setMentionQuery(null);
      return;
    }
    setTriggerIndex(atPos);
    setMentionQuery(fragment);
    setActiveIndex(0);
  };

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

  const renderTypeIcon = (type: MentionOption['type']) => {
    if (type === 'character') return <UserRound className="h-3.5 w-3.5 text-[var(--avatar-accent)]" />;
    if (type === 'motion') return <Film className="h-3.5 w-3.5 text-[var(--accent)]" />;
    if (type === 'voice') return <Mic className="h-3.5 w-3.5 text-[var(--status-ok)]" />;
    return <FolderKanban className="h-3.5 w-3.5 text-[var(--status-warn)]" />;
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
        onKeyDown={handleKeyDown}
        className="studio-input w-full resize-y rounded-xl px-3.5 py-2.5 text-sm leading-relaxed placeholder:text-[var(--text-muted)]"
      />

      {mentionQuery !== null && filtered.length > 0 && (
        <div className="absolute left-0 right-0 top-full z-30 mt-1.5 max-h-56 overflow-y-auto rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-1.5 shadow-[var(--shadow-popover)]">
          <div className="mb-1 flex items-center gap-1.5 px-2 py-1 text-[11px] font-medium text-[var(--text-muted)]">
            <AtSign className="h-3 w-3 text-[var(--accent)]" />
            <span>引用角色 / 素材 / 动作白模（↑↓ 选择，Enter 插入）</span>
          </div>
          {filtered.map((opt, idx) => (
            <button
              key={`${opt.type}:${opt.id}`}
              type="button"
              onMouseDown={(ev) => {
                ev.preventDefault();
                insertOption(opt);
              }}
              className={`flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-xs transition-colors ${
                idx === activeIndex
                  ? 'bg-[var(--accent-soft)] text-[var(--text-primary)]'
                  : 'text-[var(--text-secondary)] hover:bg-[var(--bg-hover)]'
              }`}
            >
              {renderTypeIcon(opt.type)}
              <span className="font-medium text-[var(--text-primary)]">{opt.label}</span>
              <span className="rounded bg-[var(--bg-elevated)] px-1.5 py-0.5 text-[10px] text-[var(--text-muted)]">
                {TYPE_LABEL[opt.type]}
              </span>
              {opt.subtitle && <span className="ml-auto truncate text-[11px] text-[var(--text-muted)]">{opt.subtitle}</span>}
            </button>
          ))}
        </div>
      )}

      {parsedTokens.length > 0 && (
        <div className="mt-2 flex flex-wrap gap-1.5">
          {parsedTokens.map((tok, i) => (
            <span
              key={`${tok.id}-${i}`}
              className="inline-flex items-center gap-1 rounded-md border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2 py-0.5 text-[11px] font-medium text-[var(--accent)]"
            >
              <span>@{TYPE_LABEL[tok.type]}</span>
              <span className="text-[var(--text-primary)]">{tok.label}</span>
            </span>
          ))}
        </div>
      )}
    </div>
  );
};
