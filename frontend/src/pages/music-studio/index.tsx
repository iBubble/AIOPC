import React, { useCallback, useEffect, useState } from 'react';
import { useLocation, useSearchParams } from 'react-router-dom';
import { Activity, Music2, Music4 } from 'lucide-react';
import { PageHeader } from '@/components/common/PageHeader';
import { SplitScrollGrid, SplitScrollPane } from '@/components/common/SplitScrollLayout';
import { useActiveTaskPolling, useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import { revokeBlobUrl } from '@/lib/mediaUrl';
import { mergeTaskTimingFromEvent } from '@/lib/generationTiming';
import { findVoiceCategory, normalizeVoiceCatalog, type CatalogVoiceItem } from '@/lib/voiceCatalog';
import { subscribeWorkspaceEvents } from '@/lib/sse';
import type { PaginatedData, TaskProgressEvent, TaskRecord } from '@/types/api';
import { BackendStatusTab } from './BackendStatusTab';
import { ComposePanel } from './ComposePanel';
import { MusicTaskQueue } from './MusicTaskQueue';
import { PolishStyleModal } from './PolishStyleModal';
import { TranscribeTab } from './TranscribeTab';
import type { MusicComposeForm, MusicTabId, PolishStyleResult } from './types';

const MUSIC_TABS: Array<{ id: MusicTabId; label: string; icon: React.ComponentType<{ className?: string }> }> = [
  { id: 'compose', label: '智能创作', icon: Music2 },
  { id: 'transcribe', label: '音频扒谱', icon: Music4 },
  { id: 'backend-status', label: '工作后台', icon: Activity },
];

const INITIAL_FORM: MusicComposeForm = {
  title: '',
  style: '',
  lyrics: '',
  instrumental: false,
  durationSec: 120,
  seed: '',
  cot: 'full',
  outputFormat: 'mp3',
  voiceSource: 'auto',
  voiceId: '',
  tempAudio: null,
};

/** 09 音乐创作模块：智能创作 + 音频扒谱（SheetSage2）+ 工作后台 */
const MusicStudioPage: React.FC = () => {
  const location = useLocation();
  const [searchParams, setSearchParams] = useSearchParams();
  const initialTab = (searchParams.get('tab') as MusicTabId) || 'compose';
  const [activeTab, setActiveTab] = useState<MusicTabId>(
    MUSIC_TABS.some((t) => t.id === initialTab) ? initialTab : 'compose',
  );

  useEffect(() => {
    const t = searchParams.get('tab') as MusicTabId | null;
    if (t && MUSIC_TABS.some((item) => item.id === t)) {
      setActiveTab(t);
    }
  }, [searchParams]);

  const [form, setForm] = useState<MusicComposeForm>(INITIAL_FORM);
  const [polishing, setPolishing] = useState(false);
  const [polishResult, setPolishResult] = useState<PolishStyleResult | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [errorMsg, setErrorMsg] = useState('');
  const [notice, setNotice] = useState('');
  const [tasks, setTasks] = useState<TaskRecord[]>([]);
  const [voices, setVoices] = useState<CatalogVoiceItem[]>([]);
  const [loadingTasks, setLoadingTasks] = useState(true);
  const [sseConnected, setSseConnected] = useState(false);

  // 接收 18 提示词库「送入音乐工坊」masterPrompt（含 sessionStorage 一次性兜底，完整兼容 style/lyrics/title/duration_preset）
  useEffect(() => {
    interface IncomingMusicPrompt {
      title?: string;
      style?: string;
      lyrics?: string;
      duration_preset?: string | number;
      prompt_zh?: string;
      prompt_en?: string;
      modality?: string;
      tags?: string[];
    }
    const state = location.state as { masterPrompt?: IncomingMusicPrompt } | null;
    let mp = state?.masterPrompt;
    if (!mp) {
      try {
        const cached = window.sessionStorage.getItem('opc-selected-prompt');
        if (cached) {
          const parsed = JSON.parse(cached) as IncomingMusicPrompt;
          if (parsed && (!parsed.modality || parsed.modality === 'music' || parsed.modality === 'audio')) {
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
    if (!mp) return;
    const incomingStyle = (mp.style || mp.prompt_en || (!mp.lyrics ? mp.prompt_zh : '') || '').trim();
    const incomingLyrics = (
      mp.lyrics ||
      (mp.prompt_zh && mp.prompt_zh.trim() !== incomingStyle ? mp.prompt_zh : '')
    ).trim();
    const rawDur = mp.duration_preset;
    const parsedDur =
      typeof rawDur === 'number'
        ? rawDur
        : typeof rawDur === 'string'
          ? Number.parseInt(rawDur.replace(/[^\d]/g, ''), 10)
          : NaN;
    const nextDuration = Number.isFinite(parsedDur) && parsedDur >= 30 && parsedDur <= 300 ? parsedDur : undefined;
    if (incomingStyle || incomingLyrics || mp.title) {
      setActiveTab('compose');
      setForm((prev) => ({
        ...prev,
        title: mp?.title?.trim() || prev.title,
        style: incomingStyle || prev.style,
        lyrics: incomingLyrics || prev.lyrics,
        instrumental: incomingLyrics === '[Instrumental]' ? true : incomingLyrics ? false : prev.instrumental,
        durationSec: nextDuration ?? prev.durationSec,
      }));
    }
  }, [location.state]);

  const flashNotice = useCallback((msg: string) => {
    setNotice(msg);
    window.setTimeout(() => setNotice((curr) => (curr === msg ? '' : curr)), 3200);
  }, []);

  const loadTasks = useCallback(async (silent = false) => {
    if (!silent) setLoadingTasks(true);
    try {
      const res = await api.get<PaginatedData<TaskRecord> | TaskRecord[]>('/api/v1/tasks', {
        query: { module: 'music', page: 1, page_size: 30 },
      });
      const items = Array.isArray(res) ? res : res?.items || [];
      setTasks(items);
    } catch {
      // 队列拉取异常时保持界面可用
    } finally {
      if (!silent) setLoadingTasks(false);
    }
  }, []);

  const loadVoices = useCallback(async () => {
    try {
      const res = await api.get<unknown>('/api/v1/voices');
      setVoices(normalizeVoiceCatalog(res));
    } catch {
      // 忽略拉取音色异常
    }
  }, []);

  useEffect(() => {
    void loadTasks();
    void loadVoices();
  }, [loadTasks, loadVoices]);

  useAuthRefresh(() => {
    void loadTasks();
    void loadVoices();
  });
  useActiveTaskPolling(tasks, () => loadTasks(true), { intervalMs: 2000 });

  useEffect(() => {
    const client = subscribeWorkspaceEvents(
      (eventName, data) => {
        setSseConnected(true);
        if (!eventName.startsWith('task.') || !data || typeof data !== 'object') return;
        const ev = data as TaskProgressEvent;
        if (ev.module && ev.module !== 'music') return;
        let matched = false;
        setTasks((prev) => {
          const idx = prev.findIndex((t) => (t.id || t.task_id) === ev.task_id);
          if (idx === -1) return prev;
          matched = true;
          const next = [...prev];
          next[idx] = {
            ...next[idx],
            ...mergeTaskTimingFromEvent(next[idx], ev),
            status: ev.status,
            progress: ev.progress ?? next[idx].progress,
            stage: ev.stage ?? next[idx].stage,
            message: ev.message ?? next[idx].message,
            error_message: ev.error_message ?? next[idx].error_message,
            output_asset_id: ev.output_asset_id || next[idx].output_asset_id,
            output_url: ev.output_url || next[idx].output_url,
            result_payload: ev.result_payload || next[idx].result_payload,
            updated_at: ev.updated_at || next[idx].updated_at,
          };
          return next;
        });
        if (!matched || eventName === 'task.completed' || eventName === 'task.failed' || eventName === 'task.cancelled') {
          void loadTasks(true);
        }
      },
      {
        onOpen: () => {
          setSseConnected(true);
          void loadTasks(true);
        },
        onError: () => setSseConnected(false),
      },
    );
    return () => client.close();
  }, [loadTasks]);

  const switchTab = (tabId: MusicTabId) => {
    setActiveTab(tabId);
    setSearchParams({ tab: tabId }, { replace: true });
  };

  const handlePolishStyle = async () => {
    if (!form.style.trim()) return;
    setPolishing(true);
    setErrorMsg('');
    try {
      const raw = await api.post<Record<string, unknown>>('/api/v1/music/polish-style', {
        style: form.style.trim(),
        instrumental: form.instrumental,
      });
      const polished = String(raw?.polished_style ?? raw?.polished ?? raw?.style ?? form.style.trim());
      const tags = Array.isArray(raw?.tags) ? raw.tags.map(String) : [];
      setPolishResult({
        originalStyle: form.style.trim(),
        polishedStyle: polished,
        tags,
        notes: typeof raw?.notes === 'string' ? raw.notes : undefined,
      });
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '曲风整理预览失败');
    } finally {
      setPolishing(false);
    }
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!form.style.trim()) {
      setErrorMsg('请先填写曲风、乐器或人声描述');
      return;
    }
    if (!form.instrumental && !form.lyrics.trim()) {
      setErrorMsg('非纯音乐模式请填写歌词，或勾选「纯音乐模式」');
      return;
    }
    if (!form.instrumental && form.voiceSource === 'temp' && !form.tempAudio?.assetId) {
      setErrorMsg('临时参考音色模式下请先上传 3–15s 人声音频');
      return;
    }
    setSubmitting(true);
    setErrorMsg('');
    try {
      const seedNum = form.seed.trim() !== '' ? Number(form.seed.trim()) : undefined;
      const pickedVoice = voices.find((v) => v.id === form.voiceId);
      const useCustomVoice = !form.instrumental && form.voiceSource !== 'auto';
      await api.post('/api/v1/music/generate', {
        title: form.title.trim() || '未命名原创音乐',
        style: form.style.trim(),
        lyrics: form.instrumental ? '[Instrumental]' : form.lyrics,
        instrumental: form.instrumental,
        duration_sec: form.durationSec,
        seed: Number.isFinite(seedNum) ? seedNum : undefined,
        cot: form.cot,
        output_format: form.outputFormat,
        voice_source: useCustomVoice ? form.voiceSource : undefined,
        voice_id: useCustomVoice && form.voiceSource !== 'temp' ? form.voiceId : undefined,
        voice_name: useCustomVoice ? (form.voiceSource === 'temp' ? form.tempAudio?.filename : pickedVoice?.name) : undefined,
        temp_audio_asset_id: useCustomVoice && form.voiceSource === 'temp' ? form.tempAudio?.assetId : undefined,
      });
      revokeBlobUrl(form.tempAudio?.previewUrl);
      setForm({ ...INITIAL_FORM });
      flashNotice('音乐任务已提交至 YuE2-3B 异步队列');
      await loadTasks();
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '提交音乐生成任务失败');
    } finally {
      setSubmitting(false);
    }
  };

  const handleCancel = async (task: TaskRecord) => {
    const id = task.id || task.task_id;
    if (!id) return;
    try {
      await api.post(`/api/v1/tasks/${encodeURIComponent(id)}/cancel`);
    } finally {
      void loadTasks(true);
    }
  };

  const handleRetry = async (task: TaskRecord, mode: 'resume' | 'restart' = 'resume') => {
    const id = task.id || task.task_id;
    if (!id) return;
    try {
      await api.post(`/api/v1/tasks/${encodeURIComponent(id)}/retry`, { mode });
    } finally {
      void loadTasks(true);
    }
  };

  const handleDelete = async (task: TaskRecord) => {
    const id = task.id || task.task_id;
    if (!id) return;
    await api.delete(`/api/v1/tasks/${encodeURIComponent(id)}?delete_asset=1`);
    setTasks((prev) => prev.filter((x) => (x.id || x.task_id) !== id));
    flashNotice('已删除该音乐创作记录');
  };

  const handleReuse = async (task: TaskRecord) => {
    const id = task.id || task.task_id;
    let snap: Record<string, unknown> = (task.params_snapshot || {}) as Record<string, unknown>;
    if (id) {
      try {
        const res = await api.get<Record<string, unknown>>(`/api/v1/tasks/${encodeURIComponent(id)}/reuse`);
        if (res && typeof res === 'object') snap = { ...snap, ...res };
      } catch {
        // 回退使用本地参数快照
      }
    }
    const reusedVoiceId = typeof snap.voice_id === 'string' ? snap.voice_id : '';
    const rawVoiceSource = typeof snap.voice_source === 'string' ? snap.voice_source : '';
    const nextVoiceSource: MusicComposeForm['voiceSource'] =
      rawVoiceSource === 'shared' || rawVoiceSource === 'system' || rawVoiceSource === 'temp'
        ? rawVoiceSource
        : reusedVoiceId
          ? (findVoiceCategory(voices, reusedVoiceId) ?? 'shared')
          : 'auto';
    setForm((prev) => ({
      ...prev,
      title: typeof snap.title === 'string' ? snap.title : task.title || prev.title,
      style: typeof snap.style === 'string' ? snap.style : prev.style,
      lyrics: typeof snap.lyrics === 'string' ? snap.lyrics : prev.lyrics,
      instrumental: snap.instrumental !== undefined ? Boolean(snap.instrumental) : prev.instrumental,
      durationSec: typeof snap.duration_sec === 'number' ? snap.duration_sec : prev.durationSec,
      seed: snap.seed !== undefined && snap.seed !== null ? String(snap.seed) : prev.seed,
      voiceSource: nextVoiceSource,
      voiceId: reusedVoiceId || prev.voiceId,
    }));
    setActiveTab('compose');
    flashNotice('已一键回填该作品的曲风、歌词与随机种子');
  };

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="09 · AI MUSIC STUDIO"
        title="音乐创作"
        subtitle="基于 YuE2-3B 与 SheetSage2 的专业 AI 编曲与扒谱工作台：曲风整理零改词、结构化歌词编排、30s–5m 异步队列与实时波形试听。"
        badge={
          notice ? (
            <span className="rounded-full bg-[var(--status-ok-soft)] px-2.5 py-0.5 text-[11px] font-medium text-[var(--status-ok)]">
              {notice}
            </span>
          ) : undefined
        }
      />

      <div role="tablist" aria-label="音乐创作子功能" className="flex flex-wrap items-center gap-2 border-b border-[var(--border-subtle)] pb-3">
        {MUSIC_TABS.map((tab) => {
          const Icon = tab.icon;
          const selected = activeTab === tab.id;
          return (
            <button
              key={tab.id}
              type="button"
              role="tab"
              aria-selected={selected}
              onClick={() => switchTab(tab.id)}
              className={`inline-flex items-center gap-1.5 rounded-lg border px-3.5 py-1.5 text-xs font-medium transition-colors ${
                selected
                  ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                  : 'border-transparent bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:border-[var(--border-subtle)] hover:text-[var(--text-primary)]'
              }`}
            >
              <Icon className="h-3.5 w-3.5" />
              <span>{tab.label}</span>
            </button>
          );
        })}
      </div>

      {activeTab === 'compose' && (
        <SplitScrollGrid breakpoint="lg" gap="5">
          <SplitScrollPane className="lg:col-span-6">
            <ComposePanel
              form={form}
              voices={voices}
              polishing={polishing}
              submitting={submitting}
              errorMsg={errorMsg}
              onChange={(patch) => setForm((prev) => ({ ...prev, ...patch }))}
              onPolishStyle={() => void handlePolishStyle()}
              onSubmit={(ev) => void handleSubmit(ev)}
            />
          </SplitScrollPane>
          <SplitScrollPane className="lg:col-span-6">
            <MusicTaskQueue
              tasks={tasks}
              loading={loadingTasks}
              sseConnected={sseConnected}
              onRefresh={() => void loadTasks()}
              onCancel={handleCancel}
              onRetry={handleRetry}
              onReuse={handleReuse}
              onDelete={handleDelete}
            />
          </SplitScrollPane>
        </SplitScrollGrid>
      )}

      {activeTab === 'transcribe' && <TranscribeTab />}
      {activeTab === 'backend-status' && <BackendStatusTab />}

      <PolishStyleModal
        open={Boolean(polishResult)}
        result={polishResult}
        onClose={() => setPolishResult(null)}
        onConfirm={(polishedStyle) => {
          setForm((prev) => ({ ...prev, style: polishedStyle }));
          setPolishResult(null);
          flashNotice('已确认回填整理后的曲风（原歌词保持不变）');
        }}
      />
    </div>
  );
};

export default MusicStudioPage;
