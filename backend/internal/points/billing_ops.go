package points

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// ListPricingRules 返回全站各功能模块积分定价规则（无数据库连接时返回内置默认规则）。
func (s *Service) ListPricingRules(ctx context.Context) ([]PricingRule, error) {
	if s == nil || s.store == nil {
		return BuiltinPricingRules(), nil
	}
	rules, err := s.store.ListPricingRules(ctx)
	if err != nil {
		return nil, err
	}
	if len(rules) == 0 {
		return BuiltinPricingRules(), nil
	}
	return rules, nil
}

// PrecheckPoints 在执行同步 AI/媒体操作前校验余额是否足以支付（不扣费，仅防止执行后扣成负数）。
func (s *Service) PrecheckPoints(ctx context.Context, userID, pricingKey string, qty int) (int64, int64, error) {
	if s == nil || s.store == nil || !s.IsBillingEnabled(ctx) {
		return 0, 0, nil
	}
	if qty <= 0 {
		qty = 1
	}
	unitCost, err := s.GetModuleCost(ctx, pricingKey)
	if err != nil || unitCost <= 0 {
		return 0, 0, err
	}
	totalCost := unitCost * int64(qty)
	bal, exists, err := s.store.GetUserBalance(ctx, userID)
	if err != nil {
		return 0, 0, err
	}
	if !exists {
		bal = 0
	}
	if bal < totalCost {
		return totalCost, unitCost, &InsufficientPointsError{
			Required:   totalCost,
			Balance:    bal,
			Shortfall:  totalCost - bal,
			PricingKey: pricingKey,
			Quantity:   qty,
		}
	}
	return totalCost, unitCost, nil
}

// ChargeSyncSuccess 在同步 AI/媒体操作成功完成后扣减积分并写入 sync_charge 流水（不成功不扣分）。
func (s *Service) ChargeSyncSuccess(ctx context.Context, userID, workspaceID, pricingKey, refID, title string, qty int) (int64, int64, error) {
	if s == nil || s.store == nil || !s.IsBillingEnabled(ctx) {
		return 0, 0, nil
	}
	if qty <= 0 {
		qty = 1
	}
	unitCost, err := s.GetModuleCost(ctx, pricingKey)
	if err != nil || unitCost <= 0 {
		return 0, 0, err
	}
	totalCost := unitCost * int64(qty)
	if strings.TrimSpace(userID) == "" {
		return 0, 0, errors.New("同步扣费缺少用户标识")
	}
	if strings.TrimSpace(refID) == "" {
		refID = "sync_" + newShortID()
	}

	var balanceAfter int64
	reason := fmt.Sprintf("功能消耗积分 [%s]", pricingKey)
	if strings.TrimSpace(title) != "" {
		reason = fmt.Sprintf("功能消耗积分 [%s] %s", pricingKey, strings.TrimSpace(title))
	}
	err = s.store.WithTx(ctx, func(tx txOps) error {
		bal, exists, err := tx.GetMembershipForUpdate(ctx, userID)
		if err != nil {
			return err
		}
		if !exists {
			bal = 0
		}
		if bal < totalCost {
			return &InsufficientPointsError{
				Required:   totalCost,
				Balance:    bal,
				Shortfall:  totalCost - bal,
				PricingKey: pricingKey,
				Quantity:   qty,
			}
		}
		balanceAfter = bal - totalCost
		if err := tx.UpdateBalance(ctx, userID, balanceAfter, totalCost); err != nil {
			return err
		}
		_, err = tx.InsertLedger(ctx, ledgerRow{
			ID:             "pl_" + newShortID(),
			UserID:         userID,
			WorkspaceID:    workspaceID,
			ChangeType:     "sync_charge",
			Delta:          -totalCost,
			BalanceAfter:   balanceAfter,
			RefType:        "sync_action",
			RefID:          refID,
			Reason:         reason,
			OperatorUserID: userID,
			Meta: map[string]any{
				"module":      pricingKey,
				"pricing_key": pricingKey,
				"unit_cost":   unitCost,
				"quantity":    qty,
				"title":       title,
			},
		})
		return err
	})
	if err != nil {
		return 0, 0, err
	}
	s.notifyBalanceChanged(ctx, userID, workspaceID, balanceAfter, -totalCost, "sync_charge", reason)
	return totalCost, balanceAfter, nil
}

// RefundPartialForTask 按失败单位数部分退还异步任务预扣积分（如批量多张生图、电商套图部分失败）。
func (s *Service) RefundPartialForTask(ctx context.Context, userID, workspaceID, chargeRefID string, failedUnits int, reason string) (int64, error) {
	if s == nil || s.store == nil || strings.TrimSpace(chargeRefID) == "" || failedUnits <= 0 {
		return 0, nil
	}
	var refunded int64
	var targetUID, targetWS string
	var balanceAfter int64
	finalReason := strings.TrimSpace(reason)
	if finalReason == "" {
		finalReason = fmt.Sprintf("任务部分失败自动退还 %d 份积分", failedUnits)
	}
	changeType := "task_partial_refund"

	err := s.store.WithTx(ctx, func(tx txOps) error {
		foundCharge, chargeUID, chargeWS, chargeDelta, meta, err := tx.FindTaskLedgerWithMeta(ctx, "task", chargeRefID, "task_charge")
		if err != nil || !foundCharge || chargeDelta >= 0 {
			return err
		}
		if foundFull, _, _, _, err := tx.FindTaskLedger(ctx, "task", chargeRefID, "task_refund"); err != nil || foundFull {
			return err
		}
		if foundPart, _, _, _, err := tx.FindTaskLedger(ctx, "task", chargeRefID, "task_partial_refund"); err != nil || foundPart {
			return err
		}
		unitCost := metaInt64(meta, "unit_cost")
		if unitCost <= 0 {
			qty := metaInt64(meta, "quantity")
			if qty <= 0 {
				qty = 1
			}
			unitCost = (-chargeDelta) / qty
		}
		refundAmt := unitCost * int64(failedUnits)
		if refundAmt > -chargeDelta {
			refundAmt = -chargeDelta
		}
		if refundAmt <= 0 {
			return nil
		}
		if refundAmt == -chargeDelta {
			changeType = "task_refund"
		}
		targetUID = strings.TrimSpace(userID)
		if targetUID == "" {
			targetUID = chargeUID
		}
		targetWS = strings.TrimSpace(workspaceID)
		if targetWS == "" {
			targetWS = chargeWS
		}
		bal, exists, err := tx.GetMembershipForUpdate(ctx, targetUID)
		if err != nil {
			return err
		}
		if !exists {
			if err := tx.EnsureMembership(ctx, targetUID); err != nil {
				return err
			}
			bal = 0
		}
		balanceAfter = bal + refundAmt
		if err := tx.UpdateBalance(ctx, targetUID, balanceAfter, -refundAmt); err != nil {
			return err
		}
		conflict, err := tx.InsertLedger(ctx, ledgerRow{
			ID:             "pl_" + newShortID(),
			UserID:         targetUID,
			WorkspaceID:    targetWS,
			ChangeType:     changeType,
			Delta:          refundAmt,
			BalanceAfter:   balanceAfter,
			RefType:        "task",
			RefID:          chargeRefID,
			Reason:         finalReason,
			OperatorUserID: targetUID,
			Meta:           map[string]any{"failed_units": failedUnits, "unit_cost": unitCost},
		})
		if err != nil {
			return err
		}
		if conflict {
			return errIdempotentRefund
		}
		refunded = refundAmt
		return nil
	})
	if errors.Is(err, errIdempotentRefund) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if refunded > 0 {
		s.notifyBalanceChanged(ctx, targetUID, targetWS, balanceAfter, refunded, changeType, finalReason)
	}
	return refunded, nil
}

func metaInt64(meta map[string]any, key string) int64 {
	if meta == nil {
		return 0
	}
	switch v := meta[key].(type) {
	case int64:
		return v
	case int:
		return int64(v)
	case float64:
		return int64(v)
	default:
		return 0
	}
}

