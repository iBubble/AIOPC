import React, { useEffect, useRef, useState } from 'react';
import { Eye, EyeOff, Pause, Play, ScanFace, Sparkles } from 'lucide-react';
import { formatTimecode } from './types';

interface MaskCanvasPlayerProps {
  videoUrl?: string;
  overlayUrl?: string;
  durationSec: number;
  currentTime: number;
  maskConfidence: number;
  onTimeChange: (sec: number) => void;
}

/**
 * 人物分割遮罩监视器：真实播放源视频，并叠加渲染后端 RMBG 生成的蓝色分割遮罩图像（overlay_url）
 */
export const MaskCanvasPlayer: React.FC<MaskCanvasPlayerProps> = ({
  videoUrl,
  overlayUrl,
  durationSec,
  currentTime,
  maskConfidence,
  onTimeChange,
}) => {
  const videoRef = useRef<HTMLVideoElement | null>(null);
  const [showMask, setShowMask] = useState(true);
  const [maskAlpha, setMaskAlpha] = useState(65);
  const [playing, setPlaying] = useState(false);

  useEffect(() => {
    const v = videoRef.current;
    if (v && Math.abs(v.currentTime - currentTime) > 0.25) {
      v.currentTime = currentTime;
    }
  }, [currentTime]);

  const togglePlay = () => {
    const v = videoRef.current;
    if (!videoUrl || !v) return;
    if (v.paused) {
      void v.play().then(() => setPlaying(true)).catch(() => setPlaying(false));
    } else {
      v.pause();
      setPlaying(false);
    }
  };

  const hasMask = Boolean(overlayUrl);

  return (
    <div className="studio-card space-y-3 rounded-2xl p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2 text-xs font-semibold text-[var(--text-primary)]">
          <Sparkles className="h-4 w-4 text-[var(--accent)]" />
          <span>人物分割遮罩叠加监视器（RMBG Mask）</span>
        </div>
        <div className="flex flex-wrap items-center gap-3">
          <button
            type="button"
            disabled={!hasMask}
            onClick={() => setShowMask((s) => !s)}
            className={`inline-flex items-center gap-1 rounded-lg border px-2.5 py-1 text-[11px] font-medium transition-colors disabled:opacity-50 ${
              showMask && hasMask
                ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-muted)]'
            }`}
          >
            {showMask ? <Eye className="h-3.5 w-3.5" /> : <EyeOff className="h-3.5 w-3.5" />}
            <span>{!hasMask ? '尚未生成遮罩' : showMask ? '蓝遮罩已显示' : '遮罩已隐藏'}</span>
          </button>
          <label className="flex items-center gap-2 text-[11px] text-[var(--text-secondary)]">
            <span>透明度</span>
            <input
              type="range"
              min={10}
              max={100}
              value={maskAlpha}
              disabled={!showMask || !hasMask}
              onChange={(e) => setMaskAlpha(Number(e.target.value))}
              className="h-1.5 w-20 cursor-pointer accent-[var(--accent)] disabled:opacity-40"
            />
            <span className="w-8 font-mono text-[var(--text-muted)]">{maskAlpha}%</span>
          </label>
        </div>
      </div>

      <div className="relative aspect-video w-full overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)]">
        {videoUrl ? (
          <video
            ref={videoRef}
            src={videoUrl}
            muted
            playsInline
            preload="metadata"
            onTimeUpdate={(e) => onTimeChange(Number(e.currentTarget.currentTime.toFixed(2)))}
            onEnded={() => setPlaying(false)}
            className="h-full w-full object-contain"
          />
        ) : !hasMask ? (
          <div className="flex h-full w-full flex-col items-center justify-center gap-2 p-6 text-center">
            <div className="flex h-12 w-12 items-center justify-center rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--accent)]">
              <ScanFace className="h-6 w-6" />
            </div>
            <div className="text-xs font-semibold text-[var(--text-primary)]">
              请先点击分析素材与镜头生成真实人物分割遮罩
            </div>
            <p className="max-w-sm text-[11px] leading-relaxed text-[var(--text-muted)]">
              上传源视频并执行「1. 分析遮罩与切点」后，将在此叠加展示后端 RMBG 真实提取的蓝色人物分割遮罩与镜头切点。
            </p>
          </div>
        ) : null}

        {hasMask && showMask && (
          <img
            src={overlayUrl}
            alt="后端 RMBG 真实人物分割蓝色遮罩"
            className="pointer-events-none absolute inset-0 h-full w-full object-contain transition-opacity"
            style={{ opacity: maskAlpha / 100 }}
          />
        )}

        {hasMask ? (
          <span className="pointer-events-none absolute left-3 top-3 rounded-md bg-[var(--accent)] px-2 py-0.5 font-mono text-[11px] font-medium text-[var(--accent-fg)]">
            RMBG 真实分割遮罩{maskConfidence > 0 ? ` · ${maskConfidence.toFixed(1)}%` : ''}
          </span>
        ) : videoUrl ? (
          <span className="pointer-events-none absolute left-3 top-3 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 text-[11px] text-[var(--text-secondary)]">
            请先点击分析素材与镜头生成真实人物分割遮罩
          </span>
        ) : null}
      </div>

      <div className="flex items-center gap-3">
        <button
          type="button"
          disabled={!videoUrl}
          onClick={togglePlay}
          className="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-[var(--accent)] text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-45"
          aria-label={playing ? '暂停预览' : '播放预览'}
        >
          {playing ? <Pause className="h-4 w-4" /> : <Play className="h-4 w-4" />}
        </button>
        <input
          type="range"
          min={0}
          max={Math.max(1, durationSec)}
          step={0.1}
          disabled={!videoUrl}
          value={Math.min(Math.max(1, durationSec), currentTime)}
          onChange={(e) => onTimeChange(Number(e.target.value))}
          aria-label="预览时间轴"
          className="h-1.5 flex-1 cursor-pointer accent-[var(--accent)] disabled:opacity-45"
        />
        <span className="font-mono text-xs text-[var(--text-secondary)]">
          {formatTimecode(currentTime)} / {formatTimecode(durationSec)}
        </span>
      </div>
    </div>
  );
};
