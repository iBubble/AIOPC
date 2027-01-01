import React, { useEffect, useMemo, useState } from 'react';
import { CheckCircle2, Eye, Film, ShieldAlert } from 'lucide-react';
import { InlineDeleteConfirm } from '@/components/common/InlineDeleteConfirm';
import { SplitScrollGrid, SplitScrollPane } from '@/components/common/SplitScrollLayout';
import { api } from '@/lib/api';
import { ReviewConfirmPanel } from './ReviewConfirmPanel';
import { SyncComparePlayer } from './SyncComparePlayer';
import { ENHANCE_MODES, resolveHdTaskMeta, type VideoHdTask } from './types';

interface WatermarkReviewDeskProps {
  tasks: VideoHdTask[];
  selectedTaskId: string | null;
  onSelectTask: (taskId: string) => void;
  onConfirmed: (taskId: string, downloadUrl?: string) => void;
  onRejected?: (taskId: string) => void;
  onDelete?: (task: VideoHdTask) => Promise<void> | void;
}

/** 11 视频高清处理：无水印预览验收工作台 */
export const WatermarkReviewDesk: React.FC<WatermarkReviewDeskProps> = ({
  tasks,
  selectedTaskId,
  onSelectTask,
  onConfirmed,
  onRejected,
  onDelete,
}) => {
  const [filter, setFilter] = useState<'all' | 'pending' | 'approved'>('all');

  const reviewable = useMemo(
    () => tasks.filter((t) => t.status === 'pending_review' || t.status === 'completed'),
    [tasks],
  );

  const filtered = useMemo(() => {
    if (filter === 'pending') return reviewable.filter((t) => t.status === 'pending_review');
    if (filter === 'approved') return reviewable.filter((t) => t.status === 'completed');
    return reviewable;
  }, [reviewable, filter]);

  const [detailMap, setDetailMap] = useState<Record<string, VideoHdTask>>({});

  const baseActiveTask =
    filtered.find((t) => (t.id || t.task_id) === selectedTaskId) ??
    reviewable.find((t) => (t.id || t.task_id) === selectedTaskId) ??
    filtered[0] ??
    null;

  const baseTaskId = baseActiveTask ? baseActiveTask.id || baseActiveTask.task_id || '' : '';
  const activeTask = baseActiveTask && baseTaskId && detailMap[baseTaskId]
    ? { ...baseActiveTask, ...detailMap[baseTaskId] }
    : baseActiveTask;

  const activeMeta = activeTask ? resolveHdTaskMeta(activeTask) : null;

  useEffect(() => {
    if (!baseTaskId || !activeMeta || activeMeta.sourceUrl || detailMap[baseTaskId]) return;
    let alive = true;
    api
      .get<VideoHdTask>(`/api/v1/tasks/${encodeURIComponent(baseTaskId)}`)
      .then((detail) => {
        if (alive && detail && (detail.id || detail.task_id)) {
          setDetailMap((prev) => ({ ...prev, [baseTaskId]: detail }));
        }
      })
      .catch(() => undefined);
    return () => {
      alive = false;
    };
  }, [baseTaskId, activeMeta?.sourceUrl, detailMap]);
  const modeLabel =
    ENHANCE_MODES.find((m) => m.id === activeMeta?.enhanceMode)?.label ?? activeMeta?.enhanceMode ?? '';

  return (
    <SplitScrollGrid breakpoint="lg" gap="5">
      {/* 左侧待验收/已验收清单 */}
      <SplitScrollPane innerScroll className="lg:col-span-4">
        <aside className="studio-card flex flex-col rounded-2xl p-4 space-y-3 lg:h-full lg:overflow-hidden">
          <div className="flex shrink-0 items-center justify-between gap-2">
          <h2 className="text-sm font-semibold text-[var(--text-primary)]">验收任务清单</h2>
          <div className="inline-flex rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-input)] p-0.5 text-[11px]">
            {([['all', '全部'], ['pending', '待验收'], ['approved', '已解锁']] as const).map(([k, lbl]) => (
              <button
                key={k}
                type="button"
                onClick={() => setFilter(k)}
                className={`rounded-md px-2 py-0.5 font-medium ${
                  filter === k ? 'bg-[var(--bg-surface)] text-[var(--text-primary)]' : 'text-[var(--text-muted)]'
                }`}
              >
                {lbl}
              </button>
            ))}
          </div>
        </div>

        {filtered.length === 0 ? (
          <div className="rounded-xl border border-dashed border-[var(--border-subtle)] py-10 text-center text-xs text-[var(--text-muted)]">
            <Film className="mx-auto mb-2 h-6 w-6 opacity-60" />
            当前筛选下暂无高清验收任务
          </div>
        ) : (
          <div className="min-h-0 flex-1 space-y-2 overflow-y-auto overscroll-y-contain pr-1 max-lg:max-h-[420px]">
            {filtered.map((t) => {
              const m = resolveHdTaskMeta(t);
              const selected = activeMeta?.taskId === m.taskId;
              const isPending = t.status === 'pending_review';
              return (
                <div
                  key={m.taskId}
                  role="button"
                  tabIndex={0}
                  onClick={() => onSelectTask(m.taskId)}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter' || e.key === ' ') {
                      e.preventDefault();
                      onSelectTask(m.taskId);
                    }
                  }}
                  className={`w-full cursor-pointer rounded-xl border p-3 text-left transition-colors ${
                    selected
                      ? 'border-[var(--accent-border)] bg-[var(--accent-soft)]'
                      : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] hover:border-[var(--border-strong)]'
                  }`}
                >
                  <div className="flex items-center justify-between gap-2">
                    <span
                      className="inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[10px] font-medium"
                      style={{
                        backgroundColor: isPending ? 'var(--status-warn-soft)' : 'var(--status-ok-soft)',
                        color: isPending ? 'var(--status-warn)' : 'var(--status-ok)',
                      }}
                    >
                      {isPending ? <Eye className="h-3 w-3" /> : <CheckCircle2 className="h-3 w-3" />}
                      {isPending ? '待人工无水印验收' : '已解锁入库'}
                    </span>
                    <div className="flex items-center gap-1.5">
                      <span className="font-mono text-[10px] text-[var(--text-muted)]">{m.resolution}</span>
                      {onDelete && (
                        <InlineDeleteConfirm
                          compact
                          title="删除该超分验收任务"
                          confirmLabel="删"
                          onConfirm={async () => {
                            await onDelete(t);
                          }}
                        />
                      )}
                    </div>
                  </div>
                  <div className="mt-1.5 truncate text-xs font-semibold text-[var(--text-primary)]">
                    {t.title || `高清任务 ${m.taskId}`}
                  </div>
                  <div className="mt-0.5 truncate font-mono text-[10px] text-[var(--text-muted)]">{m.taskId}</div>
                </div>
              );
            })}
          </div>
        )}
        </aside>
      </SplitScrollPane>

      {/* 右侧对比播放器 + 强约束验收栏 */}
      <SplitScrollPane as="section" className="space-y-4 lg:col-span-8">
        {activeTask && activeMeta ? (
          <>
            <SyncComparePlayer
              sourceUrl={activeMeta.sourceUrl}
              enhancedUrl={activeMeta.enhancedUrl}
              resolutionLabel={activeMeta.resolution}
              enhanceModeLabel={modeLabel}
              keepFps={activeMeta.keepFps}
            />
            {activeMeta.keyframe2kUrl && (
              <div className="studio-card space-y-2.5 rounded-2xl p-4">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex items-center gap-2">
                    <span className="text-xs font-semibold text-[var(--text-primary)]">2K 关键帧精修对照图</span>
                    <span className="rounded-md bg-[var(--accent-soft)] px-2 py-0.5 font-mono text-[10px] font-medium text-[var(--accent)]">
                      {activeMeta.keyframeLora || 'qwen2511-upscale-2k'} · NPU 5
                    </span>
                  </div>
                  <a
                    href={activeMeta.keyframe2kUrl}
                    target="_blank"
                    rel="noreferrer"
                    className="text-[11px] font-medium text-[var(--accent)] hover:underline"
                  >
                    新窗口查看 2K 原图 ↗
                  </a>
                </div>
                <div className="overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-2">
                  <img
                    src={activeMeta.keyframe2kUrl}
                    alt="2K 关键帧超分对比"
                    loading="lazy"
                    className="max-h-64 w-full rounded-lg object-contain"
                  />
                </div>
              </div>
            )}
            <ReviewConfirmPanel task={activeTask} onConfirmed={onConfirmed} onRejected={onRejected} />
          </>
        ) : (
          <div className="studio-card flex flex-col items-center justify-center rounded-2xl py-20 text-center">
            <ShieldAlert className="mb-3 h-8 w-8 text-[var(--text-muted)]" />
            <p className="text-sm font-medium text-[var(--text-primary)]">请从左侧选择一条超分任务进行无水印验收</p>
            <p className="mt-1 text-xs text-[var(--text-secondary)]">
              所有 720P / 1080P / 4K 超分成片必须经过人工回放核验无水印后方可解锁正式下载
            </p>
          </div>
        )}
      </SplitScrollPane>
    </SplitScrollGrid>
  );
};
