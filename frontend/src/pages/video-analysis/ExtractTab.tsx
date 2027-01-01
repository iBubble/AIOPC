import React, { useMemo, useState } from 'react';
import { Film, FolderOpen, Play, Trash2, Upload } from 'lucide-react';
import { uploadFileChunked } from '@/lib/uploader';
import { AssetLibraryPicker } from '@/components/common/AssetLibraryPicker';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { SplitScrollGrid, SplitScrollPane } from '@/components/common/SplitScrollLayout';
import { TaskProgressCard } from '@/components/common/TaskProgressCard';
import type { MediaAsset, TaskRecord, TaskRetryMode } from '@/types/api';
import { submitExtractTask } from './api';
import { ExtractPreviewCard } from './ExtractPreviewCard';
import { FourDimBreakdownPanel } from './FourDimBreakdownPanel';
import { resolveFourDimBreakdown } from './fourDimHelper';
import type { ExtractType, LongSideOption, WindowSecOption } from './types';

function resolveTaskVideoUrl(task?: TaskRecord): string | undefined {
  if (!task) return undefined;
  const payload = (task.result_payload ?? {}) as Record<string, unknown>;
  const direct = task.output_url || (typeof payload.output_url === 'string' ? payload.output_url : '');
  if (direct) return direct;
  const aid = task.output_asset_id || (typeof payload.output_asset_id === 'string' ? payload.output_asset_id : '');
  return aid ? `/api/v1/assets/${encodeURIComponent(aid)}/download?inline=1` : undefined;
}

interface ExtractTabProps {
  tasks: TaskRecord[];
  onTaskCreated: (task: TaskRecord) => void;
  onCancelTask: (task: TaskRecord) => void;
  onRetryTask: (task: TaskRecord, mode?: TaskRetryMode) => void;
  onDeleteTask: (task: TaskRecord) => Promise<void>;
}

export const ExtractTab: React.FC<ExtractTabProps> = ({
  tasks,
  onTaskCreated,
  onCancelTask,
  onRetryTask,
  onDeleteTask,
}) => {
  const [sourceMode, setSourceMode] = useState<'upload' | 'library'>('upload');
  const [selectedAssetId, setSelectedAssetId] = useState('');
  const [sourceName, setSourceName] = useState('');
  const [sourcePreviewUrl, setSourcePreviewUrl] = useState<string | undefined>(undefined);
  const [uploadPct, setUploadPct] = useState(0);
  const [uploading, setUploading] = useState(false);

  const [extractType, setExtractType] = useState<ExtractType>('four_dim');
  const [longSide, setLongSide] = useState<LongSideOption>(768);
  const [windowSec, setWindowSec] = useState<WindowSecOption>(5);
  const [submitting, setSubmitting] = useState(false);
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);
  const [confirmDeleteId, setConfirmDeleteId] = useState<string | null>(null);
  const [deletingId, setDeletingId] = useState<string | null>(null);
  const [selectedTaskId, setSelectedTaskId] = useState<string | null>(null);
  const [overridePreview, setOverridePreview] = useState<{ url: string; mode: 'white_model' | 'depth' } | null>(null);

  const latestCompletedTask = useMemo(
    () =>
      (selectedTaskId
        ? tasks.find((t) => (t.id || t.task_id) === selectedTaskId && t.status === 'completed')
        : undefined) ||
      tasks.find((t) => t.status === 'completed' && (Boolean(resolveTaskVideoUrl(t)) || Boolean(t.result_payload))),
    [selectedTaskId, tasks],
  );
  const latestBreakdown = useMemo(() => resolveFourDimBreakdown(latestCompletedTask), [latestCompletedTask]);
  const latestOutputUrl =
    overridePreview?.url ||
    latestBreakdown?.clay_white_model_url ||
    latestBreakdown?.depth_video_url ||
    resolveTaskVideoUrl(latestCompletedTask);
  const hasResult = Boolean(latestOutputUrl || latestBreakdown);

  const handleUpload = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    setUploading(true);
    setNotice(null);
    try {
      const asset = await uploadFileChunked({
        file,
        category: 'video_analysis_source',
        onProgress: (p) => setUploadPct(p.percent),
      });
      setSelectedAssetId(asset.id);
      setSourceName(asset.filename || file.name);
      setSourcePreviewUrl(asset.url || `/api/v1/assets/${encodeURIComponent(asset.id)}/download?inline=1`);
      setNotice({ ok: true, text: `源视频「${file.name}」上传完成，可启动深度/白模提取。` });
    } catch (err) {
      setNotice({ ok: false, text: err instanceof Error ? err.message : '源视频上传失败，请检查登录状态后重试' });
    } finally {
      setUploading(false);
    }
  };

  const handleSelectAsset = (asset: MediaAsset) => {
    setSelectedAssetId(asset.id);
    setSourceName(asset.filename || asset.id);
    setSourcePreviewUrl(asset.url || `/api/v1/assets/${encodeURIComponent(asset.id)}/download?inline=1`);
    setNotice({ ok: true, text: `已从素材库选用源视频「${asset.filename || asset.id}」` });
  };

  const handleSubmit = async () => {
    if (!selectedAssetId) {
      setNotice({ ok: false, text: '请先上传源视频或从素材库选择一个视频素材。' });
      return;
    }
    setSubmitting(true);
    setNotice(null);
    try {
      const task = await submitExtractTask({
        source_asset_id: selectedAssetId,
        source_name: sourceName || '源视频',
        extract_type: extractType,
        mode: extractType === 'white_model' || extractType === 'four_dim' ? 'clay_white_model' : undefined,
        long_side: longSide,
        window_sec: windowSec,
      });
      setOverridePreview(null);
      onTaskCreated(task);
      setSelectedAssetId('');
      setSourceName('');
      setSourcePreviewUrl(undefined);
      setUploadPct(0);
      setExtractType('four_dim');
      setLongSide(768);
      setWindowSec(5);
      setNotice({ ok: true, text: `提取任务 ${task.id} 已加入算力队列，输入已重置。` });
    } catch (err) {
      setNotice({ ok: false, text: err instanceof Error ? err.message : '提交提取任务失败' });
    } finally {
      setSubmitting(false);
    }
  };

  const handleReuse = (task: TaskRecord) => {
    const snap = task.params_snapshot || {};
    const et = String(snap.extract_type ?? '');
    if (
      et === 'white_model' ||
      et === 'depth' ||
      et === 'camera_motion' ||
      et === 'audio_storyboard' ||
      et === 'four_dim'
    ) {
      setExtractType(et);
    }
    if (snap.long_side === 512 || snap.long_side === 768) setLongSide(snap.long_side);
    if (snap.window_sec === 5 || snap.window_sec === 8) setWindowSec(snap.window_sec);
    if (task.status === 'completed') {
      setSelectedTaskId(task.id || task.task_id || null);
      setOverridePreview(null);
    }
    setNotice({ ok: true, text: `已从任务 ${task.id} 回填提取参数` });
  };

  return (
    <SplitScrollGrid breakpoint="lg" gap="5">
      <SplitScrollPane as="section" className="space-y-4 lg:col-span-5">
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
              <span className="text-xs font-medium text-[var(--text-primary)]">{sourceName || '请上传源视频（MP4 / MOV）'}</span>
              <span className="mt-1 text-[11px] text-[var(--text-muted)]">
                {uploading ? `10MB 分片上传中 · ${uploadPct}%` : '点击上传 MP4 / MOV 源视频（断点续传）'}
              </span>
              <input type="file" accept="video/*" onChange={handleUpload} className="hidden" />
            </label>
          ) : (
            <div className="space-y-2">
              <div className="flex items-center gap-1.5 text-xs text-[var(--text-secondary)]">
                <FolderOpen className="h-3.5 w-3.5 text-[var(--accent)]" />
                <span>从视频素材库可视化选取（支持选前缩略图与在线播放）</span>
              </div>
              <AssetLibraryPicker
                category="video"
                selectedId={selectedAssetId || null}
                onSelect={handleSelectAsset}
                gridClassName="grid-cols-2"
                maxHeightClass="max-h-64"
                emptyText="素材库暂无视频，请先切回本地上传"
              />
            </div>
          )}

          <div>
            <span className="mb-1.5 block text-xs font-medium text-[var(--text-secondary)]">四维结构拆解通道</span>
            <div className="grid grid-cols-2 gap-2">
              {([
                { id: 'four_dim', title: '四维联合拆解', desc: '深度 + 粘土白模 + 运镜 + 声分镜' },
                { id: 'white_model', title: '粘土白模 MP4', desc: 'clay_white_model (:29196 / CPU AO)' },
                { id: 'depth', title: '时序深度 MP4', desc: 'Depth-Anything-V2-Small 防闪烁' },
                { id: 'camera_motion', title: '运镜与动作曲线', desc: '镜头运动轨迹 & 能量曲线' },
                { id: 'audio_storyboard', title: '声音与分镜拆解', desc: 'ASR 节拍 & 镜头切点台账' },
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

          <button
            type="button"
            disabled={submitting || uploading}
            onClick={handleSubmit}
            className="inline-flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--accent)] px-4 py-2.5 text-sm font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
          >
            <Play className="h-4 w-4" />
            <span>{submitting ? '正在提交提取任务...' : '启动深度 / 白模提取'}</span>
            <PointsCostBadge pricingKey="analysis" variant="on-accent" />
          </button>
        </div>
      </SplitScrollPane>

      <SplitScrollPane as="section" className="space-y-4 lg:col-span-7">
        <ExtractPreviewCard
          sourceName={sourceName}
          sourcePreviewUrl={sourcePreviewUrl}
          outputUrl={latestOutputUrl}
          extractType={overridePreview?.mode ?? extractType}
          longSide={longSide}
          windowSec={windowSec}
          hasResult={hasResult}
        />

        <FourDimBreakdownPanel
          breakdown={latestBreakdown}
          onSelectPreview={(url, mode) => setOverridePreview({ url, mode })}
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
            tasks.map((task) => {
              const tid = task.id || task.task_id || '';
              return (
                <div key={tid} className="space-y-1.5">
                  <TaskProgressCard
                    task={task}
                    onCancel={onCancelTask}
                    onRetry={onRetryTask}
                    onReuse={handleReuse}
                  />
                  <div className="flex justify-end gap-1.5">
                    {task.status === 'completed' && (
                      <button
                        type="button"
                        onClick={() => {
                          setSelectedTaskId(tid);
                          setOverridePreview(null);
                        }}
                        className={`rounded-md px-2 py-0.5 text-[11px] font-medium ${
                          (latestCompletedTask?.id || latestCompletedTask?.task_id) === tid
                            ? 'bg-[var(--accent-soft)] text-[var(--accent)]'
                            : 'text-[var(--accent)] hover:underline'
                        }`}
                      >
                        查看四维结果
                      </button>
                    )}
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
