import React from 'react';
import { SplitScrollGrid, SplitScrollPane } from '@/components/common/SplitScrollLayout';
import type { TaskRecord } from '@/types/api';
import { ShortOpsPublishResultPane } from './ShortOpsPublishResultPane';
import { ShortOpsRenderTaskPane } from './ShortOpsRenderTaskPane';
import type { NoticeState, PublishTask } from './types';

interface ShortOpsTasksSubTabProps {
  tasks: PublishTask[];
  renderTasks: TaskRecord[];
  loading: boolean;
  onRefresh: () => void;
  onTaskDeleted: (id: string) => void;
  onReuseForPublish: (assetId: string, title?: string) => void;
  onNotice: (n: NoticeState) => void;
}

/** 短视频运营 2.4：左「视频制作任务」/ 右「账号矩阵发布结果」双栏对照中心 */
export const ShortOpsTasksSubTab: React.FC<ShortOpsTasksSubTabProps> = ({
  tasks,
  renderTasks,
  loading,
  onRefresh,
  onTaskDeleted,
  onReuseForPublish,
  onNotice,
}) => (
  <SplitScrollGrid breakpoint="xl" gap="5">
    <SplitScrollPane innerScroll className="xl:col-span-6">
      <ShortOpsRenderTaskPane
        renderTasks={renderTasks}
        loading={loading}
        onRefresh={onRefresh}
        onReuseForPublish={onReuseForPublish}
        onNotice={onNotice}
      />
    </SplitScrollPane>
    <SplitScrollPane innerScroll className="xl:col-span-6">
      <ShortOpsPublishResultPane
        tasks={tasks}
        loading={loading}
        onRefresh={onRefresh}
        onTaskDeleted={onTaskDeleted}
        onNotice={onNotice}
      />
    </SplitScrollPane>
  </SplitScrollGrid>
);
