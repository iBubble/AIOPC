import React, { useEffect, useState } from 'react';
import { Loader2, Save } from 'lucide-react';
import type { AdminCharacterItem } from '@/types/adminResources';
import { AdminModal } from '../shared/AdminModal';
import { AdminFeedbackBanner, type FeedbackState } from '../shared/AdminFeedbackBanner';
import { extractErrorMessage, parseTagsInput } from '../shared/formatUtils';
import { CHARACTER_KIND_OPTIONS } from './constants';

interface CharacterFormModalProps {
  open: boolean;
  editing: AdminCharacterItem | null;
  onClose: () => void;
  onSubmit: (payload: Partial<AdminCharacterItem>, editingId?: string) => Promise<void>;
}

/** 新增/编辑角色姿态服饰库弹窗 */
export const CharacterFormModal: React.FC<CharacterFormModalProps> = ({ open, editing, onClose, onSubmit }) => {
  const [kind, setKind] = useState('pose');
  const [code, setCode] = useState('');
  const [name, setName] = useState('');
  const [category, setCategory] = useState('');
  const [viewAngle, setViewAngle] = useState('');
  const [colorTone, setColorTone] = useState('');
  const [region, setRegion] = useState('');
  const [hairstyle, setHairstyle] = useState('');
  const [gender, setGender] = useState('');
  const [imagePath, setImagePath] = useState('');
  const [promptZh, setPromptZh] = useState('');
  const [promptEn, setPromptEn] = useState('');
  const [tagsText, setTagsText] = useState('');
  const [isPublic, setIsPublic] = useState(true);
  const [saving, setSaving] = useState(false);
  const [feedback, setFeedback] = useState<FeedbackState | null>(null);

  useEffect(() => {
    if (!open) return;
    setKind(editing?.kind || 'pose');
    setCode(editing?.code || '');
    setName(editing?.name || '');
    setCategory(editing?.category || '');
    setViewAngle(editing?.view_angle || '');
    setColorTone(editing?.color_tone || '');
    setRegion(editing?.region || '');
    setHairstyle(editing?.hairstyle || '');
    setGender(editing?.gender || '');
    setImagePath(editing?.image_url || editing?.image_path || '');
    setPromptZh(editing?.prompt_zh || '');
    setPromptEn(editing?.prompt_en || '');
    setTagsText(Array.isArray(editing?.tags) ? editing.tags.join(', ') : '');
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
          kind,
          code: code.trim(),
          name: name.trim(),
          category: category.trim(),
          view_angle: viewAngle.trim(),
          color_tone: colorTone.trim(),
          region: region.trim(),
          hairstyle: hairstyle.trim(),
          gender: gender.trim(),
          image_path: imagePath.trim(),
          prompt_zh: promptZh.trim(),
          prompt_en: promptEn.trim(),
          tags: parseTagsInput(tagsText),
          is_public: isPublic,
        },
        editing?.id,
      );
      onClose();
    } catch (err) {
      setFeedback({ type: 'err', text: extractErrorMessage(err, '保存角色资产失败') });
    } finally {
      setSaving(false);
    }
  };

  return (
    <AdminModal open={open} onClose={onClose} title={editing ? `编辑角色资产 · ${editing.name}` : '新建角色/姿态/服饰资产'}>
      <form onSubmit={(e) => void handleSubmit(e)} className="space-y-3 text-xs">
        <AdminFeedbackBanner feedback={feedback} onDismiss={() => setFeedback(null)} />

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">资产类别 *</span>
            <select value={kind} onChange={(e) => setKind(e.target.value)} className="studio-input w-full rounded-lg px-2.5 py-2">
              {CHARACTER_KIND_OPTIONS.filter((o) => o.value !== 'all').map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
            </select>
          </label>
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">名称 *</span>
            <input required value={name} onChange={(e) => setName(e.target.value)} className="studio-input w-full rounded-lg px-3 py-2" />
          </label>
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">编号代码</span>
            <input value={code} onChange={(e) => setCode(e.target.value)} placeholder="如 POSE-01" className="studio-input w-full rounded-lg px-3 py-2 font-mono" />
          </label>
        </div>

        <div className="grid grid-cols-2 gap-3 sm:grid-cols-3">
          <input value={category} onChange={(e) => setCategory(e.target.value)} placeholder="分类（如：商务正装）" className="studio-input rounded-lg px-3 py-2" />
          <input value={viewAngle} onChange={(e) => setViewAngle(e.target.value)} placeholder="视角（正面/斜侧/侧面）" className="studio-input rounded-lg px-3 py-2" />
          <input value={colorTone} onChange={(e) => setColorTone(e.target.value)} placeholder="色系（黑白灰/莫兰迪）" className="studio-input rounded-lg px-3 py-2" />
          <input value={region} onChange={(e) => setRegion(e.target.value)} placeholder="人像分区（华东都市）" className="studio-input rounded-lg px-3 py-2" />
          <input value={hairstyle} onChange={(e) => setHairstyle(e.target.value)} placeholder="发型（长直发/短发）" className="studio-input rounded-lg px-3 py-2" />
          <input value={gender} onChange={(e) => setGender(e.target.value)} placeholder="性别（女性/男性）" className="studio-input rounded-lg px-3 py-2" />
        </div>

        <input value={imagePath} onChange={(e) => setImagePath(e.target.value)} placeholder="预览图片 URL 或本地路径（image_path）" className="studio-input w-full rounded-lg px-3 py-2 font-mono" />
        <textarea rows={2} value={promptZh} onChange={(e) => setPromptZh(e.target.value)} placeholder="中文描述提示词（prompt_zh）" className="studio-input w-full rounded-lg px-3 py-2" />
        <textarea rows={2} value={promptEn} onChange={(e) => setPromptEn(e.target.value)} placeholder="英文提示词（prompt_en）" className="studio-input w-full rounded-lg px-3 py-2 font-mono" />

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-3 sm:items-center">
          <input value={tagsText} onChange={(e) => setTagsText(e.target.value)} placeholder="标签，逗号分隔" className="studio-input rounded-lg px-3 py-2 sm:col-span-2" />
          <label className="inline-flex items-center gap-2"><input type="checkbox" checked={isPublic} onChange={(e) => setIsPublic(e.target.checked)} className="accent-[var(--accent)]" /><span>全站公开资产</span></label>
        </div>

        <div className="flex justify-end gap-2 border-t border-[var(--border-subtle)] pt-3">
          <button type="button" onClick={onClose} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-4 py-2 font-medium text-[var(--text-secondary)]">取消</button>
          <button type="submit" disabled={saving} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
            {saving ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Save className="h-3.5 w-3.5" />}
            <span>{saving ? '保存中...' : '保存资产'}</span>
          </button>
        </div>
      </form>
    </AdminModal>
  );
};
