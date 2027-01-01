import React from 'react';
import { Copy, Disc3, Loader2, Radio, RefreshCw } from 'lucide-react';
import { GenerationTimingBar } from '@/components/common/GenerationTimingBar';
import { InlineDeleteConfirm } from '@/components/common/InlineDeleteConfirm';
import { TaskProgressCard } from '@/components/common/TaskProgressCard';
import { summarizeActiveTasks } from '@/lib/taskQueueStatus';
import type { TaskRecord, TaskRetryMode } from '@/types/api';
import { WaveformAudioPlayer } from './WaveformAudioPlayer';
import { formatDuration, resolveMusicAudioUrl } from './types';

interface MusicTaskQueueProps {
  tasks: TaskRecord[];
  loading: boolean;
  sseConnected: boolean;
  onRefresh: () => void;
  onCancel: (task: TaskRecord) => void | Promise<unknown>;
  onRetry: (task: TaskRecord, mode?: TaskRetryMode) => void | Promise<unknown>;
  onReuse: (task: TaskRecord) => void | Promise<unknown>;
  onDelete?: (task: TaskRecord) => void | Promise<unknown>;
}

/** 右侧异步音乐生成任务队列：SSE 实时进度 + 已完成波形播放与参数复用 */
export const MusicTaskQueue: React.FC<MusicTaskQueueProps> = ({
  tasks,
  loading,
  sseConnected,
  onRefresh,
  onCancel,
  onRetry,
  onReuse,
  onDelete,
}) => {
  const breakdown = summarizeActiveTasks(tasks);
  const doneCount = tasks.filter((t) => t.status === 'completed').length;

  return (
    <div className="space-y-4">
      <div className="studio-card flex flex-wrap items-center justify-between gap-2 rounded-2xl px-4 py-3">
        <div className="flex items-center gap-2.5">
          <Disc3 className="h-4 w-4 text-[var(--accent)]" />
          <div>
            <h2 className="text-sm font-semibold text-[var(--text-primary)]">音乐任务队列</h2>
            <p className="text-[11px] text-[var(--text-muted)]">
              {breakdown.total > 0 ? `${breakdown.summaryText} · ` : '进行中 0 · '}已完成 {doneCount} · 共 {tasks.length} 首
            </p>
          </div>
        </div>

        <div className="flex items-center gap-2">
          <span
            className="inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-medium"
            style={{
              color: sseConnected ? 'var(--status-ok)' : 'var(--text-muted)',
              backgroundColor: sseConnected ? 'var(--status-ok-soft)' : 'var(--bg-elevated)',
            }}
          >
            <Radio className="h-3 w-3" />
            <span>{sseConnected ? 'SSE 实时推送' : '队列轮询就绪'}</span>
          </span>
          <button
            type="button"
            onClick={onRefresh}
            disabled={loading}
            className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
            <span>刷新</span>
          </button>
        </div>
      </div>

      {loading && tasks.length === 0 ? (
        <div className="studio-card flex flex-col items-center justify-center rounded-2xl py-16 text-xs text-[var(--text-muted)]">
          <Loader2 className="mb-2 h-5 w-5 animate-spin text-[var(--accent)]" />
          <span>正在加载音乐创作队列...</span>
        </div>
      ) : tasks.length === 0 ? (
        <div className="studio-card flex flex-col items-center justify-center rounded-2xl px-6 py-16 text-center">
          <div className="mb-3 flex h-11 w-11 items-center justify-center rounded-xl bg-[var(--accent-soft)] text-[var(--accent)]">
            <Disc3 className="h-5 w-5" />
          </div>
          <h3 className="text-sm font-semibold text-[var(--text-primary)]">暂无音乐创作任务</h3>
          <p className="mt-1 max-w-xs text-xs leading-relaxed text-[var(--text-muted)]">
            在左侧填写曲风与结构化歌词（或点击右上角示例模板），提交后将在此实时显示 YuE2 编曲进度与波形试听。
          </p>
        </div>
      ) : (
        <div className="space-y-3">
          {tasks.map((task) => {
            const taskKey = task.id || task.task_id || '';
            if (task.status !== 'completed') {
              return (
                <TaskProgressCard
                  key={taskKey}
                  task={task}
                  onCancel={onCancel}
                  onRetry={onRetry}
                  onReuse={onReuse}
                  onDelete={onDelete}
                />
              );
            }

            const audioUrl = resolveMusicAudioUrl(task);
            const snap = (task.params_snapshot || {}) as Record<string, unknown>;
            const resPayload = (task.result_payload || {}) as Record<string, unknown>;
            const rawStyleText =
              typeof resPayload.actual_style === 'string' && resPayload.actual_style.trim()
                ? resPayload.actual_style.trim()
                : typeof snap.actual_style === 'string' && snap.actual_style.trim()
                  ? snap.actual_style.trim()
                  : typeof snap.style === 'string'
                    ? snap.style
                    : '';
            const styleText = rawStyleText.replace(/\*\*/g, '').trim();
            const seedVal = snap.seed !== undefined && snap.seed !== null ? String(snap.seed) : '';
            const durVal =
              typeof resPayload.duration_sec === 'number' && resPayload.duration_sec > 0
                ? resPayload.duration_sec
                : typeof resPayload.duration === 'number' && resPayload.duration > 0
                  ? resPayload.duration
                  : typeof snap.duration_sec === 'number'
                    ? snap.duration_sec
                    : typeof snap.duration === 'number'
                      ? snap.duration
                      : 0;
            const isInst = Boolean(resPayload.instrumental ?? snap.instrumental);
            const voiceName =
              typeof resPayload.voice_name === 'string' && resPayload.voice_name.trim()
                ? resPayload.voice_name.trim()
                : typeof snap.voice_name === 'string' && snap.voice_name.trim()
                  ? snap.voice_name.trim()
                  : '';

            return (
              <div key={taskKey} className="studio-card space-y-3 rounded-2xl p-4">
                <div className="flex flex-wrap items-start justify-between gap-2">
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <span className="rounded-full bg-[var(--status-ok-soft)] px-2 py-0.5 text-[11px] font-medium text-[var(--status-ok)]">
                        成曲就绪
                      </span>
                      {isInst && (
                        <span className="rounded-full border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2 py-0.5 text-[11px] font-medium text-[var(--accent)]">
                          纯音乐·无人声
                        </span>
                      )}
                      {!isInst && voiceName && (
                        <span className="rounded-full border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2 py-0.5 text-[11px] font-medium text-[var(--accent)]">
                          音色：{voiceName}
                        </span>
                      )}
                      {durVal > 0 && (
                        <span className="font-mono text-[11px] text-[var(--text-muted)]">
                          {formatDuration(durVal)}
                        </span>
                      )}
                      {seedVal && (
                        <span className="font-mono text-[11px] text-[var(--text-muted)]">
                          Seed #{seedVal}
                        </span>
                      )}
                    </div>
                    <h3 className="mt-1.5 truncate text-sm font-semibold text-[var(--text-primary)]">
                      {task.title || '未命名 AI 音乐作品'}
                    </h3>
                  </div>

                  <div className="flex shrink-0 items-center gap-1.5">
                    <button
                      type="button"
                      onClick={() => onReuse(task)}
                      className="inline-flex shrink-0 items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-xs font-medium text-[var(--text-secondary)] transition-colors hover:border-[var(--accent-border)] hover:text-[var(--accent)]"
                    >
                      <Copy className="h-3.5 w-3.5" />
                      <span>复用曲风/歌词/种子</span>
                    </button>
                    {onDelete && (
                      <InlineDeleteConfirm
                        title="删除该歌曲与任务记录"
                        onConfirm={async () => {
                          await onDelete(task);
                        }}
                      />
                    )}
                  </div>
                </div>

                <WaveformAudioPlayer
                  src={audioUrl}
                  title={task.title || 'AI 音乐成品'}
                  seedKey={taskKey}
                  durationHint={durVal}
                  downloadName={task.title || taskKey}
                />

                <details className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2">
                  <summary className="cursor-pointer select-none text-xs font-medium text-[var(--text-secondary)] hover:text-[var(--accent)]">
                    此作品实际使用的曲风
                  </summary>
                  <pre className="mt-2 whitespace-pre-wrap break-words font-sans text-xs leading-relaxed text-[var(--text-primary)]">
                    {styleText || '旧任务未保存曲风'}
                  </pre>
                  <p className="mt-1.5 text-[11px] text-[var(--text-muted)]">
                    上限 {durVal > 0 ? `${durVal} 秒` : '默认'} · 种子 {seedVal || '未记录'}。左侧为独立草稿，仅点击“复用曲风/歌词/种子”时才载入。
                  </p>
                </details>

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
          })}
        </div>
      )}
    </div>
  );
};
