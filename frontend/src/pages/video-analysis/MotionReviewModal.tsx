import React, { useEffect, useState } from 'react';
import { CheckCircle2, ShieldCheck, X } from 'lucide-react';
import type { MotionTemplateItem, ReviewChecklist } from './types';

interface MotionReviewModalProps {
  item: MotionTemplateItem | null;
  onClose: () => void;
  onApprove: (item: MotionTemplateItem, checklist: ReviewChecklist, note: string) => Promise<void>;
}

const CHECK_ITEMS: { key: keyof ReviewChecklist; label: string; desc: string }[] = [
  { key: 'subject_clear', label: '主体清晰', desc: '人物头肩、躯干与四肢轮廓完整，无背景误检污染' },
  { key: 'motion_smooth', label: '动作连贯', desc: '关键帧过渡自然，无明显跳帧、掉帧或肢体瞬移' },
  { key: 'no_ghosting', label: '无重影闪烁', desc: '白模/深度时序稳定，无双影拖尾与边缘高频闪烁' },
];

/**
 * 动作模板质量验收抽屉弹窗：勾选 3 项质量项并保存验收结果
 */
export const MotionReviewModal: React.FC<MotionReviewModalProps> = ({ item, onClose, onApprove }) => {
  const [checklist, setChecklist] = useState<ReviewChecklist>({
    subject_clear: true,
    motion_smooth: true,
    no_ghosting: true,
  });
  const [note, setNote] = useState('');
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    if (!item) return;
    const defaultPassed = item.review_status === 'approved' || item.approved === true || item.is_public === true;
    setChecklist({
      subject_clear: item.review_checklist?.subject_clear ?? defaultPassed,
      motion_smooth: item.review_checklist?.motion_smooth ?? defaultPassed,
      no_ghosting: item.review_checklist?.no_ghosting ?? defaultPassed,
    });
    setNote('');
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [item, onClose]);

  if (!item) return null;

  const allChecked = checklist.subject_clear && checklist.motion_smooth && checklist.no_ghosting;

  const toggle = (key: keyof ReviewChecklist) => {
    setChecklist((prev) => ({ ...prev, [key]: !prev[key] }));
  };

  const handleSubmit = async () => {
    setSubmitting(true);
    try {
      await onApprove(item, checklist, note.trim());
      onClose();
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div
      onClick={onClose}
      className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] p-4"
    >
      <div
        onClick={(e) => e.stopPropagation()}
        className="studio-card w-full max-w-lg rounded-2xl p-5 shadow-[var(--shadow-popover)]"
      >
        <div className="mb-4 flex items-center justify-between">
          <div className="flex items-center gap-2">
            <ShieldCheck className="h-4 w-4 text-[var(--accent)]" />
            <h3 className="text-base font-semibold text-[var(--text-primary)]">白模与深度质量验收</h3>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="rounded-lg p-1 text-[var(--text-muted)] hover:bg-[var(--bg-hover)]"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="mb-4 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3 text-xs">
          <div className="font-semibold text-[var(--text-primary)]">{item.name}</div>
          <div className="mt-1 flex flex-wrap gap-2 font-mono text-[11px] text-[var(--text-muted)]">
            <span>ID: {item.id}</span>
            <span>· {item.template_type === 'white_model' ? '人体白模' : '时序深度'}</span>
            <span>· {item.long_side}px / {item.window_sec}s</span>
          </div>
        </div>

        <div className="space-y-2.5">
          {CHECK_ITEMS.map((c) => {
            const active = checklist[c.key];
            return (
              <label
                key={c.key}
                className={`flex cursor-pointer items-start gap-3 rounded-xl border p-3 transition-colors ${
                  active
                    ? 'border-[var(--accent-border)] bg-[var(--accent-soft)]'
                    : 'border-[var(--border-subtle)] bg-[var(--bg-input)]'
                }`}
              >
                <input
                  type="checkbox"
                  checked={active}
                  onChange={() => toggle(c.key)}
                  className="mt-0.5 h-4 w-4 accent-[var(--accent)]"
                />
                <div className="min-w-0 flex-1">
                  <div className="text-xs font-semibold text-[var(--text-primary)]">{c.label}</div>
                  <div className="mt-0.5 text-[11px] text-[var(--text-secondary)]">{c.desc}</div>
                </div>
              </label>
            );
          })}
        </div>

        <div className="mt-4">
          <label className="mb-1 block text-xs font-medium text-[var(--text-secondary)]">验收备注（可选）</label>
          <input
            type="text"
            value={note}
            onChange={(e) => setNote(e.target.value)}
            placeholder="例如：正面口播手势完整，可直接送往白模动作迁移"
            className="studio-input w-full rounded-xl px-3 py-2 text-xs"
          />
        </div>

        <div className="mt-5 flex items-center justify-between gap-2">
          <span className="text-[11px] text-[var(--text-muted)]">
            {allChecked ? '3 项质检已全部勾选，确认后标记为已通过' : '未全选将保持待验收/驳回态'}
          </span>
          <div className="flex gap-2">
            <button
              type="button"
              onClick={onClose}
              className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-1.5 text-xs font-medium text-[var(--text-secondary)]"
            >
              取消
            </button>
            <button
              type="button"
              disabled={submitting}
              onClick={handleSubmit}
              className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--accent)] px-4 py-1.5 text-xs font-medium text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
            >
              <CheckCircle2 className="h-3.5 w-3.5" />
              <span>{submitting ? '提交中...' : allChecked ? '确认通过验收' : '保存质检状态'}</span>
            </button>
          </div>
        </div>
      </div>
    </div>
  );
};
