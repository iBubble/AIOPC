import React, { useEffect, useMemo, useRef, useState } from 'react';
import { ChevronDown, SlidersHorizontal, Sparkles, X } from 'lucide-react';
import { useEscapeKey } from '@/lib/useEscapeKey';
import type { ImageChannelId, LoraItem } from './types';

interface LoraSelectorBarProps {
  loras: LoraItem[];
  channel: ImageChannelId;
  selectedId: string;
  scale: number;
  inlineExpand?: boolean;
  onSelect: (lora: LoraItem | null) => void;
  onScaleChange: (nextScale: number) => void;
  onInsertTrigger?: (trigger: string) => void;
}

const CHANNEL_ENGINE_MAP: Record<ImageChannelId, string> = {
  z_image_turbo: 'Z-Image-Turbo',
  qwen_image_edit: 'Qwen-Image-Edit-2511',
};

/** 19 个 PEFT LoRA 选择器与权重滑块：支持按当前通道推荐筛选或展开全量 19 项 */
export const LoraSelectorBar: React.FC<LoraSelectorBarProps> = ({
  loras,
  channel,
  selectedId,
  scale,
  inlineExpand = false,
  onSelect,
  onScaleChange,
  onInsertTrigger,
}) => {
  const [expanded, setExpanded] = useState(false);
  const [showAll, setShowAll] = useState(false);
  const containerRef = useRef<HTMLDivElement | null>(null);

  useEscapeKey(expanded, () => setExpanded(false));

  useEffect(() => {
    if (!expanded) return;
    const onMouseDown = (ev: MouseEvent) => {
      if (containerRef.current && !containerRef.current.contains(ev.target as Node)) {
        setExpanded(false);
      }
    };
    document.addEventListener('mousedown', onMouseDown);
    return () => document.removeEventListener('mousedown', onMouseDown);
  }, [expanded]);

  const selectedLora = useMemo(() => loras.find((l) => l.id === selectedId) ?? null, [loras, selectedId]);
  const activeEngine = CHANNEL_ENGINE_MAP[channel];

  const visibleLoras = useMemo(() => {
    if (showAll || !activeEngine) return loras;
    const matched = loras.filter((l) => l.engine === activeEngine);
    return matched.length > 0 ? matched : loras;
  }, [loras, showAll, activeEngine]);

  return (
    <div ref={containerRef} className="relative rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <button
          type="button"
          onClick={() => setExpanded((v) => !v)}
          className="inline-flex items-center gap-2 text-xs font-medium text-[var(--text-primary)]"
        >
          <SlidersHorizontal className="h-3.5 w-3.5 text-[var(--accent)]" />
          <span>LoRA 风格与控制权重</span>
          <span className="rounded-md bg-[var(--bg-surface)] px-1.5 py-0.5 font-mono text-[10px] text-[var(--text-muted)]">
            {loras.length} 项
          </span>
          {selectedLora && (
            <span className="rounded-full border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2 py-0.5 text-[11px] text-[var(--accent)]">
              {selectedLora.display_name} · {scale.toFixed(2)}
            </span>
          )}
          <ChevronDown className={`h-3.5 w-3.5 text-[var(--text-muted)] transition-transform ${expanded ? 'rotate-180' : ''}`} />
        </button>

        {selectedLora && (
          <div className="flex items-center gap-2.5">
            <input
              type="range"
              min={selectedLora.min_scale}
              max={selectedLora.max_scale}
              step={0.05}
              value={scale}
              onChange={(e) => onScaleChange(Number(e.target.value))}
              className="h-1.5 w-28 cursor-pointer accent-[var(--accent)]"
            />
            <span className="w-10 text-right font-mono text-[11px] font-semibold text-[var(--text-primary)]">
              {scale.toFixed(2)}
            </span>
            <button
              type="button"
              onClick={() => onSelect(null)}
              className="text-[11px] text-[var(--text-muted)] hover:text-[var(--status-err)]"
            >
              清除
            </button>
          </div>
        )}
      </div>

      {expanded && (
        <div
          role="dialog"
          aria-label="LoRA 风格与控制权重选择面板"
          className={
            inlineExpand
              ? 'mt-2.5 space-y-2.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-3'
              : 'absolute bottom-full left-0 right-0 z-40 mb-2 space-y-2.5 rounded-2xl border border-[var(--border-strong)] bg-[var(--bg-surface)] p-3.5 shadow-[var(--shadow-popover)]'
          }
        >
          <div className="flex items-center justify-between gap-2 text-[11px] text-[var(--text-muted)]">
            <span>{activeEngine && !showAll ? `当前引擎适配（${activeEngine}）` : `全量目录（共 ${loras.length} 个实测 LoRA）`}</span>
            <div className="flex items-center gap-2.5">
              <button
                type="button"
                onClick={() => setShowAll((v) => !v)}
                className="font-medium text-[var(--accent)] hover:underline"
              >
                {showAll ? '仅看当前通道推荐' : `查看全部 ${loras.length} 个`}
              </button>
              <button
                type="button"
                onClick={() => setExpanded(false)}
                aria-label="关闭 LoRA 面板"
                className="rounded-md p-0.5 text-[var(--text-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
              >
                <X className="h-3.5 w-3.5" />
              </button>
            </div>
          </div>
          <div className={`grid max-h-72 gap-1.5 overflow-y-auto pr-1 ${inlineExpand ? 'grid-cols-2' : 'grid-cols-2 sm:grid-cols-3 lg:grid-cols-4'}`}>
            {visibleLoras.map((lora) => {
              const active = lora.id === selectedId;
              return (
                <button
                  key={lora.id}
                  type="button"
                  onClick={() => onSelect(active ? null : lora)}
                  className={`flex flex-col rounded-lg border px-2.5 py-1.5 text-left transition-colors ${
                    active
                      ? 'border-[var(--accent)] bg-[var(--accent-soft)]'
                      : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] hover:border-[var(--border-strong)]'
                  }`}
                >
                  <div className="flex items-center justify-between gap-1">
                    <span className="truncate text-[11px] font-semibold text-[var(--text-primary)]">
                      {lora.display_name}
                    </span>
                    {lora.verified && (
                      <span className="h-1.5 w-1.5 shrink-0 rounded-full bg-[var(--status-ok)]" title="NPU 实测通过" />
                    )}
                  </div>
                  <span className="mt-0.5 truncate font-mono text-[10px] text-[var(--text-muted)]">
                    {lora.engine} · {lora.category}
                  </span>
                </button>
              );
            })}
          </div>
          {selectedLora?.trigger_prompts && selectedLora.trigger_prompts.length > 0 && onInsertTrigger && (
            <div className="flex flex-wrap items-center gap-1.5 border-t border-[var(--border-subtle)] pt-2 text-[11px]">
              <Sparkles className="h-3 w-3 text-[var(--accent)]" />
              <span className="text-[var(--text-muted)]">触发词：</span>
              {selectedLora.trigger_prompts.map((tp) => (
                <button
                  key={tp}
                  type="button"
                  onClick={() => onInsertTrigger(tp)}
                  className="rounded-md border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-0.5 font-mono text-[10px] text-[var(--text-secondary)] hover:border-[var(--accent)] hover:text-[var(--accent)]"
                >
                  + {tp}
                </button>
              ))}
            </div>
          )}
        </div>
      )}
    </div>
  );
};
