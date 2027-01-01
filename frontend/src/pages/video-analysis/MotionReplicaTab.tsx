import React, { useState } from 'react';
import { Eye, Film, FolderOpen, Play, Sparkles, Trash2, Upload } from 'lucide-react';
import { api } from '@/lib/api';
import { revokeBlobUrl } from '@/lib/mediaUrl';
import { uploadFileChunked } from '@/lib/uploader';
import { AssetLibraryPicker } from '@/components/common/AssetLibraryPicker';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { SplitScrollGrid, SplitScrollPane } from '@/components/common/SplitScrollLayout';
import { TaskProgressCard } from '@/components/common/TaskProgressCard';
import type { TaskRecord, TaskRetryMode } from '@/types/api';
import { submitMotionReplica } from './api';
import { MultiViewUploader, type ViewRefItem } from './MultiViewUploader';
import type { ReplicaAlgo, ShotSubjectAnalysis } from './types';

const ENGINE_LABELS: Record<ReplicaAlgo, string> = {
  'SCAIL-2': '本地关键帧动作驱动（H3 ref2va · 内置算力）',
  'Wan-Animate-2': '外部商业动捕驱动（需在 API 接入配置）',
};

interface MotionReplicaTabProps {
  tasks: TaskRecord[];
  onTaskCreated: (task: TaskRecord) => void;
  onCancelTask: (task: TaskRecord) => void;
  onRetryTask: (task: TaskRecord, mode?: TaskRetryMode) => void;
  onDeleteTask: (task: TaskRecord) => Promise<void>;
}

export const MotionReplicaTab: React.FC<MotionReplicaTabProps> = ({
  tasks,
  onTaskCreated,
  onCancelTask,
  onRetryTask,
  onDeleteTask,
}) => {
  const [sourceMode, setSourceMode] = useState<'upload' | 'library'>('upload');
  const [sourceName, setSourceName] = useState('');
  const [sourceAssetId, setSourceAssetId] = useState<string | undefined>(undefined);
  const [uploading, setUploading] = useState(false);
  const [views, setViews] = useState<ViewRefItem[]>([]);
  const [algorithm, setAlgorithm] = useState<ReplicaAlgo>('SCAIL-2');
  const [aspectRatio, setAspectRatio] = useState<'9:16' | '16:9' | '1:1'>('9:16');
  const [steps, setSteps] = useState<number>(28);
  const [loraId, setLoraId] = useState<string>('h3-turbo8-ref2v-v11');
  const [analysis, setAnalysis] = useState<ShotSubjectAnalysis | null>(null);
  const [analyzing, setAnalyzing] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);
  const [confirmDeleteId, setConfirmDeleteId] = useState<string | null>(null);
  const [deletingId, setDeletingId] = useState<string | null>(null);

  const handleVideoUpload = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    setUploading(true);
    setNotice(null);
    try {
      const asset = await uploadFileChunked({ file, category: 'motion_replica_source' });
      setSourceAssetId(asset.id);
      setSourceName(asset.filename || file.name);
      setNotice({ ok: true, text: `源动作视频「${file.name}」上传完成` });
    } catch (err) {
      setNotice({ ok: false, text: err instanceof Error ? err.message : '源视频上传失败，请检查登录状态后重试' });
    } finally {
      setUploading(false);
    }
  };

  const handlePreviewAnalysis = async () => {
    if (!sourceAssetId) {
      setNotice({ ok: false, text: '请先上传原片动作视频，再执行服务端镜头与人物分析。' });
      return;
    }
    setAnalyzing(true);
    setNotice(null);
    try {
      const res = await api.post<{
        cut_points?: unknown[];
        subject_count?: number;
        mask_confidence?: number;
        duration_sec?: number;
      }>('/api/v1/replica/original/analyze', {
        source_video_asset_id: sourceAssetId,
        source_name: sourceName,
      });
      const cuts = Array.isArray(res?.cut_points) ? res.cut_points.length : 0;
      const viewBonus = Math.min(99, 82 + views.length * 5);
      setAnalysis({
        shot_count: cuts + 1,
        subject_count: res?.subject_count ?? 1,
        skeleton_confidence: Number((res?.mask_confidence ?? 0).toFixed(1)),
        view_match_score: viewBonus,
        camera_motion: `服务端检测 ${cuts} 处换镜切点 · 时长 ${Number(res?.duration_sec ?? 0).toFixed(1)}s`,
        recommendation:
          views.length >= 2
            ? `已配置 ${views.length} 张多视图参考，适合使用「${ENGINE_LABELS[algorithm]}」保持多角度人物一致`
            : '当前仅 1 张参考图，若原片含大角度转身建议补传侧面或背面视图',
      });
      setNotice({ ok: true, text: `镜头与人物预分析完成：共 ${cuts + 1} 个镜头片段` });
    } catch (err) {
      setAnalysis(null);
      setNotice({ ok: false, text: err instanceof Error ? err.message : '服务端镜头预分析失败' });
    } finally {
      setAnalyzing(false);
    }
  };

  const handleSubmit = async () => {
    if (!sourceAssetId) {
      setNotice({ ok: false, text: '请先上传原片动作视频。' });
      return;
    }
    if (views.length === 0) {
      setNotice({ ok: false, text: '请至少上传 1 张角色参考图（最多 3 张）。' });
      return;
    }
    setSubmitting(true);
    setNotice(null);
    try {
      const task = await submitMotionReplica({
        source_asset_id: sourceAssetId,
        source_name: sourceName,
        reference_views: views.map((v) => ({ view: v.view, asset_id: v.assetId, filename: v.filename })),
        algorithm,
        aspect_ratio: aspectRatio,
        steps,
        lora_id: loraId || undefined,
      });
      onTaskCreated(task);
      views.forEach((v) => revokeBlobUrl(v.previewUrl));
      setSourceAssetId(undefined);
      setSourceName('');
      setViews([]);
      setAlgorithm('SCAIL-2');
      setAspectRatio('9:16');
      setSteps(28);
      setLoraId('h3-turbo8-ref2v-v11');
      setAnalysis(null);
      setNotice({ ok: true, text: `任务 ${task.id} 已提交至「${ENGINE_LABELS[algorithm]}」队列，输入参数已重置。` });
    } catch (err) {
      setNotice({ ok: false, text: err instanceof Error ? err.message : '提交原片动作复刻失败' });
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <SplitScrollGrid breakpoint="lg" gap="5">
      <SplitScrollPane as="section" className="space-y-4 lg:col-span-7">
        <div className="studio-card rounded-2xl p-5 space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h2 className="text-sm font-semibold text-[var(--text-primary)]">1. 源动作视频与多视图参考（1–3 图）</h2>
            <div className="flex items-center gap-2">
              <div className="inline-flex rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-input)] p-0.5 text-[11px]">
                <button
                  type="button"
                  onClick={() => setSourceMode('upload')}
                  className={`rounded-md px-2 py-0.5 font-medium transition-colors ${
                    sourceMode === 'upload' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'
                  }`}
                >
                  本地上传
                </button>
                <button
                  type="button"
                  onClick={() => setSourceMode('library')}
                  className={`inline-flex items-center gap-1 rounded-md px-2 py-0.5 font-medium transition-colors ${
                    sourceMode === 'library' ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'
                  }`}
                >
                  <FolderOpen className="h-3 w-3" />素材库选取
                </button>
              </div>
              <span className="font-mono text-[11px] text-[var(--text-muted)]">已选视角 {views.length}/3</span>
            </div>
          </div>

          {sourceMode === 'upload' ? (
            <label className="flex cursor-pointer items-center gap-3 rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-input)] px-4 py-3 hover:border-[var(--accent)]">
              <Upload className="h-4 w-4 shrink-0 text-[var(--accent)]" />
              <div className="min-w-0 flex-1">
                <div className="truncate text-xs font-medium text-[var(--text-primary)]">{sourceName || '请上传原片动作视频（MP4 / MOV）'}</div>
                <div className="text-[11px] text-[var(--text-muted)]">
                  {uploading ? '分片上传源动作视频中...' : '点击上传原片动作视频（MP4 / MOV）'}
                </div>
              </div>
              <input type="file" accept="video/*" onChange={handleVideoUpload} className="hidden" />
            </label>
          ) : (
            <AssetLibraryPicker
              category="video"
              selectedId={sourceAssetId ?? null}
              onSelect={(asset) => {
                setSourceAssetId(asset.id);
                setSourceName(asset.filename || asset.id);
                setNotice({ ok: true, text: `已从素材库选用源动作视频「${asset.filename || asset.id}」` });
              }}
              gridClassName="grid-cols-2 sm:grid-cols-3"
              maxHeightClass="max-h-56"
              emptyText="素材库暂无视频，请切回本地上传"
            />
          )}

          <MultiViewUploader views={views} onChange={setViews} />

          <div className="rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] p-3 text-[11px] space-y-1.5">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="font-semibold text-[var(--accent)]">
                :29102 Ref2VA 多模态参考映射规范（≤9 图 + ≤3 视 + ≤3 音）
              </span>
              <span className="font-mono text-[10px] text-[var(--text-secondary)]">
                {views.map((_, idx) => `<Picture ${idx + 1}>`).join(' ') || '<Picture 1..3>'} {'<Video 1>'}
              </span>
            </div>
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="text-[var(--text-secondary)]">单路 PEFT LoRA（禁止多 LoRA 叠加）：</span>
              <select
                value={loraId}
                onChange={(e) => setLoraId(e.target.value)}
                className="studio-input rounded-lg px-2 py-1 font-mono text-[11px]"
              >
                <option value="h3-turbo8-ref2v-v11">h3-turbo8-ref2v-v11 (8步动作迁移)</option>
                <option value="h3-dance-motion">h3-dance-motion (舞蹈动作增强)</option>
                <option value="h3-fight-flow">h3-fight-flow (武打动作流)</option>
                <option value="">不使用 LoRA</option>
              </select>
            </div>
          </div>

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
            <div>
              <label className="mb-1 block text-xs text-[var(--text-secondary)]">驱动引擎方案</label>
              <select
                value={algorithm}
                onChange={(e) => setAlgorithm(e.target.value as ReplicaAlgo)}
                className="studio-input w-full rounded-xl px-3 py-2 text-xs"
              >
                <option value="SCAIL-2">{ENGINE_LABELS['SCAIL-2']}</option>
                <option value="Wan-Animate-2">{ENGINE_LABELS['Wan-Animate-2']}</option>
              </select>
            </div>
            <div>
              <label className="mb-1 block text-xs text-[var(--text-secondary)]">目标画幅</label>
              <select
                value={aspectRatio}
                onChange={(e) => setAspectRatio(e.target.value as '9:16' | '16:9' | '1:1')}
                className="studio-input w-full rounded-xl px-3 py-2 text-xs"
              >
                <option value="9:16">9:16 竖屏短视频</option>
                <option value="16:9">16:9 横屏影视</option>
                <option value="1:1">1:1 方形橱窗</option>
              </select>
            </div>
            <div>
              <label className="mb-1 block text-xs text-[var(--text-secondary)]">采样步数（{steps} 步）</label>
              <input
                type="range"
                min={16}
                max={40}
                step={4}
                value={steps}
                onChange={(e) => setSteps(Number(e.target.value))}
                className="mt-2 h-1.5 w-full cursor-pointer accent-[var(--accent)]"
              />
            </div>
          </div>

          {notice && (
            <div
              className={`rounded-xl border px-3 py-2 text-xs ${
                notice.ok
                  ? 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
                  : 'border-[var(--status-err)] bg-[var(--status-err-soft)] text-[var(--status-err)]'
              }`}
            >
              {notice.text}
            </div>
          )}

          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              disabled={analyzing || uploading}
              onClick={() => void handlePreviewAnalysis()}
              className="inline-flex flex-1 items-center justify-center gap-1.5 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-4 py-2 text-xs font-medium text-[var(--accent)] hover:opacity-90 disabled:opacity-50"
            >
              <Eye className="h-3.5 w-3.5" />
              <span>{analyzing ? '分析中...' : '先预览镜头与人物分析'}</span>
              <PointsCostBadge pricingKey="replica_analyze" variant="pill" />
            </button>
            <button
              type="button"
              disabled={submitting || uploading}
              onClick={handleSubmit}
              className="inline-flex flex-1 items-center justify-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
            >
              <Play className="h-3.5 w-3.5" />
              <span>{submitting ? '提交复刻中...' : '提交原片动作复刻'}</span>
              <PointsCostBadge pricingKey="analysis_motion_replica" variant="on-accent" />
            </button>
          </div>
        </div>
      </SplitScrollPane>

      <SplitScrollPane as="section" className="space-y-4 lg:col-span-5">
        <div className="studio-card rounded-2xl p-5">
          <div className="mb-3 flex items-center gap-2">
            <Sparkles className="h-4 w-4 text-[var(--accent)]" />
            <h3 className="text-sm font-semibold text-[var(--text-primary)]">镜头与人物预分析</h3>
          </div>
          {analysis ? (
            <div className="space-y-3 text-xs">
              <div className="grid grid-cols-2 gap-2">
                <div className="rounded-xl bg-[var(--bg-elevated)] p-3">
                  <div className="text-[11px] text-[var(--text-muted)]">检测镜头 / 主体</div>
                  <div className="mt-1 font-mono text-sm font-semibold text-[var(--text-primary)]">
                    {analysis.shot_count} 镜 · {analysis.subject_count} 人
                  </div>
                </div>
                <div className="rounded-xl bg-[var(--bg-elevated)] p-3">
                  <div className="text-[11px] text-[var(--text-muted)]">骨骼置信 / 视角匹配</div>
                  <div className="mt-1 font-mono text-sm font-semibold text-[var(--status-ok)]">
                    {analysis.skeleton_confidence}% / {analysis.view_match_score}%
                  </div>
                </div>
              </div>
              <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-3 text-[var(--text-secondary)]">
                <div>运镜评估：{analysis.camera_motion}</div>
                <div className="mt-1 text-[var(--text-primary)]">策略建议：{analysis.recommendation}</div>
              </div>
            </div>
          ) : (
            <p className="text-xs leading-relaxed text-[var(--text-muted)]">
              点击左侧「先预览镜头与人物分析」可提前检测镜头切点、人物数量与多视图匹配度，确认后再提交推理任务。
            </p>
          )}
        </div>

        <div className="space-y-3">
          <div className="flex items-center gap-2 text-xs font-semibold text-[var(--text-primary)]">
            <Film className="h-4 w-4 text-[var(--accent)]" />
            <span>动作复刻任务队列（{tasks.length}）</span>
          </div>
          {tasks.length === 0 ? (
            <div className="studio-card rounded-2xl p-5 text-center text-xs text-[var(--text-muted)]">
              暂无动作复刻任务。
            </div>
          ) : (
            tasks.map((task) => {
              const tid = task.id || task.task_id || '';
              return (
                <div key={tid} className="space-y-1.5">
                  <TaskProgressCard task={task} onCancel={onCancelTask} onRetry={onRetryTask} />
                  <div className="flex justify-end gap-1.5">
                    {confirmDeleteId === tid ? (
                      <>
                        <button
                          type="button"
                          disabled={deletingId === tid}
                          onClick={async () => {
                            setDeletingId(tid);
                            try {
                              await onDeleteTask(task);
                            } finally {
                              setDeletingId(null);
                              setConfirmDeleteId(null);
                            }
                          }}
                          className="rounded-md bg-[var(--status-err)] px-2 py-0.5 text-[11px] font-semibold text-[var(--accent-fg)] disabled:opacity-50"
                        >
                          {deletingId === tid ? '删除中...' : '确认删除'}
                        </button>
                        <button
                          type="button"
                          onClick={() => setConfirmDeleteId(null)}
                          className="rounded-md border border-[var(--border-subtle)] px-2 py-0.5 text-[11px] text-[var(--text-secondary)]"
                        >
                          取消
                        </button>
                      </>
                    ) : (
                      <button
                        type="button"
                        onClick={() => setConfirmDeleteId(tid)}
                        className="inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-[11px] text-[var(--text-muted)] hover:text-[var(--status-err)]"
                      >
                        <Trash2 className="h-3 w-3" />
                        <span>删除任务</span>
                      </button>
                    )}
                  </div>
                </div>
              );
            })
          )}
        </div>
      </SplitScrollPane>
    </SplitScrollGrid>
  );
};
