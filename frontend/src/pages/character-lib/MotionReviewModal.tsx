import React, { useEffect, useState } from 'react';
import { CheckCircle2, Loader2, ShieldCheck, X } from 'lucide-react';
import { api, getAuthToken } from '@/lib/api';
import { useEscapeKey } from '@/lib/useEscapeKey';
import type { MotionTemplateItem } from './types';

interface MotionReviewModalProps {
  template: MotionTemplateItem | null;
  onClose: () => void;
  onApproved: (id: string) => void;
}

/** 白模人工验收弹窗：核对轮廓/肢体连贯/无闪烁并保存关联原片与原声 */
export const MotionReviewModal: React.FC<MotionReviewModalProps> = ({ template, onClose, onApproved }) => {
  const [contourOk, setContourOk] = useState(false);
  const [limbOk, setLimbOk] = useState(false);
  const [noFlicker, setNoFlicker] = useState(false);
  const [keepSourceMedia, setKeepSourceMedia] = useState(true);
  const [note, setNote] = useState('');
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    setContourOk(false);
    setLimbOk(false);
    setNoFlicker(false);
    setKeepSourceMedia(true);
    setNote('');
    setError(null);
  }, [template?.id]);

  useEscapeKey(Boolean(template), onClose);

  if (!template) return null;

  const allChecked = contourOk && limbOk && noFlicker;
  const token = getAuthToken();
  const rawPreview = (template.preview_url ?? '').trim();
  const normalizedPreview = rawPreview
    ? /^(https?:\/\/|data:|blob:|\/)/i.test(rawPreview)
      ? rawPreview
      : `/${rawPreview}`
    : '';
  const previewSrc =
    normalizedPreview ||
    (template.output_asset_id
      ? `/api/v1/assets/${encodeURIComponent(template.output_asset_id)}/download${token ? `?token=${encodeURIComponent(token)}` : ''}`
      : '');

  const handleApprove = async () => {
    if (!allChecked || saving) return;
    setSaving(true);
    setError(null);
    try {
      await api.post(`/api/v1/motion-templates/${encodeURIComponent(template.id)}/approve`, {
        approved: true,
        source_video_asset_id: keepSourceMedia ? template.source_video_asset_id : undefined,
        source_audio_asset_id: keepSourceMedia ? template.source_audio_asset_id : undefined,
        checklist: {
          motion_accuracy: contourOk,
          limb_integrity: limbOk,
          seam_quality: noFlicker,
        },
        note: note.trim(),
      });
      onApproved(template.id);
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : '验收保存失败');
    } finally {
      setSaving(false);
    }
  };

  const checks: [boolean, (v: boolean) => void, string][] = [
    [contourOk, setContourOk, '动作轮廓边缘清晰，人物与背景分离完整无残留'],
    [limbOk, setLimbOk, '头颈与四肢关节运动连贯，无断节、错位或穿透异常'],
    [noFlicker, setNoFlicker, '全段回放稳定无闪烁、跳帧或深度图抖动'],
  ];

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] p-4" onClick={onClose}>
      <div onClick={(e) => e.stopPropagation()} className="studio-card w-full max-w-2xl rounded-2xl p-5 space-y-4" style={{ boxShadow: 'var(--shadow-popover)' }}>
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-2">
            <ShieldCheck className="h-4 w-4 text-[var(--status-warn)]" />
            <h3 className="text-sm font-semibold text-[var(--text-primary)]">白模人工验收 · {template.name}</h3>
          </div>
          <button type="button" onClick={onClose} className="text-[var(--text-muted)] hover:text-[var(--text-primary)]"><X className="h-4 w-4" /></button>
        </div>

        <div className="aspect-video overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-input)]">
          {previewSrc ? (
            <video src={previewSrc} controls playsInline className="h-full w-full object-contain" />
          ) : (
            <div className="flex h-full items-center justify-center text-xs text-[var(--text-muted)]">
              白模预览视频流加载中（长边 {template.long_side}px · {template.window_sec}s 窗口）
            </div>
          )}
        </div>

        <div className="space-y-2">
          <div className="text-xs font-medium text-[var(--text-secondary)]">必选人工验收核对清单</div>
          {checks.map(([val, setter, text]) => (
            <label key={text} className="flex cursor-pointer items-center gap-2.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2 text-xs text-[var(--text-primary)]">
              <input type="checkbox" checked={val} onChange={(e) => setter(e.target.checked)} className="h-4 w-4 accent-[var(--accent)]" />
              <span>{text}</span>
            </label>
          ))}
          <label className="flex cursor-pointer items-center gap-2.5 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-2 text-xs font-medium text-[var(--accent)]">
            <input type="checkbox" checked={keepSourceMedia} onChange={(e) => setKeepSourceMedia(e.target.checked)} className="h-4 w-4 accent-[var(--accent)]" />
            <span>同步保存关联彩色原片与原声音轨（供视频复刻与动作迁移直调）</span>
          </label>
        </div>

        <input value={note} onChange={(e) => setNote(e.target.value)} placeholder="可选验收备注..." className="studio-input w-full rounded-xl px-3 py-2 text-xs" />

        {error && <div className="rounded-lg bg-[var(--status-err-soft)] px-3 py-2 text-xs text-[var(--status-err)]">{error}</div>}

        <div className="flex justify-end gap-2">
          <button type="button" onClick={onClose} className="rounded-lg border border-[var(--border-subtle)] px-3.5 py-1.5 text-xs text-[var(--text-secondary)]">取消</button>
          <button type="button" disabled={!allChecked || saving} onClick={handleApprove} className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--status-ok)] px-4 py-1.5 text-xs font-semibold text-[var(--accent-fg)] disabled:opacity-45">
            {saving ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <CheckCircle2 className="h-3.5 w-3.5" />} 确认验收并入库
          </button>
        </div>
      </div>
    </div>
  );
};
