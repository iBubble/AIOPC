import React, { useEffect, useState } from 'react';
import { Coins, Loader2 } from 'lucide-react';
import { AdminModal, adjustUserPoints, type PointsUserAccount } from '../api/coreApi';

interface AdjustPointsModalProps {
  account: PointsUserAccount | null;
  onClose: () => void;
  onSuccess: (msg: string) => void;
}

const DELTA_PRESETS = [100, 500, 1000, -100, -500];
const REASON_PRESETS = ['后台人工充值', '活动奖励补贴', '异常任务补偿', '违规扣减积分'];

/** 用户积分充扣调账弹窗 */
export const AdjustPointsModal: React.FC<AdjustPointsModalProps> = ({ account, onClose, onSuccess }) => {
  const [delta, setDelta] = useState(100);
  const [reason, setReason] = useState('');
  const [allowNegative, setAllowNegative] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!account) return;
    setDelta(100);
    setReason('');
    setAllowNegative(false);
    setError('');
  }, [account]);

  const projected = (account?.points_balance ?? 0) + (Number.isFinite(delta) ? Math.trunc(delta) : 0);

  const handleSubmit = async (ev: React.FormEvent) => {
    ev.preventDefault();
    if (!account) return;
    setError('');
    const intDelta = Math.trunc(Number(delta));
    if (!Number.isFinite(intDelta) || intDelta === 0) {
      setError('请输入非零整数的积分增减值');
      return;
    }
    if (!reason.trim()) {
      setError('请填写必选的积分变动原因以便审计追溯');
      return;
    }
    setSubmitting(true);
    try {
      const res = await adjustUserPoints({
        user_id: account.user_id,
        delta: intDelta,
        reason: reason.trim(),
        allow_negative: allowNegative,
      });
      onSuccess(`已为「${account.username}」调账 ${intDelta > 0 ? `+${intDelta}` : intDelta} 积分，当前余额 ${res.balance_after.toLocaleString()} pts`);
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : '积分调账失败');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <AdminModal
      open={Boolean(account)}
      onClose={onClose}
      eyebrow="POINTS LEDGER ADJUSTMENT"
      title={account ? `积分充扣调账 · ${account.username}` : '积分充扣调账'}
    >
      <form onSubmit={(e) => void handleSubmit(e)} className="space-y-4 text-xs">
        <div className="flex items-center justify-between rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3.5 py-2.5">
          <div>
            <div className="text-[11px] text-[var(--text-muted)]">当前积分余额</div>
            <div className="font-mono text-base font-semibold text-[var(--text-primary)]">
              {(account?.points_balance ?? 0).toLocaleString()} pts
            </div>
          </div>
          <div className="text-right">
            <div className="text-[11px] text-[var(--text-muted)]">调账后预计余额</div>
            <div className={`font-mono text-base font-semibold ${projected < 0 ? 'text-[var(--status-err)]' : 'text-[var(--accent)]'}`}>
              {projected.toLocaleString()} pts
            </div>
          </div>
        </div>

        <div className="space-y-1.5">
          <span className="block font-medium text-[var(--text-secondary)]">增减积分数值（正数为充值，负数为扣减）*</span>
          <input type="number" step={1} required value={delta} onChange={(e) => setDelta(Number(e.target.value))} className="studio-input w-full rounded-xl px-3 py-2 font-mono text-sm" />
          <div className="flex flex-wrap gap-1.5">
            {DELTA_PRESETS.map((v) => (
              <button key={v} type="button" onClick={() => setDelta(v)} className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2.5 py-1 font-mono text-[11px] text-[var(--text-secondary)] hover:border-[var(--accent-border)] hover:text-[var(--accent)]">
                {v > 0 ? `+${v}` : v}
              </button>
            ))}
          </div>
        </div>

        <div className="space-y-1.5">
          <span className="block font-medium text-[var(--text-secondary)]">变动原因（必填，记入审计日志）*</span>
          <input required value={reason} onChange={(e) => setReason(e.target.value)} placeholder="例如：活动奖励补贴 / 异常任务补偿" className="studio-input w-full rounded-xl px-3 py-2" />
          <div className="flex flex-wrap gap-1.5">
            {REASON_PRESETS.map((item) => (
              <button key={item} type="button" onClick={() => setReason(item)} className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-2 py-0.5 text-[11px] text-[var(--text-muted)] hover:text-[var(--text-primary)]">
                {item}
              </button>
            ))}
          </div>
        </div>

        <label className="flex cursor-pointer items-center gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-3 py-2">
          <input type="checkbox" checked={allowNegative} onChange={(e) => setAllowNegative(e.target.checked)} className="h-3.5 w-3.5 accent-[var(--accent)]" />
          <span className="text-[var(--text-secondary)]">允许扣减后余额低于 0（默认拦截透支）</span>
        </label>

        {error && <div className="rounded-xl border border-[var(--status-err)] bg-[var(--status-err-soft)] px-3 py-2 text-[var(--status-err)]">{error}</div>}

        <div className="flex justify-end gap-2 pt-1">
          <button type="button" onClick={onClose} className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-4 py-2 font-medium text-[var(--text-secondary)]">取消</button>
          <button type="submit" disabled={submitting} className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-50">
            {submitting ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Coins className="h-3.5 w-3.5" />}
            <span>{submitting ? '提交中...' : '确认调账'}</span>
          </button>
        </div>
      </form>
    </AdminModal>
  );
};
