import React, { useEffect, useRef, useState } from 'react';
import {
  AlertCircle,
  Check,
  CheckCircle2,
  ChevronDown,
  ChevronUp,
  Clock,
  Copy,
  Eye,
  Loader2,
  RotateCcw,
  Slash,
  Timer,
  XCircle,
} from 'lucide-react';
import { InlineDeleteConfirm } from './InlineDeleteConfirm';
import { TaskMediaPreview } from './TaskMediaPreview';
import type { TaskRecord, TaskStatus } from '@/types/api';

function resolveTaskErrorMessage(task: TaskRecord): string {
  const payload = (task.result_payload ?? {}) as Record<string, unknown>;
  const candidates = [
    task.error_message,
    task.status === 'failed' ? task.message : undefined,
    typeof payload.error_message === 'string' ? payload.error_message : undefined,
    typeof payload.error === 'string' ? payload.error : undefined,
  ];
  for (const c of candidates) {
    if (typeof c === 'string' && c.trim()) return c.trim();
  }
  return '';
}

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
  /** 外部已有独立成片播放器时设为 true，避免重复渲染内置成品预览 */
  hideMediaPreview?: boolean;
  onCancel?: (task: TaskRecord) => void | Promise<unknown>;
  onRetry?: (task: TaskRecord) => void | Promise<unknown>;
  onReuse?: (task: TaskRecord) => void | Promise<unknown>;
  onReview?: (task: TaskRecord) => void;
  onDelete?: (task: TaskRecord) => void | Promise<unknown>;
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
  hideMediaPreview = false,
  onCancel,
  onRetry,
  onReuse,
  onReview,
  onDelete,
}) => {
  const cfg = STATUS_MAP[task.status] ?? STATUS_MAP.queued;
  const Icon = cfg.icon;
  const pct = Math.max(0, Math.min(100, Math.round(task.progress ?? 0)));
  const isActive = task.status === 'queued' || task.status === 'running' || task.status === 'segmented';
  const canRetry = task.status === 'failed' || task.status === 'cancelled';
  const fallbackStartRef = useRef<number>(Date.now());
  const startMs = parseTs(task.created_at) ?? fallbackStartRef.current;
  const [nowMs, setNowMs] = useState<number>(() => Date.now());
  const [errorExpanded, setErrorExpanded] = useState(false);
  const [copiedError, setCopiedError] = useState(false);
  const [actionBusy, setActionBusy] = useState<'cancel' | 'retry' | 'delete' | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);

  useEffect(() => {
    if (!isActive) return;
    setNowMs(Date.now());
    const timer = window.setInterval(() => setNowMs(Date.now()), 1000);
    return () => window.clearInterval(timer);
  }, [isActive]);

  const errorMessage = task.status === 'failed' ? resolveTaskErrorMessage(task) : '';
  const isLongError = errorMessage.length > 120 || errorMessage.includes('\n');
  const detailText =
    task.status === 'failed'
      ? (task.stage && task.stage !== errorMessage ? task.stage : '')
      : [task.stage, task.message].filter(Boolean).join(' · ');

  const runAction = async (
    kind: 'cancel' | 'retry' | 'delete',
    handler: (t: TaskRecord) => void | Promise<unknown>,
  ) => {
    if (actionBusy) return;
    setActionBusy(kind);
    setActionError(null);
    try {
      await handler(task);
    } catch (err) {
      setActionError(
        err instanceof Error
          ? err.message
          : kind === 'retry'
            ? '触发断点重试失败'
            : kind === 'delete'
              ? '删除任务失败'
              : '取消任务失败',
      );
    } finally {
      setActionBusy(null);
    }
  };

  const handleCopyError = async () => {
    if (!errorMessage) return;
    await navigator.clipboard?.writeText(errorMessage).catch(() => undefined);
    setCopiedError(true);
    window.setTimeout(() => setCopiedError(false), 1800);
  };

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

      {/* 失败原因高亮提示条（支持长错误展开/收起与一键复制） */}
      {task.status === 'failed' && (
        <div
          role="alert"
          className="mt-3 rounded-xl border border-[var(--status-err)] bg-[var(--status-err-soft)] px-3 py-2.5 text-xs text-[var(--status-err)]"
        >
          <div className="flex items-start gap-2">
            <AlertCircle className="mt-0.5 h-3.5 w-3.5 shrink-0" />
            <div className="min-w-0 flex-1 space-y-1.5">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="font-semibold">失败原因</span>
                <div className="flex items-center gap-2">
                  {errorMessage && (
                    <button
                      type="button"
                      onClick={() => void handleCopyError()}
                      className="inline-flex items-center gap-1 rounded-md border border-[var(--status-err)] px-1.5 py-0.5 text-[10px] font-medium opacity-85 hover:opacity-100"
                    >
                      {copiedError ? <Check className="h-3 w-3" /> : <Copy className="h-3 w-3" />}
                      <span>{copiedError ? '已复制' : '复制报错'}</span>
                    </button>
                  )}
                  {isLongError && (
                    <button
                      type="button"
                      onClick={() => setErrorExpanded((v) => !v)}
                      className="inline-flex items-center gap-0.5 text-[11px] font-medium underline underline-offset-2"
                    >
                      <span>{errorExpanded ? '收起' : '展开完整错误'}</span>
                      {errorExpanded ? <ChevronUp className="h-3 w-3" /> : <ChevronDown className="h-3 w-3" />}
                    </button>
                  )}
                </div>
              </div>
              <p
                className={`break-all font-mono text-[11px] leading-relaxed whitespace-pre-wrap ${
                  !errorExpanded && isLongError ? 'line-clamp-2' : ''
                }`}
              >
                {errorMessage || '任务执行异常（未返回详细报错信息，可点击下方「断点重试」重新执行）'}
              </p>
            </div>
          </div>
        </div>
      )}

      {actionError && (
        <div className="mt-2.5 rounded-lg border border-[var(--status-err)] bg-[var(--status-err-soft)] px-2.5 py-1.5 text-[11px] text-[var(--status-err)]">
          {actionError}
        </div>
      )}

      {/* 已完成任务自动渲染内置成品预览与一键下载区 */}
      {task.status === 'completed' && !hideMediaPreview && <TaskMediaPreview task={task} />}

      {/* 底部操作栏 */}
      <div className="mt-3.5 flex flex-wrap items-center justify-end gap-2">
        {isActive && onCancel && (
          <button
            type="button"
            disabled={actionBusy !== null}
            onClick={() => void runAction('cancel', onCancel)}
            className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-xs font-medium text-[var(--text-secondary)] hover:border-[var(--status-err)] hover:text-[var(--status-err)] transition-colors disabled:opacity-50"
          >
            {actionBusy === 'cancel' ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Slash className="h-3.5 w-3.5" />}
            <span>{actionBusy === 'cancel' ? '取消中...' : '取消'}</span>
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
            disabled={actionBusy !== null}
            onClick={() => void runAction('retry', onRetry)}
            className="inline-flex items-center gap-1 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2.5 py-1 text-xs font-medium text-[var(--accent)] hover:opacity-90 transition-opacity disabled:opacity-50"
          >
            {actionBusy === 'retry' ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <RotateCcw className="h-3.5 w-3.5" />}
            <span>{actionBusy === 'retry' ? '重试中...' : '断点重试'}</span>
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
        {onDelete && (
          <InlineDeleteConfirm
            title="删除该任务与成片记录"
            label="删除"
            disabled={actionBusy !== null}
            onConfirm={() => runAction('delete', onDelete)}
          />
        )}
      </div>
    </div>
  );
};
