import React, { useEffect, useState } from 'react';
import { Loader2, Save } from 'lucide-react';
import type { AdminPromptCraftItem } from '@/types/adminResources';
import { AdminFeedbackBanner, type FeedbackState } from '../shared/AdminFeedbackBanner';
import { AdminModal } from '../shared/AdminModal';
import { extractErrorMessage, parseTagsInput } from '../shared/formatUtils';
import { APPLICABLE_MODULE_OPTIONS, CRAFT_DOMAIN_FILTERS } from './constants';

interface PromptCraftModalProps {
  open: boolean;
  editing: AdminPromptCraftItem | null;
  onClose: () => void;
  onSubmit: (payload: Partial<AdminPromptCraftItem>, editingId?: string) => Promise<void>;
}

export const PromptCraftModal: React.FC<PromptCraftModalProps> = ({ open, editing, onClose, onSubmit }) => {
  const [domain, setDomain] = useState('emotion_arc');
  const [category, setCategory] = useState('');
  const [subCategory, setSubCategory] = useState('');
  const [title, setTitle] = useState('');
  const [summary, setSummary] = useState('');
  const [promptZh, setPromptZh] = useState('');
  const [promptEn, setPromptEn] = useState('');
  const [negativePrompt, setNegativePrompt] = useState('');
  const [modules, setModules] = useState<string[]>(['video-gen']);
  const [tagsText, setTagsText] = useState('');
  const [sortOrder, setSortOrder] = useState(100);
  const [enabled, setEnabled] = useState(true);
  const [metaText, setMetaText] = useState('{}');
  const [saving, setSaving] = useState(false);
  const [feedback, setFeedback] = useState<FeedbackState | null>(null);

  useEffect(() => {
    if (!open) return;
    setDomain(editing?.domain || 'emotion_arc');
    setCategory(editing?.category || '');
    setSubCategory(editing?.sub_category || '');
    setTitle(editing?.title || '');
    setSummary(editing?.summary || '');
    setPromptZh(editing?.prompt_zh || '');
    setPromptEn(editing?.prompt_en || '');
    setNegativePrompt(editing?.negative_prompt || '');
    setModules(Array.isArray(editing?.applicable_modules) ? editing.applicable_modules : ['video-gen']);
    setTagsText(Array.isArray(editing?.tags) ? editing.tags.join(', ') : '');
    setSortOrder(editing?.sort_order ?? 100);
    setEnabled(editing?.enabled ?? true);
    setMetaText(JSON.stringify(editing?.meta ?? {}, null, 2));
    setFeedback(null);
  }, [open, editing]);

  const toggleMod = (m: string) => {
    setModules((prev) => (prev.includes(m) ? prev.filter((x) => x !== m) : [...prev, m]));
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (saving) return;
    let parsedMeta: Record<string, unknown> = {};
    try {
      const obj = JSON.parse(metaText || '{}');
      if (obj && typeof obj === 'object' && !Array.isArray(obj)) parsedMeta = obj as Record<string, unknown>;
      else throw new Error('meta 须为合法 JSON 对象');
    } catch (err) {
      setFeedback({ type: 'err', text: extractErrorMessage(err, '扩展 Meta JSON 格式无效') });
      return;
    }
    setSaving(true);
    setFeedback(null);
    try {
      await onSubmit(
        {
          domain,
          category: category.trim() || '通用',
          sub_category: subCategory.trim() || category.trim() || '通用',
          title: title.trim(),
          summary: summary.trim(),
          prompt_zh: promptZh.trim(),
          prompt_en: promptEn.trim(),
          negative_prompt: negativePrompt.trim(),
          applicable_modules: modules,
          tags: parseTagsInput(tagsText),
          sort_order: Number(sortOrder) || 0,
          enabled,
          meta: parsedMeta,
        },
        editing?.id,
      );
      onClose();
    } catch (err) {
      setFeedback({ type: 'err', text: extractErrorMessage(err, '保存技法词条失败') });
    } finally {
      setSaving(false);
    }
  };

  return (
    <AdminModal open={open} onClose={onClose} title={editing ? `编辑技法 · ${editing.title}` : '新增表演/运镜技法'}>
      <form onSubmit={(e) => void handleSubmit(e)} className="space-y-3 text-xs">
        <AdminFeedbackBanner feedback={feedback} onDismiss={() => setFeedback(null)} />
        <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-3">
          <label className="space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">技能域 *</span>
            <select value={domain} onChange={(e) => setDomain(e.target.value)} className="studio-input w-full rounded-lg px-2.5 py-2">
              {CRAFT_DOMAIN_FILTERS.filter((d) => d.id !== 'all').map((d) => <option key={d.id} value={d.id}>{d.label}</option>)}
            </select>
          </label>
          <label className="space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">一级分类</span>
            <input value={category} onChange={(e) => setCategory(e.target.value)} placeholder="如：悲伤、崩溃与失去" className="studio-input w-full rounded-lg px-3 py-2" />
          </label>
          <label className="space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">二级子类</span>
            <input value={subCategory} onChange={(e) => setSubCategory(e.target.value)} placeholder="如：压抑隐忍" className="studio-input w-full rounded-lg px-3 py-2" />
          </label>
        </div>

        <label className="block space-y-1">
          <span className="font-medium text-[var(--text-secondary)]">技法标题 *</span>
          <input required value={title} onChange={(e) => setTitle(e.target.value)} className="studio-input w-full rounded-lg px-3 py-2" />
        </label>
        <label className="block space-y-1">
          <span className="font-medium text-[var(--text-secondary)]">摘要 / 编辑表演洞察</span>
          <input value={summary} onChange={(e) => setSummary(e.target.value)} className="studio-input w-full rounded-lg px-3 py-2" />
        </label>
        <label className="block space-y-1">
          <span className="font-medium text-[var(--text-secondary)]">中文正文 / 提示词（prompt_zh）</span>
          <textarea rows={4} value={promptZh} onChange={(e) => setPromptZh(e.target.value)} className="studio-input w-full rounded-lg px-3 py-2" />
        </label>
        <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
          <label className="space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">英文提示词（prompt_en）</span>
            <textarea rows={2} value={promptEn} onChange={(e) => setPromptEn(e.target.value)} className="studio-input w-full rounded-lg px-3 py-2 font-mono" />
          </label>
          <label className="space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">禁止 / 负面约束</span>
            <textarea rows={2} value={negativePrompt} onChange={(e) => setNegativePrompt(e.target.value)} className="studio-input w-full rounded-lg px-3 py-2" />
          </label>
        </div>

        <div className="space-y-1">
          <span className="font-medium text-[var(--text-secondary)]">适用功能模块</span>
          <div className="flex flex-wrap gap-1.5">
            {APPLICABLE_MODULE_OPTIONS.map((m) => (
              <button key={m.id} type="button" onClick={() => toggleMod(m.id)} className={`rounded-lg border px-2 py-1 text-[11px] ${modules.includes(m.id) ? 'border-[var(--accent)] bg-[var(--accent-soft)] text-[var(--accent)]' : 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'}`}>
                {m.label}
              </button>
            ))}
          </div>
        </div>

        <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-3">
          <label className="space-y-1 sm:col-span-2">
            <span className="font-medium text-[var(--text-secondary)]">标签（逗号分隔）</span>
            <input value={tagsText} onChange={(e) => setTagsText(e.target.value)} className="studio-input w-full rounded-lg px-3 py-1.5" />
          </label>
          <label className="space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">排序权重</span>
            <input type="number" value={sortOrder} onChange={(e) => setSortOrder(Number(e.target.value))} className="studio-input w-full rounded-lg px-3 py-1.5 font-mono" />
          </label>
        </div>

        <label className="block space-y-1">
          <span className="font-medium text-[var(--text-secondary)]">结构化扩展 Meta JSON（时间轴/三轴参数等）</span>
          <textarea rows={3} value={metaText} onChange={(e) => setMetaText(e.target.value)} className="studio-input w-full rounded-lg px-3 py-2 font-mono text-[11px]" />
        </label>

        <div className="flex items-center justify-between pt-2">
          <label className="flex cursor-pointer items-center gap-2">
            <input type="checkbox" checked={enabled} onChange={(e) => setEnabled(e.target.checked)} className="accent-[var(--accent)]" />
            <span>启用（向创作者端展示）</span>
          </label>
          <div className="flex gap-2">
            <button type="button" onClick={onClose} className="rounded-xl border border-[var(--border-subtle)] px-3.5 py-2">取消</button>
            <button type="submit" disabled={saving || !title.trim()} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 font-semibold text-[var(--accent-fg)] disabled:opacity-50">
              {saving ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Save className="h-3.5 w-3.5" />}
              <span>保存</span>
            </button>
          </div>
        </div>
      </form>
    </AdminModal>
  );
};
