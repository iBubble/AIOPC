import React, { useMemo, useState } from 'react';
import { RefreshCw } from 'lucide-react';
import { TaskProgressCard } from '@/components/common/TaskProgressCard';
import { api } from '@/lib/api';
import type { MentionOption, TaskRecord } from '@/types/api';
import { ASPECT_RATIOS, IMAGE_CHANNELS } from './constants';
import { GalleryPreviewModal } from './GalleryPreviewModal';
import { extractMentions, taskToGalleryItems } from './helpers';
import { SmartImageComposer } from './SmartImageComposer';
import { SmartImageGallery } from './SmartImageGallery';
import type { GeneratedImageItem, LoraItem, SmartImageParams } from './types';

interface SmartImageTabProps {
  params: SmartImageParams;
  loras: LoraItem[];
  mentionOptions: MentionOption[];
  tasks: TaskRecord[];
  onParamsChange: (patch: Partial<SmartImageParams>) => void;
  onRefreshTasks: () => void;
  onTaskCreated: (task: TaskRecord) => void;
  onDeleteTask: (taskId: string) => Promise<void>;
}

/** 智能图片生成主标签：实时渲染队列 + 作品画廊网格 + 底部多功能创作坞 */
export const SmartImageTab: React.FC<SmartImageTabProps> = ({
  params,
  loras,
  mentionOptions,
  tasks,
  onParamsChange,
  onRefreshTasks,
  onTaskCreated,
  onDeleteTask,
}) => {
  const [submitting, setSubmitting] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [previewItem, setPreviewItem] = useState<GeneratedImageItem | null>(null);

  const activeTasks = useMemo(
    () => tasks.filter((t) => ['queued', 'running', 'segmented', 'failed'].includes(t.status)),
    [tasks],
  );
  const galleryItems = useMemo(
    () => tasks.filter((t) => t.status === 'completed').flatMap(taskToGalleryItems),
    [tasks],
  );

  const handleSubmit = async () => {
    if (!params.prompt.trim()) return;
    setSubmitting(true);
    setErrorMsg(null);
    try {
      const ratioMeta = ASPECT_RATIOS.find((r) => r.id === params.aspectRatio);
      const channelMeta = IMAGE_CHANNELS.find((c) => c.id === params.channel);
      const isExternalChannel = ['image_std', 'image_26', 'image_async'].includes(params.channel);
      const isEdit = !isExternalChannel && (params.refImages.length > 0 || channelMeta?.mode === 'edit');
      const backendChannel = params.channel === 'z_image_turbo' ? 'srvor_local' : params.channel;
      const refIds = params.refImages.map((r) => r.assetId).filter(Boolean);
      const payload = {
        prompt: params.prompt.trim(),
        negative_prompt: params.negativePrompt || undefined,
        channel: backendChannel,
        model: channelMeta?.engineTag,
        aspect_ratio: params.aspectRatio,
        size: ratioMeta?.size ?? '1024x1024',
        n: params.count,
        lora_id: params.loraId || undefined,
        lora_name: params.loraId || undefined,
        lora_scale: params.loraId ? params.loraScale : undefined,
        reference_asset_ids: refIds,
        mentions: extractMentions(params.prompt),
      };
      const endpoint = isEdit ? '/api/v1/images/edit' : '/api/v1/images/generate';
      const res = await api.post<{ task?: TaskRecord; task_id?: string; id?: string }>(endpoint, payload);
      const created: TaskRecord = res.task ?? {
        id: res.task_id || res.id || `tsk_img_${Date.now()}`,
        module: 'image',
        title: params.prompt.slice(0, 36),
        status: 'queued',
        progress: 5,
        stage: isEdit ? 'Qwen 多图编辑排队中' : 'Z-Image 文生图排队中',
        params_snapshot: payload,
        created_at: new Date().toISOString(),
      };
      onTaskCreated(created);
      onRefreshTasks();
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '提交生图任务失败，请检查通道配置');
    } finally {
      setSubmitting(false);
    }
  };

  const handleReuseItem = (item: GeneratedImageItem) => {
    onParamsChange({
      prompt: item.prompt,
      channel: item.channel,
      aspectRatio: item.aspectRatio,
      loraId: item.loraId ?? '',
      loraScale: item.loraScale ?? 0.85,
    });
  };

  const handleReuseTask = async (task: TaskRecord) => {
    try {
      const snap = await api.get<Record<string, unknown>>(`/api/v1/tasks/${encodeURIComponent(task.id)}/reuse`);
      onParamsChange({
        prompt: String(snap.prompt ?? ''),
        channel: (snap.channel as SmartImageParams['channel']) || params.channel,
        aspectRatio: (snap.aspect_ratio as SmartImageParams['aspectRatio']) || params.aspectRatio,
        loraId: typeof snap.lora_id === 'string' ? snap.lora_id : '',
        loraScale: typeof snap.lora_scale === 'number' ? snap.lora_scale : 0.85,
      });
    } catch {
      const snap = (task.params_snapshot ?? {}) as Record<string, unknown>;
      if (snap.prompt) onParamsChange({ prompt: String(snap.prompt) });
    }
  };

  return (
    <div className="flex min-h-[calc(100vh-13.5rem)] flex-col justify-between gap-5">
      <div className="space-y-5">
        {activeTasks.length > 0 && (
        <section className="space-y-2.5">
          <div className="flex items-center justify-between">
            <h2 className="text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)]">
              实时渲染队列 ({activeTasks.length})
            </h2>
            <button
              type="button"
              onClick={onRefreshTasks}
              className="inline-flex items-center gap-1 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
            >
              <RefreshCw className="h-3.5 w-3.5" />
              <span>刷新</span>
            </button>
          </div>
          <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
            {activeTasks.slice(0, 6).map((task) => (
              <TaskProgressCard
                key={task.id || task.task_id}
                task={task}
                onCancel={async (t) => {
                  try {
                    await api.post(`/api/v1/tasks/${encodeURIComponent(t.id || t.task_id || '')}/cancel`);
                  } finally {
                    onRefreshTasks();
                  }
                }}
                onRetry={async (t) => {
                  try {
                    await api.post(`/api/v1/tasks/${encodeURIComponent(t.id || t.task_id || '')}/retry`);
                  } finally {
                    onRefreshTasks();
                  }
                }}
                onReuse={handleReuseTask}
                onDelete={async (t) => {
                  const id = t.id || t.task_id || '';
                  if (!id) return;
                  await onDeleteTask(id);
                }}
              />
            ))}
          </div>
        </section>
      )}

        <SmartImageGallery
          items={galleryItems}
          onPreview={setPreviewItem}
          onReuse={handleReuseItem}
          onDelete={async (item) => {
            if (!item.taskId) return;
            await onDeleteTask(item.taskId);
            if (previewItem?.taskId === item.taskId) setPreviewItem(null);
          }}
        />
      </div>

      <SmartImageComposer
        params={params}
        loras={loras}
        mentionOptions={mentionOptions}
        submitting={submitting}
        errorMsg={errorMsg}
        onChange={onParamsChange}
        onSubmit={handleSubmit}
      />

      <GalleryPreviewModal
        item={previewItem}
        items={galleryItems}
        onSelectItem={setPreviewItem}
        onClose={() => setPreviewItem(null)}
        onReuse={handleReuseItem}
        onDelete={async (item) => {
          if (!item.taskId) return;
          await onDeleteTask(item.taskId);
          setPreviewItem(null);
        }}
      />
    </div>
  );
};
