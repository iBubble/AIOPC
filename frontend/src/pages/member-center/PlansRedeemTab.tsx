import React, { useCallback, useEffect, useState } from 'react';
import { Check, Crown, Gift, RefreshCw, Sparkles, Ticket } from 'lucide-react';
import { useAuth } from '@/contexts/AuthContext';
import { api } from '@/lib/api';
import type { MemberPlanItem } from './types';

interface PlansRedeemTabProps {
  onRedeemed: () => void;
}

interface RawPlanItem {
  tier?: string;
  name?: string;
  price_cny?: number;
  price_label?: string;
  badge?: string;
  monthly_points?: number | string;
  storage_gb?: number;
  storage_quota?: string;
  concurrency?: string;
  features?: string[];
}

function normalizePlan(raw: RawPlanItem): MemberPlanItem {
  const tier = String(raw.tier || 'free').toLowerCase();
  const priceLabel =
    raw.price_label ||
    (typeof raw.price_cny === 'number'
      ? raw.price_cny <= 0
        ? '¥0 / 月'
        : `¥${raw.price_cny.toLocaleString()} / 月`
      : '以实际配置为准');
  const monthlyPoints =
    typeof raw.monthly_points === 'number'
      ? `${raw.monthly_points.toLocaleString()} 积分`
      : raw.monthly_points || '--';
  const storageQuota =
    raw.storage_quota ||
    (typeof raw.storage_gb === 'number'
      ? raw.storage_gb >= 1024
        ? `${(raw.storage_gb / 1024).toFixed(raw.storage_gb % 1024 === 0 ? 0 : 1)} TB`
        : `${raw.storage_gb} GB`
      : '--');
  const badge = raw.badge || (tier === 'pro' ? '推荐' : tier === 'studio' ? '团队优选' : undefined);
  return {
    tier,
    name: raw.name || tier.toUpperCase(),
    price_label: priceLabel,
    badge,
    monthly_points: monthlyPoints,
    storage_quota: storageQuota,
    concurrency: raw.concurrency,
    features: Array.isArray(raw.features) ? raw.features : [],
  };
}

export const PlansRedeemTab: React.FC<PlansRedeemTabProps> = ({ onRedeemed }) => {
  const { user, refreshMe, openAuthModal } = useAuth();
  const [plans, setPlans] = useState<MemberPlanItem[]>([]);
  const [serverTier, setServerTier] = useState<string>('');
  const [loadingPlans, setLoadingPlans] = useState(false);
  const [plansError, setPlansError] = useState<string | null>(null);
  const [code, setCode] = useState('');
  const [redeeming, setRedeeming] = useState(false);
  const [feedback, setFeedback] = useState<{ ok: boolean; text: string } | null>(null);

  const loadPlans = useCallback(async () => {
    setLoadingPlans(true);
    setPlansError(null);
    try {
      const res = await api.get<{
        current?: { tier?: string };
        plans?: RawPlanItem[];
        items?: RawPlanItem[];
      } | RawPlanItem[]>('/api/v1/member/plans');
      const rawList = Array.isArray(res)
        ? res
        : Array.isArray(res?.plans)
          ? res.plans
          : Array.isArray(res?.items)
            ? res.items
            : [];
      setPlans(rawList.map(normalizePlan));
      if (!Array.isArray(res) && res?.current?.tier) {
        setServerTier(res.current.tier.toLowerCase());
      }
    } catch (err) {
      setPlans([]);
      setPlansError(err instanceof Error ? err.message : '加载套餐档位失败，请登录后重试。');
    } finally {
      setLoadingPlans(false);
    }
  }, []);

  useEffect(() => {
    void loadPlans();
  }, [loadPlans, user?.id]);

  const currentTier = (serverTier || user?.plan_name || 'free').toLowerCase();

  const handleCodeInput = (raw: string) => {
    const cleaned = raw.toUpperCase().replace(/[^A-Z0-9-]/g, '');
    setCode(cleaned);
  };

  const handleRedeem = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!user) return openAuthModal('login');
    const normalized = code.trim().toUpperCase();
    if (normalized.length < 6) {
      return setFeedback({ ok: false, text: '请输入有效的会员激活卡密（至少 6 位大写字母或数字）。' });
    }
    setRedeeming(true);
    setFeedback(null);
    try {
      const res = await api.post<{
        tier?: string;
        added_points?: number;
        bonus_points?: number;
        added_days?: number;
        message?: string;
      }>('/api/v1/member/redeem', { code: normalized });
      setCode('');
      await refreshMe();
      await loadPlans();
      onRedeemed();
      const gainedPoints = res?.added_points ?? res?.bonus_points;
      const extra = [
        res?.tier ? `当前档位 ${res.tier.toUpperCase()}` : '',
        typeof res?.added_days === 'number' && res.added_days > 0 ? `有效期 +${res.added_days} 天` : '',
        typeof gainedPoints === 'number' && gainedPoints > 0 ? `到账 +${gainedPoints.toLocaleString()} 积分` : '',
      ]
        .filter(Boolean)
        .join('，');
      setFeedback({
        ok: true,
        text: res?.message || (extra ? `卡密核销成功：${extra}！` : '卡密核销成功，账户权益与积分已刷新！'),
      });
    } catch (err) {
      setFeedback({ ok: false, text: err instanceof Error ? err.message : '卡密无效或已被核销，请检查后重试。' });
    } finally {
      setRedeeming(false);
    }
  };

  return (
    <div className="space-y-6">
      {/* 醒目卡密兑换核销框 */}
      <form
        onSubmit={(e) => void handleRedeem(e)}
        className="studio-card rounded-2xl border-[var(--accent-border)] p-5"
        style={{ backgroundImage: 'linear-gradient(135deg, var(--accent-soft) 0%, transparent 55%)' }}
      >
        <div className="flex flex-col gap-4 lg:flex-row lg:items-center lg:justify-between">
          <div>
            <div className="inline-flex items-center gap-1.5 text-xs font-semibold text-[var(--accent)]">
              <Ticket className="h-4 w-4" />
              <span>卡密兑换与权益即时核销</span>
            </div>
            <h2 className="mt-1 text-base font-semibold text-[var(--text-primary)]">
              输入激活码立即解锁套餐档位与算力积分
            </h2>
            <p className="mt-0.5 text-xs text-[var(--text-secondary)]">
              输入时自动转为大写格式（示例：<code className="font-mono">OPC-PRO-2026XXXX</code>），核销后立刻同步工作空间额度。
            </p>
          </div>

          <div className="flex w-full flex-col gap-2 sm:flex-row lg:w-auto">
            <input
              type="text"
              value={code}
              onChange={(e) => handleCodeInput(e.target.value)}
              placeholder="输入大写卡密兑换码..."
              className="studio-input w-full rounded-xl px-3.5 py-2.5 font-mono text-xs tracking-wider sm:w-64"
            />
            <button
              type="submit"
              disabled={redeeming}
              className="inline-flex shrink-0 items-center justify-center gap-1.5 rounded-xl bg-[var(--accent)] px-5 py-2.5 text-xs font-semibold text-[var(--accent-fg)] hover:bg-[var(--accent-hover)] disabled:opacity-60"
            >
              <Gift className="h-4 w-4" />
              <span>{redeeming ? '核销中...' : '立即核销卡密'}</span>
            </button>
          </div>
        </div>

        {feedback && (
          <div
            className={`mt-3 rounded-xl border border-[var(--border-subtle)] px-3.5 py-2 text-xs ${
              feedback.ok
                ? 'bg-[var(--status-ok-soft)] text-[var(--status-ok)]'
                : 'bg-[var(--status-err-soft)] text-[var(--status-err)]'
            }`}
          >
            {feedback.text}
          </div>
        )}
      </form>

      {/* 会员套餐权益对比卡片（真实接口驱动） */}
      {plansError && (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--status-err)] bg-[var(--status-err-soft)] px-3.5 py-2.5 text-xs text-[var(--status-err)]">
          <span>{plansError}</span>
          <button
            type="button"
            onClick={() => void loadPlans()}
            className="inline-flex items-center gap-1 rounded-lg border border-[var(--status-err)] px-2.5 py-1 font-medium"
          >
            <RefreshCw className="h-3 w-3" />
            <span>重新加载</span>
          </button>
        </div>
      )}

      {loadingPlans && plans.length === 0 ? (
        <div className="studio-card rounded-2xl p-8 text-center text-xs text-[var(--text-muted)]">
          正在加载服务端套餐与权益档位...
        </div>
      ) : plans.length === 0 ? (
        <div className="studio-card rounded-2xl p-8 text-center text-xs text-[var(--text-muted)]">
          暂无可展示的套餐档位，请登录后点击重试同步。
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-4">
          {plans.map((plan) => {
            const isCurrent = currentTier === plan.tier.toLowerCase();
            const highlight = plan.tier === 'pro' || isCurrent;
            return (
              <article
                key={plan.tier}
                className={`studio-card flex flex-col justify-between rounded-2xl p-5 ${
                  highlight ? 'border-[var(--accent-border)] ring-1 ring-[var(--accent-soft)]' : ''
                }`}
              >
                <div>
                  <div className="flex items-center justify-between gap-2">
                    <span className="inline-flex items-center gap-1 font-mono text-xs font-semibold uppercase text-[var(--accent)]">
                      <Crown className="h-3.5 w-3.5" />
                      {plan.tier}
                    </span>
                    {isCurrent ? (
                      <span className="rounded-full bg-[var(--status-ok-soft)] px-2 py-0.5 text-[10px] font-semibold text-[var(--status-ok)]">
                        当前生效
                      </span>
                    ) : plan.badge ? (
                      <span className="inline-flex items-center gap-0.5 rounded-full bg-[var(--accent-soft)] px-2 py-0.5 text-[10px] font-semibold text-[var(--accent)]">
                        <Sparkles className="h-2.5 w-2.5" />
                        {plan.badge}
                      </span>
                    ) : null}
                  </div>

                  <h3 className="mt-2 text-sm font-semibold text-[var(--text-primary)]">{plan.name}</h3>
                  <div className="mt-2 font-mono text-xl font-bold text-[var(--text-primary)]">
                    {plan.price_label}
                  </div>

                  <div className="mt-3 space-y-1.5 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-3 text-xs">
                    <div className="flex justify-between">
                      <span className="text-[var(--text-muted)]">月度算力</span>
                      <span className="font-semibold text-[var(--text-primary)]">{plan.monthly_points}</span>
                    </div>
                    <div className="flex justify-between">
                      <span className="text-[var(--text-muted)]">存储空间</span>
                      <span className="font-semibold text-[var(--text-primary)]">{plan.storage_quota}</span>
                    </div>
                    {plan.concurrency && (
                      <div className="flex justify-between">
                        <span className="text-[var(--text-muted)]">任务并发</span>
                        <span className="font-semibold text-[var(--text-primary)]">{plan.concurrency}</span>
                      </div>
                    )}
                  </div>

                  <ul className="mt-4 space-y-2 text-xs text-[var(--text-secondary)]">
                    {plan.features.map((feat) => (
                      <li key={feat} className="flex items-start gap-2">
                        <Check className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[var(--status-ok)]" />
                        <span>{feat}</span>
                      </li>
                    ))}
                  </ul>
                </div>

                <div className="mt-5 border-t border-[var(--border-subtle)] pt-3">
                  <div className="text-center text-[11px] text-[var(--text-muted)]">
                    {isCurrent ? '您当前正在使用此档位权益' : '支持通过上方卡密兑换或联系顾问升级'}
                  </div>
                </div>
              </article>
            );
          })}
        </div>
      )}
    </div>
  );
};
