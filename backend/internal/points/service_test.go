package points

import (
	"context"
	"errors"
	"sync"
	"testing"
)

type memMembership struct {
	balance int64
	used    int64
}

type memPointsStore struct {
	mu             sync.Mutex
	billingEnabled bool
	rules          map[string]int64
	memberships    map[string]*memMembership
	ledgers        []ledgerRow
}

func newMemPointsStore(enabled bool) *memPointsStore {
	return &memPointsStore{
		billingEnabled: enabled,
		rules:          map[string]int64{"image": 10, "video": 50, "free_mod": 0},
		memberships:    make(map[string]*memMembership),
	}
}

func (m *memPointsStore) IsBillingEnabled(_ context.Context) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.billingEnabled
}

func (m *memPointsStore) GetModuleCost(_ context.Context, module string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.rules[module], nil
}

func (m *memPointsStore) ListPricingRules(_ context.Context) ([]PricingRule, error) {
	return BuiltinPricingRules(), nil
}

func (m *memPointsStore) GetUserBalance(_ context.Context, userID string) (int64, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	mem, ok := m.memberships[userID]
	if !ok {
		return 0, false, nil
	}
	return mem.balance, true, nil
}

func (m *memPointsStore) WithTx(_ context.Context, fn func(tx txOps) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	// 创建事务快照以便失败时原子回滚
	memSnap := make(map[string]*memMembership, len(m.memberships))
	for k, v := range m.memberships {
		cp := *v
		memSnap[k] = &cp
	}
	ledgerSnap := append([]ledgerRow(nil), m.ledgers...)
	tx := &memTxOps{store: m}
	if err := fn(tx); err != nil {
		m.memberships = memSnap
		m.ledgers = ledgerSnap
		return err
	}
	return nil
}

type memTxOps struct {
	store *memPointsStore
}

func (t *memTxOps) GetMembershipForUpdate(_ context.Context, userID string) (int64, bool, error) {
	m, ok := t.store.memberships[userID]
	if !ok {
		return 0, false, nil
	}
	return m.balance, true, nil
}

func (t *memTxOps) EnsureMembership(_ context.Context, userID string) error {
	if _, ok := t.store.memberships[userID]; !ok {
		t.store.memberships[userID] = &memMembership{}
	}
	return nil
}

func (t *memTxOps) UpdateBalance(_ context.Context, userID string, newBalance int64, usedDelta int64) error {
	m := t.store.memberships[userID]
	m.balance = newBalance
	m.used += usedDelta
	if m.used < 0 {
		m.used = 0
	}
	return nil
}

func (t *memTxOps) FindTaskLedger(_ context.Context, refType, refID, changeType string) (bool, string, string, int64, error) {
	for _, r := range t.store.ledgers {
		if r.RefType == refType && r.RefID == refID && r.ChangeType == changeType {
			return true, r.UserID, r.WorkspaceID, r.Delta, nil
		}
	}
	return false, "", "", 0, nil
}

func (t *memTxOps) FindTaskLedgerWithMeta(_ context.Context, refType, refID, changeType string) (bool, string, string, int64, map[string]any, error) {
	for _, r := range t.store.ledgers {
		if r.RefType == refType && r.RefID == refID && r.ChangeType == changeType {
			return true, r.UserID, r.WorkspaceID, r.Delta, r.Meta, nil
		}
	}
	return false, "", "", 0, nil, nil
}

func (t *memTxOps) InsertLedger(_ context.Context, row ledgerRow) (bool, error) {
	if row.RefID != "" && (row.ChangeType == "task_charge" || row.ChangeType == "task_refund") {
		for _, r := range t.store.ledgers {
			if r.RefType == row.RefType && r.RefID == row.RefID && r.ChangeType == row.ChangeType {
				return true, nil
			}
		}
	}
	t.store.ledgers = append(t.store.ledgers, row)
	return false, nil
}

func TestPointsServiceNilPoolDegradation(t *testing.T) {
	svc := NewService(nil)
	ctx := context.Background()

	if svc.IsBillingEnabled(ctx) {
		t.Fatalf("nil 连接池降级模式应关闭计费")
	}
	if cost, err := svc.GetModuleCost(ctx, "video"); err != nil || cost != 0 {
		t.Fatalf("nil 连接池 GetModuleCost 期望 (0, nil)，实际 (%d, %v)", cost, err)
	}
	if charged, err := svc.ChargeForTask(ctx, "u1", "ws1", "video", "tsk_1", "测试"); err != nil || charged != 0 {
		t.Fatalf("nil 连接池 ChargeForTask 期望 (0, nil)，实际 (%d, %v)", charged, err)
	}
	if refunded, err := svc.RefundForTask(ctx, "u1", "ws1", "tsk_1", "取消"); err != nil || refunded != 0 {
		t.Fatalf("nil 连接池 RefundForTask 期望 (0, nil)，实际 (%d, %v)", refunded, err)
	}
	if bal, err := svc.AdjustPoints(ctx, AdjustParams{UserID: "u1", ChangeType: "admin_grant", Delta: 100}); err != nil || bal != 0 {
		t.Fatalf("nil 连接池 AdjustPoints 期望 (0, nil)，实际 (%d, %v)", bal, err)
	}
}

func TestPointsChargeRefundIdempotencyAndAdjust(t *testing.T) {
	ctx := context.Background()
	st := newMemPointsStore(false)
	st.memberships["u1"] = &memMembership{balance: 60}
	svc := &Service{store: st}

	// 1. 计费开关关闭时不扣费
	if charged, err := svc.ChargeForTask(ctx, "u1", "ws1", "video", "tsk_off", "测试"); err != nil || charged != 0 {
		t.Fatalf("关闭开关期望不扣费，实际 charged=%d err=%v", charged, err)
	}

	// 2. 开启开关但免费模块不扣费
	st.billingEnabled = true
	if charged, err := svc.ChargeForTask(ctx, "u1", "ws1", "free_mod", "tsk_free", "免费"); err != nil || charged != 0 {
		t.Fatalf("免费模块期望不扣费，实际 charged=%d err=%v", charged, err)
	}

	// 3. 付费模块扣费成功且二次调用幂等
	charged, err := svc.ChargeForTask(ctx, "u1", "ws1", "video", "tsk_v1", "生成视频")
	if err != nil || charged != 50 {
		t.Fatalf("video 模块期望扣费 50，实际 charged=%d err=%v", charged, err)
	}
	if st.memberships["u1"].balance != 10 || st.memberships["u1"].used != 50 {
		t.Fatalf("扣费后余额或累计消耗异常: %+v", st.memberships["u1"])
	}
	charged2, err := svc.ChargeForTask(ctx, "u1", "ws1", "video", "tsk_v1", "重复扣费")
	if err != nil || charged2 != 50 || st.memberships["u1"].balance != 10 {
		t.Fatalf("同任务重复扣费应幂等返回且不重复扣款: charged2=%d bal=%d err=%v", charged2, st.memberships["u1"].balance, err)
	}

	// 4. 余额不足返回 ErrInsufficientPoints 且余额回滚不变
	if _, err := svc.ChargeForTask(ctx, "u1", "ws1", "video", "tsk_v2", "余额不足"); !errors.Is(err, ErrInsufficientPoints) {
		t.Fatalf("余额不足期望 ErrInsufficientPoints，实际 %v", err)
	}
	if st.memberships["u1"].balance != 10 {
		t.Fatalf("余额不足失败后余额不应被修改: %d", st.memberships["u1"].balance)
	}

	// 5. 失败/取消退还积分且二次退还幂等
	ref1, err := svc.RefundForTask(ctx, "", "", "tsk_v1", "任务执行失败")
	if err != nil || ref1 != 50 || st.memberships["u1"].balance != 60 || st.memberships["u1"].used != 0 {
		t.Fatalf("首次退还异常: ref=%d mem=%+v err=%v", ref1, st.memberships["u1"], err)
	}
	ref2, err := svc.RefundForTask(ctx, "u1", "ws1", "tsk_v1", "重复退还")
	if err != nil || ref2 != 0 || st.memberships["u1"].balance != 60 {
		t.Fatalf("重复退还应幂等返回 0: ref2=%d bal=%d err=%v", ref2, st.memberships["u1"].balance, err)
	}

	// 6. 通用调账：赠送、扣减及余额不足拦截
	bal, err := svc.AdjustPoints(ctx, AdjustParams{UserID: "u1", WorkspaceID: "ws1", ChangeType: "admin_grant", Delta: 40, Reason: "活动补偿"})
	if err != nil || bal != 100 {
		t.Fatalf("人工加分期望余额 100，实际 bal=%d err=%v", bal, err)
	}
	if _, err := svc.AdjustPoints(ctx, AdjustParams{UserID: "u1", WorkspaceID: "ws1", ChangeType: "admin_deduct", Delta: -200}); !errors.Is(err, ErrInsufficientPoints) {
		t.Fatalf("超额扣减期望 ErrInsufficientPoints，实际 %v", err)
	}
}

func TestPointsQtyPartialRefundAndSyncCharge(t *testing.T) {
	ctx := context.Background()
	st := newMemPointsStore(true)
	st.rules["image"] = 5
	st.rules["director"] = 6
	st.memberships["u1"] = &memMembership{balance: 30}
	svc := &Service{store: st}

	// 1. 批量生成 5 张图片（5 分/张 × 5 = 25 分）
	charged, unit, err := svc.ChargeForTaskWithQty(ctx, "u1", "ws1", "image", "tsk_img1", "批量生图", 5)
	if err != nil || charged != 25 || unit != 5 || st.memberships["u1"].balance != 5 {
		t.Fatalf("批量扣费异常: charged=%d unit=%d bal=%d err=%v", charged, unit, st.memberships["u1"].balance, err)
	}
	// 2. 其中 2 张失败，仅退还 2 × 5 = 10 分（余额 5 -> 15，累计消耗 25 -> 15）
	partial, err := svc.RefundPartialForTask(ctx, "u1", "ws1", "tsk_img1", 2, "2张生成失败退分")
	if err != nil || partial != 10 || st.memberships["u1"].balance != 15 || st.memberships["u1"].used != 15 {
		t.Fatalf("部分退还异常: partial=%d bal=%d used=%d err=%v", partial, st.memberships["u1"].balance, st.memberships["u1"].used, err)
	}
	// 3. 若之后任务被全额退还，只退剩余 15 分，绝不超额退还
	rem, err := svc.RefundForTask(ctx, "u1", "ws1", "tsk_img1", "剩余退还")
	if err != nil || rem != 15 || st.memberships["u1"].balance != 30 || st.memberships["u1"].used != 0 {
		t.Fatalf("差额退还异常: rem=%d bal=%d used=%d err=%v", rem, st.memberships["u1"].balance, st.memberships["u1"].used, err)
	}
	// 4. 同步操作 Precheck + ChargeSyncSuccess + 余额不足拦截
	if _, _, err := svc.PrecheckPoints(ctx, "u1", "director", 1); err != nil {
		t.Fatalf("余额 30 预检 6 分应通过: %v", err)
	}
	sCharged, sBal, err := svc.ChargeSyncSuccess(ctx, "u1", "ws1", "director", "", "分镜策划", 1)
	if err != nil || sCharged != 6 || sBal != 24 {
		t.Fatalf("同步扣费异常: charged=%d bal=%d err=%v", sCharged, sBal, err)
	}
	if _, _, err := svc.PrecheckPoints(ctx, "u1", "video", 1); !errors.Is(err, ErrInsufficientPoints) {
		t.Fatalf("余额 24 预检 50 分应触发 ErrInsufficientPoints，实际 %v", err)
	}
}
