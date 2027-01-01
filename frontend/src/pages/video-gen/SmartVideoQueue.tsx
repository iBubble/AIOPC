import React, { useEffect, useMemo, useState } from 'react';
import { AlertCircle, CheckCircle2, Clock, Download, Film, Image as ImageIcon, Layers, RefreshCw, Zap } from 'lucide-react';
import { TaskProgressCard } from '@/components/common/TaskProgressCard';
import { resolveSegmentRegenStates } from '@/components/common/taskCheckpointUtils';
import { api } from '@/lib/api';
import type { TaskCheckpointItem, TaskRecord } from '@/types/api';
import { GridSegmentEditModal } from './GridSegmentEditModal';
import { downloadVideoWithAuth, resolveFirstFramePreview, resolveVideoUrl } from './helpers';

interface SmartVideoQueueProps {
  tasks: TaskRecord[];
  onRefresh: () => void;
  onReuseTask: (task: TaskRecord) => void;
  onPartialRerunGridTask?: (task: TaskRecord) => void;
  onDeleteTask?: (task: TaskRecord) => Promise<void>;
}

/** 视频实时任务队列与内嵌 MP4 播放器（支持 fast_t2v 首帧预览、宫格分段编辑重生成与重新成片） */
export const SmartVideoQueue: React.FC<SmartVideoQueueProps> = ({
  tasks,
  onRefresh,
  onReuseTask,
  onPartialRerunGridTask,
  onDeleteTask,
}) => {
  const [editTarget, setEditTarget] = useState<{ task: TaskRecord; item: TaskCheckpointItem } | null>(null);
  const [restitchBusyId, setRestitchBusyId] = useState<string | null>(null);
  const [notice, setNotice] = useState<{ kind: 'ok' | 'err'; text: string } | null>(null);

  const hasSegRegenRunning = useMemo(
    () =>
      tasks.some(
        (t) =>
          t.sub_mode === 'grid_storyboard_compose' &&
          Object.values(resolveSegmentRegenStates(t)).some((s) => s.status === 'running'),
      ),
    [tasks],
  );

  useEffect(() => {
    if (!hasSegRegenRunning) return;
    const timer = window.setInterval(() => onRefresh(), 4000);
    return () => window.clearInterval(timer);
  }, [hasSegRegenRunning, onRefresh]);

  const handleRestitch = async (task: TaskRecord) => {
    const tid = task.id || task.task_id || '';
    if (!tid || restitchBusyId) return;
    setRestitchBusyId(tid);
    setNotice(null);
    try {
      await api.post(`/api/v1/videos/grid-storyboard/tasks/${encodeURIComponent(tid)}/restitch`, {});
      setNotice({ kind: 'ok', text: `任务 ${tid} 已重新拼接成片，成片播放器已切换为最新版本！` });
      onRefresh();
    } catch (err) {
      setNotice({ kind: 'err', text: err instanceof Error ? err.message : '重新拼接成片失败' });
    } finally {
      setRestitchBusyId(null);
    }
  };

  return (
  <div className="space-y-3.5">
    <div className="flex items-center justify-between">
      <h3 className="text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)]">
        视频渲染队列与成片回放 ({tasks.length})
      </h3>
      <button
        type="button"
        onClick={onRefresh}
        className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
      >
        <RefreshCw className="h-3.5 w-3.5" />
        <span>刷新队列</span>
      </button>
    </div>

    {notice && (
      <div
        className={`flex items-center gap-2 rounded-xl border px-3 py-2 text-xs ${
          notice.kind === 'ok'
            ? 'border-[var(--status-ok)] bg-[var(--status-ok-soft)] text-[var(--status-ok)]'
            : 'border-[var(--status-err)] bg-[var(--status-err-soft)] text-[var(--status-err)]'
        }`}
      >
        {notice.kind === 'ok' ? <CheckCircle2 className="h-3.5 w-3.5 shrink-0" /> : <AlertCircle className="h-3.5 w-3.5 shrink-0" />}
        <span>{notice.text}</span>
      </div>
    )}

    {tasks.length === 0 ? (
      <div className="studio-card flex min-h-[300px] flex-col items-center justify-center rounded-2xl p-8 text-center">
        <div className="flex h-12 w-12 items-center justify-center rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--accent)]">
          <Film className="h-6 w-6" />
        </div>
        <p className="mt-3 text-sm font-semibold text-[var(--text-primary)]">暂无视频渲染任务</p>
        <p className="mt-1 max-w-sm text-xs text-[var(--text-secondary)]">
          默认推荐「极速文生（17s）」，配置左侧模式、引擎与镜头提示词后提交，即可在此实时追踪首帧预览与 MP4 成片。
        </p>
      </div>
    ) : (
      <div className="space-y-3">
        {tasks.map((task) => {
          const tid = task.id || task.task_id || '';
          const videoUrl = task.status === 'completed' ? resolveVideoUrl(task) : null;
          const firstFrame = resolveFirstFramePreview(task);
          const isFastT2V =
            task.sub_mode === 'fast_t2v' ||
            String((task.params_snapshot as Record<string, unknown> | undefined)?.task ?? '') === 'fast_t2v';
          const isGridComposeCompleted = task.sub_mode === 'grid_storyboard_compose' && task.status === 'completed';
          const adaptedRefs = Array.isArray((task.result_payload as Record<string, unknown> | undefined)?.adapted_refs)
            ? ((task.result_payload as Record<string, unknown>).adapted_refs as Array<{ strategy?: string; target_ratio?: string }>)
            : [];
          const activeAdapt = adaptedRefs.find((r) => r.strategy && r.strategy !== 'unchanged');

          const mediaSlot = videoUrl ? (
            <video
              key={videoUrl}
              src={videoUrl}
              controls
              playsInline
              className="max-h-64 w-full rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-input)] object-contain"
            />
          ) : firstFrame ? (
            <div className="flex items-center gap-3 rounded-xl border border-[var(--accent-border)] bg-[var(--bg-elevated)] p-2.5">
              <img
                src={firstFrame.url}
                alt="Z-Image 首帧预览"
                className="h-16 w-24 shrink-0 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] object-cover"
              />
              <div className="min-w-0 flex-1 space-y-1">
                {task.status === 'queued' ? (
                  <>
                    <div className="inline-flex items-center gap-1 rounded-full border border-[var(--status-warn)] bg-[var(--status-warn-soft)] px-2 py-0.5 text-[10px] font-semibold text-[var(--status-warn)]">
                      <Clock className="h-3 w-3" />
                      <span>首帧已就绪 · 排队等待视频算力</span>
                    </div>
                    <p className="text-[11px] text-[var(--text-secondary)]">
                      {task.stage || '正在排队等待 MiniMax-H3 视频推理槽位，轮到后将自动驱动动态镜头…'}
                    </p>
                  </>
                ) : (
                  <>
                    <div className="inline-flex items-center gap-1 rounded-full bg-[var(--accent-soft)] px-2 py-0.5 text-[10px] font-semibold text-[var(--accent)]">
                      {isFastT2V ? <Zap className="h-3 w-3" /> : <ImageIcon className="h-3 w-3" />}
                      <span>首帧已生成 · 视频生成中</span>
                    </div>
                    <p className="text-[11px] text-[var(--text-secondary)]">
                      正在送入 MiniMax-H3 Turbo 4 步极速驱动动态镜头，预计约 15–17s 出片…
                    </p>
                  </>
                )}
              </div>
            </div>
          ) : undefined;

          const footerLeftSlot =
            videoUrl && (firstFrame || activeAdapt) ? (
              <>
                {firstFrame && (
                  <span className="inline-flex items-center gap-1 text-[11px] text-[var(--text-muted)]">
                    <ImageIcon className="h-3 w-3 text-[var(--accent)]" />
                    <span>含 Z-Image 极速首帧</span>
                  </span>
                )}
                {activeAdapt && (
                  <span className="rounded-md border border-[var(--accent-border)] bg-[var(--accent-soft)] px-1.5 py-0.5 text-[10px] font-medium text-[var(--accent)]">
                    {activeAdapt.strategy === 'outpaint' ? '已AI智能扩图' : '已主体智能裁剪'} · {activeAdapt.target_ratio || ''}
                  </span>
                )}
              </>
            ) : undefined;

          const footerActionsSlot = videoUrl ? (
            <>
              {isGridComposeCompleted && onPartialRerunGridTask && (
                <button
                  type="button"
                  onClick={() => onPartialRerunGridTask(task)}
                  className="inline-flex items-center gap-1 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2.5 py-1 text-xs font-medium text-[var(--accent)] hover:opacity-90"
                >
                  <Layers className="h-3 w-3" />
                  <span>局部重跑分段</span>
                </button>
              )}
              <button
                type="button"
                onClick={() => void downloadVideoWithAuth(videoUrl, `opc-video-${task.id}.mp4`)}
                className="inline-flex items-center gap-1 rounded-lg bg-[var(--accent)] px-3 py-1 text-xs font-semibold text-[var(--accent-fg)]"
              >
                <Download className="h-3 w-3" />
                <span>下载 MP4</span>
              </button>
            </>
          ) : undefined;

          return (
            <TaskProgressCard
              key={tid}
              task={task}
              hideMediaPreview
              mediaSlot={mediaSlot}
              footerLeftSlot={footerLeftSlot}
              footerActionsSlot={footerActionsSlot}
              onCancel={async (t) => {
                try {
                  await api.post(`/api/v1/tasks/${encodeURIComponent(t.id || t.task_id || '')}/cancel`);
                } finally {
                  onRefresh();
                }
              }}
              onRetry={async (t, mode = 'resume') => {
                try {
                  await api.post(`/api/v1/tasks/${encodeURIComponent(t.id || t.task_id || '')}/retry`, { mode });
                } finally {
                  onRefresh();
                }
              }}
              onReuse={onReuseTask}
              onDelete={onDeleteTask}
              onEditSegment={isGridComposeCompleted ? (t, item) => setEditTarget({ task: t, item }) : undefined}
              onRestitch={isGridComposeCompleted ? handleRestitch : undefined}
              restitchBusy={restitchBusyId === tid}
            />
          );
        })}
      </div>
    )}
    <GridSegmentEditModal
      open={Boolean(editTarget)}
      task={
        editTarget
          ? tasks.find((t) => (t.id || t.task_id) === (editTarget.task.id || editTarget.task.task_id)) ?? editTarget.task
          : null
      }
      segmentItem={editTarget?.item ?? null}
      onClose={() => setEditTarget(null)}
      onSubmitted={(segIdx) => {
        setNotice({ kind: 'ok', text: `已提交第 #${segIdx} 段后台重新生成（原完整成片保留可播），完成后请点击「重新成片」！` });
        onRefresh();
      }}
    />
  </div>
  );
};
