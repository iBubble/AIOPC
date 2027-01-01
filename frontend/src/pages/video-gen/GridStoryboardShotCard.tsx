import React, { useRef } from 'react';
import {
  AlertTriangle,
  ArrowDown,
  ArrowUp,
  CheckSquare,
  Crop,
  Film,
  RotateCcw,
  Square,
  Upload,
  ZoomIn,
} from 'lucide-react';
import type { GridCellItem } from './types';

interface GridStoryboardShotCardProps {
  cell: GridCellItem;
  idx: number;
  startSec: number;
  endSec: number;
  chainsIntoNext?: boolean;
  partialRerunMode?: boolean;
  selectedForRerun?: boolean;
  onToggleRerun?: () => void;
  busy: boolean;
  onPatch: (patch: Partial<GridCellItem>) => void;
  onMove: (delta: -1 | 1) => void;
  onReplaceFrame: (file: File) => void;
  onOpenRepairModal: () => void;
  onPreviewZoom: () => void;
  onSendToFirstFrame?: () => void;
}

/** 宫格分镜单镜卡片：时长 1–10s 动态选择、连续镜头衔接、局部重跑选择、暂不写/不使用双切换、失败重试、替换首帧与框选修复 */
export const GridStoryboardShotCard: React.FC<GridStoryboardShotCardProps> = ({
  cell,
  idx,
  startSec,
  endSec,
  chainsIntoNext = false,
  partialRerunMode = false,
  selectedForRerun = true,
  onToggleRerun,
  busy,
  onPatch,
  onMove,
  onReplaceFrame,
  onOpenRepairModal,
  onPreviewZoom,
  onSendToFirstFrame,
}) => {
  const replaceRef = useRef<HTMLInputElement | null>(null);
  const canReplace = cell.skipWriting || Boolean(cell.failedWriter) || Boolean(cell.needsReplacement);

  return (
    <article
      className={`rounded-xl border p-2.5 transition-colors ${
        cell.excluded
          ? 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] opacity-55'
          : 'border-[var(--accent-border)] bg-[var(--bg-elevated)]'
      }`}
    >
      <div className="mb-1.5 flex items-center justify-between gap-1 text-[11px]">
        <div className="flex min-w-0 items-center gap-1.5">
          <span className="font-mono font-semibold text-[var(--text-primary)]">
            #{String(cell.index).padStart(2, '0')} · {cell.excluded ? '已排除' : `${startSec}–${endSec}s`}
          </span>
          {partialRerunMode && !cell.excluded && onToggleRerun && (
            <button
              type="button"
              disabled={busy}
              onClick={onToggleRerun}
              className={`rounded px-1.5 py-0.5 text-[10px] font-medium transition-colors ${
                selectedForRerun
                  ? 'border border-[var(--status-warn)] bg-[var(--status-warn-soft)] text-[var(--status-warn)]'
                  : 'border border-[var(--status-ok)] bg-[var(--status-ok-soft)] text-[var(--status-ok)]'
              }`}
              title={selectedForRerun ? '点击改为直接复用原任务本段成片' : '点击改为重新生成本段视频'}
            >
              {selectedForRerun ? '重跑本段' : '复用原段'}
            </button>
          )}
        </div>
        <div className="flex items-center gap-1">
          {(() => {
            const curDur = Math.min(10, Math.max(1, Math.round(Number(cell.durationSec) || 4)));
            const baseOpts = [1, 2, 3, 4, 5, 6, 8, 10];
            const durOpts = baseOpts.includes(curDur) ? baseOpts : [...baseOpts, curDur].sort((a, b) => a - b);
            return (
              <select
                aria-label={`第 ${cell.index} 镜时长`}
                value={curDur}
                disabled={busy || cell.excluded}
                onChange={(e) => onPatch({ durationSec: Math.min(10, Math.max(1, Number(e.target.value) || 4)) })}
                className="studio-input rounded px-1.5 py-0.5 font-mono text-[10px]"
              >
                {durOpts.map((sec) => (
                  <option key={sec} value={sec}>{sec >= 4 ? `${sec}s·原生` : `${sec}s`}</option>
                ))}
              </select>
            );
          })()}
          <button type="button" disabled={busy} onClick={() => onMove(-1)} className="rounded p-0.5 hover:bg-[var(--bg-hover)]">
            <ArrowUp className="h-3 w-3" />
          </button>
          <button type="button" disabled={busy} onClick={() => onMove(1)} className="rounded p-0.5 hover:bg-[var(--bg-hover)]">
            <ArrowDown className="h-3 w-3" />
          </button>
        </div>
      </div>

      <div className="relative">
        <button
          type="button"
          onClick={onPreviewZoom}
          className="group relative block w-full overflow-hidden rounded-lg bg-[var(--bg-surface)]"
        >
          <img src={cell.url} alt={`第 ${cell.index} 镜首帧`} className="aspect-video w-full object-cover" />
          <span className="absolute right-1.5 top-1.5 hidden items-center gap-0.5 rounded bg-black/75 px-1.5 py-0.5 text-[10px] text-white group-hover:inline-flex">
            <ZoomIn className="h-3 w-3" /> 放大
          </span>
        </button>
        {cell.badgeRemoved && (
          <span className="pointer-events-none absolute left-1.5 top-1.5 rounded bg-[var(--bg-overlay)] px-1.5 py-0.5 text-[9px] text-[var(--accent-fg)]">
            已去镜号
          </span>
        )}
      </div>

      <div className="mt-1.5 flex flex-wrap gap-1.5">
        <button
          type="button"
          disabled={busy || cell.excluded}
          onClick={onOpenRepairModal}
          className="inline-flex flex-1 items-center justify-center gap-1 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2 py-1 text-[11px] font-medium text-[var(--accent)] hover:opacity-90 disabled:opacity-45"
        >
          <Crop className="h-3 w-3" />
          <span>框选修复首帧</span>
        </button>
        {cell.repairOriginal && (
          <button
            type="button"
            disabled={busy}
            onClick={() =>
              onPatch({
                url: cell.repairOriginal!.url,
                asset_id: cell.repairOriginal!.asset_id,
                repairOriginal: null,
                repairComplete: false,
              })
            }
            className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-1 text-[10px] text-[var(--text-secondary)]"
          >
            <RotateCcw className="h-3 w-3" />
            <span>恢复原图</span>
          </button>
        )}
      </div>

      {cell.repairComplete && (
        <p className="mt-1 text-[10px] text-[var(--status-ok)]">已回填修复首帧，请按新图重新核对或写词。</p>
      )}
      {!cell.excluded && chainsIntoNext && cell.durationSec < 3 && (
        <p className="mt-1 rounded border border-[var(--status-warn)] bg-[var(--status-warn-soft)] px-1.5 py-0.5 text-[10px] leading-snug text-[var(--status-warn)]">
          ⚡ 连续桥接压至 {cell.durationSec}s 将约 {(4.46 / cell.durationSec).toFixed(1)}× 快进，建议 ≥3–4s 匀速或取消下镜连续
        </p>
      )}

      <textarea
        rows={2}
        maxLength={700}
        disabled={busy || cell.excluded || Boolean(cell.needsReplacement)}
        value={cell.editPrompt}
        onChange={(e) => onPatch({ editPrompt: e.target.value, writeError: '' })}
        placeholder="英文动作描述（支持 1–10s 动态节奏；4s+ 原生质感最佳），或点上方批量 AI 看图写词..."
        className="studio-input mt-1.5 w-full rounded-lg px-2 py-1 text-[11px] leading-snug"
      />
      {idx > 0 && !cell.excluded && (
        <label
          className="mt-1.5 flex cursor-pointer items-center justify-between gap-2 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-1 text-[10px]"
          title="勾选后：上一镜以本镜首帧作为目标尾帧平滑过渡，并将上一镜真实末帧作为本镜首帧实现一镜到底；跨机位、跨景别或不同主体切镜请保持关闭，以免丢失本镜原图关键帧"
        >
          <span className="inline-flex items-center gap-1.5 font-medium text-[var(--text-primary)]">
            <input
              type="checkbox"
              disabled={busy}
              checked={cell.chainPrev}
              onChange={(e) => onPatch({ chainPrev: e.target.checked })}
              className="accent-[var(--accent)]"
            />
            <span>🔗 连续镜头（首帧衔接上镜尾帧）</span>
          </span>
          <span className={`font-mono text-[9px] ${cell.chainPrev ? 'text-[var(--accent)]' : 'text-[var(--text-muted)]'}`}>
            {cell.chainPrev ? '一镜到底' : '独立切镜'}
          </span>
        </label>
      )}
      {cell.visualPrompt && (
        <details className="mt-1 text-[10px] text-[var(--text-muted)]">
          <summary className="cursor-pointer select-none hover:text-[var(--text-secondary)]">
            查看原静帧画面词{cell.shotTitle ? `（${cell.shotTitle}）` : ''}
          </summary>
          <p className="mt-0.5 rounded bg-[var(--bg-surface)] p-1.5 text-[10px] leading-relaxed text-[var(--text-secondary)]">
            {cell.visualPrompt}
          </p>
        </details>
      )}

      <div className="mt-1.5 flex flex-wrap items-center justify-between gap-2 text-[10px]">
        <button
          type="button"
          disabled={busy || cell.excluded || Boolean(cell.needsReplacement)}
          onClick={() => onPatch({ skipWriting: !cell.skipWriting })}
          className="inline-flex items-center gap-1 text-[var(--text-secondary)] hover:text-[var(--text-primary)] disabled:opacity-45"
        >
          {cell.skipWriting ? <CheckSquare className="h-3 w-3 text-[var(--status-warn)]" /> : <Square className="h-3 w-3" />}
          <span>暂不写此镜</span>
        </button>
        <button
          type="button"
          disabled={busy}
          onClick={() => onPatch({ excluded: !cell.excluded })}
          className="inline-flex items-center gap-1 text-[var(--text-secondary)] hover:text-[var(--status-err)]"
        >
          {cell.excluded ? <CheckSquare className="h-3 w-3 text-[var(--status-err)]" /> : <Square className="h-3 w-3" />}
          <span>不使用此镜</span>
        </button>
      </div>

      {cell.writeError && (
        <div className="mt-1.5 flex items-start gap-1 rounded border border-[var(--status-err)] bg-[var(--status-err-soft)] px-2 py-1 text-[10px] text-[var(--status-err)]">
          <AlertTriangle className="mt-0.5 h-3 w-3 shrink-0" />
          <span>{cell.writeError}</span>
        </div>
      )}

      <div className="mt-1.5 flex flex-wrap gap-1.5">
        {!cell.excluded && cell.asset_id && onSendToFirstFrame && (
          <button
            type="button"
            disabled={busy}
            onClick={onSendToFirstFrame}
            className="inline-flex items-center gap-1 rounded border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-0.5 text-[10px] text-[var(--accent)] hover:border-[var(--accent)]"
          >
            <Film className="h-2.5 w-2.5" />
            <span>送至首尾帧</span>
          </button>
        )}
        {!cell.excluded && cell.failedWriter && !cell.needsReplacement && (
          <button
            type="button"
            disabled={busy}
            onClick={() => onPatch({ failedWriter: null, writeError: '' })}
            className="rounded border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2 py-0.5 text-[10px] font-medium text-[var(--accent)]"
          >
            允许重试此镜
          </button>
        )}
        {!cell.excluded && canReplace && (
          <>
            <input
              ref={replaceRef}
              type="file"
              accept="image/png,image/jpeg,image/webp"
              className="hidden"
              onChange={(e) => {
                const f = e.target.files?.[0];
                if (f) onReplaceFrame(f);
                e.target.value = '';
              }}
            />
            <button
              type="button"
              disabled={busy}
              onClick={() => replaceRef.current?.click()}
              className="inline-flex items-center gap-1 rounded border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-0.5 text-[10px] text-[var(--text-secondary)]"
            >
              <Upload className="h-2.5 w-2.5" />
              <span>替换首帧</span>
            </button>
          </>
        )}
      </div>
      <span className="sr-only">镜序 {idx + 1}</span>
    </article>
  );
};
