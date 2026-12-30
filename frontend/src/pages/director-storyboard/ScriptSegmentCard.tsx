import React from 'react';
import { CheckCircle2, Clapperboard, Film, ImagePlus, Loader2, Music, PaintBucket, ShieldAlert, Sparkles } from 'lucide-react';
import { appendTokenIfApiAsset } from '@/pages/asset-lib/downloadUtils';
import { CopyActionButton, ShotTimelineTable } from './DirectorUiBits';
import type { DirectorSegment, DirectorSegmentValidation, SegmentKeyframeState } from './types';

interface ScriptSegmentCardProps {
  seg: DirectorSegment;
  idx: number;
  segReport?: DirectorSegmentValidation;
  keyframe?: SegmentKeyframeState;
  onGenerateKeyframe: (segKey: string, prompt: string) => void;
  onOpenMaskRepair: (segKey: string, kf: SegmentKeyframeState) => void;
}

export const ScriptSegmentCard: React.FC<ScriptSegmentCardProps> = ({
  seg,
  idx,
  segReport,
  keyframe,
  onGenerateKeyframe,
  onOpenMaskRepair,
}) => {
  const segKey = seg.id || `seg-${seg.index ?? idx + 1}`;
  const segNo = seg.id || `SEG-${String(seg.index ?? idx + 1).padStart(2, '0')}`;
  const dur = Number(seg.duration_s ?? seg.duration ?? 8);
  const entry = seg.entry_state || seg.entryState || seg.start_state || '';
  const exit = seg.exit_state || seg.exitState || seg.end_state || '';
  const kfPrompt = seg.hero_frame_prompt || seg.keyframePrompt || seg.prompt_en || seg.prompt_zh || '';
  const h3Prompt = seg.video_prompt || seg.videoPrompt || seg.prompt_en || '';
  const negText = (seg.negative_constraints?.length ? seg.negative_constraints.join('，') : seg.negativePrompt) || '';
  const audioText = seg.audio_edit || seg.audioEdit || seg.audio_bgm || '';

  return (
    <div className="studio-card space-y-3 rounded-2xl p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-1.5">
          <span className="inline-flex items-center gap-1 rounded-lg bg-[var(--accent-soft)] px-2.5 py-1 font-mono text-xs font-semibold text-[var(--accent)]">
            <Clapperboard className="h-3.5 w-3.5" />
            {segNo}
          </span>
          {(seg.time_range || seg.editRange) && (
            <span className="font-mono text-xs text-[var(--text-muted)]">{seg.time_range || seg.editRange}</span>
          )}
          <span className="rounded-md bg-[var(--status-ok-soft)] px-2 py-0.5 font-mono text-[11px] font-medium text-[var(--status-ok)]">
            {dur}s ≤10s
          </span>
          {segReport && (
            <span
              className={`inline-flex items-center gap-1 rounded-md px-2 py-0.5 font-mono text-[11px] font-medium ${
                segReport.timeline_valid
                  ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]'
                  : 'bg-[var(--status-err-soft)] text-[var(--status-err)]'
              }`}
            >
              {segReport.timeline_valid ? <CheckCircle2 className="h-3 w-3" /> : <ShieldAlert className="h-3 w-3" />}
              {segReport.timeline_valid
                ? segReport.offset_corrected
                  ? '0.000 覆盖 (偏移已归零)'
                  : '0.000 覆盖 ✓'
                : '时间轴异常'}
            </span>
          )}
          {segReport && (
            <span
              className={`rounded-md px-2 py-0.5 font-mono text-[11px] font-medium ${
                segReport.h3_valid
                  ? 'bg-[var(--accent-soft)] text-[var(--accent)]'
                  : 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]'
              }`}
            >
              {segReport.h3_valid ? (segReport.h3_repaired ? 'H3 已自修 ✓' : 'H3 合规 ✓') : 'H3 待核'}
            </span>
          )}
          {seg.shot_size && (
            <span className="rounded-md bg-[var(--bg-elevated)] px-2 py-0.5 text-[11px] text-[var(--text-secondary)]">
              {seg.shot_size}
            </span>
          )}
          {seg.camera_movement && (
            <span className="inline-flex items-center gap-1 rounded-md bg-[var(--bg-elevated)] px-2 py-0.5 text-[11px] text-[var(--text-secondary)]">
              <Film className="h-3 w-3" />
              {seg.camera_movement}
            </span>
          )}
        </div>
        <div className="flex flex-wrap items-center gap-1.5">
          <button
            type="button"
            disabled={Boolean(keyframe?.generating) || !kfPrompt}
            onClick={() => onGenerateKeyframe(segKey, kfPrompt)}
            className="inline-flex items-center gap-1 rounded-lg bg-[var(--accent)] px-2.5 py-1 text-[11px] font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
          >
            {keyframe?.generating ? <Loader2 className="h-3 w-3 animate-spin" /> : <ImagePlus className="h-3 w-3" />}
            <span>{keyframe?.generating ? 'Z-Image 生成中...' : keyframe?.imageUrl ? '重新生成首帧' : '一键 Z-Image 生成首帧'}</span>
          </button>
          <CopyActionButton value={h3Prompt || seg.prompt_zh || ''} label="复制 H3 提示词" />
        </div>
      </div>

      {(seg.purpose || seg.action) && (
        <p className="text-xs leading-relaxed text-[var(--text-primary)]">{seg.purpose || seg.action}</p>
      )}
      {(entry || exit) && (
        <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
          {entry && (
            <div className="rounded-xl bg-[var(--bg-elevated)] p-2.5 text-xs text-[var(--text-secondary)]">
              <strong className="text-[var(--text-primary)]">入口状态：</strong>
              {entry}
            </div>
          )}
          {exit && (
            <div className="rounded-xl bg-[var(--bg-elevated)] p-2.5 text-xs text-[var(--text-secondary)]">
              <strong className="text-[var(--text-primary)]">出口状态：</strong>
              {exit}
            </div>
          )}
        </div>
      )}

      <ShotTimelineTable shots={seg.shots} />

      {kfPrompt && (
        <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3 text-xs">
          <div className="mb-1 flex items-center justify-between gap-2">
            <span className="inline-flex items-center gap-1 font-semibold text-[var(--accent)]">
              <Sparkles className="h-3 w-3" /> 关键帧 / 英雄帧提示词
            </span>
            <CopyActionButton value={kfPrompt} label="复制关键帧" />
          </div>
          <p className="font-mono text-[11px] leading-relaxed text-[var(--text-secondary)]">{kfPrompt}</p>
        </div>
      )}

      {keyframe?.error && (
        <div className="rounded-xl bg-[var(--status-err-soft)] px-3 py-2 text-xs text-[var(--status-err)]">
          首帧生成失败：{keyframe.error}
        </div>
      )}

      {keyframe?.imageUrl && (
        <div className="flex flex-wrap items-center gap-3 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] p-3">
          <img
            src={appendTokenIfApiAsset(keyframe.imageUrl)}
            alt={`${segNo} 首帧`}
            className="h-24 w-24 rounded-lg border border-[var(--border-subtle)] object-cover bg-[var(--bg-input)]"
          />
          <div className="min-w-0 flex-1 space-y-1.5 text-xs">
            <div className="flex flex-wrap items-center gap-2">
              <span className="font-semibold text-[var(--text-primary)]">Z-Image-Turbo 首帧已就绪</span>
              {keyframe.review && (
                <span
                  className={`rounded px-2 py-0.5 font-mono text-[10px] font-semibold ${
                    keyframe.review.decision === 'pass'
                      ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]'
                      : keyframe.review.decision === 'fail'
                        ? 'bg-[var(--status-err-soft)] text-[var(--status-err)]'
                        : 'bg-[var(--status-warn-soft)] text-[var(--status-warn)]'
                  }`}
                >
                  AI 复审：{keyframe.review.decision.toUpperCase()}
                </span>
              )}
            </div>
            {keyframe.review?.reason && (
              <p className="line-clamp-2 text-[11px] text-[var(--text-secondary)]">{keyframe.review.reason}</p>
            )}
            <button
              type="button"
              onClick={() => onOpenMaskRepair(segKey, keyframe)}
              className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--accent-border)] bg-[var(--bg-surface)] px-3 py-1.5 text-xs font-medium text-[var(--accent)] hover:bg-[var(--bg-hover)]"
            >
              <PaintBucket className="h-3.5 w-3.5" />
              <span>局部涂抹修图 / AI 解剖复审</span>
            </button>
          </div>
        </div>
      )}

      <div className="space-y-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)] p-3 text-xs">
        {seg.prompt_zh && (
          <div className="text-[var(--text-primary)]">
            <span className="mr-1.5 font-mono text-[10px] text-[var(--accent)]">ZH</span>
            {seg.prompt_zh}
          </div>
        )}
        {h3Prompt && (
          <pre className="whitespace-pre-wrap font-mono text-[11px] leading-relaxed text-[var(--text-secondary)]">
            <span className="mr-1.5 text-[10px] text-[var(--status-ok)]">H3</span>
            {h3Prompt}
          </pre>
        )}
      </div>

      {(negText || audioText || seg.dialogue || seg.retry_instruction) && (
        <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
          {negText && (
            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--status-err-soft)] p-2.5 text-xs text-[var(--status-err)]">
              <strong>独立负面约束：</strong>
              {negText}
            </div>
          )}
          {(audioText || seg.dialogue || seg.retry_instruction) && (
            <div className="rounded-xl bg-[var(--bg-elevated)] p-2.5 text-xs text-[var(--text-secondary)]">
              <div className="flex items-center gap-1 font-semibold text-[var(--text-primary)]">
                <Music className="h-3 w-3 text-[var(--accent)]" /> 声音 / 对白 / 重试建议
              </div>
              {seg.dialogue && <p className="mt-1">对白：{seg.dialogue}</p>}
              {audioText && <p className="mt-1">{audioText}</p>}
              {seg.retry_instruction && <p className="mt-1 text-[11px] text-[var(--text-muted)]">{seg.retry_instruction}</p>}
            </div>
          )}
        </div>
      )}
    </div>
  );
};
