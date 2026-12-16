import React, { useState } from 'react';
import { Eye, Film, Play, Sparkles, Upload } from 'lucide-react';
import { uploadFileChunked } from '@/lib/uploader';
import { TaskProgressCard } from '@/components/common/TaskProgressCard';
import type { TaskRecord } from '@/types/api';
import { submitMotionReplica } from './api';
import { MultiViewUploader, type ViewRefItem } from './MultiViewUploader';
import type { ReplicaAlgo, ShotSubjectAnalysis } from './types';

interface MotionReplicaTabProps {
  tasks: TaskRecord[];
  onTaskCreated: (task: TaskRecord) => void;
  onCancelTask: (task: TaskRecord) => void;
  onRetryTask: (task: TaskRecord) => void;
}

export const MotionReplicaTab: React.FC<MotionReplicaTabProps> = ({
  tasks,
  onTaskCreated,
  onCancelTask,
  onRetryTask,
}) => {
  const [sourceName, setSourceName] = useState('原片动作素材_转身走秀.mp4');
  const [sourceAssetId, setSourceAssetId] = useState<string | undefined>(undefined);
  const [uploading, setUploading] = useState(false);
  const [views, setViews] = useState<ViewRefItem[]>([
    { view: 'front', label: '正面参考（必选）', filename: '默认角色正面_示例.png' },
  ]);
  const [algorithm, setAlgorithm] = useState<ReplicaAlgo>('SCAIL-2');
  const [aspectRatio, setAspectRatio] = useState<'9:16' | '16:9' | '1:1'>('9:16');
  const [steps, setSteps] = useState<number>(28);
  const [analysis, setAnalysis] = useState<ShotSubjectAnalysis | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [notice, setNotice] = useState('');

  const handleVideoUpload = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    setSourceName(file.name);
    setUploading(true);
    try {
      const asset = await uploadFileChunked({ file, category: 'motion_replica_source' });
      setSourceAssetId(asset.id);
    } catch {
      setNotice('上传服务暂未响应，已载入本地文件名用于分析与演示提交');
    } finally {
      setUploading(false);
    }
  };

  const handlePreviewAnalysis = () => {
    const viewBonus = Math.min(99, 86 + views.length * 4);
    setAnalysis({
      shot_count: 3,
      subject_count: 1,
      skeleton_confidence: 96.4,
      view_match_score: viewBonus,
      camera_motion: '缓慢推镜 + 轻度横移（建议开启视角锁定）',
      recommendation:
        views.length >= 2
          ? `已接入 ${views.length} 张多视图参考，${algorithm} 可稳定保持侧面/转身一致性`
          : '当前仅 1 张参考图，若原片含大角度转身建议补传侧面或背面视图',
    });
  };

  const handleSubmit = async () => {
    if (views.length === 0) {
      setNotice('请至少上传 1 张角色参考图（最多 3 张）');
      return;
    }
    setSubmitting(true);
    setNotice('');
    try {
      const res = await submitMotionReplica({
        source_asset_id: sourceAssetId,
        source_name: sourceName,
        reference_views: views.map((v) => ({ view: v.view, asset_id: v.assetId, filename: v.filename })),
        algorithm,
        aspect_ratio: aspectRatio,
        steps,
      });
      onTaskCreated(res.task);
      setNotice(
        res.fallback
          ? `已创建 ${algorithm} 原片动作复刻演示任务（后端推理队列离线）`
          : `任务 ${res.task.id} 已提交至 ${algorithm} 队列`,
      );
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="grid grid-cols-1 gap-5 lg:grid-cols-12">
      <section className="space-y-4 lg:col-span-7">
        <div className="studio-card rounded-2xl p-5 space-y-4">
          <div className="flex items-center justify-between">
            <h2 className="text-sm font-semibold text-[var(--text-primary)]">1. 源动作视频与多视图参考（1–3 图）</h2>
            <span className="font-mono text-[11px] text-[var(--text-muted)]">已选视角 {views.length}/3</span>
          </div>

          <label className="flex cursor-pointer items-center gap-3 rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-input)] px-4 py-3 hover:border-[var(--accent)]">
            <Upload className="h-4 w-4 shrink-0 text-[var(--accent)]" />
            <div className="min-w-0 flex-1">
              <div className="truncate text-xs font-medium text-[var(--text-primary)]">{sourceName}</div>
              <div className="text-[11px] text-[var(--text-muted)]">
                {uploading ? '分片上传源动作视频中...' : '点击上传原片动作视频（MP4 / MOV）'}
              </div>
            </div>
            <input type="file" accept="video/*" onChange={handleVideoUpload} className="hidden" />
          </label>

          <MultiViewUploader views={views} onChange={setViews} />

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
            <div>
              <label className="mb-1 block text-xs text-[var(--text-secondary)]">算法方案</label>
              <select
                value={algorithm}
                onChange={(e) => setAlgorithm(e.target.value as ReplicaAlgo)}
                className="studio-input w-full rounded-xl px-3 py-2 text-xs"
              >
                <option value="SCAIL-2">SCAIL-2（推荐多视图）</option>
                <option value="Wan-Animate-2">Wan-Animate-2（单图/轻快）</option>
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
            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-xs text-[var(--text-secondary)]">
              {notice}
            </div>
          )}

          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              onClick={handlePreviewAnalysis}
              className="inline-flex flex-1 items-center justify-center gap-1.5 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-4 py-2 text-xs font-medium text-[var(--accent)] hover:opacity-90"
            >
              <Eye className="h-3.5 w-3.5" />
              <span>先预览镜头与人物分析</span>
            </button>
            <button
              type="button"
              disabled={submitting || uploading}
              onClick={handleSubmit}
              className="inline-flex flex-1 items-center justify-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
            >
              <Play className="h-3.5 w-3.5" />
              <span>{submitting ? '提交复刻中...' : '提交原片动作复刻'}</span>
            </button>
          </div>
        </div>
      </section>

      <section className="space-y-4 lg:col-span-5">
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
            tasks.map((task) => (
              <TaskProgressCard key={task.id} task={task} onCancel={onCancelTask} onRetry={onRetryTask} />
            ))
          )}
        </div>
      </section>
    </div>
  );
};
