package points

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrInsufficientPoints 表示用户积分余额不足以支付当前任务或调账扣减。
var ErrInsufficientPoints = errors.New("积分余额不足，请先充值或兑换会员卡密")

var (
	errIdempotentCharge = errors.New("任务已完成过预扣")
	errIdempotentRefund = errors.New("任务已完成过退还")
)

// AdjustParams 描述积分调账与写流水的标准参数。
type AdjustParams struct {
	UserID         string
	WorkspaceID    string
	ChangeType     string
	Delta          int64
	RefType        string
	RefID          string
	Reason         string
	OperatorUserID string
	Meta           map[string]any
	AllowNegative  bool
}

// Service 提供积分开关读取、模块计费规则查询、任务扣费/退还及通用调账流水能力。
type Service struct {
	store pointsStore
}

// NewService 初始化积分服务；pool 允许为 nil（单测或无数据库降级模式）。
func NewService(pool *pgxpool.Pool) *Service {
	if pool == nil {
		return &Service{}
	}
	return &Service{store: &pgPointsStore{pool: pool}}
}

func newShortID() string {
	return strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
}

// IsBillingEnabled 读取 system_settings 中 points_billing.enabled 开关（默认 false）。
func (s *Service) IsBillingEnabled(ctx context.Context) bool {
	if s == nil || s.store == nil {
		return false
	}
	return s.store.IsBillingEnabled(ctx)
}

// GetModuleCost 查询指定功能模块的单次积分消耗（未启用计费规则或免费模块返回 0）。
func (s *Service) GetModuleCost(ctx context.Context, module string) (int64, error) {
	if s == nil || s.store == nil || strings.TrimSpace(module) == "" {
		return 0, nil
	}
	return s.store.GetModuleCost(ctx, module)
}

// ChargeForTask 在开启积分计费且模块非免费时，事务锁行预扣积分并写入 task_charge 流水。
func (s *Service) ChargeForTask(ctx context.Context, userID, workspaceID, module, taskID, title string) (int64, error) {
	if s == nil || s.store == nil {
		return 0, nil
	}
	if !s.IsBillingEnabled(ctx) {
		return 0, nil
	}
	cost, err := s.GetModuleCost(ctx, module)
	if err != nil || cost <= 0 {
		return 0, err
	}
	if strings.TrimSpace(userID) == "" || strings.TrimSpace(taskID) == "" {
		return 0, errors.New("任务预扣积分缺少用户或任务标识")
	}

	var charged int64
	err = s.store.WithTx(ctx, func(tx txOps) error {
		found, _, _, existingDelta, err := tx.FindTaskLedger(ctx, "task", taskID, "task_charge")
		if err != nil {
			return err
		}
		if found {
			charged = -existingDelta
			return nil
		}
		bal, exists, err := tx.GetMembershipForUpdate(ctx, userID)
		if err != nil {
			return err
		}
		if !exists || bal < cost {
			return ErrInsufficientPoints
		}
		newBal := bal - cost
		if err := tx.UpdateBalance(ctx, userID, newBal, cost); err != nil {
			return err
		}
		reason := fmt.Sprintf("任务预扣积分 [%s]", module)
		if strings.TrimSpace(title) != "" {
			reason = fmt.Sprintf("任务预扣积分 [%s] %s", module, strings.TrimSpace(title))
		}
		conflict, err := tx.InsertLedger(ctx, ledgerRow{
			ID:             "pl_" + newShortID(),
			UserID:         userID,
			WorkspaceID:    workspaceID,
			ChangeType:     "task_charge",
			Delta:          -cost,
			BalanceAfter:   newBal,
			RefType:        "task",
			RefID:          taskID,
			Reason:         reason,
			OperatorUserID: userID,
			Meta:           map[string]any{"module": module, "title": title},
		})
		if err != nil {
			return err
		}
		if conflict {
			charged = cost
			return errIdempotentCharge
		}
		charged = cost
		return nil
	})
	if errors.Is(err, errIdempotentCharge) {
		return charged, nil
	}
	if err != nil {
		return 0, err
	}
	return charged, nil
}

// RefundForTask 依据 task_charge 流水幂等退还任务预扣积分并写入 task_refund 流水。
func (s *Service) RefundForTask(ctx context.Context, userID, workspaceID, taskID, reason string) (int64, error) {
	if s == nil || s.store == nil || strings.TrimSpace(taskID) == "" {
		return 0, nil
	}
	var refunded int64
	err := s.store.WithTx(ctx, func(tx txOps) error {
		foundCharge, chargeUID, chargeWS, chargeDelta, err := tx.FindTaskLedger(ctx, "task", taskID, "task_charge")
		if err != nil {
			return err
		}
		if !foundCharge || chargeDelta >= 0 {
			return nil
		}
		foundRefund, _, _, _, err := tx.FindTaskLedger(ctx, "task", taskID, "task_refund")
		if err != nil {
			return err
		}
		if foundRefund {
			return nil
		}

		targetUID := strings.TrimSpace(userID)
		if targetUID == "" {
			targetUID = chargeUID
		}
		targetWS := strings.TrimSpace(workspaceID)
		if targetWS == "" {
			targetWS = chargeWS
		}
		refundAmt := -chargeDelta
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
		newBal := bal + refundAmt
		if err := tx.UpdateBalance(ctx, targetUID, newBal, -refundAmt); err != nil {
			return err
		}
		finalReason := strings.TrimSpace(reason)
		if finalReason == "" {
			finalReason = "任务失败或取消自动退还积分"
		}
		conflict, err := tx.InsertLedger(ctx, ledgerRow{
			ID:             "pl_" + newShortID(),
			UserID:         targetUID,
			WorkspaceID:    targetWS,
			ChangeType:     "task_refund",
			Delta:          refundAmt,
			BalanceAfter:   newBal,
			RefType:        "task",
			RefID:          taskID,
			Reason:         finalReason,
			OperatorUserID: targetUID,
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
	return refunded, nil
}

// AdjustPointsTx 在外部事务中执行积分增减并记录积分账本流水（供注册赠送、卡密核销等复用）。
func (s *Service) AdjustPointsTx(ctx context.Context, tx pgx.Tx, params AdjustParams) (int64, error) {
	if tx == nil {
		return 0, nil
	}
	return adjustWithTxOps(ctx, &pgTxOps{tx: tx}, params)
}

// AdjustPoints 开启独立事务执行积分增减并记录积分账本流水（供管理后台调账调用）。
func (s *Service) AdjustPoints(ctx context.Context, params AdjustParams) (int64, error) {
	if s == nil || s.store == nil {
		return 0, nil
	}
	var balanceAfter int64
	err := s.store.WithTx(ctx, func(tx txOps) error {
		bal, err := adjustWithTxOps(ctx, tx, params)
		if err != nil {
			return err
		}
		balanceAfter = bal
		return nil
	})
	if err != nil {
		return 0, err
	}
	return balanceAfter, nil
}

func adjustWithTxOps(ctx context.Context, tx txOps, params AdjustParams) (int64, error) {
	uid := strings.TrimSpace(params.UserID)
	if uid == "" {
		return 0, errors.New("积分调账缺少用户标识")
	}
	changeType := strings.TrimSpace(params.ChangeType)
	if changeType == "" {
		return 0, errors.New("积分调账缺少变动类型")
	}
	bal, exists, err := tx.GetMembershipForUpdate(ctx, uid)
	if err != nil {
		return 0, err
	}
	if !exists {
		if err := tx.EnsureMembership(ctx, uid); err != nil {
			return 0, err
		}
		bal = 0
	}
	if params.Delta == 0 {
		return bal, nil
	}
	newBal := bal + params.Delta
	if params.Delta < 0 && newBal < 0 && !params.AllowNegative {
		return 0, ErrInsufficientPoints
	}
	if err := tx.UpdateBalance(ctx, uid, newBal, 0); err != nil {
		return 0, err
	}
	if _, err := tx.InsertLedger(ctx, ledgerRow{
		ID:             "pl_" + newShortID(),
		UserID:         uid,
		WorkspaceID:    strings.TrimSpace(params.WorkspaceID),
		ChangeType:     changeType,
		Delta:          params.Delta,
		BalanceAfter:   newBal,
		RefType:        strings.TrimSpace(params.RefType),
		RefID:          strings.TrimSpace(params.RefID),
		Reason:         strings.TrimSpace(params.Reason),
		OperatorUserID: strings.TrimSpace(params.OperatorUserID),
		Meta:           params.Meta,
	}); err != nil {
		return 0, err
	}
	return newBal, nil
}
