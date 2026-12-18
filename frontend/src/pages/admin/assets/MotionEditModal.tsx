import React, { useEffect, useState } from 'react';
import { Loader2, Save } from 'lucide-react';
import type { AdminMotionTemplateItem } from '@/types/adminResources';
import { AdminModal } from '../shared/AdminModal';
import { AdminFeedbackBanner, type FeedbackState } from '../shared/AdminFeedbackBanner';
import { extractErrorMessage } from '../shared/formatUtils';
import { MOTION_REVIEW_OPTIONS } from './constants';

interface MotionEditModalProps {
  motion: AdminMotionTemplateItem | null;
  onClose: () => void;
  onSubmit: (id: string, payload: Partial<AdminMotionTemplateItem>) => Promise<void>;
}

/** 编辑动作白模属性弹窗 */
export const MotionEditModal: React.FC<MotionEditModalProps> = ({ motion, onClose, onSubmit }) => {
  const [name, setName] = useState('');
  const [templateType, setTemplateType] = useState('white_model');
  const [longSide, setLongSide] = useState(512);
  const [windowSec, setWindowSec] = useState(5);
  const [reviewStatus, setReviewStatus] = useState('pending_review');
  const [category, setCategory] = useState('');
  const [description, setDescription] = useState('');
  const [isPublic, setIsPublic] = useState(false);
  const [saving, setSaving] = useState(false);
  const [feedback, setFeedback] = useState<FeedbackState | null>(null);

  useEffect(() => {
    if (!motion) return;
    setName(motion.name || '');
    setTemplateType(motion.template_type || 'white_model');
    setLongSide(motion.long_side || 512);
    setWindowSec(motion.window_sec || 5);
    setReviewStatus(motion.review_status || 'pending_review');
    setCategory(motion.category || '');
    setDescription(motion.description || '');
    setIsPublic(Boolean(motion.is_public));
    setFeedback(null);
  }, [motion]);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!motion || saving) return;
    setSaving(true);
    setFeedback(null);
    try {
      await onSubmit(motion.id, {
        name: name.trim(),
        template_type: templateType,
        long_side: Number(longSide) || 512,
        window_sec: Number(windowSec) || 5,
        review_status: reviewStatus,
        category: category.trim(),
        description: description.trim(),
        is_public: isPublic,
      });
      onClose();
    } catch (err) {
      setFeedback({ type: 'err', text: extractErrorMessage(err, '更新动作白模失败') });
    } finally {
      setSaving(false);
    }
  };

  return (
    <AdminModal open={Boolean(motion)} onClose={onClose} maxWidthClass="max-w-lg" title={motion ? `编辑动作模板 · ${motion.name}` : '编辑动作模板'}>
      <form onSubmit={(e) => void handleSubmit(e)} className="space-y-3.5 text-xs">
        <AdminFeedbackBanner feedback={feedback} onDismiss={() => setFeedback(null)} />

        <label className="block space-y-1">
          <span className="font-medium text-[var(--text-secondary)]">模板名称 *</span>
          <input required value={name} onChange={(e) => setName(e.target.value)} className="studio-input w-full rounded-lg px-3 py-2" />
        </label>

        <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
          <label className="block space-y-1 col-span-2">
            <span className="font-medium text-[var(--text-secondary)]">白模类型</span>
            <select value={templateType} onChange={(e) => setTemplateType(e.target.value)} className="studio-input w-full rounded-lg px-2.5 py-2">
              <option value="white_model">white_model · 动作白模</option>
              <option value="depth">depth · 深度序列</option>
            </select>
          </label>
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">长边(px)</span>
            <input type="number" value={longSide} onChange={(e) => setLongSide(Number(e.target.value))} className="studio-input w-full rounded-lg px-2.5 py-2 font-mono" />
          </label>
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">窗口(秒)</span>
            <input type="number" value={windowSec} onChange={(e) => setWindowSec(Number(e.target.value))} className="studio-input w-full rounded-lg px-2.5 py-2 font-mono" />
          </label>
        </div>

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">审核状态</span>
            <select value={reviewStatus} onChange={(e) => setReviewStatus(e.target.value)} className="studio-input w-full rounded-lg px-2.5 py-2">
              {MOTION_REVIEW_OPTIONS.filter((o) => o.value !== 'all').map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
            </select>
          </label>
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">动作分类</span>
            <input value={category} onChange={(e) => setCategory(e.target.value)} placeholder="如：舞蹈 / 走秀 / 口播" className="studio-input w-full rounded-lg px-3 py-2" />
          </label>
        </div>

        <label className="block space-y-1">
          <span className="font-medium text-[var(--text-secondary)]">动作说明</span>
          <textarea rows={2} value={description} onChange={(e) => setDescription(e.target.value)} className="studio-input w-full rounded-lg px-3 py-2" />
        </label>

        <label className="inline-flex items-center gap-2">
          <input type="checkbox" checked={isPublic} onChange={(e) => setIsPublic(e.target.checked)} className="accent-[var(--accent)]" />
          <span className="font-medium text-[var(--text-primary)]">公开至全平台动作样本库</span>
        </label>

        <div className="flex justify-end gap-2 border-t border-[var(--border-subtle)] pt-3">
          <button type="button" onClick={onClose} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-4 py-2 font-medium text-[var(--text-secondary)]">取消</button>
          <button type="submit" disabled={saving} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
            {saving ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Save className="h-3.5 w-3.5" />}
            <span>{saving ? '保存中...' : '保存属性'}</span>
          </button>
        </div>
      </form>
    </AdminModal>
  );
};
