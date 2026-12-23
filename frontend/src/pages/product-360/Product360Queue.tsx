import React from 'react';
import { Copy, Download, Orbit, RefreshCw } from 'lucide-react';
import { TaskProgressCard } from '@/components/common/TaskProgressCard';
import { api, getAuthToken } from '@/lib/api';
import type { TaskRecord } from '@/types/api';

interface Product360QueueProps {
  tasks: TaskRecord[];
  loading: boolean;
  onRefresh: () => void;
  onReuse: (task: TaskRecord) => void;
  onDelete?: (task: TaskRecord) => Promise<void>;
}

function resolveOrbitVideoUrl(task: TaskRecord): string | null {
  const raw = task as unknown as Record<string, unknown>;
  const payload = (raw.result_payload ?? {}) as Record<string, unknown>;
  const videoObj = (payload.video ?? payload.asset) as Record<string, unknown> | undefined;
  const candidates = [task.output_url, videoObj?.url, payload.output_url, payload.video_url];
  let expiredFallback: string | null = null;
  for (const c of candidates) {
    const val = typeof c === 'string' ? c.trim() : '';
    if (!val) continue;
    if (!val.includes('/media/s/')) return val;
    if (!expiredFallback) expiredFallback = val;
  }
  const assetId = String(task.output_asset_id || videoObj?.id || videoObj?.asset_id || '').trim();
  if (assetId) return `/api/v1/assets/${encodeURIComponent(assetId)}/download?inline=1`;
  return expiredFallback;
}

async function downloadOrbitMp4(url: string, filename: string): Promise<void> {
  const token = getAuthToken();
  const headers = new Headers();
  if (token) headers.set('Authorization', `Bearer ${token}`);
  const resp = await fetch(url, { headers });
  if (!resp.ok) throw new Error(`HTTP ${resp.status}`);
  const blob = await resp.blob();
  const blobUrl = window.URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = blobUrl;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  window.setTimeout(() => window.URL.revokeObjectURL(blobUrl), 2000);
}

/** 360度商品展示右侧实时任务队列与循环静音 MP4 展台 */
export const Product360Queue: React.FC<Product360QueueProps> = ({
  tasks,
  loading,
  onRefresh,
  onReuse,
  onDelete,
}) => (
  <div className="space-y-4">
    <div className="flex items-center justify-between">
      <h3 className="text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)]">
        实时环绕任务队列 ({tasks.length})
      </h3>
      <button
        type="button"
        onClick={onRefresh}
        className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
      >
        <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
        <span>刷新队列</span>
      </button>
    </div>

    {tasks.length === 0 ? (
      <div className="studio-card flex min-h-[340px] flex-col items-center justify-center rounded-2xl p-8 text-center">
        <div className="flex h-12 w-12 items-center justify-center rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--accent)]">
          <Orbit className="h-6 w-6" />
        </div>
        <p className="mt-3 text-sm font-semibold text-[var(--text-primary)]">暂无 360° 环绕展示成片</p>
        <p className="mt-1 max-w-sm text-xs text-[var(--text-secondary)]">
          在左侧上传单张商品图，选择 4/8/28 步档位与光影背景，即可生成丝滑无缝循环静音 MP4 环绕短片。
        </p>
      </div>
    ) : (
      <div className="space-y-3.5">
        {tasks.map((task) => {
          const videoUrl = task.status === 'completed' ? resolveOrbitVideoUrl(task) : null;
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
                onReuse={onReuse}
                onDelete={onDelete}
              />
              {videoUrl && (
                <div className="studio-card overflow-hidden rounded-2xl p-3.5">
                  <div className="flex justify-center rounded-xl bg-[var(--bg-elevated)] p-3">
                    <video
                      src={videoUrl}
                      autoPlay
                      loop
                      muted
                      playsInline
                      controls
                      className="aspect-square max-h-72 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] object-contain"
                    />
                  </div>
                  <div className="mt-3 flex items-center justify-between gap-2">
                    <span className="font-mono text-[11px] text-[var(--text-muted)]">循环静音 360° 展台预览</span>
                    <div className="flex items-center gap-2">
                      <button
                        type="button"
                        onClick={() => onReuse(task)}
                        className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-xs font-medium text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
                      >
                        <Copy className="h-3 w-3" />
                        <span>一键复用参数</span>
                      </button>
                      <button
                        type="button"
                        onClick={() => void downloadOrbitMp4(videoUrl, `product-360-${task.id}.mp4`)}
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
