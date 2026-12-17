import React, { useEffect, useState } from 'react';
import { ExternalLink, Grid3X3, ListTree, PersonStanding, Wand2 } from 'lucide-react';
import { useNavigate } from 'react-router-dom';
import { api } from '@/lib/api';
import type { MentionOption, TaskRecord } from '@/types/api';
import { AiWriteDrawer } from './AiWriteDrawer';
import { H3_STEP_PRESETS } from './constants';
import { GridStoryboardDrawer } from './GridStoryboardDrawer';
import { SmartVideoForm } from './SmartVideoForm';
import { SmartVideoQueue } from './SmartVideoQueue';
import type { LongWriteSegment, SmartVideoFormState } from './types';

interface SmartVideoTabProps {
  tasks: TaskRecord[];
  mentionOptions: MentionOption[];
  incomingPrompt?: { prompt: string; modality?: string; loraId?: string; loraScale?: number; seq: number } | null;
  onRefreshTasks: () => void;
  onTaskCreated: (task: TaskRecord) => void;
  onDeleteTask: (task: TaskRecord) => Promise<void>;
  onSendLongToDirector: (segments: LongWriteSegment[], title: string) => void;
}

/** 智能视频生成标签页：4 大快捷抽屉/跳转 + 参数配置台 + 实时任务播放器 */
export const SmartVideoTab: React.FC<SmartVideoTabProps> = ({
  tasks,
  mentionOptions,
  incomingPrompt,
  onRefreshTasks,
  onTaskCreated,
  onDeleteTask,
  onSendLongToDirector,
}) => {
  const navigate = useNavigate();
  const [aiDrawer, setAiDrawer] = useState<'single' | 'long' | null>(null);
  const [gridOpen, setGridOpen] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const [form, setForm] = useState<SmartVideoFormState>({
    mode: 't2va',
    engine: 'minimax_h3_local',
    externalModel: '',
    stepPreset: 'std_28',
    loraId: '',
    loraScale: 1.0,
    aspectRatio: '16:9',
    duration: 6,
    fps: 24,
    generateSound: true,
    prompt: '',
    firstFrame: null,
    lastFrame: null,
    refImages: [],
  });

  useEffect(() => {
    if (!incomingPrompt?.prompt) return;
    setForm((prev) => ({
      ...prev,
      prompt: incomingPrompt.prompt,
      mode: incomingPrompt.modality === 'i2v' ? 'fl2va' : prev.mode,
      stepPreset: incomingPrompt.modality === 'i2v' ? 'turbo_4' : prev.stepPreset,
      loraId: incomingPrompt.loraId || prev.loraId,
      loraScale: incomingPrompt.loraScale ?? prev.loraScale,
    }));
  }, [incomingPrompt]);

  const handleSubmit = async () => {
    if (!form.prompt.trim()) return;
    setSubmitting(true);
    setErrorMsg(null);
    try {
      const rawPreset = H3_STEP_PRESETS.find((p) => p.id === form.stepPreset) ?? H3_STEP_PRESETS[2];
      const preset = rawPreset.supportedModes.includes(form.mode) ? rawPreset : H3_STEP_PRESETS[2];
      const inputAssetIds =
        form.mode === 'fl2va'
          ? [form.firstFrame?.assetId, form.lastFrame?.assetId].filter(Boolean)
          : form.mode === 'ref2va'
            ? form.refImages.map((i) => i.assetId).filter(Boolean)
            : [];
      const payload = {
        task: form.mode,
        mode: form.mode,
        channel: form.engine === 'external_video_api' ? 'video_api' : 'srvor_local',
        model: form.engine === 'external_video_api' ? form.externalModel || undefined : 'MiniMax-H3',
        prompt: form.prompt.trim(),
        aspect_ratio: form.aspectRatio,
        duration: form.duration,
        duration_sec: form.duration,
        fps: form.fps,
        generate_sound: form.generateSound,
        num_inference_steps: preset.steps,
        turbo_mode: preset.turboMode || undefined,
        sampler_mode: preset.turboMode ? undefined : 'euler',
        lora_id: form.loraId || undefined,
        lora_scale: form.loraId ? form.loraScale : undefined,
        reference_asset_ids: inputAssetIds,
      };
      const res = await api.post<{ task?: TaskRecord; task_id?: string }>('/api/v1/videos/generate', payload);
      onTaskCreated(
        res.task ?? {
          id: res.task_id || `tsk_vid_${Date.now()}`,
          module: 'video',
          title: form.prompt.slice(0, 36),
          status: 'queued',
          progress: 5,
          stage: 'MiniMax-H3 视频任务排队中',
          params_snapshot: payload,
          created_at: new Date().toISOString(),
        },
      );
      onRefreshTasks();
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '提交视频生成任务失败');
    } finally {
      setSubmitting(false);
    }
  };

  const handleReuseTask = (task: TaskRecord) => {
    const snap = (task.params_snapshot ?? {}) as Record<string, unknown>;
    setForm((prev) => ({
      ...prev,
      prompt: String(snap.prompt ?? prev.prompt),
      mode: (snap.mode as SmartVideoFormState['mode']) || prev.mode,
      aspectRatio: (snap.aspect_ratio as SmartVideoFormState['aspectRatio']) || prev.aspectRatio,
      duration: Number(snap.duration ?? prev.duration) || prev.duration,
      fps: Number(snap.fps ?? prev.fps) || prev.fps,
    }));
  };

  return (
    <div className="space-y-5">
      {/* 4 大快捷工具条 */}
      <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2 xl:grid-cols-4">
        <button
          type="button"
          onClick={() => setAiDrawer('single')}
          className="studio-card flex items-center gap-3 rounded-xl px-3.5 py-3 text-left transition-colors hover:border-[var(--accent)]"
        >
          <Wand2 className="h-4 w-4 shrink-0 text-[var(--accent)]" />
          <div className="min-w-0">
            <div className="text-xs font-semibold text-[var(--text-primary)]">单段 AI 写作</div>
            <div className="truncate text-[11px] text-[var(--text-muted)]">一键扩写运镜与音效提示词</div>
          </div>
        </button>
        <button
          type="button"
          onClick={() => setAiDrawer('long')}
          className="studio-card flex items-center gap-3 rounded-xl px-3.5 py-3 text-left transition-colors hover:border-[var(--accent)]"
        >
          <ListTree className="h-4 w-4 shrink-0 text-[var(--accent)]" />
          <div className="min-w-0">
            <div className="text-xs font-semibold text-[var(--text-primary)]">长视频 1–3 段拆解</div>
            <div className="truncate text-[11px] text-[var(--text-muted)]">10s/20s/30s 拆段送入导演台</div>
          </div>
        </button>
        <button
          type="button"
          onClick={() => setGridOpen(true)}
          className="studio-card flex items-center gap-3 rounded-xl px-3.5 py-3 text-left transition-colors hover:border-[var(--accent)]"
        >
          <Grid3X3 className="h-4 w-4 shrink-0 text-[var(--accent)]" />
          <div className="min-w-0">
            <div className="text-xs font-semibold text-[var(--text-primary)]">宫格分镜拆格器</div>
            <div className="truncate text-[11px] text-[var(--text-muted)]">6/9/18/25 宫格选镜硬切合成</div>
          </div>
        </button>
        <div className="studio-card flex items-center justify-between gap-2 rounded-xl px-3.5 py-2.5">
          <div className="flex min-w-0 items-center gap-2.5">
            <PersonStanding className="h-4 w-4 shrink-0 text-[var(--accent)]" />
            <div className="min-w-0">
              <div className="text-xs font-semibold text-[var(--text-primary)]">白模动作复刻</div>
              <div className="mt-0.5 flex items-center gap-2 text-[11px]">
                <button type="button" onClick={() => navigate('/video-replica')} className="inline-flex items-center gap-0.5 text-[var(--accent)] hover:underline">
                  <span>视频复刻</span>
                  <ExternalLink className="h-2.5 w-2.5" />
                </button>
                <button
                  type="button"
                  onClick={() => navigate('/character-lib', { state: { tab: 'motion-templates' } })}
                  className="inline-flex items-center gap-0.5 text-[var(--text-secondary)] hover:text-[var(--accent)]"
                >
                  <span>动作库</span>
                  <ExternalLink className="h-2.5 w-2.5" />
                </button>
              </div>
            </div>
          </div>
        </div>
      </div>

      <div className="grid grid-cols-1 gap-6 xl:grid-cols-12">
        <div className="xl:col-span-6">
          <SmartVideoForm
            form={form}
            mentionOptions={mentionOptions}
            submitting={submitting}
            errorMsg={errorMsg}
            onChange={(patch) => setForm((p) => ({ ...p, ...patch }))}
            onSubmit={() => void handleSubmit()}
          />
        </div>
        <div className="xl:col-span-6">
          <SmartVideoQueue tasks={tasks} onRefresh={onRefreshTasks} onReuseTask={handleReuseTask} onDeleteTask={onDeleteTask} />
        </div>
      </div>

      <AiWriteDrawer
        mode={aiDrawer}
        onClose={() => setAiDrawer(null)}
        onApplySingle={(prompt) => setForm((p) => ({ ...p, prompt }))}
        onSendLongToDirector={onSendLongToDirector}
      />
      <GridStoryboardDrawer open={gridOpen} onClose={() => setGridOpen(false)} onTaskCreated={onTaskCreated} />
    </div>
  );
};
