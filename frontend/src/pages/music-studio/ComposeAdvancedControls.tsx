import React, { useState } from 'react';
import { ChevronDown, ChevronUp, Dices, SlidersHorizontal } from 'lucide-react';
import { formatDuration, type MusicComposeForm } from './types';

interface ComposeAdvancedControlsProps {
  form: MusicComposeForm;
  onChange: (patch: Partial<MusicComposeForm>) => void;
}

const DURATION_MIN = 30;
const DURATION_MAX = 300;
const DURATION_PRESETS = [30, 60, 120, 180, 240, 300];

/** 时长滑块（30s–300s）、随机种子与 YuE2-3B 高级参数区 */
export const ComposeAdvancedControls: React.FC<ComposeAdvancedControlsProps> = ({
  form,
  onChange,
}) => {
  const [expanded, setExpanded] = useState(false);

  const rollSeed = () => {
    const next = Math.floor(100000 + Math.random() * 899999);
    onChange({ seed: String(next) });
  };

  return (
    <div className="space-y-4">
      {/* 时长控制（30s–300s） */}
      <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5">
        <div className="flex items-center justify-between">
          <span className="text-xs font-medium text-[var(--text-primary)]">目标生成时长</span>
          <span className="font-mono text-xs font-semibold text-[var(--accent)]">
            {form.durationSec}s · {formatDuration(form.durationSec)}
          </span>
        </div>

        <input
          type="range"
          min={DURATION_MIN}
          max={DURATION_MAX}
          step={10}
          value={form.durationSec}
          onChange={(e) => onChange({ durationSec: Number(e.target.value) })}
          aria-label="歌曲生成时长滑块"
          className="mt-2.5 block h-1.5 w-full cursor-pointer accent-[var(--accent)]"
        />

        {/* 与线性滑块圆点中心（16px thumb 补偿）严格 1:1 对齐的刻度短线 */}
        <div className="relative mt-1 h-1.5 w-full" aria-hidden="true">
          {DURATION_PRESETS.map((sec) => {
            const pct = (sec - DURATION_MIN) / (DURATION_MAX - DURATION_MIN);
            const active = form.durationSec === sec;
            return (
              <span
                key={`tick-${sec}`}
                style={{ left: `calc(${pct * 100}% + ${8 - pct * 16}px)` }}
                className={`absolute top-0 h-1.5 w-px -translate-x-1/2 ${
                  active ? 'bg-[var(--accent)]' : 'bg-[var(--border-strong)]'
                }`}
              />
            );
          })}
        </div>

        {/* 按真实线性比例精准定位的可点按刻度按钮（端点防溢出、30s/1m 零碰撞） */}
        <div className="relative mt-1 h-7 w-full">
          {DURATION_PRESETS.map((sec) => {
            const pct = (sec - DURATION_MIN) / (DURATION_MAX - DURATION_MIN);
            const active = form.durationSec === sec;
            const posStyle: React.CSSProperties =
              sec === DURATION_MIN
                ? { left: 0 }
                : sec === DURATION_MAX
                  ? { right: 0 }
                  : { left: `calc(${pct * 100}% + ${8 - pct * 16}px)`, transform: 'translateX(-50%)' };
            return (
              <button
                key={sec}
                type="button"
                data-duration-preset={sec}
                onClick={() => onChange({ durationSec: sec })}
                style={posStyle}
                className={`absolute top-0 rounded-md border px-1.5 py-0.5 font-mono text-[10px] leading-tight transition-colors ${
                  active
                    ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] font-semibold text-[var(--accent)]'
                    : 'border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-muted)] hover:text-[var(--text-primary)]'
                }`}
              >
                {sec < 60 ? `${sec}s` : `${sec / 60}m`}
              </button>
            );
          })}
        </div>
      </div>

      {/* 折叠式随机种子与高级参数 */}
      <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)]">
        <button
          type="button"
          onClick={() => setExpanded((v) => !v)}
          className="flex w-full items-center justify-between px-3.5 py-2.5 text-xs font-medium text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
        >
          <span className="inline-flex items-center gap-1.5">
            <SlidersHorizontal className="h-3.5 w-3.5 text-[var(--accent)]" />
            <span>随机种子与高级推理参数</span>
            <span className="font-mono text-[10px] text-[var(--text-muted)]">
              ({form.seed ? `Seed ${form.seed}` : '随机 Seed'} · CoT {form.cot})
            </span>
          </span>
          {expanded ? <ChevronUp className="h-4 w-4" /> : <ChevronDown className="h-4 w-4" />}
        </button>

        {expanded && (
          <div className="grid grid-cols-1 gap-3 border-t border-[var(--border-subtle)] p-3.5 sm:grid-cols-3">
            <div>
              <label className="mb-1 block text-[11px] font-medium text-[var(--text-secondary)]">
                随机种子（留空自动随机）
              </label>
              <div className="flex items-center gap-1.5">
                <input
                  type="text"
                  inputMode="numeric"
                  value={form.seed}
                  onChange={(e) => onChange({ seed: e.target.value.replace(/[^\d-]/g, '') })}
                  placeholder="例如 428801"
                  className="studio-input w-full rounded-lg px-2.5 py-1.5 font-mono text-xs"
                />
                <button
                  type="button"
                  onClick={rollSeed}
                  title="生成随机种子"
                  className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-secondary)] hover:border-[var(--accent-border)] hover:text-[var(--accent)]"
                >
                  <Dices className="h-3.5 w-3.5" />
                </button>
              </div>
            </div>

            <div>
              <label className="mb-1 block text-[11px] font-medium text-[var(--text-secondary)]">
                音乐编排 CoT 模式
              </label>
              <select
                value={form.cot}
                onChange={(e) => onChange({ cot: e.target.value as 'full' | 'melody' | 'off' })}
                className="studio-input w-full rounded-lg px-2.5 py-1.5 text-xs"
              >
                <option value="full">Full（完整乐理思维链·推荐）</option>
                <option value="melody">Melody（仅旋律规划）</option>
                <option value="off">Off（极速直出）</option>
              </select>
            </div>

            <div>
              <label className="mb-1 block text-[11px] font-medium text-[var(--text-secondary)]">
                输出封装格式
              </label>
              <select
                value={form.outputFormat}
                onChange={(e) => onChange({ outputFormat: e.target.value as 'mp3' | 'wav' })}
                className="studio-input w-full rounded-lg px-2.5 py-1.5 font-mono text-xs"
              >
                <option value="mp3">MP3（320kbps 通用）</option>
                <option value="wav">WAV（无损母带）</option>
              </select>
            </div>
          </div>
        )}
      </div>
    </div>
  );
};
