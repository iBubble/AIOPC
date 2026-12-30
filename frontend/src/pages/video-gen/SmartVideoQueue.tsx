import React from 'react';
import { Copy, Download, Film, Image as ImageIcon, RefreshCw, Zap } from 'lucide-react';
import { TaskProgressCard } from '@/components/common/TaskProgressCard';
import { api } from '@/lib/api';
import type { TaskRecord } from '@/types/api';
import { downloadVideoWithAuth, resolveFirstFramePreview, resolveVideoUrl } from './helpers';

interface SmartVideoQueueProps {
  tasks: TaskRecord[];
  onRefresh: () => void;
  onReuseTask: (task: TaskRecord) => void;
  onDeleteTask?: (task: TaskRecord) => Promise<void>;
}

/** 视频实时任务队列与内嵌 MP4 播放器（支持 fast_t2v 首帧实时预览） */
export const SmartVideoQueue: React.FC<SmartVideoQueueProps> = ({
  tasks,
  onRefresh,
  onReuseTask,
  onDeleteTask,
}) => (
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
          const videoUrl = task.status === 'completed' ? resolveVideoUrl(task) : null;
          const firstFrame = resolveFirstFramePreview(task);
          const isFastT2V =
            task.sub_mode === 'fast_t2v' ||
            String((task.params_snapshot as Record<string, unknown> | undefined)?.task ?? '') === 'fast_t2v';

          return (
            <div key={task.id || task.task_id} className="space-y-2">
              <TaskProgressCard
                task={task}
                hideMediaPreview
                onCancel={async (t) => {
                  try {
                    await api.post(`/api/v1/tasks/${encodeURIComponent(t.id || t.task_id || '')}/cancel`);
                  } finally {
                    onRefresh();
                  }
                }}
                onRetry={async (t) => {
                  try {
                    await api.post(`/api/v1/tasks/${encodeURIComponent(t.id || t.task_id || '')}/retry`);
                  } finally {
                    onRefresh();
                  }
                }}
                onReuse={onReuseTask}
                onDelete={onDeleteTask}
              />

              {firstFrame && !videoUrl && (
                <div className="studio-card flex items-center gap-3 rounded-xl border border-[var(--accent-border)] bg-[var(--bg-elevated)] p-2.5">
                  <img
                    src={firstFrame.url}
                    alt="Z-Image 首帧预览"
                    className="h-16 w-24 shrink-0 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] object-cover"
                  />
                  <div className="min-w-0 flex-1 space-y-1">
                    <div className="inline-flex items-center gap-1 rounded-full bg-[var(--accent-soft)] px-2 py-0.5 text-[10px] font-semibold text-[var(--accent)]">
                      {isFastT2V ? <Zap className="h-3 w-3" /> : <ImageIcon className="h-3 w-3" />}
                      <span>首帧已生成（Z-Image-Turbo）</span>
                    </div>
                    <p className="text-[11px] text-[var(--text-secondary)]">
                      正在送入 MiniMax-H3 Turbo 4 步极速驱动动态镜头，预计约 15–17s 出片…
                    </p>
                  </div>
                </div>
              )}

              {videoUrl && (
                <div className="studio-card overflow-hidden rounded-xl p-3">
                  <video
                    src={videoUrl}
                    controls
                    playsInline
                    className="max-h-64 w-full rounded-lg bg-[var(--bg-input)] object-contain"
                  />
                  <div className="mt-2 flex items-center justify-between gap-2">
                    {firstFrame ? (
                      <span className="inline-flex items-center gap-1 text-[11px] text-[var(--text-muted)]">
                        <ImageIcon className="h-3 w-3 text-[var(--accent)]" />
                        <span>含 Z-Image 极速首帧</span>
                      </span>
                    ) : (
                      <span />
                    )}
                    <div className="flex items-center gap-2">
                      <button
                        type="button"
                        onClick={() => onReuseTask(task)}
                        className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
                      >
                        <Copy className="h-3 w-3" />
                        <span>复用参数</span>
                      </button>
                      <button
                        type="button"
                        onClick={() => void downloadVideoWithAuth(videoUrl, `opc-video-${task.id}.mp4`)}
                        className="inline-flex items-center gap-1 rounded-lg bg-[var(--accent)] px-3 py-1 text-xs font-semibold text-[var(--accent-fg)]"
                      >
                        <Download className="h-3 w-3" />
                        <span>下载 MP4</span>
                      </button>
                    </div>
                  </div>
                </div>
              )}
            </div>
          );
        })}
      </div>
    )}
  </div>
);
