import React, { useEffect, useState } from 'react';
import { BookmarkPlus, Loader2, X } from 'lucide-react';
import { api } from '@/lib/api';
import { useEscapeKey } from '@/lib/useEscapeKey';
import type { CommonAssetsState, DirectorAdvancedParams, DirectorEnhancements, DirectorMode, DirectorSegment, DirectorWorkflowId } from './types';

interface SaveDirectorPackModalProps {
  open: boolean;
  defaultName: string;
  mode: DirectorMode;
  workflowId: DirectorWorkflowId;
  aspectRatio: string;
  enhancements: DirectorEnhancements;
  advanced: DirectorAdvancedParams;
  assets: CommonAssetsState;
  segments: DirectorSegment[];
  onClose: () => void;
  onSaved: (name: string) => void;
}

/** 「保存为导演包」弹窗：调用 POST /api/v1/prompt-library/packs，完整保存公共提示词、公共/分段资产及高级参数 */
export const SaveDirectorPackModal: React.FC<SaveDirectorPackModalProps> = ({
  open,
  defaultName,
  mode,
  workflowId,
  aspectRatio,
  enhancements,
  advanced,
  assets,
  segments,
  onClose,
  onSaved,
}) => {
  const [name, setName] = useState(defaultName);
  const [description, setDescription] = useState('');
  const [saving, setSaving] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  useEffect(() => {
    if (open) {
      setName(defaultName);
      setErrorMsg(null);
    }
  }, [open, defaultName]);

  useEscapeKey(open, onClose);

  if (!open) return null;

  const trimmed = name.trim();
  const tooLong = trimmed.length > 120;

  const handleSave = async () => {
    if (!trimmed || tooLong) return;
    setSaving(true);
    setErrorMsg(null);
    try {
      // 汇聚公共多模态资产与各分段参考图，便于 ZIP 跨机迁移完整打包
      const commonAssetRefs = [
        ...assets.images.filter((a) => a.assetId).map((a) => ({ kind: 'image', asset_id: a.assetId, name: a.name, scope: 'common' })),
        ...assets.videos.filter((a) => a.assetId).map((a) => ({ kind: 'video', asset_id: a.assetId, name: a.name, scope: 'common' })),
        ...assets.audios.filter((a) => a.assetId).map((a) => ({ kind: 'audio', asset_id: a.assetId, name: a.name, scope: 'common' })),
      ];
      const segAssetRefs = segments.flatMap((s, idx) =>
        (s.referenceAssets ?? [])
          .filter((r) => Boolean(r.assetId))
          .map((r) => ({ kind: 'image', asset_id: r.assetId, name: r.name, scope: 'segment', segment_index: idx + 1 })),
      );
      await api.post('/api/v1/prompt-library/packs', {
        name: trimmed,
        description: description.trim(),
        workflow_id: workflowId,
        common_params: {
          mode,
          aspect_ratio: aspectRatio,
          common_enabled: assets.enabled,
          common_prompt: assets.commonPrompt.trim(),
          negative_prompt: assets.negativePrompt.trim(),
          image_asset_ids: assets.images.map((a) => a.assetId).filter(Boolean),
          video_asset_ids: assets.videos.map((a) => a.assetId).filter(Boolean),
          audio_asset_ids: assets.audios.map((a) => a.assetId).filter(Boolean),
          enhancements,
          tail_clip_inertia: Boolean(enhancements.tailClipInertia),
          advanced,
          short_edge: advanced.shortEdge,
          fps: advanced.fps,
          cfg: advanced.cfg,
          steps: advanced.steps,
          num_inference_steps: advanced.steps,
          sampler_mode: advanced.samplerMode,
          scheduler: advanced.scheduler,
          flow_shift: advanced.flowShift,
          audio_flow_shift: advanced.audioFlowShift,
          sound_mode: advanced.soundMode,
          anti_liquify: advanced.antiLiquify,
          context_frames: advanced.contextFrames,
          reference_fit_mode: advanced.referenceFitMode,
          seed: advanced.seed,
        },
        segments: segments.map((s, idx) => {
          const refIds = (s.referenceAssets ?? []).map((r) => r.assetId).filter(Boolean);
          return {
            index: idx + 1,
            enabled: s.enabled,
            duration_sec: s.durationSec,
            duration_s: s.durationSec,
            shot_size: s.shotSize,
            camera_movement: s.cameraMovement,
            prompt: s.prompt,
            negative_prompt: s.negativePrompt?.trim() || undefined,
            chain_last_frame: s.chainLastFrame,
            reference_asset_ids: refIds,
            reference_assets: (s.referenceAssets ?? [])
              .filter((r) => Boolean(r.assetId))
              .map((r) => ({ asset_id: r.assetId, name: r.name })),
          };
        }),
        asset_refs: [...commonAssetRefs, ...segAssetRefs],
      });
      onSaved(trimmed);
      onClose();
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '保存导演包失败');
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] p-4 backdrop-blur-sm" onClick={onClose}>
      <div
        className="w-full max-w-md rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-5 shadow-[var(--shadow-popover)]"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="mb-4 flex items-center justify-between">
          <div className="flex items-center gap-2">
            <BookmarkPlus className="h-4 w-4 text-[var(--accent)]" />
            <h3 className="text-sm font-semibold text-[var(--text-primary)]">保存当前方案为导演包</h3>
          </div>
          <button type="button" onClick={onClose} className="rounded-lg p-1 text-[var(--text-muted)] hover:text-[var(--text-primary)]">
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="space-y-3">
          <label className="block space-y-1 text-xs">
            <div className="flex items-center justify-between">
              <span className="font-medium text-[var(--text-secondary)]">导演包名称 *</span>
              <span className={`font-mono text-[10px] ${tooLong ? 'text-[var(--status-err)]' : 'text-[var(--text-muted)]'}`}>
                {trimmed.length}/120
              </span>
            </div>
            <input
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="例如：国风茶饮 30s 三段式导演包"
              className="studio-input w-full rounded-xl px-3 py-2 text-xs"
            />
          </label>
          <label className="block space-y-1 text-xs">
            <span className="font-medium text-[var(--text-secondary)]">复用说明（可选）</span>
            <textarea
              rows={3}
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              placeholder="记录机位节奏、适用场景与参考素材注意事项，可在提示词库跨机导出 ZIP..."
              className="studio-input w-full rounded-xl px-3 py-2 text-xs"
            />
          </label>
          {errorMsg && <p className="text-xs text-[var(--status-err)]">{errorMsg}</p>}
        </div>

        <div className="mt-5 flex justify-end gap-2">
          <button
            type="button"
            onClick={onClose}
            className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-2 text-xs font-medium text-[var(--text-secondary)]"
          >
            取消
          </button>
          <button
            type="button"
            disabled={saving || !trimmed || tooLong}
            onClick={() => void handleSave()}
            className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-semibold text-[var(--accent-fg)] disabled:opacity-45"
          >
            {saving && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
            <span>保存至导演包库</span>
          </button>
        </div>
      </div>
    </div>
  );
};
