import React, { useEffect, useState } from 'react';
import { Loader2, Sparkles, Wand2, X } from 'lucide-react';
import { useEscapeKey } from '@/lib/useEscapeKey';
import type { EcommerceSlotEx } from './EcommerceConfig';

interface EcommerceSlotRegenerateModalProps {
  open: boolean;
  projectName: string;
  slot: EcommerceSlotEx | null;
  slotImageUrl: string;
  submitting: boolean;
  errorMsg: string | null;
  onClose: () => void;
  onSubmit: (slot: EcommerceSlotEx, prompt: string) => Promise<void>;
}

const QUICK_HINTS = [
  '强化商品主体质感与边缘锐度，保持商标文字清晰无变形',
  '增大构图四周留白安全区，背景更干净克制以便排版',
  '采用柔和自然商业摄影布光，突出真实材质纹理',
  '调整主体比例居中稳定，避免边缘裁切或多余配件',
];

/** 单张电商槽位重绘 / 微调提示词弹窗 */
export const EcommerceSlotRegenerateModal: React.FC<EcommerceSlotRegenerateModalProps> = ({
  open,
  projectName,
  slot,
  slotImageUrl,
  submitting,
  errorMsg,
  onClose,
  onSubmit,
}) => {
  const [prompt, setPrompt] = useState('');

  useEscapeKey(open, onClose);

  useEffect(() => {
    if (!open || !slot) return;
    const initial =
      slot.custom_prompt ||
      slot.prompt ||
      `保持「${projectName}」商品母图外观、比例、颜色与标识完全一致，优化「${slot.title}」的构图与商业光影质感。`;
    setPrompt(initial);
  }, [open, slot, projectName]);

  if (!open || !slot) return null;

  const appendHint = (hint: string) => {
    setPrompt((prev) => {
      const trimmed = prev.trim();
      if (!trimmed) return hint;
      return trimmed.includes(hint) ? trimmed : `${trimmed}\n补充微调：${hint}`;
    });
  };

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label="单张重绘与微调提示词"
      className="fixed inset-0 z-[75] flex items-center justify-center bg-[var(--bg-overlay)] p-4 backdrop-blur-sm"
      onClick={onClose}
    >
      <div
        onClick={(e) => e.stopPropagation()}
        className="studio-card w-full max-w-2xl overflow-hidden rounded-2xl border border-[var(--border-strong)] bg-[var(--bg-surface)] shadow-[var(--shadow-popover)]"
      >
        <div className="flex items-center justify-between border-b border-[var(--border-subtle)] px-5 py-3.5">
          <div className="flex items-center gap-2">
            <Wand2 className="h-4 w-4 text-[var(--accent)]" />
            <div>
              <h3 className="text-sm font-semibold text-[var(--text-primary)]">
                单张重绘 · {slot.title || `槽位 #${slot.index ?? 1}`}
              </h3>
              <p className="text-[11px] text-[var(--text-muted)]">
                {projectName} · 分类 {slot.category} · 仅重绘当前槽位并保留其余已完成图片
              </p>
            </div>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="关闭弹窗"
            className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-1.5 text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="space-y-4 p-5">
          {slotImageUrl && (
            <div className="flex items-center gap-3 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
              <img
                src={slotImageUrl}
                alt={slot.title}
                className="h-20 w-20 shrink-0 rounded-lg border border-[var(--border-subtle)] object-cover"
              />
              <div className="min-w-0 flex-1 text-xs text-[var(--text-secondary)]">
                <div className="font-semibold text-[var(--text-primary)]">当前槽位成图参照</div>
                <p className="mt-1 text-[11px] leading-relaxed text-[var(--text-muted)]">
                  重绘将继续以原始商品母图锁定主体一致性；下方可微调视角、背景或光影要求。
                </p>
              </div>
            </div>
          )}

          <div>
            <div className="mb-1.5 flex items-center justify-between text-xs">
              <label htmlFor="ecom-slot-prompt" className="font-semibold text-[var(--text-primary)]">
                槽位重绘提示词（可微调）
              </label>
              <span className="font-mono text-[11px] text-[var(--text-muted)]">{prompt.length} 字</span>
            </div>
            <textarea
              id="ecom-slot-prompt"
              rows={5}
              value={prompt}
              onChange={(e) => setPrompt(e.target.value)}
              placeholder="输入或微调该槽位的画面描述与构图约束..."
              className="studio-input w-full rounded-xl px-3.5 py-2.5 text-xs leading-relaxed"
            />
          </div>

          <div className="space-y-1.5">
            <span className="text-[11px] font-medium text-[var(--text-muted)]">快捷微调指令：</span>
            <div className="flex flex-wrap gap-1.5">
              {QUICK_HINTS.map((hint) => (
                <button
                  key={hint}
                  type="button"
                  onClick={() => appendHint(hint)}
                  className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-[11px] text-[var(--text-secondary)] hover:border-[var(--accent-border)] hover:text-[var(--accent)]"
                >
                  <Sparkles className="h-3 w-3 text-[var(--accent)]" />
                  <span>{hint}</span>
                </button>
              ))}
            </div>
          </div>

          {errorMsg && (
            <div className="rounded-xl border border-[var(--status-err)] bg-[var(--status-err-soft)] px-3 py-2 text-xs text-[var(--status-err)]">
              {errorMsg}
            </div>
          )}
        </div>

        <div className="flex items-center justify-end gap-2 border-t border-[var(--border-subtle)] px-5 py-3.5">
          <button
            type="button"
            disabled={submitting}
            onClick={onClose}
            className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-4 py-2 text-xs font-medium text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
          >
            取消
          </button>
          <button
            type="button"
            disabled={submitting || !prompt.trim()}
            onClick={() => void onSubmit(slot, prompt.trim())}
            className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
          >
            {submitting ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Wand2 className="h-3.5 w-3.5" />}
            <span>{submitting ? '提交重绘中...' : '确认重绘此张'}</span>
          </button>
        </div>
      </div>
    </div>
  );
};
