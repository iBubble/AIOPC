import React from 'react';
import { Coins } from 'lucide-react';
import { usePointsPricing } from '@/hooks/usePointsPricing';

export interface PointsCostBadgeProps {
  pricingKey: string;
  quantity?: number;
  variant?: 'on-accent' | 'pill' | 'subtle';
  className?: string;
}

/** 按钮旁积分扣减标签：支持按数量动态计算、余额不足警示及关闭计费时展示「限免 · 原 X 分」 */
export const PointsCostBadge: React.FC<PointsCostBadgeProps> = ({
  pricingKey,
  quantity = 1,
  variant = 'pill',
  className = '',
}) => {
  const { billingEnabled, isLoggedIn, balance, calcCost } = usePointsPricing();
  const { unitCost, totalCost, unitDesc, enabled } = calcCost(pricingKey, quantity);
  if (!enabled || totalCost <= 0) return null;

  const qty = Math.max(1, Math.round(quantity || 1));
  const insufficient = billingEnabled && isLoggedIn && balance < totalCost;
  const unitHint = qty > 1 ? `（${unitCost} 分/${unitDesc} × ${qty}）` : `（${unitCost} 分/${unitDesc}）`;

  if (!billingEnabled) {
    return (
      <span
        title={`当前全站计费已关闭，限时免费体验${unitHint}`}
        className={`inline-flex items-center gap-1 rounded-full border px-2 py-0.5 font-mono text-[10px] font-medium whitespace-nowrap ${
          variant === 'on-accent'
            ? 'border-white/30 bg-white/15 text-white/95'
            : 'border-[var(--status-ok)]/40 bg-[var(--status-ok-soft)] text-[var(--status-ok)]'
        } ${className}`}
      >
        <span>限免 · 原 {totalCost} 分</span>
      </span>
    );
  }

  const label = qty > 1 ? `共 ${totalCost} 分` : `${totalCost} 分`;
  const title = insufficient
    ? `积分余额不足：当前 ${balance} 分，需要 ${totalCost} 分${unitHint}`
    : `本次将扣减 ${totalCost} 积分${unitHint}，失败不扣分`;

  if (insufficient) {
    return (
      <span
        title={title}
        className={`inline-flex items-center gap-1 rounded-full border border-[var(--status-err)] bg-[var(--status-err-soft)] px-2 py-0.5 font-mono text-[10px] font-semibold text-[var(--status-err)] whitespace-nowrap ${className}`}
      >
        <Coins className="h-2.5 w-2.5" />
        <span>需 {totalCost} 分·余额不足</span>
      </span>
    );
  }

  const toneClass =
    variant === 'on-accent'
      ? 'border-white/30 bg-white/15 text-white'
      : variant === 'subtle'
        ? 'border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
        : 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent)]';

  return (
    <span
      title={title}
      className={`inline-flex items-center gap-1 rounded-full border px-2 py-0.5 font-mono text-[10px] font-medium whitespace-nowrap ${toneClass} ${className}`}
    >
      <Coins className="h-2.5 w-2.5" />
      <span>{label}</span>
    </span>
  );
};
