import React, { useEffect, useState } from 'react';
import { Check, Loader2, Sliders, Sparkles } from 'lucide-react';
import { PointsCostBadge } from '@/components/common/PointsCostBadge';
import { api } from '@/lib/api';
import type { MediaAsset } from '@/types/api';
import { SourceVideoPicker } from './SourceVideoPicker';
import { ENHANCE_MODES, RESOLUTION_OPTIONS, type HdEnhanceMode, type HdResolution, type UpscaleSubmitPayload } from './types';

interface UpscaleFormProps {
  onSubmitted: () => void;
  reuseParams?: Record<string, unknown> | null;
}

/** 11 视频高清处理：超分任务参数配置与提交表单 */
export const UpscaleForm: React.FC<UpscaleFormProps> = ({ onSubmitted, reuseParams }) => {
  const [selectedAsset, setSelectedAsset] = useState<MediaAsset | null>(null);
  const [resolution, setResolution] = useState<HdResolution>('1080p');
  const [enhanceMode, setEnhanceMode] = useState<HdEnhanceMode>('lanczos_denoise');
  const [keepFps, setKeepFps] = useState(true);
  const [confirmUpscale, setConfirmUpscale] = useState(false);
  const [uploading, setUploading] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [feedback, setFeedback] = useState<{ kind: 'ok' | 'err'; text: string } | null>(null);

  useEffect(() => {
    if (!reuseParams) return;
    const res = String(reuseParams.target_resolution ?? '').toLowerCase();
    if (res === '720p' || res === '1080p' || res === '4k') setResolution(res);
    const mode = String(reuseParams.enhance_mode ?? '');
    if (mode === 'lanczos_denoise' || mode === 'keyframe_2k_sr') setEnhanceMode(mode);
    if (typeof reuseParams.keep_fps === 'boolean') setKeepFps(reuseParams.keep_fps);
  }, [reuseParams]);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!selectedAsset?.id) {
      setFeedback({ kind: 'err', text: '请先上传源视频或从素材库选择一个视频' });
      return;
    }
    if (!confirmUpscale) {
      setFeedback({ kind: 'err', text: '请先勾选同意目标放大分辨率与处理规格确认' });
      return;
    }
    setSubmitting(true);
    setFeedback(null);
    try {
      const payload: UpscaleSubmitPayload = {
        asset_id: selectedAsset.id,
        source_asset_id: selectedAsset.id,
        target_resolution: resolution,
        enhance_mode: enhanceMode,
        keyframe_enhance: enhanceMode === 'keyframe_2k_sr',
        keep_fps: keepFps,
        confirm_upscale: true,
        title: `${selectedAsset.filename || '视频'} · ${resolution.toUpperCase()} 超分`,
      };
      await api.post('/api/v1/video-hd/upscale', payload);
      setSelectedAsset(null);
      setResolution('1080p');
      setEnhanceMode('lanczos_denoise');
      setKeepFps(true);
      setConfirmUpscale(false);
      setFeedback({ kind: 'ok', text: '任务已入列！完成后将进入待验收态，确认无水印后解锁正式下载，参数已重置。' });
      onSubmitted();
    } catch (err) {
      setFeedback({ kind: 'err', text: err instanceof Error ? err.message : '提交高清任务失败' });
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={handleSubmit} className="studio-card rounded-2xl p-5 space-y-4">
      <div className="flex items-center gap-2">
        <Sliders className="h-4 w-4 text-[var(--accent)]" />
        <h2 className="text-sm font-semibold text-[var(--text-primary)]">超分增强参数配置</h2>
      </div>

      <SourceVideoPicker selectedAsset={selectedAsset} onSelect={setSelectedAsset} onUploadingChange={setUploading} onNotify={setFeedback} />

      <div className="space-y-1.5">
        <label className="text-xs font-medium text-[var(--text-secondary)]">目标分辨率档位</label>
        <div className="grid grid-cols-3 gap-2">
          {RESOLUTION_OPTIONS.map((opt) => (
            <button
              key={opt.id}
              type="button"
              onClick={() => setResolution(opt.id)}
              className={`rounded-xl border p-2.5 text-left transition-colors ${
                resolution === opt.id ? 'border-[var(--accent-border)] bg-[var(--accent-soft)]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] hover:border-[var(--border-strong)]'
              }`}
            >
              <div className="text-sm font-semibold text-[var(--text-primary)]">{opt.label}</div>
              <div className="font-mono text-[10px] text-[var(--text-muted)]">{opt.spec}</div>
              <div className="mt-0.5 text-[11px] text-[var(--text-secondary)]">{opt.hint}</div>
            </button>
          ))}
        </div>
      </div>

      <div className="space-y-1.5">
        <label className="text-xs font-medium text-[var(--text-secondary)]">增强模式</label>
        {ENHANCE_MODES.map((m) => (
          <button
            key={m.id}
            type="button"
            onClick={() => setEnhanceMode(m.id)}
            className={`w-full rounded-xl border p-3 text-left transition-colors ${
              enhanceMode === m.id ? 'border-[var(--accent-border)] bg-[var(--accent-soft)]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] hover:border-[var(--border-strong)]'
            }`}
          >
            <div className="flex items-center justify-between text-xs font-semibold text-[var(--text-primary)]">
              <span>{m.label}</span>
              {enhanceMode === m.id && <Check className="h-3.5 w-3.5 text-[var(--accent)]" />}
            </div>
            <p className="mt-0.5 text-[11px] text-[var(--text-secondary)]">{m.desc}</p>
          </button>
        ))}
      </div>

      <label className="flex cursor-pointer items-center justify-between rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-2.5">
        <div>
          <div className="text-xs font-medium text-[var(--text-primary)]">保持原片帧率（FPS Lock）</div>
          <div className="text-[11px] text-[var(--text-muted)]">严格对齐原视频音画节奏，避免补帧伪影</div>
        </div>
        <input type="checkbox" checked={keepFps} onChange={(e) => setKeepFps(e.target.checked)} className="h-4 w-4 accent-[var(--accent)]" />
      </label>

      <label className="flex cursor-pointer items-start gap-2.5 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3.5 py-2.5">
        <input
          type="checkbox"
          checked={confirmUpscale}
          onChange={(e) => {
            setConfirmUpscale(e.target.checked);
            if (e.target.checked) setFeedback(null);
          }}
          className="mt-0.5 h-4 w-4 shrink-0 accent-[var(--accent)]"
        />
        <span className="text-xs leading-relaxed text-[var(--text-primary)]">
          我已确认目标放大分辨率（<strong className="font-mono text-[var(--accent)]">{resolution.toUpperCase()}</strong>）与处理规格（FFmpeg 4.2.4 多档超分降噪{enhanceMode === 'keyframe_2k_sr' ? ' + qwen2511-upscale-2k 关键帧精修' : ''}，完成后需经无水印预览确认方可解锁下载入库）
        </span>
      </label>

      {feedback && (
        <div className="rounded-lg px-3 py-2 text-xs font-medium" style={{ backgroundColor: feedback.kind === 'ok' ? 'var(--status-ok-soft)' : 'var(--status-err-soft)', color: feedback.kind === 'ok' ? 'var(--status-ok)' : 'var(--status-err)' }}>
          {feedback.text}
        </div>
      )}

      <button type="submit" disabled={submitting || uploading || !selectedAsset || !confirmUpscale} className="flex w-full items-center justify-center gap-2 rounded-xl bg-[var(--accent)] px-4 py-2.5 text-sm font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
        {submitting ? <Loader2 className="h-4 w-4 animate-spin" /> : <Sparkles className="h-4 w-4" />}
        <span>{submitting ? '正在提交超分任务...' : '启动视频高清处理'}</span>
        <PointsCostBadge pricingKey="upscale" variant="on-accent" />
      </button>
    </form>
  );
};
