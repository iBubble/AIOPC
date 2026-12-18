import React, { useEffect, useState } from 'react';
import { Loader2, Save } from 'lucide-react';
import type { AdminDirectorPackItem } from '@/types/adminResources';
import { AdminModal } from '../shared/AdminModal';
import { AdminFeedbackBanner, type FeedbackState } from '../shared/AdminFeedbackBanner';
import { extractErrorMessage } from '../shared/formatUtils';
import { WORKFLOW_OPTIONS } from './constants';

interface PackEditModalProps {
  pack: AdminDirectorPackItem | null;
  onClose: () => void;
  onSubmit: (id: string, payload: Omit<Partial<AdminDirectorPackItem>, 'workspace_id'> & { workspace_id?: string | null }) => Promise<void>;
}

/** 编辑全局导演包弹窗：修改名称描述、工作流与公共示范归属 */
export const PackEditModal: React.FC<PackEditModalProps> = ({ pack, onClose, onSubmit }) => {
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [workflowId, setWorkflowId] = useState('DIRECTOR_TESTED8');
  const [isPublic, setIsPublic] = useState(false);
  const [saving, setSaving] = useState(false);
  const [feedback, setFeedback] = useState<FeedbackState | null>(null);

  useEffect(() => {
    if (!pack) return;
    setName(pack.name || '');
    setDescription(pack.description || '');
    setWorkflowId(pack.workflow_id || 'DIRECTOR_TESTED8');
    setIsPublic(Boolean(pack.is_public || !pack.workspace_id));
    setFeedback(null);
  }, [pack]);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!pack || saving) return;
    setSaving(true);
    setFeedback(null);
    try {
      await onSubmit(pack.id, {
        name: name.trim(),
        description: description.trim(),
        workflow_id: workflowId,
        is_public: isPublic,
        workspace_id: isPublic ? null : pack.workspace_id,
      });
      onClose();
    } catch (err) {
      setFeedback({ type: 'err', text: extractErrorMessage(err, '更新导演包失败') });
    } finally {
      setSaving(false);
    }
  };

  return (
    <AdminModal
      open={Boolean(pack)}
      onClose={onClose}
      maxWidthClass="max-w-lg"
      title={pack ? `编辑导演包 · ${pack.name}` : '编辑导演包'}
    >
      <form onSubmit={(e) => void handleSubmit(e)} className="space-y-3.5 text-xs">
        <AdminFeedbackBanner feedback={feedback} onDismiss={() => setFeedback(null)} />

        <label className="block space-y-1">
          <span className="font-medium text-[var(--text-secondary)]">导演包名称 *</span>
          <input required value={name} onChange={(e) => setName(e.target.value)} className="studio-input w-full rounded-lg px-3 py-2" />
        </label>

        <label className="block space-y-1">
          <span className="font-medium text-[var(--text-secondary)]">默认工作流 ID</span>
          <select value={workflowId} onChange={(e) => setWorkflowId(e.target.value)} className="studio-input w-full rounded-lg px-2.5 py-2 font-mono">
            {WORKFLOW_OPTIONS.map((wf) => <option key={wf} value={wf}>{wf}</option>)}
            {!WORKFLOW_OPTIONS.includes(workflowId as (typeof WORKFLOW_OPTIONS)[number]) && workflowId && (
              <option value={workflowId}>{workflowId}</option>
            )}
          </select>
        </label>

        <label className="block space-y-1">
          <span className="font-medium text-[var(--text-secondary)]">导演包说明描述</span>
          <textarea rows={3} value={description} onChange={(e) => setDescription(e.target.value)} className="studio-input w-full rounded-lg px-3 py-2" />
        </label>

        <label className="flex items-center justify-between rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-2.5">
          <div>
            <div className="font-semibold text-[var(--text-primary)]">设为全站公共示范包</div>
            <div className="mt-0.5 text-[11px] text-[var(--text-muted)]">开启后将清除 workspace_id 归属，对全平台创作者可见</div>
          </div>
          <input type="checkbox" checked={isPublic} onChange={(e) => setIsPublic(e.target.checked)} className="h-4 w-4 accent-[var(--accent)]" />
        </label>

        <div className="flex justify-end gap-2 border-t border-[var(--border-subtle)] pt-3">
          <button type="button" onClick={onClose} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-4 py-2 font-medium text-[var(--text-secondary)]">取消</button>
          <button type="submit" disabled={saving} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
            {saving ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Save className="h-3.5 w-3.5" />}
            <span>{saving ? '保存中...' : '保存变更'}</span>
          </button>
        </div>
      </form>
    </AdminModal>
  );
};
