import React, { useEffect, useMemo, useState } from 'react';
import { Film, FolderOpen, Grid3X3, Loader2, Wand2, X } from 'lucide-react';
import { useNavigate } from 'react-router-dom';
import { ImageCompareLightboxModal } from '@/components/common/ImageCompareLightboxModal';
import { ImageMaskCanvasModal } from '@/components/common/ImageMaskCanvasModal';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { api } from '@/lib/api';
import { revokeBlobUrl } from '@/lib/mediaUrl';
import { uploadFileDirect } from '@/lib/uploader';
import { useEscapeKey } from '@/lib/useEscapeKey';
import type { TaskRecord } from '@/types/api';
import { GridStoryboardAssetPickerModal } from './GridStoryboardAssetPickerModal';
import { GridStoryboardControls } from './GridStoryboardControls';
import { GridStoryboardShotCard } from './GridStoryboardShotCard';
import { appendAssetAuthToken } from './helpers';
import {
  buildCellsFromReuseTask,
  buildGridCellsFromInspect,
  buildGridCellsFromResponse,
  computeAutoRerunIndices,
  computeShotTimeline,
  detectAspectRatioFromSize,
  getPendingAiShots,
  runBatchStoryboardAiWrite,
  upgradeLegacyShortCells,
  validateGridComposeReady,
  type InspectedShotPromptSeed,
} from './gridHelpers';
import type { GridCellItem, GridQualityPreset } from './types';

interface GridStoryboardDrawerProps {
  open: boolean;
  initialAssetId?: string;
  onConsumedInitialAsset?: () => void;
  reusableGridTasks?: TaskRecord[];
  initialReuseTask?: TaskRecord | null;
  onConsumedReuseTask?: () => void;
  onClose: () => void;
  onOpenGridMaker?: () => void;
  onTaskCreated: (task: TaskRecord) => void;
  onSendFramesToSmartVideo?: (payload: {
    firstFrame: { assetId: string; name: string; url: string };
    lastFrame?: { assetId: string; name: string; url: string };
    prompt: string;
    aspectRatio: string;
  }) => void;
}

/** 6/9/18/25 宫格分镜完整闭环：素材库导入识格/裁边 -> 逐镜 AI 看图写作 -> 框选修复首帧 -> 保留/完整双模式合成 */
export const GridStoryboardDrawer: React.FC<GridStoryboardDrawerProps> = ({
  open,
  initialAssetId,
  onConsumedInitialAsset,
  reusableGridTasks = [],
  initialReuseTask = null,
  onConsumedReuseTask,
  onClose,
  onOpenGridMaker,
  onTaskCreated,
  onSendFramesToSmartVideo,
}) => {
  const navigate = useNavigate();
  const [gridCount, setGridCount] = useState<6 | 9 | 18 | 25>(9);
  const [aspectRatio, setAspectRatio] = useState('16:9');
  const [aspectRatioManual, setAspectRatioManual] = useState(false);
  const [detectedCellAspectRatio, setDetectedCellAspectRatio] = useState('');
  const [trimTopPct, setTrimTopPct] = useState(0);
  const [trimBottomPct, setTrimBottomPct] = useState(0);
  const [removeCornerBadge, setRemoveCornerBadge] = useState(true);
  const [brief, setBrief] = useState('');
  const [writer, setWriter] = useState<'qwen_local' | 'director_m4'>('qwen_local');
  const [sourceAssetId, setSourceAssetId] = useState('');
  const [cells, setCells] = useState<GridCellItem[]>([]);
  const [reuseTaskId, setReuseTaskId] = useState('');
  const [rerunIndices, setRerunIndices] = useState<Set<number>>(() => new Set());
  const [splitting, setSplitting] = useState(false);
  const [writingAi, setWritingAi] = useState(false);
  const [autoSfx, setAutoSfx] = useState(true);
  const [autoBgm, setAutoBgm] = useState(true);
  const [qualityPreset, setQualityPreset] = useState<GridQualityPreset>('cinema_16');
  const [shortEdge, setShortEdge] = useState<768 | 544>(768);
  const [antiLiquify, setAntiLiquify] = useState<'balanced' | 'max' | 'off'>('max');
  const [faceRefine, setFaceRefine] = useState(true);
  const [composing, setComposing] = useState<'all' | 'kept' | null>(null);
  const [statusText, setStatusText] = useState('');
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [repairIndex, setRepairIndex] = useState<number | null>(null);
  const [pickerOpen, setPickerOpen] = useState(false);
  const [lightboxIdx, setLightboxIdx] = useState<number | null>(null);

  useEscapeKey(open && !pickerOpen && lightboxIdx === null, onClose);

  const timeline = useMemo(() => computeShotTimeline(cells), [cells]);
  const pendingAiCount = useMemo(() => getPendingAiShots(cells, writer).length, [cells, writer]);
  const allCheck = useMemo(() => validateGridComposeReady(cells, gridCount, 'all'), [cells, gridCount]);
  const keptCheck = useMemo(() => validateGridComposeReady(cells, gridCount, 'kept'), [cells, gridCount]);
  const hasExcluded = cells.some((c) => c.excluded);
  const chainedCount = useMemo(
    () => cells.filter((c, i) => i > 0 && !c.excluded && c.chainPrev).length,
    [cells],
  );
  const fastForwardChainCount = useMemo(
    () =>
      cells.filter((c, i) => {
        if (c.excluded || c.durationSec >= 3) return false;
        const nextActive = cells.slice(i + 1).find((n) => !n.excluded);
        return Boolean(nextActive?.chainPrev);
      }).length,
    [cells],
  );
  const busy = splitting || writingAi || composing !== null;

  const splitAsset = async (
    assetId: string,
    overrideCount?: 6 | 9 | 18 | 25,
    presetShots?: InspectedShotPromptSeed[],
  ): Promise<{ cells: GridCellItem[]; detectedRatio: string } | null> => {
    const targetCount = overrideCount ?? gridCount;
    setSplitting(true);
    setErrorMsg(null);
    setStatusText(`正在按 ${targetCount} 宫格裁边拆格并检测圆形镜号...`);
    try {
      const trimPct = Math.max(trimTopPct, trimBottomPct) / 100;
      const res = await api.post<unknown>('/api/v1/videos/grid-storyboard/split', {
        asset_id: assetId,
        grid_count: targetCount,
        crop_margin: trimPct,
        trim_percent: trimPct,
        trim_top_percent: trimTopPct / 100,
        trim_bottom_percent: trimBottomPct / 100,
        trim_margin: trimPct > 0,
        remove_corner_badge: removeCornerBadge,
        clear_corner_ratio: removeCornerBadge ? 0.12 : 0,
      });
      const resObj = (res && typeof res === 'object' ? res : {}) as {
        aspect_ratio?: string;
        cell_width?: number;
        cell_height?: number;
      };
      const rawBuilt = buildGridCellsFromResponse(res, targetCount, removeCornerBadge, presetShots);
      const { cells: builtCells, upgraded } = upgradeLegacyShortCells(rawBuilt);
      const detectedRatio =
        (typeof resObj.aspect_ratio === 'string' && resObj.aspect_ratio.trim()) ||
        detectAspectRatioFromSize(
          Number(resObj.cell_width) || builtCells[0]?.width,
          Number(resObj.cell_height) || builtCells[0]?.height,
        );
      setCells(builtCells);
      if (detectedRatio) {
        setDetectedCellAspectRatio(detectedRatio);
        setAspectRatio(detectedRatio);
        setAspectRatioManual(false);
      }
      const ratioNote = detectedRatio ? ` · 已自动识别单格画幅 ${detectedRatio}` : '';
      setStatusText(
        upgraded
          ? `检测到旧版 1–2s 预设，已按 ${targetCount} 宫格自动调整为 4–5s 原生节奏以防一镜到底倍速畸变（可逐镜微调）${ratioNote}。`
          : presetShots && presetShots.length > 0
            ? `已按 ${targetCount} 宫格拆格，并自动调出对应 ${presetShots.length} 镜分镜提示词${ratioNote}。`
            : `已按 ${targetCount} 宫格完成拆格${ratioNote}。`,
      );
      return { cells: builtCells, detectedRatio };
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '宫格拆格失败，请检查图片尺寸与格数');
      setStatusText('');
      return null;
    } finally {
      setSplitting(false);
    }
  };

  const syncReuseTaskSettings = (t: TaskRecord, curCells: GridCellItem[], knownDetectedRatio?: string) => {
    const snap = (t.params_snapshot ?? {}) as Record<string, unknown>;
    const measuredRatio =
      knownDetectedRatio ||
      detectAspectRatioFromSize(curCells[0]?.width, curCells[0]?.height) ||
      detectedCellAspectRatio;
    const snapRatio = typeof snap.aspect_ratio === 'string' ? snap.aspect_ratio.trim() : '';
    let ratioCorrectedFrom = '';
    if (measuredRatio && snapRatio && measuredRatio !== snapRatio) {
      setAspectRatio(measuredRatio);
      setDetectedCellAspectRatio(measuredRatio);
      setAspectRatioManual(false);
      ratioCorrectedFrom = snapRatio;
    } else if (snapRatio) {
      setAspectRatio(snapRatio);
      setAspectRatioManual(Boolean(snap.aspect_ratio_explicit));
    } else if (measuredRatio) {
      setAspectRatio(measuredRatio);
      setAspectRatioManual(false);
    }
    if (typeof snap.brief === 'string' && !brief.trim()) setBrief(snap.brief);
    const qp = String(snap.quality_preset ?? '');
    if (qp === 'cinema_16' || qp === 'cinema_21' || qp === 'cinema_max' || qp === 'pika_fast' || qp === 'turbo_8') setQualityPreset(qp);
    if (Number(snap.short_edge) === 544 || Number(snap.short_edge) === 768) setShortEdge(Number(snap.short_edge) as 768 | 544);
    const al = String(snap.anti_liquify ?? '');
    if (al === 'balanced' || al === 'max' || al === 'off') setAntiLiquify(al);
    if (typeof snap.face_refine === 'boolean') setFaceRefine(snap.face_refine);
    if (typeof snap.auto_sfx === 'boolean') setAutoSfx(snap.auto_sfx);
    if (typeof snap.auto_bgm === 'boolean') setAutoBgm(snap.auto_bgm);

    const prevShots = Array.isArray(snap.shots) ? (snap.shots as Array<Record<string, unknown>>) : [];
    const byIdx = new Map<number, Record<string, unknown>>();
    for (const s of prevShots) {
      const no = Number(s.index ?? 0);
      if (no > 0) byIdx.set(no, s);
    }
    const merged = curCells.map((c, idx) => {
      const old = byIdx.get(c.index);
      if (!old) return c;
      const oldDur = Math.round(Number(old.duration_sec));
      return {
        ...c,
        editPrompt: String(old.prompt ?? c.editPrompt ?? '').trim() || c.editPrompt,
        durationSec: oldDur >= 1 && oldDur <= 10 ? oldDur : c.durationSec,
        chainPrev: idx > 0 && typeof old.chain_prev === 'boolean' ? old.chain_prev : c.chainPrev,
      };
    });
    const autoSet = computeAutoRerunIndices(merged, t);
    setCells(merged);
    setReuseTaskId(t.id || t.task_id || '');
    setRerunIndices(autoSet);
    const tid = t.id || t.task_id || '';
    const corrNote = ratioCorrectedFrom
      ? `（原任务画幅 ${ratioCorrectedFrom} 与单格实测 ${measuredRatio} 不符，已自动校正为 ${measuredRatio}）`
      : '';
    setStatusText(`已关联原任务 ${tid}：自动选定 ${autoSet.size} 段重跑（含受影响连续前驱），其余 ${Math.max(0, merged.length - autoSet.size)} 段直接复用原成片与 BGM${corrNote}。`);
  };

  const handleSelectReuseTask = async (targetId: string) => {
    if (!targetId) {
      setReuseTaskId('');
      setRerunIndices(new Set());
      return;
    }
    const t = reusableGridTasks.find((x) => (x.id || x.task_id || '') === targetId);
    if (!t) return;
    if (cells.length > 0) {
      syncReuseTaskSettings(t, cells);
      return;
    }
    const snap = (t.params_snapshot ?? {}) as Record<string, unknown>;
    const srcAid = typeof snap.source_asset_id === 'string' ? snap.source_asset_id.trim() : '';
    if (srcAid) {
      await handleImportFromLibrary(srcAid, t);
      return;
    }
    syncReuseTaskSettings(t, buildCellsFromReuseTask(t));
  };

  const handleImportFromLibrary = async (assetId: string, attachReuseTask?: TaskRecord) => {
    if (!assetId) return;
    setSplitting(true);
    setErrorMsg(null);
    setStatusText('正在读取素材库分镜并智能判断 6/9/18/25 宫格规格...');
    try {
      const res = await api.post<{
        detected_grid_count?: number;
        confidence?: number;
        detection_source?: string;
        aspect_ratio?: string;
        story_prompt?: string;
        has_saved_cells?: boolean;
        shots?: InspectedShotPromptSeed[];
      }>('/api/v1/videos/grid-storyboard/inspect-asset', { asset_id: assetId });

      const rawCnt = Number(res.detected_grid_count ?? 9);
      const detectedCount: 6 | 9 | 18 | 25 = rawCnt === 6 || rawCnt === 18 || rawCnt === 25 ? rawCnt : 9;
      setGridCount(detectedCount);
      const inspectedRatio = typeof res.aspect_ratio === 'string' ? res.aspect_ratio.trim() : '';
      if (inspectedRatio) {
        setDetectedCellAspectRatio(inspectedRatio);
        setAspectRatio(inspectedRatio);
        setAspectRatioManual(false);
      }
      if (res.story_prompt) {
        setBrief(res.story_prompt.replace(/@\[[^\]|]+\|([^\]]+)\]/g, '').replace(/\s+/g, ' ').trim());
      }
      setSourceAssetId(assetId);

      const shotsList = Array.isArray(res.shots) ? res.shots : [];
      if (res.has_saved_cells && shotsList.length > 0) {
        const { cells: builtCells, upgraded } = upgradeLegacyShortCells(buildGridCellsFromInspect(shotsList, detectedCount));
        if (attachReuseTask) {
          syncReuseTaskSettings(attachReuseTask, builtCells, inspectedRatio);
        } else {
          setCells(builtCells);
          setStatusText(
            upgraded
              ? `已导入 ${detectedCount} 宫格（${shotsList.length} 镜）；检测到旧版 1–2s 预设，已自动调整为 4–5s 原生节奏以防一镜到底倍速畸变（可逐镜微调）。`
              : `已从素材库自动识别为 ${detectedCount} 宫格，秒载全部 ${shotsList.length} 镜高清首帧与拆分提示词！`,
          );
        }
        setSplitting(false);
        return;
      }
      const srcLabel = res.detection_source === 'filename' ? '文件名匹配' : '像素网格识别';
      const pct = Math.round(Number(res.confidence ?? 0.8) * 100);
      setStatusText(`已判断为 ${detectedCount} 宫格（${srcLabel} · 置信度 ${pct}%），正在自动拆格...`);
      const splitOut = await splitAsset(assetId, detectedCount, shotsList);
      if (attachReuseTask && splitOut && splitOut.cells.length > 0) {
        syncReuseTaskSettings(attachReuseTask, splitOut.cells, splitOut.detectedRatio || inspectedRatio);
      }
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '导入素材库分镜失败');
      setStatusText('');
      setSplitting(false);
    }
  };

  useEffect(() => {
    if (!open || !initialAssetId) return;
    onConsumedInitialAsset?.();
    void handleImportFromLibrary(initialAssetId);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, initialAssetId]);

  useEffect(() => {
    if (!open || !initialReuseTask) return;
    onConsumedReuseTask?.();
    void handleSelectReuseTask(initialReuseTask.id || initialReuseTask.task_id || '');
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, initialReuseTask]);

  if (!open) return null;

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
      const isPartial = Boolean(reuseTaskId);
      const rerunList = isPartial ? Array.from(rerunIndices).sort((a, b) => a - b) : [];
      if (isPartial && rerunList.length === 0) {
        setErrorMsg('请至少勾选 1 个需要局部重跑的片段');
        setComposing(null);
        return;
      }
      const res = await api.post<{ task?: TaskRecord; task_id?: string }>('/api/v1/videos/grid-storyboard/compose', {
        title: `${gridCount}宫格分镜${scope === 'kept' ? '保留镜头' : '完整成片'}`,
        source_asset_id: sourceAssetId,
        reuse_task_id: isPartial ? reuseTaskId : undefined,
        rerun_indices: isPartial ? rerunList : undefined,
        brief: brief.trim(),
        aspect_ratio: aspectRatio,
        aspect_ratio_explicit: aspectRatioManual,
        fps: 24,
        grid_count: gridCount,
        template_duration_sec: keptCheck.targetDuration,
        generate_scope: scope,
        auto_sfx: autoSfx,
        auto_bgm: autoBgm,
        quality_preset: qualityPreset,
        short_edge: shortEdge,
        anti_liquify: antiLiquify,
        face_refine: faceRefine,
        crf: qualityPreset === 'cinema_max' ? 15 : 16,
        shots: cells.map((c, idx) => ({
          index: idx + 1,
          asset_id: c.asset_id || '',
          title: c.shotTitle || '',
          visual_prompt: c.visualPrompt || '',
          prompt: c.editPrompt.trim() || 'natural cinematic motion',
          duration_sec: c.durationSec,
          chain_prev: idx > 0 ? c.chainPrev : false,
          skip: scope === 'kept' ? c.excluded : false,
          status: c.excluded ? 'excluded' : c.skipWriting ? 'skip_ai' : 'active',
        })),
      });
      onTaskCreated(res.task ?? { id: res.task_id || `tsk_grid_${Date.now()}`, module: 'video', title: `${gridCount}宫格分镜 (${chosen.length} 镜)`, status: 'queued', progress: 5, stage: '宫格分镜逐镜渲染与音画合成中' });
      cells.forEach((c) => revokeBlobUrl(c.url));
      setSourceAssetId('');
      setCells([]);
      setReuseTaskId('');
      setRerunIndices(new Set());
      setBrief('');
      setGridCount(9);
      setAspectRatio('16:9');
      setAspectRatioManual(false);
      setDetectedCellAspectRatio('');
      setTrimTopPct(0);
      setTrimBottomPct(0);
      setRemoveCornerBadge(true);
      setWriter('qwen_local');
      setAutoSfx(true);
      setAutoBgm(true);
      setQualityPreset('cinema_16');
      setShortEdge(768);
      setAntiLiquify('max');
      setFaceRefine(true);
      setStatusText('');
      setErrorMsg(null);
      setRepairIndex(null);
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
        <GridStoryboardControls
          gridCount={gridCount}
          aspectRatio={aspectRatio}
          detectedCellAspectRatio={detectedCellAspectRatio}
          trimTopPct={trimTopPct}
          trimBottomPct={trimBottomPct}
          removeCornerBadge={removeCornerBadge}
          brief={brief}
          writer={writer}
          hasSourceAsset={Boolean(sourceAssetId)}
          hasCells={cells.length > 0}
          pendingAiCount={pendingAiCount}
          busy={busy}
          splitting={splitting}
          writingAi={writingAi}
          onGridCount={(g) => { setGridCount(g); setCells([]); }}
          onAspectRatio={(r) => { setAspectRatio(r); setAspectRatioManual(true); }}
          onSyncDetectedAspectRatio={
            detectedCellAspectRatio
              ? () => {
                  setAspectRatio(detectedCellAspectRatio);
                  setAspectRatioManual(false);
                }
              : undefined
          }
          onTrimTop={setTrimTopPct}
          onTrimBottom={setTrimBottomPct}
          onRemoveBadge={setRemoveCornerBadge}
          onBrief={setBrief}
          onWriter={setWriter}
          onUploadFile={(f) => void handleUploadAndSplit(f)}
          onOpenAssetPicker={() => setPickerOpen(true)}
          onGoCreateGrid={() => {
            onClose();
            if (onOpenGridMaker) onOpenGridMaker();
            else navigate('/video-gen?tab=grid-storyboard');
          }}
          onResplit={() => sourceAssetId && void splitAsset(sourceAssetId)}
          onBatchAiWrite={() => void handleBatchAiWrite()}
          onChainAll={() => setCells((p) => p.map((c, idx) => ({ ...c, chainPrev: idx > 0 })))}
          onUnchainAll={() => setCells((p) => p.map((c) => ({ ...c, chainPrev: false })))}
          onNormalizeDur4s={() => setCells((p) => p.map((c) => ({ ...c, durationSec: 4 })))}
        />
        <div className="flex-1 overflow-y-auto p-5">
          {statusText && <p className="mb-2 text-xs font-medium text-[var(--accent)]">{statusText}</p>}
          {errorMsg && <p className="mb-3 text-xs text-[var(--status-err)]">{errorMsg}</p>}
          {cells.length > 0 && reusableGridTasks.length > 0 && (
            <div className="mb-3 flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)]/50 px-3 py-2 text-xs">
              <div className="flex flex-wrap items-center gap-2">
                <span className="font-semibold text-[var(--accent)]">局部重跑复用</span>
                <select
                  aria-label="局部重跑复用历史任务"
                  disabled={busy}
                  value={reuseTaskId}
                  onChange={(e) => void handleSelectReuseTask(e.target.value)}
                  className="studio-input max-w-[280px] rounded-lg px-2 py-1 font-mono text-[11px]"
                >
                  <option value="">全量新生成（不复用历史分段）</option>
                  {reusableGridTasks.map((t) => {
                    const tid = t.id || t.task_id || '';
                    return (
                      <option key={tid} value={tid}>
                        复用 {tid} · {t.title || '宫格合成'}
                      </option>
                    );
                  })}
                </select>
                {reuseTaskId && (
                  <span className="font-mono text-[11px] text-[var(--text-secondary)]">
                    重跑 {rerunIndices.size} 段 · 复用 {Math.max(0, cells.filter((c) => !c.excluded).length - rerunIndices.size)} 段
                  </span>
                )}
              </div>
              {reuseTaskId && (
                <div className="flex items-center gap-1.5 text-[11px]">
                  <button
                    type="button"
                    disabled={busy}
                    onClick={() => {
                      const t = reusableGridTasks.find((x) => (x.id || x.task_id || '') === reuseTaskId);
                      if (t) setRerunIndices(computeAutoRerunIndices(cells, t));
                    }}
                    className="rounded border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-0.5 text-[var(--text-secondary)] hover:text-[var(--accent)]"
                  >
                    智能标出变更段
                  </button>
                  <button
                    type="button"
                    disabled={busy}
                    onClick={() => setRerunIndices(new Set(cells.filter((c) => !c.excluded).map((c) => c.index)))}
                    className="rounded border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-0.5 text-[var(--text-secondary)] hover:text-[var(--accent)]"
                  >
                    全选
                  </button>
                  <button
                    type="button"
                    disabled={busy}
                    onClick={() => setRerunIndices(new Set())}
                    className="rounded border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-0.5 text-[var(--text-secondary)] hover:text-[var(--accent)]"
                  >
                    清空
                  </button>
                </div>
              )}
            </div>
          )}
          {cells.length === 0 ? (
            <div className="flex min-h-[220px] flex-col items-center justify-center gap-3 rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-elevated)] p-6 text-center text-xs text-[var(--text-secondary)]">
              <p>请上传 6/9/18/25 宫格图，或点击「导入素材库分镜」自动识别格数并调出已保存的分镜提示词。</p>
              <div className="flex flex-wrap items-center justify-center gap-2">
                <button type="button" onClick={() => setPickerOpen(true)} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-2 text-xs font-semibold text-[var(--accent-fg)]">
                  <FolderOpen className="h-3.5 w-3.5" />
                  <span>导入素材库分镜</span>
                </button>
                <button
                  type="button"
                  onClick={() => {
                    onClose();
                    if (onOpenGridMaker) onOpenGridMaker();
                    else navigate('/video-gen?tab=grid-storyboard');
                  }}
                  className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3.5 py-2 text-xs font-semibold text-[var(--accent)]"
                >
                  <Wand2 className="h-3.5 w-3.5" />
                  <span>没有宫格图？去宫格分镜图制作 →</span>
                </button>
              </div>
            </div>
          ) : (
            <div className="grid grid-cols-2 gap-3 sm:grid-cols-3">
              {timeline.map(({ cell, startSec, endSec }, idx) => {
                const nextActive = cells.slice(idx + 1).find((n) => !n.excluded);
                const chainsIntoNext = !cell.excluded && Boolean(nextActive?.chainPrev);
                return (
                <GridStoryboardShotCard
                  key={cell.id}
                  cell={cell}
                  idx={idx}
                  startSec={startSec}
                  endSec={endSec}
                  chainsIntoNext={chainsIntoNext}
                  partialRerunMode={Boolean(reuseTaskId)}
                  selectedForRerun={rerunIndices.has(cell.index)}
                  onToggleRerun={() =>
                    setRerunIndices((prev) => {
                      const next = new Set(prev);
                      if (next.has(cell.index)) next.delete(cell.index);
                      else next.add(cell.index);
                      return next;
                    })
                  }
                  busy={busy}
                  onPatch={(patch) => setCells((p) => p.map((c) => (c.id === cell.id ? { ...c, ...patch } : c)))}
                  onMove={(d) => setCells((p) => { const t = idx + d; if (t < 0 || t >= p.length) return p; const n = [...p]; [n[idx], n[t]] = [n[t], n[idx]]; return n.map((c, i) => ({ ...c, index: i + 1 })); })}
                  onReplaceFrame={(f) => void handleReplaceFrame(cell, f)}
                  onOpenRepairModal={() => setRepairIndex(cell.index)}
                  onPreviewZoom={() => setLightboxIdx(idx)}
                  onSendToFirstFrame={
                    onSendFramesToSmartVideo && cell.asset_id
                      ? () => {
                          const nextCell = cells.slice(idx + 1).find((c) => !c.excluded && Boolean(c.asset_id));
                          onSendFramesToSmartVideo({
                            firstFrame: { assetId: cell.asset_id!, name: cell.shotTitle || `第${cell.index}镜`, url: cell.url },
                            lastFrame: nextCell?.asset_id
                              ? { assetId: nextCell.asset_id, name: nextCell.shotTitle || `第${nextCell.index}镜`, url: nextCell.url }
                              : undefined,
                            prompt: [cell.editPrompt, nextCell?.editPrompt].filter(Boolean).join(' ') || brief,
                            aspectRatio,
                          });
                          onClose();
                        }
                      : undefined
                  }
                />
                );
              })}
            </div>
          )}
        </div>
        <div className="space-y-2.5 border-t border-[var(--border-subtle)] bg-[var(--bg-elevated)]/60 px-5 py-3">
          <div className="flex flex-wrap items-center gap-2 text-xs">
            <label className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-1">
              <span className="text-[11px] font-medium text-[var(--text-secondary)]">画质档位</span>
              <select
                aria-label="画质档位"
                disabled={busy}
                value={qualityPreset}
                onChange={(e) => {
                  const next = e.target.value as GridQualityPreset;
                  setQualityPreset(next);
                  setAntiLiquify('max');
                }}
                className="bg-transparent text-xs font-medium text-[var(--text-primary)] outline-none"
              >
                <option value="cinema_16">16步全稠密均衡（默认推荐 · 提速~25%）</option>
                <option value="cinema_21">21步极致保留（电影精绘）</option>
                <option value="cinema_max">终稿超清 25步（全稠密最高画质）</option>
                <option value="pika_fast">Pika 4步极速锐利（全稠密）</option>
                <option value="turbo_8">Turbo 8步 Euler（全稠密防网格）</option>
              </select>
            </label>
            <label className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-1">
              <span className="text-[11px] font-medium text-[var(--text-secondary)]">分辨率</span>
              <select
                aria-label="输出分辨率"
                disabled={busy}
                value={shortEdge}
                onChange={(e) => setShortEdge(Number(e.target.value) === 544 ? 544 : 768)}
                className="bg-transparent font-mono text-xs text-[var(--text-primary)] outline-none"
              >
                <option value={768}>768p 原生高清</option>
                <option value={544}>544p 快速预览</option>
              </select>
            </label>
            <label className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-1">
              <span className="text-[11px] font-medium text-[var(--text-secondary)]">防液化</span>
              <select
                aria-label="防液化与去马赛克"
                disabled={busy || qualityPreset !== 'cinema_21'}
                value={antiLiquify}
                onChange={(e) => setAntiLiquify(e.target.value as 'balanced' | 'max' | 'off')}
                className="bg-transparent text-xs text-[var(--text-primary)] outline-none disabled:opacity-65"
                title={qualityPreset === 'cinema_21' ? 'balanced 兼顾速度与五官稳定；max 全稠密零马赛克' : '当前档位已自动锁定 max 全稠密零马赛克保护'}
              >
                <option value="balanced">balanced 均衡</option>
                <option value="max">max 全稠密零马赛克</option>
                <option value="off">off 极速缓存</option>
              </select>
            </label>
            <label className="inline-flex cursor-pointer items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1 text-xs text-[var(--text-primary)]">
              <input type="checkbox" disabled={busy} checked={faceRefine} onChange={(e) => setFaceRefine(e.target.checked)} className="accent-[var(--accent)]" />
              <span>人脸细节精修</span>
            </label>
            <label className="inline-flex cursor-pointer items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1 text-xs text-[var(--text-primary)]">
              <input type="checkbox" disabled={busy} checked={autoSfx} onChange={(e) => setAutoSfx(e.target.checked)} className="accent-[var(--accent)]" />
              <span>自动配音效</span>
            </label>
            <label className="inline-flex cursor-pointer items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1 text-xs text-[var(--text-primary)]">
              <input type="checkbox" disabled={busy} checked={autoBgm} onChange={(e) => setAutoBgm(e.target.checked)} className="accent-[var(--accent)]" />
              <span>自动配 BGM</span>
            </label>
          </div>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex flex-wrap items-center gap-2 text-xs">
              <span className="font-mono text-[var(--text-muted)]">
                已填 {cells.filter((c) => !c.excluded && c.editPrompt.trim()).length} / {cells.filter((c) => !c.excluded).length} 镜 · 预计成片 {keptCheck.activeDuration} 秒 · 已连续衔接 {chainedCount} 处
              </span>
              {fastForwardChainCount > 0 && (
                <span className="text-[11px] font-medium text-[var(--status-warn)]">
                  注意：有 {fastForwardChainCount} 个连续镜头 &lt;3s 将触发 2×~4× 加速，建议点上方「一键 4s/镜」保持全片匀速
                </span>
              )}
              {cells.length > 0 && !(keptCheck.ok || allCheck.ok) && (keptCheck.reason || allCheck.reason) && (
                <span className="text-[11px] font-medium text-[var(--status-warn)]">
                  （{hasExcluded ? keptCheck.reason : (allCheck.reason || keptCheck.reason)}）
                </span>
              )}
            </div>
            <div className="flex items-center gap-2">
              <button
                type="button"
                disabled={busy || !keptCheck.ok}
                title={keptCheck.ok ? '按已保留镜头生成成片' : (keptCheck.reason || '不满足合成条件')}
                onClick={() => void handleCompose('kept')}
                className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3.5 py-2 text-xs font-semibold text-[var(--accent)] disabled:opacity-45"
              >
                {composing === 'kept' ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Film className="h-3.5 w-3.5" />}
                <span>生成保留镜头</span>
              </button>
              <button
                type="button"
                disabled={busy || hasExcluded || !allCheck.ok || (Boolean(reuseTaskId) && rerunIndices.size === 0)}
                title={
                  Boolean(reuseTaskId) && rerunIndices.size === 0
                    ? '请至少勾选 1 个需要局部重跑的片段'
                    : !hasExcluded && allCheck.ok
                      ? '按全部镜头顺序生成完整成片'
                      : (allCheck.reason || '不满足完整成片条件')
                }
                onClick={() => void handleCompose('all')}
                className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-semibold text-[var(--accent-fg)] disabled:opacity-45"
              >
                {composing === 'all' ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Film className="h-3.5 w-3.5" />}
                <span>{reuseTaskId ? `局部重跑 ${rerunIndices.size} 段并重拼` : '生成完整成片'}</span>
                <PointsCostBadge
                  pricingKey="video_grid_compose"
                  quantity={reuseTaskId ? Math.max(1, rerunIndices.size) : Math.max(1, cells.filter((c) => !c.excluded).length)}
                  variant="on-accent"
                />
              </button>
            </div>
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
      <GridStoryboardAssetPickerModal
        open={pickerOpen}
        onClose={() => setPickerOpen(false)}
        onSelect={(aid) => void handleImportFromLibrary(aid)}
      />
      <ImageCompareLightboxModal
        open={lightboxIdx !== null}
        title="宫格单镜高清预览"
        items={cells.map((c) => ({
          url: c.url,
          label: `第 #${String(c.index).padStart(2, '0')} 镜${c.shotTitle ? ` · ${c.shotTitle}` : ''}`,
          caption: c.editPrompt || c.visualPrompt,
        }))}
        initialIndex={lightboxIdx ?? 0}
        onClose={() => setLightboxIdx(null)}
      />
    </div>
  );
};
