import React, { useCallback, useEffect, useState } from 'react';
import { PageHeader } from '@/components/common/PageHeader';
import { SplitScrollGrid, SplitScrollPane } from '@/components/common/SplitScrollLayout';
import { useActiveTaskPolling, useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import { mergeTaskTimingFromEvent } from '@/lib/generationTiming';
import { revokeBlobUrl } from '@/lib/mediaUrl';
import { subscribeWorkspaceEvents } from '@/lib/sse';
import { uploadFileChunked, uploadFileDirect } from '@/lib/uploader';
import type { TaskProgressEvent, TaskRecord } from '@/types/api';
import { Product360Form } from './Product360Form';
import { Product360Queue } from './Product360Queue';
import type { Product360FormState } from './types';

function unwrapTasks(res: unknown): TaskRecord[] {
  if (Array.isArray(res)) return res as TaskRecord[];
  if (res && typeof res === 'object') {
    const obj = res as Record<string, unknown>;
    if (Array.isArray(obj.items)) return obj.items as TaskRecord[];
    if (Array.isArray(obj.tasks)) return obj.tasks as TaskRecord[];
  }
  return [];
}

const INITIAL_PRODUCT360_FORM: Product360FormState = {
  assetId: '',
  previewUrl: '',
  filename: '',
  naturalWidth: 0,
  naturalHeight: 0,
  subjectDesc: '',
  lighting: 'studio_white',
  steps: 8,
  resolution: '768x768',
  direction: 'clockwise',
  speed: 'medium',
};

/** 05 360度商品展示双栏专业工作台 */
const Product360Page: React.FC = () => {
  const [tasks, setTasks] = useState<TaskRecord[]>([]);
  const [loadingTasks, setLoadingTasks] = useState(false);
  const [uploading, setUploading] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const [form, setForm] = useState<Product360FormState>({ ...INITIAL_PRODUCT360_FORM });

  const fetchTasks = useCallback(async (silent = false) => {
    if (!silent) setLoadingTasks(true);
    try {
      const res = await api.get<unknown>('/api/v1/product-360/tasks');
      setTasks(unwrapTasks(res));
    } catch {
      // 保留当前本地乐观队列
    } finally {
      if (!silent) setLoadingTasks(false);
    }
  }, []);

  useEffect(() => {
    void fetchTasks();
  }, [fetchTasks]);

  useAuthRefresh(() => void fetchTasks());
  useActiveTaskPolling(tasks, () => fetchTasks(true), { intervalMs: 2000 });

  useEffect(() => {
    const client = subscribeWorkspaceEvents(
      (eventName, raw) => {
        if (!eventName.startsWith('task.') || !raw || typeof raw !== 'object') return;
        const ev = raw as TaskProgressEvent;
        if (ev.module && ev.module !== 'orbit_360' && ev.module !== 'product_360') return;
        let matched = false;
        setTasks((prev) => {
          const exists = prev.some((t) => t.id === ev.task_id || t.task_id === ev.task_id);
          matched = exists;
          if (!exists) return prev;
          return prev.map((t) =>
            t.id === ev.task_id || t.task_id === ev.task_id
              ? {
                  ...t,
                  ...mergeTaskTimingFromEvent(t, ev),
                  status: ev.status,
                  progress: ev.progress,
                  stage: ev.stage,
                  message: ev.message,
                  error_message: ev.error_message ?? t.error_message,
                  output_asset_id: ev.output_asset_id || t.output_asset_id,
                  output_url: ev.output_url || t.output_url,
                  result_payload: ev.result_payload || t.result_payload,
                  updated_at: ev.updated_at || t.updated_at,
                }
              : t,
          );
        });
        if (!matched || eventName === 'task.completed' || eventName === 'task.failed' || eventName === 'task.cancelled') {
          void fetchTasks(true);
        }
      },
      { onOpen: () => void fetchTasks(true) },
    );
    return () => client.close();
  }, [fetchTasks]);

  const handleUploadFile = async (file: File) => {
    setErrorMsg(null);
    const localUrl = URL.createObjectURL(file);
    setForm((p) => ({ ...p, previewUrl: localUrl, filename: file.name }));

    const img = new window.Image();
    img.onload = () => setForm((p) => ({ ...p, naturalWidth: img.naturalWidth, naturalHeight: img.naturalHeight }));
    img.src = localUrl;

    setUploading(true);
    try {
      const asset =
        file.size > 10 * 1024 * 1024
          ? await uploadFileChunked({ file, category: 'product_360' })
          : await uploadFileDirect(file, 'product_360');
      setForm((p) => ({ ...p, assetId: asset.id, previewUrl: asset.url || p.previewUrl }));
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '商品图上传失败');
    } finally {
      setUploading(false);
    }
  };

  const handleSubmit = async () => {
    if (!form.assetId && !form.previewUrl) return;
    setSubmitting(true);
    setErrorMsg(null);
    try {
      const outputSize = form.resolution === '768x768' ? 768 : 512;
      const durationSec = form.speed === 'slow' ? 8 : form.speed === 'fast' ? 5 : 6;
      const payload = {
        asset_id: form.assetId || undefined,
        product_name: form.subjectDesc.trim() || form.filename || '360° 商业展品',
        subject_desc: form.subjectDesc.trim(),
        lighting: form.lighting,
        steps: form.steps,
        duration_sec: durationSec,
        output_size: outputSize,
        resolution: form.resolution,
        direction: form.direction,
        speed: form.speed,
      };
      const res = await api.post<{ task?: TaskRecord; task_id?: string }>('/api/v1/product-360/generate', payload);
      const created: TaskRecord = res.task ?? {
        id: res.task_id || `tsk_360_${Date.now()}`,
        module: 'orbit_360',
        title: form.subjectDesc.slice(0, 32) || form.filename || '360° 商品环绕展示',
        status: 'queued',
        progress: 5,
        stage: `正在执行正方形补白与 ${form.steps} 步环绕渲染`,
        params_snapshot: payload,
        created_at: new Date().toISOString(),
      };
      setTasks((prev) => [created, ...prev.filter((t) => t.id !== created.id)]);
      revokeBlobUrl(form.previewUrl);
      setForm({ ...INITIAL_PRODUCT360_FORM });
      setErrorMsg(null);
      void fetchTasks();
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '提交 360° 环绕任务失败');
    } finally {
      setSubmitting(false);
    }
  };

  const handleReuse = (task: TaskRecord) => {
    const snap = (task.params_snapshot ?? {}) as Record<string, unknown>;
    const sizeNum = Number(snap.output_size);
    const derivedRes: Product360FormState['resolution'] =
      sizeNum === 512 ? '512x512' : sizeNum === 768 ? '768x768' : (snap.resolution as Product360FormState['resolution']) || form.resolution;
    setForm((prev) => ({
      ...prev,
      subjectDesc: String(snap.subject_desc ?? snap.product_name ?? snap.prompt ?? prev.subjectDesc),
      lighting: (snap.lighting as Product360FormState['lighting']) || prev.lighting,
      steps: ([4, 8, 28].includes(Number(snap.steps ?? snap.num_inference_steps))
        ? Number(snap.steps ?? snap.num_inference_steps)
        : prev.steps) as Product360FormState['steps'],
      resolution: derivedRes,
      direction: (snap.direction as Product360FormState['direction']) || prev.direction,
      speed: (snap.speed as Product360FormState['speed']) || prev.speed,
    }));
  };

  const handleDelete = async (task: TaskRecord) => {
    const id = task.id || task.task_id;
    if (!id) return;
    await api.delete(`/api/v1/tasks/${encodeURIComponent(id)}?delete_asset=1`);
    setTasks((prev) => prev.filter((x) => (x.id || x.task_id) !== id));
  };

  return (
    <div className="mx-auto max-w-[1440px] max-xl:pb-10">
      <PageHeader
        eyebrow="05 · 360° PRODUCT SHOWCASE"
        title="360度商品展示"
        subtitle="上传单张商品图，自动完成透明底白底补白与居中安全区构图，支持 4/8/28 步档位与循环静音 MP4 环绕展示。"
      />

      <SplitScrollGrid breakpoint="xl" gap="6">
        <SplitScrollPane className="xl:col-span-5">
          <Product360Form
            form={form}
            uploading={uploading}
            submitting={submitting}
            errorMsg={errorMsg}
            onUploadFile={(f) => void handleUploadFile(f)}
            onSelectAsset={(asset) => {
              setErrorMsg(null);
              const url = asset.url || asset.thumbnail_url || `/api/v1/assets/${encodeURIComponent(asset.id)}/download?inline=1`;
              setForm((p) => ({
                ...p,
                assetId: asset.id,
                previewUrl: url,
                filename: asset.filename || asset.id,
                naturalWidth: asset.width ?? 0,
                naturalHeight: asset.height ?? 0,
              }));
            }}
            onChange={(patch) => setForm((p) => ({ ...p, ...patch }))}
            onSubmit={() => void handleSubmit()}
          />
        </SplitScrollPane>
        <SplitScrollPane className="xl:col-span-7">
          <Product360Queue
            tasks={tasks}
            loading={loadingTasks}
            onRefresh={() => void fetchTasks()}
            onReuse={handleReuse}
            onDelete={handleDelete}
          />
        </SplitScrollPane>
      </SplitScrollGrid>
    </div>
  );
};

export default Product360Page;
