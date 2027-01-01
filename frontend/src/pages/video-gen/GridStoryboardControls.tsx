import React, { useRef } from 'react';
import { FolderOpen, Loader2, Sparkles, Upload, Wand2 } from 'lucide-react';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { GRID_PRESET_MAP } from './constants';

interface GridStoryboardControlsProps {
  gridCount: 6 | 9 | 18 | 25;
  aspectRatio: string;
  detectedCellAspectRatio?: string;
  trimTopPct: number;
  trimBottomPct: number;
  removeCornerBadge: boolean;
  brief: string;
  writer: 'qwen_local' | 'director_m4';
  hasSourceAsset: boolean;
  hasCells: boolean;
  pendingAiCount: number;
  busy: boolean;
  splitting: boolean;
  writingAi: boolean;
  onGridCount: (n: 6 | 9 | 18 | 25) => void;
  onAspectRatio: (r: string) => void;
  onSyncDetectedAspectRatio?: () => void;
  onTrimTop: (v: number) => void;
  onTrimBottom: (v: number) => void;
  onRemoveBadge: (v: boolean) => void;
  onBrief: (v: string) => void;
  onWriter: (w: 'qwen_local' | 'director_m4') => void;
  onUploadFile: (f: File) => void;
  onOpenAssetPicker: () => void;
  onGoCreateGrid: () => void;
  onResplit: () => void;
  onBatchAiWrite: () => void;
  onChainAll?: () => void;
  onUnchainAll?: () => void;
  onNormalizeDur4s?: () => void;
}

const GRID_OPTIONS: (6 | 9 | 18 | 25)[] = [6, 9, 18, 25];

/** 宫格分镜顶部拆格参数、0-30% 裁边滑块、去圆镜号与全片要求工具条 */
export const GridStoryboardControls: React.FC<GridStoryboardControlsProps> = ({
  gridCount,
  aspectRatio,
  detectedCellAspectRatio,
  trimTopPct,
  trimBottomPct,
  removeCornerBadge,
  brief,
  writer,
  hasSourceAsset,
  hasCells,
  pendingAiCount,
  busy,
  splitting,
  writingAi,
  onGridCount,
  onAspectRatio,
  onSyncDetectedAspectRatio,
  onTrimTop,
  onTrimBottom,
  onRemoveBadge,
  onBrief,
  onWriter,
  onUploadFile,
  onOpenAssetPicker,
  onGoCreateGrid,
  onResplit,
  onBatchAiWrite,
  onChainAll,
  onUnchainAll,
  onNormalizeDur4s,
}) => {
  const inputRef = useRef<HTMLInputElement | null>(null);
  const preset = GRID_PRESET_MAP[gridCount];

  return (
    <div className="space-y-3 border-b border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-5 py-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-1.5">
          {GRID_OPTIONS.map((g) => (
            <button
              key={g}
              type="button"
              disabled={busy}
              onClick={() => onGridCount(g)}
              className={`rounded-lg border px-2.5 py-1 font-mono text-xs font-medium ${
                gridCount === g
                  ? 'border-[var(--accent)] bg-[var(--accent-soft)] text-[var(--accent)]'
                  : 'border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-secondary)]'
              }`}
            >
              {g} 宫格 ({GRID_PRESET_MAP[g].rows}×{GRID_PRESET_MAP[g].cols})
            </button>
          ))}
          <select
            value={aspectRatio}
            disabled={busy}
            onChange={(e) => onAspectRatio(e.target.value)}
            className="studio-input rounded-lg px-2 py-1 font-mono text-xs"
          >
            {['16:9', '9:16', '1:1', '4:3', '3:4', '21:9'].map((r) => (
              <option key={r} value={r}>画幅 {r}</option>
            ))}
          </select>
          {hasCells && detectedCellAspectRatio && detectedCellAspectRatio !== aspectRatio && onSyncDetectedAspectRatio && (
            <button
              type="button"
              disabled={busy}
              onClick={onSyncDetectedAspectRatio}
              className="rounded-lg border border-[var(--status-warn)] bg-[var(--status-warn-soft)] px-2 py-1 text-[11px] font-medium text-[var(--status-warn)] hover:opacity-90"
              title="点击恢复为单格实测画幅，避免跨比例扩图或裁切失真"
            >
              单格实测 {detectedCellAspectRatio} · 点此对齐
            </button>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <input
            ref={inputRef}
            type="file"
            accept="image/png,image/jpeg,image/webp"
            className="hidden"
            onChange={(e) => {
              const f = e.target.files?.[0];
              if (f) onUploadFile(f);
              e.target.value = '';
            }}
          />
          <button
            type="button"
            disabled={busy}
            onClick={onOpenAssetPicker}
            className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-1.5 text-xs font-semibold text-[var(--accent)] hover:opacity-90 disabled:opacity-45"
          >
            <FolderOpen className="h-3.5 w-3.5" />
            <span>导入素材库分镜</span>
          </button>
          <button
            type="button"
            disabled={busy}
            onClick={onGoCreateGrid}
            className="inline-flex items-center gap-1 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1.5 text-xs font-medium text-[var(--text-secondary)] hover:border-[var(--accent)] hover:text-[var(--accent)] disabled:opacity-45"
          >
            <Wand2 className="h-3.5 w-3.5" />
            <span>去制作宫格</span>
          </button>
          <button
            type="button"
            disabled={busy}
            onClick={() => inputRef.current?.click()}
            className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3 py-1.5 text-xs font-semibold text-[var(--accent-fg)]"
          >
            {splitting ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Upload className="h-3.5 w-3.5" />}
            <span>上传宫格图并拆格</span>
            <PointsCostBadge pricingKey="video_grid_split" variant="on-accent" />
          </button>
          {hasSourceAsset && (
            <button
              type="button"
              disabled={busy}
              onClick={onResplit}
              className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-3 py-1.5 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--accent)]"
            >
              预览 {preset.rows} × {preset.cols}
            </button>
          )}
        </div>
      </div>

      <div className="grid grid-cols-1 gap-3 text-xs sm:grid-cols-3">
        <label className="space-y-1">
          <div className="flex justify-between text-[11px]">
            <span className="text-[var(--text-secondary)]">上沿说明条裁边</span>
            <span className="font-mono text-[var(--accent)]">{trimTopPct}%</span>
          </div>
          <input
            type="range"
            min={0}
            max={30}
            step={1}
            disabled={busy}
            value={trimTopPct}
            onChange={(e) => onTrimTop(Number(e.target.value))}
            className="h-1.5 w-full cursor-pointer accent-[var(--accent)]"
          />
        </label>
        <label className="space-y-1">
          <div className="flex justify-between text-[11px]">
            <span className="text-[var(--text-secondary)]">下沿说明条裁边</span>
            <span className="font-mono text-[var(--accent)]">{trimBottomPct}%</span>
          </div>
          <input
            type="range"
            min={0}
            max={30}
            step={1}
            disabled={busy}
            value={trimBottomPct}
            onChange={(e) => onTrimBottom(Number(e.target.value))}
            className="h-1.5 w-full cursor-pointer accent-[var(--accent)]"
          />
        </label>
        <label className="flex cursor-pointer items-center gap-2 self-center rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1.5">
          <input
            type="checkbox"
            disabled={busy}
            checked={removeCornerBadge}
            onChange={(e) => onRemoveBadge(e.target.checked)}
            className="accent-[var(--accent)]"
          />
          <span className="text-[11px] font-medium text-[var(--text-primary)]">清除左上角圆形镜号</span>
        </label>
      </div>

      <div className="flex flex-col gap-2 sm:flex-row sm:items-end">
        <label className="flex-1 space-y-1 text-xs">
          <span className="text-[11px] font-medium text-[var(--text-secondary)]">全片要求（可选）</span>
          <textarea
            rows={1}
            maxLength={2000}
            disabled={busy}
            value={brief}
            onChange={(e) => onBrief(e.target.value)}
            placeholder="如保持人物、服装与光线一致，每镜只做一个明确动作..."
            className="studio-input w-full rounded-lg px-2.5 py-1.5 text-xs"
          />
        </label>
        <div className="flex items-center gap-2">
          <select
            aria-label="宫格写作服务"
            disabled={busy}
            value={writer}
            onChange={(e) => onWriter(e.target.value as 'qwen_local' | 'director_m4')}
            className="studio-input rounded-lg px-2 py-1.5 text-xs"
          >
            <option value="qwen_local">本机 Qwen3.8 视觉（推荐）</option>
            <option value="director_m4">Director M4（需已配置）</option>
          </select>
          <button
            type="button"
            disabled={busy || !hasCells || pendingAiCount === 0}
            onClick={onBatchAiWrite}
            className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-1.5 text-xs font-semibold text-[var(--accent)] disabled:opacity-45"
          >
            {writingAi ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Sparkles className="h-3.5 w-3.5" />}
            <span>逐镜 AI 看图写作 ({pendingAiCount})</span>
          </button>
          {hasCells && (
            <div className="flex items-center gap-1">
              {onChainAll && (
                <button type="button" disabled={busy} onClick={onChainAll} className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-1.5 text-[11px] text-[var(--text-secondary)] hover:border-[var(--accent)] hover:text-[var(--accent)]" title="所有后续镜头均以第 i-1 镜真实尾帧作为首帧">
                  全片连续
                </button>
              )}
              {onUnchainAll && (
                <button type="button" disabled={busy} onClick={onUnchainAll} className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-1.5 text-[11px] text-[var(--text-secondary)] hover:border-[var(--accent)] hover:text-[var(--accent)]" title="取消镜间尾帧衔接，各镜独立首帧硬切">
                  全片切镜
                </button>
              )}
              {onNormalizeDur4s && (
                <button type="button" disabled={busy} onClick={onNormalizeDur4s} className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-1.5 text-[11px] text-[var(--text-secondary)] hover:border-[var(--accent)] hover:text-[var(--accent)]" title="一键将全部镜头设为 4s（视频引擎原生时长，无需加速压缩）">
                  一键 4s/镜
                </button>
              )}
            </div>
          )}
        </div>
      </div>
    </div>
  );
};
