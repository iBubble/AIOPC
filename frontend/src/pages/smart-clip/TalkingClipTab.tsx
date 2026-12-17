import React, { useCallback, useEffect, useRef, useState } from 'react';
import { Download, ExternalLink, FolderOpen, Image as ImageIcon, Loader2, Mic, RefreshCw, Sparkles, Trash2, Upload, Video } from 'lucide-react';
import { useActiveTaskPolling, useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api, getAuthToken } from '@/lib/api';
import { subscribeWorkspaceEvents } from '@/lib/sse';
import { uploadFileChunked } from '@/lib/uploader';
import { AssetLibraryPicker } from '@/components/common/AssetLibraryPicker';
import { TaskProgressCard } from '@/components/common/TaskProgressCard';
import type { PaginatedData, TaskProgressEvent, TaskRecord } from '@/types/api';
import type { TalkingTemplate } from './types';

function resolveClipOutputUrl(task: TaskRecord): string {
  const res = (task.result_payload ?? {}) as Record<string, unknown>;
  const direct = task.output_url || (typeof res.output_url === 'string' ? res.output_url : '');
  if (direct) return direct;
  const assetId = task.output_asset_id || (typeof res.output_asset_id === 'string' ? res.output_asset_id : '');
  return assetId ? `/api/v1/assets/${encodeURIComponent(assetId)}/download?inline=1` : '';
}

async function downloadClipVideo(url: string, filename: string): Promise<void> {
  const token = getAuthToken();
  const headers = new Headers();
  if (token) headers.set('Authorization', `Bearer ${token}`);
  const resp = await fetch(url, { headers });
  if (!resp.ok) throw new Error(`下载失败（HTTP ${resp.status}）`);
  const blob = await resp.blob();
  const href = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = href;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  window.setTimeout(() => URL.revokeObjectURL(href), 2000);
}

interface TalkingClipTabProps {
  templates: TalkingTemplate[];
  selectedTemplateId: string;
  onSelectTemplate: (id: string) => void;
  onRendered?: () => void;
  onGoFinished?: () => void;
}

export const TalkingClipTab: React.FC<TalkingClipTabProps> = ({
  templates,
  selectedTemplateId,
  onSelectTemplate,
  onRendered,
  onGoFinished,
}) => {
  const videoRef = useRef<HTMLInputElement | null>(null);
  const avatarRef = useRef<HTMLInputElement | null>(null);
  const audioRef = useRef<HTMLInputElement | null>(null);

  const [sourceKind, setSourceKind] = useState<'video' | 'image_audio'>('video');
  const [inputChannel, setInputChannel] = useState<'upload' | 'library'>('upload');
  const [videoAsset, setVideoAsset] = useState<{ id: string; name: string } | null>(null);
  const [avatarAsset, setAvatarAsset] = useState<{ id: string; name: string } | null>(null);
  const [audioAsset, setAudioAsset] = useState<{ id: string; name: string } | null>(null);
  const [title, setTitle] = useState('OPC工作站 · 3 分钟搭建全自动口播流水线');
  const [eyebrow, setEyebrow] = useState('深度实战拆解');
  const [stages, setStages] = useState('01素材,02包装,03成片,04分发');
  const [pointsText, setPointsText] = useState('核心痛点：手工加花字耗时\n方案：数据驱动动效引擎\n成果：导出剪映草稿二次精修');
  const [enableRmbg, setEnableRmbg] = useState(true);
  const [aspectRatio, setAspectRatio] = useState('16:9');
  const [uploading, setUploading] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [loadingTasks, setLoadingTasks] = useState(false);
  const [tasks, setTasks] = useState<TaskRecord[]>([]);
  const [confirmDeleteTaskId, setConfirmDeleteTaskId] = useState<string | null>(null);
  const [deletingTaskId, setDeletingTaskId] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const activeTpl = templates.find((t) => t.id === selectedTemplateId) ?? templates[0];

  const loadTasks = useCallback(async (silent = false) => {
    if (!silent) setLoadingTasks(true);
    try {
      const res = await api.get<PaginatedData<TaskRecord> | TaskRecord[]>('/api/v1/tasks', {
        query: { module: 'clip', page_size: 25 },
      });
      const list = Array.isArray(res) ? res : res?.items ?? [];
      const talking = list.filter(
        (t) =>
          t.sub_mode === 'talking_render' ||
          (t.title ?? '').includes('口播') ||
          (t.params_snapshot && 'template_id' in t.params_snapshot),
      );
      setTasks(talking.length > 0 ? talking : list);
    } catch {
      // 保留本地已提交任务列表
    } finally {
      if (!silent) setLoadingTasks(false);
    }
  }, []);

  useEffect(() => {
    void loadTasks();
  }, [loadTasks]);

  useAuthRefresh(() => void loadTasks());
  useActiveTaskPolling(tasks, () => loadTasks(true), { intervalMs: 2000 });

  useEffect(() => {
    const sse = subscribeWorkspaceEvents(
      (eventName, raw) => {
        if (!eventName.startsWith('task.') || !raw || typeof raw !== 'object') return;
        const ev = raw as TaskProgressEvent & { output_url?: string; result_payload?: Record<string, unknown> };
        if (ev.module && ev.module !== 'clip' && ev.module !== 'smart_clip') return;
        let matched = false;
        setTasks((prev) => {
          const idx = prev.findIndex((t) => (t.id || t.task_id) === ev.task_id);
          if (idx < 0) return prev;
          matched = true;
          const next = [...prev];
          next[idx] = {
            ...next[idx],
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
          if (eventName === 'task.completed') onRendered?.();
        }
      },
      { onOpen: () => void loadTasks(true) },
    );
    return () => sse.close();
  }, [loadTasks, onRendered]);

  const handleUpload = async (file: File | undefined, slot: 'video' | 'avatar' | 'audio') => {
    if (!file) return;
    setUploading(slot);
    setNotice(null);
    try {
      const res = await uploadFileChunked({ file, category: `talking_${slot}` });
      const info = { id: res.id, name: res.filename || file.name };
      if (slot === 'video') setVideoAsset(info);
      if (slot === 'avatar') setAvatarAsset(info);
      if (slot === 'audio') setAudioAsset(info);
    } catch (err) {
      setNotice(`上传${slot === 'video' ? '视频' : slot === 'avatar' ? '人像图' : '音频'}失败：${err instanceof Error ? err.message : '请检查登录后重试'}`);
    } finally {
      setUploading(null);
    }
  };

  const handleRender = async () => {
    setSubmitting(true);
    setNotice(null);
    const payload = {
      source_kind: sourceKind,
      video_asset_id: sourceKind === 'video' ? videoAsset?.id : undefined,
      image_asset_id: sourceKind === 'image_audio' ? avatarAsset?.id : undefined,
      audio_asset_id: sourceKind === 'image_audio' ? audioAsset?.id : undefined,
      template_id: activeTpl?.id || selectedTemplateId,
      aspect_ratio: aspectRatio,
      enable_rmbg: enableRmbg,
      title: title.trim(),
      eyebrow: eyebrow.trim(),
      stages: stages.split(/[,，]/).map((s) => s.trim()).filter(Boolean),
      points: pointsText.split('\n').map((s) => s.trim()).filter(Boolean),
    };
    try {
      const res = await api.post<TaskRecord & { task_id?: string }>('/api/v1/clips/talking-render', payload);
      const taskId = res.id || res.task_id || `tsk_${Date.now()}`;
      const task: TaskRecord = {
        id: taskId,
        task_id: taskId,
        module: 'clip',
        sub_mode: 'talking_render',
        title: `${activeTpl?.name || '口播模板'} · ${title.slice(0, 24)}`,
        status: res.status || 'queued',
        progress: res.progress ?? 10,
        stage: res.stage || '动效合成渲染中',
        message: res.message || '正在调用 Media Worker 合成 H.264+AAC 成片与干净母版',
        created_at: new Date().toISOString(),
      };
      setTasks((prev) => [task, ...prev.filter((t) => (t.id || t.task_id) !== taskId)]);
      onRendered?.();
      void loadTasks(true);
    } catch (err) {
      setNotice(err instanceof Error ? err.message : '提交口播模板渲染失败，请确认已上传视频或人物图+音频');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="grid grid-cols-1 gap-5 lg:grid-cols-12">
      <div className="space-y-5 lg:col-span-7">
        <div className="studio-card rounded-2xl p-5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h2 className="text-sm font-semibold text-[var(--text-primary)]">1. 素材输入方式</h2>
            <div className="flex flex-wrap items-center gap-2">
              <div className="inline-flex rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-0.5 text-xs">
                <button type="button" onClick={() => setSourceKind('video')} className={`rounded-md px-3 py-1 font-medium ${sourceKind === 'video' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'}`}>
                  口播原视频
                </button>
                <button type="button" onClick={() => setSourceKind('image_audio')} className={`rounded-md px-3 py-1 font-medium ${sourceKind === 'image_audio' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'}`}>
                  人物图 + 配音音频
                </button>
              </div>
              <div className="inline-flex rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-input)] p-0.5 text-[11px]">
                <button
                  type="button"
                  onClick={() => setInputChannel('upload')}
                  className={`rounded-md px-2.5 py-1 font-medium ${inputChannel === 'upload' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'}`}
                >
                  本地上传
                </button>
                <button
                  type="button"
                  onClick={() => setInputChannel('library')}
                  className={`inline-flex items-center gap-1 rounded-md px-2.5 py-1 font-medium ${inputChannel === 'library' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'}`}
                >
                  <FolderOpen className="h-3 w-3" />素材库选取
                </button>
              </div>
            </div>
          </div>

          {sourceKind === 'video' ? (
            inputChannel === 'upload' ? (
              <button type="button" onClick={() => videoRef.current?.click()} className="mt-4 flex w-full flex-col items-center rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-input)] py-6 text-center hover:border-[var(--accent)]">
                {uploading === 'video' ? <Loader2 className="h-6 w-6 animate-spin text-[var(--accent)]" /> : <Video className="h-6 w-6 text-[var(--accent)]" />}
                <span className="mt-2 text-xs font-medium text-[var(--text-primary)]">{videoAsset ? `已选视频：${videoAsset.name}` : '上传口播原视频（支持 MP4 / MOV）'}</span>
                <span className="mt-1 text-[11px] text-[var(--text-muted)]">自动抽音识别双行字幕并叠加所选口播包装模板</span>
              </button>
            ) : (
              <div className="mt-4">
                <AssetLibraryPicker
                  category="video"
                  selectedId={videoAsset?.id ?? null}
                  onSelect={(asset) => setVideoAsset({ id: asset.id, name: asset.filename || asset.id })}
                  gridClassName="grid-cols-2 sm:grid-cols-3"
                  maxHeightClass="max-h-60"
                  emptyText="素材库暂无视频，请切回本地上传"
                />
              </div>
            )
          ) : inputChannel === 'upload' ? (
            <div className="mt-4 grid grid-cols-1 gap-3 sm:grid-cols-2">
              <button type="button" onClick={() => avatarRef.current?.click()} className="flex flex-col items-center rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-input)] py-5 text-center hover:border-[var(--accent)]">
                {uploading === 'avatar' ? <Loader2 className="h-5 w-5 animate-spin text-[var(--accent)]" /> : <ImageIcon className="h-5 w-5 text-[var(--accent)]" />}
                <span className="mt-2 text-xs font-medium text-[var(--text-primary)]">{avatarAsset ? avatarAsset.name : '上传主播高清人像图'}</span>
                <span className="mt-0.5 text-[11px] text-[var(--text-muted)]">支持 PNG / JPG，RMBG 抠图压字更立体</span>
              </button>
              <button type="button" onClick={() => audioRef.current?.click()} className="flex flex-col items-center rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-input)] py-5 text-center hover:border-[var(--accent)]">
                {uploading === 'audio' ? <Loader2 className="h-5 w-5 animate-spin text-[var(--accent)]" /> : <Mic className="h-5 w-5 text-[var(--status-ok)]" />}
                <span className="mt-2 text-xs font-medium text-[var(--text-primary)]">{audioAsset ? audioAsset.name : '上传口播配音音频'}</span>
                <span className="mt-0.5 text-[11px] text-[var(--text-muted)]">WAV / MP3 / M4A，自动生成时间戳字幕</span>
              </button>
            </div>
          ) : (
            <div className="mt-4 space-y-3">
              <div>
                <div className="mb-1.5 text-xs font-medium text-[var(--text-secondary)]">
                  主播高清人像图（{avatarAsset ? `已选：${avatarAsset.name}` : '未选'}）
                </div>
                <AssetLibraryPicker
                  category="image"
                  selectedId={avatarAsset?.id ?? null}
                  onSelect={(asset) => setAvatarAsset({ id: asset.id, name: asset.filename || asset.id })}
                  gridClassName="grid-cols-2 sm:grid-cols-4"
                  maxHeightClass="max-h-48"
                  emptyText="素材库暂无图片，请先上传"
                />
              </div>
              <div>
                <div className="mb-1.5 text-xs font-medium text-[var(--text-secondary)]">
                  口播配音音频（{audioAsset ? `已选：${audioAsset.name}` : '未选'}）
                </div>
                <AssetLibraryPicker
                  category="audio"
                  selectedId={audioAsset?.id ?? null}
                  onSelect={(asset) => setAudioAsset({ id: asset.id, name: asset.filename || asset.id })}
                  gridClassName="grid-cols-2 sm:grid-cols-3"
                  maxHeightClass="max-h-44"
                  emptyText="素材库暂无音频，请先上传"
                />
              </div>
            </div>
          )}
          <input ref={videoRef} type="file" accept="video/*" className="hidden" onChange={(e) => void handleUpload(e.target.files?.[0], 'video')} />
          <input ref={avatarRef} type="file" accept="image/*" className="hidden" onChange={(e) => void handleUpload(e.target.files?.[0], 'avatar')} />
          <input ref={audioRef} type="file" accept="audio/*" className="hidden" onChange={(e) => void handleUpload(e.target.files?.[0], 'audio')} />
        </div>

        <div className="studio-card space-y-3.5 rounded-2xl p-5">
          <h2 className="text-sm font-semibold text-[var(--text-primary)]">2. 口播模板与动效文案配置</h2>
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <label className="space-y-1 text-xs">
              <span className="font-medium text-[var(--text-secondary)]">口播动效模板</span>
              <select value={activeTpl?.id || ''} onChange={(e) => onSelectTemplate(e.target.value)} className="studio-input w-full rounded-xl px-3 py-2 text-xs">
                {templates.map((t) => <option key={t.id} value={t.id}>{t.name}（{t.aspect_ratio}）</option>)}
              </select>
            </label>
            <label className="space-y-1 text-xs">
              <span className="font-medium text-[var(--text-secondary)]">输出画幅</span>
              <select value={aspectRatio} onChange={(e) => setAspectRatio(e.target.value)} className="studio-input w-full rounded-xl px-3 py-2 text-xs">
                <option value="16:9">16:9 横屏（B站 / 公众号 / YouTube）</option>
                <option value="9:16">9:16 竖屏（抖音 / 视频号 / 小红书）</option>
                <option value="1:1">1:1 方形</option>
              </select>
            </label>
          </div>
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <label className="space-y-1 text-xs">
              <span className="flex items-center justify-between font-medium text-[var(--text-secondary)]">
                <span>开场主标题（≤24 字）</span>
                <span className={`font-mono text-[10px] ${Array.from(title.trim()).length > 24 ? 'text-[var(--status-err)]' : 'text-[var(--text-muted)]'}`}>
                  {Array.from(title.trim()).length}/24
                </span>
              </span>
              <input value={title} maxLength={24} onChange={(e) => setTitle(e.target.value)} className="studio-input w-full rounded-xl px-3 py-2 text-xs" />
            </label>
            <label className="space-y-1 text-xs">
              <span className="font-medium text-[var(--text-secondary)]">顶部眉标 / 阶段胶囊（逗号分隔）</span>
              <input value={stages} onChange={(e) => setStages(e.target.value)} className="studio-input w-full rounded-xl px-3 py-2 text-xs" />
            </label>
          </div>
          <label className="block space-y-1 text-xs">
            <span className="font-medium text-[var(--text-secondary)]">浮卡要点清单（每行一张卡片）</span>
            <textarea rows={3} value={pointsText} onChange={(e) => setPointsText(e.target.value)} className="studio-input w-full rounded-xl px-3 py-2 text-xs leading-relaxed" />
          </label>
          <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl bg-[var(--bg-elevated)] px-3.5 py-2.5 text-xs">
            <label className="inline-flex items-center gap-2 text-[var(--text-primary)]">
              <input type="checkbox" checked={enableRmbg} onChange={(e) => setEnableRmbg(e.target.checked)} className="accent-[var(--accent)]" />
              <span>启用 RMBG 人像前景遮罩（开场大字穿梭人物肩后）</span>
            </label>
            <input value={eyebrow} onChange={(e) => setEyebrow(e.target.value)} placeholder="眉标短词" className="studio-input w-32 rounded-lg px-2 py-1 text-xs" />
          </div>
          {notice && <p className="rounded-lg bg-[var(--status-warn-soft)] px-3 py-2 text-xs text-[var(--status-warn)]">{notice}</p>}
          <button type="button" disabled={submitting} onClick={() => void handleRender()} className="inline-flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--accent)] px-4 py-2.5 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-60">
            {submitting ? <Loader2 className="h-4 w-4 animate-spin" /> : <Sparkles className="h-4 w-4" />}
            <span>{submitting ? '正在提交口播模板渲染...' : '一键套用模板渲染（同步产出干净母版 + SRT）'}</span>
          </button>
        </div>
      </div>

      <aside className="space-y-4 lg:col-span-5">
        <div className="studio-card rounded-2xl p-5">
          <div className="flex items-center justify-between">
            <h3 className="text-sm font-semibold text-[var(--text-primary)]">当前模板：{activeTpl?.name}</h3>
            <span className="rounded-md bg-[var(--accent-soft)] px-2 py-0.5 font-mono text-[11px] text-[var(--accent)]">{activeTpl?.aspect_ratio}</span>
          </div>
          <p className="mt-1.5 text-xs leading-relaxed text-[var(--text-secondary)]">{activeTpl?.description}</p>
          <div className="mt-3 flex items-center gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-[11px] text-[var(--text-muted)]">
            <Upload className="h-3.5 w-3.5 shrink-0 text-[var(--accent)]" />
            <span>渲染完成后自动归档至「成品中心」与「素材库」，支持一键导出剪映草稿。</span>
          </div>
        </div>
        <div className="space-y-3">
          <div className="flex items-center justify-between">
            <h3 className="text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)]">
              口播实时渲染队列 ({tasks.length})
            </h3>
            <button
              type="button"
              onClick={() => void loadTasks()}
              className="inline-flex items-center gap-1 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
            >
              <RefreshCw className={`h-3.5 w-3.5 ${loadingTasks ? 'animate-spin' : ''}`} />
              <span>刷新</span>
            </button>
          </div>
          {tasks.length === 0 ? (
            <div className="studio-card rounded-2xl p-6 text-center text-xs text-[var(--text-muted)]">暂无口播渲染任务，配置左侧参数后点击一键渲染。</div>
          ) : (
            tasks.map((t) => {
              const taskId = t.id || t.task_id || '';
              const videoUrl = t.status === 'completed' ? resolveClipOutputUrl(t) : '';
              return (
                <div key={taskId} className="space-y-2">
                  <TaskProgressCard
                    task={t}
                    onCancel={async (task) => {
                      const id = task.id || task.task_id;
                      if (!id) return;
                      try {
                        await api.post(`/api/v1/tasks/${encodeURIComponent(id)}/cancel`);
                      } finally {
                        void loadTasks(true);
                      }
                    }}
                    onRetry={async (task) => {
                      const id = task.id || task.task_id;
                      if (!id) return;
                      try {
                        await api.post(`/api/v1/tasks/${encodeURIComponent(id)}/retry`);
                      } finally {
                        void loadTasks(true);
                      }
                    }}
                  />
                  <div className="flex items-center justify-end gap-1.5">
                    {confirmDeleteTaskId === taskId ? (
                      <>
                        <button
                          type="button"
                          disabled={deletingTaskId === taskId}
                          onClick={async () => {
                            if (!taskId) return;
                            setDeletingTaskId(taskId);
                            try {
                              await api.delete(`/api/v1/tasks/${encodeURIComponent(taskId)}?delete_asset=1`);
                              setTasks((prev) => prev.filter((item) => (item.id || item.task_id) !== taskId));
                            } catch (err) {
                              setNotice(err instanceof Error ? err.message : '删除口播任务失败');
                            } finally {
                              setDeletingTaskId(null);
                              setConfirmDeleteTaskId(null);
                            }
                          }}
                          className="rounded-md bg-[var(--status-err)] px-2 py-0.5 text-[11px] font-semibold text-[var(--accent-fg)] disabled:opacity-50"
                        >
                          {deletingTaskId === taskId ? '删除中...' : '确认删除'}
                        </button>
                        <button
                          type="button"
                          onClick={() => setConfirmDeleteTaskId(null)}
                          className="rounded-md border border-[var(--border-subtle)] px-2 py-0.5 text-[11px] text-[var(--text-secondary)]"
                        >
                          取消
                        </button>
                      </>
                    ) : (
                      <button
                        type="button"
                        onClick={() => setConfirmDeleteTaskId(taskId)}
                        className="inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-[11px] text-[var(--text-muted)] hover:text-[var(--status-err)]"
                      >
                        <Trash2 className="h-3 w-3" />
                        <span>删除任务</span>
                      </button>
                    )}
                  </div>
                  {videoUrl && (
                    <div className="studio-card space-y-2.5 rounded-xl p-3">
                      <video
                        src={videoUrl}
                        controls
                        playsInline
                        preload="metadata"
                        className="max-h-64 w-full rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-input)] object-contain"
                      />
                      <div className="flex flex-wrap items-center justify-end gap-2">
                        <button
                          type="button"
                          onClick={() =>
                            void downloadClipVideo(videoUrl, `${(t.title || t.id).replace(/[^\u4e00-\u9fa5\w-]+/g, '_')}.mp4`).catch(
                              () => window.open(videoUrl, '_blank', 'noopener,noreferrer'),
                            )
                          }
                          className="inline-flex items-center gap-1 rounded-lg bg-[var(--accent)] px-3 py-1.5 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
                        >
                          <Download className="h-3.5 w-3.5" />
                          <span>下载 MP4 成片</span>
                        </button>
                        {onGoFinished && (
                          <button
                            type="button"
                            onClick={onGoFinished}
                            className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--accent)]"
                          >
                            <ExternalLink className="h-3.5 w-3.5" />
                            <span>前往成品中心</span>
                          </button>
                        )}
                      </div>
                    </div>
                  )}
                </div>
              );
            })
          )}
        </div>
      </aside>
    </div>
  );
};
