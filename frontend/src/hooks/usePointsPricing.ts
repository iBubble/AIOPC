import { useCallback, useMemo } from 'react';
import { useAuth } from '@/contexts/AuthContext';
import { notifyPointsInsufficient } from '@/lib/api';
import type { PointsPricingItem } from '@/types/api';

/** 读取全站积分计费总开关、实时定价规则及余额预检 Hook */
export function usePointsPricing() {
  const { bootstrap, user } = useAuth();
  const billingEnabled = Boolean(bootstrap.points_billing_enabled);
  const pricingMap = bootstrap.points_pricing ?? {};
  const isLoggedIn = Boolean(user);
  const balance = Number(user?.points_balance ?? user?.credits ?? 0);

  const getRule = useCallback(
    (pricingKey: string): PointsPricingItem | null => {
      if (!pricingKey) return null;
      return pricingMap[pricingKey] ?? null;
    },
    [pricingMap],
  );

  const calcCost = useCallback(
    (pricingKey: string, quantity = 1) => {
      const rule = pricingMap[pricingKey];
      const qty = Math.max(1, Math.round(quantity || 1));
      if (!rule || !rule.enabled || rule.cost_points <= 0) {
        return { unitCost: 0, totalCost: 0, unitDesc: rule?.unit_desc || '次', enabled: false, rule: rule ?? null };
      }
      return {
        unitCost: rule.cost_points,
        totalCost: rule.cost_points * qty,
        unitDesc: rule.unit_desc || '次',
        enabled: true,
        rule,
      };
    },
    [pricingMap],
  );

  const isInsufficient = useCallback(
    (pricingKey: string, quantity = 1): boolean => {
      if (!billingEnabled || !isLoggedIn) return false;
      const { totalCost } = calcCost(pricingKey, quantity);
      return totalCost > 0 && balance < totalCost;
    },
    [billingEnabled, isLoggedIn, balance, calcCost],
  );

  const guardPoints = useCallback(
    (pricingKey: string, quantity = 1): boolean => {
      if (!billingEnabled || !isLoggedIn) return true;
      const { totalCost } = calcCost(pricingKey, quantity);
      if (totalCost > 0 && balance < totalCost) {
        notifyPointsInsufficient({
          message: `积分不足：本次需要 ${totalCost} 分，当前余额 ${balance} 分，还差 ${totalCost - balance} 分，请先充值或兑换会员卡密`,
          required_points: totalCost,
          current_balance: balance,
          shortfall: totalCost - balance,
          pricing_key: pricingKey,
          quantity: Math.max(1, Math.round(quantity || 1)),
        });
        return false;
      }
      return true;
    },
    [billingEnabled, isLoggedIn, balance, calcCost],
  );

  return useMemo(
    () => ({
      billingEnabled,
      isLoggedIn,
      balance,
      pricingMap,
      getRule,
      calcCost,
      isInsufficient,
      guardPoints,
    }),
    [billingEnabled, isLoggedIn, balance, pricingMap, getRule, calcCost, isInsufficient, guardPoints],
  );
}
