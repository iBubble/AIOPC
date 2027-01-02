import React, { useCallback, useEffect, useState } from 'react';
import { useLocation, useSearchParams } from 'react-router-dom';
import { Sparkles } from 'lucide-react';
import { PageHeader } from '@/components/common/PageHeader';
import { SplitScrollGrid, SplitScrollPane } from '@/components/common/SplitScrollLayout';
import { useActiveTaskPolling, useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import { mergeTaskTimingFromEvent } from '@/lib/generationTiming';
import { subscribeWorkspaceEvents } from '@/lib/sse';
import type { PaginatedData, TaskProgressEvent, TaskRecord } from '@/types/api';
import { DH_TABS, normalizeDhVoices, type DhMode, type VoiceItem } from './types';
import { TaskQueuePanel } from './TaskQueuePanel';
import { LongAudioForm, TextAvatarForm } from './ClassicFormsA';
import { FacelessDubbingForm, HdFixedForm, VideoAvatarForm } from './ClassicFormsB';
import { FullDriveWizard } from './FullDriveWizard';

function normalizeDhMode(raw: string | null): DhMode {
  if (raw && DH_TABS.some((t) => t.id === raw)) return raw as DhMode;
  return 'text-avatar';
}

/** 08 数字人全站旗舰工作台：6 大生产模式 + 全驱数字人三步向导 + SSE 分段队列 */
const DigitalHumanPage: React.FC = () => {
  const location = useLocation();
  const [searchParams, setSearchParams] = useSearchParams();
  const [mode, setMode] = useState<DhMode>(() => normalizeDhMode(searchParams.get('tab')));
  const [voices, setVoices] = useState<VoiceItem[]>([]);
  const [tasks, setTasks] = useState<TaskRecord[]>([]);
  const [loadingTasks, setLoadingTasks] = useState(false);
  const [reuseSeed, setReuseSeed] = useState<Record<string, unknown> | null>(null);

  const switchMode = useCallback(
    (next: DhMode) => {
      setMode(next);
      setSearchParams({ tab: next }, { replace: true });
    },
    [setSearchParams],
  );

  useEffect(() => {
    const t = searchParams.get('tab');
    if (t && DH_TABS.some((item) => item.id === t)) {
      setMode(t as DhMode);
    }
  }, [searchParams]);

  // 接收 18 提示词库「送入数字人台」masterPrompt（含 sessionStorage 一次性兜底）
  useEffect(() => {
    const state = location.state as {
      masterPrompt?: { prompt_zh?: string; prompt_en?: string; modality?: string };
    } | null;
    let mp = state?.masterPrompt;
    if (!mp) {
      try {
        const cached = window.sessionStorage.getItem('opc-selected-prompt');
        if (cached) {
          const parsed = JSON.parse(cached) as { prompt_zh?: string; prompt_en?: string; modality?: string };
          if (parsed && (!parsed.modality || parsed.modality === 'digital_human' || parsed.modality === 'avatar' || parsed.modality === 'tts')) {
            mp = parsed;
            window.sessionStorage.removeItem('opc-selected-prompt');
          }
        }
      } catch {
        // 忽略存储异常
      }
    } else {
      try { window.sessionStorage.removeItem('opc-selected-prompt'); } catch { /* ignore */ }
    }
    const text = mp?.prompt_zh || mp?.prompt_en || '';
    if (text) {
      setMode('text-avatar');
      setReuseSeed({ script: text, text, _seq: Date.now() });
    }
  }, [location.state]);

  const loadVoices = useCallback(() => {
    api
      .get<unknown>('/api/v1/voices')
      .then((res) => setVoices(normalizeDhVoices(res)))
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
          next[idx] = {
            ...next[idx],
            ...data,
            ...mergeTaskTimingFromEvent(next[idx], data),
            status: data.status ?? next[idx].status,
            id: next[idx].id || data.task_id || '',
          };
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
    try {
      await api.post(`/api/v1/tasks/${encodeURIComponent(id)}/cancel`);
    } finally {
      loadTasks(true);
    }
  };

  const handleRetry = async (task: TaskRecord, mode: 'resume' | 'restart' = 'resume') => {
    const id = task.id || task.task_id;
    if (!id) return;
    try {
      await api.post(`/api/v1/tasks/${encodeURIComponent(id)}/retry`, { mode });
    } finally {
      loadTasks(true);
    }
  };

  const handleDelete = async (task: TaskRecord) => {
    const id = task.id || task.task_id;
    if (!id) return;
    await api.delete(`/api/v1/tasks/${encodeURIComponent(id)}?delete_asset=1`);
    setTasks((prev) => prev.filter((x) => (x.id || x.task_id) !== id));
  };

  const handleReuse = async (task: TaskRecord) => {
    const id = task.id || task.task_id;
    if (!id) return;
    if (task.sub_mode === 'text_avatar') switchMode('text-avatar');
    else if (task.sub_mode === 'long_audio') switchMode('long-audio');
    else if (String(task.sub_mode || '').startsWith('video_avatar')) switchMode('video-avatar');
    else if (task.sub_mode === 'faceless_dubbing') switchMode('faceless-dubbing');
    else if (task.sub_mode === 'hd_fixed') switchMode('hd-fixed');
    else if (task.sub_mode === 'full_drive') switchMode('full-drive');
    try {
      const snap = await api.get<Record<string, unknown>>(`/api/v1/tasks/${encodeURIComponent(id)}/reuse`);
      setReuseSeed({ ...snap, _seq: Date.now() });
    } catch {
      if (task.params_snapshot) setReuseSeed({ ...task.params_snapshot, _seq: Date.now() });
    }
  };

  return (
    <div>
      <PageHeader
        eyebrow="08 · DIGITAL HUMAN STUDIO"
        title="数字人创作工坊"
        subtitle="完整覆盖 6 大数字人生产模式，实时同步语音实验室共享音色库，支持长音频智能切段、100% 保留原声及全驱数字人三步向导。"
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
              onClick={() => switchMode(t.id)}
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

      <SplitScrollGrid breakpoint="xl" gap="4">
        <SplitScrollPane className="xl:col-span-4">
          {mode === 'full-drive' ? (
            <FullDriveWizard voices={voices} onVoicesReload={loadVoices} onSubmitted={() => { setReuseSeed(null); loadTasks(); }} />
          ) : (
            <>
              {mode === 'text-avatar' && <TextAvatarForm voices={voices} reuseSeed={reuseSeed} onSubmitted={() => { setReuseSeed(null); loadTasks(); }} />}
              {mode === 'long-audio' && <LongAudioForm onSubmitted={() => { setReuseSeed(null); loadTasks(); }} />}
              {mode === 'video-avatar' && <VideoAvatarForm voices={voices} onSubmitted={() => { setReuseSeed(null); loadTasks(); }} />}
              {mode === 'faceless-dubbing' && <FacelessDubbingForm voices={voices} onVoicesReload={loadVoices} onSubmitted={() => { setReuseSeed(null); loadTasks(); }} />}
              {mode === 'hd-fixed' && <HdFixedForm voices={voices} onSubmitted={() => { setReuseSeed(null); loadTasks(); }} />}
            </>
          )}
        </SplitScrollPane>
        <SplitScrollPane innerScroll className="xl:col-span-8">
          <TaskQueuePanel
            layout="split"
            tasks={tasks}
            loading={loadingTasks}
            onRefresh={loadTasks}
            onCancel={handleCancel}
            onRetry={handleRetry}
            onReuse={handleReuse}
            onDelete={handleDelete}
          />
        </SplitScrollPane>
      </SplitScrollGrid>
    </div>
  );
};

export default DigitalHumanPage;
