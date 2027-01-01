import React, { useState } from 'react';
import { ArrowRight, CheckCircle2, Film, Play, RefreshCw, RotateCcw, Trash2 } from 'lucide-react';
import { GenerationTimingBar } from '@/components/common/GenerationTimingBar';
import { api } from '@/lib/api';
import type { TaskRecord } from '@/types/api';
import { resolveRenderOutputAssetId } from './ShortOpsRenderQueuePanel';
import { formatShortTime } from './utils';
import type { NoticeState } from './types';

interface ShortOpsRenderTaskPaneProps {
  renderTasks: TaskRecord[];
  loading: boolean;
  onRefresh: () => void;
  onReuseForPublish: (assetId: string, title?: string) => void;
  onNotice: (n: NoticeState) => void;
}

const STATUS_BADGE: Record<string, { label: string; cls: string }> = {
  queued: { label: '排队中', cls: 'bg-[var(--bg-elevated)] text-[var(--text-secondary)]' },
  running: { label: '渲染中', cls: 'bg-[var(--accent-soft)] text-[var(--accent)]' },
  completed: { label: '已完成', cls: 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' },
  failed: { label: '渲染失败', cls: 'bg-[var(--status-err-soft)] text-[var(--status-err)]' },
  cancelled: { label: '已取消', cls: 'bg-[var(--bg-elevated)] text-[var(--text-muted)]' },
};

/** 任务中心左栏：视频制作任务（9:16 竖屏成片渲染进度、看片与一键送发布） */
export const ShortOpsRenderTaskPane: React.FC<ShortOpsRenderTaskPaneProps> = ({
  renderTasks, loading, onRefresh, onReuseForPublish, onNotice,
}) => {
  const [previewTaskId, setPreviewTaskId] = useState<string | null>(null);
  const [busyId, setBusyId] = useState<string | null>(null);

  const handleAction = async (taskId: string, action: 'retry' | 'delete') => {
    setBusyId(taskId);
    try {
      if (action === 'retry') {
        await api.post(`/api/v1/tasks/${encodeURIComponent(taskId)}/retry`, { mode: 'resume' });
        onNotice({ tone: 'ok', text: '已恢复提交渲染任务' });
      } else {
        await api.delete(`/api/v1/tasks/${encodeURIComponent(taskId)}?delete_asset=1`);
        onNotice({ tone: 'ok', text: '已删除制作任务' });
      }
      onRefresh();
    } catch (err) {
      onNotice({ tone: 'err', text: err instanceof Error ? err.message : '操作失败' });
    } finally {
      setBusyId(null);
    }
  };

  return (
    <section className="studio-card flex flex-col overflow-hidden rounded-2xl xl:h-full">
      <div className="flex shrink-0 items-center justify-between border-b border-[var(--border-subtle)] px-5 py-3.5">
        <div className="flex items-center gap-2">
          <Film className="h-4 w-4 text-[var(--accent)]" />
          <div>
            <h3 className="text-sm font-semibold text-[var(--text-primary)]">视频制作任务</h3>
            <p className="text-[11px] text-[var(--text-muted)]">共 {renderTasks.length} 条 · 渲染完成后自动登记到素材库</p>
          </div>
        </div>
        <button type="button" disabled={loading} onClick={onRefresh} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1.5 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)] disabled:opacity-50">
          <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} /><span>刷新</span>
        </button>
      </div>

      {renderTasks.length === 0 ? (
        <div className="flex flex-1 items-center justify-center p-10 text-center text-xs text-[var(--text-muted)]">
          暂无视频制作任务，请从「制作与发布」选好主素材与模板后点击「生成全新视频」。
        </div>
      ) : (
        <div className="min-h-0 flex-1 divide-y divide-[var(--border-subtle)] overflow-y-auto overscroll-y-contain">
          {renderTasks.map((task) => {
            const tid = task.id || task.task_id || '';
            const st = STATUS_BADGE[task.status] ?? STATUS_BADGE.queued;
            const outAssetId = task.status === 'completed' ? resolveRenderOutputAssetId(task) : '';
            const tplId = String((task.params_snapshot?.template_id as string) || '默认模板');
            const isOpen = previewTaskId === tid;

            return (
              <div key={tid} className="space-y-2.5 px-5 py-4">
                <div className="flex flex-wrap items-start justify-between gap-2">
                  <div className="min-w-0 space-y-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className={`rounded-full px-2 py-0.5 text-[10px] font-medium ${st.cls}`}>{st.label}</span>
                      <h4 className="truncate text-xs font-semibold text-[var(--text-primary)]">{task.title || '竖屏模板成片'}</h4>
                    </div>
                    <div className="flex flex-wrap items-center gap-2.5 font-mono text-[10px] text-[var(--text-muted)]">
                      <span>模板：{tplId}</span>
                      <span>创建：{formatShortTime(task.created_at)}</span>
                      {task.status === 'running' && <span className="text-[var(--accent)]">进度 {task.progress}%</span>}
                    </div>
                    {task.error_message && <p className="text-[11px] text-[var(--status-err)]">{task.error_message}</p>}
                  </div>

                  <div className="flex flex-wrap items-center gap-1.5">
                    {outAssetId && (
                      <>
                        <button type="button" onClick={() => setPreviewTaskId(isOpen ? null : tid)} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-[11px] text-[var(--text-primary)] hover:border-[var(--accent)]">
                          <Play className="h-3 w-3" /><span>{isOpen ? '收起' : '查看成片'}</span>
                        </button>
                        <button type="button" onClick={() => onReuseForPublish(outAssetId, task.title)} className="inline-flex items-center gap-1 rounded-lg bg-[var(--accent-soft)] px-2.5 py-1 text-[11px] font-medium text-[var(--accent)] hover:bg-[var(--accent)] hover:text-[var(--accent-fg)]">
                          <CheckCircle2 className="h-3 w-3" /><span>去发布</span><ArrowRight className="h-2.5 w-2.5" />
                        </button>
                      </>
                    )}
                    {task.status === 'failed' && (
                      <button type="button" disabled={busyId === tid} onClick={() => void handleAction(tid, 'retry')} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-1 text-[11px] text-[var(--text-secondary)]">
                        <RotateCcw className="h-3 w-3" /><span>重试</span>
                      </button>
                    )}
                    <button type="button" disabled={busyId === tid} onClick={() => void handleAction(tid, 'delete')} className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-1 text-[var(--text-muted)] hover:text-[var(--status-err)]" aria-label="删除制作任务">
                      <Trash2 className="h-3.5 w-3.5" />
                    </button>
                  </div>
                </div>

                {outAssetId && isOpen && (
                  <video src={`/api/v1/assets/${encodeURIComponent(outAssetId)}/download?inline=1`} controls playsInline preload="metadata" className="max-h-64 w-full rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] object-contain" />
                )}
                <GenerationTimingBar
                  startedAt={task.started_at}
                  finishedAt={task.finished_at}
                  activeStartedAt={task.active_started_at}
                  activeDurationMs={task.active_duration_ms}
                  generationDurationMs={task.generation_duration_ms}
                  status={task.status}
                  variant="compact"
                />
              </div>
            );
          })}
        </div>
      )}
    </section>
  );
};
