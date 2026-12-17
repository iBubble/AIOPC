import React, { useEffect, useState } from 'react';
import { Plus, Trash2, X } from 'lucide-react';
import { WORKFLOW_OPTIONS, type DirectorPack, type DirectorPackSegment } from './types';

interface CreatePackModalProps {
  open: boolean;
  submitting: boolean;
  onClose: () => void;
  onSubmit: (payload: Omit<DirectorPack, 'id' | 'created_at' | 'updated_at'>) => Promise<void>;
}

const MAX_NAME_LEN = 120;

export const CreatePackModal: React.FC<CreatePackModalProps> = ({
  open,
  submitting,
  onClose,
  onSubmit,
}) => {
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [workflowId, setWorkflowId] = useState<string>(WORKFLOW_OPTIONS[0].id);
  const [segments, setSegments] = useState<DirectorPackSegment[]>([
    { index: 1, duration_sec: 5, camera: '中景平稳推近', prompt: '' },
  ]);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!open) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [open, onClose]);

  if (!open) return null;

  const updateSegment = (idx: number, patch: Partial<DirectorPackSegment>) => {
    setSegments((prev) => prev.map((seg, i) => (i === idx ? { ...seg, ...patch } : seg)));
  };

  const addSegment = () => {
    setSegments((prev) => [
      ...prev,
      { index: prev.length + 1, duration_sec: 5, camera: '标准跟拍', prompt: '' },
    ]);
  };

  const removeSegment = (idx: number) => {
    setSegments((prev) => (prev.length <= 1 ? prev : prev.filter((_, i) => i !== idx)));
  };

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    const trimmed = name.trim();
    if (!trimmed) return setError('请输入导演包名称。');
    if (trimmed.length > MAX_NAME_LEN) return setError(`导演包名称不可超过 ${MAX_NAME_LEN} 字。`);
    const validSegs = segments
      .map((s, idx) => ({
        index: idx + 1,
        duration_sec: Math.min(10, Math.max(1, Number(s.duration_sec) || 5)),
        camera: s.camera?.trim() || '',
        prompt: s.prompt.trim(),
      }))
      .filter((s) => s.prompt.length > 0);
    if (validSegs.length === 0) return setError('请至少填写一段有效分镜提示词。');

    setError(null);
    await onSubmit({
      name: trimmed,
      description: description.trim(),
      workflow_id: workflowId,
      common_params: { aspect_ratio: '9:16', fps: 24 },
      segments: validSegs,
    });
    setName('');
    setDescription('');
    setSegments([{ index: 1, duration_sec: 5, camera: '中景平稳推近', prompt: '' }]);
  };

  return (
    <div
      onClick={onClose}
      className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] p-4 backdrop-blur-sm"
      role="dialog"
      aria-modal="true"
      aria-label="新建保存导演包"
    >
      <form
        onSubmit={(e) => void handleSave(e)}
        onClick={(e) => e.stopPropagation()}
        className="studio-card max-h-[88vh] w-full max-w-2xl overflow-y-auto rounded-2xl p-5"
      >
        <div className="flex items-center justify-between border-b border-[var(--border-subtle)] pb-3">
          <div>
            <h3 className="text-base font-semibold text-[var(--text-primary)]">新建保存导演包</h3>
            <p className="mt-0.5 text-xs text-[var(--text-muted)]">
              保存可复用的工作流与分段配置，随时一键送入全功能导演台或导出 ZIP 跨机迁移。
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="rounded-lg p-1.5 text-[var(--text-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="mt-4 space-y-4">
          {error && (
            <div className="rounded-xl border border-[var(--status-err)] bg-[var(--status-err-soft)] px-3 py-2 text-xs text-[var(--status-err)]">
              {error}
            </div>
          )}

          <div>
            <div className="mb-1 flex items-center justify-between text-xs">
              <label className="font-medium text-[var(--text-primary)]">导演包名称 *</label>
              <span
                className={`font-mono text-[11px] ${
                  name.length > MAX_NAME_LEN ? 'text-[var(--status-err)]' : 'text-[var(--text-muted)]'
                }`}
              >
                {name.length} / {MAX_NAME_LEN}
              </span>
            </div>
            <input
              type="text"
              maxLength={MAX_NAME_LEN}
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="例如：国风美妆 15s 质感开箱导演包"
              className="studio-input w-full rounded-lg px-3 py-2 text-xs"
            />
          </div>

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div>
              <label className="mb-1 block text-xs font-medium text-[var(--text-primary)]">工作流模板</label>
              <select
                value={workflowId}
                onChange={(e) => setWorkflowId(e.target.value)}
                className="studio-input w-full rounded-lg px-3 py-2 text-xs"
              >
                {WORKFLOW_OPTIONS.map((w) => (
                  <option key={w.id} value={w.id}>
                    {w.label}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label className="mb-1 block text-xs font-medium text-[var(--text-primary)]">场景描述</label>
              <input
                type="text"
                value={description}
                onChange={(e) => setDescription(e.target.value)}
                placeholder="适用风格、画面比例或运镜说明"
                className="studio-input w-full rounded-lg px-3 py-2 text-xs"
              />
            </div>
          </div>

          <div className="space-y-2.5">
            <div className="flex items-center justify-between">
              <span className="text-xs font-medium text-[var(--text-primary)]">
                分镜片段配置（单段 ≤10s）
              </span>
              <button
                type="button"
                onClick={addSegment}
                className="inline-flex items-center gap-1 rounded-lg border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2.5 py-1 text-xs font-medium text-[var(--accent)]"
              >
                <Plus className="h-3.5 w-3.5" />
                <span>添加分段</span>
              </button>
            </div>
            {segments.map((seg, idx) => (
              <div key={idx} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="font-mono text-xs font-semibold text-[var(--accent)]">#{idx + 1}</span>
                  <input
                    type="number"
                    min={1}
                    max={10}
                    value={seg.duration_sec}
                    onChange={(e) => updateSegment(idx, { duration_sec: Number(e.target.value) })}
                    className="studio-input w-20 rounded-md px-2 py-1 text-xs"
                    aria-label="分段时长秒数"
                  />
                  <span className="text-[11px] text-[var(--text-muted)]">秒</span>
                  <input
                    type="text"
                    value={seg.camera ?? ''}
                    onChange={(e) => updateSegment(idx, { camera: e.target.value })}
                    placeholder="机位 / 运镜"
                    className="studio-input flex-1 rounded-md px-2.5 py-1 text-xs"
                  />
                  {segments.length > 1 && (
                    <button
                      type="button"
                      onClick={() => removeSegment(idx)}
                      className="rounded-md p-1 text-[var(--status-err)] hover:bg-[var(--status-err-soft)]"
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </button>
                  )}
                </div>
                <textarea
                  rows={2}
                  value={seg.prompt}
                  onChange={(e) => updateSegment(idx, { prompt: e.target.value })}
                  placeholder="输入该分镜的画面主体、动作与光影提示词..."
                  className="studio-input mt-2 w-full rounded-lg px-2.5 py-1.5 text-xs"
                />
              </div>
            ))}
          </div>
        </div>

        <div className="mt-5 flex items-center justify-end gap-2 border-t border-[var(--border-subtle)] pt-3">
          <button
            type="button"
            onClick={onClose}
            className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-1.5 text-xs font-medium text-[var(--text-secondary)]"
          >
            取消
          </button>
          <button
            type="submit"
            disabled={submitting}
            className="rounded-lg bg-[var(--accent)] px-4 py-1.5 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-60"
          >
            {submitting ? '保存中...' : '保存导演包'}
          </button>
        </div>
      </form>
    </div>
  );
};
