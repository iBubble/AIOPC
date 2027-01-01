import React, { useEffect, useState } from 'react';
import { Clock } from 'lucide-react';
import {
  computeNetDurationMs,
  formatGenDuration,
  formatGenFullTimestamp,
  formatGenTimestamp,
} from '@/lib/generationTiming';

export interface GenerationTimingBarProps {
  startedAt?: string | null;
  finishedAt?: string | null;
  activeStartedAt?: string | null;
  activeDurationMs?: number | null;
  generationDurationMs?: number | null;
  status?: string | null;
  /** inline：宽松单行/自动换行；compact：紧凑网格卡片底部展示 */
  variant?: 'inline' | 'compact';
  className?: string;
}

/** 通用生成时间信息栏：严格展示真实开始时间、完成时间及扣除所有等待后的净耗时 */
export const GenerationTimingBar: React.FC<GenerationTimingBarProps> = ({
  startedAt,
  finishedAt,
  activeStartedAt,
  activeDurationMs,
  generationDurationMs,
  status,
  variant = 'inline',
  className = '',
}) => {
  const st = (status || '').toLowerCase();
  const isLiveRunning = st === 'running' || st === 'segmented';
  const isQueued = st === 'queued';

  const [nowMs, setNowMs] = useState<number>(() => Date.now());

  useEffect(() => {
    if (!isLiveRunning) return;
    setNowMs(Date.now());
    const timer = window.setInterval(() => setNowMs(Date.now()), 1000);
    return () => window.clearInterval(timer);
  }, [isLiveRunning]);

  const netMs = computeNetDurationMs(
    {
      status,
      started_at: startedAt,
      finished_at: finishedAt,
      active_started_at: activeStartedAt,
      active_duration_ms: activeDurationMs,
      generation_duration_ms: generationDurationMs,
    },
    nowMs,
  );

  // 对无任何生成记录且非排队/进行中的纯上传参考素材不渲染占位条
  if (!startedAt && !finishedAt && netMs == null && !isLiveRunning && !isQueued) {
    return null;
  }

  const startLabel = startedAt
    ? formatGenTimestamp(startedAt)
    : isQueued
      ? '排队等待中'
      : '—';

  const finishLabel = finishedAt
    ? formatGenTimestamp(finishedAt)
    : isLiveRunning
      ? '生成中…'
      : isQueued
        ? '等待执行'
        : '—';

  const durationLabel =
    isQueued && netMs == null
      ? '未计入排队'
      : formatGenDuration(netMs);

  const tooltip = [
    `开始时间：${startedAt ? formatGenFullTimestamp(startedAt) : isQueued ? '排队等待中' : '未记录'}`,
    `完成时间：${finishedAt ? formatGenFullTimestamp(finishedAt) : isLiveRunning ? '生成进行中' : '未记录'}`,
    `净生成耗时：${isQueued && netMs == null ? '排队中（已暂停计时）' : formatGenDuration(netMs)}（已扣除排队、槽位与人工验收等待时间）`,
  ].join('\n');

  if (variant === 'compact') {
    return (
      <div
        title={tooltip}
        className={`mt-1.5 flex flex-wrap items-center gap-x-2 gap-y-0.5 border-t border-[var(--border-subtle)] pt-1 text-[10.5px] leading-4 tabular-nums text-[var(--text-muted)] ${className}`}
      >
        <span className="inline-flex items-center gap-1">
          <Clock className="h-2.5 w-2.5 shrink-0 opacity-75" />
          <span>始 {startLabel}</span>
        </span>
        <span>·</span>
        <span>终 {finishLabel}</span>
        <span>·</span>
        <span className="font-medium text-[var(--text-secondary)]">耗时 {durationLabel}</span>
      </div>
    );
  }

  return (
    <div
      title={tooltip}
      className={`mt-2 flex flex-wrap items-center gap-x-3 gap-y-1 border-t border-[var(--border-subtle)] pt-1.5 text-[11px] tabular-nums text-[var(--text-muted)] ${className}`}
    >
      <span className="inline-flex items-center gap-1">
        <Clock className="h-3 w-3 shrink-0 opacity-75" />
        <span>开始 {startLabel}</span>
      </span>
      <span>完成 {finishLabel}</span>
      <span className="font-medium text-[var(--text-secondary)]">
        净耗时 {durationLabel}
      </span>
    </div>
  );
};
