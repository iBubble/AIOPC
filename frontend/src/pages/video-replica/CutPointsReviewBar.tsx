import React, { useMemo, useState } from 'react';
import { CheckSquare, Plus, Scissors, Square, Trash2 } from 'lucide-react';
import { formatTimecode, type CutPointCandidate } from './types';

interface CutPointsReviewBarProps {
  durationSec: number;
  currentTime: number;
  cutPoints: CutPointCandidate[];
  onChange: (next: CutPointCandidate[]) => void;
  onSeek: (sec: number) => void;
}

/**
 * 候选换镜切点复核勾选条：可视化时间轴刻度 + 候选切点卡片勾选 + 手动添加切点
 */
export const CutPointsReviewBar: React.FC<CutPointsReviewBarProps> = ({
  durationSec,
  currentTime,
  cutPoints,
  onChange,
  onSeek,
}) => {
  const [manualSec, setManualSec] = useState<string>('');
  const selectedCount = cutPoints.filter((c) => c.selected).length;

  const segmentRanges = useMemo(() => {
    const safeTotal = Math.max(1, durationSec);
    const cuts = cutPoints
      .filter((c) => c.selected && c.timestamp_sec > 0.2 && c.timestamp_sec < safeTotal - 0.2)
      .map((c) => Number(c.timestamp_sec.toFixed(2)))
      .sort((a, b) => a - b);
    const bounds = [0, ...cuts, Number(safeTotal.toFixed(2))];
    const list: Array<{ index: number; start: number; end: number; dur: number }> = [];
    for (let i = 0; i < bounds.length - 1; i++) {
      const dur = Number((bounds[i + 1] - bounds[i]).toFixed(2));
      if (dur > 0.1) list.push({ index: list.length + 1, start: bounds[i], end: bounds[i + 1], dur });
    }
    return list;
  }, [cutPoints, durationSec]);

  const togglePoint = (id: string) => {
    onChange(cutPoints.map((c) => (c.id === id ? { ...c, selected: !c.selected } : c)));
  };

  const removePoint = (id: string) => {
    onChange(cutPoints.filter((c) => c.id !== id));
  };

  const addCutPoint = (secValue: number) => {
    const clamped = Math.max(0.2, Math.min(durationSec - 0.2, Number(secValue.toFixed(2))));
    const created: CutPointCandidate = {
      id: `cp_man_${Date.now().toString(36)}`,
      timestamp_sec: clamped,
      timecode: formatTimecode(clamped),
      confidence: 1,
      scene_label: '人工标注切点',
      reason: '人工复核手动插入换镜分段点',
      selected: true,
      manual: true,
    };
    const merged = [...cutPoints, created].sort((a, b) => a.timestamp_sec - b.timestamp_sec);
    onChange(merged);
    onSeek(clamped);
  };

  const handleManualAdd = () => {
    const parsed = manualSec.trim() ? Number(manualSec) : currentTime;
    if (Number.isNaN(parsed)) return;
    addCutPoint(parsed);
    setManualSec('');
  };

  return (
    <div className="studio-card rounded-2xl p-4 space-y-3.5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <Scissors className="h-4 w-4 text-[var(--accent)]" />
          <h3 className="text-sm font-semibold text-[var(--text-primary)]">候选换镜切点复核勾选条</h3>
          <span className="rounded-full bg-[var(--accent-soft)] px-2 py-0.5 font-mono text-[11px] font-medium text-[var(--accent)]">
            已勾选 {selectedCount} 切点 → 分 {selectedCount + 1} 段推理
          </span>
        </div>

        <div className="flex items-center gap-1.5">
          <input
            type="number"
            step={0.1}
            min={0.2}
            max={Math.max(1, durationSec - 0.2)}
            value={manualSec}
            onChange={(e) => setManualSec(e.target.value)}
            placeholder={`当前 ${currentTime.toFixed(1)}s`}
            className="studio-input w-28 rounded-lg px-2.5 py-1 font-mono text-xs"
          />
          <button
            type="button"
            onClick={handleManualAdd}
            className="inline-flex items-center gap-1 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2.5 py-1 text-xs font-medium text-[var(--accent)] hover:opacity-90"
          >
            <Plus className="h-3.5 w-3.5" />
            <span>添加切点</span>
          </button>
        </div>
      </div>

      {/* 时间轴刻度与切点坐标定位条 */}
      <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] px-3 py-3">
        <div className="relative h-6">
          <div className="absolute left-0 right-0 top-1/2 h-1 -translate-y-1/2 rounded-full bg-[var(--border-strong)]" />
          {/* 当前播放游标 */}
          <div
            className="pointer-events-none absolute top-0.5 bottom-0.5 w-0.5 bg-[var(--status-warn)]"
            style={{ left: `${Math.min(100, (currentTime / Math.max(1, durationSec)) * 100)}%` }}
          />
          {/* 切点标记 */}
          {cutPoints.map((cp) => {
            const pct = Math.min(98, Math.max(2, (cp.timestamp_sec / Math.max(1, durationSec)) * 100));
            return (
              <button
                key={cp.id}
                type="button"
                title={`${cp.timecode} · ${cp.scene_label}`}
                onClick={() => onSeek(cp.timestamp_sec)}
                className="absolute top-1/2 h-3.5 w-3.5 -translate-x-1/2 -translate-y-1/2 rotate-45 rounded-[2px] border-2 transition-transform hover:scale-125"
                style={{
                  left: `${pct}%`,
                  backgroundColor: cp.selected ? 'var(--accent)' : 'var(--bg-surface)',
                  borderColor: cp.selected ? 'var(--accent-fg)' : 'var(--text-muted)',
                }}
              />
            );
          })}
        </div>
        <div className="mt-1 flex justify-between font-mono text-[10px] text-[var(--text-muted)]">
          <span>00:00.00</span>
          <span>{formatTimecode(durationSec * 0.25)}</span>
          <span>{formatTimecode(durationSec * 0.5)}</span>
          <span>{formatTimecode(durationSec * 0.75)}</span>
          <span>{formatTimecode(durationSec)}</span>
        </div>
      </div>

      {/* 候选切点复核卡片列表 */}
      <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2 xl:grid-cols-3">
        {cutPoints.map((cp) => {
          const confPct = Math.round(cp.confidence * 100);
          const confColor =
            confPct >= 90 ? 'var(--status-ok)' : confPct >= 75 ? 'var(--status-warn)' : 'var(--text-muted)';
          const confBg =
            confPct >= 90 ? 'var(--status-ok-soft)' : confPct >= 75 ? 'var(--status-warn-soft)' : 'var(--bg-elevated)';
          return (
            <div
              key={cp.id}
              onClick={() => onSeek(cp.timestamp_sec)}
              className={`cursor-pointer rounded-xl border p-3 transition-colors ${
                cp.selected
                  ? 'border-[var(--accent-border)] bg-[var(--accent-soft)]'
                  : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)]'
              }`}
            >
              <div className="flex items-center justify-between gap-2">
                <button
                  type="button"
                  onClick={(e) => {
                    e.stopPropagation();
                    togglePoint(cp.id);
                  }}
                  className="inline-flex items-center gap-1.5 text-xs font-semibold text-[var(--text-primary)]"
                >
                  {cp.selected ? (
                    <CheckSquare className="h-4 w-4 text-[var(--accent)]" />
                  ) : (
                    <Square className="h-4 w-4 text-[var(--text-muted)]" />
                  )}
                  <span className="font-mono">{cp.timecode}</span>
                </button>
                <div className="flex items-center gap-1.5">
                  <span
                    className="rounded-full px-2 py-0.5 font-mono text-[10px] font-medium"
                    style={{ color: confColor, backgroundColor: confBg }}
                  >
                    {cp.manual ? '人工' : `${confPct}%`}
                  </span>
                  {cp.manual && (
                    <button
                      type="button"
                      onClick={(e) => {
                        e.stopPropagation();
                        removePoint(cp.id);
                      }}
                      className="rounded p-0.5 text-[var(--text-muted)] hover:text-[var(--status-err)]"
                      aria-label="删除手动切点"
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </button>
                  )}
                </div>
              </div>
              <div className="mt-1.5 text-xs font-medium text-[var(--text-primary)]">{cp.scene_label}</div>
              <p className="mt-0.5 text-[11px] leading-snug text-[var(--text-secondary)]">{cp.reason}</p>
            </div>
          );
        })}
      </div>

      {segmentRanges.length > 0 && (
        <div className="flex flex-wrap items-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-2.5">
          <span className="text-[11px] font-medium text-[var(--text-secondary)]">切片分段计划：</span>
          {segmentRanges.map((seg) => (
            <button
              key={seg.index}
              type="button"
              onClick={() => onSeek(seg.start)}
              className="inline-flex items-center gap-1 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-0.5 font-mono text-[10px] text-[var(--text-primary)] hover:border-[var(--accent)]"
            >
              <span className="font-semibold text-[var(--accent)]">S{seg.index}</span>
              <span>{seg.start.toFixed(1)}–{seg.end.toFixed(1)}s</span>
              <span className="text-[var(--text-muted)]">({seg.dur.toFixed(1)}s)</span>
            </button>
          ))}
        </div>
      )}
    </div>
  );
};
