import React, { useState } from 'react';
import type { FourDimCurvePoint } from './types';

export const FourDimCurveSvg: React.FC<{ points: FourDimCurvePoint[] }> = ({ points }) => {
  const [hoverIdx, setHoverIdx] = useState(0);
  if (!points || points.length === 0) {
    return (
      <div className="rounded-lg border border-dashed border-[var(--border-subtle)] bg-[var(--bg-input)] px-3 py-4 text-center text-[11px] text-[var(--text-muted)]">
        暂无运镜与动作曲线采样点，启动四维或运镜拆解后自动生成。
      </div>
    );
  }

  const w = 460;
  const h = 112;
  const px = 18;
  const py = 14;
  const coords = points.map((p, i) => {
    const x = px + (points.length > 1 ? (i / (points.length - 1)) * (w - px * 2) : (w - px * 2) / 2);
    const val = Math.max(0, Math.min(100, Number(p.motion_intensity) || 0));
    const y = h - py - (val / 100) * (h - py * 2);
    return { ...p, x, y, val };
  });
  const line = coords.map((c) => `${c.x.toFixed(1)},${c.y.toFixed(1)}`).join(' ');
  const active = coords[Math.min(hoverIdx, coords.length - 1)];

  return (
    <div className="space-y-2">
      <div className="flex items-center justify-between text-[11px]">
        <span className="text-[var(--text-muted)]">动作幅度 & 运镜能量曲线</span>
        {active && (
          <span className="rounded bg-[var(--accent-soft)] px-2 py-0.5 font-mono text-[10px] text-[var(--accent)]">
            {active.time_sec.toFixed(1)}s · 强度 {active.val}%{active.label ? ` · ${active.label}` : ''}
          </span>
        )}
      </div>
      <svg viewBox={`0 0 ${w} ${h}`} className="h-24 w-full overflow-visible" role="img" aria-label="运镜与动作曲线">
        {[25, 50, 75].map((lv) => {
          const y = h - py - (lv / 100) * (h - py * 2);
          return <line key={lv} x1={px} x2={w - px} y1={y} y2={y} stroke="var(--border-subtle)" strokeDasharray="3 3" />;
        })}
        <polyline fill="none" stroke="var(--accent)" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" points={line} />
        {coords.map((c, idx) => (
          <circle
            key={idx}
            cx={c.x}
            cy={c.y}
            r={idx === hoverIdx ? 5 : 3.5}
            fill={idx === hoverIdx ? 'var(--accent)' : 'var(--bg-surface)'}
            stroke="var(--accent)"
            strokeWidth="1.8"
            onMouseEnter={() => setHoverIdx(idx)}
            onClick={() => setHoverIdx(idx)}
            className="cursor-pointer"
          />
        ))}
      </svg>
    </div>
  );
};
