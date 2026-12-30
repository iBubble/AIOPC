import React, { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { AlertTriangle, Crown, X } from 'lucide-react';
import { subscribePointsInsufficient, type InsufficientPointsDetail } from '@/lib/api';
import { useEscapeKey } from '@/lib/useEscapeKey';

/** 全局积分不足拦截弹窗：响应 code=40201 / HTTP 402 或本地预检拦截 */
export const InsufficientPointsModal: React.FC = () => {
  const navigate = useNavigate();
  const [detail, setDetail] = useState<InsufficientPointsDetail | null>(null);

  useEffect(() => {
    return subscribePointsInsufficient((next) => {
      setDetail(next);
    });
  }, []);

  useEscapeKey(Boolean(detail), () => setDetail(null));

  if (!detail) return null;

  const hasBreakdown =
    typeof detail.required_points === 'number' && typeof detail.current_balance === 'number';

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-labelledby="insufficient-points-title"
      className="fixed inset-0 z-[90] flex items-center justify-center bg-black/55 p-4 backdrop-blur-xs"
      onClick={() => setDetail(null)}
    >
      <div
        className="studio-card w-full max-w-md rounded-2xl border border-[var(--status-err)]/40 bg-[var(--bg-surface)] p-5 shadow-[var(--shadow-popover)]"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-start justify-between gap-3">
          <div className="flex items-center gap-2.5">
            <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl border border-[var(--status-err)]/40 bg-[var(--status-err-soft)] text-[var(--status-err)]">
              <AlertTriangle className="h-5 w-5" />
            </span>
            <div>
              <h3 id="insufficient-points-title" className="text-base font-semibold text-[var(--text-primary)]">
                积分余额不足
              </h3>
              <p className="text-xs text-[var(--text-muted)]">积分扣减不可低于 0，请补充后继续</p>
            </div>
          </div>
          <button
            type="button"
            onClick={() => setDetail(null)}
            aria-label="关闭弹窗"
            className="rounded-lg p-1 text-[var(--text-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="mt-4 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3.5 text-xs text-[var(--text-secondary)] leading-relaxed">
          {detail.message}
        </div>

        {hasBreakdown && (
          <div className="mt-3 grid grid-cols-3 gap-2 text-center">
            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-canvas)] px-2 py-2">
              <div className="text-[11px] text-[var(--text-muted)]">当前余额</div>
              <div className="mt-0.5 font-mono text-sm font-semibold text-[var(--text-primary)]">
                {detail.current_balance?.toLocaleString()} 分
              </div>
            </div>
            <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-canvas)] px-2 py-2">
              <div className="text-[11px] text-[var(--text-muted)]">本次需扣</div>
              <div className="mt-0.5 font-mono text-sm font-semibold text-[var(--accent)]">
                {detail.required_points?.toLocaleString()} 分
              </div>
            </div>
            <div className="rounded-xl border border-[var(--status-err)]/30 bg-[var(--status-err-soft)] px-2 py-2">
              <div className="text-[11px] text-[var(--status-err)]">还差积分</div>
              <div className="mt-0.5 font-mono text-sm font-semibold text-[var(--status-err)]">
                {(detail.shortfall ?? Math.max(0, (detail.required_points ?? 0) - (detail.current_balance ?? 0))).toLocaleString()} 分
              </div>
            </div>
          </div>
        )}

        <div className="mt-5 flex items-center justify-end gap-2.5">
          <button
            type="button"
            onClick={() => setDetail(null)}
            className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] px-4 py-2 text-xs font-medium text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
          >
            我知道了
          </button>
          <button
            type="button"
            onClick={() => {
              setDetail(null);
              navigate('/member-center?tab=plans');
            }}
            className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 py-2 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)]"
          >
            <Crown className="h-3.5 w-3.5" />
            <span>去充值 / 核销卡密</span>
          </button>
        </div>
      </div>
    </div>
  );
};
