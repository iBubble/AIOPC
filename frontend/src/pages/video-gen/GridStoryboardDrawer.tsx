import React, { useRef, useState } from 'react';
import { ArrowDown, ArrowUp, CheckSquare, Film, Grid3X3, Loader2, Square, Upload, X } from 'lucide-react';
import { api } from '@/lib/api';
import { uploadFileDirect } from '@/lib/uploader';
import { useEscapeKey } from '@/lib/useEscapeKey';
import type { TaskRecord } from '@/types/api';
import { unwrapVideoList } from './helpers';
import type { GridCellItem } from './types';

interface GridStoryboardDrawerProps {
  open: boolean;
  onClose: () => void;
  onTaskCreated: (task: TaskRecord) => void;
}

const GRID_OPTIONS: (6 | 9 | 18 | 25)[] = [6, 9, 18, 25];

/** 6/9/18/25 宫格分镜拆格器：上传宫格图拆格 -> 选镜排序 -> 单镜修图词 -> 一键静音硬切合成 */
export const GridStoryboardDrawer: React.FC<GridStoryboardDrawerProps> = ({ open, onClose, onTaskCreated }) => {
  const inputRef = useRef<HTMLInputElement | null>(null);
  const [gridCount, setGridCount] = useState<6 | 9 | 18 | 25>(9);
  const [sourceAssetId, setSourceAssetId] = useState('');
  const [cells, setCells] = useState<GridCellItem[]>([]);
  const [splitting, setSplitting] = useState(false);
  const [composing, setComposing] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  useEscapeKey(open, onClose);

  if (!open) return null;

  const handleUploadAndSplit = async (file: File) => {
    setSplitting(true);
    setErrorMsg(null);
    try {
      const asset = await uploadFileDirect(file, 'grid_storyboard');
      setSourceAssetId(asset.id);
      const res = await api.post<unknown>('/api/v1/videos/grid-storyboard/split', {
        asset_id: asset.id,
        grid_count: gridCount,
        trim_margin: true,
      });
      const rawCells = unwrapVideoList<Record<string, unknown>>(res);
      setCells(
        rawCells.map((c, idx) => ({
          id: String(c.id ?? `cell_${idx + 1}`),
          index: Number(c.index ?? idx + 1),
          url: String(c.url ?? c.image_url ?? ''),
          asset_id: typeof c.asset_id === 'string' ? c.asset_id : undefined,
          selected: true,
          editPrompt: '',
          inpaintPrompt: '',
        })),
      );
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '宫格拆格失败，请检查图片尺寸与格数');
    } finally {
      setSplitting(false);
    }
  };

  const moveCell = (idx: number, delta: -1 | 1) => {
    const target = idx + delta;
    if (target < 0 || target >= cells.length) return;
    setCells((prev) => {
      const next = [...prev];
      [next[idx], next[target]] = [next[target], next[idx]];
      return next;
    });
  };

  const handleCompose = async () => {
    const chosen = cells.filter((c) => c.selected);
    if (chosen.length === 0) return;
    setComposing(true);
    setErrorMsg(null);
    try {
      const res = await api.post<{ task?: TaskRecord; task_id?: string }>('/api/v1/videos/grid-storyboard/compose', {
        title: `${gridCount}宫格分镜硬切合成`,
        source_asset_id: sourceAssetId,
        aspect_ratio: '16:9',
        fps: 24,
        shots: chosen.map((c, order) => ({
          index: order + 1,
          asset_id: c.asset_id || '',
          prompt: c.editPrompt.trim() || '自然平滑电影感微动效',
          inpaint_prompt: c.inpaintPrompt?.trim() || undefined,
          duration_sec: 2,
          skip: false,
        })),
      });
      onTaskCreated(
        res.task ?? {
          id: res.task_id || `tsk_grid_${Date.now()}`,
          module: 'video',
          title: `${gridCount}宫格分镜静音硬切合成 (${chosen.length} 镜)`,
          status: 'queued',
          progress: 5,
          stage: '宫格分镜逐镜渲染与硬切合成中',
        },
      );
      onClose();
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '宫格硬切合成提交失败');
    } finally {
      setComposing(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] p-4 backdrop-blur-sm" onClick={onClose}>
      <div
        className="flex max-h-[88vh] w-full max-w-4xl flex-col overflow-hidden rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] shadow-[var(--shadow-popover)]"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center justify-between border-b border-[var(--border-subtle)] px-5 py-3.5">
          <div className="flex items-center gap-2">
            <Grid3X3 className="h-4 w-4 text-[var(--accent)]" />
            <h3 className="text-sm font-semibold text-[var(--text-primary)]">6 / 9 / 18 / 25 宫格分镜拆格与静音硬切合成器</h3>
          </div>
          <button type="button" onClick={onClose} className="rounded-lg p-1 text-[var(--text-muted)] hover:text-[var(--text-primary)]">
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-5 py-3">
          <div className="flex items-center gap-1.5">
            <span className="text-xs text-[var(--text-secondary)]">宫格规格：</span>
            {GRID_OPTIONS.map((g) => (
              <button
                key={g}
                type="button"
                onClick={() => setGridCount(g)}
                className={`rounded-lg border px-2.5 py-1 font-mono text-xs font-medium ${
                  gridCount === g
                    ? 'border-[var(--accent)] bg-[var(--accent-soft)] text-[var(--accent)]'
                    : 'border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-secondary)]'
                }`}
              >
                {g} 宫格
              </button>
            ))}
          </div>
          <input
            ref={inputRef}
            type="file"
            accept="image/*"
            className="hidden"
            onChange={(e) => {
              const f = e.target.files?.[0];
              if (f) void handleUploadAndSplit(f);
              e.target.value = '';
            }}
          />
          <button
            type="button"
            disabled={splitting}
            onClick={() => inputRef.current?.click()}
            className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-1.5 text-xs font-semibold text-[var(--accent-fg)]"
          >
            {splitting ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Upload className="h-3.5 w-3.5" />}
            <span>上传宫格图并自动裁边拆格</span>
          </button>
        </div>

        <div className="flex-1 overflow-y-auto p-5">
          {errorMsg && <p className="mb-3 text-xs text-[var(--status-err)]">{errorMsg}</p>}
          {cells.length === 0 ? (
            <div className="flex min-h-[220px] flex-col items-center justify-center rounded-xl border border-dashed border-[var(--border-strong)] bg-[var(--bg-elevated)] p-6 text-center text-xs text-[var(--text-secondary)]">
              请先选择 6/9/18/25 宫格并上传分镜整图，系统将自动识别网格裁边拆分，支持勾选镜头、调整顺序与填写单镜修图提示词。
            </div>
          ) : (
            <div className="grid grid-cols-2 gap-3 sm:grid-cols-3">
              {cells.map((cell, idx) => (
                <div
                  key={cell.id}
                  className={`rounded-xl border p-2.5 transition-colors ${
                    cell.selected ? 'border-[var(--accent)] bg-[var(--bg-elevated)]' : 'border-[var(--border-subtle)] opacity-55'
                  }`}
                >
                  <div className="mb-1.5 flex items-center justify-between text-[11px]">
                    <button
                      type="button"
                      onClick={() => setCells((p) => p.map((c) => (c.id === cell.id ? { ...c, selected: !c.selected } : c)))}
                      className="inline-flex items-center gap-1 font-mono font-semibold text-[var(--text-primary)]"
                    >
                      {cell.selected ? <CheckSquare className="h-3.5 w-3.5 text-[var(--accent)]" /> : <Square className="h-3.5 w-3.5" />}
                      <span>镜 #{idx + 1}</span>
                    </button>
                    <div className="flex items-center gap-0.5">
                      <button type="button" onClick={() => moveCell(idx, -1)} className="rounded p-1 hover:bg-[var(--bg-hover)]"><ArrowUp className="h-3 w-3" /></button>
                      <button type="button" onClick={() => moveCell(idx, 1)} className="rounded p-1 hover:bg-[var(--bg-hover)]"><ArrowDown className="h-3 w-3" /></button>
                    </div>
                  </div>
                  <img src={cell.url} alt={`镜 ${idx + 1}`} className="aspect-video w-full rounded-lg bg-[var(--bg-surface)] object-cover" />
                  <input
                    value={cell.editPrompt}
                    onChange={(e) => setCells((p) => p.map((c) => (c.id === cell.id ? { ...c, editPrompt: e.target.value } : c)))}
                    placeholder="镜头运镜/动态描述（不改动原图）..."
                    className="studio-input mt-2 w-full rounded-lg px-2 py-1 text-[11px]"
                  />
                  <input
                    value={cell.inpaintPrompt ?? ''}
                    onChange={(e) => setCells((p) => p.map((c) => (c.id === cell.id ? { ...c, inpaintPrompt: e.target.value } : c)))}
                    placeholder="可选：局部重绘指令（仅填写时触发修图）..."
                    className="studio-input mt-1.5 w-full rounded-lg px-2 py-1 text-[11px]"
                  />
                </div>
              ))}
            </div>
          )}
        </div>

        <div className="flex items-center justify-between border-t border-[var(--border-subtle)] px-5 py-3">
          <span className="font-mono text-xs text-[var(--text-muted)]">
            已选 {cells.filter((c) => c.selected).length} / {cells.length} 镜 · 静音硬切输出
          </span>
          <button
            type="button"
            disabled={composing || cells.filter((c) => c.selected).length === 0}
            onClick={() => void handleCompose()}
            className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-semibold text-[var(--accent-fg)] disabled:opacity-45"
          >
            {composing ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Film className="h-3.5 w-3.5" />}
            <span>一键静音硬切合成视频</span>
          </button>
        </div>
      </div>
    </div>
  );
};
