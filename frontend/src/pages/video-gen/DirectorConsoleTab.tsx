import React, { useMemo, useState } from 'react';
import { BookmarkPlus, CheckCircle2, Clapperboard, Film, Loader2, Plus, RefreshCw } from 'lucide-react';
import { TaskProgressCard } from '@/components/common/TaskProgressCard';
import { api } from '@/lib/api';
import type { MentionOption, TaskRecord } from '@/types/api';
import { CommonAssetsBar } from './CommonAssetsBar';
import { createDefaultSegment } from './constants';
import { DirectorSegmentCard } from './DirectorSegmentCard';
import { DirectorToolbarCard } from './DirectorToolbarCard';
import { SaveDirectorPackModal } from './SaveDirectorPackModal';
import type {
  CommonAssetsState,
  DirectorEnhancements,
  DirectorMode,
  DirectorSegment,
  DirectorWorkflowId,
} from './types';

interface DirectorConsoleTabProps {
  title: string;
  mode: DirectorMode;
  workflowId: DirectorWorkflowId;
  aspectRatio: string;
  segments: DirectorSegment[];
  baseMentions: MentionOption[];
  directorTasks?: TaskRecord[];
  onRefreshTasks?: () => void;
  onDeleteTask?: (task: TaskRecord) => Promise<void>;
  onTitleChange: (v: string) => void;
  onModeChange: (m: DirectorMode) => void;
  onWorkflowChange: (w: DirectorWorkflowId) => void;
  onAspectRatioChange: (r: string) => void;
  onSegmentsChange: (next: DirectorSegment[]) => void;
  onSubmitted: (task: TaskRecord) => void;
}

/** 全功能导演台：6 模式 + 公共多模态素材 + 分段 ≤10s 红框校验 + 24fps 帧数统计 + 导演包保存 */
export const DirectorConsoleTab: React.FC<DirectorConsoleTabProps> = ({
  title,
  mode,
  workflowId,
  aspectRatio,
  segments,
  baseMentions,
  directorTasks = [],
  onRefreshTasks,
  onDeleteTask,
  onTitleChange,
  onModeChange,
  onWorkflowChange,
  onAspectRatioChange,
  onSegmentsChange,
  onSubmitted,
}) => {
  const [assets, setAssets] = useState<CommonAssetsState>({ images: [], videos: [], audios: [] });
  const [enhancements, setEnhancements] = useState<DirectorEnhancements>({
    qualityEnhance: true,
    audioSync: true,
    deflicker: true,
    antiCrop: false,
  });
  const [submitting, setSubmitting] = useState(false);
  const [packModalOpen, setPackModalOpen] = useState(false);
  const [notice, setNotice] = useState<{ kind: 'ok' | 'err'; text: string } | null>(null);

  const combinedMentions = useMemo<MentionOption[]>(() => {
    const commonOpts: MentionOption[] = [
      ...assets.images.map((a, i) => ({ id: a.assetId || a.id, type: 'asset' as const, label: `公共图${i + 1}·${a.name}`, subtitle: '导演台共享图' })),
      ...assets.videos.map((a, i) => ({ id: a.assetId || a.id, type: 'motion' as const, label: `参考视频${i + 1}·${a.name}`, subtitle: '导演台共享视频' })),
      ...assets.audios.map((a, i) => ({ id: a.assetId || a.id, type: 'voice' as const, label: `参考音频${i + 1}·${a.name}`, subtitle: '导演台共享音频' })),
    ];
    return [...commonOpts, ...baseMentions];
  }, [assets, baseMentions]);

  const activeSegments = useMemo(() => segments.filter((s) => s.enabled), [segments]);
  const hasInvalidDuration = useMemo(() => activeSegments.some((s) => s.durationSec > 10 || s.durationSec < 1), [activeSegments]);
  const totalSec = useMemo(() => activeSegments.reduce((acc, s) => acc + Math.max(0, s.durationSec), 0), [activeSegments]);
  const totalFrames = Math.round(totalSec * 24);

  const moveSegment = (idx: number, delta: -1 | 1) => {
    const target = idx + delta;
    if (target < 0 || target >= segments.length) return;
    const next = [...segments];
    [next[idx], next[target]] = [next[target], next[idx]];
    onSegmentsChange(next);
  };

  const handleSubmit = async () => {
    if (activeSegments.length === 0 || hasInvalidDuration) return;
    setSubmitting(true);
    setNotice(null);
    try {
      const payload = {
        title: title.trim() || `导演台多段工程 (${activeSegments.length} 段)`,
        workflow_id: workflowId,
        common_params: {
          image_asset_ids: assets.images.map((a) => a.assetId).filter(Boolean),
          video_asset_ids: assets.videos.map((a) => a.assetId).filter(Boolean),
          audio_asset_ids: assets.audios.map((a) => a.assetId).filter(Boolean),
          aspect_ratio: aspectRatio,
          fps: 24,
          sound_mode: enhancements.audioSync ? 'generate' : 'mute',
          self_lift: enhancements.qualityEnhance,
          semantic_bridge: enhancements.deflicker ? 0.5 : 0,
          face_refine: enhancements.qualityEnhance,
          anti_crop: enhancements.antiCrop,
          clean_vram: true,
        },
        segments: activeSegments.map((s, idx) => ({
          index: idx + 1,
          enabled: true,
          mode,
          duration_sec: s.durationSec,
          prompt: [s.shotSize, s.cameraMovement, s.prompt.trim()].filter(Boolean).join('，'),
          chain_last_frame: idx > 0,
        })),
      };
      const res = await api.post<{ task?: TaskRecord; task_id?: string }>('/api/v1/videos/director/submit', payload);
      onSubmitted(
        res.task ?? {
          id: res.task_id || `tsk_dir_${Date.now()}`,
          module: 'video',
          sub_mode: `director_${workflowId.toLowerCase()}`,
          title: payload.title,
          status: 'segmented',
          progress: 5,
          seg_idx: 1,
          seg_total: activeSegments.length,
          stage: `${workflowId} 多段导演流水线已提交`,
          params_snapshot: payload,
        },
      );
      setNotice({ kind: 'ok', text: `已提交 ${activeSegments.length} 段导演台渲染任务（总计 ${totalSec}s / ${totalFrames} 帧）` });
    } catch (err) {
      setNotice({ kind: 'err', text: err instanceof Error ? err.message : '提交导演台任务失败' });
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="space-y-4">
      <DirectorToolbarCard
        title={title}
        mode={mode}
        workflowId={workflowId}
        aspectRatio={aspectRatio}
        enhancements={enhancements}
        onTitleChange={onTitleChange}
        onModeChange={onModeChange}
        onWorkflowChange={onWorkflowChange}
        onAspectRatioChange={onAspectRatioChange}
        onEnhancementsChange={(patch) => setEnhancements((p) => ({ ...p, ...patch }))}
      />

      <CommonAssetsBar assets={assets} onChange={setAssets} />

      <div className="space-y-3">
        <div className="flex items-center justify-between">
          <h3 className="text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)]">
            分段分镜轨道（单段强制 ≤10s · 24fps）
          </h3>
          <button
            type="button"
            onClick={() => onSegmentsChange([...segments, createDefaultSegment(segments.length + 1)])}
            className="inline-flex items-center gap-1 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-1 text-xs font-semibold text-[var(--accent)]"
          >
            <Plus className="h-3.5 w-3.5" />
            <span>新增分段</span>
          </button>
        </div>

        {segments.map((seg, idx) => (
          <DirectorSegmentCard
            key={seg.id}
            segment={seg}
            index={idx}
            total={segments.length}
            mentionOptions={combinedMentions}
            onChange={(patch) => onSegmentsChange(segments.map((s) => (s.id === seg.id ? { ...s, ...patch } : s)))}
            onMove={(delta) => moveSegment(idx, delta)}
            onDelete={() => onSegmentsChange(segments.filter((s) => s.id !== seg.id))}
          />
        ))}
      </div>

      {/* 导演台成品与渲染任务队列（常驻呈现，已完成卡片内置高清播放与一键下载） */}
      <section className="space-y-3 pt-1">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap items-center gap-2">
            <h3 className="text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)]">
              导演台成品与渲染队列 ({directorTasks.length})
            </h3>
            {directorTasks.length > 0 && (
              <span className="rounded-full bg-[var(--status-ok-soft)] px-2 py-0.5 font-mono text-[11px] font-medium text-[var(--status-ok)]">
                已完成 {directorTasks.filter((t) => t.status === 'completed').length}
              </span>
            )}
          </div>
          {onRefreshTasks && (
            <button
              type="button"
              onClick={onRefreshTasks}
              className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1 text-xs text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
            >
              <RefreshCw className="h-3.5 w-3.5" />
              <span>刷新队列</span>
            </button>
          )}
        </div>

        {directorTasks.length === 0 ? (
          <div className="studio-card flex flex-col items-center justify-center rounded-2xl px-6 py-10 text-center">
            <div className="flex h-10 w-10 items-center justify-center rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--accent)]">
              <Film className="h-5 w-5" />
            </div>
            <p className="mt-2.5 text-sm font-semibold text-[var(--text-primary)]">暂无导演台成品与渲染任务</p>
            <p className="mt-1 max-w-md text-xs text-[var(--text-secondary)]">
              配置上方分段分镜轨道并点击「提交全功能导演台渲染」后，多段串联成片将在此实时追踪、在线播放与一键下载。
            </p>
          </div>
        ) : (
          <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
            {directorTasks.map((t) => (
              <TaskProgressCard
                key={t.id || t.task_id}
                task={t}
                onCancel={async (task) => {
                  try {
                    await api.post(`/api/v1/tasks/${encodeURIComponent(task.id || task.task_id || '')}/cancel`);
                  } finally {
                    onRefreshTasks?.();
                  }
                }}
                onRetry={async (task) => {
                  try {
                    await api.post(`/api/v1/tasks/${encodeURIComponent(task.id || task.task_id || '')}/retry`);
                  } finally {
                    onRefreshTasks?.();
                  }
                }}
                onDelete={onDeleteTask}
              />
            ))}
          </div>
        )}
      </section>

      {/* 吸底统计与提交栏（带实色底栏与下裙，彻底覆盖滚动容器底部 pb-12 防下方分段卡片透字） */}
      <div className="sticky bottom-0 z-20 -mx-4 bg-[var(--bg-canvas)] px-4 pt-2 pb-3 lg:-mx-8 lg:px-8">
        <div aria-hidden="true" className="pointer-events-none absolute inset-x-0 top-full h-14 bg-[var(--bg-canvas)]" />
        <div className="studio-card flex flex-wrap items-center justify-between gap-3 rounded-2xl px-4 py-3 shadow-[var(--shadow-popover)]">
          <div className="flex flex-wrap items-center gap-4 text-xs">
            <span className="font-mono text-[var(--text-primary)]">
              启用分段 <strong>{activeSegments.length}</strong>/{segments.length}
            </span>
            <span className="font-mono text-[var(--text-primary)]">
              总时长 <strong>{totalSec}s</strong>
            </span>
            <span className="font-mono text-[var(--accent)]">
              总帧数 <strong>{totalFrames}</strong> 帧 (24fps)
            </span>
            {hasInvalidDuration && (
              <span className="font-medium text-[var(--status-err)]">存在超 10s 分段，请修正后提交</span>
            )}
            {notice && (
              <span className={`inline-flex items-center gap-1 font-medium ${notice.kind === 'ok' ? 'text-[var(--status-ok)]' : 'text-[var(--status-err)]'}`}>
                {notice.kind === 'ok' && <CheckCircle2 className="h-3.5 w-3.5" />}
                <span>{notice.text}</span>
              </span>
            )}
          </div>

          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={() => setPackModalOpen(true)}
              className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-2 text-xs font-semibold text-[var(--text-primary)] hover:border-[var(--accent)]"
            >
              <BookmarkPlus className="h-3.5 w-3.5 text-[var(--accent)]" />
              <span>保存为导演包</span>
            </button>
            <button
              type="button"
              disabled={submitting || activeSegments.length === 0 || hasInvalidDuration}
              onClick={() => void handleSubmit()}
              className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-45"
            >
              {submitting ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Clapperboard className="h-3.5 w-3.5" />}
              <span>提交全功能导演台渲染</span>
            </button>
          </div>
        </div>
      </div>

      <SaveDirectorPackModal
        open={packModalOpen}
        defaultName={title || '未命名导演包'}
        mode={mode}
        workflowId={workflowId}
        aspectRatio={aspectRatio}
        enhancements={enhancements}
        assets={assets}
        segments={segments}
        onClose={() => setPackModalOpen(false)}
        onSaved={(name) => setNotice({ kind: 'ok', text: `导演包「${name}」已保存至提示词库` })}
      />
    </div>
  );
};
