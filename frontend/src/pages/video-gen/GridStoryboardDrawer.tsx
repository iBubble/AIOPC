import React, { useMemo, useState } from 'react';
import { Film, Grid3X3, Loader2, X } from 'lucide-react';
import { ImageMaskCanvasModal } from '@/components/common/ImageMaskCanvasModal';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { api } from '@/lib/api';
import { uploadFileDirect } from '@/lib/uploader';
import { useEscapeKey } from '@/lib/useEscapeKey';
import type { TaskRecord } from '@/types/api';
import { GridStoryboardControls } from './GridStoryboardControls';
import { GridStoryboardShotCard } from './GridStoryboardShotCard';
import { appendAssetAuthToken } from './helpers';
import { buildGridCellsFromResponse, computeShotTimeline, getPendingAiShots, runBatchStoryboardAiWrite, validateGridComposeReady } from './gridHelpers';
import type { GridCellItem } from './types';

interface GridStoryboardDrawerProps {
  open: boolean;
  onClose: () => void;
  onTaskCreated: (task: TaskRecord) => void;
}

/** 6/9/18/25 宫格分镜完整闭环：裁边/去圆镜号 -> 逐镜 AI 看图写作 -> 框选修复首帧 -> 保留/完整双模式合成 */
export const GridStoryboardDrawer: React.FC<GridStoryboardDrawerProps> = ({ open, onClose, onTaskCreated }) => {
  const [gridCount, setGridCount] = useState<6 | 9 | 18 | 25>(9);
  const [aspectRatio, setAspectRatio] = useState('1:1');
  const [trimTopPct, setTrimTopPct] = useState(0);
  const [trimBottomPct, setTrimBottomPct] = useState(0);
  const [removeCornerBadge, setRemoveCornerBadge] = useState(true);
  const [brief, setBrief] = useState('');
  const [writer, setWriter] = useState<'qwen_local' | 'director_m4'>('qwen_local');
  const [sourceAssetId, setSourceAssetId] = useState('');
  const [cells, setCells] = useState<GridCellItem[]>([]);
  const [splitting, setSplitting] = useState(false);
  const [writingAi, setWritingAi] = useState(false);
  const [composing, setComposing] = useState<'all' | 'kept' | null>(null);
  const [statusText, setStatusText] = useState('');
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [repairIndex, setRepairIndex] = useState<number | null>(null);

  useEscapeKey(open, onClose);

  const timeline = useMemo(() => computeShotTimeline(cells), [cells]);
  const pendingAiCount = useMemo(() => getPendingAiShots(cells, writer).length, [cells, writer]);
  const allCheck = useMemo(() => validateGridComposeReady(cells, gridCount, 'all'), [cells, gridCount]);
  const keptCheck = useMemo(() => validateGridComposeReady(cells, gridCount, 'kept'), [cells, gridCount]);
  const hasExcluded = cells.some((c) => c.excluded);
  const busy = splitting || writingAi || composing !== null;

  if (!open) return null;

  const splitAsset = async (assetId: string) => {
    setSplitting(true);
    setErrorMsg(null);
    setStatusText('正在裁边拆格并检测圆形镜号...');
    try {
      const trimPct = Math.max(trimTopPct, trimBottomPct) / 100;
      const res = await api.post<unknown>('/api/v1/videos/grid-storyboard/split', {
        asset_id: assetId,
        grid_count: gridCount,
        crop_margin: trimPct,
        trim_percent: trimPct,
        trim_top_percent: trimTopPct / 100,
        trim_bottom_percent: trimBottomPct / 100,
        trim_margin: trimPct > 0,
        remove_corner_badge: removeCornerBadge,
        clear_corner_ratio: removeCornerBadge ? 0.12 : 0,
      });
      setCells(buildGridCellsFromResponse(res, gridCount, removeCornerBadge));
      setStatusText('');
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '宫格拆格失败，请检查图片尺寸与格数');
      setStatusText('');
    } finally {
      setSplitting(false);
    }
  };

  const handleUploadAndSplit = async (file: File) => {
    setSplitting(true);
    setErrorMsg(null);
    try {
      const asset = await uploadFileDirect(file, 'grid_storyboard');
      setSourceAssetId(asset.id);
      await splitAsset(asset.id);
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '上传宫格分镜图失败');
      setSplitting(false);
    }
  };

  const handleBatchAiWrite = async () => {
    setWritingAi(true);
    setErrorMsg(null);
    try {
      await runBatchStoryboardAiWrite(
        cells,
        brief,
        writer,
        setStatusText,
        (written) =>
          setCells((prev) =>
            prev.map((c) => {
              const hit = written.find((w) => w.index === c.index);
              return hit ? { ...c, editPrompt: hit.action, failedWriter: null, writeError: '' } : c;
            }),
          ),
        (index, msg, needsReplacement) =>
          setCells((prev) =>
            prev.map((c) => (c.index === index ? { ...c, failedWriter: writer, needsReplacement, writeError: msg } : c)),
          ),
      );
      setStatusText('');
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '批量看图写作失败');
    } finally {
      setWritingAi(false);
    }
  };

  const handleReplaceFrame = async (cell: GridCellItem, file: File) => {
    setStatusText(`正在替换第 ${cell.index} 镜首帧...`);
    try {
      const asset = await uploadFileDirect(file, 'grid_cell');
      const url = appendAssetAuthToken(asset.url || `/api/v1/assets/${encodeURIComponent(asset.id)}/download?inline=1`);
      setCells((p) => p.map((c) => (c.index === cell.index ? { ...c, asset_id: asset.id, url, skipWriting: false, failedWriter: null, needsReplacement: false, writeError: '' } : c)));
      setStatusText('');
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '替换首帧失败');
    }
  };

  const repairCell = repairIndex !== null ? cells.find((c) => c.index === repairIndex) ?? null : null;

  const handleCompose = async (scope: 'all' | 'kept') => {
    const check = scope === 'all' ? allCheck : keptCheck;
    if (!check.ok) {
      setErrorMsg(check.reason || '不满足合成条件');
      return;
    }
    const chosen = scope === 'all' ? cells : cells.filter((c) => !c.excluded);
    setComposing(scope);
    setErrorMsg(null);
    try {
      const res = await api.post<{ task?: TaskRecord; task_id?: string }>('/api/v1/videos/grid-storyboard/compose', {
        title: `${gridCount}宫格分镜${scope === 'kept' ? '保留镜头' : '完整成片'}`,
        source_asset_id: sourceAssetId,
        aspect_ratio: aspectRatio,
        fps: 24,
        grid_count: gridCount,
        template_duration_sec: keptCheck.targetDuration,
        generate_scope: scope,
        shots: cells.map((c, idx) => ({
          index: idx + 1,
          asset_id: c.asset_id || '',
          prompt: c.editPrompt.trim() || 'natural cinematic motion',
          duration_sec: c.durationSec,
          skip: scope === 'kept' ? c.excluded : false,
          status: c.excluded ? 'excluded' : c.skipWriting ? 'skip_ai' : 'active',
        })),
      });
      onTaskCreated(res.task ?? { id: res.task_id || `tsk_grid_${Date.now()}`, module: 'video', title: `${gridCount}宫格分镜 (${chosen.length} 镜)`, status: 'queued', progress: 5, stage: '宫格分镜逐镜渲染与硬切合成中' });
      onClose();
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '宫格合成提交失败');
    } finally {
      setComposing(null);
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] p-4 backdrop-blur-sm" onClick={onClose}>
      <div className="flex max-h-[90vh] w-full max-w-5xl flex-col overflow-hidden rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] shadow-[var(--shadow-popover)]" onClick={(e) => e.stopPropagation()}>
        <div className="flex items-center justify-between border-b border-[var(--border-subtle)] px-5 py-3.5">
          <div className="flex items-center gap-2"><Grid3X3 className="h-4 w-4 text-[var(--accent)]" /><h3 className="text-sm font-semibold text-[var(--text-primary)]">6 / 9 / 18 / 25 宫格分镜工作台（拆格 · AI 看图写词 · 框选修复）</h3></div>
          <button type="button" onClick={onClose} className="rounded-lg p-1 text-[var(--text-muted)] hover:text-[var(--text-primary)]"><X className="h-4 w-4" /></button>
        </div>
        <GridStoryboardControls gridCount={gridCount} aspectRatio={aspectRatio} trimTopPct={trimTopPct} trimBottomPct={trimBottomPct} removeCornerBadge={removeCornerBadge} brief={brief} writer={writer} hasSourceAsset={Boolean(sourceAssetId)} hasCells={cells.length > 0} pendingAiCount={pendingAiCount} busy={busy} splitting={splitting} writingAi={writingAi} onGridCount={(g) => { setGridCount(g); setCells([]); }} onAspectRatio={setAspectRatio} onTrimTop={setTrimTopPct} onTrimBottom={setTrimBottomPct} onRemoveBadge={setRemoveCornerBadge} onBrief={setBrief} onWriter={setWriter} onUploadFile={(f) => void handleUploadAndSplit(f)} onResplit={() => sourceAssetId && void splitAsset(sourceAssetId)} onBatchAiWrite={() => void handleBatchAiWrite()} />
        <div className="flex-1 overflow-y-auto p-5">
          {statusText && <p className="mb-2 text-xs font-medium text-[var(--accent)]">{statusText}</p>}
          {errorMsg && <p className="mb-3 text-xs text-[var(--status-err)]">{errorMsg}</p>}
          {cells.length === 0 ? (
            <div className="flex min-h-[220px] flex-col items-center justify-center rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-elevated)] p-6 text-center text-xs text-[var(--text-secondary)]">请选定宫格规格与上下裁边比例并上传分镜整图，支持逐镜 1s/2s 时长、暂不写/不使用切换与框选修复。</div>
          ) : (
            <div className="grid grid-cols-2 gap-3 sm:grid-cols-3">
              {timeline.map(({ cell, startSec, endSec }, idx) => (
                <GridStoryboardShotCard key={cell.id} cell={cell} idx={idx} startSec={startSec} endSec={endSec} busy={busy} onPatch={(patch) => setCells((p) => p.map((c) => (c.id === cell.id ? { ...c, ...patch } : c)))} onMove={(d) => setCells((p) => { const t = idx + d; if (t < 0 || t >= p.length) return p; const n = [...p]; [n[idx], n[t]] = [n[t], n[idx]]; return n.map((c, i) => ({ ...c, index: i + 1 })); })} onReplaceFrame={(f) => void handleReplaceFrame(cell, f)} onOpenRepairModal={() => setRepairIndex(cell.index)} />
              ))}
            </div>
          )}
        </div>
        <div className="flex flex-wrap items-center justify-between gap-2 border-t border-[var(--border-subtle)] px-5 py-3">
          <span className="font-mono text-xs text-[var(--text-muted)]">已填 {cells.filter((c) => !c.excluded && c.editPrompt.trim()).length} / {cells.filter((c) => !c.excluded).length} 镜 · 成片 {keptCheck.activeDuration} / {keptCheck.targetDuration} 秒</span>
          <div className="flex items-center gap-2">
            <button type="button" disabled={busy || !keptCheck.ok} onClick={() => void handleCompose('kept')} className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3.5 py-2 text-xs font-semibold text-[var(--accent)] disabled:opacity-45">
              {composing === 'kept' ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Film className="h-3.5 w-3.5" />}
              <span>生成保留镜头</span>
            </button>
            <button type="button" disabled={busy || hasExcluded || !allCheck.ok} onClick={() => void handleCompose('all')} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-semibold text-[var(--accent-fg)] disabled:opacity-45">
              {composing === 'all' ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Film className="h-3.5 w-3.5" />}
              <span>生成完整成片</span>
              <PointsCostBadge pricingKey="video_grid_compose" quantity={Math.max(1, cells.filter((c) => !c.excluded).length)} variant="on-accent" />
            </button>
          </div>
        </div>
      </div>
      <ImageMaskCanvasModal
        open={Boolean(repairCell)}
        imageUrl={repairCell ? appendAssetAuthToken(repairCell.url) : ''}
        assetId={repairCell?.asset_id}
        title={repairCell ? `第 ${repairCell.index} 镜首帧框选修复与解剖复审` : '框选修复首帧'}
        subtitle="框选或涂抹错误区域 -> AI 智能诊断 (/director/image-repair-plan) -> 局部重绘保框外原图 -> AI 解剖复审 (/director/image-repair-review，仅 pass 自动回填)。"
        writer={writer === 'director_m4' ? 'director_m4' : 'qwen'}
        aspectRatio={aspectRatio}
        autoApplyOnPass={true}
        onClose={() => setRepairIndex(null)}
        onApplied={(result) => {
          if (!repairCell) return;
          const nextUrl = appendAssetAuthToken(result.imageUrl);
          setCells((prev) =>
            prev.map((c) =>
              c.index === repairCell.index
                ? {
                    ...c,
                    url: nextUrl,
                    asset_id: result.assetId || c.asset_id,
                    repairOriginal: c.repairOriginal || { url: c.url, asset_id: c.asset_id },
                    repairComplete: true,
                    skipWriting: false,
                    failedWriter: null,
                    needsReplacement: false,
                    writeError: '',
                  }
                : c,
            ),
          );
          setStatusText(`第 ${repairCell.index} 镜首帧已完成 AI 复审并回填，请按新首帧核对动作词。`);
        }}
      />
    </div>
  );
};
