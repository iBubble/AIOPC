import React, { useEffect, useState } from 'react';
import { ArrowRight, Check, ShieldCheck, Sparkles, X } from 'lucide-react';
import { useEscapeKey } from '@/lib/useEscapeKey';
import type { PolishStyleResult } from './types';

interface PolishStyleModalProps {
  open: boolean;
  result: PolishStyleResult | null;
  onClose: () => void;
  onConfirm: (polishedStyle: string) => void;
}

/**
 * 曲风本地整理前后对比预览弹窗：
 * 明确保障仅整理曲风/乐器/人声编排，绝不改动用户原歌词一字。
 */
export const PolishStyleModal: React.FC<PolishStyleModalProps> = ({
  open,
  result,
  onClose,
  onConfirm,
}) => {
  const [draft, setDraft] = useState('');

  useEffect(() => {
    if (result) setDraft(result.polishedStyle);
  }, [result]);

  useEscapeKey(Boolean(open && result), onClose);

  if (!open || !result) return null;

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] p-4 backdrop-blur-sm"
      role="dialog"
      aria-modal="true"
      aria-labelledby="polish-style-title"
      onClick={onClose}
    >
      <div
        onClick={(e) => e.stopPropagation()}
        className="w-full max-w-2xl rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] shadow-[var(--shadow-popover)]"
      >
        <div className="flex items-center justify-between border-b border-[var(--border-subtle)] px-5 py-4">
          <div className="flex items-center gap-2">
            <span className="flex h-8 w-8 items-center justify-center rounded-lg bg-[var(--accent-soft)] text-[var(--accent)]">
              <Sparkles className="h-4 w-4" />
            </span>
            <div>
              <h3 id="polish-style-title" className="text-sm font-semibold text-[var(--text-primary)]">
                曲风整理前后对比预览
              </h3>
              <p className="text-xs text-[var(--text-muted)]">
                标准化 YuE2-3B 乐器、节奏、人声与氛围标签，提升成曲稳定性
              </p>
            </div>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="关闭弹窗"
            className="rounded-lg p-1.5 text-[var(--text-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="space-y-4 p-5">
          {/* 歌词零改动保护声明 */}
          <div className="flex items-start gap-2.5 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3.5 py-2.5 text-xs text-[var(--text-primary)]">
            <ShieldCheck className="mt-0.5 h-4 w-4 shrink-0 text-[var(--accent)]" />
            <span>
              <strong>原歌词零改动保证：</strong>本操作仅整理曲风、乐器配器、BPM 与人声质感描述，
              <strong>绝不会修改歌词编辑器中的任何字符或段落标签</strong>。
            </span>
          </div>

          <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5">
              <div className="mb-2 flex items-center justify-between">
                <span className="text-[11px] font-semibold tracking-wider text-[var(--text-muted)] uppercase">
                  整理前 · 原始描述
                </span>
              </div>
              <p className="min-h-[108px] whitespace-pre-wrap text-xs leading-relaxed text-[var(--text-secondary)]">
                {result.originalStyle || '（未填写原始曲风）'}
              </p>
            </div>

            <div className="rounded-xl border border-[var(--accent-border)] bg-[var(--bg-elevated)] p-3.5">
              <div className="mb-2 flex items-center justify-between">
                <span className="inline-flex items-center gap-1 text-[11px] font-semibold tracking-wider text-[var(--accent)] uppercase">
                  <ArrowRight className="h-3 w-3" />
                  整理后 · 推荐曲风（可微调）
                </span>
              </div>
              <textarea
                value={draft}
                onChange={(e) => setDraft(e.target.value)}
                rows={5}
                className="studio-input w-full resize-none rounded-lg p-2.5 text-xs leading-relaxed"
              />
            </div>
          </div>

          {result.tags.length > 0 && (
            <div className="flex flex-wrap items-center gap-1.5">
              <span className="text-[11px] text-[var(--text-muted)]">提取标签：</span>
              {result.tags.map((tag) => (
                <span
                  key={tag}
                  className="rounded-md border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-0.5 font-mono text-[11px] text-[var(--text-secondary)]"
                >
                  {tag}
                </span>
              ))}
            </div>
          )}

          {result.notes && (
            <p className="text-xs text-[var(--text-secondary)]">整理说明：{result.notes}</p>
          )}
        </div>

        <div className="flex items-center justify-end gap-2 border-t border-[var(--border-subtle)] px-5 py-3.5">
          <button
            type="button"
            onClick={onClose}
            className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-1.5 text-xs font-medium text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
          >
            保留原曲风
          </button>
          <button
            type="button"
            onClick={() => onConfirm(draft.trim() || result.polishedStyle)}
            className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--accent)] px-4 py-1.5 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
          >
            <Check className="h-3.5 w-3.5" />
            <span>确认回填曲风</span>
          </button>
        </div>
      </div>
    </div>
  );
};
