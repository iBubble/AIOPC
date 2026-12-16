import React, { useEffect, useMemo, useRef, useState } from 'react';
import { Download, Pause, Play, Volume2, VolumeX } from 'lucide-react';
import { formatDuration } from './types';

interface WaveformAudioPlayerProps {
  src: string;
  title?: string;
  seedKey?: string;
  durationHint?: number;
  downloadName?: string;
}

const BAR_COUNT = 40;

/** 根据任务标识生成稳定的声学包络波形高度（22% ~ 96%） */
function buildWaveBars(seedKey: string): number[] {
  let hash = 2166136261;
  for (let i = 0; i < seedKey.length; i += 1) {
    hash ^= seedKey.charCodeAt(i);
    hash = Math.imul(hash, 16777619);
  }
  return Array.from({ length: BAR_COUNT }, (_, idx) => {
    const t = idx / (BAR_COUNT - 1);
    const envelope = Math.sin(t * Math.PI) * 0.52 + 0.48;
    hash = Math.imul(hash ^ (idx * 31 + 17), 16777619);
    const noise = ((hash >>> 0) % 100) / 100;
    return Math.round(22 + envelope * (28 + noise * 46));
  });
}

/** 自定义精简波形进度条音频播放器（真实 <audio> 驱动 + 可点击波形跳转 + MP3 下载） */
export const WaveformAudioPlayer: React.FC<WaveformAudioPlayerProps> = ({
  src,
  title = 'AI 音乐成品',
  seedKey = 'music-wave',
  durationHint = 0,
  downloadName,
}) => {
  const audioRef = useRef<HTMLAudioElement | null>(null);
  const [playing, setPlaying] = useState(false);
  const [muted, setMuted] = useState(false);
  const [currentTime, setCurrentTime] = useState(0);
  const [duration, setDuration] = useState(durationHint);
  const [hoverIdx, setHoverIdx] = useState<number | null>(null);

  const bars = useMemo(() => buildWaveBars(seedKey || src || title), [seedKey, src, title]);

  useEffect(() => {
    setPlaying(false);
    setCurrentTime(0);
    setDuration(durationHint);
  }, [src, durationHint]);

  const togglePlay = async () => {
    const el = audioRef.current;
    if (!el || !src) return;
    if (playing) {
      el.pause();
      setPlaying(false);
      return;
    }
    try {
      await el.play();
      setPlaying(true);
    } catch {
      setPlaying(false);
    }
  };

  const toggleMute = () => {
    const el = audioRef.current;
    if (!el) return;
    const next = !muted;
    el.muted = next;
    setMuted(next);
  };

  const seekToBar = (index: number) => {
    const el = audioRef.current;
    const total = el && Number.isFinite(el.duration) && el.duration > 0 ? el.duration : duration;
    if (!el || total <= 0) return;
    const ratio = (index + 0.5) / BAR_COUNT;
    el.currentTime = ratio * total;
    setCurrentTime(el.currentTime);
  };

  const progressRatio = duration > 0 ? Math.min(1, currentTime / duration) : 0;
  const activeIndex = Math.floor(progressRatio * BAR_COUNT);
  const safeFileName = `${(downloadName || title).replace(/[^\w\u4e00-\u9fa5-]+/g, '_')}.mp3`;

  return (
    <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
      <audio
        ref={audioRef}
        src={src}
        preload="metadata"
        onLoadedMetadata={(e) => {
          const d = e.currentTarget.duration;
          if (Number.isFinite(d) && d > 0) setDuration(d);
        }}
        onTimeUpdate={(e) => setCurrentTime(e.currentTarget.currentTime)}
        onEnded={() => setPlaying(false)}
        onPause={() => setPlaying(false)}
        onPlay={() => setPlaying(true)}
      />

      <div className="flex items-center gap-3">
        <button
          type="button"
          onClick={() => void togglePlay()}
          disabled={!src}
          aria-label={playing ? '暂停播放' : '开始播放'}
          className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full bg-[var(--accent)] text-[var(--accent-fg)] transition-colors hover:bg-[var(--accent-hover)] disabled:opacity-40"
        >
          {playing ? <Pause className="h-4 w-4 fill-current" /> : <Play className="ml-0.5 h-4 w-4 fill-current" />}
        </button>

        <div
          className="flex h-9 flex-1 cursor-pointer items-center gap-[2.5px]"
          role="slider"
          aria-label={`${title} 音频波形进度条`}
          aria-valuemin={0}
          aria-valuemax={Math.round(duration)}
          aria-valuenow={Math.round(currentTime)}
          onMouseLeave={() => setHoverIdx(null)}
        >
          {bars.map((height, idx) => {
            const passed = idx < activeIndex || (idx === activeIndex && currentTime > 0);
            const hovered = hoverIdx !== null && idx <= hoverIdx;
            return (
              <button
                key={idx}
                type="button"
                onClick={() => seekToBar(idx)}
                onMouseEnter={() => setHoverIdx(idx)}
                aria-label={`跳转到 ${Math.round(((idx + 0.5) / BAR_COUNT) * 100)}%`}
                className="flex h-full flex-1 items-center justify-center p-0 focus:outline-none"
              >
                <span
                  className="w-full rounded-full transition-colors duration-150"
                  style={{
                    height: `${height}%`,
                    backgroundColor: passed
                      ? 'var(--accent)'
                      : hovered
                        ? 'var(--accent-border)'
                        : 'var(--border-strong)',
                  }}
                />
              </button>
            );
          })}
        </div>

        <div className="flex shrink-0 items-center gap-1.5">
          <span className="font-mono text-[11px] tabular-nums text-[var(--text-secondary)]">
            {formatDuration(currentTime)} / {formatDuration(duration)}
          </span>
          <button
            type="button"
            onClick={toggleMute}
            aria-label={muted ? '取消静音' : '静音'}
            className="rounded-lg p-1.5 text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
          >
            {muted ? <VolumeX className="h-3.5 w-3.5" /> : <Volume2 className="h-3.5 w-3.5" />}
          </button>
          {src && (
            <a
              href={src}
              download={safeFileName}
              aria-label="下载 MP3 音频"
              title="下载 MP3 音频"
              className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-1 text-[11px] font-medium text-[var(--text-secondary)] transition-colors hover:border-[var(--accent-border)] hover:text-[var(--accent)]"
            >
              <Download className="h-3.5 w-3.5" />
              <span>MP3</span>
            </a>
          )}
        </div>
      </div>
    </div>
  );
};
