import React from 'react';
import { AlertTriangle, ArrowDown, ArrowUp, CheckSquare, Square, Trash2 } from 'lucide-react';
import { AtMentionComposer } from '@/components/common/AtMentionComposer';
import type { MentionOption } from '@/types/api';
import type { DirectorSegment } from './types';

interface DirectorSegmentCardProps {
  segment: DirectorSegment;
  index: number;
  total: number;
  mentionOptions: MentionOption[];
  onChange: (patch: Partial<DirectorSegment>) => void;
  onMove: (delta: -1 | 1) => void;
  onDelete: () => void;
}

/** 全功能导演台单段编辑器：可勾选/排序/删减，严格执行单段 ≤10s 红框校验 */
export const DirectorSegmentCard: React.FC<DirectorSegmentCardProps> = ({
  segment,
  index,
  total,
  mentionOptions,
  onChange,
  onMove,
  onDelete,
}) => {
  const overLimit = segment.durationSec > 10 || segment.durationSec < 1;

  return (
    <div
      className={`rounded-2xl border p-4 transition-colors ${
        overLimit
          ? 'border-[var(--status-err)] bg-[var(--status-err-soft)]'
          : segment.enabled
            ? 'border-[var(--border-subtle)] bg-[var(--bg-surface)] shadow-[var(--shadow-card)]'
            : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] opacity-65'
      }`}
    >
      <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2.5">
          <button
            type="button"
            onClick={() => onChange({ enabled: !segment.enabled })}
            className="inline-flex items-center gap-1.5 text-xs font-semibold text-[var(--text-primary)]"
          >
            {segment.enabled ? (
              <CheckSquare className="h-4 w-4 text-[var(--accent)]" />
            ) : (
              <Square className="h-4 w-4 text-[var(--text-muted)]" />
            )}
            <span className="font-mono">分段 #{index + 1}</span>
          </button>

          <input
            value={segment.shotSize}
            onChange={(e) => onChange({ shotSize: e.target.value })}
            placeholder="景别"
            className="studio-input w-20 rounded-lg px-2 py-1 text-[11px]"
          />
          <input
            value={segment.cameraMovement}
            onChange={(e) => onChange({ cameraMovement: e.target.value })}
            placeholder="运镜轨迹"
            className="studio-input w-36 rounded-lg px-2 py-1 text-[11px]"
          />
        </div>

        <div className="flex items-center gap-2">
          <label className="inline-flex items-center gap-1.5 text-xs">
            <span className="text-[11px] text-[var(--text-secondary)]">时长(s)</span>
            <input
              type="number"
              min={1}
              max={20}
              step={1}
              value={segment.durationSec}
              onChange={(e) => onChange({ durationSec: Number(e.target.value) })}
              className={`w-16 rounded-lg border px-2 py-1 text-center font-mono text-xs font-semibold ${
                overLimit
                  ? 'border-[var(--status-err)] bg-[var(--bg-surface)] text-[var(--status-err)]'
                  : 'studio-input'
              }`}
            />
          </label>
          <span className="font-mono text-[11px] text-[var(--text-muted)]">
            {Math.max(0, Math.round(segment.durationSec * 24))} 帧
          </span>
          <div className="flex items-center gap-0.5 border-l border-[var(--border-subtle)] pl-1.5">
            <button
              type="button"
              disabled={index === 0}
              onClick={() => onMove(-1)}
              className="rounded-lg p-1 text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] disabled:opacity-30"
            >
              <ArrowUp className="h-3.5 w-3.5" />
            </button>
            <button
              type="button"
              disabled={index === total - 1}
              onClick={() => onMove(1)}
              className="rounded-lg p-1 text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] disabled:opacity-30"
            >
              <ArrowDown className="h-3.5 w-3.5" />
            </button>
            <button
              type="button"
              disabled={total <= 1}
              onClick={onDelete}
              className="rounded-lg p-1 text-[var(--text-secondary)] hover:text-[var(--status-err)] disabled:opacity-30"
            >
              <Trash2 className="h-3.5 w-3.5" />
            </button>
          </div>
        </div>
      </div>

      {overLimit && (
        <div className="mb-2.5 flex items-center gap-1.5 rounded-lg border border-[var(--status-err)] bg-[var(--bg-surface)] px-2.5 py-1.5 text-xs font-medium text-[var(--status-err)]">
          <AlertTriangle className="h-3.5 w-3.5 shrink-0" />
          <span>单段时长必须严格控制在 1–10 秒内（当前 {segment.durationSec}s 超限），请拆分为多段后再提交。</span>
        </div>
      )}

      <AtMentionComposer
        rows={2}
        value={segment.prompt}
        options={mentionOptions}
        onChange={(prompt) => onChange({ prompt })}
        placeholder={`第 ${index + 1} 段镜头画面、动作、对白与环境音提示词，键入 @ 引用上方公共图/视频/音频...`}
      />
    </div>
  );
};
