import React, { useMemo, useState } from 'react';
import { Clock, Download, Film, Loader2, RefreshCw } from 'lucide-react';
import { TaskProgressCard } from '@/components/common/TaskProgressCard';
import { getAuthToken } from '@/lib/api';
import { isTaskQueued, resolveTaskStatusLabel, summarizeActiveTasks } from '@/lib/taskQueueStatus';
import type { TaskRecord, TaskRetryMode } from '@/types/api';
import { normalizeMediaUrl } from './types';

function resolveDigitalHumanUrls(task: TaskRecord | null): { previewUrl: string; downloadUrl: string } | null {
  if (!task) return null;
  const payload = (task.result_payload ?? {}) as Record<string, unknown>;
  const assetId =
    (task.output_asset_id || '').trim() ||
    (typeof payload.output_asset_id === 'string' ? payload.output_asset_id.trim() : '') ||
    (typeof payload.asset_id === 'string' ? payload.asset_id.trim() : '');
  const taskOut = task.output_url ? task.output_url.trim() : '';
  const raw =
    (taskOut && !taskOut.includes('/media/s/') ? taskOut : '') ||
    (assetId ? `/api/v1/assets/${encodeURIComponent(assetId)}/download?inline=1` : '') ||
    (typeof payload.video_url === 'string' && payload.video_url.trim()) ||
    (typeof payload.output_url === 'string' && payload.output_url.trim()) ||
    (typeof payload.media_url === 'string' && payload.media_url.trim()) ||
    taskOut;
  if (!raw) return null;
  const normalized = normalizeMediaUrl(raw);
  const isAssetDl = /\/api\/v1\/assets\/[^/]+\/download/i.test(normalized);
  const previewUrl =
    isAssetDl && !/[?&]inline=1(?:&|$)/i.test(normalized)
      ? `${normalized}${normalized.includes('?') ? '&' : '?'}inline=1`
      : normalized;
  const downloadUrl = isAssetDl
    ? normalized
        .replace(/([?&])inline=1(&?)/i, (_, p1: string, p2: string) => (p1 === '?' && p2 ? '?' : ''))
        .replace(/[?&]$/, '')
    : normalized;
  return { previewUrl, downloadUrl };
}

async function downloadDigitalHumanVideo(url: string, filename: string): Promise<void> {
  const headers = new Headers();
  const token = getAuthToken();
  if (token) headers.set('Authorization', `Bearer ${token}`);
  const resp = await fetch(url, { headers, credentials: 'same-origin' });
  if (!resp.ok) throw new Error(`HTTP ${resp.status}`);
  const blob = await resp.blob();
  const objUrl = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = objUrl;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  window.setTimeout(() => URL.revokeObjectURL(objUrl), 2500);
}

interface TaskQueuePanelProps {
  layout?: 'split' | 'stacked';
  tasks: TaskRecord[];
  loading: boolean;
  onRefresh: () => void;
  onCancel: (task: TaskRecord) => void | Promise<unknown>;
  onRetry: (task: TaskRecord, mode?: TaskRetryMode) => void | Promise<unknown>;
  onReuse: (task: TaskRecord) => void | Promise<unknown>;
  onDelete?: (task: TaskRecord) => void | Promise<unknown>;
}

export const TaskQueuePanel: React.FC<TaskQueuePanelProps> = ({
  layout = 'stacked',
  tasks,
  loading,
  onRefresh,
  onCancel,
  onRetry,
  onReuse,
  onDelete,
}) => {
  const isSplit = layout === 'split';
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [downloading, setDownloading] = useState(false);

  const activeTask = useMemo(() => {
    if (selectedId) {
      const found = tasks.find((t) => (t.id || t.task_id) === selectedId);
      if (found) return found;
    }
    return tasks.find((t) => t.status === 'completed' && Boolean(resolveDigitalHumanUrls(t))) ?? tasks[0] ?? null;
  }, [tasks, selectedId]);

  const mediaUrls = useMemo(() => resolveDigitalHumanUrls(activeTask), [activeTask]);
  const videoSrc = mediaUrls?.previewUrl ?? null;
  const activeBreakdown = useMemo(() => summarizeActiveTasks(tasks), [tasks]);

  const handleDownload = async () => {
    if (!mediaUrls || !activeTask || downloading) return;
    setDownloading(true);
    const filename = `${(activeTask.title || activeTask.id || 'digital-human').replace(/[\\/:*?"<>|\s]+/g, '_').slice(0, 48)}.mp4`;
    try {
      await downloadDigitalHumanVideo(mediaUrls.downloadUrl, filename);
    } catch {
      window.open(mediaUrls.downloadUrl, '_blank', 'noopener,noreferrer');
    } finally {
      setDownloading(false);
    }
  };

  return (
    <div className={isSplit ? 'grid grid-cols-1 gap-4 lg:grid-cols-12 lg:items-stretch xl:h-full' : 'space-y-4'}>
      <div className={`studio-card flex flex-col overflow-hidden rounded-2xl ${isSplit ? 'lg:col-span-6 lg:h-[600px] xl:h-full xl:min-h-0' : ''}`}>
        <div className="flex shrink-0 items-center justify-between gap-2 border-b border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-4 py-3">
          <div className="flex min-w-0 items-center gap-2">
            <Film className="h-4 w-4 shrink-0 text-[var(--avatar-accent)]" />
            <span className="truncate text-xs font-semibold text-[var(--text-primary)]">数字人成片实时预览台</span>
          </div>
          {videoSrc && activeTask?.status === 'completed' && (
            <button
              type="button"
              disabled={downloading}
              onClick={() => void handleDownload()}
              className="inline-flex shrink-0 items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1 text-[11px] font-medium text-[var(--text-primary)] hover:border-[var(--accent-border)] disabled:opacity-50"
            >
              {downloading ? <Loader2 className="h-3 w-3 animate-spin" /> : <Download className="h-3 w-3" />}
              <span>{downloading ? '下载中...' : '下载成片'}</span>
            </button>
          )}
        </div>

        <div
          className={
            isSplit
              ? 'flex min-h-[340px] flex-1 items-center justify-center overflow-hidden bg-[var(--bg-input)] p-2'
              : 'flex aspect-video w-full items-center justify-center bg-[var(--bg-input)]'
          }
        >
          {videoSrc && activeTask?.status === 'completed' ? (
            <video
              key={videoSrc}
              src={videoSrc}
              controls
              playsInline
              className={isSplit ? 'max-h-full max-w-full rounded-lg object-contain' : 'h-full w-full object-contain'}
            />
          ) : (
            <div className="px-6 text-center">
              {activeTask && activeTask.status !== 'completed' ? (
                isTaskQueued(activeTask.status) ? (
                  <>
                    <Clock className="mx-auto h-9 w-9 text-[var(--status-warn)]" />
                    <div className="mt-2.5 inline-flex items-center gap-1.5 rounded-full border border-[var(--status-warn)] bg-[var(--status-warn-soft)] px-3 py-0.5 text-[11px] font-semibold text-[var(--status-warn)]">
                      <span>{resolveTaskStatusLabel(activeTask)}</span>
                    </div>
                    <p className="mt-2 text-xs font-medium text-[var(--text-primary)]">
                      {activeTask.title || activeTask.id}
                    </p>
                    <p className="mt-1 text-[11px] text-[var(--text-muted)]">
                      {activeTask.stage || '正在排队等待算力槽位，轮到后将自动开始生成'}
                    </p>
                  </>
                ) : activeTask.status === 'running' || activeTask.status === 'segmented' ? (
                  <>
                    <Loader2 className="mx-auto h-9 w-9 animate-spin text-[var(--accent)]" />
                    <div className="mt-2.5 inline-flex items-center gap-1.5 rounded-full bg-[var(--accent-soft)] px-3 py-0.5 text-[11px] font-semibold text-[var(--accent)]">
                      <span>{resolveTaskStatusLabel(activeTask)}</span>
                      <span className="font-mono">{activeTask.progress ?? 0}%</span>
                    </div>
                    <p className="mt-2 text-xs font-medium text-[var(--text-primary)]">
                      {activeTask.title || activeTask.id}
                    </p>
                    <p className="mt-1 text-[11px] text-[var(--text-muted)]">
                      {activeTask.stage || '正在驱动数字人生成中…'}
                    </p>
                  </>
                ) : (
                  <>
                    <Film className="mx-auto h-9 w-9 text-[var(--text-muted)] opacity-50" />
                    <p className="mt-2 text-xs font-medium text-[var(--text-secondary)]">
                      任务「{activeTask.title || activeTask.id}」{resolveTaskStatusLabel(activeTask)}
                    </p>
                  </>
                )
              ) : (
                <>
                  <Film className="mx-auto h-9 w-9 text-[var(--text-muted)] opacity-50" />
                  <p className="mt-2 text-xs font-medium text-[var(--text-secondary)]">
                    提交数字人任务后，排队与生成进度及最终成片将在此实时呈现
                  </p>
                </>
              )}
            </div>
          )}
        </div>
      </div>

      <div className={`studio-card flex flex-col rounded-2xl p-4 ${isSplit ? 'lg:col-span-6 lg:h-[600px] xl:h-full xl:min-h-0' : ''}`}>
        <div className="mb-3 flex shrink-0 items-center justify-between gap-2">
          <div className="min-w-0">
            <h3 className="truncate text-xs font-semibold text-[var(--text-primary)]">
              实时分段采样队列 ({tasks.length})
              {activeBreakdown.total > 0 && (
                <span className="ml-1.5 font-normal text-[var(--text-muted)]">· {activeBreakdown.summaryText}</span>
              )}
            </h3>
            <p className="truncate text-[11px] text-[var(--text-muted)]">SSE 实时区分排队等待与算力生成进度，刷新页面自动恢复</p>
          </div>
          <button
            type="button"
            onClick={onRefresh}
            disabled={loading}
            className="inline-flex shrink-0 items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
            <span>刷新</span>
          </button>
        </div>

        {tasks.length === 0 ? (
          <div className="flex flex-1 items-center justify-center rounded-xl border border-dashed border-[var(--border-subtle)] py-10 text-center text-xs text-[var(--text-muted)]">
            暂无数字人任务，请在左侧配置参数后点击生成
          </div>
        ) : (
          <div className={isSplit ? 'min-h-0 flex-1 space-y-2.5 overflow-y-auto overscroll-y-contain pr-1 max-lg:max-h-[460px]' : 'max-h-[460px] space-y-3 overflow-y-auto overscroll-y-contain pr-1'}>
            {tasks.map((task) => {
              const tid = task.id || task.task_id || '';
              const active = tid === (activeTask?.id || activeTask?.task_id);
              return (
                <div
                  key={tid}
                  onClick={() => setSelectedId(tid)}
                  className={`cursor-pointer rounded-xl transition-all ${active ? 'ring-2 ring-[var(--avatar-border)]' : ''}`}
                >
                  <TaskProgressCard
                    task={task}
                    hideMediaPreview
                    onCancel={onCancel}
                    onRetry={onRetry}
                    onReuse={onReuse}
                    onDelete={onDelete}
                  />
                </div>
              );
            })}
          </div>
        )}
      </div>
    </div>
  );
};
