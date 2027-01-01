import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import {
  ChevronDown,
  ChevronUp,
  Copy,
  Download,
  ExternalLink,
  FolderOpen,
  Image as ImageIcon,
  Loader2,
  Mic,
  RefreshCw,
  Sparkles,
  Video,
  X,
} from 'lucide-react';
import { useActiveTaskPolling, useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { api, getAuthToken } from '@/lib/api';
import { revokeBlobUrl } from '@/lib/mediaUrl';
import { subscribeWorkspaceEvents } from '@/lib/sse';
import { mergeTaskTimingFromEvent } from '@/lib/generationTiming';
import { uploadFileChunked } from '@/lib/uploader';
import { AssetLibraryPicker } from '@/components/common/AssetLibraryPicker';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { SplitScrollGrid, SplitScrollPane } from '@/components/common/SplitScrollLayout';
import { TaskProgressCard } from '@/components/common/TaskProgressCard';
import type { PaginatedData, TaskProgressEvent, TaskRecord } from '@/types/api';
import { TalkingTemplateShowcase } from './TemplateGalleryTab';
import {
  mergeTalkingCatalog,
  normalizeTalkingTemplateId,
  readStoredPreviewVariant,
  resolveAssetMediaUrl,
  saveStoredPreviewVariant,
  TALKING_FAMILY_LABELS,
} from './constants';
import type { TalkingPreviewVariant, TalkingRenderFormSnapshot, TalkingTemplate } from './types';

interface SelectedMediaAsset {
  id: string;
  name: string;
  previewUrl?: string;
  isBlob?: boolean;
}

function resolveClipOutputUrl(task: TaskRecord): string {
  const res = (task.result_payload ?? {}) as Record<string, unknown>;
  const rawUrl = task.output_url || (typeof res.output_url === 'string' ? res.output_url : '') || (typeof res.video_url === 'string' ? res.video_url : '');
  const assetId = task.output_asset_id || (typeof res.output_asset_id === 'string' ? res.output_asset_id : '');
  return resolveAssetMediaUrl(rawUrl, assetId);
}

function resolveSecondaryAssetUrl(task: TaskRecord, urlKey: string, idKey: string): string {
  const res = (task.result_payload ?? {}) as Record<string, unknown>;
  const rawUrl = typeof res[urlKey] === 'string' ? (res[urlKey] as string) : '';
  const assetId = typeof res[idKey] === 'string' ? (res[idKey] as string) : '';
  return resolveAssetMediaUrl(rawUrl, assetId);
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

function extractReuseSnapshot(task: TaskRecord): TalkingRenderFormSnapshot {
  const snap = (task.params_snapshot ?? {}) as Record<string, unknown>;
  const res = (task.result_payload ?? {}) as Record<string, unknown>;
  const videoId = typeof snap.video_asset_id === 'string' ? snap.video_asset_id : '';
  const imageId = typeof snap.image_asset_id === 'string' ? snap.image_asset_id : '';
  const audioId = typeof snap.audio_asset_id === 'string' ? snap.audio_asset_id : '';
  const rawStages = Array.isArray(snap.stages) && snap.stages.length > 0 ? snap.stages : Array.isArray(res.resolved_stages) ? res.resolved_stages : [];
  const stages = rawStages.filter((s): s is string => typeof s === 'string' && s.trim().length > 0);
  const rawPoints = Array.isArray(snap.points) && snap.points.length > 0 ? snap.points : Array.isArray(res.resolved_points) ? res.resolved_points : [];
  let points = rawPoints.filter((s): s is string => typeof s === 'string' && s.trim().length > 0);
  if (points.length === 0 && Array.isArray(snap.cards)) {
    points = snap.cards
      .map((c) => {
        if (!c || typeof c !== 'object') return '';
        const obj = c as Record<string, unknown>;
        const head = typeof obj.title === 'string' ? obj.title.trim() : '';
        const bullets = Array.isArray(obj.bullets) ? obj.bullets.filter((b): b is string => typeof b === 'string') : [];
        return head && bullets.length > 0 && bullets[0] !== head ? `${head}：${bullets[0]}` : head || bullets[0] || '';
      })
      .filter(Boolean);
  }
  const eyebrow =
    (typeof snap.eyebrow === 'string' && snap.eyebrow) ||
    (typeof snap.hero_eyebrow === 'string' && snap.hero_eyebrow) ||
    (typeof res.resolved_eyebrow === 'string' && res.resolved_eyebrow) ||
    '';
  const title =
    (typeof snap.title === 'string' && snap.title) ||
    (typeof res.resolved_title === 'string' && res.resolved_title) ||
    '';
  return {
    source_kind: imageId && !videoId ? 'image_audio' : 'video',
    avatar_driver:
      snap.avatar_driver === 'ditto_fullhead' || snap.avatar_driver === 'static' || snap.avatar_driver === 'wan22_s2v'
        ? snap.avatar_driver
        : undefined,
    avatar_framing:
      snap.avatar_framing === 'full_body' || snap.avatar_framing === 'portrait' || snap.avatar_framing === 'half_body'
        ? snap.avatar_framing
        : undefined,
    video_asset_id: videoId || undefined,
    image_asset_id: imageId || undefined,
    audio_asset_id: audioId || undefined,
    template_id: typeof snap.template_id === 'string' ? snap.template_id : typeof snap.template === 'string' ? snap.template : undefined,
    aspect_ratio: typeof snap.aspect_ratio === 'string' ? snap.aspect_ratio : '',
    enable_rmbg: typeof snap.enable_rmbg === 'boolean' ? snap.enable_rmbg : true,
    title,
    eyebrow,
    stages,
    points,
  };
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
  const [searchParams, setSearchParams] = useSearchParams();
  const videoRef = useRef<HTMLInputElement | null>(null);
  const avatarRef = useRef<HTMLInputElement | null>(null);
  const audioRef = useRef<HTMLInputElement | null>(null);

  const { core19, gallery51, extraTemplates } = useMemo(() => mergeTalkingCatalog(templates), [templates]);
  const normalizedSelectedId = normalizeTalkingTemplateId(selectedTemplateId);
  const activeTpl =
    core19.find((t) => t.id === normalizedSelectedId) ??
    extraTemplates.find((t) => t.id === selectedTemplateId || t.code === selectedTemplateId) ??
    gallery51.find((t) => t.id === selectedTemplateId) ??
    core19[0];

  const [variant, setVariant] = useState<TalkingPreviewVariant>(() => readStoredPreviewVariant());
  const [sourceKind, setSourceKind] = useState<'video' | 'image_audio'>('video');
  const [avatarDriver, setAvatarDriver] = useState<'wan22_s2v' | 'ditto_fullhead' | 'static'>('wan22_s2v');
  const [avatarFraming, setAvatarFraming] = useState<'half_body' | 'full_body' | 'portrait'>('half_body');
  const [inputChannel, setInputChannel] = useState<'upload' | 'library'>('upload');
  const [videoAsset, setVideoAsset] = useState<SelectedMediaAsset | null>(null);
  const [avatarAsset, setAvatarAsset] = useState<SelectedMediaAsset | null>(null);
  const [audioAsset, setAudioAsset] = useState<SelectedMediaAsset | null>(null);
  const [title, setTitle] = useState('');
  const [advancedOpen, setAdvancedOpen] = useState(false);
  const [eyebrow, setEyebrow] = useState('');
  const [stages, setStages] = useState('');
  const [pointsText, setPointsText] = useState('');
  const [enableRmbg, setEnableRmbg] = useState(true);
  const [aspectRatio, setAspectRatio] = useState('');
  const [uploading, setUploading] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [loadingTasks, setLoadingTasks] = useState(false);
  const [tasks, setTasks] = useState<TaskRecord[]>([]);
  const [notice, setNotice] = useState<{ ok?: boolean; text: string } | null>(null);

  useEffect(() => {
    const paramTpl = searchParams.get('template') || searchParams.get('tpl');
    if (paramTpl) {
      onSelectTemplate(normalizeTalkingTemplateId(paramTpl));
    }
    const paramVar = searchParams.get('variant');
    if (paramVar === 'a' || paramVar === 'b') {
      setVariant(paramVar);
      saveStoredPreviewVariant(paramVar);
    }
  }, [searchParams, onSelectTemplate]);

  useEffect(() => {
    const url = videoAsset?.isBlob ? videoAsset.previewUrl : undefined;
    return () => {
      if (url) URL.revokeObjectURL(url);
    };
  }, [videoAsset?.isBlob, videoAsset?.previewUrl]);

  useEffect(() => {
    const url = avatarAsset?.isBlob ? avatarAsset.previewUrl : undefined;
    return () => {
      if (url) URL.revokeObjectURL(url);
    };
  }, [avatarAsset?.isBlob, avatarAsset?.previewUrl]);

  useEffect(() => {
    const url = audioAsset?.isBlob ? audioAsset.previewUrl : undefined;
    return () => {
      if (url) URL.revokeObjectURL(url);
    };
  }, [audioAsset?.isBlob, audioAsset?.previewUrl]);

  const handleVariantChange = (next: TalkingPreviewVariant) => {
    setVariant(next);
    saveStoredPreviewVariant(next);
  };

  const jumpToGallery = (tpl?: TalkingTemplate) => {
    const target = tpl ?? activeTpl;
    if (!target) return;
    onSelectTemplate(target.id);
    saveStoredPreviewVariant(variant);
    setSearchParams({ tab: 'templates', template: target.id, variant }, { replace: true });
  };

  const loadTasks = useCallback(async (silent = false) => {
    if (!silent) setLoadingTasks(true);
    try {
      const res = await api.get<PaginatedData<TaskRecord> | TaskRecord[]>('/api/v1/tasks', {
        query: { module: 'clip', page_size: 25 },
      });
      const list = Array.isArray(res) ? res : res?.items ?? [];
      const talking = list.filter(
        (t) => t.sub_mode === 'talking_render' || t.sub_mode === 'talking_clip' || t.sub_mode === 'talking',
      );
      setTasks(talking);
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
    const localUrl = URL.createObjectURL(file);
    try {
      const res = await uploadFileChunked({ file, category: `talking_${slot}` });
      const info: SelectedMediaAsset = { id: res.id, name: res.filename || file.name, previewUrl: localUrl, isBlob: true };
      if (slot === 'video') setVideoAsset(info);
      if (slot === 'avatar') setAvatarAsset(info);
      if (slot === 'audio') setAudioAsset(info);
    } catch (err) {
      URL.revokeObjectURL(localUrl);
      setNotice({ text: `上传${slot === 'video' ? '视频' : slot === 'avatar' ? '人像图' : '音频'}失败：${err instanceof Error ? err.message : '请检查登录后重试'}` });
    } finally {
      setUploading(null);
    }
  };

  const handleReuseTask = (task: TaskRecord) => {
    const snap = extractReuseSnapshot(task);
    if (snap.template_id) onSelectTemplate(normalizeTalkingTemplateId(snap.template_id));
    if (snap.source_kind === 'image_audio') {
      setSourceKind('image_audio');
      setAvatarDriver(snap.avatar_driver ?? 'wan22_s2v');
      setAvatarFraming(snap.avatar_framing ?? 'half_body');
      setAvatarAsset(snap.image_asset_id ? { id: snap.image_asset_id, name: `已复用人像 (${snap.image_asset_id})`, previewUrl: resolveAssetMediaUrl(undefined, snap.image_asset_id) } : null);
      setAudioAsset(snap.audio_asset_id ? { id: snap.audio_asset_id, name: `已复用音频 (${snap.audio_asset_id})`, previewUrl: resolveAssetMediaUrl(undefined, snap.audio_asset_id) } : null);
    } else {
      setSourceKind('video');
      setVideoAsset(snap.video_asset_id ? { id: snap.video_asset_id, name: `已复用视频 (${snap.video_asset_id})`, previewUrl: resolveAssetMediaUrl(undefined, snap.video_asset_id) } : null);
    }
    setTitle(snap.title || '');
    setAspectRatio(snap.aspect_ratio || '');
    setEnableRmbg(snap.enable_rmbg ?? true);
    setEyebrow(snap.eyebrow || '');
    setStages((snap.stages ?? []).join(', '));
    setPointsText((snap.points ?? []).join('\n'));
    if (snap.eyebrow || (snap.stages && snap.stages.length > 0) || (snap.points && snap.points.length > 0) || snap.aspect_ratio) {
      setAdvancedOpen(true);
    }
    setNotice({ ok: true, text: `已一键复用任务「${task.title || task.id}」的素材与模板参数。` });
  };

  const handleReuseLatestFromServer = async () => {
    if (tasks.length > 0) {
      handleReuseTask(tasks[0]);
      return;
    }
    try {
      const res = await api.get<{ found?: boolean; task_id?: string; title?: string; params_snapshot?: Record<string, unknown>; result_payload?: Record<string, unknown> }>('/api/v1/clips/talking-render/last');
      if (!res?.found) {
        setNotice({ text: '当前工作空间暂无可复用的历史口播任务' });
        return;
      }
      handleReuseTask({
        id: res.task_id || 'last',
        module: 'clip',
        status: 'completed',
        progress: 100,
        title: res.title,
        params_snapshot: res.params_snapshot,
        result_payload: res.result_payload,
      });
    } catch (err) {
      setNotice({ text: err instanceof Error ? err.message : '读取最近口播任务失败' });
    }
  };

  const handleDeleteTask = async (task: TaskRecord) => {
    const taskId = task.id || task.task_id;
    if (!taskId) return;
    await api.delete(`/api/v1/tasks/${encodeURIComponent(taskId)}?delete_asset=1`);
    setTasks((prev) => prev.filter((item) => (item.id || item.task_id) !== taskId));
  };

  const canSubmit = !submitting && !uploading && (sourceKind === 'video' ? Boolean(videoAsset?.id) : Boolean(avatarAsset?.id && audioAsset?.id));
  const titleRuneLen = Array.from(title.trim()).length;

  const handleRender = async () => {
    if (titleRuneLen > 24) {
      setNotice({ text: '片名最多 24 个字符，请精简后再试。' });
      return;
    }
    setSubmitting(true);
    setNotice(null);
    const parsedStages = stages.split(/[,，]/).map((s) => s.trim()).filter(Boolean);
    const parsedPoints = pointsText.split('\n').map((s) => s.trim()).filter(Boolean);
    const payload: Record<string, unknown> = {
      source_kind: sourceKind,
      template_id: activeTpl?.id || normalizedSelectedId,
      template: activeTpl?.id || normalizedSelectedId,
      enable_rmbg: enableRmbg,
    };
    if (sourceKind === 'video' && videoAsset) {
      payload.video_asset_id = videoAsset.id;
    } else if (sourceKind === 'image_audio') {
      if (avatarAsset) payload.image_asset_id = avatarAsset.id;
      if (audioAsset) payload.audio_asset_id = audioAsset.id;
      payload.avatar_driver = avatarDriver;
      payload.avatar_framing = avatarFraming;
    }
    if (title.trim()) payload.title = title.trim();
    if (aspectRatio) payload.aspect_ratio = aspectRatio;
    if (eyebrow.trim()) payload.eyebrow = eyebrow.trim();
    if (parsedStages.length > 0) payload.stages = parsedStages;
    if (parsedPoints.length > 0) payload.points = parsedPoints;
    if (activeTpl?.pack) payload.pack = activeTpl.pack;
    if (typeof activeTpl?.scene === 'number') payload.scene = activeTpl.scene;
    if (activeTpl?.renderer) payload.renderer = activeTpl.renderer;
    if (activeTpl?.palette) payload.palette = activeTpl.palette;
    if (activeTpl?.render_spec) payload.render_spec = activeTpl.render_spec;

    try {
      const res = await api.post<TaskRecord & { task_id?: string; suggestion?: string }>('/api/v1/clips/talking-render', payload);
      const taskId = res.id || res.task_id || `tsk_${Date.now()}`;
      const task: TaskRecord = {
        id: taskId,
        task_id: taskId,
        module: 'clip',
        sub_mode: 'talking_render',
        title: `${activeTpl?.name || '口播模板'}${title.trim() ? ` · ${title.trim().slice(0, 24)}` : ''}`,
        status: res.status || 'queued',
        progress: res.progress ?? 10,
        stage: res.stage || '动效合成渲染中',
        message: res.message || '正在自动抽词提炼并合成 H.264+AAC 成片与干净母版',
        params_snapshot: payload,
        created_at: new Date().toISOString(),
      };
      setTasks((prev) => [task, ...prev.filter((t) => (t.id || t.task_id) !== taskId)]);
      if (videoAsset?.isBlob) revokeBlobUrl(videoAsset.previewUrl);
      if (avatarAsset?.isBlob) revokeBlobUrl(avatarAsset.previewUrl);
      if (audioAsset?.isBlob) revokeBlobUrl(audioAsset.previewUrl);
      setVideoAsset(null);
      setAvatarAsset(null);
      setAudioAsset(null);
      setTitle('');
      setEyebrow('');
      setStages('');
      setPointsText('');
      setAspectRatio('');
      setEnableRmbg(true);
      setAdvancedOpen(false);
      if (videoRef.current) videoRef.current.value = '';
      if (avatarRef.current) avatarRef.current.value = '';
      if (audioRef.current) audioRef.current.value = '';
      if (res.suggestion) {
        setNotice({ ok: true, text: res.suggestion });
      }
      onRendered?.();
      void loadTasks(true);
    } catch (err) {
      setNotice({ text: err instanceof Error ? err.message : '提交口播模板渲染失败，请确认已上传视频或人物图+音频' });
    } finally {
      setSubmitting(false);
    }
  };

  const hasAdvancedOverrides = Boolean(aspectRatio || eyebrow.trim() || stages.trim() || pointsText.trim() || !enableRmbg);
  const customExtraList = useMemo(() => extraTemplates, [extraTemplates]);

  return (
    <div className="space-y-5">
      <SplitScrollGrid mode="section" breakpoint="lg" gap="5">
        <SplitScrollPane className="lg:col-span-7">
          <div className="studio-card space-y-4 rounded-2xl p-5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <h2 className="text-sm font-semibold text-[var(--text-primary)]">口播模板剪辑 · 极简制作</h2>
              <p className="mt-0.5 text-[11px] text-[var(--text-muted)]">传视频直接渲染；选「人物图配音」默认调用 Wan2.2-S2V-14B 先驱动开口说话与手势后再套用动效模板。</p>
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <div role="group" aria-label="素材类型" className="inline-flex rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-0.5 text-xs">
                <button type="button" aria-pressed={sourceKind === 'video'} onClick={() => setSourceKind('video')} className={`rounded-md px-3 py-1 font-medium transition-colors ${sourceKind === 'video' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'}`}>
                  口播原视频
                </button>
                <button type="button" aria-pressed={sourceKind === 'image_audio'} onClick={() => setSourceKind('image_audio')} className={`rounded-md px-3 py-1 font-medium transition-colors ${sourceKind === 'image_audio' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'}`}>
                  人物图配音
                </button>
              </div>
              <div className="inline-flex rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-input)] p-0.5 text-[11px]">
                <button type="button" onClick={() => setInputChannel('upload')} className={`rounded-md px-2.5 py-1 font-medium ${inputChannel === 'upload' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'}`}>
                  本地上传
                </button>
                <button type="button" onClick={() => setInputChannel('library')} className={`inline-flex items-center gap-1 rounded-md px-2.5 py-1 font-medium ${inputChannel === 'library' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'}`}>
                  <FolderOpen className="h-3 w-3" />素材库选取
                </button>
              </div>
            </div>
          </div>

          {sourceKind === 'video' ? (
            inputChannel === 'upload' ? (
              <div className="space-y-3">
                <button type="button" onClick={() => videoRef.current?.click()} className="flex w-full flex-col items-center rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-input)] py-5 text-center hover:border-[var(--accent)] transition-colors">
                  {uploading === 'video' ? <Loader2 className="h-5 w-5 animate-spin text-[var(--accent)]" /> : <Video className="h-5 w-5 text-[var(--accent)]" />}
                  <span className="mt-1.5 text-xs font-medium text-[var(--text-primary)]">{videoAsset ? `已选视频：${videoAsset.name}` : '上传口播原视频（MP4 / MOV / M4V / WebM）'}</span>
                  <span className="mt-0.5 text-[11px] text-[var(--text-muted)]">保留原有口型与原声，自动抽字幕并套用下方动效模板</span>
                </button>
                {videoAsset?.previewUrl && (
                  <div className="relative overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-2">
                    <div className="mb-1.5 flex items-center justify-between px-1 text-[11px] text-[var(--text-secondary)]">
                      <span className="truncate font-medium">{videoAsset.name}</span>
                      <button type="button" onClick={() => setVideoAsset(null)} className="inline-flex items-center gap-0.5 text-[var(--text-muted)] hover:text-[var(--status-err)]"><X className="h-3.5 w-3.5" />清除</button>
                    </div>
                    <video key={videoAsset.previewUrl} src={videoAsset.previewUrl} controls playsInline preload="metadata" className="max-h-52 w-full rounded-lg bg-[var(--bg-elevated)] object-contain" />
                  </div>
                )}
              </div>
            ) : (
              <div className="space-y-2.5">
                <AssetLibraryPicker category="video" selectedId={videoAsset?.id ?? null} onSelect={(a) => setVideoAsset({ id: a.id, name: a.filename || a.id, previewUrl: resolveAssetMediaUrl(a.url, a.id) })} gridClassName="grid-cols-2 sm:grid-cols-3" maxHeightClass="max-h-56" emptyText="素材库暂无视频，请切回本地上传" />
                {videoAsset && <div className="text-[11px] text-[var(--text-secondary)]">已选视频：<span className="font-medium text-[var(--text-primary)]">{videoAsset.name}</span></div>}
              </div>
            )
          ) : inputChannel === 'upload' ? (
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <div className="space-y-2">
                <button type="button" onClick={() => avatarRef.current?.click()} className="flex w-full flex-col items-center rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-input)] py-4 text-center hover:border-[var(--accent)]">
                  {uploading === 'avatar' ? <Loader2 className="h-5 w-5 animate-spin text-[var(--accent)]" /> : <ImageIcon className="h-5 w-5 text-[var(--accent)]" />}
                  <span className="mt-1.5 text-xs font-medium text-[var(--text-primary)]">{avatarAsset ? avatarAsset.name : '人物参考图'}</span>
                  <span className="mt-0.5 text-[11px] text-[var(--text-muted)]">PNG / JPG / WebP</span>
                </button>
                {avatarAsset?.previewUrl && <img src={avatarAsset.previewUrl} alt="已选人物参考图" className="h-28 w-full rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] object-contain" />}
              </div>
              <div className="space-y-2">
                <button type="button" onClick={() => audioRef.current?.click()} className="flex w-full flex-col items-center rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-input)] py-4 text-center hover:border-[var(--accent)]">
                  {uploading === 'audio' ? <Loader2 className="h-5 w-5 animate-spin text-[var(--accent)]" /> : <Mic className="h-5 w-5 text-[var(--status-ok)]" />}
                  <span className="mt-1.5 text-xs font-medium text-[var(--text-primary)]">{audioAsset ? audioAsset.name : '口播或配乐音频'}</span>
                  <span className="mt-0.5 text-[11px] text-[var(--text-muted)]">WAV / MP3 / M4A / AAC</span>
                </button>
                {audioAsset?.previewUrl && <audio key={audioAsset.previewUrl} controls src={audioAsset.previewUrl} className="w-full" />}
              </div>
            </div>
          ) : (
            <div className="space-y-3">
              <div>
                <div className="mb-1 text-xs font-medium text-[var(--text-secondary)]">人物参考图（{avatarAsset ? `已选：${avatarAsset.name}` : '未选'}）</div>
                <AssetLibraryPicker category="image" selectedId={avatarAsset?.id ?? null} onSelect={(a) => setAvatarAsset({ id: a.id, name: a.filename || a.id, previewUrl: resolveAssetMediaUrl(a.url, a.id) })} gridClassName="grid-cols-2 sm:grid-cols-4" maxHeightClass="max-h-44" emptyText="素材库暂无图片，请先上传" />
              </div>
              <div>
                <div className="mb-1 text-xs font-medium text-[var(--text-secondary)]">口播或配乐音频（{audioAsset ? `已选：${audioAsset.name}` : '未选'}）</div>
                <AssetLibraryPicker category="audio" selectedId={audioAsset?.id ?? null} onSelect={(a) => setAudioAsset({ id: a.id, name: a.filename || a.id, previewUrl: resolveAssetMediaUrl(a.url, a.id) })} gridClassName="grid-cols-2 sm:grid-cols-3" maxHeightClass="max-h-40" emptyText="素材库暂无音频，请先上传" />
              </div>
            </div>
          )}
          <input ref={videoRef} type="file" accept=".mp4,.mov,.m4v,.webm,.mkv,video/*" className="hidden" onChange={(e) => void handleUpload(e.target.files?.[0], 'video')} />
          <input ref={avatarRef} type="file" accept=".jpg,.jpeg,.png,.webp,image/*" className="hidden" onChange={(e) => void handleUpload(e.target.files?.[0], 'avatar')} />
          <input ref={audioRef} type="file" accept=".wav,.mp3,.m4a,.aac,.flac,.ogg,audio/*" className="hidden" onChange={(e) => void handleUpload(e.target.files?.[0], 'audio')} />

          {sourceKind === 'image_audio' && (
            <div className="space-y-2.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3 text-xs">
              <div className="flex items-center justify-between gap-2">
                <span className="font-medium text-[var(--text-primary)]">人物动态驱动引擎</span>
                <span className="text-[11px] text-[var(--text-muted)]">纯音乐素材自动保留静态图快速合成</span>
              </div>
              <div className="grid grid-cols-1 gap-2 sm:grid-cols-3">
                {[
                  { id: 'wan22_s2v' as const, title: 'Wan2.2-S2V-14B（推荐）', desc: '半身/全身自然手势+口型，约 3.5 分/5s' },
                  { id: 'ditto_fullhead' as const, title: 'Ditto 6DoF 极速', desc: '高保真面部+头部摆动，约 47 秒/5s' },
                  { id: 'static' as const, title: '静态图快速铺底', desc: '跳过数字人驱动，几十秒极速出动效' },
                ].map((opt) => (
                  <button
                    key={opt.id}
                    type="button"
                    aria-pressed={avatarDriver === opt.id}
                    onClick={() => setAvatarDriver(opt.id)}
                    className={`rounded-lg border p-2 text-left transition-colors ${
                      avatarDriver === opt.id
                        ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                        : 'border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-secondary)] hover:border-[var(--border-strong)]'
                    }`}
                  >
                    <div className="text-[11px] font-semibold">{opt.title}</div>
                    <div className="mt-0.5 text-[10px] opacity-80">{opt.desc}</div>
                  </button>
                ))}
              </div>
              {avatarDriver === 'wan22_s2v' && (
                <div className="flex flex-wrap items-center gap-2 pt-0.5">
                  <span className="text-[11px] text-[var(--text-muted)]">驱动景别：</span>
                  {[
                    { id: 'half_body' as const, label: '半身手势（推荐）' },
                    { id: 'full_body' as const, label: '全身姿态' },
                    { id: 'portrait' as const, label: '特写' },
                  ].map((fr) => (
                    <button
                      key={fr.id}
                      type="button"
                      onClick={() => setAvatarFraming(fr.id)}
                      className={`rounded-md px-2 py-0.5 text-[11px] font-medium transition-colors ${
                        avatarFraming === fr.id
                          ? 'bg-[var(--accent)] text-[var(--accent-fg)]'
                          : 'bg-[var(--bg-surface)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                      }`}
                    >
                      {fr.label}
                    </button>
                  ))}
                </div>
              )}
            </div>
          )}

          <label className="block space-y-1 text-xs">
            <span className="flex items-center justify-between font-medium text-[var(--text-secondary)]">
              <span>片名（纯音乐必填，≤24 字）</span>
              <span className={`font-mono text-[10px] ${titleRuneLen > 24 ? 'text-[var(--status-err)]' : 'text-[var(--text-muted)]'}`}>{titleRuneLen}/24</span>
            </span>
            <input value={title} maxLength={24} onChange={(e) => setTitle(e.target.value)} placeholder="留空则由 AI 自动从口播语音提炼开场标题（纯音乐素材请必填）" className="studio-input w-full rounded-xl px-3 py-2 text-xs" />
          </label>

          <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)]">
            <button type="button" onClick={() => setAdvancedOpen((v) => !v)} className="flex w-full items-center justify-between px-3.5 py-2.5 text-left text-xs font-medium text-[var(--text-primary)]">
              <span className="flex items-center gap-2">
                <span>高级图文覆盖（默认 AI 自动提炼，留空即可）</span>
                {hasAdvancedOverrides && <span className="rounded-full bg-[var(--accent-soft)] px-2 py-0.5 text-[10px] text-[var(--accent)]">已自定义</span>}
              </span>
              {advancedOpen ? <ChevronUp className="h-4 w-4 text-[var(--text-muted)]" /> : <ChevronDown className="h-4 w-4 text-[var(--text-muted)]" />}
            </button>
            {advancedOpen && (
              <div className="space-y-3 border-t border-[var(--border-subtle)] p-3.5">
                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                  <label className="space-y-1 text-xs">
                    <span className="font-medium text-[var(--text-secondary)]">输出画幅</span>
                    <select value={aspectRatio} onChange={(e) => setAspectRatio(e.target.value)} className="studio-input w-full rounded-xl px-3 py-1.5 text-xs">
                      <option value="">自动保持原片画幅（默认）</option>
                      <option value="16:9">16:9 横屏</option>
                      <option value="9:16">9:16 竖屏</option>
                      <option value="1:1">1:1 方形</option>
                    </select>
                  </label>
                  <label className="space-y-1 text-xs">
                    <span className="font-medium text-[var(--text-secondary)]">顶部眉标短词</span>
                    <input value={eyebrow} onChange={(e) => setEyebrow(e.target.value)} placeholder="留空自动提炼" className="studio-input w-full rounded-xl px-3 py-1.5 text-xs" />
                  </label>
                </div>
                <label className="block space-y-1 text-xs">
                  <span className="font-medium text-[var(--text-secondary)]">阶段胶囊（逗号分隔）</span>
                  <input value={stages} onChange={(e) => setStages(e.target.value)} placeholder="例如：01痛点,02方法,03结论（留空自动分段）" className="studio-input w-full rounded-xl px-3 py-1.5 text-xs" />
                </label>
                <label className="block space-y-1 text-xs">
                  <span className="font-medium text-[var(--text-secondary)]">浮卡要点清单（每行一条）</span>
                  <textarea rows={2} value={pointsText} onChange={(e) => setPointsText(e.target.value)} placeholder="留空由 AI 自动从口播语音提炼关键要点" className="studio-input w-full rounded-xl px-3 py-1.5 text-xs leading-relaxed" />
                </label>
                <label className="inline-flex items-center gap-2 text-xs text-[var(--text-primary)]">
                  <input type="checkbox" checked={enableRmbg} onChange={(e) => setEnableRmbg(e.target.checked)} className="accent-[var(--accent)]" />
                  <span>启用 RMBG 人像前景遮罩（开场大字穿梭人物肩后）</span>
                </label>
              </div>
            )}
          </div>

          {notice && (
            <p className={`rounded-xl px-3 py-2 text-xs ${notice.ok ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]'}`}>
              {notice.text}
            </p>
          )}

          <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] px-3.5 py-2.5 text-xs">
            <div className="flex min-w-0 items-center gap-2">
              <span className="text-[var(--text-muted)]">已选模板：</span>
              <strong className="truncate text-[var(--text-primary)]">{activeTpl?.name}</strong>
              <span className="rounded-full bg-[var(--accent-soft)] px-2 py-0.5 text-[10px] text-[var(--accent)]">
                {TALKING_FAMILY_LABELS[activeTpl?.family || ''] || activeTpl?.id}
              </span>
            </div>
            <button type="button" onClick={() => jumpToGallery()} className="inline-flex items-center gap-1 text-xs font-medium text-[var(--accent)] hover:underline">
              <ExternalLink className="h-3.5 w-3.5" />去模板样片对比
            </button>
          </div>

          <button type="button" disabled={!canSubmit} onClick={() => void handleRender()} className="inline-flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--accent)] px-4 py-2.5 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-55">
            {submitting ? <Loader2 className="h-4 w-4 animate-spin" /> : <Sparkles className="h-4 w-4" />}
            <span>{uploading ? '正在上传素材...' : submitting ? '正在提交口播模板渲染...' : '使用所选模板制作'}</span>
            <PointsCostBadge pricingKey="clip" variant="on-accent" />
          </button>
          </div>
        </SplitScrollPane>

        <SplitScrollPane as="aside" className="space-y-3 lg:col-span-5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h3 className="text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)]">
              口播实时渲染队列 ({tasks.length})
            </h3>
            <div className="flex items-center gap-2">
              <button
                type="button"
                onClick={() => void handleReuseLatestFromServer()}
                className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-[11px] font-medium text-[var(--text-secondary)] hover:border-[var(--accent)] hover:text-[var(--accent)]"
              >
                <Copy className="h-3 w-3" />复用最近一次
              </button>
              <button
                type="button"
                onClick={() => void loadTasks()}
                className="inline-flex items-center gap-1 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
              >
                <RefreshCw className={`h-3.5 w-3.5 ${loadingTasks ? 'animate-spin' : ''}`} />
                <span>刷新</span>
              </button>
            </div>
          </div>

          {tasks.length === 0 ? (
            <div className="studio-card rounded-2xl p-6 text-center text-xs text-[var(--text-muted)]">
              暂无口播渲染任务。上传素材并选择下方任意模板后点击「使用所选模板制作」，即可实时追踪渲染进度。
            </div>
          ) : (
            <div className="max-h-[620px] space-y-3 overflow-y-auto pr-1">
              {tasks.map((t) => {
                const taskId = t.id || t.task_id || '';
                const videoUrl = t.status === 'completed' ? resolveClipOutputUrl(t) : '';
                const cleanUrl = t.status === 'completed' ? resolveSecondaryAssetUrl(t, 'clean_url', 'clean_asset_id') : '';
                const srtUrl = t.status === 'completed' ? resolveSecondaryAssetUrl(t, 'srt_url', 'srt_asset_id') : '';
                const rp = (t.result_payload ?? {}) as Record<string, unknown>;
                const resolvedTitle = typeof rp.resolved_title === 'string' ? rp.resolved_title : '';
                const translatedZh = rp.translated_to_zh === true;
                const detectedLang = typeof rp.detected_language === 'string' ? rp.detected_language : '';
                const pureMusicWarn = typeof rp.pure_music_warning === 'string' ? rp.pure_music_warning : '';
                const mediaSlot = videoUrl ? (
                  <div className="space-y-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-2.5">
                    {(resolvedTitle || translatedZh || pureMusicWarn) && (
                      <div className="flex flex-wrap items-center gap-1.5 text-[11px]">
                        {resolvedTitle && (
                          <span className="rounded-md bg-[var(--bg-surface)] px-2 py-0.5 text-[var(--text-secondary)]">
                            标题：<strong className="text-[var(--text-primary)]">{resolvedTitle}</strong>
                          </span>
                        )}
                        {translatedZh && (
                          <span className="rounded-md bg-[var(--status-ok-soft)] px-2 py-0.5 text-[var(--status-ok)]">
                            已译中{detectedLang ? ` (${detectedLang} → 简中)` : ''}
                          </span>
                        )}
                        {pureMusicWarn && (
                          <span className="rounded-md bg-[var(--status-warn-soft)] px-2 py-0.5 text-[var(--status-warn)]">
                            {pureMusicWarn}
                          </span>
                        )}
                      </div>
                    )}
                    <video
                      src={videoUrl}
                      controls
                      playsInline
                      preload="metadata"
                      className="max-h-56 w-full rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-input)] object-contain"
                    />
                  </div>
                ) : undefined;
                const footerActionsSlot = videoUrl ? (
                  <>
                    <button
                      type="button"
                      onClick={() =>
                        void downloadClipVideo(videoUrl, `${(t.title || taskId).replace(/[^\u4e00-\u9fa5\w-]+/g, '_')}.mp4`).catch(
                          () => window.open(videoUrl, '_blank', 'noopener,noreferrer'),
                        )
                      }
                      className="inline-flex items-center gap-1 rounded-lg bg-[var(--accent)] px-3 py-1 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
                    >
                      <Download className="h-3.5 w-3.5" />
                      <span>保存 MP4 成片</span>
                    </button>
                    {cleanUrl && (
                      <button
                        type="button"
                        onClick={() => void downloadClipVideo(cleanUrl, `clean_${taskId}.mp4`).catch(() => window.open(cleanUrl, '_blank', 'noopener,noreferrer'))}
                        className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
                      >
                        无字幕母版
                      </button>
                    )}
                    {srtUrl && (
                      <button
                        type="button"
                        onClick={() => void downloadClipVideo(srtUrl, `subtitles_${taskId}.srt`).catch(() => window.open(srtUrl, '_blank', 'noopener,noreferrer'))}
                        className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
                      >
                        SRT
                      </button>
                    )}
                    {onGoFinished && (
                      <button
                        type="button"
                        onClick={onGoFinished}
                        className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--accent)]"
                      >
                        <ExternalLink className="h-3.5 w-3.5" />
                        <span>成品中心</span>
                      </button>
                    )}
                  </>
                ) : undefined;
                return (
                  <TaskProgressCard
                    key={taskId}
                    task={t}
                    hideMediaPreview
                    mediaSlot={mediaSlot}
                    footerActionsSlot={footerActionsSlot}
                    onReuse={handleReuseTask}
                    onDelete={handleDeleteTask}
                    onCancel={async (task) => {
                      const id = task.id || task.task_id;
                      if (id) await api.post(`/api/v1/tasks/${encodeURIComponent(id)}/cancel`);
                      void loadTasks(true);
                    }}
                    onRetry={async (task, mode = 'resume') => {
                      const id = task.id || task.task_id;
                      if (id) await api.post(`/api/v1/tasks/${encodeURIComponent(id)}/retry`, { mode });
                      void loadTasks(true);
                    }}
                  />
                );
              })}
            </div>
          )}
        </SplitScrollPane>
      </SplitScrollGrid>

      <div className="studio-card space-y-4 rounded-2xl p-5">
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--border-subtle)] pb-3">
          <div>
            <h3 className="text-sm font-semibold text-[var(--text-primary)]">选择动效模板（19 套真片样片实时浏览）</h3>
            <p className="mt-0.5 text-[11px] text-[var(--text-muted)]">
              涵盖流光环绕口播 + 11 套演播厅场景 + 4 套信息图 + 2 套通透折射卡 + 多语言译中；切换竖/横原片即时对照效果。
            </p>
          </div>
          <button
            type="button"
            disabled={!canSubmit}
            onClick={() => void handleRender()}
            className="inline-flex items-center gap-2 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-55"
          >
            {submitting ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Sparkles className="h-3.5 w-3.5" />}
            <span>使用「{activeTpl?.name}」制作</span>
          </button>
        </div>

        <TalkingTemplateShowcase
          templates={core19}
          selectedId={activeTpl?.id || 'glass-orbit-presenter'}
          onSelect={(tpl) => onSelectTemplate(tpl.id)}
          variant={variant}
          onVariantChange={handleVariantChange}
          onJumpGallery={jumpToGallery}
        />

        {customExtraList.length > 0 && (
          <div className="space-y-2 border-t border-[var(--border-subtle)] pt-3">
            <div className="text-xs font-medium text-[var(--text-secondary)]">自定义与扩展口播模板 ({customExtraList.length})</div>
            <div className="flex flex-wrap gap-2">
              {customExtraList.map((ext) => {
                const active = activeTpl?.id === ext.id;
                return (
                  <button
                    key={ext.id}
                    type="button"
                    onClick={() => onSelectTemplate(ext.id)}
                    className={`rounded-xl border px-3 py-1.5 text-xs font-medium transition-colors ${
                      active
                        ? 'border-[var(--accent)] bg-[var(--accent-soft)] text-[var(--accent)]'
                        : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                    }`}
                  >
                    {ext.name}
                  </button>
                );
              })}
            </div>
          </div>
        )}
      </div>
    </div>
  );
};
