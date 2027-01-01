import React, { useState } from 'react';
import { Check, Copy, Flag, Loader2, RefreshCw, Save, ZoomIn } from 'lucide-react';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { GRID_SHOT_DURATION_OPTIONS, type GridStoryboardShot } from './gridStoryboardTypes';
import { copyPlainText } from './GridStoryboardLightboxModal';
import { appendAssetAuthToken, appendAssetVersion } from './helpers';

interface GridStoryboardShotEditorProps {
  shots: GridStoryboardShot[];
  sheetAssetId: string;
  firstFrameIndex: number | null;
  lastFrameIndex: number | null;
  regeneratingIndex: number | null;
  savingShots: boolean;
  cacheNonce?: number;
  busy: boolean;
  onPatchShot: (index: number, patch: Partial<GridStoryboardShot>) => void;
  onSetFirstFrame: (index: number) => void;
  onSetLastFrame: (index: number) => void;
  onRegenerateCell: (shot: GridStoryboardShot) => void;
  onSaveShots: () => void;
  onPreviewShot: (idx: number) => void;
}

/** 宫格分镜逐镜提示词、首尾帧标记与单格重绘编辑器 */
export const GridStoryboardShotEditor: React.FC<GridStoryboardShotEditorProps> = ({
  shots,
  sheetAssetId,
  firstFrameIndex,
  lastFrameIndex,
  regeneratingIndex,
  savingShots,
  cacheNonce,
  busy,
  onPatchShot,
  onSetFirstFrame,
  onSetLastFrame,
  onRegenerateCell,
  onSaveShots,
  onPreviewShot,
}) => {
  const [copiedId, setCopiedId] = useState('');
  if (shots.length === 0) return null;
  const totalSec = shots.reduce((acc, s) => acc + Math.min(10, Math.max(1, Math.round(Number(s.duration_sec) || 4))), 0);
  const doCopy = (id: string, val: string) => {
    copyPlainText(val, () => {
      setCopiedId(id);
      setTimeout(() => setCopiedId((p) => (p === id ? '' : p)), 1500);
    });
  };

  return (
    <div className="studio-card space-y-3 rounded-2xl p-5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h3 className="text-sm font-semibold text-[var(--text-primary)]">
            逐镜画面词与视频/首尾帧动作提示词（共 {shots.length} 镜 · 规划总时长 {totalSec}s）
          </h3>
          <p className="text-[11px] text-[var(--text-muted)]">
            按剧情时间线逐拍推进（起承转合），由 AI 规划动态分镜时长与镜间连续关系，支持送入工作台或导演台连续出片。
          </p>
        </div>
        {sheetAssetId && (
          <button
            type="button"
            disabled={busy || savingShots}
            onClick={onSaveShots}
            className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-1.5 text-xs font-semibold text-[var(--accent)] hover:opacity-90 disabled:opacity-45"
          >
            {savingShots ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Save className="h-3.5 w-3.5" />}
            <span>保存全部分镜提示词</span>
          </button>
        )}
      </div>

      <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
        {shots.map((shot, arrIdx) => {
          const isFirst = firstFrameIndex === shot.index;
          const isLast = lastFrameIndex === shot.index;
          const isRegen = regeneratingIndex === shot.index;
          const aid = (shot.asset_id || '').trim();
          const baseRaw = aid ? `/api/v1/assets/${encodeURIComponent(aid)}/download?inline=1` : (shot.url || '');
          const previewUrl = baseRaw ? appendAssetVersion(appendAssetAuthToken(baseRaw), cacheNonce || undefined) : '';
          return (
            <article key={shot.index} className="space-y-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
              <div className="flex items-center justify-between gap-1 text-xs">
                <div className="flex min-w-0 items-center gap-1.5">
                  <span className="rounded bg-[var(--accent-soft)] px-1.5 py-0.5 font-mono text-[11px] font-bold text-[var(--accent)]">
                    #{String(shot.index).padStart(2, '0')}
                  </span>
                  <input
                    value={shot.title}
                    disabled={busy}
                    onChange={(e) => onPatchShot(shot.index, { title: e.target.value })}
                    className="studio-input min-w-0 flex-1 rounded px-1.5 py-0.5 text-xs font-medium"
                  />
                </div>
                {(() => {
                  const curDur = Math.min(10, Math.max(1, Math.round(Number(shot.duration_sec) || 4)));
                  const durOpts: number[] = GRID_SHOT_DURATION_OPTIONS.includes(curDur as (typeof GRID_SHOT_DURATION_OPTIONS)[number])
                    ? [...GRID_SHOT_DURATION_OPTIONS]
                    : [...GRID_SHOT_DURATION_OPTIONS, curDur].sort((a, b) => a - b);
                  return (
                    <select
                      aria-label={`第 ${shot.index} 镜时长`}
                      value={curDur}
                      disabled={busy}
                      onChange={(e) => onPatchShot(shot.index, { duration_sec: Math.min(10, Math.max(1, Number(e.target.value) || 4)) })}
                      className="studio-input rounded px-1.5 py-0.5 font-mono text-[11px]"
                    >
                      {durOpts.map((sec) => (
                        <option key={sec} value={sec}>{sec}s</option>
                      ))}
                    </select>
                  );
                })()}
              </div>

              {shot.index > 1 && (
                <div className="flex items-center justify-between gap-2 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-1 text-[10px]">
                  <span className="text-[var(--text-muted)]">衔接方式</span>
                  <button
                    type="button"
                    disabled={busy}
                    onClick={() => onPatchShot(shot.index, { continuous_with_prev: shot.continuous_with_prev === false })}
                    className={`rounded px-2 py-0.5 font-medium transition-colors ${
                      shot.continuous_with_prev !== false
                        ? 'bg-[var(--accent-soft)] text-[var(--accent)]'
                        : 'bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
                    }`}
                  >
                    {shot.continuous_with_prev !== false ? '🔗 连续上镜（尾帧接力）' : '✂️ 独立切镜'}
                  </button>
                </div>
              )}

              <div className="flex items-center gap-1.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-1 text-[11px]">
                <span className="shrink-0 font-semibold text-[var(--accent)]">剧情节拍</span>
                <input
                  value={shot.story_beat || ''}
                  disabled={busy}
                  placeholder="如：起·驻足 / 承·启程 / 转·推门 / 合·收尾"
                  onChange={(e) => onPatchShot(shot.index, { story_beat: e.target.value })}
                  className="min-w-0 flex-1 bg-transparent text-[11px] font-medium text-[var(--text-primary)] outline-none placeholder:text-[var(--text-muted)]"
                />
                {shot.scene_zone && (
                  <span className="max-w-[96px] truncate rounded bg-[var(--bg-elevated)] px-1.5 py-0.5 text-[10px] text-[var(--text-muted)]" title={shot.scene_zone}>
                    {shot.scene_zone}
                  </span>
                )}
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => onPatchShot(shot.index, { has_protagonist: shot.has_protagonist === false })}
                  className={`shrink-0 rounded px-1.5 py-0.5 text-[10px] font-medium transition-colors ${
                    shot.has_protagonist === false
                      ? 'bg-[var(--bg-elevated)] text-[var(--text-muted)]'
                      : 'bg-[var(--accent-soft)] text-[var(--accent)]'
                  }`}
                >
                  {shot.has_protagonist === false ? '纯空镜' : '主角出镜'}
                </button>
              </div>

              {previewUrl && (
                <button
                  type="button"
                  onClick={() => onPreviewShot(arrIdx)}
                  className="group relative block w-full overflow-hidden rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-input)]"
                >
                  <img key={previewUrl} src={previewUrl} alt={`第 ${shot.index} 镜`} className="aspect-video w-full object-cover" />
                  <span className="absolute right-1.5 top-1.5 hidden items-center gap-1 rounded bg-black/70 px-1.5 py-0.5 text-[10px] text-white group-hover:inline-flex">
                    <ZoomIn className="h-3 w-3" /> 放大
                  </span>
                </button>
              )}

              <div className="space-y-1.5">
                <div className="space-y-0.5">
                  <div className="flex items-center justify-between gap-1">
                    <span className="text-[10px] font-medium text-[var(--text-secondary)]">静帧出图词（{shot.shot_size} · {shot.camera_movement}）</span>
                    <button type="button" onClick={() => doCopy(`v_${shot.index}`, shot.visual_prompt)} className="inline-flex items-center gap-0.5 text-[10px] text-[var(--text-muted)] hover:text-[var(--accent)]">
                      {copiedId === `v_${shot.index}` ? <Check className="h-2.5 w-2.5 text-[var(--status-ok)]" /> : <Copy className="h-2.5 w-2.5" />}
                      <span>复制</span>
                    </button>
                  </div>
                  <textarea
                    rows={3}
                    disabled={busy}
                    value={shot.visual_prompt}
                    onChange={(e) => onPatchShot(shot.index, { visual_prompt: e.target.value })}
                    className="studio-input w-full rounded-lg px-2 py-1 text-[11px] leading-snug"
                  />
                </div>
                <div className="space-y-0.5">
                  <div className="flex items-center justify-between gap-1">
                    <span className="text-[10px] font-medium text-[var(--accent)]">视频/首尾帧动作提示词</span>
                    <button type="button" onClick={() => doCopy(`m_${shot.index}`, shot.motion_prompt)} className="inline-flex items-center gap-0.5 text-[10px] text-[var(--text-muted)] hover:text-[var(--accent)]">
                      {copiedId === `m_${shot.index}` ? <Check className="h-2.5 w-2.5 text-[var(--status-ok)]" /> : <Copy className="h-2.5 w-2.5" />}
                      <span>复制</span>
                    </button>
                  </div>
                  <textarea
                    rows={3}
                    disabled={busy}
                    value={shot.motion_prompt}
                    onChange={(e) => onPatchShot(shot.index, { motion_prompt: e.target.value })}
                    className="studio-input w-full rounded-lg px-2 py-1 text-[11px] leading-snug"
                  />
                </div>
              </div>

              {shot.asset_id && sheetAssetId && (
                <div className="flex flex-wrap items-center justify-between gap-1.5 pt-1 text-[10px]">
                  <div className="flex items-center gap-1">
                    <button
                      type="button"
                      disabled={busy}
                      onClick={() => onSetFirstFrame(shot.index)}
                      className={`inline-flex items-center gap-0.5 rounded-md border px-2 py-1 font-medium ${
                        isFirst ? 'border-[var(--accent)] bg-[var(--accent)] text-[var(--accent-fg)]' : 'border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-secondary)]'
                      }`}
                    >
                      <Flag className="h-2.5 w-2.5" />
                      <span>{isFirst ? '已选首帧' : '设为首帧'}</span>
                    </button>
                    <button
                      type="button"
                      disabled={busy}
                      onClick={() => onSetLastFrame(shot.index)}
                      className={`inline-flex items-center gap-0.5 rounded-md border px-2 py-1 font-medium ${
                        isLast ? 'border-[var(--status-ok)] bg-[var(--status-ok-soft)] text-[var(--status-ok)]' : 'border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-secondary)]'
                      }`}
                    >
                      <Flag className="h-2.5 w-2.5" />
                      <span>{isLast ? '已选尾帧' : '设为尾帧'}</span>
                    </button>
                  </div>
                  <button
                    type="button"
                    disabled={busy || isRegen}
                    onClick={() => onRegenerateCell(shot)}
                    className="inline-flex items-center gap-1 rounded-md border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2 py-1 font-medium text-[var(--accent)] disabled:opacity-45"
                  >
                    {isRegen ? <Loader2 className="h-2.5 w-2.5 animate-spin" /> : <RefreshCw className="h-2.5 w-2.5" />}
                    <span>单格重绘</span>
                    <PointsCostBadge pricingKey="image" quantity={1} />
                  </button>
                </div>
              )}
            </article>
          );
        })}
      </div>
    </div>
  );
};
