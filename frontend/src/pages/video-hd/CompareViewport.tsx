import React from 'react';

interface CompareViewportProps {
  viewMode: 'dual' | 'split';
  splitPos: number;
  onSplitPosChange: (pos: number) => void;
  sourceUrl: string;
  enhancedUrl: string;
  resolutionLabel: string;
  muted: boolean;
  srcRef: React.RefObject<HTMLVideoElement>;
  enhRef: React.RefObject<HTMLVideoElement>;
  onLoadedDuration: (sec: number) => void;
  onTimeUpdate: () => void;
  onEnded: () => void;
}

/** 双屏并排 / 卷帘分屏 视频渲染视口 */
export const CompareViewport: React.FC<CompareViewportProps> = ({
  viewMode,
  splitPos,
  onSplitPosChange,
  sourceUrl,
  enhancedUrl,
  resolutionLabel,
  muted,
  srcRef,
  enhRef,
  onLoadedDuration,
  onTimeUpdate,
  onEnded,
}) => {
  const placeholder = (label: string) => (
    <div className="flex h-full min-h-[200px] items-center justify-center bg-[var(--bg-input)] text-xs text-[var(--text-muted)]">
      {label}（待视频输出流就绪）
    </div>
  );

  if (viewMode === 'dual') {
    return (
      <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
        <div className="relative aspect-video overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)]">
          <span className="absolute left-2.5 top-2.5 z-10 rounded-md bg-[var(--bg-overlay)] px-2 py-0.5 font-mono text-[10px] font-semibold text-[var(--accent-fg)]">
            ORIGINAL · 原片
          </span>
          {sourceUrl ? (
            <video ref={srcRef} src={sourceUrl} muted playsInline className="h-full w-full object-contain" />
          ) : (
            placeholder('原片流')
          )}
        </div>
        <div className="relative aspect-video overflow-hidden rounded-xl border border-[var(--accent-border)] bg-[var(--bg-input)]">
          <span className="absolute left-2.5 top-2.5 z-10 rounded-md bg-[var(--accent)] px-2 py-0.5 font-mono text-[10px] font-semibold text-[var(--accent-fg)]">
            ENHANCED · {resolutionLabel} 预览
          </span>
          {enhancedUrl ? (
            <video
              ref={enhRef}
              src={enhancedUrl}
              muted={muted}
              playsInline
              onLoadedMetadata={(e) => onLoadedDuration(e.currentTarget.duration || 0)}
              onTimeUpdate={onTimeUpdate}
              onEnded={onEnded}
              className="h-full w-full object-contain"
            />
          ) : (
            placeholder('超分增强预览流')
          )}
        </div>
      </div>
    );
  }

  return (
    <div className="relative aspect-video select-none overflow-hidden rounded-xl border border-[var(--accent-border)] bg-[var(--bg-input)]">
      {enhancedUrl ? (
        <video
          ref={enhRef}
          src={enhancedUrl}
          muted={muted}
          playsInline
          onLoadedMetadata={(e) => onLoadedDuration(e.currentTarget.duration || 0)}
          onTimeUpdate={onTimeUpdate}
          onEnded={onEnded}
          className="h-full w-full object-contain"
        />
      ) : (
        placeholder('超分增强预览流')
      )}
      {sourceUrl && (
        <div className="absolute inset-0 overflow-hidden" style={{ clipPath: `inset(0 ${100 - splitPos}% 0 0)` }}>
          <video ref={srcRef} src={sourceUrl} muted playsInline className="h-full w-full object-contain" />
        </div>
      )}
      <div className="pointer-events-none absolute inset-y-0 w-0.5 bg-[var(--accent)]" style={{ left: `${splitPos}%` }} />
      <span className="absolute left-2.5 top-2.5 rounded-md bg-[var(--bg-overlay)] px-2 py-0.5 font-mono text-[10px] text-[var(--accent-fg)]">
        原片
      </span>
      <span className="absolute right-2.5 top-2.5 rounded-md bg-[var(--accent)] px-2 py-0.5 font-mono text-[10px] text-[var(--accent-fg)]">
        {resolutionLabel} 增强
      </span>
      <input
        type="range"
        min={5}
        max={95}
        value={splitPos}
        aria-label="卷帘对比位置"
        onChange={(e) => onSplitPosChange(Number(e.target.value))}
        className="absolute bottom-3 left-4 right-4 z-20 cursor-ew-resize accent-[var(--accent)]"
      />
    </div>
  );
};
