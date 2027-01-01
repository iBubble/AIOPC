import React from 'react';
import { CheckCircle2, Film, RefreshCw } from 'lucide-react';
import { TaskProgressCard } from '@/components/common/TaskProgressCard';
import { api } from '@/lib/api';
import type { TaskRecord } from '@/types/api';
import type { NoticeState } from './types';

export function resolveRenderOutputAssetId(task: TaskRecord): string {
  const payload = (task.result_payload ?? {}) as Record<string, unknown>;
  return (
    task.output_asset_id ||
    (typeof payload.output_asset_id === 'string' ? payload.output_asset_id : '') ||
    (typeof payload.rendered_asset_id === 'string' ? payload.rendered_asset_id : '')
  );
}

interface ShortOpsRenderQueuePanelProps {
  renderHistory: TaskRecord[];
  loadingHistory: boolean;
  renderedAssetId: string;
  onRefresh: () => void;
  onPickAsset: (assetId: string, title?: string) => void;
  onRemovedAsset: (assetId: string) => void;
  onNotice: (n: NoticeState) => void;
}

/** 短视频运营 9:16 历史成片队列（支持播放/下载/选用发布/删除） */
export const ShortOpsRenderQueuePanel: React.FC<ShortOpsRenderQueuePanelProps> = ({
  renderHistory,
  loadingHistory,
  renderedAssetId,
  onRefresh,
  onPickAsset,
  onRemovedAsset,
  onNotice,
}) => (
  <section className="studio-card space-y-4 rounded-2xl p-5">
    <div className="flex flex-wrap items-center justify-between gap-2">
      <div>
        <h3 className="inline-flex items-center gap-1.5 text-sm font-semibold text-[var(--text-primary)]">
          <Film className="h-4 w-4 text-[var(--accent)]" />
          <span>9:16 竖屏历史成片队列（{renderHistory.length}）</span>
        </h3>
        <p className="mt-0.5 text-xs text-[var(--text-muted)]">
          所有竖屏模板合成任务均持久化保存，可随时回放、下载或一键选入发布台。
        </p>
      </div>
      <button
        type="button"
        disabled={loadingHistory}
        onClick={onRefresh}
        className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)] disabled:opacity-50"
      >
        <RefreshCw className={`h-3.5 w-3.5 ${loadingHistory ? 'animate-spin' : ''}`} />
        <span>刷新成片队列</span>
      </button>
    </div>

    {renderHistory.length === 0 ? (
      <div className="rounded-xl border border-dashed border-[var(--border-subtle)] bg-[var(--bg-input)] px-4 py-8 text-center text-xs text-[var(--text-muted)]">
        暂无 9:16 短视频运营成片记录，在上方选择主素材并合成后将自动显示于此。
      </div>
    ) : (
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        {renderHistory.map((task) => {
          const tid = task.id || task.task_id || '';
          const outAssetId = task.status === 'completed' ? resolveRenderOutputAssetId(task) : '';
          const isPicked = Boolean(outAssetId && outAssetId === renderedAssetId);
          return (
            <div key={tid} className="space-y-2">
              <TaskProgressCard
                task={task}
                onCancel={async (t) => {
                  const id = t.id || t.task_id;
                  if (!id) return;
                  try { await api.post(`/api/v1/tasks/${encodeURIComponent(id)}/cancel`); } finally { onRefresh(); }
                }}
                onRetry={async (t, mode = 'resume') => {
                  const id = t.id || t.task_id;
                  if (!id) return;
                  try { await api.post(`/api/v1/tasks/${encodeURIComponent(id)}/retry`, { mode }); } finally { onRefresh(); }
                }}
                onDelete={async (t) => {
                  const id = t.id || t.task_id;
                  if (!id) return;
                  await api.delete(`/api/v1/tasks/${encodeURIComponent(id)}?delete_asset=1`);
                  if (outAssetId) onRemovedAsset(outAssetId);
                  onNotice({ tone: 'ok', text: `已删除短视频成片任务「${t.title || id}」` });
                  onRefresh();
                }}
              />
              {outAssetId && (
                <div className="flex justify-end">
                  <button
                    type="button"
                    onClick={() => onPickAsset(outAssetId, task.title)}
                    className={`inline-flex items-center gap-1 rounded-lg px-2.5 py-1 text-xs font-medium transition-colors ${
                      isPicked
                        ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]'
                        : 'border border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)] hover:bg-[var(--accent)] hover:text-[var(--accent-fg)]'
                    }`}
                  >
                    <CheckCircle2 className="h-3.5 w-3.5" />
                    <span>{isPicked ? '已选为当前待发布成片' : '选用此成片用于发布'}</span>
                  </button>
                </div>
              )}
            </div>
          );
        })}
      </div>
    )}
  </section>
);
