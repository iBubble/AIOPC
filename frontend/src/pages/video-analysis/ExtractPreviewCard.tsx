import React, { useState } from 'react';
import { Columns2, Layers, Sparkles } from 'lucide-react';
import type { ExtractType, LongSideOption, WindowSecOption } from './types';

interface ExtractPreviewCardProps {
  sourceName: string;
  sourcePreviewUrl?: string;
  outputUrl?: string;
  extractType: ExtractType;
  longSide: LongSideOption;
  windowSec: WindowSecOption;
  hasResult: boolean;
}

/**
 * 提取结果双画面对比预览：支持拖拽分屏滑块对比原视频与人体白模 / 时序黑白深度结果
 */
export const ExtractPreviewCard: React.FC<ExtractPreviewCardProps> = ({
  sourceName,
  sourcePreviewUrl,
  outputUrl,
  extractType,
  longSide,
  windowSec,
  hasResult,
}) => {
  const [splitPos, setSplitPos] = useState<number>(52);
  const modeLabel = extractType === 'white_model' ? '人体白模序列' : '时序黑白深度图';

  return (
    <div className="studio-card rounded-2xl p-5">
      <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <Columns2 className="h-4 w-4 text-[var(--accent)]" />
          <h3 className="text-sm font-semibold text-[var(--text-primary)]">提取结果对比预览</h3>
          <span className="rounded-md bg-[var(--bg-elevated)] px-2 py-0.5 font-mono text-[11px] text-[var(--text-muted)]">
            {longSide}px · {windowSec}s 滑窗
          </span>
        </div>
        <span
          className="inline-flex items-center gap-1 rounded-full px-2.5 py-0.5 text-[11px] font-medium"
          style={{
            color: hasResult ? 'var(--status-ok)' : 'var(--text-muted)',
            backgroundColor: hasResult ? 'var(--status-ok-soft)' : 'var(--bg-elevated)',
          }}
        >
          <Sparkles className="h-3 w-3" />
          <span>{hasResult ? `${modeLabel}已就绪` : '等待提取或切换参数预览'}</span>
        </span>
      </div>

      {/* 交互分屏对比画布 */}
      <div className="relative aspect-video w-full overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)]">
        {/* 左侧：原片通道 */}
        <div className="absolute inset-0 flex items-center justify-center">
          {sourcePreviewUrl ? (
            <video src={sourcePreviewUrl} controls muted className="h-full w-full object-contain" />
          ) : (
            <div className="flex h-full w-full flex-col items-center justify-center bg-[var(--bg-elevated)] p-6 text-center">
              <div className="mb-3 flex h-16 w-16 items-center justify-center rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-surface)]">
                <Layers className="h-7 w-7 text-[var(--text-muted)]" />
              </div>
              <p className="text-xs font-medium text-[var(--text-primary)]">
                {sourceName || '原视频参考通道（示例预览）'}
              </p>
              <p className="mt-1 text-[11px] text-[var(--text-muted)]">
                上传源视频或从素材库选择后自动加载真实画面
              </p>
            </div>
          )}
        </div>

        {/* 右侧：白模 / 深度叠层裁切显示 */}
        <div
          className="pointer-events-none absolute inset-0 overflow-hidden"
          style={{ clipPath: `inset(0 0 0 ${splitPos}%)` }}
        >
          {outputUrl ? (
            <video src={outputUrl} autoPlay loop muted className="h-full w-full object-contain" />
          ) : (
            <div className="flex h-full w-full items-center justify-center bg-[var(--bg-canvas)]">
              <svg viewBox="0 0 320 180" className="h-full w-full" aria-label={modeLabel}>
                <defs>
                  <linearGradient id="depthGrad" x1="0" y1="0" x2="1" y2="1">
                    <stop offset="0%" stopColor="var(--text-primary)" stopOpacity="0.88" />
                    <stop offset="55%" stopColor="var(--text-secondary)" stopOpacity="0.45" />
                    <stop offset="100%" stopColor="var(--bg-canvas)" stopOpacity="0.95" />
                  </linearGradient>
                </defs>
                <rect x="0" y="0" width="320" height="180" fill="var(--bg-canvas)" />
                {extractType === 'depth' ? (
                  <g>
                    <ellipse cx="160" cy="94" rx="58" ry="72" fill="url(#depthGrad)" />
                    <circle cx="160" cy="48" r="20" fill="var(--text-primary)" fillOpacity="0.82" />
                    <path d="M108 164 Q160 112 212 164" fill="var(--text-secondary)" fillOpacity="0.55" />
                    <rect x="20" y="18" width="280" height="144" rx="8" fill="none" stroke="var(--border-strong)" strokeDasharray="4 4" />
                  </g>
                ) : (
                  <g stroke="var(--accent)" strokeWidth="3" strokeLinecap="round" fill="none">
                    <circle cx="160" cy="42" r="14" fill="var(--accent-soft)" />
                    <line x1="160" y1="56" x2="160" y2="112" />
                    <line x1="160" y1="68" x2="126" y2="96" />
                    <line x1="126" y1="96" x2="114" y2="122" />
                    <line x1="160" y1="68" x2="196" y2="90" />
                    <line x1="196" y1="90" x2="214" y2="68" />
                    <line x1="160" y1="112" x2="140" y2="156" />
                    <line x1="160" y1="112" x2="182" y2="156" />
                  </g>
                )}
              </svg>
            </div>
          )}
        </div>

        {/* 分屏中线与角标 */}
        <div
          className="pointer-events-none absolute bottom-0 top-0 w-0.5 bg-[var(--accent)]"
          style={{ left: `${splitPos}%` }}
        />
        <span className="pointer-events-none absolute left-3 top-3 rounded-md bg-[var(--bg-overlay)] px-2 py-0.5 text-[11px] font-medium text-[var(--accent-fg)]">
          彩色原片
        </span>
        <span className="pointer-events-none absolute right-3 top-3 rounded-md bg-[var(--accent)] px-2 py-0.5 text-[11px] font-medium text-[var(--accent-fg)]">
          {modeLabel}
        </span>
      </div>

      {/* 分屏拖动滑块 */}
      <div className="mt-3 flex items-center gap-3">
        <span className="text-[11px] text-[var(--text-muted)]">原片</span>
        <input
          type="range"
          min={5}
          max={95}
          value={splitPos}
          onChange={(e) => setSplitPos(Number(e.target.value))}
          aria-label="提取结果对比滑块"
          className="h-1.5 flex-1 cursor-pointer accent-[var(--accent)]"
        />
        <span className="text-[11px] text-[var(--text-muted)]">{extractType === 'white_model' ? '白模' : '深度'}</span>
        <span className="w-10 text-right font-mono text-[11px] text-[var(--text-secondary)]">{splitPos}%</span>
      </div>
    </div>
  );
};
