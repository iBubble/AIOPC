import type { TaskRecord } from '@/types/api';

/** 判断任务当前是否处于排队等待算力阶段 */
export function isTaskQueued(status?: string | null): boolean {
  return (status || '').toLowerCase() === 'queued';
}

/** 判断任务当前是否已获得推理槽位并正在生成中 */
export function isTaskGenerating(status?: string | null): boolean {
  const st = (status || '').toLowerCase();
  return st === 'running' || st === 'segmented';
}

/** 从 stage、message 或 result_payload 提取排队位次或前方任务数文本 */
export function extractQueuePositionText(
  task: Pick<TaskRecord, 'stage' | 'message' | 'result_payload'>,
): string | null {
  const payload = (task.result_payload ?? {}) as Record<string, unknown>;
  const aheadRaw = Number(payload.queue_ahead);
  if (Number.isFinite(aheadRaw) && aheadRaw > 0) {
    return `前方 ${Math.round(aheadRaw)} 位`;
  }
  const posRaw = Number(payload.queue_position ?? payload.position);
  if (Number.isFinite(posRaw) && posRaw > 0) {
    return `第 ${Math.round(posRaw)} 位`;
  }
  const text = [task.stage, task.message].filter(Boolean).join(' ');
  const aheadMatch = text.match(/前方\s*(\d+)\s*(?:个任务|位)/);
  if (aheadMatch) return `前方 ${aheadMatch[1]} 位`;
  const posMatch = text.match(/第\s*(\d+)\s*位/);
  if (posMatch) return `第 ${posMatch[1]} 位`;
  return null;
}

/** 解析任务状态徽标主文本：明确区分「排队中」与「生成中」 */
export function resolveTaskStatusLabel(
  task: Pick<TaskRecord, 'status' | 'seg_idx' | 'seg_total' | 'stage' | 'message' | 'result_payload'>,
): string {
  const st = (task.status || '').toLowerCase();
  const hasSeg = Boolean(task.seg_idx && task.seg_total && task.seg_total > 1);
  if (st === 'queued') {
    const posText = extractQueuePositionText(task);
    if (hasSeg && posText) return `排队中 · 第 ${task.seg_idx}/${task.seg_total} 段（${posText}）`;
    if (hasSeg) return `排队中 · 第 ${task.seg_idx}/${task.seg_total} 段`;
    if (posText) return `排队中 · ${posText}`;
    return '排队中';
  }
  if (st === 'segmented') {
    return hasSeg ? `生成中 · 第 ${task.seg_idx}/${task.seg_total} 段` : '分段生成中';
  }
  if (st === 'running') return '生成中';
  if (st === 'pending_review') return '待人工验收';
  if (st === 'completed') return '已完成';
  if (st === 'cancelled') return '已取消';
  if (st === 'failed') return '执行失败';
  return '排队中';
}

export interface ActiveTaskBreakdown {
  generating: number;
  queued: number;
  total: number;
  summaryText: string;
}

/** 汇总任务列表中「生成中」与「排队中」数量 */
export function summarizeActiveTasks(tasks: ReadonlyArray<Pick<TaskRecord, 'status'>>): ActiveTaskBreakdown {
  let generating = 0;
  let queued = 0;
  for (const t of tasks) {
    if (isTaskGenerating(t.status)) generating += 1;
    else if (isTaskQueued(t.status)) queued += 1;
  }
  const parts: string[] = [];
  if (generating > 0) parts.push(`生成中 ${generating}`);
  if (queued > 0) parts.push(`排队中 ${queued}`);
  return {
    generating,
    queued,
    total: generating + queued,
    summaryText: parts.join(' · ') || '无进行中任务',
  };
}
