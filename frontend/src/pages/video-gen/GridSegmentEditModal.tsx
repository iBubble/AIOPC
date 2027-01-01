import React, { useEffect, useState } from 'react';
import { AlertCircle, Link2, Loader2, Sparkles, X } from 'lucide-react';
import { resolveCheckpointAssetUrl, resolveSegmentRegenStates } from '@/components/common/taskCheckpointUtils';
import { api } from '@/lib/api';
import { toThumbnailUrl } from '@/lib/mediaUrl';
import type { TaskCheckpointItem, TaskRecord } from '@/types/api';
import { appendAssetAuthToken } from './helpers';

interface GridSegmentEditModalProps {
  open: boolean;
  task: TaskRecord | null;
  segmentItem: TaskCheckpointItem | null;
  onClose: () => void;
  onSubmitted: (segIndex: number) => void;
}

/** 宫格成片单段修改与重生成弹窗：支持改词、调时长、连续衔接控制与单段异步重算 */
export const GridSegmentEditModal: React.FC<GridSegmentEditModalProps> = ({
  open,
  task,
  segmentItem,
  onClose,
  onSubmitted,
}) => {
  const [prompt, setPrompt] = useState('');
  const [durationSec, setDurationSec] = useState(4);
  const [chainPrev, setChainPrev] = useState(true);
  const [chainNext, setChainNext] = useState(true);
  const [useLatestGridShot, setUseLatestGridShot] = useState(true);
  const [submitting, setSubmitting] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const snap = (task?.params_snapshot ?? {}) as Record<string, unknown>;
  const shotsRaw = Array.isArray(snap.shots) ? (snap.shots as Record<string, unknown>[]) : [];
  const segIndex = segmentItem?.index ?? 0;
  const totalShots = shotsRaw.length;
  const sourceAssetId = typeof snap.source_asset_id === 'string' ? snap.source_asset_id.trim() : '';

  useEffect(() => {
    if (!open || !task || !segmentItem) return;
    const curShot = shotsRaw[segIndex - 1] ?? {};
    const nxtShot = segIndex < shotsRaw.length ? shotsRaw[segIndex] : undefined;
    setPrompt(String(curShot.prompt ?? '').trim());
    const d = Number(curShot.duration_sec ?? segmentItem.duration_sec ?? 4) || 4;
    setDurationSec(Math.min(10, Math.max(1, d)));
    setChainPrev(segIndex > 1 ? curShot.chain_prev !== false : false);
    setChainNext(nxtShot ? nxtShot.chain_prev !== false : false);
    setUseLatestGridShot(Boolean(sourceAssetId));
    setErrorMsg(null);
  }, [open, task?.id, segIndex]);

  if (!open || !task || !segmentItem || segIndex <= 0) return null;

  const taskId = task.id || task.task_id || '';
  const curShot = shotsRaw[segIndex - 1] ?? {};
  const frameAssetId = typeof curShot.asset_id === 'string' ? curShot.asset_id.trim() : '';
  const frameThumbUrl = frameAssetId
    ? appendAssetAuthToken(toThumbnailUrl(`/api/v1/assets/${encodeURIComponent(frameAssetId)}/download?inline=1`))
    : '';
  const videoUrl = resolveCheckpointAssetUrl(segmentItem);
  const regenState = resolveSegmentRegenStates(task)[segIndex];

  const handleSubmit = async () => {
    if (submitting || !taskId) return;
    setSubmitting(true);
    setErrorMsg(null);
    try {
      await api.post(
        `/api/v1/videos/grid-storyboard/tasks/${encodeURIComponent(taskId)}/segments/${segIndex}/regenerate`,
        {
          prompt: prompt.trim(),
          duration_sec: durationSec,
          chain_prev: segIndex > 1 ? chainPrev : false,
          chain_next: segIndex < totalShots ? chainNext : false,
          use_latest_grid_shot: Boolean(sourceAssetId) && useLatestGridShot,
        },
      );
      onSubmitted(segIndex);
      onClose();
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '提交单段重生成失败');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] p-4 backdrop-blur-sm" onClick={onClose}>
      <div
        onClick={(e) => e.stopPropagation()}
        className="studio-card flex max-h-[90vh] w-full max-w-2xl flex-col overflow-hidden rounded-2xl border border-[var(--border-strong)] bg-[var(--bg-surface)] shadow-2xl"
      >
        <div className="flex items-center justify-between border-b border-[var(--border-subtle)] px-5 py-3.5">
          <div className="min-w-0">
            <h3 className="text-sm font-semibold text-[var(--text-primary)]">修改并重新生成 · 第 #{segIndex} 段</h3>
            <p className="truncate font-mono text-[11px] text-[var(--text-muted)]">任务 {taskId} · 完成后点击「重新成片」合并最新片段</p>
          </div>
          <button type="button" onClick={onClose} className="rounded-lg p-1.5 text-[var(--text-muted)] hover:bg-[var(--bg-elevated)] hover:text-[var(--text-primary)]">
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="flex-1 space-y-4 overflow-y-auto p-5">
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-12">
            <div className="sm:col-span-8">
              <div className="mb-1 text-[11px] font-medium text-[var(--text-secondary)]">当前第 #{segIndex} 段成片预览</div>
              {videoUrl ? <video src={videoUrl} controls playsInline preload="metadata" className="aspect-video w-full rounded-xl bg-black object-contain" /> : null}
            </div>
            <div className="sm:col-span-4">
              <div className="mb-1 text-[11px] font-medium text-[var(--text-secondary)]">绑定分镜参考图</div>
              {frameThumbUrl ? (
                <img src={frameThumbUrl} alt={`第 ${segIndex} 镜首帧`} className="aspect-video w-full rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] object-cover" />
              ) : (
                <div className="flex aspect-video items-center justify-center rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] text-xs text-[var(--text-muted)]">使用历史片段首帧</div>
              )}
              <div className="mt-2.5">
                <label className="mb-1 block text-[11px] font-medium text-[var(--text-secondary)]">本段目标时长</label>
                <select value={durationSec} onChange={(e) => setDurationSec(Number(e.target.value))} className="w-full rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-input)] px-2.5 py-1.5 text-xs text-[var(--text-primary)]">
                  {[1, 2, 3, 4, 5, 6, 7, 8, 9, 10].map((sec) => <option key={sec} value={sec}>{sec} 秒</option>)}
                </select>
              </div>
            </div>
          </div>

          <div>
            <label className="mb-1.5 block text-xs font-medium text-[var(--text-primary)]">视频动作与细节约束提示词</label>
            <textarea rows={4} value={prompt} onChange={(e) => setPrompt(e.target.value)} placeholder="输入本段需要重点强化的运镜、表情或画面约束（支持中英文混合描述）" className="w-full rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] px-3 py-2 text-xs leading-relaxed text-[var(--text-primary)] focus:border-[var(--accent)] focus:outline-none" />
          </div>

          <div className="space-y-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3 text-xs text-[var(--text-secondary)]">
            {segIndex > 1 && <label className="flex cursor-pointer items-center gap-2"><input type="checkbox" checked={chainPrev} onChange={(e) => setChainPrev(e.target.checked)} className="rounded border-[var(--border-subtle)]" /><Link2 className="h-3.5 w-3.5 text-[var(--accent)]" /><span>首帧衔接第 #{segIndex - 1} 段真实尾帧（保持一镜到底连贯性）</span></label>}
            {segIndex < totalShots && <label className="flex cursor-pointer items-center gap-2"><input type="checkbox" checked={chainNext} onChange={(e) => setChainNext(e.target.checked)} className="rounded border-[var(--border-subtle)]" /><Link2 className="h-3.5 w-3.5 text-[var(--accent)]" /><span>尾帧衔接第 #{segIndex + 1} 镜首帧</span></label>}
            {sourceAssetId && <label className="flex cursor-pointer items-center gap-2"><input type="checkbox" checked={useLatestGridShot} onChange={(e) => setUseLatestGridShot(e.target.checked)} className="rounded border-[var(--border-subtle)]" /><Sparkles className="h-3.5 w-3.5 text-[var(--accent)]" /><span>同步拉取来源九宫格最新重画静帧作为参考</span></label>}
          </div>

          {(errorMsg || (regenState?.status === 'failed' && regenState.error)) && (
            <div className="flex items-start gap-2 rounded-xl border border-[var(--status-err)] bg-[var(--status-err-soft)] px-3 py-2 text-xs text-[var(--status-err)]">
              <AlertCircle className="mt-0.5 h-3.5 w-3.5 shrink-0" />
              <span>{errorMsg || regenState?.error}</span>
            </div>
          )}
        </div>

        <div className="flex items-center justify-end gap-2.5 border-t border-[var(--border-subtle)] px-5 py-3.5">
          <button type="button" onClick={onClose} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-4 py-2 text-xs font-medium text-[var(--text-secondary)] hover:text-[var(--text-primary)]">取消</button>
          <button type="button" disabled={submitting} onClick={() => void handleSubmit()} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:opacity-90 disabled:opacity-50">
            {submitting ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Sparkles className="h-3.5 w-3.5" />}
            <span>{submitting ? '提交中...' : '修改并重新生成本段'}</span>
          </button>
        </div>
      </div>
    </div>
  );
};
