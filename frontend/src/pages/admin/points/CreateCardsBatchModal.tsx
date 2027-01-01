import React, { useEffect, useState } from 'react';
import { Check, Copy, Loader2, Ticket } from 'lucide-react';
import { copyTextToClipboard } from '@/lib/clipboard';
import { AdminModal, createActivationCardsBatch, type ActivationCardItem } from '../api/coreApi';

interface CreateCardsBatchModalProps {
  open: boolean;
  onClose: () => void;
  onCreated: (count: number) => void;
}

/** 批量生成会员积分卡密弹窗（数量 1-200，生成后支持一键复制全部卡密） */
export const CreateCardsBatchModal: React.FC<CreateCardsBatchModalProps> = ({ open, onClose, onCreated }) => {
  const [count, setCount] = useState(10);
  const [tier, setTier] = useState('pro');
  const [durationDays, setDurationDays] = useState(30);
  const [pointsValue, setPointsValue] = useState(2000);
  const [prefix, setPrefix] = useState('OPC');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');
  const [generated, setGenerated] = useState<ActivationCardItem[]>([]);
  const [copiedAll, setCopiedAll] = useState(false);

  useEffect(() => {
    if (!open) return;
    setCount(10);
    setTier('pro');
    setDurationDays(30);
    setPointsValue(2000);
    setPrefix('OPC');
    setError('');
    setGenerated([]);
    setCopiedAll(false);
  }, [open]);

  const handleSubmit = async (ev: React.FormEvent) => {
    ev.preventDefault();
    setError('');
    const n = Math.trunc(count);
    if (n < 1 || n > 200) {
      setError('单批次生成数量须介于 1 至 200 张之间');
      return;
    }
    setSubmitting(true);
    try {
      const res = await createActivationCardsBatch({
        count: n,
        tier,
        duration_days: Math.max(1, Math.trunc(durationDays)),
        points_value: Math.max(0, Math.trunc(pointsValue)),
        prefix: prefix.trim().toUpperCase() || undefined,
      });
      const list = res.items ?? res.cards ?? [];
      setGenerated(list);
      onCreated(list.length || n);
    } catch (err) {
      setError(err instanceof Error ? err.message : '批量生成卡密失败');
    } finally {
      setSubmitting(false);
    }
  };

  const handleCopyAll = async () => {
    const text = generated.map((c) => c.code).join('\n');
    if (await copyTextToClipboard(text)) {
      setCopiedAll(true);
      window.setTimeout(() => setCopiedAll(false), 2000);
    }
  };

  return (
    <AdminModal open={open} onClose={onClose} eyebrow="CARD BATCH GENERATOR" title="批量生成会员积分卡密">
      {generated.length > 0 ? (
        <div className="space-y-4 text-xs">
          <div className="rounded-xl border border-[var(--status-ok)] bg-[var(--status-ok-soft)] px-3.5 py-2.5 text-[var(--status-ok)]">
            已成功生成 <strong>{generated.length}</strong> 张新卡密，请及时复制并妥善保管。
          </div>
          <div className="max-h-56 overflow-y-auto rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3 font-mono text-[11px] space-y-1">
            {generated.map((item) => (
              <div key={item.id || item.code} className="flex items-center justify-between text-[var(--text-primary)]">
                <span>{item.code}</span>
                <span className="text-[var(--text-muted)]">{item.points_value} pts</span>
              </div>
            ))}
          </div>
          <div className="flex justify-end gap-2">
            <button type="button" onClick={() => void handleCopyAll()} className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3.5 py-2 font-semibold text-[var(--accent)]">
              {copiedAll ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
              <span>{copiedAll ? '已复制全部' : '一键复制全部卡密'}</span>
            </button>
            <button type="button" onClick={onClose} className="rounded-xl bg-[var(--accent)] px-4 py-2 font-semibold text-[var(--accent-fg)]">完成</button>
          </div>
        </div>
      ) : (
        <form onSubmit={(e) => void handleSubmit(e)} className="space-y-4 text-xs">
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <label className="block space-y-1">
              <span className="font-medium text-[var(--text-secondary)]">生成数量 (1–200) *</span>
              <input type="number" min={1} max={200} required value={count} onChange={(e) => setCount(Number(e.target.value))} className="studio-input w-full rounded-xl px-3 py-2 font-mono" />
            </label>
            <label className="block space-y-1">
              <span className="font-medium text-[var(--text-secondary)]">会员等级 *</span>
              <select value={tier} onChange={(e) => setTier(e.target.value)} className="studio-input w-full rounded-xl px-3 py-2">
                <option value="free">免费版 Free</option>
                <option value="pro">专业版 Pro</option>
                <option value="studio">工作室 Studio</option>
                <option value="enterprise">企业版 Enterprise</option>
              </select>
            </label>
            <label className="block space-y-1">
              <span className="font-medium text-[var(--text-secondary)]">会员有效天数 *</span>
              <input type="number" min={1} max={3650} required value={durationDays} onChange={(e) => setDurationDays(Number(e.target.value))} className="studio-input w-full rounded-xl px-3 py-2 font-mono" />
            </label>
            <label className="block space-y-1">
              <span className="font-medium text-[var(--text-secondary)]">附赠积分面值 *</span>
              <input type="number" min={0} required value={pointsValue} onChange={(e) => setPointsValue(Number(e.target.value))} className="studio-input w-full rounded-xl px-3 py-2 font-mono" />
            </label>
          </div>
          <label className="block space-y-1">
            <span className="font-medium text-[var(--text-secondary)]">卡密前缀（可选）</span>
            <input maxLength={12} value={prefix} onChange={(e) => setPrefix(e.target.value)} placeholder="如 OPC 或 VIP" className="studio-input w-full rounded-xl px-3 py-2 font-mono uppercase" />
          </label>
          {error && <div className="rounded-xl border border-[var(--status-err)] bg-[var(--status-err-soft)] px-3 py-2 text-[var(--status-err)]">{error}</div>}
          <div className="flex justify-end gap-2 pt-1">
            <button type="button" onClick={onClose} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-4 py-2 font-medium text-[var(--text-secondary)]">取消</button>
            <button type="submit" disabled={submitting} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
              {submitting ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Ticket className="h-3.5 w-3.5" />}
              <span>{submitting ? '生成中...' : '立即生成卡密'}</span>
            </button>
          </div>
        </form>
      )}
    </AdminModal>
  );
};
