import React from 'react';
import { Eye, Layers } from 'lucide-react';
import { TaskProgressCard } from '@/components/common/TaskProgressCard';
import type { TaskRecord, TaskRetryMode } from '@/types/api';
import type { VideoHdTask } from './types';

interface UpscaleTaskQueueProps {
  tasks: VideoHdTask[];
  pendingReviewCount: number;
  onOpenReviewTab: () => void;
  onReviewTask: (task: TaskRecord) => void;
  onCancel: (task: TaskRecord) => void | Promise<unknown>;
  onRetry: (task: TaskRecord, mode?: TaskRetryMode) => void | Promise<unknown>;
  onReuse: (task: TaskRecord) => void | Promise<unknown>;
  onDelete?: (task: TaskRecord) => void | Promise<unknown>;
}

/** 11 视频高清处理：右侧实时任务队列视图 */
export const UpscaleTaskQueue: React.FC<UpscaleTaskQueueProps> = ({
  tasks,
  pendingReviewCount,
  onOpenReviewTab,
  onReviewTask,
  onCancel,
  onRetry,
  onReuse,
  onDelete,
}) => (
  <div className="space-y-3">
    <div className="flex flex-wrap items-center justify-between gap-2">
      <div className="flex items-center gap-2 text-sm font-semibold text-[var(--text-primary)]">
        <Layers className="h-4 w-4 text-[var(--accent)]" />
        <span>实时超分任务队列（{tasks.length}）</span>
      </div>
      {pendingReviewCount > 0 && (
        <button
          type="button"
          onClick={onOpenReviewTab}
          className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--status-warn-soft)] px-2.5 py-1 text-xs font-medium text-[var(--status-warn)] hover:opacity-90"
        >
          <Eye className="h-3.5 w-3.5" />
          <span>{pendingReviewCount} 项待无水印验收，立即前往</span>
        </button>
      )}
    </div>

    {tasks.length === 0 ? (
      <div className="studio-card rounded-2xl py-16 text-center text-xs text-[var(--text-muted)]">
        暂无超分增强任务，请在左侧分片上传源视频或从素材库选取视频后发起处理。
      </div>
    ) : (
      <div className="space-y-3">
        {tasks.map((t) => (
          <TaskProgressCard
            key={t.id || t.task_id}
            task={t}
            onCancel={onCancel}
            onRetry={onRetry}
            onReuse={onReuse}
            onReview={onReviewTask}
            onDelete={onDelete}
          />
        ))}
      </div>
    )}
  </div>
);
