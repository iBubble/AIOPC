import React from 'react';
import { Cpu, Lock, ShieldCheck, Sparkles } from 'lucide-react';

interface HdPipelineSpecBarProps {
  pendingCount: number;
  onOpenReview: () => void;
}

/**
 * 11 视频高清处理：FFmpeg 4.2.4 多档超分 + 可选 qwen2511-upscale-2k + 双步无水印门禁说明条
 */
export const HdPipelineSpecBar: React.FC<HdPipelineSpecBarProps> = ({
  pendingCount,
  onOpenReview,
}) => (
  <div className="studio-card rounded-2xl p-4 space-y-3">
    <div className="flex flex-wrap items-center justify-between gap-2">
      <div className="flex flex-wrap items-center gap-2">
        <span className="inline-flex items-center gap-1.5 rounded-full bg-[var(--accent-soft)] px-2.5 py-0.5 font-mono text-[11px] font-semibold text-[var(--accent)]">
          <Cpu className="h-3.5 w-3.5" />
          <span>720P / 1080P / 4K · FFmpeg 4.2.4 多档超分降噪</span>
        </span>
        <span className="inline-flex items-center gap-1 rounded-full bg-[var(--status-ok-soft)] px-2.5 py-0.5 font-mono text-[11px] font-medium text-[var(--status-ok)]">
          <Sparkles className="h-3 w-3" />
          <span>可选 qwen2511-upscale-2k 关键帧精修</span>
        </span>
      </div>

      {pendingCount > 0 && (
        <button
          type="button"
          onClick={onOpenReview}
          className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--status-warn-soft)] px-3 py-1 text-xs font-semibold text-[var(--status-warn)] hover:opacity-90"
        >
          <ShieldCheck className="h-3.5 w-3.5" />
          <span>{pendingCount} 项待无水印确认解锁</span>
        </button>
      )}
    </div>

    <div className="grid grid-cols-1 gap-2.5 text-[11px] md:grid-cols-2">
      <div className="flex items-start gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
        <span className="mt-0.5 inline-flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-[var(--accent)] font-mono text-[10px] font-bold text-[var(--accent-fg)]">
          1
        </span>
        <div>
          <div className="font-semibold text-[var(--text-primary)]">
            步骤 1：多档超分降噪与关键帧精修（待验收锁定态）
          </div>
          <p className="mt-0.5 leading-relaxed text-[var(--text-secondary)]">
            media-worker 通过 FFmpeg 4.2.4 执行 Lanczos 重采样 + hqdn3d 时序降噪 + unsharp 锐化（可选 NPU 5 qwen2511-upscale-2k 关键帧精修），生成预览后停留在 <code className="font-mono">pending_review</code> 锁定下载。
          </p>
        </div>
      </div>

      <div className="flex items-start gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
        <span className="mt-0.5 inline-flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-[var(--status-ok)] font-mono text-[10px] font-bold text-[var(--accent-fg)]">
          2
        </span>
        <div>
          <div className="flex items-center gap-1 font-semibold text-[var(--text-primary)]">
            <Lock className="h-3 w-3 text-[var(--status-warn)]" />
            <span>步骤 2：无水印预览确认 → 解锁下载与入库双步门禁</span>
          </div>
          <p className="mt-0.5 leading-relaxed text-[var(--text-secondary)]">
            在「无水印验收」双屏/卷帘回放确认无水印后，勾选声明并确认，方可解锁正式无水印 MP4 下载并转正归档至「素材库 · 视频高清处理」。
          </p>
        </div>
      </div>
    </div>
  </div>
);
