import React, { useRef } from 'react';
import { LayoutGrid, X } from 'lucide-react';
import { useEscapeKey } from '@/lib/useEscapeKey';
import type { MentionOption, TaskRecord } from '@/types/api';
import { GridStoryboardTab } from '../image-gen/GridStoryboardTab';
import type { GridStoryboardIncomingSeed } from '../image-gen/gridStoryboardTypes';
import type { LoraItem } from '../image-gen/types';

interface GridStoryboardMakerModalProps {
  open: boolean;
  onClose: () => void;
  loras: LoraItem[];
  mentionOptions: MentionOption[];
  tasks: TaskRecord[];
  incomingSeed?: GridStoryboardIncomingSeed | null;
  activeTaskCount?: number;
  onRefreshTasks: () => void;
  onTaskCreated: (task: TaskRecord) => void;
}

/** 宫格分镜图制作居中工作台弹窗：内置左右独立滚动双栏（左侧拆镜/编辑，右侧队列/成品库） */
export const GridStoryboardMakerModal: React.FC<GridStoryboardMakerModalProps> = ({
  open,
  onClose,
  loras,
  mentionOptions,
  tasks,
  incomingSeed,
  activeTaskCount = 0,
  onRefreshTasks,
  onTaskCreated,
}) => {
  const modalRef = useRef<HTMLDivElement | null>(null);
  const hasNestedModal = () => Boolean(modalRef.current?.querySelector('.fixed.inset-0'));

  useEscapeKey(open, () => {
    if (hasNestedModal()) return;
    onClose();
  });

  if (!open) return null;

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label="宫格分镜图制作"
      onClick={() => {
        if (!hasNestedModal()) onClose();
      }}
      className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] p-3 backdrop-blur-sm sm:p-4"
    >
      <div
        ref={modalRef}
        onClick={(e) => e.stopPropagation()}
        className="flex h-[90vh] max-h-[92vh] w-full max-w-[1440px] flex-col overflow-hidden rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-canvas)] shadow-[var(--shadow-popover)]"
      >
        <div className="flex shrink-0 items-center justify-between border-b border-[var(--border-subtle)] bg-[var(--bg-surface)] px-5 py-3.5">
          <div className="flex items-center gap-2.5">
            <LayoutGrid className="h-4 w-4 text-[var(--accent)]" />
            <h3 className="text-sm font-semibold text-[var(--text-primary)]">
              宫格分镜图制作（6 / 9 / 18 / 25 宫格拆镜生图 · 单格重绘）
            </h3>
            {activeTaskCount > 0 && (
              <span className="rounded-full bg-[var(--accent-soft)] px-2 py-0.5 font-mono text-[10px] font-semibold text-[var(--accent)]">
                进行中 {activeTaskCount}
              </span>
            )}
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="关闭宫格分镜图制作弹窗"
            className="rounded-lg p-1 text-[var(--text-muted)] hover:text-[var(--text-primary)]"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="min-h-0 flex-1 overflow-hidden p-4 sm:p-5">
          <GridStoryboardTab
            inModal
            onCloseModal={onClose}
            loras={loras}
            mentionOptions={mentionOptions}
            tasks={tasks}
            incomingSeed={incomingSeed}
            onRefreshTasks={onRefreshTasks}
            onTaskCreated={onTaskCreated}
          />
        </div>
      </div>
    </div>
  );
};
