import React, { useState } from 'react';
import { Flame, Gauge, Lightbulb, Palette, Zap } from 'lucide-react';
import type { DirectorThinking } from './types';

interface DirectorThinkingCardProps {
  thinking: DirectorThinking;
}

/**
 * 区块 1：导演思维卡片（核心冲突、黄金 3 秒钩子、叙事节奏与纯 SVG 语义色情绪曲线）
 */
export const DirectorThinkingCard: React.FC<DirectorThinkingCardProps> = ({ thinking }) => {
  const points = thinking.emotion_curve || [];
  const [activeIdx, setActiveIdx] = useState<number>(Math.max(0, Math.min(1, points.length - 1)));
  const activePoint = points[activeIdx] || points[0];

  const chartW = 560;
  const chartH = 148;
  const padX = 28;
  const padY = 20;

  const coords = points.map((p, i) => {
    const ratio = points.length > 1 ? i / (points.length - 1) : 0.5;
    const x = padX + ratio * (chartW - padX * 2);
    const clamped = Math.max(0, Math.min(100, p.intensity));
    const y = chartH - padY - (clamped / 100) * (chartH - padY * 2);
    return { ...p, x, y };
  });

  const polylinePoints = coords.map((c) => `${c.x.toFixed(1)},${c.y.toFixed(1)}`).join(' ');
  const areaPath =
    coords.length > 1
      ? `M ${coords[0].x.toFixed(1)} ${chartH - padY} ` +
        coords.map((c) => `L ${c.x.toFixed(1)} ${c.y.toFixed(1)}`).join(' ') +
        ` L ${coords[coords.length - 1].x.toFixed(1)} ${chartH - padY} Z`
      : '';

  return (
    <section className="studio-card rounded-2xl p-5 space-y-4">
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-2">
          <Lightbulb className="h-4 w-4 text-[var(--accent)]" />
          <h3 className="text-sm font-semibold text-[var(--text-primary)]">一、导演思维拆解报告</h3>
        </div>
        <span className="font-mono text-[11px] text-[var(--text-muted)]">DIRECTOR THINKING</span>
      </div>

      {/* 核心冲突 + 黄金 3 秒钩子双卡 */}
      <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
        <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5">
          <div className="mb-1.5 flex items-center gap-1.5 text-xs font-semibold text-[var(--text-primary)]">
            <Flame className="h-3.5 w-3.5 text-[var(--status-err)]" />
            <span>核心戏剧冲突</span>
          </div>
          <p className="text-xs leading-relaxed text-[var(--text-secondary)]">{thinking.core_conflict}</p>
        </div>

        <div className="rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] p-3.5">
          <div className="mb-1.5 flex items-center gap-1.5 text-xs font-semibold text-[var(--accent)]">
            <Zap className="h-3.5 w-3.5" />
            <span>黄金 3 秒留存钩子</span>
          </div>
          <p className="text-xs leading-relaxed text-[var(--text-primary)]">{thinking.golden_hook_3s}</p>
        </div>
      </div>

      {/* 叙事节奏与视觉基调 */}
      <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
        <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-3">
          <div className="mb-1 flex items-center gap-1.5 text-[11px] font-semibold text-[var(--text-secondary)]">
            <Gauge className="h-3.5 w-3.5 text-[var(--accent)]" />
            <span>叙事节奏推进</span>
          </div>
          <p className="text-xs leading-relaxed text-[var(--text-primary)]">{thinking.narrative_rhythm}</p>
        </div>
        <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-3">
          <div className="mb-1 flex items-center gap-1.5 text-[11px] font-semibold text-[var(--text-secondary)]">
            <Palette className="h-3.5 w-3.5 text-[var(--avatar-accent)]" />
            <span>影像色调与光影基调</span>
          </div>
          <p className="text-xs leading-relaxed text-[var(--text-primary)]">{thinking.visual_tone}</p>
        </div>
      </div>

      {/* 纯 SVG 情绪张力曲线 */}
      {coords.length > 0 && (
        <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5">
          <div className="mb-2 flex flex-wrap items-center justify-between gap-2 text-xs">
            <span className="font-semibold text-[var(--text-primary)]">情绪张力曲线（点击节拍点查看）</span>
            {activePoint && (
              <span className="rounded-full bg-[var(--accent-soft)] px-2.5 py-0.5 text-[11px] font-medium text-[var(--accent)]">
                {activePoint.label} · 张力 {activePoint.intensity} · {activePoint.beat}
              </span>
            )}
          </div>

          <svg viewBox={`0 0 ${chartW} ${chartH}`} className="h-36 w-full overflow-visible" role="img" aria-label="情绪张力曲线">
            {/* 水平参考刻度线 */}
            {[25, 50, 75].map((lv) => {
              const y = chartH - padY - (lv / 100) * (chartH - padY * 2);
              return (
                <line
                  key={lv}
                  x1={padX}
                  x2={chartW - padX}
                  y1={y}
                  y2={y}
                  stroke="var(--border-subtle)"
                  strokeDasharray="4 4"
                />
              );
            })}

            {areaPath && <path d={areaPath} fill="var(--accent-soft)" />}
            {polylinePoints && (
              <polyline
                fill="none"
                stroke="var(--accent)"
                strokeWidth="2.5"
                strokeLinecap="round"
                strokeLinejoin="round"
                points={polylinePoints}
              />
            )}

            {coords.map((c, idx) => {
              const selected = idx === activeIdx;
              return (
                <g key={`${c.time_sec}-${idx}`} onClick={() => setActiveIdx(idx)} className="cursor-pointer">
                  <line
                    x1={c.x}
                    x2={c.x}
                    y1={c.y}
                    y2={chartH - padY}
                    stroke={selected ? 'var(--accent)' : 'var(--border-subtle)'}
                    strokeWidth={selected ? 1.5 : 1}
                  />
                  <circle
                    cx={c.x}
                    cy={c.y}
                    r={selected ? 6 : 4.5}
                    fill={selected ? 'var(--accent)' : 'var(--bg-surface)'}
                    stroke="var(--accent)"
                    strokeWidth="2"
                  />
                  <text
                    x={c.x}
                    y={chartH - 4}
                    textAnchor="middle"
                    fill="var(--text-muted)"
                    fontSize="10"
                    fontFamily="monospace"
                  >
                    {c.label}
                  </text>
                </g>
              );
            })}
          </svg>
        </div>
      )}
    </section>
  );
};
