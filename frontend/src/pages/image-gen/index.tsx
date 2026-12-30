import React, { useCallback, useEffect, useState } from 'react';
import { Grid3X3, Image as ImageIcon, ShoppingBag } from 'lucide-react';
import { useLocation, useSearchParams } from 'react-router-dom';
import { PageHeader } from '@/components/common/PageHeader';
import { useActiveTaskPolling, useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import { subscribeWorkspaceEvents } from '@/lib/sse';
import type { MentionOption, TaskProgressEvent, TaskRecord } from '@/types/api';
import { FALLBACK_LORAS } from './constants';
import { EcommerceTab } from './EcommerceTab';
import { GridStoryboardTab } from './GridStoryboardTab';
import type { GridStoryboardIncomingSeed } from './gridStoryboardTypes';
import { unwrapList } from './helpers';
import { SmartImageTab } from './SmartImageTab';
import type { CharacterBrief, ImageGenTab, IncomingRefAsset, LoraItem, SmartImageParams } from './types';

type ImageStudioTab = ImageGenTab | 'grid-storyboard';

const filterValidImageLoras = (list: LoraItem[]): LoraItem[] =>
  list.filter((l) => l.engine !== 'MiniMax-H3-Image' && (l.target === 't2i' || l.target === 'i2i'));

/** 03 图片生成与电商制图主工作台 */
const ImageGenPage: React.FC = () => {
  const location = useLocation();
  const [searchParams, setSearchParams] = useSearchParams();
  const [activeTab, setActiveTab] = useState<ImageStudioTab>(() => {
    const q = searchParams.get('tab');
    return q === 'ecommerce' || q === 'grid-storyboard' ? q : 'smart-image';
  });
  const [gridSeed, setGridSeed] = useState<GridStoryboardIncomingSeed | null>(null);
  const switchTab = (tab: ImageStudioTab) => {
    setActiveTab(tab);
    setSearchParams({ tab }, { replace: true });
  };
  const [loras, setLoras] = useState<LoraItem[]>(() => filterValidImageLoras(FALLBACK_LORAS));
  const [mentionOptions, setMentionOptions] = useState<MentionOption[]>([]);
  const [tasks, setTasks] = useState<TaskRecord[]>([]);
  const [ecomRefresh, setEcomRefresh] = useState(0);

  const [params, setParams] = useState<SmartImageParams>({
    prompt: '',
    negativePrompt: '',
    channel: 'z_image_turbo',
    aspectRatio: '3:4',
    count: 1,
    loraId: '',
    loraScale: 0.85,
    refImages: [],
  });

  // 接收角色资源库「用于图片生成」、07 导演分镜跳转「宫格分镜图」及 18 提示词库大师提示词带参跳转，并双向同步 ?tab=
  useEffect(() => {
    const queryTab = searchParams.get('tab');
    if (queryTab === 'ecommerce' || queryTab === 'smart-image' || queryTab === 'grid-storyboard') setActiveTab(queryTab);
    const state = location.state as {
      refAsset?: IncomingRefAsset;
      tab?: ImageStudioTab;
      gridStoryboardSeed?: GridStoryboardIncomingSeed;
      masterPrompt?: {
        prompt_zh?: string;
        prompt_en?: string;
        recommended_lora?: string | { name?: string; scale?: number };
        modality?: string;
      };
    } | null;

    let mp = state?.masterPrompt;
    if (!mp) {
      try {
        const cached = window.sessionStorage.getItem('opc-selected-prompt');
        if (cached) {
          const parsed = JSON.parse(cached) as { modality?: string; prompt_zh?: string; prompt_en?: string; recommended_lora?: string | { name?: string; scale?: number } };
          if (parsed && (!parsed.modality || parsed.modality === 't2i' || parsed.modality === 'i2i')) {
            mp = parsed;
            window.sessionStorage.removeItem('opc-selected-prompt');
          }
        }
      } catch {
        // 忽略存储异常
      }
    } else {
      try {
        window.sessionStorage.removeItem('opc-selected-prompt');
      } catch {
        // 忽略
      }
    }

    if (state?.tab === 'ecommerce' || state?.tab === 'smart-image' || state?.tab === 'grid-storyboard') setActiveTab(state.tab);
    if (state?.gridStoryboardSeed) {
      setActiveTab('grid-storyboard');
      setGridSeed({ ...state.gridStoryboardSeed });
      return;
    }
    if (mp) {
      const loraObj = typeof mp.recommended_lora === 'object' && mp.recommended_lora ? mp.recommended_lora : null;
      const loraName = typeof mp.recommended_lora === 'string' ? mp.recommended_lora : loraObj?.name || '';
      const loraScale = typeof loraObj?.scale === 'number' ? loraObj.scale : undefined;
      setActiveTab('smart-image');
      setParams((prev) => ({
        ...prev,
        prompt: mp?.prompt_zh || mp?.prompt_en || prev.prompt,
        channel: mp?.modality === 'i2i' ? 'qwen_image_edit' : prev.channel,
        loraId: loraName || prev.loraId,
        loraScale: loraScale ?? prev.loraScale,
      }));
    }
    if (state?.refAsset) {
      const ref = state.refAsset;
      const token = `@[${ref.type === 'asset' ? 'asset' : 'character'}:${ref.id}|${ref.name}] `;
      setActiveTab('smart-image');
      setParams((prev) => ({
        ...prev,
        channel: ref.imageUrl ? 'qwen_image_edit' : prev.channel,
        prompt: prev.prompt.includes(ref.id) ? prev.prompt : `${token}${ref.prompt ?? ''}`.trim(),
        refImages:
          ref.imageUrl && !prev.refImages.some((r) => r.assetId === ref.id)
            ? [
                ...prev.refImages.slice(0, 8),
                { id: `chr_${ref.id}`, assetId: ref.id, name: ref.name, previewUrl: ref.imageUrl, source: 'character' },
              ]
            : prev.refImages,
      }));
    }
  }, [searchParams, location.state]);

  const fetchTasks = useCallback(async () => {
    try {
      const res = await api.get<unknown>('/api/v1/tasks', { query: { module: 'image', page_size: 40 } });
      setTasks(unwrapList<TaskRecord>(res));
    } catch {
      // 保留本地乐观任务列表
    }
  }, []);

  const loadCatalogAndTasks = useCallback(() => {
    void fetchTasks();
    api
      .get<unknown>('/api/v1/images/loras')
      .then((res) => {
        const list = filterValidImageLoras(unwrapList<LoraItem>(res));
        if (list.length > 0) setLoras(list);
      })
      .catch(() => undefined);

    api
      .get<unknown>('/api/v1/characters', { query: { page_size: 60 } })
      .then((res) => {
        const chars = unwrapList<CharacterBrief>(res);
        if (chars.length > 0) {
          setMentionOptions(
            chars.map((c) => {
              const rawThumb = (c.image_url || c.image_path || '').trim();
              const normalizedThumb = rawThumb
                ? /^(https?:\/\/|data:|blob:|\/)/i.test(rawThumb)
                  ? rawThumb
                  : `/${rawThumb}`
                : undefined;
              return {
                id: c.id,
                type: 'character',
                label: c.name,
                subtitle: [c.kind, c.category, c.view_angle].filter(Boolean).join(' · '),
                thumbnail_url: normalizedThumb,
              };
            }),
          );
        }
      })
      .catch(() => undefined);
  }, [fetchTasks]);

  useEffect(() => {
    loadCatalogAndTasks();
  }, [loadCatalogAndTasks]);

  // 登录后立即同步本页全部生图任务、LoRA、角色引用与电商项目
  useAuthRefresh(() => {
    loadCatalogAndTasks();
    setEcomRefresh((n) => n + 1);
  });

  // 只要存在排队/渲染中的活跃生图任务，每 2 秒自动静默轮询兜底
  useActiveTaskPolling(tasks, fetchTasks, { intervalMs: 2000 });

  useEffect(() => {
    const client = subscribeWorkspaceEvents(
      (eventName, raw) => {
        if (!eventName.startsWith('task.') || !raw || typeof raw !== 'object') return;
        const ev = raw as TaskProgressEvent;
        if (ev.module === 'ecommerce') {
          setEcomRefresh((n) => n + 1);
          return;
        }
        if (ev.module && ev.module !== 'image') return;
        let matched = false;
        setTasks((prev) => {
          const exists = prev.some((t) => t.id === ev.task_id || t.task_id === ev.task_id);
          matched = exists;
          if (!exists) return prev;
          return prev.map((t) =>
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
          );
        });
        if (!matched || eventName === 'task.completed' || eventName === 'task.failed' || eventName === 'task.cancelled') {
          void fetchTasks();
        }
      },
      { onOpen: () => void fetchTasks() },
    );
    return () => client.close();
  }, [fetchTasks]);

  const handleParamsChange = useCallback((patch: Partial<SmartImageParams>) => {
    setParams((p) => ({ ...p, ...patch }));
  }, []);

  return (
    <div className={`mx-auto max-w-[1440px] ${activeTab === 'smart-image' ? 'pb-0' : 'pb-10'}`}>
      <PageHeader
        eyebrow="03 · IMAGE & E-COMMERCE STUDIO"
        title="图片生成与电商制图"
        subtitle="Z-Image-Turbo 极速文生图、Qwen-Edit 多图一致性编辑与 19 实测 LoRA，以及 8 大平台电商套图一键自动化流水线。"
        actions={
          <div className="inline-flex rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-1 shadow-[var(--shadow-card)]">
            <button
              type="button"
              onClick={() => switchTab('smart-image')}
              className={`inline-flex items-center gap-1.5 rounded-lg px-3.5 py-1.5 text-xs font-semibold transition-colors ${
                activeTab === 'smart-image'
                  ? 'bg-[var(--accent)] text-[var(--accent-fg)]'
                  : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
              }`}
            >
              <ImageIcon className="h-3.5 w-3.5" />
              <span>智能图片</span>
            </button>
            <button
              type="button"
              onClick={() => switchTab('ecommerce')}
              className={`inline-flex items-center gap-1.5 rounded-lg px-3.5 py-1.5 text-xs font-semibold transition-colors ${
                activeTab === 'ecommerce'
                  ? 'bg-[var(--accent)] text-[var(--accent-fg)]'
                  : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
              }`}
            >
              <ShoppingBag className="h-3.5 w-3.5" />
              <span>电商制图</span>
            </button>
            <button
              type="button"
              onClick={() => switchTab('grid-storyboard')}
              className={`inline-flex items-center gap-1.5 rounded-lg px-3.5 py-1.5 text-xs font-semibold transition-colors ${
                activeTab === 'grid-storyboard'
                  ? 'bg-[var(--accent)] text-[var(--accent-fg)]'
                  : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
              }`}
            >
              <Grid3X3 className="h-3.5 w-3.5" />
              <span>宫格分镜图</span>
            </button>
          </div>
        }
      />

      {activeTab === 'smart-image' ? (
        <SmartImageTab
          params={params}
          loras={loras}
          mentionOptions={mentionOptions}
          tasks={tasks}
          onParamsChange={handleParamsChange}
          onRefreshTasks={() => void fetchTasks()}
          onTaskCreated={(t) => setTasks((prev) => [t, ...prev.filter((x) => x.id !== t.id)])}
          onDeleteTask={async (taskId) => {
            if (!taskId) return;
            await api.delete(`/api/v1/tasks/${encodeURIComponent(taskId)}?delete_asset=1`);
            setTasks((prev) => prev.filter((x) => (x.id || x.task_id) !== taskId));
          }}
          onDeleteImageItem={async (item) => {
            if (!item.taskId) return;
            const qs = new URLSearchParams({
              delete_asset: '1',
              asset_index: String(item.assetIndex),
            });
            if (item.assetId) {
              qs.set('asset_id', item.assetId);
            }
            const res = await api.delete<{
              task_deleted?: boolean;
              remaining_count?: number;
              output_asset_id?: string;
              output_url?: string;
              result_payload?: Record<string, unknown>;
            }>(`/api/v1/tasks/${encodeURIComponent(item.taskId)}?${qs.toString()}`);

            if (res?.task_deleted || res?.remaining_count === 0) {
              setTasks((prev) => prev.filter((x) => (x.id || x.task_id) !== item.taskId));
              return;
            }
            if (res?.result_payload) {
              setTasks((prev) =>
                prev.map((x) =>
                  (x.id || x.task_id) === item.taskId
                    ? {
                        ...x,
                        output_asset_id: res.output_asset_id ?? '',
                        output_url: res.output_url ?? '',
                        result_payload: res.result_payload,
                      }
                    : x,
                ),
              );
              return;
            }
            await fetchTasks();
          }}
        />
      ) : activeTab === 'grid-storyboard' ? (
        <GridStoryboardTab
          loras={loras}
          mentionOptions={mentionOptions}
          tasks={tasks}
          incomingSeed={gridSeed}
          onRefreshTasks={() => void fetchTasks()}
          onTaskCreated={(t) => setTasks((prev) => [t, ...prev.filter((x) => x.id !== t.id)])}
        />
      ) : (
        <EcommerceTab refreshSignal={ecomRefresh} />
      )}
    </div>
  );
};

export default ImageGenPage;
