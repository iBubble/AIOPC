import React, { useEffect, useRef, useState } from 'react';
import { Eye, EyeOff, Pause, Play, Sparkles } from 'lucide-react';
import { formatTimecode } from './types';

interface MaskCanvasPlayerProps {
  videoUrl?: string;
  durationSec: number;
  currentTime: number;
  maskConfidence: number;
  onTimeChange: (sec: number) => void;
}

/**
 * 核心交互组件：HTML5 <video> + 叠层 <canvas> 半透明蓝色人物分割遮罩轮廓与显隐/透明度控制
 */
export const MaskCanvasPlayer: React.FC<MaskCanvasPlayerProps> = ({
  videoUrl,
  durationSec,
  currentTime,
  maskConfidence,
  onTimeChange,
}) => {
  const videoRef = useRef<HTMLVideoElement | null>(null);
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const [showMask, setShowMask] = useState(true);
  const [maskAlpha, setMaskAlpha] = useState(48);
  const [playing, setPlaying] = useState(false);

  // 外部切点跳转时同步 HTML5 video 当前时间
  useEffect(() => {
    const v = videoRef.current;
    if (v && Math.abs(v.currentTime - currentTime) > 0.25) {
      v.currentTime = currentTime;
    }
  }, [currentTime]);

  // 无真实视频源时用计时器推进演练预览帧时间
  useEffect(() => {
    if (!playing || videoUrl) return;
    const timer = window.setInterval(() => {
      onTimeChange(currentTime + 0.1 >= durationSec ? 0 : Number((currentTime + 0.1).toFixed(2)));
    }, 100);
    return () => window.clearInterval(timer);
  }, [playing, videoUrl, currentTime, durationSec, onTimeChange]);

  // 绘制叠层 Canvas（无视频时绘制清晰交互预览帧 + 半透明蓝色人物分割遮罩轮廓）
  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    const ctx = canvas.getContext('2d');
    if (!ctx) return;

    const w = canvas.width;
    const h = canvas.height;
    ctx.clearRect(0, 0, w, h);

    const styles = getComputedStyle(document.documentElement);
    const bgCanvas = styles.getPropertyValue('--bg-input').trim();
    const borderCol = styles.getPropertyValue('--border-strong').trim();
    const mutedCol = styles.getPropertyValue('--text-muted').trim();
    const accentFg = styles.getPropertyValue('--accent-fg').trim();

    if (!videoUrl) {
      ctx.fillStyle = bgCanvas;
      ctx.fillRect(0, 0, w, h);
      ctx.strokeStyle = borderCol;
      ctx.lineWidth = 1;
      for (let x = 80; x < w; x += 80) {
        ctx.beginPath();
        ctx.moveTo(x, 0);
        ctx.lineTo(x, h);
        ctx.stroke();
      }
      for (let y = 60; y < h; y += 60) {
        ctx.beginPath();
        ctx.moveTo(0, y);
        ctx.lineTo(w, y);
        ctx.stroke();
      }
      ctx.fillStyle = mutedCol;
      ctx.font = '12px monospace';
      ctx.fillText(`INTERACTIVE MASK MONITOR · TC ${formatTimecode(currentTime)}`, 16, 26);
    }

    if (!showMask) return;

    const sway = Math.sin(currentTime * 1.4) * 18;
    const cx = w * 0.5 + sway;
    const alpha = Math.max(0.05, Math.min(0.9, maskAlpha / 100));

    // 半透明蓝色人物分割遮罩路径（头 + 颈肩 + 躯干 + 双臂轮廓）
    ctx.save();
    ctx.beginPath();
    ctx.arc(cx, h * 0.25, 34, 0, Math.PI * 2);
    ctx.moveTo(cx - 28, h * 0.36);
    ctx.bezierCurveTo(cx - 72, h * 0.42, cx - 82, h * 0.72, cx - 64, h * 0.94);
    ctx.lineTo(cx + 66, h * 0.94);
    ctx.bezierCurveTo(cx + 84, h * 0.70, cx + 74, h * 0.42, cx + 28, h * 0.36);
    ctx.closePath();

    ctx.fillStyle = `rgba(59, 130, 246, ${alpha})`;
    ctx.fill();
    ctx.lineWidth = 2.5;
    ctx.strokeStyle = `rgba(96, 165, 250, ${Math.min(1, alpha + 0.35)})`;
    ctx.stroke();

    // 人物锚点与置信度标签
    ctx.fillStyle = 'rgba(37, 99, 235, 0.9)';
    ctx.fillRect(cx - 64, h * 0.11, 134, 22);
    ctx.fillStyle = accentFg;
    ctx.font = 'bold 11px monospace';
    ctx.fillText(`SUBJECT #1 · ${maskConfidence.toFixed(1)}%`, cx - 56, h * 0.11 + 15);
    ctx.restore();
  }, [videoUrl, currentTime, showMask, maskAlpha, maskConfidence]);

  const togglePlay = () => {
    const v = videoRef.current;
    if (videoUrl && v) {
      if (v.paused) {
        void v.play();
        setPlaying(true);
      } else {
        v.pause();
        setPlaying(false);
      }
    } else {
      setPlaying((p) => !p);
    }
  };

  return (
    <div className="studio-card rounded-2xl p-4 space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2 text-xs font-semibold text-[var(--text-primary)]">
          <Sparkles className="h-4 w-4 text-[var(--accent)]" />
          <span>人物分割遮罩叠加监视器（SAM 2 Mask）</span>
        </div>
        <div className="flex flex-wrap items-center gap-3">
          <button
            type="button"
            onClick={() => setShowMask((s) => !s)}
            className={`inline-flex items-center gap-1 rounded-lg border px-2.5 py-1 text-[11px] font-medium transition-colors ${
              showMask
                ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]'
                : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-muted)]'
            }`}
          >
            {showMask ? <Eye className="h-3.5 w-3.5" /> : <EyeOff className="h-3.5 w-3.5" />}
            <span>{showMask ? '蓝遮罩已显示' : '遮罩已隐藏'}</span>
          </button>
          <label className="flex items-center gap-2 text-[11px] text-[var(--text-secondary)]">
            <span>透明度</span>
            <input
              type="range"
              min={10}
              max={90}
              value={maskAlpha}
              disabled={!showMask}
              onChange={(e) => setMaskAlpha(Number(e.target.value))}
              className="h-1.5 w-20 cursor-pointer accent-[var(--accent)]"
            />
            <span className="w-8 font-mono text-[var(--text-muted)]">{maskAlpha}%</span>
          </label>
        </div>
      </div>

      <div className="relative aspect-video w-full overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)]">
        {videoUrl && (
          <video
            ref={videoRef}
            src={videoUrl}
            muted
            playsInline
            onTimeUpdate={(e) => onTimeChange(Number(e.currentTarget.currentTime.toFixed(2)))}
            onEnded={() => setPlaying(false)}
            className="h-full w-full object-contain"
          />
        )}
        <canvas
          ref={canvasRef}
          width={640}
          height={360}
          className="pointer-events-none absolute inset-0 h-full w-full"
        />
      </div>

      <div className="flex items-center gap-3">
        <button
          type="button"
          onClick={togglePlay}
          className="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-[var(--accent)] text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
          aria-label={playing ? '暂停预览' : '播放预览'}
        >
          {playing ? <Pause className="h-4 w-4" /> : <Play className="h-4 w-4" />}
        </button>
        <input
          type="range"
          min={0}
          max={Math.max(1, durationSec)}
          step={0.1}
          value={Math.min(durationSec, currentTime)}
          onChange={(e) => onTimeChange(Number(e.target.value))}
          aria-label="预览时间轴"
          className="h-1.5 flex-1 cursor-pointer accent-[var(--accent)]"
        />
        <span className="font-mono text-xs text-[var(--text-secondary)]">
          {formatTimecode(currentTime)} / {formatTimecode(durationSec)}
        </span>
      </div>
    </div>
  );
};
