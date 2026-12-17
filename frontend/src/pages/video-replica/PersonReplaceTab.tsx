import React, { useState } from 'react';
import { AlertTriangle, Play, RotateCcw, ScanFace, Upload } from 'lucide-react';
import { uploadFileChunked } from '@/lib/uploader';
import { TaskProgressCard } from '@/components/common/TaskProgressCard';
import type { TaskRecord } from '@/types/api';
import { analyzeOriginalVideo, startOriginalReplica } from './api';
import { CutPointsReviewBar } from './CutPointsReviewBar';
import { MaskCanvasPlayer } from './MaskCanvasPlayer';
import { PortraitCropPreview } from './PortraitCropPreview';
import {
  type CropRatio,
  type CutPointCandidate,
  type OriginalAnalyzeResult,
} from './types';

interface PersonReplaceTabProps {
  tasks: TaskRecord[];
  onTaskCreated: (task: TaskRecord) => void;
  onCancelTask: (task: TaskRecord) => void;
  onRetryTask: (task: TaskRecord) => void;
}

export const PersonReplaceTab: React.FC<PersonReplaceTabProps> = ({
  tasks,
  onTaskCreated,
  onCancelTask,
  onRetryTask,
}) => {
  const [sourceName, setSourceName] = useState('');
  const [sourceAssetId, setSourceAssetId] = useState<string | undefined>(undefined);
  const [videoUrl, setVideoUrl] = useState<string | undefined>(undefined);
  const [uploading, setUploading] = useState(false);

  const [cropRatio, setCropRatio] = useState<CropRatio>('3:4');
  const [portraitName, setPortraitName] = useState('');
  const [portraitAssetId, setPortraitAssetId] = useState<string | undefined>(undefined);
  const [portraitUrl, setPortraitUrl] = useState<string | undefined>(undefined);

  const [analysis, setAnalysis] = useState<OriginalAnalyzeResult | null>(null);
  const [cutPoints, setCutPoints] = useState<CutPointCandidate[]>([]);
  const [currentTime, setCurrentTime] = useState<number>(0);
  const [analyzing, setAnalyzing] = useState(false);
  const [starting, setStarting] = useState(false);
  const [notice, setNotice] = useState('');

  const resumableTasks = tasks.filter((t) => t.status === 'failed' || t.status === 'cancelled');

  const handleVideoUpload = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    const localUrl = URL.createObjectURL(file);
    setSourceName(file.name);
    setVideoUrl(localUrl);
    setUploading(true);
    try {
      const asset = await uploadFileChunked({ file, category: 'replica_source_video' });
      setSourceAssetId(asset.id);
      if (asset.url) setVideoUrl(asset.url);
    } catch {
      setNotice('上传服务暂未连接，已使用本地视频流加载遮罩监视器');
    } finally {
      setUploading(false);
    }
  };

  const handleAnalyze = async () => {
    setAnalyzing(true);
    setNotice('');
    try {
      const res = await analyzeOriginalVideo({
        source_asset_id: sourceAssetId,
        source_name: sourceName,
        portrait_asset_id: portraitAssetId,
        crop_ratio: cropRatio,
      });
      setAnalysis(res);
      setCutPoints(res.cut_points);
      if (res.cut_points[0]) setCurrentTime(res.cut_points[0].timestamp_sec);
      setNotice(
        res.fallback
          ? '分析服务暂未响应，已载入人物分割蓝遮罩与候选换镜切点演练数据'
          : `分析完成：识别 ${res.subject_count} 位主体与 ${res.cut_points.length} 处候选切点`,
      );
    } finally {
      setAnalyzing(false);
    }
  };

  const handleStart = async (resumeTask?: TaskRecord) => {
    setStarting(true);
    setNotice('');
    try {
      const doneSegs = Array.isArray(resumeTask?.params_snapshot?.completed_segments)
        ? (resumeTask?.params_snapshot?.completed_segments as number[])
        : resumeTask?.seg_idx
          ? Array.from({ length: Math.max(0, resumeTask.seg_idx) }, (_, i) => i + 1)
          : undefined;
      const res = await startOriginalReplica({
        analysis_id: analysis?.analysis_id || `anl_${Date.now().toString(36)}`,
        source_asset_id: sourceAssetId,
        source_name: sourceName || '原视频替换任务',
        portrait_asset_id: portraitAssetId,
        crop_ratio: cropRatio,
        cut_points: cutPoints,
        resume_from_task_id: resumeTask?.id,
        completed_segments: doneSegs,
      });
      onTaskCreated(res.task);
      setNotice(
        resumeTask
          ? `已从断点恢复任务 ${resumeTask.id}（跳过已完成分段）`
          : `分段替换任务 ${res.task.id} 已启动${res.fallback ? '（预览模式）' : ''}`,
      );
    } finally {
      setStarting(false);
    }
  };

  return (
    <div className="space-y-5">
      {/* 显著中断任务断点继续提示横幅 */}
      {resumableTasks.length > 0 && (
        <div className="studio-card flex flex-wrap items-center justify-between gap-3 rounded-2xl border-[var(--status-warn)] bg-[var(--status-warn-soft)] p-4">
          <div className="flex items-start gap-2.5">
            <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0 text-[var(--status-warn)]" />
            <div className="text-xs">
              <div className="font-semibold text-[var(--text-primary)]">
                检测到 {resumableTasks.length} 个中断/失败的分段替换任务可断点续跑
              </div>
              <div className="mt-0.5 text-[var(--text-secondary)]">
                {resumableTasks[0].title} · {resumableTasks[0].stage || '已完成前置分段已落盘'}
              </div>
            </div>
          </div>
          <div className="flex items-center gap-2">
            <button
              type="button"
              disabled={starting}
              onClick={() => handleStart(resumableTasks[0])}
              className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
            >
              <RotateCcw className="h-3.5 w-3.5" />
              <span>断点继续（保留已完成分段）</span>
            </button>
          </div>
        </div>
      )}

      {/* 上半区：左侧上传与裁切 + 右侧人物遮罩叠加播放器 */}
      <div className="grid grid-cols-1 gap-5 lg:grid-cols-12">
        <section className="space-y-4 lg:col-span-5">
          <div className="studio-card rounded-2xl p-4 space-y-3.5">
            <label className="flex cursor-pointer items-center gap-3 rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-input)] px-3.5 py-3 hover:border-[var(--accent)]">
              <Upload className="h-4 w-4 shrink-0 text-[var(--accent)]" />
              <div className="min-w-0 flex-1">
                <div className="truncate text-xs font-semibold text-[var(--text-primary)]">
                  {sourceName || '请上传待替换源视频（MP4 / MOV）'}
                </div>
                <div className="text-[11px] text-[var(--text-muted)]">
                  {uploading ? '源视频分片上传中...' : sourceName ? '点击可替换为其他源视频' : '支持 10MB 分片断点上传'}
                </div>
              </div>
              <input type="file" accept="video/*" onChange={handleVideoUpload} className="hidden" />
            </label>

            <PortraitCropPreview
              cropRatio={cropRatio}
              onCropRatioChange={setCropRatio}
              portraitName={portraitName || '请上传目标替换人物肖像（PNG / JPG）'}
              portraitUrl={portraitUrl}
              onPortraitUploaded={({ assetId, filename, previewUrl }) => {
                setPortraitAssetId(assetId);
                setPortraitName(filename);
                setPortraitUrl(previewUrl);
              }}
            />

            {notice && (
              <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-xs text-[var(--text-secondary)]">
                {notice}
              </div>
            )}

            <div className="flex gap-2">
              <button
                type="button"
                disabled={analyzing || uploading}
                onClick={handleAnalyze}
                className="inline-flex flex-1 items-center justify-center gap-1.5 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3.5 py-2 text-xs font-medium text-[var(--accent)] hover:opacity-90 disabled:opacity-50"
              >
                <ScanFace className="h-4 w-4" />
                <span>{analyzing ? '分割分析中...' : '1. 分析遮罩与切点'}</span>
              </button>
              <button
                type="button"
                disabled={starting || uploading}
                onClick={() => handleStart()}
                className="inline-flex flex-1 items-center justify-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-2 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
              >
                <Play className="h-4 w-4" />
                <span>{starting ? '启动中...' : '2. 启动分段替换'}</span>
              </button>
            </div>
          </div>
        </section>

        <section className="lg:col-span-7">
          <MaskCanvasPlayer
            videoUrl={videoUrl}
            durationSec={analysis?.duration_sec ?? 15}
            currentTime={currentTime}
            maskConfidence={analysis?.mask_confidence ?? 0}
            onTimeChange={setCurrentTime}
          />
        </section>
      </div>

      {/* 中间核心交互区：候选换镜切点复核勾选条 */}
      <CutPointsReviewBar
        durationSec={analysis?.duration_sec ?? 15}
        currentTime={currentTime}
        cutPoints={cutPoints}
        onChange={setCutPoints}
        onSeek={setCurrentTime}
      />

      {/* 下方分段替换任务队列 */}
      <section className="space-y-3">
        <div className="text-xs font-semibold text-[var(--text-primary)]">分段替换任务记录（{tasks.length}）</div>
        {tasks.length === 0 ? (
          <div className="studio-card rounded-2xl p-6 text-center text-xs text-[var(--text-muted)]">
            暂无分段替换任务，请上传源视频与目标人物肖像并点击「1. 分析遮罩与切点」。
          </div>
        ) : (
          <div className="grid grid-cols-1 gap-3 lg:grid-cols-2">
            {tasks.map((task) => (
              <TaskProgressCard
                key={task.id}
                task={task}
                onCancel={onCancelTask}
                onRetry={(t) => {
                  onRetryTask(t);
                  void handleStart(t);
                }}
              />
            ))}
          </div>
        )}
      </section>
    </div>
  );
};
