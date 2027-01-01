import React, { useState } from 'react';
import { Check, Clapperboard, Copy, Download, Film, Grid3X3, RotateCcw, ZoomIn } from 'lucide-react';
import { GenerationTimingBar } from '@/components/common/GenerationTimingBar';
import type { GridStoryboardSheetItem, GridStoryboardShot } from './gridStoryboardTypes';
import { copyPlainText } from './GridStoryboardLightboxModal';
import { appendAssetAuthToken, appendAssetVersion } from './helpers';

interface GridStoryboardResultCardProps {
  sheet: GridStoryboardSheetItem;
  shots?: GridStoryboardShot[];
  firstFrameShot: GridStoryboardShot | null;
  lastFrameShot: GridStoryboardShot | null;
  cacheNonce?: number;
  onZoomSheet: () => void;
  onReusePrompt?: () => void;
  onSendToGridDrawer: () => void;
  onSendFramesToVideo: () => void;
  onSendToDirectorConsole: () => void;
}

/** 已生成宫格分镜整图交付卡：可复制原始提示词、高清全屏点选单格修改与 3 路视频直通 */
export const GridStoryboardResultCard: React.FC<GridStoryboardResultCardProps> = ({
  sheet,
  shots = [],
  firstFrameShot,
  lastFrameShot,
  cacheNonce,
  onZoomSheet,
  onReusePrompt,
  onSendToGridDrawer,
  onSendFramesToVideo,
  onSendToDirectorConsole,
}) => {
  const [copiedKey, setCopiedKey] = useState('');
  const rawUrl = appendAssetAuthToken(sheet.url || `/api/v1/assets/${encodeURIComponent(sheet.id)}/download?inline=1`);
  const effectiveVer = Math.max(cacheNonce || 0, Number(sheet.updated_at || 0));
  const imgUrl = appendAssetVersion(rawUrl, effectiveVer || undefined);
  const dlHref = appendAssetAuthToken(`/api/v1/assets/${encodeURIComponent(sheet.id)}/download`);
  const allShots = shots.length > 0 ? shots : (sheet.shots || []);

  const handleCopy = (key: string, val: string) => {
    copyPlainText(val, () => {
      setCopiedKey(key);
      setTimeout(() => setCopiedKey((p) => (p === key ? '' : p)), 1800);
    });
  };

  const fullExportText = [
    `方案标题：${sheet.title || sheet.filename}`,
    sheet.story_prompt ? `原始提示词：${sheet.story_prompt}` : '',
    sheet.style_bible ? `全片视觉锁：${sheet.style_bible}` : '',
    ...allShots.map((s) => `#${String(s.index).padStart(2, '0')} [${s.shot_size}·${s.camera_movement}] ${s.title}\n静帧：${s.visual_prompt}\n动作：${s.motion_prompt}`),
  ].filter(Boolean).join('\n\n');

  return (
    <div className="studio-card space-y-3 rounded-2xl p-5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-2">
          <Grid3X3 className="h-4 w-4 text-[var(--accent)]" />
          <h3 className="text-sm font-semibold text-[var(--text-primary)]">{sheet.title || sheet.filename}</h3>
          <span className="rounded bg-[var(--accent-soft)] px-2 py-0.5 font-mono text-[11px] font-semibold text-[var(--accent)]">
            {sheet.grid_count} 宫格 · {sheet.aspect_ratio || '16:9'}
          </span>
          {sheet.width > 0 && sheet.height > 0 && (
            <span className="font-mono text-[11px] text-[var(--text-muted)]">
              {sheet.width} × {sheet.height}px
            </span>
          )}
        </div>
        <a
          href={dlHref}
          download={sheet.filename || 'grid_storyboard.png'}
          className="inline-flex items-center gap-1 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs font-medium text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
        >
          <Download className="h-3.5 w-3.5" />
          <span>下载高清整图 PNG</span>
        </a>
      </div>

      <button
        type="button"
        onClick={onZoomSheet}
        className="group relative block w-full overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)]"
      >
        <img key={imgUrl} src={imgUrl} alt={sheet.title} className="max-h-[320px] w-full object-contain" />
        <span className="absolute right-3 top-3 inline-flex items-center gap-1 rounded-lg bg-black/75 px-2.5 py-1 text-xs font-medium text-white opacity-90 transition-opacity group-hover:opacity-100">
          <ZoomIn className="h-3.5 w-3.5" /> 点击全屏放大 · 点单格修改/重画
        </span>
      </button>

      {(sheet.story_prompt || sheet.style_bible) && (
        <div className="space-y-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3 text-xs">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="font-semibold text-[var(--text-primary)]">已保存原始提示词与全片视觉锁</span>
            <div className="flex flex-wrap items-center gap-1.5">
              {sheet.story_prompt && (
                <button type="button" onClick={() => handleCopy('story', sheet.story_prompt)} className="inline-flex items-center gap-1 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2.5 py-1 text-[11px] font-medium text-[var(--accent)] hover:opacity-90">
                  {copiedKey === 'story' ? <Check className="h-3 w-3 text-[var(--status-ok)]" /> : <Copy className="h-3 w-3" />}
                  <span>{copiedKey === 'story' ? '已复制原始提示词' : '复制原始提示词'}</span>
                </button>
              )}
              <button type="button" onClick={() => handleCopy('all', fullExportText)} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1 text-[11px] font-medium text-[var(--text-secondary)] hover:text-[var(--text-primary)]">
                {copiedKey === 'all' ? <Check className="h-3 w-3 text-[var(--status-ok)]" /> : <Copy className="h-3 w-3" />}
                <span>{copiedKey === 'all' ? '已复制全部词' : '复制完整方案'}</span>
              </button>
              {onReusePrompt && (
                <button type="button" onClick={onReusePrompt} className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1 text-[11px] font-medium text-[var(--text-secondary)] hover:text-[var(--text-primary)]">
                  <RotateCcw className="h-3 w-3" />
                  <span>回填到表单继续改</span>
                </button>
              )}
            </div>
          </div>
          {sheet.story_prompt && (
            <p className="select-all whitespace-pre-wrap rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-3 py-2 text-[11px] leading-relaxed text-[var(--text-primary)]">
              {sheet.story_prompt}
            </p>
          )}
          {sheet.style_bible && (
            <p className="select-all text-[11px] leading-relaxed text-[var(--text-muted)]">
              视觉锁：{sheet.style_bible}
            </p>
          )}
        </div>
      )}

      <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            onClick={onSendToGridDrawer}
            className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-3.5 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
          >
            <Grid3X3 className="h-3.5 w-3.5" />
            <span>送入宫格拆格工作台转视频</span>
          </button>
          <button
            type="button"
            disabled={!firstFrameShot?.asset_id}
            onClick={onSendFramesToVideo}
            className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3.5 py-2 text-xs font-semibold text-[var(--accent)] hover:opacity-90 disabled:opacity-45"
          >
            <Film className="h-3.5 w-3.5" />
            <span>
              {firstFrameShot
                ? lastFrameShot
                  ? `用第 #${firstFrameShot.index}→#${lastFrameShot.index} 镜首尾帧生视频`
                  : `用第 #${firstFrameShot.index} 镜首帧生视频`
                : '在下表选择首帧/尾帧'}
            </span>
          </button>
          <button
            type="button"
            onClick={onSendToDirectorConsole}
            className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-2 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--accent)]"
          >
            <Clapperboard className="h-3.5 w-3.5" />
            <span>整套送入全功能导演台</span>
          </button>
        </div>
      </div>

      <GenerationTimingBar
        startedAt={sheet.started_at}
        finishedAt={sheet.finished_at}
        generationDurationMs={sheet.generation_duration_ms}
        variant="inline"
      />
    </div>
  );
};
