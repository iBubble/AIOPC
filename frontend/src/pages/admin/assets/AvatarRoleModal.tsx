import React, { useEffect, useState } from 'react';
import { Loader2, Save } from 'lucide-react';
import type { AdminAvatarRoleItem } from '@/types/adminResources';
import { AdminModal } from '../shared/AdminModal';
import { AdminFeedbackBanner, type FeedbackState } from '../shared/AdminFeedbackBanner';
import { extractErrorMessage } from '../shared/formatUtils';

interface AvatarRoleModalProps {
  open: boolean;
  editing: AdminAvatarRoleItem | null;
  onClose: () => void;
  onSubmit: (payload: Partial<AdminAvatarRoleItem>, editingId?: string) => Promise<void>;
}

/** 新增/编辑公共数字人主播形象弹窗 */
export const AvatarRoleModal: React.FC<AvatarRoleModalProps> = ({ open, editing, onClose, onSubmit }) => {
  const [name, setName] = useState('');
  const [code, setCode] = useState('');
  const [roleTag, setRoleTag] = useState('');
  const [sceneDesc, setSceneDesc] = useState('');
  const [gender, setGender] = useState('');
  const [recommendedVoice, setRecommendedVoice] = useState('');
  const [framing, setFraming] = useState('full_body');
  const [publicImageUrl, setPublicImageUrl] = useState('');
  const [isPublic, setIsPublic] = useState(true);
  const [saving, setSaving] = useState(false);
  const [feedback, setFeedback] = useState<FeedbackState | null>(null);

  useEffect(() => {
    if (!open) return;
    setName(editing?.name || '');
    setCode(editing?.code || '');
    setRoleTag(editing?.role_tag || '');
    setSceneDesc(editing?.scene_desc || editing?.scene || '');
    setGender(editing?.gender || '');
    setRecommendedVoice(editing?.recommended_voice || '');
    setFraming(editing?.framing || 'full_body');
    setPublicImageUrl(editing?.public_image_url || editing?.image_url || editing?.image_path || '');
    setIsPublic(editing?.is_public ?? true);
    setFeedback(null);
  }, [open, editing]);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (saving) return;
    setSaving(true);
    setFeedback(null);
    try {
      await onSubmit(
        {
          name: name.trim(),
          code: code.trim() || undefined,
          role_tag: roleTag.trim() || undefined,
          scene_desc: sceneDesc.trim(),
          gender: gender.trim() || undefined,
          recommended_voice: recommendedVoice.trim() || undefined,
          framing,
          public_image_url: publicImageUrl.trim(),
          image_path: publicImageUrl.trim(),
          is_public: isPublic,
        },
        editing?.id,
      );
      onClose();
    } catch (err) {
      setFeedback({ type: 'err', text: extractErrorMessage(err, '保存主播形象失败') });
    } finally {
      setSaving(false);
    }
  };

  return (
    <AdminModal open={open} onClose={onClose} maxWidthClass="max-w-lg" title={editing ? `编辑主播形象 · ${editing.name}` : '新增公共数字人主播'}>
      <form onSubmit={(e) => void handleSubmit(e)} className="space-y-3 text-xs">
        <AdminFeedbackBanner feedback={feedback} onDismiss={() => setFeedback(null)} />

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">主播名称 *</span>
            <input required value={name} onChange={(e) => setName(e.target.value)} className="studio-input w-full rounded-lg px-3 py-2" />
          </label>
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">形象编号（code）</span>
            <input value={code} onChange={(e) => setCode(e.target.value)} placeholder="如 AVT-01" className="studio-input w-full rounded-lg px-3 py-2 font-mono" />
          </label>
        </div>

        <div className="grid grid-cols-3 gap-3">
          <input value={roleTag} onChange={(e) => setRoleTag(e.target.value)} placeholder="角色定位（财经/主播）" className="studio-input rounded-lg px-2.5 py-2" />
          <input value={gender} onChange={(e) => setGender(e.target.value)} placeholder="性别（女 / 男）" className="studio-input rounded-lg px-2.5 py-2" />
          <select value={framing} onChange={(e) => setFraming(e.target.value)} className="studio-input rounded-lg px-2 py-2">
            <option value="full_body">full_body · 全身</option>
            <option value="half_body">half_body · 半身</option>
            <option value="close_up">close_up · 特写</option>
          </select>
        </div>

        <input value={recommendedVoice} onChange={(e) => setRecommendedVoice(e.target.value)} placeholder="推荐默认音色 ID 或名称" className="studio-input w-full rounded-lg px-3 py-2" />
        <input value={publicImageUrl} onChange={(e) => setPublicImageUrl(e.target.value)} placeholder="主播形象图片路径或公网直链 *" required className="studio-input w-full rounded-lg px-3 py-2 font-mono" />
        <textarea rows={2} value={sceneDesc} onChange={(e) => setSceneDesc(e.target.value)} placeholder="演播室场景与服装描述" className="studio-input w-full rounded-lg px-3 py-2" />

        <label className="inline-flex items-center gap-2">
          <input type="checkbox" checked={isPublic} onChange={(e) => setIsPublic(e.target.checked)} className="accent-[var(--avatar-accent)]" />
          <span className="font-medium text-[var(--text-primary)]">设为平台内置公共主播（全站可用）</span>
        </label>

        <div className="flex justify-end gap-2 border-t border-[var(--border-subtle)] pt-3">
          <button type="button" onClick={onClose} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-4 py-2 font-medium text-[var(--text-secondary)]">取消</button>
          <button type="submit" disabled={saving} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--avatar-accent)] px-4 py-2 font-semibold text-[var(--accent-fg)] hover:opacity-90 disabled:opacity-50">
            {saving ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Save className="h-3.5 w-3.5" />}
            <span>{saving ? '保存中...' : '保存主播'}</span>
          </button>
        </div>
      </form>
    </AdminModal>
  );
};
