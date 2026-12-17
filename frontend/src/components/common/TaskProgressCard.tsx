import React, { useEffect, useRef, useState } from 'react';
import {
  CheckCircle2,
  Clock,
  Copy,
  Eye,
  Loader2,
  RotateCcw,
  Slash,
  Timer,
  XCircle,
} from 'lucide-react';
import type { TaskRecord, TaskStatus } from '@/types/api';

function formatElapsed(sec: number): string {
  const s = Math.max(0, Math.floor(sec));
  if (s < 60) return `${s}s`;
  const m = Math.floor(s / 60);
  const rem = s % 60;
  return `${m}m ${rem}s`;
}

function parseTs(iso?: string): number | null {
  if (!iso) return null;
  const ms = Date.parse(iso);
  return Number.isFinite(ms) ? ms : null;
}

interface TaskProgressCardProps {
  task: TaskRecord;
  onCancel?: (task: TaskRecord) => void;
  onRetry?: (task: TaskRecord) => void;
  onReuse?: (task: TaskRecord) => void;
  onReview?: (task: TaskRecord) => void;
}

interface StatusStyle {
  label: string;
  color: string;
  bg: string;
  icon: React.ComponentType<{ className?: string }>;
  spin?: boolean;
}

const STATUS_MAP: Record<TaskStatus, StatusStyle> = {
  queued: { label: '排队中', color: 'var(--text-secondary)', bg: 'var(--bg-elevated)', icon: Clock },
  running: { label: '生成中', color: 'var(--accent)', bg: 'var(--accent-soft)', icon: Loader2, spin: true },
  segmented: { label: '分段采样中', color: 'var(--accent)', bg: 'var(--accent-soft)', icon: Loader2, spin: true },
  pending_review: { label: '待人工验收', color: 'var(--status-warn)', bg: 'var(--status-warn-soft)', icon: Eye },
  completed: { label: '已完成', color: 'var(--status-ok)', bg: 'var(--status-ok-soft)', icon: CheckCircle2 },
  cancelled: { label: '已取消', color: 'var(--text-muted)', bg: 'var(--bg-elevated)', icon: Slash },
  failed: { label: '执行失败', color: 'var(--status-err)', bg: 'var(--status-err-soft)', icon: XCircle },
};

/**
 * 通用异步任务进度卡片：支持 7 态状态机、分段采样进度（第 X/Y 段）与取消/重试/复用操作
 */
export const TaskProgressCard: React.FC<TaskProgressCardProps> = ({
  task,
  onCancel,
  onRetry,
  onReuse,
  onReview,
}) => {
  const cfg = STATUS_MAP[task.status] ?? STATUS_MAP.queued;
  const Icon = cfg.icon;
  const pct = Math.max(0, Math.min(100, Math.round(task.progress ?? 0)));
  const isActive = task.status === 'queued' || task.status === 'running' || task.status === 'segmented';
  const canRetry = task.status === 'failed' || task.status === 'cancelled';
  const fallbackStartRef = useRef<number>(Date.now());
  const startMs = parseTs(task.created_at) ?? fallbackStartRef.current;
  const [nowMs, setNowMs] = useState<number>(() => Date.now());

  useEffect(() => {
    if (!isActive) return;
    setNowMs(Date.now());
    const timer = window.setInterval(() => setNowMs(Date.now()), 1000);
    return () => window.clearInterval(timer);
  }, [isActive]);

  const elapsedLabel = (() => {
    if (isActive) {
      return `已耗时 ${formatElapsed((nowMs - startMs) / 1000)}`;
    }
    const endMs = parseTs(task.updated_at);
    if (task.status === 'completed' && endMs && endMs >= startMs) {
      const diffSec = (endMs - startMs) / 1000;
      if (diffSec < 3600) {
        return diffSec < 10 ? `耗时 ${diffSec.toFixed(1)}s` : `耗时 ${formatElapsed(diffSec)}`;
      }
    }
    return null;
  })();

  const detailText = [task.stage, task.message || task.error_message].filter(Boolean).join(' · ');

  const statusText =
    task.status === 'segmented' && task.seg_idx && task.seg_total
      ? `分段采样 · 第 ${task.seg_idx}/${task.seg_total} 段`
      : cfg.label;

  return (
    <div className="studio-card rounded-xl p-4 transition-colors">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center gap-2">
            <span
              className="inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-[11px] font-medium"
              style={{ color: cfg.color, backgroundColor: cfg.bg }}
            >
              <Icon className={`h-3.5 w-3.5 ${cfg.spin ? 'animate-spin' : ''}`} />
              <span>{statusText}</span>
            </span>
            {elapsedLabel && (
              <span className="inline-flex items-center gap-1 rounded-full border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-0.5 font-mono text-[11px] text-[var(--text-secondary)]">
                <Timer className="h-3 w-3 text-[var(--accent)]" />
                <span>{elapsedLabel}</span>
              </span>
            )}
            <span className="font-mono text-[11px] text-[var(--text-muted)] truncate">
              {task.id || task.task_id}
            </span>
          </div>

          <h3 className="mt-2 truncate text-sm font-semibold text-[var(--text-primary)]">
            {task.title || `${task.module} 异步渲染任务`}
          </h3>
          {detailText && (
            <p className="mt-0.5 text-xs text-[var(--text-secondary)]">
              {detailText}
            </p>
          )}
        </div>

        <span className="font-mono text-sm font-semibold text-[var(--text-primary)]">{pct}%</span>
      </div>

      {/* 进度条（分段任务按段数渲染精细分段指示） */}
      <div className="mt-3">
        {task.seg_total && task.seg_total > 1 ? (
          <div className="grid gap-1" style={{ gridTemplateColumns: `repeat(${Math.min(task.seg_total, 20)}, minmax(0, 1fr))` }}>
            {Array.from({ length: Math.min(task.seg_total, 20) }).map((_, idx) => {
              const segNo = idx + 1;
              const current = task.seg_idx ?? 0;
              const bg =
                task.status === 'completed' || segNo < current
                  ? 'var(--status-ok)'
                  : segNo === current
                    ? 'var(--accent)'
                    : 'var(--bg-input)';
              return <div key={segNo} className="h-1.5 rounded-full transition-colors" style={{ backgroundColor: bg }} />;
            })}
          </div>
        ) : (
          <div className="h-1.5 w-full overflow-hidden rounded-full bg-[var(--bg-input)]">
            <div
              className="h-full rounded-full transition-[width] duration-300"
              style={{
                width: `${pct}%`,
                backgroundColor:
                  task.status === 'failed'
                    ? 'var(--status-err)'
                    : task.status === 'completed'
                      ? 'var(--status-ok)'
                      : 'var(--accent)',
              }}
            />
          </div>
        )}
      </div>

      {/* 底部操作栏 */}
      <div className="mt-3.5 flex flex-wrap items-center justify-end gap-2">
        {isActive && onCancel && (
          <button
            type="button"
            onClick={() => onCancel(task)}
            className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-xs font-medium text-[var(--text-secondary)] hover:border-[var(--status-err)] hover:text-[var(--status-err)] transition-colors"
          >
            <Slash className="h-3.5 w-3.5" />
            <span>取消</span>
          </button>
        )}
        {task.status === 'pending_review' && onReview && (
          <button
            type="button"
            onClick={() => onReview(task)}
            className="inline-flex items-center gap-1 rounded-lg bg-[var(--status-warn)] px-2.5 py-1 text-xs font-medium text-[var(--accent-fg)] hover:opacity-90 transition-opacity"
          >
            <Eye className="h-3.5 w-3.5" />
            <span>前往验收</span>
          </button>
        )}
        {canRetry && onRetry && (
          <button
            type="button"
            onClick={() => onRetry(task)}
            className="inline-flex items-center gap-1 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2.5 py-1 text-xs font-medium text-[var(--accent)] hover:opacity-90 transition-opacity"
          >
            <RotateCcw className="h-3.5 w-3.5" />
            <span>断点重试</span>
          </button>
        )}
        {onReuse && (
          <button
            type="button"
            onClick={() => onReuse(task)}
            className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-xs font-medium text-[var(--text-secondary)] hover:border-[var(--border-strong)] hover:text-[var(--text-primary)] transition-colors"
          >
            <Copy className="h-3.5 w-3.5" />
            <span>复用参数</span>
          </button>
        )}
      </div>
    </div>
  );
};
