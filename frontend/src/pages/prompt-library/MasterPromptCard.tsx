import React, { useState } from 'react';
import { ArrowUpRight, Check, ChevronDown, ChevronUp, Copy, Music, Sparkles } from 'lucide-react';
import { copyTextToClipboard } from '@/lib/clipboard';
import {
  formatLoraBadge,
  MODALITY_META,
  type MasterPromptItem,
  type PromptModality,
} from './types';

interface MasterPromptCardProps {
  item: MasterPromptItem;
  onUsePrompt: (item: MasterPromptItem) => void;
}

export const MasterPromptCard: React.FC<MasterPromptCardProps> = ({ item, onUsePrompt }) => {
  const [copiedKey, setCopiedKey] = useState<'primary' | 'secondary' | 'all' | null>(null);
  const [showNeg, setShowNeg] = useState(false);

  const modalityKey = (item.modality in MODALITY_META ? item.modality : 't2i') as Exclude<
    PromptModality,
    'all'
  >;
  const modMeta = MODALITY_META[modalityKey];
  const isMusic = modalityKey === 'music';
  const loraText = formatLoraBadge(item.recommended_lora);
  const categoryLabel = item.sub_category || item.category || '大师精选';

  // 音乐模态优先展示曲风定调 (style / prompt_en) 与结构化歌词 (lyrics / prompt_zh)；任意字段为空绝不渲染空白框
  const primaryLabel = isMusic ? '曲风定调 (Style)' : '中文提示词';
  const primaryText = (isMusic ? item.style || item.prompt_en : item.prompt_zh || '')?.trim() || '';
  const secondaryLabel = isMusic ? '结构化歌词 (Lyrics)' : 'English Prompt';
  const secondaryText = (isMusic ? item.lyrics || item.prompt_zh : item.prompt_en || '')?.trim() || '';
  const showSecondary = Boolean(secondaryText && secondaryText !== primaryText);
  const fullCopyText = [primaryText, showSecondary ? secondaryText : ''].filter(Boolean).join('\n\n');

  const handleCopy = async (key: 'primary' | 'secondary' | 'all', text: string) => {
    if (!text) return;
    if (await copyTextToClipboard(text)) {
      setCopiedKey(key);
      window.setTimeout(() => setCopiedKey(null), 1600);
    }
  };

  return (
    <article className="studio-card flex flex-col justify-between rounded-2xl p-4 transition-colors hover:border-[var(--border-strong)]">
      <div>
        <div className="flex flex-wrap items-center gap-1.5">
          <span
            className={`rounded-md border px-2 py-0.5 text-[11px] font-medium ${
              modMeta.isAvatar
                ? 'border-[var(--avatar-border)] bg-[var(--avatar-surface)] text-[var(--avatar-accent)]'
                : 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
            }`}
          >
            {modMeta.label}
          </span>
          <span className="rounded-md border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-0.5 text-[11px] text-[var(--text-secondary)]">
            {categoryLabel}
          </span>
          {isMusic && item.duration_preset && (
            <span className="inline-flex items-center gap-1 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-0.5 font-mono text-[10px] text-[var(--text-muted)]">
              <Music className="h-3 w-3 text-[var(--accent)]" />
              {item.duration_preset}
            </span>
          )}
          {loraText && (
            <span className="inline-flex items-center gap-1 rounded-md border border-[var(--border-subtle)] bg-[var(--status-ok-soft)] px-2 py-0.5 font-mono text-[10px] font-medium text-[var(--status-ok)]">
              <Sparkles className="h-3 w-3" />
              LoRA: {loraText}
            </span>
          )}
        </div>

        <h3 className="mt-2.5 text-sm font-semibold text-[var(--text-primary)]">{item.title}</h3>

        {(primaryText || showSecondary || item.negative_prompt) && (
          <div className="mt-2.5 space-y-2">
            {primaryText && (
              <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-2.5">
                <div className="mb-1 flex items-center justify-between text-[10px] font-medium text-[var(--text-muted)]">
                  <span>{primaryLabel}</span>
                  <button
                    type="button"
                    onClick={() => void handleCopy('primary', primaryText)}
                    className="inline-flex items-center gap-1 text-[var(--accent)] hover:underline"
                  >
                    {copiedKey === 'primary' ? <Check className="h-3 w-3 text-[var(--status-ok)]" /> : <Copy className="h-3 w-3" />}
                    <span>{copiedKey === 'primary' ? '已复制' : '复制'}</span>
                  </button>
                </div>
                <p className="line-clamp-3 whitespace-pre-wrap text-xs leading-relaxed text-[var(--text-primary)]">
                  {primaryText}
                </p>
              </div>
            )}

            {showSecondary && (
              <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-2.5">
                <div className="mb-1 flex items-center justify-between text-[10px] font-medium text-[var(--text-muted)]">
                  <span>{secondaryLabel}</span>
                  <button
                    type="button"
                    onClick={() => void handleCopy('secondary', secondaryText)}
                    className="inline-flex items-center gap-1 text-[var(--accent)] hover:underline"
                  >
                    {copiedKey === 'secondary' ? <Check className="h-3 w-3 text-[var(--status-ok)]" /> : <Copy className="h-3 w-3" />}
                    <span>{copiedKey === 'secondary' ? '已复制' : '复制'}</span>
                  </button>
                </div>
                <p
                  className={`whitespace-pre-wrap text-[11px] leading-relaxed text-[var(--text-secondary)] ${
                    isMusic ? 'line-clamp-4' : 'line-clamp-2 font-mono'
                  }`}
                >
                  {secondaryText}
                </p>
              </div>
            )}

            {item.negative_prompt && (
              <div>
                <button
                  type="button"
                  onClick={() => setShowNeg((prev) => !prev)}
                  className="inline-flex items-center gap-1 text-[11px] font-medium text-[var(--text-muted)] hover:text-[var(--text-primary)]"
                >
                  <span>{showNeg ? '收起负向提示词' : '查看负向提示词 (Negative)'}</span>
                  {showNeg ? <ChevronUp className="h-3 w-3" /> : <ChevronDown className="h-3 w-3" />}
                </button>
                {showNeg && (
                  <p className="mt-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-input)] px-2.5 py-2 font-mono text-[11px] text-[var(--text-muted)]">
                    {item.negative_prompt}
                  </p>
                )}
              </div>
            )}
          </div>
        )}
      </div>

      <div className="mt-4 flex items-center justify-between gap-2 border-t border-[var(--border-subtle)] pt-3">
        <button
          type="button"
          disabled={!fullCopyText}
          onClick={() => void handleCopy('all', fullCopyText)}
          className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1.5 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--border-strong)] disabled:opacity-50"
        >
          {copiedKey === 'all' ? <Check className="h-3.5 w-3.5 text-[var(--status-ok)]" /> : <Copy className="h-3.5 w-3.5" />}
          <span>{copiedKey === 'all' ? '复制成功' : '一键复制'}</span>
        </button>

        <button
          type="button"
          onClick={() => onUsePrompt(item)}
          className="inline-flex items-center gap-1 rounded-lg bg-[var(--accent)] px-3 py-1.5 text-xs font-medium text-[var(--accent-fg)] transition-colors hover:bg-[var(--accent-hover)]"
        >
          <span>{modMeta.actionLabel}</span>
          <ArrowUpRight className="h-3.5 w-3.5" />
        </button>
      </div>
    </article>
  );
};
