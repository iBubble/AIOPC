import React, { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { AlertTriangle, CheckCircle2, Download, ExternalLink, Loader2, Lock, ShieldCheck, Unlock } from 'lucide-react';
import { api } from '@/lib/api';
import { buildAssetDownloadUrl, resolveHdTaskMeta, type VideoHdTask } from './types';

interface ReviewConfirmPanelProps {
  task: VideoHdTask;
  onConfirmed: (taskId: string, downloadUrl?: string) => void;
  onRejected?: (taskId: string) => void;
}

/** 强制无水印人工确认门禁面板：确认前锁定正式下载与素材库入库状态 */
export const ReviewConfirmPanel: React.FC<ReviewConfirmPanelProps> = ({ task, onConfirmed, onRejected }) => {
  const navigate = useNavigate();
  const meta = resolveHdTaskMeta(task);
  const [checked, setChecked] = useState(false);
  const [note, setNote] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [reporting, setReporting] = useState(false);
  const [rejectedMsg, setRejectedMsg] = useState<string | null>(null);
  const [unlockedUrl, setUnlockedUrl] = useState('');
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  useEffect(() => {
    setChecked(false);
    setNote('');
    setErrorMsg(null);
    setRejectedMsg(null);
    setUnlockedUrl(meta.confirmed ? meta.enhancedUrl : '');
  }, [meta.taskId, meta.confirmed, meta.enhancedUrl]);

  const isUnlocked = meta.confirmed || Boolean(unlockedUrl);
  const downloadUrl = meta.outputAssetId
    ? buildAssetDownloadUrl(meta.outputAssetId, false)
    : unlockedUrl || meta.enhancedUrl;

  const handleReportWatermark = async () => {
    if (reporting || submitting) return;
    setReporting(true);
    setErrorMsg(null);
    setRejectedMsg(null);
    try {
      const res = await api.post<Record<string, unknown>>(`/api/v1/video-hd/${encodeURIComponent(meta.taskId)}/confirm`, {
        watermark_free: false,
        approved: false,
        note: note.trim() || '人工验收发现水印/异常，拒绝入库',
      });
      setRejectedMsg(
        String(res?.message ?? '已上报水印/画质异常并驳回入库：建议更换无角标片源或调整超分档位后重新提交。'),
      );
      onRejected?.(meta.taskId);
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '上报水印异常失败，请重试');
    } finally {
      setReporting(false);
    }
  };

  const handleConfirm = async () => {
    if (!checked || submitting) return;
    setSubmitting(true);
    setErrorMsg(null);
    try {
      const res = await api.post<Record<string, unknown>>(`/api/v1/video-hd/${encodeURIComponent(meta.taskId)}/confirm`, {
        watermark_free: true,
        approved: true,
        note: note.trim(),
      });
      const nextAssetId = String(res?.output_asset_id ?? meta.outputAssetId ?? '');
      const nextUrl = String(
        res?.download_url ?? res?.output_url ?? (nextAssetId ? buildAssetDownloadUrl(nextAssetId) : meta.enhancedUrl),
      );
      setUnlockedUrl(nextUrl);
      onConfirmed(meta.taskId, nextUrl);
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '无水印确认提交失败，请重试');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="studio-card rounded-2xl p-5 space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          {isUnlocked ? <Unlock className="h-4 w-4 text-[var(--status-ok)]" /> : <Lock className="h-4 w-4 text-[var(--status-warn)]" />}
          <h3 className="text-sm font-semibold text-[var(--text-primary)]">
            {isUnlocked ? '已通过无水印验收 · 正式成片已解锁' : '人工无水印预览验收门禁（确认前禁止下载）'}
          </h3>
        </div>
        <span
          className="rounded-full px-2.5 py-0.5 text-[11px] font-medium"
          style={{
            backgroundColor: isUnlocked ? 'var(--status-ok-soft)' : 'var(--status-warn-soft)',
            color: isUnlocked ? 'var(--status-ok)' : 'var(--status-warn)',
          }}
        >
          {isUnlocked ? '已入素材库（视频高清处理）' : '下载与入库锁定中'}
        </span>
      </div>

      {!isUnlocked ? (
        <div className="space-y-3">
          <label className="flex cursor-pointer items-start gap-2.5 rounded-xl border border-[var(--border-strong)] bg-[var(--bg-elevated)] p-3.5">
            <input type="checkbox" checked={checked} onChange={(e) => setChecked(e.target.checked)} className="mt-0.5 h-4 w-4 shrink-0 accent-[var(--accent)]" />
            <span className="text-xs font-medium leading-relaxed text-[var(--text-primary)]">
              我已完整回放预览，确认画面清晰且无任何水印/花屏异常
            </span>
          </label>
          <input
            type="text"
            value={note}
            onChange={(e) => setNote(e.target.value)}
            placeholder="可选验收备注（如：细节锐利、无角标水印、音画同步正常）"
            className="studio-input w-full rounded-xl px-3 py-2 text-xs"
          />
          {errorMsg && <div className="rounded-lg bg-[var(--status-err-soft)] px-3 py-2 text-xs text-[var(--status-err)]">{errorMsg}</div>}
          {rejectedMsg && <div className="rounded-lg border border-[var(--status-warn)] bg-[var(--status-warn-soft)] px-3 py-2 text-xs text-[var(--status-warn)]">{rejectedMsg}</div>}
          <div className="flex flex-wrap items-center gap-2.5">
            <button
              type="button"
              disabled={!checked || submitting || reporting}
              onClick={handleConfirm}
              className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-45"
            >
              {submitting ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <ShieldCheck className="h-4 w-4" />}
              <span>确认无水印并解锁入库</span>
            </button>
            <button
              type="button"
              disabled={reporting || submitting}
              onClick={() => void handleReportWatermark()}
              className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--status-err)] bg-[var(--status-err-soft)] px-3.5 py-2 text-xs font-semibold text-[var(--status-err)] hover:opacity-90 disabled:opacity-45"
            >
              {reporting ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <AlertTriangle className="h-3.5 w-3.5" />}
              <span>报告有水印 / 驳回入库</span>
            </button>
            <button
              type="button"
              disabled
              title="请先勾选上方无水印声明并点击确认解锁"
              className="inline-flex cursor-not-allowed items-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] px-3.5 py-2 text-xs text-[var(--text-muted)] opacity-70"
            >
              <Lock className="h-3.5 w-3.5" /> 下载正式成片（锁定中）
            </button>
            <span className="inline-flex items-center gap-1 text-[11px] text-[var(--text-muted)]">
              <Lock className="h-3 w-3" /> 确认后解锁入库至「素材库 · 视频高清处理」
            </span>
          </div>
        </div>
      ) : (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-[var(--border-subtle)] bg-[var(--status-ok-soft)] p-3.5">
          <div className="flex items-center gap-2 text-xs font-medium text-[var(--status-ok)]">
            <CheckCircle2 className="h-4 w-4 shrink-0" />
            <span>无水印核验已完成，成片已解锁正式下载并写入素材库（视频高清处理）。</span>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <a
              href={downloadUrl || '#'}
              download
              target="_blank"
              rel="noreferrer"
              onClick={(e) => {
                if (!downloadUrl) e.preventDefault();
              }}
              className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--status-ok)] px-3.5 py-1.5 text-xs font-semibold text-[var(--accent-fg)] hover:opacity-90"
            >
              <Download className="h-3.5 w-3.5" /> 下载正式成片
            </a>
            <button
              type="button"
              onClick={() => navigate('/asset-lib', { state: { tab: 'videos', sourceTag: 'upscale_hd' } })}
              className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-strong)] bg-[var(--bg-surface)] px-3 py-1.5 text-xs font-medium text-[var(--text-primary)] hover:bg-[var(--bg-hover)]"
            >
              <ExternalLink className="h-3.5 w-3.5" /> 查看已入素材库
            </button>
          </div>
        </div>
      )}
    </div>
  );
};
