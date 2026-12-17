import React, { useEffect, useRef, useState } from 'react';
import { Download, Pause, Play, Volume2 } from 'lucide-react';

interface AudioMiniPlayerProps {
  src: string;
  label?: string;
  downloadName?: string;
  autoPlay?: boolean;
  playTrigger?: number;
  onLoadError?: () => void;
}

function fmtSec(sec: number): string {
  const s = Math.max(0, Math.floor(Number.isFinite(sec) ? sec : 0));
  const m = Math.floor(s / 60);
  return `${m}:${(s % 60).toString().padStart(2, '0')}`;
}

/** 语音实验室紧凑双主题音频试听条（播放/进度拖动/下载） */
export const AudioMiniPlayer: React.FC<AudioMiniPlayerProps> = ({
  src,
  label,
  downloadName = 'voice-audio.mp3',
  autoPlay = false,
  playTrigger,
  onLoadError,
}) => {
  const audioRef = useRef<HTMLAudioElement | null>(null);
  const [playing, setPlaying] = useState(false);
  const [cur, setCur] = useState(0);
  const [dur, setDur] = useState(0);

  useEffect(() => {
    setPlaying(false);
    setCur(0);
    setDur(0);
    const el = audioRef.current;
    if (!el || !src) return;
    el.load();
    if (autoPlay) {
      el.currentTime = 0;
      el.play().catch(() => undefined);
    }
  }, [src, autoPlay, playTrigger]);

  const toggle = async () => {
    const el = audioRef.current;
    if (!el || !src) return;
    if (playing) {
      el.pause();
      setPlaying(false);
      return;
    }
    await el.play().catch(() => undefined);
  };

  return (
    <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2.5">
      <audio
        ref={audioRef}
        src={src}
        preload="metadata"
        onLoadedMetadata={(e) => {
          if (Number.isFinite(e.currentTarget.duration)) setDur(e.currentTarget.duration);
        }}
        onTimeUpdate={(e) => setCur(e.currentTarget.currentTime)}
        onPlay={() => setPlaying(true)}
        onPause={() => setPlaying(false)}
        onEnded={() => setPlaying(false)}
        onError={() => {
          setPlaying(false);
          onLoadError?.();
        }}
      />

      {label && (
        <div className="mb-1.5 flex items-center gap-1.5 text-[11px] font-medium text-[var(--text-secondary)]">
          <Volume2 className="h-3.5 w-3.5 text-[var(--accent)]" />
          <span className="truncate">{label}</span>
        </div>
      )}

      <div className="flex items-center gap-2.5">
        <button
          type="button"
          onClick={() => void toggle()}
          disabled={!src}
          aria-label={playing ? '暂停' : '播放'}
          className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-[var(--accent)] text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-40"
        >
          {playing ? <Pause className="h-3.5 w-3.5 fill-current" /> : <Play className="ml-0.5 h-3.5 w-3.5 fill-current" />}
        </button>

        <input
          type="range"
          min={0}
          max={dur || 1}
          step={0.1}
          value={Math.min(cur, dur || 1)}
          onChange={(e) => {
            const next = Number(e.target.value);
            if (audioRef.current) audioRef.current.currentTime = next;
            setCur(next);
          }}
          aria-label="播放进度"
          className="h-1.5 flex-1 cursor-pointer accent-[var(--accent)]"
        />

        <span className="shrink-0 font-mono text-[11px] tabular-nums text-[var(--text-muted)]">
          {fmtSec(cur)} / {fmtSec(dur)}
        </span>

        {src && (
          <a
            href={src}
            download={downloadName}
            className="inline-flex shrink-0 items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-1 text-[11px] font-medium text-[var(--text-secondary)] hover:border-[var(--accent-border)] hover:text-[var(--accent)]"
          >
            <Download className="h-3 w-3" />
            <span>下载</span>
          </a>
        )}
      </div>
    </div>
  );
};
