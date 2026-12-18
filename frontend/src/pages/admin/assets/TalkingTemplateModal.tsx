import React, { useEffect, useState } from 'react';
import { Loader2, Save } from 'lucide-react';
import type { AdminTalkingTemplateItem } from '@/types/adminResources';
import { AdminModal } from '../shared/AdminModal';
import { AdminFeedbackBanner, type FeedbackState } from '../shared/AdminFeedbackBanner';
import { extractErrorMessage, parseTagsInput } from '../shared/formatUtils';
import { TALKING_CATEGORY_OPTIONS } from './constants';

interface TalkingTemplateModalProps {
  open: boolean;
  editing: AdminTalkingTemplateItem | null;
  onClose: () => void;
  onSubmit: (payload: Partial<AdminTalkingTemplateItem>, editingId?: string) => Promise<void>;
}

/** 新增/编辑口播动效模板弹窗 */
export const TalkingTemplateModal: React.FC<TalkingTemplateModalProps> = ({ open, editing, onClose, onSubmit }) => {
  const [code, setCode] = useState('');
  const [name, setName] = useState('');
  const [category, setCategory] = useState('full_motion');
  const [aspectRatio, setAspectRatio] = useState('16:9');
  const [description, setDescription] = useState('');
  const [previewUrl, setPreviewUrl] = useState('');
  const [demoUrl, setDemoUrl] = useState('');
  const [tagsText, setTagsText] = useState('');
  const [supportsRmbg, setSupportsRmbg] = useState(false);
  const [enabled, setEnabled] = useState(true);
  const [sortOrder, setSortOrder] = useState(100);
  const [saving, setSaving] = useState(false);
  const [feedback, setFeedback] = useState<FeedbackState | null>(null);

  useEffect(() => {
    if (!open) return;
    setCode(editing?.code || '');
    setName(editing?.name || '');
    setCategory(editing?.category || 'full_motion');
    setAspectRatio(editing?.aspect_ratio || '16:9');
    setDescription(editing?.description || '');
    setPreviewUrl(editing?.preview_url || '');
    setDemoUrl(editing?.demo_url || '');
    setTagsText(Array.isArray(editing?.tags) ? editing.tags.join(', ') : '');
    setSupportsRmbg(Boolean(editing?.supports_rmbg));
    setEnabled(editing?.enabled ?? true);
    setSortOrder(editing?.sort_order ?? 100);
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
          code: code.trim(),
          name: name.trim(),
          category,
          aspect_ratio: aspectRatio,
          description: description.trim(),
          preview_url: previewUrl.trim() || undefined,
          demo_url: demoUrl.trim() || undefined,
          tags: parseTagsInput(tagsText),
          supports_rmbg: supportsRmbg,
          enabled,
          sort_order: Number(sortOrder) || 100,
        },
        editing?.id,
      );
      onClose();
    } catch (err) {
      setFeedback({ type: 'err', text: extractErrorMessage(err, '保存口播动效模板失败') });
    } finally {
      setSaving(false);
    }
  };

  return (
    <AdminModal open={open} onClose={onClose} maxWidthClass="max-w-lg" title={editing ? `编辑口播模板 · ${editing.name}` : '新增口播动效模板'}>
      <form onSubmit={(e) => void handleSubmit(e)} className="space-y-3 text-xs">
        <AdminFeedbackBanner feedback={feedback} onDismiss={() => setFeedback(null)} />

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">模板名称 *</span>
            <input required value={name} onChange={(e) => setName(e.target.value)} placeholder="如：玻璃星轨口播" className="studio-input w-full rounded-lg px-3 py-2" />
          </label>
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">模板编码（code） *</span>
            <input required value={code} onChange={(e) => setCode(e.target.value)} placeholder="如：glass_star_orbit" className="studio-input w-full rounded-lg px-3 py-2 font-mono" />
          </label>
        </div>

        <div className="grid grid-cols-3 gap-3">
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">模板分类</span>
            <select value={category} onChange={(e) => setCategory(e.target.value)} className="studio-input w-full rounded-lg px-2 py-2">
              {TALKING_CATEGORY_OPTIONS.filter((o) => o.value !== 'all').map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
            </select>
          </label>
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">画幅比例</span>
            <select value={aspectRatio} onChange={(e) => setAspectRatio(e.target.value)} className="studio-input w-full rounded-lg px-2 py-2">
              <option value="16:9">16:9</option>
              <option value="9:16">9:16</option>
              <option value="1:1">1:1</option>
            </select>
          </label>
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">排序权重</span>
            <input type="number" value={sortOrder} onChange={(e) => setSortOrder(Number(e.target.value))} className="studio-input w-full rounded-lg px-2.5 py-2 font-mono" />
          </label>
        </div>

        <textarea rows={3} required value={description} onChange={(e) => setDescription(e.target.value)} placeholder="动效布局与视觉特色说明 *" className="studio-input w-full rounded-lg px-3 py-2" />
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <input value={previewUrl} onChange={(e) => setPreviewUrl(e.target.value)} placeholder="封面图 URL（可选）" className="studio-input rounded-lg px-3 py-2 font-mono" />
          <input value={demoUrl} onChange={(e) => setDemoUrl(e.target.value)} placeholder="演示视频 URL（可选）" className="studio-input rounded-lg px-3 py-2 font-mono" />
        </div>
        <input value={tagsText} onChange={(e) => setTagsText(e.target.value)} placeholder="标签，逗号分隔" className="studio-input w-full rounded-lg px-3 py-2" />

        <div className="flex flex-wrap items-center gap-5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-2.5">
          <label className="inline-flex items-center gap-2"><input type="checkbox" checked={supportsRmbg} onChange={(e) => setSupportsRmbg(e.target.checked)} className="accent-[var(--accent)]" /><span>支持人物前景抠像压字 (RMBG)</span></label>
          <label className="inline-flex items-center gap-2"><input type="checkbox" checked={enabled} onChange={(e) => setEnabled(e.target.checked)} className="accent-[var(--accent)]" /><span>启用上线</span></label>
        </div>

        <div className="flex justify-end gap-2 border-t border-[var(--border-subtle)] pt-3">
          <button type="button" onClick={onClose} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-4 py-2 font-medium text-[var(--text-secondary)]">取消</button>
          <button type="submit" disabled={saving} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
            {saving ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Save className="h-3.5 w-3.5" />}
            <span>{saving ? '保存中...' : '保存模板'}</span>
          </button>
        </div>
      </form>
    </AdminModal>
  );
};
