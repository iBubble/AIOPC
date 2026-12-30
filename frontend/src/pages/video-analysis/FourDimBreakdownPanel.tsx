import React from 'react';
import { Activity, AlertTriangle, Box, Cpu, Film, Volume2 } from 'lucide-react';
import { FourDimCurveSvg } from './FourDimCurveSvg';
import type { FourDimBreakdown } from './types';

interface FourDimBreakdownPanelProps {
  breakdown: FourDimBreakdown | null;
  onSelectPreview?: (url: string, mode: 'white_model' | 'depth') => void;
}

const ENGINE_LABELS: Record<string, string> = {
  srvor_whitemodel_onnx: ':29196 ONNX 粘土白模实测引擎',
  srvor_depth_onnx: ':29196 Depth-Anything-V2-Small ONNX',
  cpu_clay_normal_ao: 'CPU 降级 · 法线 + 双光源 AO 粘土白模',
  cpu_temporal_depth: 'CPU 降级 · 时序深度估计',
  qwen3_8_four_dim: 'Qwen3.8 四维结构拆解',
};

/**
 * 四维结构拆解总览面板：时序深度 MP4 / 粘土白模 MP4 (clay_white_model) / 运镜与动作曲线 / 声音与分镜拆解
 */
export const FourDimBreakdownPanel: React.FC<FourDimBreakdownPanelProps> = ({
  breakdown,
  onSelectPreview,
}) => {
  if (!breakdown) return null;

  const engineLabel = ENGINE_LABELS[breakdown.engine] || breakdown.engine;

  return (
    <div className="studio-card rounded-2xl p-5 space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--border-subtle)] pb-3">
        <div className="flex items-center gap-2">
          <Box className="h-4 w-4 text-[var(--accent)]" />
          <h3 className="text-sm font-semibold text-[var(--text-primary)]">四维结构拆解详情</h3>
        </div>
        <span
          className={`inline-flex items-center gap-1 rounded-full px-2.5 py-0.5 font-mono text-[10px] font-medium ${
            breakdown.degraded
              ? 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]'
              : 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]'
          }`}
        >
          <Cpu className="h-3 w-3" />
          <span>{engineLabel}</span>
        </span>
      </div>

      {breakdown.degraded && (
        <div className="flex items-start gap-2 rounded-xl border border-[var(--status-warn)] bg-[var(--status-warn-soft)] px-3 py-2 text-xs text-[var(--status-warn)]">
          <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" />
          <span>
            CPU 降级运行提示：{breakdown.degraded_reason || ':29196 ONNX 节点暂未命中，已无缝降级至纯 CPU media-worker 引擎完成提取。'}
          </span>
        </div>
      )}

      {/* 维度 1 & 2：时序深度 MP4 + 粘土白模 MP4 (clay_white_model) */}
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3 space-y-2">
          <div className="flex items-center justify-between text-xs">
            <span className="font-semibold text-[var(--text-primary)]">1. 时序深度 MP4 (depth)</span>
            {breakdown.depth_video_url && onSelectPreview && (
              <button
                type="button"
                onClick={() => onSelectPreview(breakdown.depth_video_url!, 'depth')}
                className="text-[11px] font-medium text-[var(--accent)] hover:underline"
              >
                载入上方分屏对比
              </button>
            )}
          </div>
          {breakdown.depth_video_url ? (
            <video src={breakdown.depth_video_url} controls muted playsInline className="aspect-video w-full rounded-lg bg-[var(--bg-input)] object-contain" />
          ) : (
            <div className="flex aspect-video items-center justify-center rounded-lg bg-[var(--bg-input)] text-[11px] text-[var(--text-muted)]">
              当前任务未包含时序深度视频流
            </div>
          )}
        </div>

        <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3 space-y-2">
          <div className="flex items-center justify-between text-xs">
            <span className="font-semibold text-[var(--text-primary)]">2. 粘土白模 MP4 (clay_white_model)</span>
            {breakdown.clay_white_model_url && onSelectPreview && (
              <button
                type="button"
                onClick={() => onSelectPreview(breakdown.clay_white_model_url!, 'white_model')}
                className="text-[11px] font-medium text-[var(--accent)] hover:underline"
              >
                载入上方分屏对比
              </button>
            )}
          </div>
          {breakdown.clay_white_model_url ? (
            <video src={breakdown.clay_white_model_url} controls muted playsInline className="aspect-video w-full rounded-lg bg-[var(--bg-input)] object-contain" />
          ) : (
            <div className="flex aspect-video items-center justify-center rounded-lg bg-[var(--bg-input)] text-[11px] text-[var(--text-muted)]">
              当前任务未包含粘土白模视频流
            </div>
          )}
        </div>
      </div>

      {/* 维度 3：运镜与动作曲线 */}
      <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5 space-y-2">
        <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
          <span className="inline-flex items-center gap-1.5 font-semibold text-[var(--text-primary)]">
            <Activity className="h-3.5 w-3.5 text-[var(--accent)]" />
            <span>3. 运镜与动作曲线</span>
          </span>
          {breakdown.camera_type && (
            <span className="rounded-md bg-[var(--bg-surface)] px-2 py-0.5 font-mono text-[10px] text-[var(--text-secondary)]">
              运镜：{breakdown.camera_type}
            </span>
          )}
        </div>
        {breakdown.camera_summary && (
          <p className="text-[11px] text-[var(--text-secondary)]">{breakdown.camera_summary}</p>
        )}
        <FourDimCurveSvg points={breakdown.curve_points} />
      </div>

      {/* 维度 4：声音与分镜拆解 */}
      <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5 space-y-2.5">
        <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
          <span className="inline-flex items-center gap-1.5 font-semibold text-[var(--text-primary)]">
            <Volume2 className="h-3.5 w-3.5 text-[var(--status-ok)]" />
            <span>4. 声音与分镜拆解（{breakdown.shots.length} 镜）</span>
          </span>
          {breakdown.audio_rhythm && (
            <span className="font-mono text-[10px] text-[var(--text-muted)]">{breakdown.audio_rhythm}</span>
          )}
        </div>
        {breakdown.asr_summary && (
          <div className="rounded-lg bg-[var(--bg-input)] px-3 py-2 text-[11px] text-[var(--text-secondary)]">
            <span className="font-semibold text-[var(--text-primary)]">声画/ASR 摘要：</span>
            {breakdown.asr_summary}
          </div>
        )}
        {breakdown.shots.length > 0 ? (
          <div className="space-y-1.5">
            {breakdown.shots.map((shot) => (
              <div key={shot.shot_no} className="flex flex-wrap items-start gap-2 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-3 py-2 text-[11px]">
                <span className="inline-flex items-center gap-1 font-mono font-semibold text-[var(--accent)]">
                  <Film className="h-3 w-3" />#{shot.shot_no} ({shot.start_sec.toFixed(1)}–{shot.end_sec.toFixed(1)}s)
                </span>
                {shot.shot_size && <span className="rounded bg-[var(--bg-elevated)] px-1.5 py-0.5 text-[10px]">{shot.shot_size}</span>}
                {shot.camera_movement && <span className="rounded bg-[var(--accent-soft)] px-1.5 py-0.5 text-[10px] text-[var(--accent)]">{shot.camera_movement}</span>}
                {shot.visual_desc && <span className="flex-1 text-[var(--text-primary)]">{shot.visual_desc}</span>}
                {shot.audio_cue && <span className="text-[var(--text-muted)]">音频：{shot.audio_cue}</span>}
              </div>
            ))}
          </div>
        ) : (
          <p className="text-[11px] text-[var(--text-muted)]">选择「四维联合拆解」或「声音与分镜拆解」后，将展示切点分镜与声画台账。</p>
        )}
      </div>
    </div>
  );
};
