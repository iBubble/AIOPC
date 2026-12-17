import React, { useCallback, useEffect, useState } from 'react';
import { Image as ImageIcon, ShoppingBag } from 'lucide-react';
import { useLocation } from 'react-router-dom';
import { PageHeader } from '@/components/common/PageHeader';
import { useActiveTaskPolling, useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import { subscribeWorkspaceEvents } from '@/lib/sse';
import type { MentionOption, TaskProgressEvent, TaskRecord } from '@/types/api';
import { FALLBACK_LORAS } from './constants';
import { EcommerceTab } from './EcommerceTab';
import { unwrapList } from './helpers';
import { SmartImageTab } from './SmartImageTab';
import type { CharacterBrief, ImageGenTab, IncomingRefAsset, LoraItem, SmartImageParams } from './types';

/** 03 图片生成与电商制图主工作台 */
const ImageGenPage: React.FC = () => {
  const location = useLocation();
  const [activeTab, setActiveTab] = useState<ImageGenTab>('smart-image');
  const [loras, setLoras] = useState<LoraItem[]>(FALLBACK_LORAS);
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

  // 接收角色资源库「用于图片生成」及 18 提示词库大师提示词带参跳转
  useEffect(() => {
    const queryTab = new URLSearchParams(location.search).get('tab');
    if (queryTab === 'ecommerce' || queryTab === 'smart-image') setActiveTab(queryTab);
    const state = location.state as {
      refAsset?: IncomingRefAsset;
      tab?: ImageGenTab;
      masterPrompt?: { prompt_zh?: string; prompt_en?: string; recommended_lora?: string; modality?: string };
    } | null;
    if (!state) return;
    if (state.tab === 'ecommerce' || state.tab === 'smart-image') setActiveTab(state.tab);
    if (state.masterPrompt) {
      const mp = state.masterPrompt;
      setActiveTab('smart-image');
      setParams((prev) => ({
        ...prev,
        prompt: mp.prompt_zh || mp.prompt_en || prev.prompt,
        channel: mp.modality === 'i2i' ? 'qwen_image_edit' : prev.channel,
        loraId: typeof mp.recommended_lora === 'string' && mp.recommended_lora ? mp.recommended_lora : prev.loraId,
      }));
    }
    if (state.refAsset) {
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
  }, [location.search, location.state]);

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
        const list = unwrapList<LoraItem>(res);
        if (list.length > 0) setLoras(list);
      })
      .catch(() => undefined);

    api
      .get<unknown>('/api/v1/characters', { query: { page_size: 60 } })
      .then((res) => {
        const chars = unwrapList<CharacterBrief>(res);
        if (chars.length > 0) {
          setMentionOptions(
            chars.map((c) => ({
              id: c.id,
              type: 'character',
              label: c.name,
              subtitle: [c.kind, c.category, c.view_angle].filter(Boolean).join(' · '),
              thumbnail_url: c.image_url || c.image_path,
            })),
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

  return (
    <div className="mx-auto max-w-[1440px] pb-10">
      <PageHeader
        eyebrow="03 · IMAGE & E-COMMERCE STUDIO"
        title="图片生成与电商制图"
        subtitle="Z-Image-Turbo 极速文生图、Qwen-Edit 多图一致性编辑与 19 实测 LoRA，以及 8 大平台电商套图一键自动化流水线。"
        actions={
          <div className="inline-flex rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-1 shadow-[var(--shadow-card)]">
            <button
              type="button"
              onClick={() => setActiveTab('smart-image')}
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
              onClick={() => setActiveTab('ecommerce')}
              className={`inline-flex items-center gap-1.5 rounded-lg px-3.5 py-1.5 text-xs font-semibold transition-colors ${
                activeTab === 'ecommerce'
                  ? 'bg-[var(--accent)] text-[var(--accent-fg)]'
                  : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
              }`}
            >
              <ShoppingBag className="h-3.5 w-3.5" />
              <span>电商制图</span>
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
          onParamsChange={(patch) => setParams((p) => ({ ...p, ...patch }))}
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
