import React, { useState } from 'react';
import { Check, Clapperboard, Copy, ShieldAlert, Sparkles, X } from 'lucide-react';
import { copyTextToClipboard } from '@/lib/clipboard';
import { PROMPT_CRAFT_DOMAIN_META, type PromptCraftDomain, type PromptCraftItem } from '@/lib/promptCraftApi';
import { useEscapeKey } from '@/lib/useEscapeKey';

interface CraftDetailModalProps {
  item: PromptCraftItem | null;
  onClose: () => void;
  onSendToStudio: (item: PromptCraftItem, route: string) => void;
}

const DOMAIN_TARGET_ROUTE: Record<string, { route: string; label: string }> = {
  emotion_arc: { route: '/video-gen?tab=smart-video', label: '送入视频生成' },
  expression: { route: '/video-gen?tab=smart-video', label: '送入视频/人像' },
  action_closeup: { route: '/video-gen?tab=director-console', label: '送入导演台' },
  camera_movement: { route: '/video-gen?tab=smart-video', label: '送入视频生成' },
  cinema_style: { route: '/image-gen?tab=smart-image', label: '送入图片生成' },
  performance_rule: { route: '/director-storyboard', label: '送入导演分镜' },
  new_media_skill: { route: '/ai-assistant', label: '送入 AI 助手' },
};

export const CraftDetailModal: React.FC<CraftDetailModalProps> = ({ item, onClose, onSendToStudio }) => {
  const [copiedKey, setCopiedKey] = useState('');
  useEscapeKey(Boolean(item), onClose);

  if (!item) return null;
  const beats = Array.isArray(item.meta?.timeline_beats)
    ? (item.meta.timeline_beats as Array<{ time?: string; desc?: string }>)
    : [];
  const insight = typeof item.meta?.editorial_insight === 'string' ? item.meta.editorial_insight : '';
  const threeAxis = (item.meta?.three_axis as { pressure?: number; amplitude?: number; control?: number } | undefined) ?? null;
  const domMeta = PROMPT_CRAFT_DOMAIN_META[item.domain as PromptCraftDomain];
  const target = DOMAIN_TARGET_ROUTE[item.domain] ?? { route: '/video-gen?tab=smart-video', label: '送入创作台' };

  const handleCopy = async (key: string, text: string) => {
    if (!text) return;
    if (await copyTextToClipboard(text)) {
      setCopiedKey(key);
      window.setTimeout(() => setCopiedKey(''), 1500);
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] p-4 backdrop-blur-sm" onClick={onClose}>
      <div className="flex max-h-[86vh] w-full max-w-2xl flex-col overflow-hidden rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] shadow-[var(--shadow-popover)]" onClick={(e) => e.stopPropagation()}>
        <div className="flex items-start justify-between gap-3 border-b border-[var(--border-subtle)] px-5 py-4">
          <div>
            <div className="flex flex-wrap items-center gap-2">
              <span className="rounded-full bg-[var(--accent-soft)] px-2.5 py-0.5 text-[11px] font-medium text-[var(--accent)]">
                {domMeta?.label ?? item.domain}
              </span>
              {item.category && <span className="text-xs text-[var(--text-muted)]">{item.category}</span>}
            </div>
            <h3 className="mt-1.5 text-base font-semibold text-[var(--text-primary)]">{item.title}</h3>
          </div>
          <button type="button" onClick={onClose} className="rounded-lg p-1 text-[var(--text-muted)] hover:text-[var(--text-primary)]">
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="flex-1 space-y-4 overflow-y-auto p-5 text-xs">
          {insight && (
            <div className="rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] p-3 text-[var(--accent)]">
              <div className="flex items-center gap-1.5 font-semibold"><Sparkles className="h-3.5 w-3.5" />编辑表演洞察</div>
              <p className="mt-1 leading-relaxed text-[var(--text-primary)]">{insight}</p>
            </div>
          )}

          {threeAxis && (
            <div className="flex flex-wrap gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 font-mono text-[11px]">
              <span>内在压力 <b>{threeAxis.pressure ?? 4}/5</b></span>
              <span className="text-[var(--text-muted)]">|</span>
              <span>外在幅度 <b>{threeAxis.amplitude ?? 2}/5</b></span>
              <span className="text-[var(--text-muted)]">|</span>
              <span>自我控制 <b>{threeAxis.control ?? 4}/5</b></span>
            </div>
          )}

          {beats.length > 0 && (
            <div className="space-y-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
              <div className="font-semibold text-[var(--text-primary)]">逐秒表演时间轴</div>
              {beats.map((b, i) => (
                <div key={i} className="flex gap-2.5 border-t border-[var(--border-subtle)] pt-1.5 first:border-0 first:pt-0">
                  <span className="w-20 shrink-0 font-mono font-semibold text-[var(--accent)]">{b.time}</span>
                  <span className="leading-relaxed text-[var(--text-secondary)]">{b.desc}</span>
                </div>
              ))}
            </div>
          )}

          {item.prompt_zh && (
            <div className="space-y-1.5">
              <div className="flex items-center justify-between">
                <span className="font-semibold text-[var(--text-primary)]">中文完整提示词 / 技法正文</span>
                <button type="button" onClick={() => void handleCopy('zh', item.prompt_zh)} className="inline-flex items-center gap-1 text-[11px] text-[var(--accent)] hover:underline">
                  {copiedKey === 'zh' ? <Check className="h-3 w-3" /> : <Copy className="h-3 w-3" />}
                  <span>{copiedKey === 'zh' ? '已复制' : '复制中文'}</span>
                </button>
              </div>
              <pre className="whitespace-pre-wrap rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3 font-sans leading-relaxed text-[var(--text-primary)]">
                {item.prompt_zh}
              </pre>
            </div>
          )}

          {item.prompt_en && (
            <div className="space-y-1.5">
              <div className="flex items-center justify-between">
                <span className="font-semibold text-[var(--text-primary)]">English Prompt</span>
                <button type="button" onClick={() => void handleCopy('en', item.prompt_en)} className="inline-flex items-center gap-1 text-[11px] text-[var(--accent)] hover:underline">
                  {copiedKey === 'en' ? <Check className="h-3 w-3" /> : <Copy className="h-3 w-3" />}
                  <span>{copiedKey === 'en' ? 'Copied' : '复制 EN'}</span>
                </button>
              </div>
              <pre className="whitespace-pre-wrap rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3 font-mono text-[11px] leading-relaxed text-[var(--text-secondary)]">
                {item.prompt_en}
              </pre>
            </div>
          )}

          {item.negative_prompt && (
            <div className="flex items-start gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--status-warn-soft)] p-3 text-[var(--status-warn)]">
              <ShieldAlert className="mt-0.5 h-3.5 w-3.5 shrink-0" />
              <div>
                <div className="font-semibold">禁止 / 负面约束</div>
                <p className="mt-0.5">{item.negative_prompt}</p>
              </div>
            </div>
          )}
        </div>

        <div className="flex items-center justify-end gap-2 border-t border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-5 py-3">
          <button type="button" onClick={onClose} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-3.5 py-1.5 text-xs text-[var(--text-secondary)]">关闭</button>
          <button type="button" onClick={() => { onSendToStudio(item, target.route); onClose(); }} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-1.5 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]">
            <Clapperboard className="h-3.5 w-3.5" />
            <span>{target.label}</span>
          </button>
        </div>
      </div>
    </div>
  );
};
