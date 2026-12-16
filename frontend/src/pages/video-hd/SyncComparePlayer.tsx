import React, { useEffect, useRef, useState } from 'react';
import { Columns2, Pause, Play, RotateCcw, SplitSquareHorizontal, Volume2, VolumeX } from 'lucide-react';
import { CompareViewport } from './CompareViewport';
import { formatTimecode } from './types';

interface SyncComparePlayerProps {
  sourceUrl: string;
  enhancedUrl: string;
  resolutionLabel: string;
  enhanceModeLabel: string;
  keepFps: boolean;
}

/** 原片 vs 增强成片 同步控制播放器（支持双屏/卷帘切换、时间轴联动与倍速） */
export const SyncComparePlayer: React.FC<SyncComparePlayerProps> = ({
  sourceUrl,
  enhancedUrl,
  resolutionLabel,
  enhanceModeLabel,
  keepFps,
}) => {
  const [viewMode, setViewMode] = useState<'dual' | 'split'>('dual');
  const [splitPos, setSplitPos] = useState(50);
  const [playing, setPlaying] = useState(false);
  const [muted, setMuted] = useState(false);
  const [rate, setRate] = useState(1);
  const [currentTime, setCurrentTime] = useState(0);
  const [duration, setDuration] = useState(0);
  const srcRef = useRef<HTMLVideoElement>(null);
  const enhRef = useRef<HTMLVideoElement>(null);

  useEffect(() => {
    setPlaying(false);
    setCurrentTime(0);
    setDuration(0);
  }, [sourceUrl, enhancedUrl]);

  const togglePlay = async () => {
    const list = [srcRef.current, enhRef.current].filter((v): v is HTMLVideoElement => Boolean(v));
    if (!playing) {
      await Promise.all(list.map((v) => v.play().catch(() => undefined)));
      setPlaying(true);
    } else {
      list.forEach((v) => v.pause());
      setPlaying(false);
    }
  };

  const handleSeek = (t: number) => {
    setCurrentTime(t);
    if (srcRef.current) srcRef.current.currentTime = t;
    if (enhRef.current) enhRef.current.currentTime = t;
  };

  const handleRate = (r: number) => {
    setRate(r);
    if (srcRef.current) srcRef.current.playbackRate = r;
    if (enhRef.current) enhRef.current.playbackRate = r;
  };

  const handleTimeUpdate = () => {
    const enh = enhRef.current;
    if (!enh) return;
    setCurrentTime(enh.currentTime);
    if (srcRef.current && Math.abs(srcRef.current.currentTime - enh.currentTime) > 0.18) {
      srcRef.current.currentTime = enh.currentTime;
    }
  };

  return (
    <div className="studio-card rounded-2xl p-4 space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-2 text-xs">
          <span className="font-semibold text-[var(--text-primary)]">原片 vs 增强同步监看台</span>
          <span className="rounded-md border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-0.5 font-mono text-[11px] text-[var(--text-secondary)]">
            {resolutionLabel} · {enhanceModeLabel} · {keepFps ? 'FPS 锁定' : '自适应帧率'}
          </span>
        </div>
        <div className="inline-flex rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-input)] p-0.5 text-xs">
          {([['dual', '双屏', Columns2], ['split', '卷帘', SplitSquareHorizontal]] as const).map(([id, label, Icon]) => (
            <button
              key={id}
              type="button"
              onClick={() => setViewMode(id)}
              className={`inline-flex items-center gap-1 rounded-md px-2 py-1 font-medium ${
                viewMode === id ? 'bg-[var(--bg-surface)] text-[var(--text-primary)]' : 'text-[var(--text-secondary)]'
              }`}
            >
              <Icon className="h-3.5 w-3.5" /> {label}
            </button>
          ))}
        </div>
      </div>

      <CompareViewport
        viewMode={viewMode}
        splitPos={splitPos}
        onSplitPosChange={setSplitPos}
        sourceUrl={sourceUrl}
        enhancedUrl={enhancedUrl}
        resolutionLabel={resolutionLabel}
        muted={muted}
        srcRef={srcRef}
        enhRef={enhRef}
        onLoadedDuration={setDuration}
        onTimeUpdate={handleTimeUpdate}
        onEnded={() => setPlaying(false)}
      />

      <div className="flex flex-wrap items-center gap-2.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2">
        <button type="button" onClick={togglePlay} className="inline-flex h-7 w-7 items-center justify-center rounded-lg bg-[var(--accent)] text-[var(--accent-fg)]">
          {playing ? <Pause className="h-3.5 w-3.5" /> : <Play className="h-3.5 w-3.5" />}
        </button>
        <button type="button" onClick={() => handleSeek(0)} title="回到起点" className="inline-flex h-7 w-7 items-center justify-center rounded-lg border border-[var(--border-subtle)] text-[var(--text-secondary)]">
          <RotateCcw className="h-3.5 w-3.5" />
        </button>
        <input type="range" min={0} max={duration || 10} step={0.1} value={currentTime} onChange={(e) => handleSeek(Number(e.target.value))} className="flex-1 accent-[var(--accent)]" />
        <span className="font-mono text-[11px] text-[var(--text-secondary)] tabular-nums">
          {formatTimecode(currentTime)} / {formatTimecode(duration)}
        </span>
        {[0.5, 1, 1.5].map((r) => (
          <button key={r} type="button" onClick={() => handleRate(r)} className={`rounded px-1.5 py-0.5 font-mono text-[11px] ${rate === r ? 'bg-[var(--accent-soft)] text-[var(--accent)]' : 'text-[var(--text-muted)]'}`}>
            {r}x
          </button>
        ))}
        <button type="button" onClick={() => setMuted((m) => !m)} className="text-[var(--text-secondary)]">
          {muted ? <VolumeX className="h-4 w-4" /> : <Volume2 className="h-4 w-4" />}
        </button>
      </div>
    </div>
  );
};
