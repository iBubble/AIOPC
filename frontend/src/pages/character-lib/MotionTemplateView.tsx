import React, { useCallback, useEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { ArrowRight, CheckCircle2, Clock, Eye, Film, Import, Loader2, Play, RefreshCw, Wand2 } from 'lucide-react';
import { InlineDeleteConfirm } from '@/components/common/InlineDeleteConfirm';
import { TaskProgressCard } from '@/components/common/TaskProgressCard';
import { useActiveTaskPolling, useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import { toThumbnailUrl } from '@/lib/mediaUrl';
import { subscribeWorkspaceEvents } from '@/lib/sse';
import type { TaskProgressEvent, TaskRecord, TaskStatus } from '@/types/api';
import { MotionCreateModal } from './MotionCreateModals';
import { MotionPreviewModal } from './MotionPreviewModal';
import { MotionReviewModal } from './MotionReviewModal';
import { OpenDatasetsPanel } from './OpenDatasetsPanel';
import {
  normalizeMotionTemplates,
  normalizeOpenDatasets,
  type MotionTemplateItem,
  type OpenDatasetItem,
} from './types';

function unwrapTaskList(res: unknown): TaskRecord[] {
  if (Array.isArray(res)) return res as TaskRecord[];
  if (res && typeof res === 'object') {
    const obj = res as Record<string, unknown>;
    if (Array.isArray(obj.items)) return obj.items as TaskRecord[];
    if (Array.isArray(obj.tasks)) return obj.tasks as TaskRecord[];
  }
  return [];
}

/** 12 角色资源库 - 视频模板库（白模提取、导入、人工验收与开源动作数据集许可） */
export const MotionTemplateView: React.FC = () => {
  const navigate = useNavigate();
  const [templates, setTemplates] = useState<MotionTemplateItem[]>([]);
  const [datasets, setDatasets] = useState<OpenDatasetItem[]>([]);
  const [tasks, setTasks] = useState<TaskRecord[]>([]);
  const [loading, setLoading] = useState(true);
  const [createMode, setCreateMode] = useState<'from-video' | 'import' | null>(null);
  const [previewTarget, setPreviewTarget] = useState<MotionTemplateItem | null>(null);
  const [reviewTarget, setReviewTarget] = useState<MotionTemplateItem | null>(null);
  const [deleteErr, setDeleteErr] = useState<string | null>(null);
  const prevStatusRef = useRef<Map<string, TaskStatus>>(new Map());

  const openInReplica = (tpl: MotionTemplateItem) => {
    navigate(`/video-replica?tab=white-model&motion=${encodeURIComponent(tpl.id)}`, {
      state: { motionTemplate: tpl },
    });
  };

  const handleDeleteTemplate = async (tpl: MotionTemplateItem) => {
    setDeleteErr(null);
    try {
      await api.delete(`/api/v1/motion-templates/${encodeURIComponent(tpl.id)}`);
      setTemplates((prev) => prev.filter((x) => x.id !== tpl.id));
    } catch (err) {
      setDeleteErr(err instanceof Error ? err.message : '删除白模模板失败');
    }
  };

  const loadAll = useCallback(async (silent = false) => {
    if (!silent) setLoading(true);
    try {
      const [tplRes, dsRes] = await Promise.all([
        api.get<unknown>('/api/v1/motion-templates').catch(() => []),
        api.get<unknown>('/api/v1/motion-templates/open-datasets').catch(() => []),
      ]);
      setTemplates(normalizeMotionTemplates(tplRes));
      setDatasets(normalizeOpenDatasets(dsRes));
    } finally {
      if (!silent) setLoading(false);
    }
  }, []);

  const fetchTasks = useCallback(async () => {
    try {
      const res = await api.get<unknown>('/api/v1/tasks', {
        query: { module: 'character_lib', page_size: 20 },
      });
      const list = unwrapTaskList(res);
      let newlyCompleted = false;
      const nextMap = new Map<string, TaskStatus>();
      for (const item of list) {
        const id = item.id || item.task_id;
        if (!id) continue;
        const prevSt = prevStatusRef.current.get(id);
        if (prevSt && prevSt !== 'completed' && item.status === 'completed') {
          newlyCompleted = true;
        }
        nextMap.set(id, item.status);
      }
      prevStatusRef.current = nextMap;
      setTasks(list);
      if (newlyCompleted) void loadAll(true);
    } catch {
      // 保留当前任务列表
    }
  }, [loadAll]);

  useEffect(() => {
    void loadAll();
    void fetchTasks();
  }, [loadAll, fetchTasks]);

  useAuthRefresh(() => {
    void loadAll();
    void fetchTasks();
  });

  useActiveTaskPolling(tasks, fetchTasks, { intervalMs: 2500 });

  useEffect(() => {
    const client = subscribeWorkspaceEvents(
      (eventName, raw) => {
        if (!eventName.startsWith('task.') || !raw || typeof raw !== 'object') return;
        const ev = raw as TaskProgressEvent;
        if (ev.module && ev.module !== 'character_lib') return;
        setTasks((prev) =>
          prev.map((t) =>
            t.id === ev.task_id || t.task_id === ev.task_id
              ? {
                  ...t,
                  status: ev.status,
                  progress: ev.progress,
                  stage: ev.stage,
                  message: ev.message,
                  error_message: ev.error_message ?? t.error_message,
                  output_asset_id: ev.output_asset_id || t.output_asset_id,
                  output_url: ev.output_url || t.output_url,
                  result_payload: ev.result_payload || t.result_payload,
                }
              : t,
          ),
        );
        if (eventName === 'task.completed' || eventName === 'task.failed' || eventName === 'task.cancelled') {
          void fetchTasks();
          if (eventName === 'task.completed') void loadAll(true);
        }
      },
      { onOpen: () => void fetchTasks() },
    );
    return () => client.close();
  }, [fetchTasks, loadAll]);

  return (
    <div className="space-y-5">
      <div className="studio-card flex flex-wrap items-center justify-between gap-3 rounded-2xl p-4">
        <div>
          <h2 className="text-sm font-semibold text-[var(--text-primary)]">人体白模与动作视频模板库</h2>
          <p className="mt-0.5 text-xs text-[var(--text-secondary)]">
            支持从彩色原片按 512/768 长边与 5s/8s 窗口提取白模，或直接导入已有白模并执行人工验收。
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <button type="button" onClick={() => setCreateMode('from-video')} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]">
            <Wand2 className="h-3.5 w-3.5" /> 从彩色原片制白模
          </button>
          <button type="button" onClick={() => setCreateMode('import')} className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border-strong)] bg-[var(--bg-elevated)] px-3.5 py-2 text-xs font-medium text-[var(--text-primary)] hover:bg-[var(--bg-hover)]">
            <Import className="h-3.5 w-3.5" /> 导入已有白模
          </button>
        </div>
      </div>

      {deleteErr && (
        <div className="rounded-xl bg-[var(--status-err-soft)] px-4 py-2 text-xs text-[var(--status-err)]">
          {deleteErr}
        </div>
      )}

      {tasks.length > 0 && (
        <section className="space-y-2.5">
          <div className="flex items-center justify-between gap-2">
            <h3 className="text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)]">
              白模异步制作任务队列 ({tasks.length})
            </h3>
            <button
              type="button"
              onClick={() => {
                void fetchTasks();
                void loadAll(true);
              }}
              className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
            >
              <RefreshCw className="h-3.5 w-3.5" />
              <span>刷新状态</span>
            </button>
          </div>
          <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
            {tasks.slice(0, 6).map((t) => (
              <TaskProgressCard
                key={t.id || t.task_id}
                task={t}
                onCancel={async (task) => {
                  try {
                    await api.post(`/api/v1/tasks/${encodeURIComponent(task.id || task.task_id || '')}/cancel`);
                  } finally {
                    void fetchTasks();
                  }
                }}
                onRetry={async (task) => {
                  try {
                    await api.post(`/api/v1/tasks/${encodeURIComponent(task.id || task.task_id || '')}/retry`);
                  } finally {
                    void fetchTasks();
                  }
                }}
                onDelete={async (task) => {
                  const id = task.id || task.task_id || '';
                  if (!id) return;
                  await api.delete(`/api/v1/tasks/${encodeURIComponent(id)}?delete_asset=1`);
                  setTasks((prev) => prev.filter((x) => (x.id || x.task_id) !== id));
                }}
              />
            ))}
          </div>
        </section>
      )}

      {loading ? (
        <div className="flex items-center justify-center py-14 text-xs text-[var(--text-muted)]">
          <Loader2 className="mr-2 h-4 w-4 animate-spin" /> 加载视频动作模板...
        </div>
      ) : templates.length === 0 ? (
        <div className="studio-card rounded-2xl py-16 text-center text-xs text-[var(--text-muted)]">
          暂无白模视频模板，点击上方按钮即可从彩色原片制作或直接导入。
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {templates.map((tpl) => {
            const pending = tpl.review_status === 'pending_review';
            const isPrivate =
              Boolean(tpl.workspace_id) &&
              !tpl.is_public &&
              tpl.source_type !== 'preset' &&
              tpl.source_type !== 'builtin' &&
              tpl.source_type !== 'open_dataset';
            const rawThumb = (tpl.thumbnail_url || tpl.thumbnail_path || '').trim();
            const thumbSrc = rawThumb
              ? toThumbnailUrl(/^(https?:\/\/|data:|blob:|\/)/i.test(rawThumb) ? rawThumb : `/${rawThumb}`)
              : '';
            return (
              <div key={tpl.id} className="studio-card group flex flex-col justify-between overflow-hidden rounded-2xl p-4 space-y-3 transition-colors hover:border-[var(--border-strong)]">
                <div className="space-y-2">
                  <button
                    type="button"
                    onClick={() => setPreviewTarget(tpl)}
                    title={`点击播放预览：${tpl.name}`}
                    className="relative block aspect-video w-full overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] text-left"
                  >
                    {thumbSrc ? (
                      <img src={thumbSrc} alt={tpl.name} loading="lazy" className="h-full w-full object-cover transition-transform duration-300 group-hover:scale-[1.03]" />
                    ) : (
                      <div className="flex h-full w-full items-center justify-center text-[var(--text-muted)]">
                        <Film className="h-7 w-7 opacity-60" />
                      </div>
                    )}
                    <span className="absolute inset-0 flex items-center justify-center bg-[var(--bg-overlay)]/35 opacity-80 transition-opacity group-hover:opacity-100">
                      <span className="flex h-10 w-10 items-center justify-center rounded-full bg-[var(--bg-surface)] text-[var(--accent)] shadow-[var(--shadow-card)] transition-transform group-hover:scale-105">
                        <Play className="ml-0.5 h-4 w-4 fill-current" />
                      </span>
                    </span>
                  </button>
                  <div className="flex items-center justify-between gap-2">
                    <span
                      className="inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[10px] font-medium"
                      style={{
                        backgroundColor: pending ? 'var(--status-warn-soft)' : 'var(--status-ok-soft)',
                        color: pending ? 'var(--status-warn)' : 'var(--status-ok)',
                      }}
                    >
                      {pending ? <Clock className="h-3 w-3" /> : <CheckCircle2 className="h-3 w-3" />}
                      {pending ? '待人工验收' : '已验收可用'}
                    </span>
                    <span className="font-mono text-[10px] text-[var(--text-muted)]">{tpl.long_side || 512}px · {tpl.window_sec || 5}s</span>
                  </div>
                  <div className="flex items-center gap-2">
                    <Film className="h-4 w-4 shrink-0 text-[var(--accent)]" />
                    <h3 className="truncate text-xs font-semibold text-[var(--text-primary)]">{tpl.name}</h3>
                  </div>
                  <div className="flex flex-wrap gap-1.5 font-mono text-[10px] text-[var(--text-muted)]">
                    <span className="rounded bg-[var(--bg-elevated)] px-1.5 py-0.5">{tpl.source_type || 'extracted'}</span>
                    <span className="rounded bg-[var(--bg-elevated)] px-1.5 py-0.5">{tpl.template_type || 'white_model'}</span>
                    {tpl.source_video_asset_id && <span className="rounded bg-[var(--bg-elevated)] px-1.5 py-0.5">含关联原片</span>}
                  </div>
                </div>
                <div className="flex items-center justify-between gap-2 border-t border-[var(--border-subtle)] pt-2.5">
                  <button
                    type="button"
                    onClick={() => setPreviewTarget(tpl)}
                    className="inline-flex items-center gap-1 text-[11px] font-medium text-[var(--text-secondary)] hover:text-[var(--accent)]"
                  >
                    <Play className="h-3 w-3" /> 播放预览
                  </button>
                  <div className="flex shrink-0 items-center gap-1.5">
                    {pending ? (
                      <button type="button" onClick={() => setReviewTarget(tpl)} className="inline-flex items-center gap-1 rounded-lg bg-[var(--status-warn)] px-2.5 py-1 text-[11px] font-semibold text-[var(--accent-fg)]">
                        <Eye className="h-3 w-3" /> 人工验收
                      </button>
                    ) : (
                      <button
                        type="button"
                        onClick={() => openInReplica(tpl)}
                        className="inline-flex items-center gap-1 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2.5 py-1 text-[11px] font-semibold text-[var(--accent)] hover:bg-[var(--accent)] hover:text-[var(--accent-fg)] transition-colors"
                      >
                        送入视频复刻 <ArrowRight className="h-3 w-3" />
                      </button>
                    )}
                    {isPrivate && (
                      <InlineDeleteConfirm
                        compact
                        title={`删除私有白模模板「${tpl.name}」`}
                        confirmLabel="删"
                        onConfirm={() => handleDeleteTemplate(tpl)}
                      />
                    )}
                  </div>
                </div>
              </div>
            );
          })}
        </div>
      )}

      <OpenDatasetsPanel datasets={datasets} />
      <MotionCreateModal
        mode={createMode}
        onClose={() => setCreateMode(null)}
        onCreated={() => {
          void loadAll(true);
          void fetchTasks();
        }}
      />
      <MotionPreviewModal
        template={previewTarget}
        onClose={() => setPreviewTarget(null)}
        onUseInReplica={openInReplica}
        onOpenReview={setReviewTarget}
      />
      <MotionReviewModal
        template={reviewTarget}
        onClose={() => setReviewTarget(null)}
        onApproved={(id) => setTemplates((prev) => prev.map((x) => (x.id === id ? { ...x, review_status: 'approved' } : x)))}
      />
    </div>
  );
};
