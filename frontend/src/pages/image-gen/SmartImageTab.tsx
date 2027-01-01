import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { RefreshCw } from 'lucide-react';
import { ImageMaskCanvasModal } from '@/components/common/ImageMaskCanvasModal';
import { SplitScrollGrid, SplitScrollPane } from '@/components/common/SplitScrollLayout';
import { TaskProgressCard } from '@/components/common/TaskProgressCard';
import { api } from '@/lib/api';
import type { MentionOption, TaskRecord } from '@/types/api';
import { ASPECT_RATIOS, IMAGE_CHANNELS, INITIAL_SMART_IMAGE_PARAMS } from './constants';
import { GalleryPreviewModal } from './GalleryPreviewModal';
import {
  appendAssetAuthToken,
  buildRefSlotsFromIds,
  extractMentions,
  hydrateReuseSlotNames,
  isLoraCompatibleWithChannel,
  normalizeImageChannel,
  taskToGalleryItems,
} from './helpers';
import { SmartImageComposer } from './SmartImageComposer';
import { SmartImageGallery } from './SmartImageGallery';
import { revokeBlobUrl } from '@/lib/mediaUrl';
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
  onDeleteImageItem: (item: GeneratedImageItem) => Promise<void>;
}

/** 智能图片生成主标签：左参数面板 + 右作品画廊与队列（左右独立滚动互不影响） */
export const SmartImageTab: React.FC<SmartImageTabProps> = ({
  params,
  loras,
  mentionOptions,
  tasks,
  onParamsChange,
  onRefreshTasks,
  onTaskCreated,
  onDeleteTask,
  onDeleteImageItem,
}) => {
  const [submitting, setSubmitting] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [noticeMsg, setNoticeMsg] = useState<string | null>(null);
  const [previewItem, setPreviewItem] = useState<GeneratedImageItem | null>(null);
  const [maskTarget, setMaskTarget] = useState<{
    source: 'ref' | 'gallery';
    imageUrl: string;
    assetId?: string;
    slotIndex?: number;
    initialPrompt?: string;
    aspectRatio?: SmartImageParams['aspectRatio'];
    loraId?: string;
    loraScale?: number;
  } | null>(null);

  const applyParamsChange = useCallback(
    (patch: Partial<SmartImageParams>) => {
      const nextRefs = patch.refImages ?? params.refImages;
      let nextChannel = normalizeImageChannel(patch.channel ?? params.channel, params.channel);
      let autoSwitched = false;
      if (nextRefs.length > 0 && nextChannel === 'z_image_turbo') {
        nextChannel = 'qwen_image_edit';
        autoSwitched = true;
      }
      const candidateLoraId = patch.loraId !== undefined ? patch.loraId : params.loraId;
      let clearedLora = false;
      const finalPatch: Partial<SmartImageParams> = { ...patch };
      if (autoSwitched || patch.channel !== undefined) {
        finalPatch.channel = nextChannel;
      }
      if (candidateLoraId && !isLoraCompatibleWithChannel(candidateLoraId, loras, nextChannel)) {
        finalPatch.loraId = '';
        finalPatch.loraScale = 0.85;
        clearedLora = true;
      }
      if (autoSwitched && clearedLora) {
        setNoticeMsg('已自动切换至多图编辑通道并清理不兼容 LoRA');
        setErrorMsg(null);
      } else if (autoSwitched) {
        setNoticeMsg('已检测到参考图，自动切换至 Qwen-Edit-2511 多图编辑通道');
        setErrorMsg(null);
      } else if (clearedLora) {
        setNoticeMsg('已切换通道并自动清理不兼容 LoRA');
        setErrorMsg(null);
      }
      onParamsChange(finalPatch);
    },
    [loras, onParamsChange, params.channel, params.loraId, params.refImages],
  );

  // 兜底监听：无论通过上传、素材库还是外部跳转带入参考图或切通道，始终保证通道高亮与 LoRA 引擎兼容
  useEffect(() => {
    const needEditSwitch = params.refImages.length > 0 && params.channel === 'z_image_turbo';
    const targetChannel = needEditSwitch ? 'qwen_image_edit' : params.channel;
    const needClearLora = Boolean(params.loraId) && !isLoraCompatibleWithChannel(params.loraId, loras, targetChannel);
    if (!needEditSwitch && !needClearLora) return;
    const fixPatch: Partial<SmartImageParams> = {};
    if (needEditSwitch) fixPatch.channel = 'qwen_image_edit';
    if (needClearLora) {
      fixPatch.loraId = '';
      fixPatch.loraScale = 0.85;
    }
    if (needEditSwitch && needClearLora) {
      setNoticeMsg('已自动切换至多图编辑通道并清理不兼容 LoRA');
    } else if (needEditSwitch) {
      setNoticeMsg('已检测到参考图，自动切换至 Qwen-Edit-2511 多图编辑通道');
    } else {
      setNoticeMsg('已自动清理与当前通道不兼容的 LoRA');
    }
    setErrorMsg(null);
    onParamsChange(fixPatch);
  }, [loras, onParamsChange, params.channel, params.loraId, params.refImages.length]);

  const imageOnlyTasks = useMemo(
    () => tasks.filter((t) => t.sub_mode !== 'grid_storyboard'),
    [tasks],
  );
  const activeTasks = useMemo(
    () => imageOnlyTasks.filter((t) => ['queued', 'running', 'segmented', 'failed'].includes(t.status)),
    [imageOnlyTasks],
  );
  const galleryItems = useMemo(
    () => imageOnlyTasks.filter((t) => t.status === 'completed').flatMap(taskToGalleryItems),
    [imageOnlyTasks],
  );
  const activePreviewItem = useMemo(() => {
    if (!previewItem) return null;
    return galleryItems.find((g) => g.id === previewItem.id) ?? previewItem;
  }, [galleryItems, previewItem]);

  const handleSubmit = async () => {
    if (!params.prompt.trim()) return;
    setSubmitting(true);
    setErrorMsg(null);
    try {
      const effectiveChannel =
        params.refImages.length > 0 && params.channel === 'z_image_turbo' ? 'qwen_image_edit' : params.channel;
      const ratioMeta = ASPECT_RATIOS.find((r) => r.id === params.aspectRatio);
      const channelMeta = IMAGE_CHANNELS.find((c) => c.id === effectiveChannel);
      const isEdit = params.refImages.length > 0 || channelMeta?.mode === 'edit';
      const backendChannel = effectiveChannel === 'z_image_turbo' ? 'srvor_local' : effectiveChannel;
      const safeLoraId = isLoraCompatibleWithChannel(params.loraId, loras, effectiveChannel) ? params.loraId : '';
      const refIds = params.refImages.map((r) => r.assetId).filter(Boolean);
      const payload = {
        prompt: params.prompt.trim(),
        negative_prompt: params.negativePrompt || undefined,
        craft_item_ids: params.craftItemIds && params.craftItemIds.length > 0 ? params.craftItemIds : undefined,
        channel: backendChannel,
        model: channelMeta?.engineTag,
        aspect_ratio: params.aspectRatio,
        size: ratioMeta?.size ?? '1024x1024',
        n: params.count,
        lora_id: safeLoraId || undefined,
        lora_name: safeLoraId || undefined,
        lora_scale: safeLoraId ? params.loraScale : undefined,
        reference_asset_ids: refIds,
        reference_slots: params.refImages.map((r) => ({
          id: r.id,
          assetId: r.assetId,
          name: r.name,
          previewUrl: r.previewUrl,
        })),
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
      params.refImages.forEach((slot) => revokeBlobUrl(slot.previewUrl));
      setNoticeMsg(null);
      onParamsChange({ ...INITIAL_SMART_IMAGE_PARAMS, refImages: [] });
      onRefreshTasks();
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '提交生图任务失败，请检查通道配置');
    } finally {
      setSubmitting(false);
    }
  };

  const restoreFromSnapshot = (snap: Record<string, unknown>, fallback?: Partial<SmartImageParams>) => {
    const rawIds = Array.isArray(snap.reference_asset_ids)
      ? snap.reference_asset_ids.map((x) => String(x ?? '').trim()).filter(Boolean)
      : [];
    const savedSlots = Array.isArray(snap.reference_slots)
      ? (snap.reference_slots as Array<{ id?: string; assetId?: string; name?: string; previewUrl?: string }>)
      : undefined;
    const restoredRefs = buildRefSlotsFromIds(rawIds, mentionOptions, savedSlots);
    const rawCount = typeof snap.n === 'number' && snap.n > 0 ? Math.min(5, Math.round(snap.n)) : undefined;
    applyParamsChange({
      prompt: String(snap.prompt ?? fallback?.prompt ?? ''),
      negativePrompt: typeof snap.negative_prompt === 'string' ? snap.negative_prompt : fallback?.negativePrompt ?? '',
      channel: normalizeImageChannel(
        snap.channel,
        restoredRefs.length > 0 ? 'qwen_image_edit' : (fallback?.channel ?? 'z_image_turbo'),
      ),
      aspectRatio: (snap.aspect_ratio as SmartImageParams['aspectRatio']) || fallback?.aspectRatio || params.aspectRatio,
      count: rawCount ?? fallback?.count ?? params.count,
      loraId: typeof snap.lora_id === 'string' ? snap.lora_id : fallback?.loraId ?? '',
      loraScale: typeof snap.lora_scale === 'number' ? snap.lora_scale : fallback?.loraScale ?? 0.85,
      refImages: restoredRefs,
      craftItemIds: Array.isArray(snap.craft_item_ids)
        ? snap.craft_item_ids.map((x) => String(x ?? '').trim()).filter(Boolean)
        : fallback?.craftItemIds ?? [],
    });
    if (restoredRefs.length > 0) {
      void hydrateReuseSlotNames(restoredRefs, (hydrated) => onParamsChange({ refImages: hydrated }));
    }
    setNoticeMsg(
      restoredRefs.length > 0
        ? `已一键复用提示词、画幅模型参数与 ${restoredRefs.length} 张参考图`
        : '已一键复用提示词与画幅模型参数',
    );
  };

  const handleReuseItem = (item: GeneratedImageItem) => {
    const snap = (item.task?.params_snapshot ?? {}) as Record<string, unknown>;
    const refIds = item.referenceAssetIds?.length
      ? item.referenceAssetIds
      : Array.isArray(snap.reference_asset_ids)
        ? snap.reference_asset_ids.map((x) => String(x ?? '').trim()).filter(Boolean)
        : [];
    restoreFromSnapshot(
      {
        ...snap,
        prompt: item.prompt,
        negative_prompt: item.negativePrompt ?? snap.negative_prompt,
        channel: item.channel,
        aspect_ratio: item.aspectRatio,
        n: item.count ?? snap.n,
        lora_id: item.loraId ?? snap.lora_id,
        lora_scale: item.loraScale ?? snap.lora_scale,
        reference_asset_ids: refIds,
      },
      {
        prompt: item.prompt,
        channel: normalizeImageChannel(item.channel, 'z_image_turbo'),
        aspectRatio: item.aspectRatio,
        count: item.count ?? 1,
        loraId: item.loraId ?? '',
        loraScale: item.loraScale ?? 0.85,
      },
    );
  };

  const handleReuseTask = async (task: TaskRecord) => {
    try {
      const snap = await api.get<Record<string, unknown>>(`/api/v1/tasks/${encodeURIComponent(task.id)}/reuse`);
      restoreFromSnapshot(snap);
    } catch {
      const snap = (task.params_snapshot ?? {}) as Record<string, unknown>;
      if (snap.prompt || Array.isArray(snap.reference_asset_ids)) {
        restoreFromSnapshot(snap);
      }
    }
  };

  return (
    <SplitScrollGrid breakpoint="lg" gap="5">
      <SplitScrollPane className="lg:col-span-5">
        <SmartImageComposer
          params={params}
          loras={loras}
          mentionOptions={mentionOptions}
          submitting={submitting}
          errorMsg={errorMsg}
          noticeMsg={noticeMsg}
          onDismissNotice={() => setNoticeMsg(null)}
          onCraftNotice={(msg) => setNoticeMsg(msg)}
          onChange={applyParamsChange}
          onOpenMaskModal={(slot, idx) =>
            setMaskTarget({
              source: 'ref',
              imageUrl: slot.previewUrl,
              assetId: slot.assetId || undefined,
              slotIndex: idx,
              aspectRatio: params.aspectRatio,
              loraId: isLoraCompatibleWithChannel(params.loraId, loras, 'qwen_image_edit') ? params.loraId : undefined,
              loraScale: params.loraScale,
            })
          }
          onSubmit={handleSubmit}
        />
      </SplitScrollPane>

      <SplitScrollPane className="space-y-5 lg:col-span-7">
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
            <div className="grid grid-cols-1 gap-3 2xl:grid-cols-2">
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
                  onRetry={async (t, mode = 'resume') => {
                    try {
                      await api.post(`/api/v1/tasks/${encodeURIComponent(t.id || t.task_id || '')}/retry`, { mode });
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
            await onDeleteImageItem(item);
            if (previewItem?.id === item.id) setPreviewItem(null);
          }}
        />
      </SplitScrollPane>

      <GalleryPreviewModal
        item={activePreviewItem}
        items={galleryItems}
        onSelectItem={setPreviewItem}
        onClose={() => setPreviewItem(null)}
        onReuse={handleReuseItem}
        onMaskEdit={(item) =>
          setMaskTarget({
            source: 'gallery',
            imageUrl: item.url,
            assetId: item.assetId,
            aspectRatio: item.aspectRatio,
            loraId: isLoraCompatibleWithChannel(item.loraId || '', loras, 'qwen_image_edit') ? item.loraId : undefined,
            loraScale: item.loraScale,
          })
        }
        onDelete={async (item) => {
          if (!item.taskId) return;
          const curIdx = galleryItems.findIndex((g) => g.id === item.id);
          const remaining = galleryItems.filter((g) => g.id !== item.id);
          const nextPreview =
            remaining.length === 0
              ? null
              : remaining[Math.min(Math.max(curIdx, 0), remaining.length - 1)] ?? null;
          await onDeleteImageItem(item);
          setPreviewItem(nextPreview);
        }}
      />

      <ImageMaskCanvasModal
        open={maskTarget !== null}
        imageUrl={maskTarget?.imageUrl || ''}
        assetId={maskTarget?.assetId}
        title={maskTarget?.source === 'gallery' ? '作品局部遮罩涂抹重绘' : `参考图${(maskTarget?.slotIndex ?? 0) + 1} 局部遮罩重绘`}
        initialPrompt={maskTarget?.initialPrompt || ''}
        channel="qwen_image_edit"
        aspectRatio={maskTarget?.aspectRatio || params.aspectRatio}
        loraId={maskTarget?.loraId}
        loraScale={maskTarget?.loraScale}
        onClose={() => setMaskTarget(null)}
        onApplied={(res) => {
          if (maskTarget?.source === 'ref' && typeof maskTarget.slotIndex === 'number') {
            const targetIdx = maskTarget.slotIndex;
            const nextSlots = params.refImages.map((slot, i) =>
              i === targetIdx
                ? {
                    ...slot,
                    assetId: res.assetId || slot.assetId,
                    previewUrl: appendAssetAuthToken(res.imageUrl),
                    name: `${slot.name}（局部重绘）`,
                  }
                : slot,
            );
            applyParamsChange({ refImages: nextSlots });
            setNoticeMsg('已采用局部遮罩重绘结果并同步更新参考图');
          } else {
            setNoticeMsg('已完成局部遮罩重绘，成片已加入作品轨道');
          }
          onRefreshTasks();
        }}
      />
    </SplitScrollGrid>
  );
};
