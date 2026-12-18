import React, { useEffect, useState } from 'react';
import { Loader2, Save } from 'lucide-react';
import type { AdminMasterPromptItem } from '@/types/adminResources';
import { AdminModal } from '../shared/AdminModal';
import { AdminFeedbackBanner, type FeedbackState } from '../shared/AdminFeedbackBanner';
import { extractErrorMessage, parseTagsInput } from '../shared/formatUtils';
import { ASPECT_RATIO_OPTIONS, MODALITY_FILTERS } from './constants';

interface PromptFormModalProps {
  open: boolean;
  editing: AdminMasterPromptItem | null;
  onClose: () => void;
  onSubmit: (payload: Partial<AdminMasterPromptItem>, editingId?: string) => Promise<void>;
}

interface PromptFormState {
  modality: string;
  title: string;
  category: string;
  engine: string;
  aspect_ratio: string;
  prompt_zh: string;
  prompt_en: string;
  negative_prompt: string;
  recommended_lora: string;
  style: string;
  lyrics: string;
  duration_preset: string;
  mood: string;
  genre: string;
  tagsText: string;
  is_public: boolean;
  enabled: boolean;
}

function toInitial(editing: AdminMasterPromptItem | null): PromptFormState {
  const lora = editing?.recommended_lora;
  const loraStr = typeof lora === 'string' ? lora : lora && typeof lora === 'object' ? JSON.stringify(lora) : '';
  return {
    modality: editing?.modality || 't2i',
    title: editing?.title || '',
    category: editing?.category || editing?.sub_category || '',
    engine: editing?.engine || '',
    aspect_ratio: editing?.aspect_ratio || '9:16',
    prompt_zh: editing?.prompt_zh || '',
    prompt_en: editing?.prompt_en || '',
    negative_prompt: editing?.negative_prompt || '',
    recommended_lora: loraStr,
    style: editing?.style || '',
    lyrics: editing?.lyrics || '',
    duration_preset: editing?.duration_preset || '',
    mood: editing?.mood || '',
    genre: editing?.genre || '',
    tagsText: Array.isArray(editing?.tags) ? editing.tags.join(', ') : '',
    is_public: editing?.is_public ?? true,
    enabled: editing?.enabled ?? true,
  };
}

/** 新增/编辑大师提示词弹窗（覆盖文生图、视频、数字人及音乐曲风歌词字段） */
export const PromptFormModal: React.FC<PromptFormModalProps> = ({ open, editing, onClose, onSubmit }) => {
  const [form, setForm] = useState<PromptFormState>(() => toInitial(editing));
  const [saving, setSaving] = useState(false);
  const [feedback, setFeedback] = useState<FeedbackState | null>(null);

  useEffect(() => {
    if (!open) return;
    setForm(toInitial(editing));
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
          modality: form.modality,
          title: form.title.trim(),
          category: form.category.trim(),
          engine: form.engine.trim() || undefined,
          aspect_ratio: form.aspect_ratio,
          prompt_zh: form.prompt_zh.trim(),
          prompt_en: form.prompt_en.trim(),
          negative_prompt: form.negative_prompt.trim(),
          recommended_lora: form.recommended_lora.trim(),
          style: form.style.trim() || undefined,
          lyrics: form.lyrics.trim() || undefined,
          duration_preset: form.duration_preset.trim() || undefined,
          mood: form.mood.trim() || undefined,
          genre: form.genre.trim() || undefined,
          tags: parseTagsInput(form.tagsText),
          is_public: form.is_public,
          enabled: form.enabled,
        },
        editing?.id,
      );
      onClose();
    } catch (err) {
      setFeedback({ type: 'err', text: extractErrorMessage(err, '保存大师提示词失败') });
    } finally {
      setSaving(false);
    }
  };

  return (
    <AdminModal open={open} onClose={onClose} title={editing ? `编辑提示词 · ${editing.title}` : '新增大师提示词'}>
      <form onSubmit={(e) => void handleSubmit(e)} className="space-y-3.5 text-xs">
        <AdminFeedbackBanner feedback={feedback} onDismiss={() => setFeedback(null)} />

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">所属模态 *</span>
            <select value={form.modality} onChange={(e) => setForm((p) => ({ ...p, modality: e.target.value }))} className="studio-input w-full rounded-lg px-2.5 py-2">
              {MODALITY_FILTERS.filter((m) => m.id !== 'all').map((m) => <option key={m.id} value={m.id}>{m.label}</option>)}
            </select>
          </label>
          <label className="block space-y-1 sm:col-span-2">
            <span className="font-medium text-[var(--text-secondary)]">提示词标题 *</span>
            <input required value={form.title} onChange={(e) => setForm((p) => ({ ...p, title: e.target.value }))} placeholder="例如：国风茶饮商业棚拍主图" className="studio-input w-full rounded-lg px-3 py-2" />
          </label>
        </div>

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">业务分类</span>
            <input value={form.category} onChange={(e) => setForm((p) => ({ ...p, category: e.target.value }))} placeholder="如：电商摄影 / 国风" className="studio-input w-full rounded-lg px-3 py-2" />
          </label>
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">推荐画幅</span>
            <select value={form.aspect_ratio} onChange={(e) => setForm((p) => ({ ...p, aspect_ratio: e.target.value }))} className="studio-input w-full rounded-lg px-2.5 py-2">
              {ASPECT_RATIO_OPTIONS.map((r) => <option key={r} value={r}>{r}</option>)}
            </select>
          </label>
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">推荐 LoRA</span>
            <input value={form.recommended_lora} onChange={(e) => setForm((p) => ({ ...p, recommended_lora: e.target.value }))} placeholder="如：zit-detail-slider" className="studio-input w-full rounded-lg px-3 py-2 font-mono" />
          </label>
        </div>

        <label className="block space-y-1">
          <span className="font-medium text-[var(--text-secondary)]">中文提示词（prompt_zh）</span>
          <textarea rows={3} value={form.prompt_zh} onChange={(e) => setForm((p) => ({ ...p, prompt_zh: e.target.value }))} className="studio-input w-full rounded-lg px-3 py-2" />
        </label>

        <label className="block space-y-1">
          <span className="font-medium text-[var(--text-secondary)]">英文提示词（prompt_en）</span>
          <textarea rows={2} value={form.prompt_en} onChange={(e) => setForm((p) => ({ ...p, prompt_en: e.target.value }))} className="studio-input w-full rounded-lg px-3 py-2 font-mono" />
        </label>

        <label className="block space-y-1">
          <span className="font-medium text-[var(--text-secondary)]">负向提示词（negative_prompt）</span>
          <input value={form.negative_prompt} onChange={(e) => setForm((p) => ({ ...p, negative_prompt: e.target.value }))} placeholder="lowres, blurry, watermark..." className="studio-input w-full rounded-lg px-3 py-2 font-mono" />
        </label>

        <div className="space-y-2.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
          <div className="font-semibold text-[var(--text-primary)]">音乐创作专用字段（music 模态填写）</div>
          <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-4">
            <input value={form.style} onChange={(e) => setForm((p) => ({ ...p, style: e.target.value }))} placeholder="音乐曲风 (style)" className="studio-input rounded-lg px-3 py-1.5 sm:col-span-2" />
            <input value={form.genre} onChange={(e) => setForm((p) => ({ ...p, genre: e.target.value }))} placeholder="流派 (genre)" className="studio-input rounded-lg px-3 py-1.5" />
            <input value={form.mood} onChange={(e) => setForm((p) => ({ ...p, mood: e.target.value }))} placeholder="情绪 (mood)" className="studio-input rounded-lg px-3 py-1.5" />
          </div>
          <input value={form.duration_preset} onChange={(e) => setForm((p) => ({ ...p, duration_preset: e.target.value }))} placeholder="预设时长如 60s（duration_preset）" className="studio-input w-full rounded-lg px-3 py-1.5 font-mono" />
          <textarea rows={2} value={form.lyrics} onChange={(e) => setForm((p) => ({ ...p, lyrics: e.target.value }))} placeholder="结构化歌词 [Verse] ... [Chorus] ..." className="studio-input w-full rounded-lg px-3 py-2" />
        </div>

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-3 sm:items-center">
          <input value={form.tagsText} onChange={(e) => setForm((p) => ({ ...p, tagsText: e.target.value }))} placeholder="标签，逗号分隔" className="studio-input rounded-lg px-3 py-2 sm:col-span-2" />
          <div className="flex items-center gap-4">
            <label className="inline-flex items-center gap-1.5"><input type="checkbox" checked={form.is_public} onChange={(e) => setForm((p) => ({ ...p, is_public: e.target.checked }))} className="accent-[var(--accent)]" /><span>全站公开</span></label>
            <label className="inline-flex items-center gap-1.5"><input type="checkbox" checked={form.enabled} onChange={(e) => setForm((p) => ({ ...p, enabled: e.target.checked }))} className="accent-[var(--accent)]" /><span>启用</span></label>
          </div>
        </div>

        <div className="flex justify-end gap-2 border-t border-[var(--border-subtle)] pt-3">
          <button type="button" onClick={onClose} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-4 py-2 font-medium text-[var(--text-secondary)]">取消</button>
          <button type="submit" disabled={saving} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
            {saving ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Save className="h-3.5 w-3.5" />}
            <span>{saving ? '保存中...' : '保存提示词'}</span>
          </button>
        </div>
      </form>
    </AdminModal>
  );
};
