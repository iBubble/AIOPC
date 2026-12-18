import React, { useEffect, useState } from 'react';
import { Loader2, Save } from 'lucide-react';
import type { AdminVoiceProfileItem } from '@/types/adminResources';
import { AdminModal } from '../shared/AdminModal';
import { AdminFeedbackBanner, type FeedbackState } from '../shared/AdminFeedbackBanner';
import { extractErrorMessage } from '../shared/formatUtils';
import { DIALECT_OPTIONS, VOICE_SOURCE_OPTIONS } from './constants';

interface VoiceFormModalProps {
  open: boolean;
  editing: AdminVoiceProfileItem | null;
  onClose: () => void;
  onSubmit: (payload: Partial<AdminVoiceProfileItem>, editingId?: string) => Promise<void>;
}

/** 新增/编辑共享音色弹窗 */
export const VoiceFormModal: React.FC<VoiceFormModalProps> = ({ open, editing, onClose, onSubmit }) => {
  const [name, setName] = useState('');
  const [source, setSource] = useState('system');
  const [dialect, setDialect] = useState('standard');
  const [language, setLanguage] = useState('zh');
  const [gender, setGender] = useState('');
  const [remoteVoiceId, setRemoteVoiceId] = useState('');
  const [sampleUrl, setSampleUrl] = useState('');
  const [description, setDescription] = useState('');
  const [isSystem, setIsSystem] = useState(true);
  const [isPublic, setIsPublic] = useState(true);
  const [saving, setSaving] = useState(false);
  const [feedback, setFeedback] = useState<FeedbackState | null>(null);

  useEffect(() => {
    if (!open) return;
    setName(editing?.name || '');
    setSource(editing?.source || 'system');
    setDialect(editing?.dialect || 'standard');
    setLanguage(editing?.language || 'zh');
    setGender(editing?.gender || '');
    setRemoteVoiceId(editing?.remote_voice_id || '');
    setSampleUrl(editing?.sample_url || '');
    setDescription(editing?.description || '');
    setIsSystem(editing?.is_system ?? true);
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
          source,
          dialect,
          language: language.trim() || 'zh',
          gender: gender.trim() || undefined,
          remote_voice_id: remoteVoiceId.trim(),
          sample_url: sampleUrl.trim() || undefined,
          description: description.trim() || undefined,
          is_system: isSystem,
          is_public: isPublic,
        },
        editing?.id,
      );
      onClose();
    } catch (err) {
      setFeedback({ type: 'err', text: extractErrorMessage(err, '保存共享音色失败') });
    } finally {
      setSaving(false);
    }
  };

  return (
    <AdminModal open={open} onClose={onClose} maxWidthClass="max-w-lg" title={editing ? `编辑音色 · ${editing.name}` : '新增共享音色'}>
      <form onSubmit={(e) => void handleSubmit(e)} className="space-y-3 text-xs">
        <AdminFeedbackBanner feedback={feedback} onDismiss={() => setFeedback(null)} />

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">音色名称 *</span>
            <input required value={name} onChange={(e) => setName(e.target.value)} className="studio-input w-full rounded-lg px-3 py-2" />
          </label>
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">引擎来源</span>
            <select value={source} onChange={(e) => setSource(e.target.value)} className="studio-input w-full rounded-lg px-2.5 py-2">
              {VOICE_SOURCE_OPTIONS.filter((o) => o.value !== 'all').map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
            </select>
          </label>
        </div>

        <div className="grid grid-cols-3 gap-3">
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">方言通道</span>
            <select value={dialect} onChange={(e) => setDialect(e.target.value)} className="studio-input w-full rounded-lg px-2 py-2">
              {DIALECT_OPTIONS.map((d) => <option key={d.value} value={d.value}>{d.label}</option>)}
            </select>
          </label>
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">语种</span>
            <input value={language} onChange={(e) => setLanguage(e.target.value)} className="studio-input w-full rounded-lg px-2.5 py-2 font-mono" />
          </label>
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">性别</span>
            <input value={gender} onChange={(e) => setGender(e.target.value)} placeholder="女 / 男" className="studio-input w-full rounded-lg px-2.5 py-2" />
          </label>
        </div>

        <input value={remoteVoiceId} onChange={(e) => setRemoteVoiceId(e.target.value)} placeholder="远端 Speaker ID / VoiceClone ID" className="studio-input w-full rounded-lg px-3 py-2 font-mono" />
        <input value={sampleUrl} onChange={(e) => setSampleUrl(e.target.value)} placeholder="参考样音 URL（可选）" className="studio-input w-full rounded-lg px-3 py-2 font-mono" />
        <textarea rows={2} value={description} onChange={(e) => setDescription(e.target.value)} placeholder="音色特征说明" className="studio-input w-full rounded-lg px-3 py-2" />

        <div className="flex items-center gap-5">
          <label className="inline-flex items-center gap-2"><input type="checkbox" checked={isSystem} onChange={(e) => setIsSystem(e.target.checked)} className="accent-[var(--accent)]" /><span>系统预置音色</span></label>
          <label className="inline-flex items-center gap-2"><input type="checkbox" checked={isPublic} onChange={(e) => setIsPublic(e.target.checked)} className="accent-[var(--accent)]" /><span>全站共享</span></label>
        </div>

        <div className="flex justify-end gap-2 border-t border-[var(--border-subtle)] pt-3">
          <button type="button" onClick={onClose} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-4 py-2 font-medium text-[var(--text-secondary)]">取消</button>
          <button type="submit" disabled={saving} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
            {saving ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Save className="h-3.5 w-3.5" />}
            <span>{saving ? '保存中...' : '保存音色'}</span>
          </button>
        </div>
      </form>
    </AdminModal>
  );
};
