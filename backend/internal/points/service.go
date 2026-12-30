package points

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrInsufficientPoints 表示用户积分余额不足以支付当前任务或调账扣减。
var ErrInsufficientPoints = errors.New("积分余额不足，请先充值或兑换会员卡密")

// InsufficientPointsError 提供带缺口明细的积分不足错误，支持 errors.Is(..., ErrInsufficientPoints)。
type InsufficientPointsError struct {
	Required   int64  `json:"required_points"`
	Balance    int64  `json:"current_balance"`
	Shortfall  int64  `json:"shortfall"`
	PricingKey string `json:"pricing_key,omitempty"`
	Quantity   int    `json:"quantity,omitempty"`
}

func (e *InsufficientPointsError) Error() string {
	if e == nil {
		return ErrInsufficientPoints.Error()
	}
	return fmt.Sprintf("积分不足：本次需要 %d 分，当前余额 %d 分，还差 %d 分，请先充值或兑换会员卡密", e.Required, e.Balance, e.Shortfall)
}

func (e *InsufficientPointsError) Unwrap() error {
	return ErrInsufficientPoints
}

// BalanceChangedHook 定义积分余额变动后的异步通知钩子（如通过 SSE 推送实时余额）。
type BalanceChangedHook func(ctx context.Context, userID, workspaceID string, balanceAfter int64, delta int64, changeType, reason string)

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

// Service 提供积分开关读取、模块计费规则查询、任务扣费/退还、同步计费及通用调账流水能力。
type Service struct {
	store            pointsStore
	mu               sync.RWMutex
	onBalanceChanged BalanceChangedHook
}

// SetBalanceChangedCallback 注册余额变动实时通知钩子。
func (s *Service) SetBalanceChangedCallback(fn BalanceChangedHook) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.onBalanceChanged = fn
	s.mu.Unlock()
}

func (s *Service) notifyBalanceChanged(ctx context.Context, userID, workspaceID string, balanceAfter, delta int64, changeType, reason string) {
	if s == nil {
		return
	}
	s.mu.RLock()
	fn := s.onBalanceChanged
	s.mu.RUnlock()
	if fn != nil {
		fn(ctx, userID, workspaceID, balanceAfter, delta, changeType, reason)
	}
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

// ChargeForTask 在开启积分计费且模块非免费时，事务锁行预扣 1 次积分并写入 task_charge 流水。
func (s *Service) ChargeForTask(ctx context.Context, userID, workspaceID, module, taskID, title string) (int64, error) {
	charged, _, err := s.ChargeForTaskWithQty(ctx, userID, workspaceID, module, taskID, title, 1)
	return charged, err
}

// ChargeForTaskWithQty 在开启积分计费且规则非免费时，按数量（qty）事务锁行预扣积分并写入 task_charge 流水。
func (s *Service) ChargeForTaskWithQty(ctx context.Context, userID, workspaceID, pricingKey, chargeRefID, title string, qty int) (int64, int64, error) {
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
	if strings.TrimSpace(userID) == "" || strings.TrimSpace(chargeRefID) == "" {
		return 0, 0, errors.New("任务预扣积分缺少用户或任务标识")
	}

	var charged, newBal int64
	reason := fmt.Sprintf("任务预扣积分 [%s]", pricingKey)
	if qty > 1 {
		reason = fmt.Sprintf("任务预扣积分 [%s × %d]", pricingKey, qty)
	}
	if strings.TrimSpace(title) != "" {
		reason = reason + " " + strings.TrimSpace(title)
	}
	err = s.store.WithTx(ctx, func(tx txOps) error {
		found, _, _, existingDelta, err := tx.FindTaskLedger(ctx, "task", chargeRefID, "task_charge")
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
		newBal = bal - totalCost
		if err := tx.UpdateBalance(ctx, userID, newBal, totalCost); err != nil {
			return err
		}
		conflict, err := tx.InsertLedger(ctx, ledgerRow{
			ID:             "pl_" + newShortID(),
			UserID:         userID,
			WorkspaceID:    workspaceID,
			ChangeType:     "task_charge",
			Delta:          -totalCost,
			BalanceAfter:   newBal,
			RefType:        "task",
			RefID:          chargeRefID,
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
		if err != nil {
			return err
		}
		if conflict {
			charged = totalCost
			return errIdempotentCharge
		}
		charged = totalCost
		return nil
	})
	if errors.Is(err, errIdempotentCharge) {
		return charged, unitCost, nil
	}
	if err != nil {
		return 0, 0, err
	}
	if charged > 0 {
		s.notifyBalanceChanged(ctx, userID, workspaceID, newBal, -charged, "task_charge", reason)
	}
	return charged, unitCost, nil
}

// RefundForTask 依据 task_charge 流水幂等退还任务剩余未退预扣积分并写入 task_refund 流水。
func (s *Service) RefundForTask(ctx context.Context, userID, workspaceID, taskID, reason string) (int64, error) {
	if s == nil || s.store == nil || strings.TrimSpace(taskID) == "" {
		return 0, nil
	}
	var refunded, newBal int64
	var targetUID, targetWS string
	finalReason := strings.TrimSpace(reason)
	if finalReason == "" {
		finalReason = "任务失败或取消自动退还积分"
	}
	err := s.store.WithTx(ctx, func(tx txOps) error {
		foundCharge, chargeUID, chargeWS, chargeDelta, err := tx.FindTaskLedger(ctx, "task", taskID, "task_charge")
		if err != nil || !foundCharge || chargeDelta >= 0 {
			return err
		}
		foundRefund, _, _, _, err := tx.FindTaskLedger(ctx, "task", taskID, "task_refund")
		if err != nil || foundRefund {
			return err
		}
		refundAmt := -chargeDelta
		if foundPart, _, _, partDelta, err := tx.FindTaskLedger(ctx, "task", taskID, "task_partial_refund"); err != nil {
			return err
		} else if foundPart && partDelta > 0 {
			refundAmt -= partDelta
		}
		if refundAmt <= 0 {
			return nil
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
		newBal = bal + refundAmt
		if err := tx.UpdateBalance(ctx, targetUID, newBal, -refundAmt); err != nil {
			return err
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
	if refunded > 0 {
		s.notifyBalanceChanged(ctx, targetUID, targetWS, newBal, refunded, "task_refund", finalReason)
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
	if params.Delta != 0 {
		s.notifyBalanceChanged(ctx, params.UserID, params.WorkspaceID, balanceAfter, params.Delta, params.ChangeType, params.Reason)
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
		reqPts := -params.Delta
		return 0, &InsufficientPointsError{
			Required:  reqPts,
			Balance:   bal,
			Shortfall: reqPts - bal,
		}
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
