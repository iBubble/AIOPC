import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  Check, ChevronLeft, ChevronRight, Copy, Flag, Grid3X3, Loader2, Maximize2, RefreshCw, Save, X, ZoomIn, ZoomOut,
} from 'lucide-react';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { useEscapeKey } from '@/lib/useEscapeKey';
import { GRID_BOARD_META_MAP, type GridStoryboardCount, type GridStoryboardSheetItem, type GridStoryboardShot } from './gridStoryboardTypes';
import { appendAssetAuthToken, appendAssetVersion } from './helpers';

export function copyPlainText(text: string, onCopied?: () => void): void {
  const val = text || '';
  if (!val) return;
  const finish = () => onCopied?.();
  if (navigator.clipboard?.writeText) {
    navigator.clipboard.writeText(val).then(finish).catch(() => {
      const ta = document.createElement('textarea');
      ta.value = val;
      ta.style.position = 'fixed';
      ta.style.opacity = '0';
      document.body.appendChild(ta);
      ta.select();
      try { document.execCommand('copy'); } catch { /* ignore */ }
      document.body.removeChild(ta);
      finish();
    });
    return;
  }
  const ta = document.createElement('textarea');
  ta.value = val;
  ta.style.position = 'fixed';
  ta.style.opacity = '0';
  document.body.appendChild(ta);
  ta.select();
  try { document.execCommand('copy'); } catch { /* ignore */ }
  document.body.removeChild(ta);
  finish();
}

interface GridStoryboardLightboxModalProps {
  open: boolean;
  initialMode: 'sheet' | 'cell';
  initialShotIndex: number;
  sheet: GridStoryboardSheetItem | null;
  shots: GridStoryboardShot[];
  cacheNonce?: number;
  regeneratingIndex: number | null;
  savingShots: boolean;
  busy: boolean;
  statusMsg?: string;
  errorMsg?: string | null;
  firstFrameIndex: number | null;
  lastFrameIndex: number | null;
  onClose: () => void;
  onPatchShot: (index: number, patch: Partial<GridStoryboardShot>) => void;
  onSaveShots: () => void;
  onRegenerateCell: (shot: GridStoryboardShot) => void;
  onSetFirstFrame: (index: number) => void;
  onSetLastFrame: (index: number) => void;
}

/** 宫格分镜交互式全屏放大灯箱：支持整图格子热区点选、切镜精修词、保存与实时单格重画 */
export const GridStoryboardLightboxModal: React.FC<GridStoryboardLightboxModalProps> = ({
  open,
  initialMode,
  initialShotIndex,
  sheet,
  shots,
  cacheNonce,
  regeneratingIndex,
  savingShots,
  busy,
  statusMsg,
  errorMsg,
  firstFrameIndex,
  lastFrameIndex,
  onClose,
  onPatchShot,
  onSaveShots,
  onRegenerateCell,
  onSetFirstFrame,
  onSetLastFrame,
}) => {
  const [mode, setMode] = useState<'sheet' | 'cell'>(initialMode);
  const [shotIdx, setShotIdx] = useState<number>(initialShotIndex || 1);
  const [zoom, setZoom] = useState<number>(1);
  const [copiedKey, setCopiedKey] = useState('');
  const [showStory, setShowStory] = useState(false);
  const [regenElapsedSec, setRegenElapsedSec] = useState(0);
  const firstShotIndexRef = useRef<number>(shots[0]?.index || 1);
  firstShotIndexRef.current = shots[0]?.index || 1;

  useEscapeKey(open, onClose);

  useEffect(() => {
    if (regeneratingIndex === null) {
      setRegenElapsedSec(0);
      return;
    }
    setRegenElapsedSec(0);
    const timer = window.setInterval(() => setRegenElapsedSec((s) => s + 1), 1000);
    return () => window.clearInterval(timer);
  }, [regeneratingIndex]);

  // 仅在弹窗打开、初始展示模式或切换拼图资产时同步初始视图；绝不监听 shots 变化，避免单格编辑改字触发整图视图重置
  useEffect(() => {
    if (!open) return;
    setMode(initialMode);
    setShotIdx(initialShotIndex || firstShotIndexRef.current);
    setZoom(1);
    setCopiedKey('');
  }, [open, initialMode, initialShotIndex, sheet?.id]);

  useEffect(() => {
    if (!open || mode !== 'cell' || shots.length <= 1) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.isComposing) return;
      const target = e.target as HTMLElement | null;
      const tag = target?.tagName?.toLowerCase();
      if (tag === 'input' || tag === 'textarea' || tag === 'select' || target?.isContentEditable) return;
      if (e.key === 'ArrowLeft') {
        const curPos = Math.max(0, shots.findIndex((s) => s.index === shotIdx));
        setShotIdx(shots[(curPos - 1 + shots.length) % shots.length].index);
      } else if (e.key === 'ArrowRight') {
        const curPos = Math.max(0, shots.findIndex((s) => s.index === shotIdx));
        setShotIdx(shots[(curPos + 1) % shots.length].index);
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [open, mode, shots, shotIdx]);

  const gridCount = Number(sheet?.grid_count || shots.length || 9);
  const spec = GRID_BOARD_META_MAP[(gridCount as GridStoryboardCount)] ?? GRID_BOARD_META_MAP[9];
  const cols = Number(sheet?.cols || spec.cols || 3);
  const rows = Number(sheet?.rows || spec.rows || 3);

  const sheetUrl = useMemo(() => {
    if (!sheet) return '';
    const base = appendAssetAuthToken(sheet.url || `/api/v1/assets/${encodeURIComponent(sheet.id)}/download?inline=1`);
    const effectiveVer = Math.max(cacheNonce || 0, Number(sheet.updated_at || 0));
    return appendAssetVersion(base, effectiveVer || undefined);
  }, [sheet, cacheNonce]);

  const activeShot = shots.find((s) => s.index === shotIdx) ?? shots[0] ?? null;
  const activeShotPos = Math.max(0, shots.findIndex((s) => s.index === activeShot?.index));
  const activeCellUrl = useMemo(() => {
    const aid = (activeShot?.asset_id || '').trim();
    const raw = aid ? `/api/v1/assets/${encodeURIComponent(aid)}/download?inline=1` : (activeShot?.url || '');
    if (!raw) return '';
    const base = appendAssetAuthToken(raw);
    return appendAssetVersion(base, cacheNonce || undefined);
  }, [activeShot?.asset_id, activeShot?.url, cacheNonce]);

  if (!open || !sheet) return null;

  const markCopied = (k: string, val: string) => {
    copyPlainText(val, () => {
      setCopiedKey(k);
      setTimeout(() => setCopiedKey((prev) => (prev === k ? '' : prev)), 1800);
    });
  };
  const isRegen = regeneratingIndex === activeShot?.index;
  const isFirst = firstFrameIndex === activeShot?.index;
  const isLast = lastFrameIndex === activeShot?.index;

  return (
    <div role="dialog" aria-modal="true" aria-label="宫格分镜放大与单格重绘" onClick={onClose} className="fixed inset-0 z-[90] flex flex-col bg-black/85 p-3 backdrop-blur-md sm:p-4">
      <div onClick={(e) => e.stopPropagation()} className="mx-auto flex w-full max-w-7xl flex-wrap items-center justify-between gap-2 rounded-xl border border-white/15 bg-zinc-900/95 px-4 py-2.5 text-white">
        <div className="flex min-w-0 items-center gap-2">
          {mode === 'cell' && (
            <button type="button" onClick={() => { setMode('sheet'); setZoom(1); }} className="inline-flex items-center gap-1 rounded-lg border border-white/20 bg-white/10 px-2.5 py-1 text-xs font-medium hover:bg-white/20">
              <Grid3X3 className="h-3.5 w-3.5" /> <span>返回整图总览</span>
            </button>
          )}
          <div className="min-w-0">
            <div className="truncate text-sm font-semibold">{sheet.title || sheet.filename}{mode === 'cell' && activeShot ? ` · 第 #${activeShot.index} 镜（${activeShot.title}）` : ` · ${gridCount} 宫格全屏点选`}</div>
            <p className="truncate text-[11px] text-zinc-400">{mode === 'sheet' ? '点击任意格子即可进入单格放大、修改提示词或单独重画' : '支持直接编辑单镜提示词并原地重画更新拼图，可用左右方向键切镜'}</p>
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-1.5 text-xs">
          {sheet.story_prompt && (
            <button type="button" onClick={() => markCopied('story', sheet.story_prompt)} className="inline-flex items-center gap-1 rounded-lg border border-white/20 bg-white/10 px-2.5 py-1 text-[11px] hover:bg-white/20">
              {copiedKey === 'story' ? <Check className="h-3 w-3 text-emerald-400" /> : <Copy className="h-3 w-3" />}
              <span>{copiedKey === 'story' ? '已复制原词' : '复制原始提示词'}</span>
            </button>
          )}
          <button type="button" onClick={() => setZoom((z) => Math.max(0.75, Number((z - 0.25).toFixed(2))))} className="rounded-lg border border-white/15 px-2 py-1 text-zinc-200 hover:bg-white/10" title="缩小"><ZoomOut className="h-3.5 w-3.5" /></button>
          <span className="min-w-[44px] text-center font-mono text-[11px] text-zinc-300">{Math.round(zoom * 100)}%</span>
          <button type="button" onClick={() => setZoom((z) => Math.min(2.5, Number((z + 0.25).toFixed(2))))} className="rounded-lg border border-white/15 px-2 py-1 text-zinc-200 hover:bg-white/10" title="放大"><ZoomIn className="h-3.5 w-3.5" /></button>
          <button type="button" onClick={() => setZoom(1)} className="rounded-lg border border-white/15 px-2 py-1 text-[11px] text-zinc-300 hover:bg-white/10" title="适应窗口"><Maximize2 className="h-3.5 w-3.5" /></button>
          <button type="button" onClick={onClose} aria-label="关闭大图预览" className="ml-1 rounded-lg bg-white/10 p-1.5 text-white hover:bg-white/20"><X className="h-4 w-4" /></button>
        </div>
      </div>
      <div id="grid-lightbox-body" onClick={(e) => e.stopPropagation()} className="mx-auto mt-3 flex min-h-0 w-full max-w-7xl flex-1 overflow-hidden rounded-2xl border border-white/10 bg-zinc-950/90">
        {mode === 'sheet' ? (
          <div className="flex flex-1 items-center justify-center overflow-auto p-4">
            <div className="relative inline-block origin-center transition-transform" style={{ transform: `scale(${zoom})` }}>
              <img key={sheetUrl} src={sheetUrl} alt={sheet.title} className="block max-h-[78vh] w-auto max-w-full rounded-lg object-contain select-none" />
              {shots.length > 0 && (
                <div className="absolute inset-0 grid" style={{ gridTemplateColumns: `repeat(${cols}, minmax(0, 1fr))`, gridTemplateRows: `repeat(${rows}, minmax(0, 1fr))` }}>
                  {Array.from({ length: cols * rows }).map((_, cellIdx) => {
                    const shot = shots[cellIdx];
                    if (!shot) return <div key={cellIdx} />;
                    return (
                      <button key={shot.index} type="button" onClick={() => { setShotIdx(shot.index); setMode('cell'); setZoom(1); }} className="group relative border border-white/10 transition-all hover:border-[var(--accent)] hover:bg-black/30 focus:outline-none">
                        <span className="absolute left-1.5 top-1.5 rounded bg-black/70 px-1.5 py-0.5 font-mono text-[10px] font-bold text-white opacity-80 group-hover:bg-[var(--accent)] group-hover:opacity-100">#{String(shot.index).padStart(2, '0')}</span>
                        <span className="absolute inset-x-1.5 bottom-1.5 hidden truncate rounded bg-black/80 px-2 py-1 text-[11px] font-medium text-white group-hover:block">{shot.title} · 点击修改/重画</span>
                      </button>
                    );
                  })}
                </div>
              )}
            </div>
          </div>
        ) : activeShot ? (
          <div className="flex min-h-0 w-full flex-1 flex-col lg:flex-row">
            <div className="relative flex min-h-[260px] flex-1 items-center justify-center overflow-auto bg-black/50 p-4">
              {shots.length > 1 && (
                <button type="button" onClick={() => setShotIdx(shots[(activeShotPos - 1 + shots.length) % shots.length].index)} className="absolute left-3 top-1/2 z-10 -translate-y-1/2 rounded-full bg-black/70 p-2 text-white hover:bg-black"><ChevronLeft className="h-5 w-5" /></button>
              )}
              {activeCellUrl ? (
                <img
                  key={activeCellUrl}
                  src={activeCellUrl}
                  alt={`第 ${activeShot.index} 镜`}
                  style={{ transform: `scale(${zoom})`, transformOrigin: 'center center' }}
                  className="max-h-[75vh] w-auto max-w-full rounded-lg object-contain transition-transform"
                />
              ) : (
                <div className="text-xs text-zinc-400">该格暂无独立单图，请返回整图或重新生成</div>
              )}
              {isRegen && (
                <div className="absolute inset-0 z-20 flex flex-col items-center justify-center gap-2 bg-black/65 px-4 text-center backdrop-blur-[2px]">
                  <Loader2 className="h-8 w-8 animate-spin text-[var(--accent)]" />
                  <p className="text-sm font-semibold text-white">正在重画第 #{activeShot.index} 镜并更新 9 宫格拼图…</p>
                  <p className="font-mono text-xs text-zinc-300">已耗时 {regenElapsedSec}s · 通常需 3～4 分钟，请勿刷新或关闭窗口</p>
                </div>
              )}
              {shots.length > 1 && (
                <button type="button" onClick={() => setShotIdx(shots[(activeShotPos + 1) % shots.length].index)} className="absolute right-3 top-1/2 z-10 -translate-y-1/2 rounded-full bg-black/70 p-2 text-white hover:bg-black"><ChevronRight className="h-5 w-5" /></button>
              )}
            </div>
            <aside className="flex w-full shrink-0 flex-col justify-between gap-3 overflow-y-auto border-t border-white/10 bg-zinc-900/95 p-4 text-xs text-zinc-100 lg:w-[390px] lg:border-l lg:border-t-0">
              <div className="space-y-3">
                <div className="flex items-center justify-between gap-2">
                  <div className="flex items-center gap-1.5">
                    <span className="rounded bg-[var(--accent)] px-2 py-0.5 font-mono font-bold text-white">#{String(activeShot.index).padStart(2, '0')} / {shots.length}</span>
                    <button type="button" disabled={busy} onClick={() => onPatchShot(activeShot.index, { has_protagonist: activeShot.has_protagonist === false })} className={`rounded px-2 py-0.5 text-[11px] font-medium ${activeShot.has_protagonist === false ? 'bg-zinc-800 text-zinc-400' : 'bg-indigo-500/25 text-indigo-300'}`}>{activeShot.has_protagonist === false ? '纯空镜' : '主角出镜'}</button>
                  </div>
                  <button type="button" onClick={() => setMode('sheet')} className="text-[11px] text-zinc-400 hover:text-white">切换其他格</button>
                </div>
                <div className="grid grid-cols-2 gap-2">
                  <label className="space-y-1"><span className="text-[10px] text-zinc-400">分镜标题</span><input value={activeShot.title} disabled={busy} onChange={(e) => onPatchShot(activeShot.index, { title: e.target.value })} className="w-full rounded-lg border border-white/15 bg-black/40 px-2.5 py-1.5 text-xs text-white outline-none focus:border-[var(--accent)]" /></label>
                  <label className="space-y-1"><span className="text-[10px] text-zinc-400">剧情节拍</span><input value={activeShot.story_beat || ''} disabled={busy} onChange={(e) => onPatchShot(activeShot.index, { story_beat: e.target.value })} className="w-full rounded-lg border border-white/15 bg-black/40 px-2.5 py-1.5 text-xs text-white outline-none focus:border-[var(--accent)]" /></label>
                </div>
                <div className="space-y-1">
                  <div className="flex items-center justify-between"><span className="text-[11px] font-medium text-zinc-300">静帧出图提示词（{activeShot.shot_size} · {activeShot.camera_movement}）</span><button type="button" onClick={() => markCopied('vis', activeShot.visual_prompt)} className="inline-flex items-center gap-1 text-[10px] text-zinc-400 hover:text-white">{copiedKey === 'vis' ? <Check className="h-3 w-3 text-emerald-400" /> : <Copy className="h-3 w-3" />}<span>复制</span></button></div>
                  <textarea rows={4} disabled={busy} value={activeShot.visual_prompt} onChange={(e) => onPatchShot(activeShot.index, { visual_prompt: e.target.value })} className="w-full resize-none rounded-lg border border-white/15 bg-black/40 px-2.5 py-1.5 text-xs leading-relaxed text-white outline-none focus:border-[var(--accent)]" />
                </div>
                <div className="space-y-1">
                  <div className="flex items-center justify-between"><span className="text-[11px] font-medium text-indigo-300">视频/首尾帧动作提示词</span><button type="button" onClick={() => markCopied('mot', activeShot.motion_prompt)} className="inline-flex items-center gap-1 text-[10px] text-zinc-400 hover:text-white">{copiedKey === 'mot' ? <Check className="h-3 w-3 text-emerald-400" /> : <Copy className="h-3 w-3" />}<span>复制</span></button></div>
                  <textarea rows={3} disabled={busy} value={activeShot.motion_prompt} onChange={(e) => onPatchShot(activeShot.index, { motion_prompt: e.target.value })} className="w-full resize-none rounded-lg border border-white/15 bg-black/40 px-2.5 py-1.5 text-xs leading-relaxed text-white outline-none focus:border-[var(--accent)]" />
                </div>
                {sheet.story_prompt && (
                  <div className="rounded-lg border border-white/10 bg-black/30 p-2">
                    <button type="button" onClick={() => setShowStory((p) => !p)} className="flex w-full items-center justify-between text-[11px] text-zinc-400 hover:text-white">
                      <span>原始剧情提示词参考</span><span>{showStory ? '收起' : '展开'}</span>
                    </button>
                    {showStory && <p className="mt-1.5 whitespace-pre-wrap text-[11px] leading-relaxed text-zinc-300">{sheet.story_prompt}</p>}
                  </div>
                )}
              </div>
              <div className="space-y-2 border-t border-white/10 pt-3">
                {errorMsg && (
                  <div className="rounded-lg border border-rose-500/40 bg-rose-500/15 px-2.5 py-2 text-[11px] leading-relaxed text-rose-200">
                    {errorMsg}
                  </div>
                )}
                {statusMsg && !errorMsg && (
                  <div className="rounded-lg border border-emerald-500/40 bg-emerald-500/15 px-2.5 py-2 text-[11px] leading-relaxed text-emerald-200">
                    {statusMsg}
                  </div>
                )}
                {activeShot.asset_id && (
                  <div className="grid grid-cols-2 gap-2">
                    <button type="button" disabled={busy} onClick={() => onSetFirstFrame(activeShot.index)} className={`inline-flex items-center justify-center gap-1 rounded-lg border py-1.5 text-[11px] font-medium ${isFirst ? 'border-[var(--accent)] bg-[var(--accent)] text-white' : 'border-white/15 bg-white/5 text-zinc-300 hover:bg-white/10'}`}><Flag className="h-3 w-3" /><span>{isFirst ? '已选首帧' : '设为首帧'}</span></button>
                    <button type="button" disabled={busy} onClick={() => onSetLastFrame(activeShot.index)} className={`inline-flex items-center justify-center gap-1 rounded-lg border py-1.5 text-[11px] font-medium ${isLast ? 'border-emerald-500 bg-emerald-500/20 text-emerald-300' : 'border-white/15 bg-white/5 text-zinc-300 hover:bg-white/10'}`}><Flag className="h-3 w-3" /><span>{isLast ? '已选尾帧' : '设为尾帧'}</span></button>
                  </div>
                )}
                <div className="flex items-center gap-2">
                  <button type="button" disabled={busy || savingShots} onClick={onSaveShots} className="inline-flex flex-1 items-center justify-center gap-1 rounded-xl border border-white/20 bg-white/10 px-3 py-2 font-semibold text-white hover:bg-white/20 disabled:opacity-45">
                    {savingShots ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Save className="h-3.5 w-3.5" />}<span>保存改词</span>
                  </button>
                  <button type="button" disabled={busy || isRegen || !activeShot.asset_id} onClick={() => onRegenerateCell(activeShot)} className="inline-flex flex-1 items-center justify-center gap-1 rounded-xl bg-[var(--accent)] px-3 py-2 font-semibold text-white hover:bg-[var(--accent-hover)] disabled:opacity-45">
                    {isRegen ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <RefreshCw className="h-3.5 w-3.5" />}<span>重画本格</span><PointsCostBadge pricingKey="image" quantity={1} variant="on-accent" />
                  </button>
                </div>
              </div>
            </aside>
          </div>
        ) : null}
      </div>
    </div>
  );
};
