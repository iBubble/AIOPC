import React, { useEffect, useRef, useState } from 'react';
import {
  AlertCircle,
  Check,
  CheckCircle2,
  ChevronDown,
  ChevronUp,
  Clock,
  Copy,
  Download,
  ExternalLink,
  Eye,
  Film,
  Loader2,
  Music,
  Pencil,
  Play,
  RefreshCw,
  RotateCcw,
  Slash,
  Timer,
  XCircle,
} from 'lucide-react';
import { copyTextToClipboard } from '@/lib/clipboard';
import {
  computeNetDurationMs,
  formatGenDuration,
} from '@/lib/generationTiming';
import { toThumbnailUrl } from '@/lib/mediaUrl';
import { isTaskQueued, resolveTaskStatusLabel } from '@/lib/taskQueueStatus';
import { GenerationTimingBar } from './GenerationTimingBar';
import { InlineDeleteConfirm } from './InlineDeleteConfirm';
import { TaskMediaPreview } from './TaskMediaPreview';
import {
  resolveCheckpointAssetUrl,
  resolveSegmentRegenStates,
  resolveTaskCheckpoint,
  taskNeedsRestitch,
} from './taskCheckpointUtils';
import type { TaskCheckpointItem, TaskRecord, TaskRetryMode, TaskStatus } from '@/types/api';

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

interface TaskProgressCardProps {
  task: TaskRecord;
  className?: string;
  /** 外部已有独立成片播放器时设为 true，避免重复渲染内置成品预览 */
  hideMediaPreview?: boolean;
  /** 外部已自定义多段视频切换预览时设为 true，避免重复渲染分段预览区 */
  hideCheckpointPreview?: boolean;
  /** 同卡内嵌的成品或过程媒体区域（位于进度与报错之后、底部操作栏之上） */
  mediaSlot?: React.ReactNode;
  /** 底部操作栏左侧辅助状态标识 */
  footerLeftSlot?: React.ReactNode;
  /** 底部操作栏右侧成品专属动作（排在「复用参数」「删除」左侧） */
  footerActionsSlot?: React.ReactNode;
  onCancel?: (task: TaskRecord) => void | Promise<unknown>;
  onRetry?: (task: TaskRecord, mode?: TaskRetryMode) => void | Promise<unknown>;
  onReuse?: (task: TaskRecord) => void | Promise<unknown>;
  onReview?: (task: TaskRecord) => void;
  onDelete?: (task: TaskRecord) => void | Promise<unknown>;
  onEditSegment?: (task: TaskRecord, item: TaskCheckpointItem) => void;
  onRestitch?: (task: TaskRecord) => void | Promise<unknown>;
  restitchBusy?: boolean;
}

interface StatusStyle {
  label: string;
  color: string;
  bg: string;
  border?: string;
  icon: React.ComponentType<{ className?: string }>;
  spin?: boolean;
}

const STATUS_MAP: Record<TaskStatus, StatusStyle> = {
  queued: { label: '排队中', color: 'var(--status-warn)', bg: 'var(--status-warn-soft)', border: 'var(--status-warn)', icon: Clock },
  running: { label: '生成中', color: 'var(--accent)', bg: 'var(--accent-soft)', icon: Loader2, spin: true },
  segmented: { label: '分段生成中', color: 'var(--accent)', bg: 'var(--accent-soft)', icon: Loader2, spin: true },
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
  className = '',
  hideMediaPreview = false,
  hideCheckpointPreview = false,
  mediaSlot,
  footerLeftSlot,
  footerActionsSlot,
  onCancel,
  onRetry,
  onReuse,
  onReview,
  onDelete,
  onEditSegment,
  onRestitch,
  restitchBusy = false,
}) => {
  const cfg = STATUS_MAP[task.status] ?? STATUS_MAP.queued;
  const Icon = cfg.icon;
  const pct = Math.max(0, Math.min(100, Math.round(task.progress ?? 0)));
  const isActive = task.status === 'queued' || task.status === 'running' || task.status === 'segmented';
  const isLiveRunning = task.status === 'running' || task.status === 'segmented';
  const canRetry = task.status === 'failed' || task.status === 'cancelled';
  const videoRefs = useRef<Record<string, HTMLVideoElement | null>>({});
  const [nowMs, setNowMs] = useState<number>(() => Date.now());
  const [errorExpanded, setErrorExpanded] = useState(false);
  const [copiedError, setCopiedError] = useState(false);
  const [checkpointExpanded, setCheckpointExpanded] = useState(false);
  const [completedSegsOpen, setCompletedSegsOpen] = useState(false);
  const [actionBusy, setActionBusy] = useState<'cancel' | 'retry-resume' | 'retry-restart' | 'delete' | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);
  const checkpoint = resolveTaskCheckpoint(task);
  const segRegenStates = resolveSegmentRegenStates(task);
  const needsRestitch = taskNeedsRestitch(task);
  const hasRunningSeg = Object.values(segRegenStates).some((s) => s.status === 'running');
  const hasVideoCheckpoint = checkpoint.items.some((it) => it.media_type === 'video');
  const defaultCheckpointLimit = hasVideoCheckpoint ? 6 : 4;

  const pauseOtherVideos = (activeKey: string) => {
    for (const [key, el] of Object.entries(videoRefs.current)) {
      if (key !== activeKey && el && !el.paused) {
        el.pause();
      }
    }
  };

  useEffect(() => {
    if (!isLiveRunning) return;
    setNowMs(Date.now());
    const timer = window.setInterval(() => setNowMs(Date.now()), 1000);
    return () => window.clearInterval(timer);
  }, [isLiveRunning]);

  const errorMessage = task.status === 'failed' ? resolveTaskErrorMessage(task) : '';
  const isLongError = errorMessage.length > 120 || errorMessage.includes('\n');
  const rawDetail =
    task.status === 'failed'
      ? (task.stage && task.stage !== errorMessage ? task.stage : '')
      : [task.stage, task.message].filter(Boolean).join(' · ');
  const detailText =
    rawDetail || (task.status === 'queued' ? '正在排队等待推理算力，轮到后将自动开始生成' : '');

  const runAction = async (
    kind: 'cancel' | 'retry-resume' | 'retry-restart' | 'delete',
    handler: () => void | Promise<unknown>,
  ) => {
    if (actionBusy) return;
    setActionBusy(kind);
    setActionError(null);
    try {
      await handler();
    } catch (err) {
      setActionError(
        err instanceof Error
          ? err.message
          : kind.startsWith('retry')
            ? '触发任务恢复失败'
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
    if (await copyTextToClipboard(errorMessage)) {
      setCopiedError(true);
      window.setTimeout(() => setCopiedError(false), 1800);
    }
  };

  const elapsedLabel = (() => {
    const netMs = computeNetDurationMs(task, nowMs);
    if (task.status === 'queued') {
      return netMs != null && netMs > 0 ? `等待算力 · 已累计 ${formatGenDuration(netMs)}` : '等待算力中';
    }
    if (isLiveRunning) {
      return netMs != null ? `已生成 ${formatGenDuration(netMs)}` : null;
    }
    if (netMs != null) {
      return `净耗时 ${formatGenDuration(netMs)}`;
    }
    return null;
  })();

  const queuedState = isTaskQueued(task.status);
  const statusText = resolveTaskStatusLabel(task);

  return (
    <div className={`studio-card rounded-xl p-4 transition-colors ${className}`}>
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center gap-2">
            <span
              className={`inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-[11px] font-medium ${
                queuedState ? 'border' : ''
              }`}
              style={{
                color: cfg.color,
                backgroundColor: cfg.bg,
                borderColor: queuedState ? cfg.border : undefined,
              }}
            >
              <Icon className={`h-3.5 w-3.5 ${cfg.spin ? 'animate-spin' : ''}`} />
              <span>{statusText}</span>
            </span>
            {elapsedLabel && (
              <span className="inline-flex items-center gap-1 rounded-full border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-0.5 font-mono text-[11px] text-[var(--text-secondary)]">
                <Timer className={`h-3 w-3 ${queuedState ? 'text-[var(--status-warn)]' : 'text-[var(--accent)]'}`} />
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
                    ? (queuedState ? 'var(--status-warn)' : 'var(--accent)')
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
                      : queuedState
                        ? 'var(--status-warn)'
                        : 'var(--accent)',
              }}
            />
          </div>
        )}
      </div>

      {/* 服务器中断自愈待命横幅 */}
      {task.status === 'failed' && checkpoint.autoResumePending && (
        <div className="mt-3 flex items-start gap-2 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-2 text-xs text-[var(--accent)]">
          <Loader2 className="mt-0.5 h-3.5 w-3.5 shrink-0 animate-spin" />
          <div className="min-w-0 flex-1 leading-relaxed">
            <span className="font-semibold">等待服务恢复后自动继续生成：</span>
            <span>
              已保留中断前进度（
              {checkpoint.completedCount > 0
                ? `已完成 ${checkpoint.completedCount}${checkpoint.totalCount > 0 ? `/${checkpoint.totalCount}` : ''} ${checkpoint.unit}`
                : `${pct}%`}
              ），推理节点就绪后将自动续跑，也可手动选择下方「继续生成」或「重新生成」。
            </span>
          </div>
        </div>
      )}

      {/* 已生成局部成果原处预览（进行中/失败/取消直接展示，已完成提供可展开逐段回放） */}
      {!hideCheckpointPreview && checkpoint.items.length > 0 && (task.status !== 'completed' || checkpoint.items.length > 1) && (
        <div className="mt-3 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-2.5">
          <div className="flex flex-wrap items-center justify-between gap-2 text-[11px] text-[var(--text-secondary)]">
            <span className="font-medium text-[var(--text-primary)]">
              {task.status === 'completed' ? '分镜分段原处预览' : '已保存局部成果'} · {checkpoint.items.length}
              {task.status !== 'completed' && checkpoint.totalCount > 0 ? `/${checkpoint.totalCount}` : ''} {checkpoint.unit}
            </span>
            {task.status === 'completed' ? (
              <button
                type="button"
                onClick={() => setCompletedSegsOpen((v) => !v)}
                className="inline-flex items-center gap-1 font-medium text-[var(--accent)] hover:underline"
              >
                <span>{completedSegsOpen ? '收起分段' : '展开逐段回放'}</span>
                {completedSegsOpen ? <ChevronUp className="h-3 w-3" /> : <ChevronDown className="h-3 w-3" />}
              </button>
            ) : (
              checkpoint.items.length > defaultCheckpointLimit && (
                <button
                  type="button"
                  onClick={() => setCheckpointExpanded((v) => !v)}
                  className="font-medium text-[var(--accent)] hover:underline"
                >
                  {checkpointExpanded ? '收起' : `查看全部 (${checkpoint.items.length})`}
                </button>
              )
            )}
          </div>
          {(task.status !== 'completed' || completedSegsOpen) && (
            <div
              className={`mt-2 grid gap-2 ${
                hasVideoCheckpoint ? 'grid-cols-1 sm:grid-cols-2 lg:grid-cols-3' : 'grid-cols-2 sm:grid-cols-4'
              }`}
            >
              {(task.status === 'completed' || checkpointExpanded
                ? checkpoint.items
                : checkpoint.items.slice(0, defaultCheckpointLimit)
              ).map((item) => {
                const url = resolveCheckpointAssetUrl(item);
                const itemKey = `${item.index}-${item.asset_id || url}`;
                const isImg = item.media_type === 'image';
                const isVid = item.media_type === 'video';
                const isAud = item.media_type === 'audio';
                const segState = segRegenStates[item.index];
                const editableSeg = task.status === 'completed' && isVid && Boolean(onEditSegment);
                const downloadHref = url
                  ? url.replace(/([?&])inline=1(&?)/i, (_, p1: string, p2: string) => (p1 === '?' && p2 ? '?' : '')).replace(/[?&]$/, '')
                  : '';
                const cardBorderClass =
                  segState?.status === 'running'
                    ? 'border-[var(--accent)] ring-1 ring-[var(--accent-border)]'
                    : segState?.status === 'completed'
                      ? 'border-[var(--status-ok)]'
                      : segState?.status === 'failed'
                        ? 'border-[var(--status-err)]'
                        : 'border-[var(--border-subtle)]';
                return (
                  <div
                    key={itemKey}
                    className={`overflow-hidden rounded-lg border bg-[var(--bg-surface)] transition-colors ${cardBorderClass}`}
                  >
                    {isImg && url ? (
                      <a href={url} target="_blank" rel="noreferrer" className="block aspect-square bg-[var(--bg-input)]">
                        <img
                          src={toThumbnailUrl(url)}
                          alt={item.label || `第 ${item.index} ${checkpoint.unit}`}
                          loading="lazy"
                          className="h-full w-full object-cover"
                        />
                      </a>
                    ) : isVid && url ? (
                      <video
                        ref={(el) => {
                          videoRefs.current[itemKey] = el;
                        }}
                        src={url}
                        controls
                        playsInline
                        preload="metadata"
                        onPlay={() => pauseOtherVideos(itemKey)}
                        onClick={(e) => e.stopPropagation()}
                        className="aspect-video w-full bg-black object-contain"
                      />
                    ) : isAud && url ? (
                      <div className="space-y-1.5 bg-[var(--bg-input)] p-2">
                        <div className="flex items-center gap-1 text-[11px] text-[var(--text-secondary)]">
                          <Music className="h-3.5 w-3.5 text-[var(--accent)]" />
                          <span className="truncate">{item.label || `第 ${item.index} ${checkpoint.unit}`}</span>
                        </div>
                        <audio src={url} controls preload="metadata" onClick={(e) => e.stopPropagation()} className="h-8 w-full" />
                      </div>
                    ) : (
                      <div className="flex items-center justify-center gap-1 bg-[var(--bg-input)] px-2 py-2.5 text-[11px] text-[var(--text-secondary)]">
                        <Film className="h-3.5 w-3.5 text-[var(--accent)]" />
                        <span className="truncate">{item.label || `第 ${item.index} ${checkpoint.unit}`}</span>
                      </div>
                    )}
                    {url && (
                      <div className="flex items-center justify-between gap-1 px-2 py-1 text-[10px] text-[var(--text-muted)]">
                        <div className="flex min-w-0 items-center gap-1">
                          {editableSeg ? (
                            <button
                              type="button"
                              onClick={() => onEditSegment?.(task, item)}
                              className="truncate font-medium text-[var(--text-secondary)] hover:text-[var(--accent)]"
                              title="点击修改并重新生成本段"
                            >
                              {item.label || `#${item.index}`}
                            </button>
                          ) : (
                            <span className="truncate font-medium text-[var(--text-secondary)]">{item.label || `#${item.index}`}</span>
                          )}
                          {typeof item.duration_sec === 'number' && item.duration_sec > 0 && (
                            <span className="shrink-0 rounded bg-[var(--bg-elevated)] px-1 font-mono text-[9px] text-[var(--accent)]">
                              {item.duration_sec}s
                            </span>
                          )}
                          {segState?.status === 'running' && (
                            <span className="inline-flex shrink-0 items-center gap-0.5 rounded bg-[var(--accent-soft)] px-1 font-medium text-[9px] text-[var(--accent)]">
                              <Loader2 className="h-2.5 w-2.5 animate-spin" />重生成中
                            </span>
                          )}
                          {segState?.status === 'completed' && (
                            <span className="shrink-0 rounded bg-[var(--status-ok-soft)] px-1 font-medium text-[9px] text-[var(--status-ok)]">
                              已重生成
                            </span>
                          )}
                          {segState?.status === 'failed' && (
                            <span className="shrink-0 rounded bg-[var(--status-err-soft)] px-1 font-medium text-[9px] text-[var(--status-err)]">
                              重生成失败
                            </span>
                          )}
                        </div>
                        <div className="flex shrink-0 items-center gap-1.5">
                          {editableSeg && (
                            <button
                              type="button"
                              disabled={segState?.status === 'running'}
                              onClick={() => onEditSegment?.(task, item)}
                              title="修改提示词或重新生成本片段"
                              className="inline-flex items-center gap-0.5 rounded border border-[var(--accent-border)] bg-[var(--accent-soft)] px-1.5 py-0.5 text-[10px] font-medium text-[var(--accent)] hover:opacity-90 disabled:opacity-50"
                            >
                              <Pencil className="h-2.5 w-2.5" />
                              <span>修改/重生成</span>
                            </button>
                          )}
                          <a href={url} target="_blank" rel="noreferrer" title="新窗口打开" className="hover:text-[var(--accent)]">
                            <ExternalLink className="h-3 w-3" />
                          </a>
                          <a href={downloadHref} download title="下载分段" className="hover:text-[var(--accent)]">
                            <Download className="h-3 w-3" />
                          </a>
                        </div>
                      </div>
                    )}
                  </div>
                );
              })}
            </div>
          )}
          {task.status === 'completed' && completedSegsOpen && onRestitch && (
            <div className="mt-2.5 flex flex-wrap items-center justify-between gap-2 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-3 py-2">
              <span className="text-[11px] text-[var(--text-secondary)]">
                {hasRunningSeg
                  ? '有分段正在后台重生成中，完成后请点击右侧「重新成片」'
                  : needsRestitch
                    ? '分段画面或时长已更新 · 请点击右侧「重新成片」快速拼接并保留原配乐'
                    : '点击上方任意片段「修改/重生成」调整后，可点击右侧「重新成片」重新拼接'}
              </span>
              <button
                type="button"
                disabled={restitchBusy || hasRunningSeg}
                onClick={() => void onRestitch(task)}
                className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-semibold transition-opacity disabled:opacity-50 ${
                  needsRestitch && !hasRunningSeg
                    ? 'bg-[var(--accent)] text-[var(--accent-fg)] hover:opacity-90'
                    : 'border border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)] hover:opacity-90'
                }`}
              >
                {restitchBusy ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <RefreshCw className="h-3.5 w-3.5" />}
                <span>{restitchBusy ? '重新拼接中...' : '重新成片'}</span>
              </button>
            </div>
          )}
        </div>
      )}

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

      {/* 同一卡片内的过程/成品媒体预览与自定义播放区 */}
      {mediaSlot ? (
        <div className="mt-3">{mediaSlot}</div>
      ) : (
        task.status === 'completed' && !hideMediaPreview && <TaskMediaPreview task={task} />
      )}

      {/* 底部操作栏：左侧状态标签，右侧固定把「复用参数」与「删除」放在成品右下角 */}
      <div className="mt-3 flex flex-wrap items-center justify-between gap-2">
        {footerLeftSlot ? (
          <div className="flex flex-wrap items-center gap-2 text-xs">{footerLeftSlot}</div>
        ) : (
          <span />
        )}
        <div className="ml-auto flex flex-wrap items-center justify-end gap-2">
          {isActive && onCancel && (
            <button
              type="button"
              disabled={actionBusy !== null}
              onClick={() => void runAction('cancel', () => onCancel(task))}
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
          {canRetry && onRetry && checkpoint.canResume && (
            <button
              type="button"
              disabled={actionBusy !== null}
              onClick={() => void runAction('retry-resume', () => onRetry(task, 'resume'))}
              className="inline-flex items-center gap-1 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2.5 py-1 text-xs font-medium text-[var(--accent)] hover:opacity-90 transition-opacity disabled:opacity-50"
            >
              {actionBusy === 'retry-resume' ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Play className="h-3.5 w-3.5" />}
              <span>{actionBusy === 'retry-resume' ? '继续中...' : '继续生成'}</span>
            </button>
          )}
          {canRetry && onRetry && (
            <button
              type="button"
              disabled={actionBusy !== null}
              onClick={() => void runAction('retry-restart', () => onRetry(task, 'restart'))}
              className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-xs font-medium text-[var(--text-secondary)] hover:border-[var(--accent-border)] hover:text-[var(--accent)] transition-colors disabled:opacity-50"
            >
              {actionBusy === 'retry-restart' ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <RotateCcw className="h-3.5 w-3.5" />}
              <span>{actionBusy === 'retry-restart' ? '重排中...' : '重新生成'}</span>
            </button>
          )}
          {footerActionsSlot}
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
              onConfirm={() => runAction('delete', () => onDelete(task))}
            />
          )}
        </div>
      </div>

      {/* 卡片底部生成时间信息（开始时间、完成时间、扣除等待后的净耗时） */}
      <GenerationTimingBar
        startedAt={task.started_at}
        finishedAt={task.finished_at}
        activeStartedAt={task.active_started_at}
        activeDurationMs={task.active_duration_ms}
        generationDurationMs={task.generation_duration_ms}
        status={task.status}
        variant="inline"
      />
    </div>
  );
};
