import React from 'react';
import { Archive, Trash2 } from 'lucide-react';
import { BatchFloatingBar, type BatchFloatingAction } from '@/components/common/BatchFloatingBar';
import { formatBytes } from './types';

interface BatchActionBarProps {
  selectedCount: number;
  selectedTotalBytes: number;
  packing: boolean;
  deleting: boolean;
  onBatchZip: () => void;
  onBatchDelete: () => void;
  onClear: () => void;
}

/** 前台素材库多选吸底批量操作栏（支持批量流式打包 ZIP 下载、批量删除与清空选择） */
export const BatchActionBar: React.FC<BatchActionBarProps> = ({
  selectedCount,
  selectedTotalBytes,
  packing,
  deleting,
  onBatchZip,
  onBatchDelete,
  onClear,
}) => {
  const busy = packing || deleting;
  const actions: BatchFloatingAction[] = [
    {
      id: 'batch-zip',
      label: packing ? '正在流式打包 ZIP...' : '批量打包 ZIP 下载',
      icon: <Archive className="h-3.5 w-3.5" />,
      tone: 'primary',
      loading: packing,
      onClick: onBatchZip,
    },
    {
      id: 'batch-delete',
      label: deleting ? '正在删除...' : '批量删除',
      icon: <Trash2 className="h-3.5 w-3.5" />,
      tone: 'danger',
      loading: deleting,
      onClick: onBatchDelete,
    },
  ];

  return (
    <BatchFloatingBar
      selectedCount={selectedCount}
      summaryText={selectedTotalBytes > 0 ? `合计 ${formatBytes(selectedTotalBytes)}` : undefined}
      actions={actions}
      onClear={onClear}
      busy={busy}
    />
  );
};
