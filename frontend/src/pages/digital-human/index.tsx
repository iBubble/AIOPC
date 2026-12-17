import React, { useCallback, useEffect, useState } from 'react';
import { Sparkles } from 'lucide-react';
import { PageHeader } from '@/components/common/PageHeader';
import { useActiveTaskPolling, useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import { subscribeWorkspaceEvents } from '@/lib/sse';
import type { PaginatedData, TaskProgressEvent, TaskRecord } from '@/types/api';
import { DH_TABS, type DhMode, type VoiceItem } from './types';
import { TaskQueuePanel } from './TaskQueuePanel';
import { LongAudioForm, TextAvatarForm } from './ClassicFormsA';
import { FacelessDubbingForm, HdFixedForm, VideoAvatarForm } from './ClassicFormsB';
import { FullDriveWizard } from './FullDriveWizard';

/** 08 数字人全站旗舰工作台：6 大生产模式 + 紫韵全驱三步向导 + SSE 分段队列 */
const DigitalHumanPage: React.FC = () => {
  const [mode, setMode] = useState<DhMode>('text-avatar');
  const [voices, setVoices] = useState<VoiceItem[]>([]);
  const [tasks, setTasks] = useState<TaskRecord[]>([]);
  const [loadingTasks, setLoadingTasks] = useState(false);
  const [reuseSeed, setReuseSeed] = useState<Record<string, unknown> | null>(null);

  const loadVoices = useCallback(() => {
    api
      .get<VoiceItem[] | PaginatedData<VoiceItem>>('/api/v1/voices')
      .then((res) => setVoices(Array.isArray(res) ? res : res?.items ?? []))
      .catch(() => {});
  }, []);

  const loadTasks = useCallback((silent?: boolean) => {
    const isSilent = silent === true;
    if (!isSilent) setLoadingTasks(true);
    api
      .get<TaskRecord[] | PaginatedData<TaskRecord>>('/api/v1/tasks', { query: { module: 'digital_human', page_size: 30 } })
      .then((res) => setTasks(Array.isArray(res) ? res : res?.items ?? []))
      .catch(() => {})
      .finally(() => {
        if (!isSilent) setLoadingTasks(false);
      });
  }, []);

  useEffect(() => {
    loadVoices();
    loadTasks();
  }, [loadVoices, loadTasks]);

  useAuthRefresh(() => {
    loadVoices();
    loadTasks();
  });

  useActiveTaskPolling(tasks, () => loadTasks(true), { intervalMs: 2000 });

  useEffect(() => {
    const sse = subscribeWorkspaceEvents(
      (evt, raw) => {
        if (!evt.startsWith('task.')) return;
        const data = raw as Partial<TaskProgressEvent>;
        if (data.module && data.module !== 'digital_human') return;
        if (!data.task_id) return;
        let matched = false;
        setTasks((prev) => {
          const idx = prev.findIndex((t) => (t.id || t.task_id) === data.task_id);
          if (idx < 0) return prev;
          matched = true;
          const next = [...prev];
          next[idx] = { ...next[idx], ...data, id: next[idx].id || data.task_id || '' };
          return next;
        });
        if (!matched || evt === 'task.completed' || evt === 'task.failed' || evt === 'task.cancelled') {
          loadTasks(true);
        }
      },
      { onOpen: () => loadTasks(true) },
    );
    return () => sse.close();
  }, [loadTasks]);

  const handleCancel = async (task: TaskRecord) => {
    const id = task.id || task.task_id;
    if (!id) return;
    await api.post(`/api/v1/tasks/${encodeURIComponent(id)}/cancel`).catch(() => {});
    loadTasks();
  };

  const handleRetry = async (task: TaskRecord) => {
    const id = task.id || task.task_id;
    if (!id) return;
    await api.post(`/api/v1/tasks/${encodeURIComponent(id)}/retry`).catch(() => {});
    loadTasks();
  };

  const handleReuse = async (task: TaskRecord) => {
    const id = task.id || task.task_id;
    if (!id) return;
    try {
      const snap = await api.get<Record<string, unknown>>(`/api/v1/tasks/${encodeURIComponent(id)}/reuse`);
      setReuseSeed(snap);
    } catch {
      if (task.params_snapshot) setReuseSeed(task.params_snapshot);
    }
  };

  return (
    <div>
      <PageHeader
        eyebrow="08 · DIGITAL HUMAN STUDIO"
        title="数字人创作工坊"
        subtitle="完整覆盖 6 大数字人生产模式，实时同步语音实验室共享音色库，支持长音频智能切段、100% 保留原声及紫韵全驱三步向导。"
        accentVariant="avatar"
      />

      {/* 6 大子 Tab 导航栏 */}
      <div className="mb-5 flex flex-wrap gap-2">
        {DH_TABS.map((t) => {
          const active = mode === t.id;
          const activeCls = t.isPurple
            ? 'border-[var(--avatar-accent)] bg-[var(--avatar-surface)] text-[var(--avatar-accent)]'
            : 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]';
          return (
            <button
              key={t.id}
              type="button"
              onClick={() => setMode(t.id)}
              title={t.desc}
              className={`inline-flex items-center gap-1.5 rounded-xl border px-3.5 py-2 text-xs font-medium transition-all ${
                active
                  ? `${activeCls} shadow-sm`
                  : 'border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
              }`}
            >
              {t.isPurple && <Sparkles className="h-3.5 w-3.5 text-[var(--avatar-accent)]" />}
              <span>{t.label}</span>
            </button>
          );
        })}
      </div>

      {mode === 'full-drive' ? (
        <div className="grid grid-cols-1 gap-5 xl:grid-cols-12">
          <div className="xl:col-span-8">
            <FullDriveWizard voices={voices} onVoicesReload={loadVoices} onSubmitted={loadTasks} />
          </div>
          <div className="xl:col-span-4">
            <TaskQueuePanel
              tasks={tasks}
              loading={loadingTasks}
              onRefresh={loadTasks}
              onCancel={(t) => void handleCancel(t)}
              onRetry={(t) => void handleRetry(t)}
              onReuse={(t) => void handleReuse(t)}
            />
          </div>
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-5 xl:grid-cols-12">
          <div className="xl:col-span-5">
            {mode === 'text-avatar' && <TextAvatarForm voices={voices} reuseSeed={reuseSeed} onSubmitted={loadTasks} />}
            {mode === 'long-audio' && <LongAudioForm onSubmitted={loadTasks} />}
            {mode === 'video-avatar' && <VideoAvatarForm voices={voices} onSubmitted={loadTasks} />}
            {mode === 'faceless-dubbing' && <FacelessDubbingForm voices={voices} onSubmitted={loadTasks} />}
            {mode === 'hd-fixed' && <HdFixedForm onSubmitted={loadTasks} />}
          </div>
          <div className="xl:col-span-7">
            <TaskQueuePanel
              tasks={tasks}
              loading={loadingTasks}
              onRefresh={loadTasks}
              onCancel={(t) => void handleCancel(t)}
              onRetry={(t) => void handleRetry(t)}
              onReuse={(t) => void handleReuse(t)}
            />
          </div>
        </div>
      )}
    </div>
  );
};

export default DigitalHumanPage;
