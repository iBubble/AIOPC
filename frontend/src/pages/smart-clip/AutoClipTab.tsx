import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  Activity,
  ArrowDown,
  ArrowUp,
  CheckSquare,
  Cpu,
  FileText,
  Film,
  FolderOpen,
  Loader2,
  Sliders,
  Sparkles,
  Square,
  Trash2,
  Upload,
  Wand2,
} from 'lucide-react';
import { AssetLibraryPicker } from '@/components/common/AssetLibraryPicker';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { SplitScrollGrid, SplitScrollPane } from '@/components/common/SplitScrollLayout';
import { isActiveTaskStatus, useActiveTaskPolling } from '@/hooks/useActiveTaskPolling';
import { api } from '@/lib/api';
import { mergeTaskTimingFromEvent } from '@/lib/generationTiming';
import { subscribeWorkspaceEvents } from '@/lib/sse';
import { uploadFileChunked } from '@/lib/uploader';
import type { MediaAsset, TaskProgressEvent, TaskRecord } from '@/types/api';
import { CONTENT_STRUCTURES } from './constants';
import type { TalkingTemplate } from './types';
import {
  clipV2Api,
  normalizeMulticamOffsets,
  type ClipProjectV2,
  type ProcessingMode,
  type SourceAssetItemV2,
  type SourceAssetRoleV2,
} from './typesV2';

interface AutoClipTabProps {
  templates: TalkingTemplate[];
  onProjectCreated: (project: ClipProjectV2) => void;
  onOpenTasks?: (projectId: string) => void;
}

const V2_PROCESSING_MODES: { id: ProcessingMode; label: string; badge: string; desc: string }[] = [
  {
    id: 'single_replay_slice',
    label: '单视频复播切片',
    badge: '单机位精切',
    desc: '单路直播/口播自动 Faster-Whisper 转写、高光分段与风险词标黄排查',
  },
  {
    id: 'multi_replay_best',
    label: '多视频对比择优',
    badge: '多机位 FFT',
    desc: '多路机位互相关 FFT 毫秒级同步对齐，按表现力与画面质量择优切机位',
  },
  {
    id: 'multi_asset_assemble',
    label: '多素材逻辑串联',
    badge: '≤100 路组片',
    desc: '主讲、演示与 B-Roll 最多 100 路素材按叙事节奏与角色标签逻辑串联成片',
  },
];

const ROLE_OPTIONS: { id: SourceAssetRoleV2; label: string }[] = [
  { id: 'primary', label: '主机位 (primary)' },
  { id: 'screen_demo', label: '演示视角 (demo)' },
  { id: 'broll', label: '空镜 B-Roll' },
];

const ANALYZE_STAGES = [
  { key: 'load', label: '① 素材加载与分块预处理', threshold: 10 },
  { key: 'asr', label: '② Faster-Whisper 词级转写', threshold: 35 },
  { key: 'sync', label: '③ 多机位音频 FFT 偏移同步', threshold: 60 },
  { key: 'llm', label: '④ Qwen3.8 高光评分与风险标黄', threshold: 90 },
];

export const AutoClipTab: React.FC<AutoClipTabProps> = ({ templates, onProjectCreated, onOpenTasks }) => {
  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const srtInputRef = useRef<HTMLInputElement | null>(null);
  const [proMode, setProMode] = useState(false);
  const [name, setName] = useState('');
  const [mode, setMode] = useState<ProcessingMode>('single_replay_slice');
  const [structure, setStructure] = useState('golden_hook');
  const [templateId, setTemplateId] = useState('glass-orbit-presenter');
  const [aspectRatio, setAspectRatio] = useState('16:9');
  const [resolution, setResolution] = useState('1080p');
  const [targetDurationSec, setTargetDurationSec] = useState(60);
  const [candidateCount, setCandidateCount] = useState(4);
  const [topicKeywords, setTopicKeywords] = useState('');
  const [langs, setLangs] = useState('zh');
  const [autoApproveSafe, setAutoApproveSafe] = useState(false);
  const [assets, setAssets] = useState<SourceAssetItemV2[]>([]);
  const [showLibraryPicker, setShowLibraryPicker] = useState(false);
  const [librarySelectedIds, setLibrarySelectedIds] = useState<string[]>([]);
  const [srtName, setSrtName] = useState('');
  const [srtContent, setSrtContent] = useState('');
  const [multicamSync, setMulticamSync] = useState(true);
  const [removeSilences, setRemoveSilences] = useState(true);
  const [highlightThreshold, setHighlightThreshold] = useState(0.75);
  const [uploading, setUploading] = useState(false);
  const [uploadMeta, setUploadMeta] = useState({ current: 0, total: 0, pct: 0, chunks: '' });
  const [submitting, setSubmitting] = useState(false);
  const [activeProject, setActiveProject] = useState<ClipProjectV2 | null>(null);
  const [activeTask, setActiveTask] = useState<TaskRecord | null>(null);
  const [notice, setNotice] = useState<{ ok?: boolean; text: string } | null>(null);

  const selectedAssets = useMemo(() => assets.filter((a) => a.selected !== false), [assets]);
  const syncOffsets = useMemo(() => normalizeMulticamOffsets(activeProject?.multicam_sync), [activeProject]);

  const refreshActiveState = useCallback(async () => {
    const taskId = activeTask?.id || activeTask?.task_id;
    if (taskId) {
      try {
        const t = await api.get<TaskRecord>(`/api/v1/tasks/${encodeURIComponent(taskId)}`);
        setActiveTask(t);
      } catch {
        // 忽略单次任务轮询失败
      }
    }
    if (activeProject?.id) {
      try {
        const proj = await clipV2Api.getProject(activeProject.id);
        setActiveProject(proj);
        onProjectCreated(proj);
      } catch {
        // 忽略单次工程刷新失败
      }
    }
  }, [activeTask?.id, activeTask?.task_id, activeProject?.id, onProjectCreated]);

  useActiveTaskPolling(
    Boolean(activeTask && isActiveTaskStatus(activeTask.status)),
    refreshActiveState,
    { intervalMs: 2000 },
  );

  useEffect(() => {
    const taskId = activeTask?.id || activeTask?.task_id;
    if (!taskId) return;
    const sse = subscribeWorkspaceEvents((eventName, raw) => {
      if (!eventName.startsWith('task.') || !raw || typeof raw !== 'object') return;
      const ev = raw as TaskProgressEvent;
      if (ev.task_id !== taskId) return;
      setActiveTask((prev) =>
        prev
          ? {
              ...prev,
              ...mergeTaskTimingFromEvent(prev, ev),
              status: ev.status,
              progress: ev.progress ?? prev.progress,
              seg_idx: ev.seg_idx ?? prev.seg_idx,
              seg_total: ev.seg_total ?? prev.seg_total,
              stage: ev.stage ?? prev.stage,
              message: ev.message ?? prev.message,
              error_message: ev.error_message ?? prev.error_message,
              updated_at: ev.updated_at || prev.updated_at,
            }
          : prev,
      );
      if (eventName === 'task.completed' || eventName === 'task.failed') {
        void refreshActiveState();
      }
    });
    return () => sse.close();
  }, [activeTask?.id, activeTask?.task_id, refreshActiveState]);

  const handleVideoFiles = async (files: FileList | null) => {
    if (!files || files.length === 0) return;
    const remain = 100 - assets.length;
    if (remain <= 0) {
      setNotice({ text: '单工程最多支持 100 个素材，请先移除多余项。' });
      return;
    }
    const list = Array.from(files).slice(0, remain);
    setUploading(true);
    setNotice(null);
    const added: SourceAssetItemV2[] = [];
    const failedNames: string[] = [];
    for (let i = 0; i < list.length; i += 1) {
      const file = list[i];
      try {
        const uploaded = await uploadFileChunked({
          file,
          category: 'smart_clip_source',
          onProgress: (p) =>
            setUploadMeta({
              current: i + 1,
              total: list.length,
              pct: p.percent,
              chunks: `${p.completedChunks}/${p.totalChunks} 块`,
            }),
        });
        added.push({
          asset_id: uploaded.id,
          filename: uploaded.filename || file.name,
          role: assets.length === 0 && added.length === 0 ? 'primary' : 'broll',
          duration_sec: uploaded.duration,
          size: uploaded.size || file.size,
          selected: true,
        });
      } catch (err) {
        failedNames.push(`${file.name}（${err instanceof Error ? err.message : '上传失败'}）`);
      }
    }
    if (added.length > 0) setAssets((prev) => [...prev, ...added]);
    if (failedNames.length > 0) setNotice({ text: `以下素材上传失败：${failedNames.join('；')}` });
    setUploading(false);
    setUploadMeta({ current: 0, total: 0, pct: 0, chunks: '' });
  };
  const handleLibraryMultiChange = (picked: MediaAsset[]) => {
    const prevLibSet = new Set(librarySelectedIds);
    const nextLibIds = picked.map((p) => p.id);
    setLibrarySelectedIds(nextLibIds);
    setAssets((prev) => {
      const kept = prev.filter((item) => !prevLibSet.has(item.asset_id) || nextLibIds.includes(item.asset_id));
      const existingIds = new Set(kept.map((item) => item.asset_id));
      const additions: SourceAssetItemV2[] = picked
        .filter((p) => !existingIds.has(p.id))
        .map((p, i) => ({
          asset_id: p.id,
          filename: p.filename || p.id,
          role: kept.length === 0 && i === 0 ? 'primary' : 'broll',
          duration_sec: p.duration,
          size: p.size,
          selected: true,
        }));
      return [...kept, ...additions].slice(0, 100);
    });
  };

  const handleSrtFile = async (files: FileList | null) => {
    const file = files?.[0];
    if (!file) return;
    setSrtName(file.name);
    try {
      setSrtContent(await file.text());
    } catch {
      setNotice({ text: 'SRT 字幕读取失败，请确认 UTF-8 编码。' });
    }
  };

  const toggleAllSelected = (checked: boolean) => {
    setAssets((prev) => prev.map((a) => ({ ...a, selected: checked })));
  };

  const applyRoleToSelected = (role: SourceAssetRoleV2) => {
    setAssets((prev) => prev.map((a) => (a.selected !== false ? { ...a, role } : a)));
  };

  const moveAsset = (idx: number, dir: -1 | 1) => {
    const target = idx + dir;
    if (target < 0 || target >= assets.length) return;
    setAssets((prev) => {
      const next = [...prev];
      const [item] = next.splice(idx, 1);
      next.splice(target, 0, item);
      return next;
    });
  };

  const handleSubmit = async () => {
    if (selectedAssets.length === 0) {
      setNotice({ text: '请先上传并勾选至少 1 路视频或音频素材，再启动智能分析。' });
      return;
    }
    const projectName = name.trim() || `智能剪辑_${new Date().toLocaleTimeString('zh-CN', { hour12: false })}`;
    setSubmitting(true);
    setNotice(null);
    const orderedAssets = selectedAssets.map((a, idx) => ({
      asset_id: a.asset_id,
      filename: a.filename,
      role: a.role,
      label: a.label?.trim() || undefined,
      order: idx + 1,
      duration_sec: a.duration_sec,
      size: a.size,
    }));
    try {
      const created = await clipV2Api.createProject({
        name: projectName,
        processing_mode: mode,
        content_structure: structure,
        template_id: templateId,
        aspect_ratio: aspectRatio,
        resolution,
        source_assets: orderedAssets,
        srt_content: srtContent || undefined,
        render_config: {
          pro_mode: proMode,
          multicam_sync: multicamSync,
          remove_silences: removeSilences,
          highlight_threshold: highlightThreshold,
          srt_filename: srtName || undefined,
        },
      });
      setActiveProject(created);
      onProjectCreated(created);
      const res = await clipV2Api.analyzeProject(created.id, {
        use_external: false,
        target_duration_sec: targetDurationSec,
        candidate_count: candidateCount,
        topic_keywords: topicKeywords.trim() || undefined,
        langs,
        auto_approve_safe: autoApproveSafe,
        multicam_sync: multicamSync,
        highlight_threshold: highlightThreshold,
      });
      setActiveTask({
        id: res.task_id,
        module: 'clip',
        sub_mode: 'analyze',
        engine: res.engine || 'srvor_local',
        title: `智能分析: ${projectName}`,
        status: 'running',
        progress: 10,
        seg_idx: 1,
        seg_total: 4,
        stage: '初始化 Local-First 分析队列',
      });
      setProMode(false);
      setName('');
      setMode('single_replay_slice');
      setStructure('golden_hook');
      setTemplateId('glass-orbit-presenter');
      setAspectRatio('16:9');
      setResolution('1080p');
      setTargetDurationSec(60);
      setCandidateCount(4);
      setTopicKeywords('');
      setLangs('zh');
      setAutoApproveSafe(false);
      setAssets([]);
      setLibrarySelectedIds([]);
      setSrtName('');
      setSrtContent('');
      setMulticamSync(true);
      setRemoveSilences(true);
      setHighlightThreshold(0.75);
      if (fileInputRef.current) fileInputRef.current.value = '';
      if (srtInputRef.current) srtInputRef.current.value = '';
      setNotice({ ok: true, text: `已启动 Local-First 智能分析（${res.model || 'Qwen3.8-27B'}），参数已重置，下方可实时跟踪分块进度。` });
    } catch (err) {
      setNotice({ text: `分析启动失败：${err instanceof Error ? err.message : '请检查登录后重试'}` });
    } finally {
      setSubmitting(false);
    }
  };

  const pct = Math.max(0, Math.min(100, Math.round(activeTask?.progress ?? 0)));

  return (
    <SplitScrollGrid breakpoint="lg" gap="5">
      <SplitScrollPane className="space-y-5 lg:col-span-8">
        <div className="studio-card rounded-2xl p-5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <h2 className="text-sm font-semibold text-[var(--text-primary)]">1. 导入素材勾选与角色标识（≤100 路）</h2>
              <p className="mt-0.5 text-xs text-[var(--text-muted)]">
                支持 10MB 分片断点续传，已导入 {assets.length}/100 路，已勾选参与分析 {selectedAssets.length} 路
              </p>
            </div>
            <div className="inline-flex rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-0.5 text-xs">
              <button type="button" onClick={() => setProMode(false)} className={`rounded-md px-2.5 py-1 font-medium transition-colors ${!proMode ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'}`}>
                一键模式
              </button>
              <button type="button" onClick={() => setProMode(true)} className={`inline-flex items-center gap-1 rounded-md px-2.5 py-1 font-medium transition-colors ${proMode ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'}`}>
                <Sliders className="h-3 w-3" />专业模式
              </button>
            </div>
          </div>

          <div className="mt-4 grid grid-cols-1 gap-3 sm:grid-cols-3">
            <button type="button" onClick={() => fileInputRef.current?.click()} className="flex flex-col items-center justify-center rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-input)] px-4 py-4 text-center transition-colors hover:border-[var(--accent)]">
              {uploading ? <Loader2 className="h-5 w-5 animate-spin text-[var(--accent)]" /> : <Upload className="h-5 w-5 text-[var(--accent)]" />}
              <span className="mt-2 text-xs font-medium text-[var(--text-primary)]">
                {uploading ? `第 ${uploadMeta.current}/${uploadMeta.total} 路 · ${uploadMeta.pct}%` : '本地分片上传视频/音频'}
              </span>
              <span className="mt-1 text-[11px] text-[var(--text-muted)]">{uploading ? uploadMeta.chunks : 'MP4 / MOV / MKV，多选 ≤100 路'}</span>
            </button>
            <button
              type="button"
              onClick={() => setShowLibraryPicker((v) => !v)}
              className={`flex flex-col items-center justify-center rounded-xl border border-dashed px-4 py-4 text-center transition-colors ${
                showLibraryPicker ? 'border-[var(--accent)] bg-[var(--accent-soft)]' : 'border-[var(--border-strong)] bg-[var(--bg-input)] hover:border-[var(--accent)]'
              }`}
            >
              <FolderOpen className="h-5 w-5 text-[var(--accent)]" />
              <span className="mt-2 text-xs font-medium text-[var(--text-primary)]">{showLibraryPicker ? '收起素材库多选' : '从素材库批量勾选'}</span>
              <span className="mt-1 text-[11px] text-[var(--text-muted)]">已从素材库勾选 {librarySelectedIds.length} 路</span>
            </button>
            <button type="button" onClick={() => srtInputRef.current?.click()} className="flex flex-col items-center justify-center rounded-xl border border-dashed border-[var(--border-subtle)] bg-[var(--bg-input)] px-4 py-4 text-center transition-colors hover:border-[var(--accent)]">
              <FileText className="h-5 w-5 text-[var(--text-secondary)]" />
              <span className="mt-2 text-xs font-medium text-[var(--text-primary)]">{srtName ? `SRT：${srtName}` : '可选导入 SRT 校对字幕'}</span>
              <span className="mt-1 text-[11px] text-[var(--text-muted)]">缺省自动走 Faster-Whisper ASR</span>
            </button>
            <input ref={fileInputRef} type="file" multiple accept="video/*,audio/*" className="hidden" onChange={(e) => void handleVideoFiles(e.target.files)} />
            <input ref={srtInputRef} type="file" accept=".srt,.vtt,.ass" className="hidden" onChange={(e) => void handleSrtFile(e.target.files)} />
          </div>

          {showLibraryPicker && (
            <div className="mt-3">
              <AssetLibraryPicker
                category="video"
                multiple
                selectedIds={librarySelectedIds}
                onMultiSelectChange={handleLibraryMultiChange}
                maxSelect={100}
                gridClassName="grid-cols-2 sm:grid-cols-3 lg:grid-cols-4"
                maxHeightClass="max-h-60"
                emptyText="素材库暂无视频素材，请先本地上传"
              />
            </div>
          )}

          {assets.length > 0 && (
            <div className="mt-4 space-y-2.5">
              <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-[11px]">
                <div className="flex flex-wrap items-center gap-2">
                  <button type="button" onClick={() => toggleAllSelected(true)} className="text-[var(--accent)] hover:underline">全选</button>
                  <button type="button" onClick={() => toggleAllSelected(false)} className="text-[var(--text-secondary)] hover:underline">全不选</button>
                  <span className="text-[var(--text-muted)]">|</span>
                  <span className="text-[var(--text-muted)]">批量设角色：</span>
                  {ROLE_OPTIONS.map((r) => (
                    <button key={r.id} type="button" onClick={() => applyRoleToSelected(r.id)} className="rounded border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-1.5 py-0.5 text-[10px] text-[var(--text-secondary)] hover:border-[var(--accent)] hover:text-[var(--accent)]">
                      {r.label.split(' ')[0]}
                    </button>
                  ))}
                </div>
                <button type="button" onClick={() => setAssets((prev) => prev.filter((a) => a.selected !== false))} className="text-[var(--status-err)] hover:underline">
                  移除未勾选
                </button>
              </div>
              <div className="max-h-60 space-y-1.5 overflow-y-auto pr-1">
                {assets.map((item, idx) => {
                  const checked = item.selected !== false;
                  return (
                    <div key={`${item.asset_id}-${idx}`} className={`flex flex-wrap items-center justify-between gap-2 rounded-xl border px-3 py-2 text-xs transition-colors ${checked ? 'border-[var(--accent-border)] bg-[var(--bg-elevated)]' : 'border-[var(--border-subtle)] bg-[var(--bg-input)] opacity-60'}`}>
                      <div className="flex min-w-0 flex-1 items-center gap-2">
                        <button type="button" aria-label={`勾选素材 ${item.filename}`} onClick={() => setAssets((prev) => prev.map((a, i) => (i === idx ? { ...a, selected: !checked } : a)))} className="text-[var(--accent)]">
                          {checked ? <CheckSquare className="h-4 w-4" /> : <Square className="h-4 w-4 text-[var(--text-muted)]" />}
                        </button>
                        <span className="font-mono text-[10px] text-[var(--text-muted)]">#{idx + 1}</span>
                        <Film className="h-3.5 w-3.5 shrink-0 text-[var(--accent)]" />
                        <span className="truncate font-medium text-[var(--text-primary)]">{item.filename}</span>
                      </div>
                      <div className="flex flex-wrap items-center gap-1.5">
                        <input
                          value={item.label ?? ''}
                          onChange={(e) => setAssets((prev) => prev.map((a, i) => (i === idx ? { ...a, label: e.target.value } : a)))}
                          placeholder="机位/角色标签"
                          className="studio-input w-24 rounded-lg px-2 py-1 text-[11px]"
                        />
                        <select value={item.role} onChange={(e) => setAssets((prev) => prev.map((a, i) => (i === idx ? { ...a, role: e.target.value as SourceAssetRoleV2 } : a)))} className="studio-input rounded-lg px-2 py-1 text-[11px]">
                          {ROLE_OPTIONS.map((r) => <option key={r.id} value={r.id}>{r.label}</option>)}
                        </select>
                        <button type="button" disabled={idx === 0} onClick={() => moveAsset(idx, -1)} className="rounded p-1 text-[var(--text-muted)] hover:text-[var(--text-primary)] disabled:opacity-30"><ArrowUp className="h-3 w-3" /></button>
                        <button type="button" disabled={idx === assets.length - 1} onClick={() => moveAsset(idx, 1)} className="rounded p-1 text-[var(--text-muted)] hover:text-[var(--text-primary)] disabled:opacity-30"><ArrowDown className="h-3 w-3" /></button>
                        <button
                          type="button"
                          onClick={() => {
                            setAssets((prev) => prev.filter((_, i) => i !== idx));
                            setLibrarySelectedIds((prev) => prev.filter((id) => id !== item.asset_id));
                          }}
                          className="rounded-lg p-1 text-[var(--text-muted)] hover:text-[var(--status-err)]"
                        >
                          <Trash2 className="h-3.5 w-3.5" />
                        </button>
                      </div>
                    </div>
                  );
                })}
              </div>
            </div>
          )}
        </div>

        <div className="studio-card rounded-2xl p-5">
          <h2 className="text-sm font-semibold text-[var(--text-primary)]">2. 选择 3 种处理模式与叙事参数</h2>
          <div className="mt-3 grid grid-cols-1 gap-3 md:grid-cols-3">
            {V2_PROCESSING_MODES.map((m) => (
              <button key={m.id} type="button" onClick={() => setMode(m.id)} className={`rounded-xl border p-3.5 text-left transition-colors ${mode === m.id ? 'border-[var(--accent)] bg-[var(--accent-soft)]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] hover:border-[var(--border-strong)]'}`}>
                <div className="flex items-center justify-between gap-2">
                  <span className="text-xs font-semibold text-[var(--text-primary)]">{m.label}</span>
                  <span className="rounded bg-[var(--bg-surface)] px-1.5 py-0.5 font-mono text-[10px] text-[var(--accent)]">{m.badge}</span>
                </div>
                <p className="mt-1.5 text-[11px] leading-relaxed text-[var(--text-secondary)]">{m.desc}</p>
              </button>
            ))}
          </div>

          <div className="mt-4 grid grid-cols-1 gap-3 sm:grid-cols-3">
            <label className="space-y-1 text-xs">
              <span className="font-medium text-[var(--text-secondary)]">工程名称</span>
              <input value={name} onChange={(e) => setName(e.target.value)} placeholder="如：新品发布会多机位切片" className="studio-input w-full rounded-xl px-3 py-2 text-xs" />
            </label>
            <label className="space-y-1 text-xs">
              <span className="font-medium text-[var(--text-secondary)]">内容叙事结构</span>
              <select value={structure} onChange={(e) => setStructure(e.target.value)} className="studio-input w-full rounded-xl px-3 py-2 text-xs">
                {CONTENT_STRUCTURES.map((s) => <option key={s.id} value={s.id}>{s.label}</option>)}
              </select>
            </label>
            <label className="space-y-1 text-xs">
              <span className="font-medium text-[var(--text-secondary)]">默认包装模板</span>
              <select value={templateId} onChange={(e) => setTemplateId(e.target.value)} className="studio-input w-full rounded-xl px-3 py-2 text-xs">
                {templates.map((t) => <option key={t.id} value={t.id}>{t.name} ({t.aspect_ratio})</option>)}
              </select>
            </label>
          </div>

          <div className="mt-3 grid grid-cols-1 gap-3 sm:grid-cols-4">
            <label className="space-y-1 text-xs">
              <span className="font-medium text-[var(--text-secondary)]">单条目标时长 (秒)</span>
              <input type="number" min={10} max={300} value={targetDurationSec} onChange={(e) => setTargetDurationSec(Number(e.target.value))} className="studio-input w-full rounded-xl px-3 py-1.5 text-xs" />
            </label>
            <label className="space-y-1 text-xs">
              <span className="font-medium text-[var(--text-secondary)]">候选切片数量</span>
              <input type="number" min={1} max={12} value={candidateCount} onChange={(e) => setCandidateCount(Number(e.target.value))} className="studio-input w-full rounded-xl px-3 py-1.5 text-xs" />
            </label>
            <label className="space-y-1 text-xs">
              <span className="font-medium text-[var(--text-secondary)]">识别语种</span>
              <select value={langs} onChange={(e) => setLangs(e.target.value)} className="studio-input w-full rounded-xl px-3 py-1.5 text-xs">
                <option value="zh">中文优先 (zh)</option>
                <option value="en">英文 (en)</option>
                <option value="auto">多语种混合</option>
              </select>
            </label>
            <label className="space-y-1 text-xs">
              <span className="font-medium text-[var(--text-secondary)]">高光关键词（可选）</span>
              <input value={topicKeywords} onChange={(e) => setTopicKeywords(e.target.value)} placeholder="逗号分隔关键词" className="studio-input w-full rounded-xl px-3 py-1.5 text-xs" />
            </label>
          </div>

          {proMode && (
            <div className="mt-4 grid grid-cols-1 gap-3 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-4 sm:grid-cols-2">
              <label className="flex items-center justify-between text-xs text-[var(--text-primary)]">
                <span>启用 FFT 多机位音频毫秒对齐</span>
                <input type="checkbox" checked={multicamSync} onChange={(e) => setMulticamSync(e.target.checked)} className="accent-[var(--accent)]" />
              </label>
              <label className="flex items-center justify-between text-xs text-[var(--text-primary)]">
                <span>自动切除气口与长静音停顿</span>
                <input type="checkbox" checked={removeSilences} onChange={(e) => setRemoveSilences(e.target.checked)} className="accent-[var(--accent)]" />
              </label>
              <label className="flex items-center justify-between text-xs text-[var(--text-primary)]">
                <span>无风险高分切片自动审批通过</span>
                <input type="checkbox" checked={autoApproveSafe} onChange={(e) => setAutoApproveSafe(e.target.checked)} className="accent-[var(--accent)]" />
              </label>
              <label className="space-y-1 text-xs">
                <span className="text-[var(--text-secondary)]">输出画幅 / 分辨率</span>
                <div className="flex gap-2">
                  <select value={aspectRatio} onChange={(e) => setAspectRatio(e.target.value)} className="studio-input flex-1 rounded-lg px-2 py-1 text-xs">
                    <option value="16:9">16:9 横屏</option>
                    <option value="9:16">9:16 竖屏</option>
                    <option value="1:1">1:1 方形</option>
                  </select>
                  <select value={resolution} onChange={(e) => setResolution(e.target.value)} className="studio-input flex-1 rounded-lg px-2 py-1 text-xs">
                    <option value="1080p">1080P</option>
                    <option value="4k">4K 超清</option>
                    <option value="720p">720P 极速</option>
                  </select>
                </div>
              </label>
              <label className="space-y-1 text-xs sm:col-span-2">
                <span className="text-[var(--text-secondary)]">高光语义阈值：{highlightThreshold.toFixed(2)}</span>
                <input type="range" min={0.5} max={0.95} step={0.05} value={highlightThreshold} onChange={(e) => setHighlightThreshold(Number(e.target.value))} className="w-full accent-[var(--accent)]" />
              </label>
            </div>
          )}
        </div>
      </SplitScrollPane>

      <SplitScrollPane as="aside" className="space-y-4 lg:col-span-4">
        <div className="studio-card rounded-2xl p-5">
          <div className="flex items-center justify-between gap-2">
            <span className="inline-flex items-center gap-1.5 text-xs font-semibold text-[var(--text-primary)]">
              <Sparkles className="h-4 w-4 text-[var(--accent)]" />
              <span>Local-First 一键智能分析</span>
            </span>
            <span className="inline-flex items-center gap-1 rounded-full bg-[var(--status-ok-soft)] px-2 py-0.5 font-mono text-[10px] font-medium text-[var(--status-ok)]">
              <Cpu className="h-3 w-3" />本机 Qwen3.8
            </span>
          </div>

          <div className="mt-3 space-y-2">
            {ANALYZE_STAGES.map((st, idx) => {
              const reached = activeTask ? pct >= st.threshold : false;
              const isDone = activeTask?.status === 'completed';
              return (
                <div key={st.key} className={`flex items-center justify-between rounded-lg px-3 py-2 text-xs ${isDone || reached ? 'bg-[var(--accent-soft)] text-[var(--accent)]' : 'bg-[var(--bg-elevated)] text-[var(--text-secondary)]'}`}>
                  <span>{st.label}</span>
                  <span className="font-mono text-[10px]">{isDone || reached ? '就绪' : `步骤 ${idx + 1}/4`}</span>
                </div>
              );
            })}
          </div>

          {activeTask && (
            <div className="mt-3 space-y-2 rounded-xl border border-[var(--accent-border)] bg-[var(--bg-elevated)] p-3">
              <div className="flex items-center justify-between text-xs">
                <span className="font-medium text-[var(--text-primary)]">{activeTask.stage || '正在分析...'}</span>
                <span className="font-mono font-semibold text-[var(--accent)]">{pct}%</span>
              </div>
              <div className="h-1.5 w-full overflow-hidden rounded-full bg-[var(--bg-input)]">
                <div className="h-full rounded-full bg-[var(--accent)] transition-all duration-300" style={{ width: `${pct}%` }} />
              </div>
              <div className="flex items-center justify-between font-mono text-[10px] text-[var(--text-muted)]">
                <span>状态：{activeTask.status}</span>
                <span>{activeTask.seg_idx && activeTask.seg_total ? `分块 ${activeTask.seg_idx}/${activeTask.seg_total}` : '本地直连推理'}</span>
              </div>
            </div>
          )}

          {notice && (
            <p className={`mt-3 rounded-lg px-3 py-2 text-xs ${notice.ok ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]'}`}>
              {notice.text}
            </p>
          )}

          <button type="button" disabled={submitting || uploading} onClick={() => void handleSubmit()} className="mt-4 inline-flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--accent)] px-4 py-2.5 text-xs font-semibold text-[var(--accent-fg)] transition-colors hover:bg-[var(--accent-hover)] disabled:opacity-60">
            {submitting ? <Loader2 className="h-4 w-4 animate-spin" /> : <Wand2 className="h-4 w-4" />}
            <span>{submitting ? '正在创建工程并分块分析...' : 'Local-First 一键智能分析'}</span>
            <PointsCostBadge pricingKey="clip_analyze" variant="on-accent" />
          </button>

          {activeProject && (
            <button type="button" onClick={() => onOpenTasks?.(activeProject.id)} className="mt-2.5 inline-flex w-full items-center justify-center gap-1.5 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] py-2 text-xs font-semibold text-[var(--accent)] hover:bg-[var(--accent)] hover:text-[var(--accent-fg)] transition-colors">
              进入帧级审片工作台（{activeProject.candidates?.length ?? activeProject.candidate_count ?? 0} 条候选） →
            </button>
          )}
        </div>

        <div className="studio-card rounded-2xl p-5">
          <div className="flex items-center justify-between gap-2">
            <span className="inline-flex items-center gap-1.5 text-xs font-semibold text-[var(--text-primary)]">
              <Activity className="h-4 w-4 text-[var(--accent)]" />
              <span>多机位同步偏移分析</span>
            </span>
            <span className="font-mono text-[10px] text-[var(--text-muted)]">FFT ±10s</span>
          </div>
          {syncOffsets.length > 0 ? (
            <div className="mt-3 space-y-2">
              {syncOffsets.map((tr, i) => (
                <div key={`${tr.filename || tr.track_name || i}`} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-2.5 text-xs">
                  <div className="flex items-center justify-between gap-2">
                    <span className="truncate font-medium text-[var(--text-primary)]">#{tr.track_index ?? i + 1} {tr.filename || tr.track_name || '辅机位'}</span>
                    <span className={`font-mono text-[11px] font-semibold ${tr.is_valid === false ? 'text-[var(--status-err)]' : 'text-[var(--accent)]'}`}>
                      {tr.offset_ms > 0 ? `+${tr.offset_ms}` : tr.offset_ms} ms
                    </span>
                  </div>
                  <div className="mt-1 flex items-center justify-between text-[10px] text-[var(--text-muted)]">
                    <span>置信度 {Math.round((tr.confidence ?? 0) * 100)}%</span>
                    <span>{tr.error ? tr.error : tr.is_valid === false ? '偏移置信度偏低' : '已毫秒对齐'}</span>
                  </div>
                </div>
              ))}
            </div>
          ) : (
            <p className="mt-2.5 text-xs leading-relaxed text-[var(--text-muted)]">
              {selectedAssets.length >= 2
                ? `已备妥 ${selectedAssets.length} 路素材（第 1 路为主参考轨），点击分析后将在此展示每路机位毫秒偏移与声纹置信度。`
                : '导入并勾选 ≥2 路多机位素材后，可在此实时查看音频互相关毫秒偏移与置信度分析结果。'}
            </p>
          )}
        </div>
      </SplitScrollPane>
    </SplitScrollGrid>
  );
};
