import React, { useEffect, useState } from 'react';
import { Film, FolderOpen, Play, Upload } from 'lucide-react';
import { useAuthRefresh } from '@/hooks/useActiveTaskPolling';
import { uploadFileChunked } from '@/lib/uploader';
import { TaskProgressCard } from '@/components/common/TaskProgressCard';
import type { MediaAsset, TaskRecord } from '@/types/api';
import { fetchVideoAssets, submitExtractTask } from './api';
import { ExtractPreviewCard } from './ExtractPreviewCard';
import type { ExtractType, LongSideOption, WindowSecOption } from './types';

interface ExtractTabProps {
  tasks: TaskRecord[];
  onTaskCreated: (task: TaskRecord) => void;
  onCancelTask: (task: TaskRecord) => void;
  onRetryTask: (task: TaskRecord) => void;
}

export const ExtractTab: React.FC<ExtractTabProps> = ({
  tasks,
  onTaskCreated,
  onCancelTask,
  onRetryTask,
}) => {
  const [sourceMode, setSourceMode] = useState<'upload' | 'library'>('upload');
  const [videoAssets, setVideoAssets] = useState<MediaAsset[]>([]);
  const [selectedAssetId, setSelectedAssetId] = useState('');
  const [sourceName, setSourceName] = useState('电商口播样例_01.mp4');
  const [sourcePreviewUrl, setSourcePreviewUrl] = useState<string | undefined>(undefined);
  const [uploadPct, setUploadPct] = useState(0);
  const [uploading, setUploading] = useState(false);

  const [extractType, setExtractType] = useState<ExtractType>('white_model');
  const [longSide, setLongSide] = useState<LongSideOption>(768);
  const [windowSec, setWindowSec] = useState<WindowSecOption>(5);
  const [submitting, setSubmitting] = useState(false);
  const [notice, setNotice] = useState('');
  const [latestOutputUrl, setLatestOutputUrl] = useState<string | undefined>(undefined);
  const [hasResult, setHasResult] = useState(false);

  useEffect(() => {
    void fetchVideoAssets().then(setVideoAssets);
  }, []);

  useAuthRefresh(() => {
    void fetchVideoAssets().then(setVideoAssets);
  });

  const handleUpload = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    setSourceName(file.name);
    setSourcePreviewUrl(URL.createObjectURL(file));
    setUploading(true);
    setNotice('');
    try {
      const asset = await uploadFileChunked({
        file,
        category: 'video_analysis_source',
        onProgress: (p) => setUploadPct(p.percent),
      });
      setSelectedAssetId(asset.id);
      if (asset.url) setSourcePreviewUrl(asset.url);
    } catch {
      setUploadPct(100);
      setNotice('分片上传端点离线，已载入本地视频预览并支持演示提取');
    } finally {
      setUploading(false);
    }
  };

  const handleSelectAsset = (id: string) => {
    setSelectedAssetId(id);
    const found = videoAssets.find((a) => a.id === id);
    if (found) {
      setSourceName(found.filename);
      setSourcePreviewUrl(found.url);
    }
  };

  const handleSubmit = async () => {
    setSubmitting(true);
    setNotice('');
    try {
      const res = await submitExtractTask({
        source_asset_id: selectedAssetId || undefined,
        source_name: sourceName,
        extract_type: extractType,
        long_side: longSide,
        window_sec: windowSec,
      });
      onTaskCreated(res.task);
      setHasResult(true);
      setLatestOutputUrl(res.task.output_url);
      setNotice(
        res.fallback
          ? '后端提取接口暂未响应，已切换至交互式对比预览模式'
          : `提取任务 ${res.task.id} 已加入算力队列`,
      );
    } finally {
      setSubmitting(false);
    }
  };

  const handleReuse = (task: TaskRecord) => {
    const snap = task.params_snapshot || {};
    if (snap.extract_type === 'white_model' || snap.extract_type === 'depth') setExtractType(snap.extract_type);
    if (snap.long_side === 512 || snap.long_side === 768) setLongSide(snap.long_side);
    if (snap.window_sec === 5 || snap.window_sec === 8) setWindowSec(snap.window_sec);
    setNotice(`已从任务 ${task.id} 回填提取参数`);
  };

  return (
    <div className="grid grid-cols-1 gap-5 lg:grid-cols-12">
      <section className="space-y-4 lg:col-span-5">
        <div className="studio-card rounded-2xl p-5 space-y-4">
          <div className="flex items-center justify-between">
            <h2 className="text-sm font-semibold text-[var(--text-primary)]">源视频与提取参数</h2>
            <div className="inline-flex rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-input)] p-0.5 text-xs">
              {(['upload', 'library'] as const).map((m) => (
                <button
                  key={m}
                  type="button"
                  onClick={() => setSourceMode(m)}
                  className={`rounded-md px-2.5 py-1 font-medium transition-colors ${
                    sourceMode === m ? 'bg-[var(--accent)] text-[var(--accent-fg)]' : 'text-[var(--text-secondary)]'
                  }`}
                >
                  {m === 'upload' ? '本地上传' : '素材库选取'}
                </button>
              ))}
            </div>
          </div>

          {sourceMode === 'upload' ? (
            <label className="flex cursor-pointer flex-col items-center justify-center rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-input)] p-5 text-center hover:border-[var(--accent)]">
              <Upload className="mb-2 h-5 w-5 text-[var(--accent)]" />
              <span className="text-xs font-medium text-[var(--text-primary)]">{sourceName}</span>
              <span className="mt-1 text-[11px] text-[var(--text-muted)]">
                {uploading ? `10MB 分片上传中 · ${uploadPct}%` : '点击上传 MP4 / MOV 源视频（断点续传）'}
              </span>
              <input type="file" accept="video/*" onChange={handleUpload} className="hidden" />
            </label>
          ) : (
            <div className="space-y-2">
              <div className="flex items-center gap-1.5 text-xs text-[var(--text-secondary)]">
                <FolderOpen className="h-3.5 w-3.5 text-[var(--accent)]" />
                <span>从视频素材库选择</span>
              </div>
              <select
                value={selectedAssetId}
                onChange={(e) => handleSelectAsset(e.target.value)}
                className="studio-input w-full rounded-xl px-3 py-2 text-xs"
              >
                <option value="">{videoAssets.length ? '请选择素材库视频...' : '暂无远端视频，可使用默认样例'}</option>
                {videoAssets.map((a) => (
                  <option key={a.id} value={a.id}>{a.filename}</option>
                ))}
              </select>
            </div>
          )}

          <div>
            <span className="mb-1.5 block text-xs font-medium text-[var(--text-secondary)]">提取通道类型</span>
            <div className="grid grid-cols-2 gap-2">
              {([
                { id: 'white_model', title: '人体白模', desc: 'DWPose + 全身轮廓序列' },
                { id: 'depth', title: '时序黑白深度', desc: '防闪烁视频深度估计' },
              ] as const).map((opt) => (
                <button
                  key={opt.id}
                  type="button"
                  onClick={() => setExtractType(opt.id)}
                  className={`rounded-xl border p-3 text-left transition-colors ${
                    extractType === opt.id
                      ? 'border-[var(--accent-border)] bg-[var(--accent-soft)]'
                      : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] hover:border-[var(--border-strong)]'
                  }`}
                >
                  <div className="text-xs font-semibold text-[var(--text-primary)]">{opt.title}</div>
                  <div className="mt-0.5 text-[11px] text-[var(--text-muted)]">{opt.desc}</div>
                </button>
              ))}
            </div>
          </div>

          <div className="grid grid-cols-2 gap-3">
            <div>
              <span className="mb-1.5 block text-xs font-medium text-[var(--text-secondary)]">长边分辨率</span>
              <div className="grid grid-cols-2 gap-1.5">
                {([512, 768] as const).map((px) => (
                  <button
                    key={px}
                    type="button"
                    onClick={() => setLongSide(px)}
                    className={`rounded-lg border py-1.5 font-mono text-xs font-medium ${
                      longSide === px
                        ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                        : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
                    }`}
                  >
                    {px}px
                  </button>
                ))}
              </div>
            </div>
            <div>
              <span className="mb-1.5 block text-xs font-medium text-[var(--text-secondary)]">采样滑窗时长</span>
              <div className="grid grid-cols-2 gap-1.5">
                {([5, 8] as const).map((sec) => (
                  <button
                    key={sec}
                    type="button"
                    onClick={() => setWindowSec(sec)}
                    className={`rounded-lg border py-1.5 font-mono text-xs font-medium ${
                      windowSec === sec
                        ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                        : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
                    }`}
                  >
                    {sec}s
                  </button>
                ))}
              </div>
            </div>
          </div>

          {notice && (
            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-xs text-[var(--text-secondary)]">
              {notice}
            </div>
          )}

          <button
            type="button"
            disabled={submitting || uploading}
            onClick={handleSubmit}
            className="inline-flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--accent)] px-4 py-2.5 text-sm font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
          >
            <Play className="h-4 w-4" />
            <span>{submitting ? '正在提交提取任务...' : '启动深度 / 白模提取'}</span>
          </button>
        </div>
      </section>

      <section className="space-y-4 lg:col-span-7">
        <ExtractPreviewCard
          sourceName={sourceName}
          sourcePreviewUrl={sourcePreviewUrl}
          outputUrl={latestOutputUrl}
          extractType={extractType}
          longSide={longSide}
          windowSec={windowSec}
          hasResult={hasResult}
        />

        <div className="space-y-3">
          <div className="flex items-center gap-2 text-xs font-semibold text-[var(--text-primary)]">
            <Film className="h-4 w-4 text-[var(--accent)]" />
            <span>提取任务实时队列（{tasks.length}）</span>
          </div>
          {tasks.length === 0 ? (
            <div className="studio-card rounded-2xl p-5 text-center text-xs text-[var(--text-muted)]">
              暂无提取任务，配置左侧参数后点击「启动深度 / 白模提取」开始处理。
            </div>
          ) : (
            tasks.map((task) => (
              <TaskProgressCard
                key={task.id}
                task={task}
                onCancel={onCancelTask}
                onRetry={onRetryTask}
                onReuse={handleReuse}
              />
            ))
          )}
        </div>
      </section>
    </div>
  );
};
