package points

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ledgerRow struct {
	ID             string
	UserID         string
	WorkspaceID    string
	ChangeType     string
	Delta          int64
	BalanceAfter   int64
	RefType        string
	RefID          string
	Reason         string
	OperatorUserID string
	Meta           map[string]any
}

type txOps interface {
	GetMembershipForUpdate(ctx context.Context, userID string) (balance int64, exists bool, err error)
	EnsureMembership(ctx context.Context, userID string) error
	UpdateBalance(ctx context.Context, userID string, newBalance int64, usedDelta int64) error
	FindTaskLedger(ctx context.Context, refType, refID, changeType string) (found bool, userID, workspaceID string, delta int64, err error)
	FindTaskLedgerWithMeta(ctx context.Context, refType, refID, changeType string) (found bool, userID, workspaceID string, delta int64, meta map[string]any, err error)
	InsertLedger(ctx context.Context, row ledgerRow) (uniqueConflict bool, err error)
}

type pointsStore interface {
	IsBillingEnabled(ctx context.Context) bool
	GetModuleCost(ctx context.Context, module string) (int64, error)
	ListPricingRules(ctx context.Context) ([]PricingRule, error)
	GetUserBalance(ctx context.Context, userID string) (balance int64, exists bool, err error)
	WithTx(ctx context.Context, fn func(tx txOps) error) error
}

type pgPointsStore struct {
	pool *pgxpool.Pool
}

func (p *pgPointsStore) IsBillingEnabled(ctx context.Context) bool {
	var raw []byte
	err := p.pool.QueryRow(ctx, `SELECT value FROM system_settings WHERE key='points_billing'`).Scan(&raw)
	if err != nil {
		return false
	}
	var cfg struct {
		Enabled bool `json:"enabled"`
	}
	if json.Unmarshal(raw, &cfg) != nil {
		return false
	}
	return cfg.Enabled
}

func (p *pgPointsStore) GetModuleCost(ctx context.Context, module string) (int64, error) {
	var cost int64
	var enabled bool
	err := p.pool.QueryRow(ctx, `
		SELECT cost_points, enabled FROM points_pricing_rules WHERE module_key=$1
	`, strings.TrimSpace(module)).Scan(&cost, &enabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("查询模块积分定价失败: %w", err)
	}
	if !enabled || cost <= 0 {
		return 0, nil
	}
	return cost, nil
}

func (p *pgPointsStore) ListPricingRules(ctx context.Context) ([]PricingRule, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT module_key, display_name, category, cost_points, unit_desc, enabled, description
		FROM points_pricing_rules
		ORDER BY category ASC, module_key ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("查询全站积分定价规则失败: %w", err)
	}
	defer rows.Close()

	items := make([]PricingRule, 0, 40)
	for rows.Next() {
		var r PricingRule
		if err := rows.Scan(&r.ModuleKey, &r.DisplayName, &r.Category, &r.CostPoints, &r.UnitDesc, &r.Enabled, &r.Description); err != nil {
			return nil, fmt.Errorf("读取积分定价规则失败: %w", err)
		}
		items = append(items, r)
	}
	return items, rows.Err()
}

func (p *pgPointsStore) GetUserBalance(ctx context.Context, userID string) (int64, bool, error) {
	var balance int64
	err := p.pool.QueryRow(ctx, `SELECT points_balance FROM memberships WHERE user_id=$1`, strings.TrimSpace(userID)).Scan(&balance)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("查询用户积分余额失败: %w", err)
	}
	return balance, true, nil
}

func (p *pgPointsStore) WithTx(ctx context.Context, fn func(tx txOps) error) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("开启积分事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(&pgTxOps{tx: tx}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("提交积分事务失败: %w", err)
	}
	return nil
}

type pgTxOps struct {
	tx pgx.Tx
}

func (t *pgTxOps) GetMembershipForUpdate(ctx context.Context, userID string) (int64, bool, error) {
	var balance int64
	err := t.tx.QueryRow(ctx, `
		SELECT points_balance FROM memberships WHERE user_id=$1 FOR UPDATE
	`, userID).Scan(&balance)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("锁定会员积分账户失败: %w", err)
	}
	return balance, true, nil
}

func (t *pgTxOps) EnsureMembership(ctx context.Context, userID string) error {
	_, err := t.tx.Exec(ctx, `
		INSERT INTO memberships(id, user_id, tier, points_balance)
		VALUES($1, $2, 'free', 0)
		ON CONFLICT (user_id) DO NOTHING
	`, "mem_"+newShortID(), userID)
	return err
}

func (t *pgTxOps) UpdateBalance(ctx context.Context, userID string, newBalance int64, usedDelta int64) error {
	_, err := t.tx.Exec(ctx, `
		UPDATE memberships
		SET points_balance = $2,
		    points_total_used = GREATEST(points_total_used + $3, 0),
		    updated_at = NOW()
		WHERE user_id = $1
	`, userID, newBalance, usedDelta)
	if err != nil {
		return fmt.Errorf("更新会员积分余额失败: %w", err)
	}
	return nil
}

func (t *pgTxOps) FindTaskLedger(ctx context.Context, refType, refID, changeType string) (bool, string, string, int64, error) {
	found, uid, wsID, delta, _, err := t.FindTaskLedgerWithMeta(ctx, refType, refID, changeType)
	return found, uid, wsID, delta, err
}

func (t *pgTxOps) FindTaskLedgerWithMeta(ctx context.Context, refType, refID, changeType string) (bool, string, string, int64, map[string]any, error) {
	var uid, wsID string
	var delta int64
	var rawMeta []byte
	err := t.tx.QueryRow(ctx, `
		SELECT user_id, workspace_id, delta, meta
		FROM points_ledger
		WHERE ref_type=$1 AND ref_id=$2 AND change_type=$3
		LIMIT 1
	`, refType, refID, changeType).Scan(&uid, &wsID, &delta, &rawMeta)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, "", "", 0, nil, nil
	}
	if err != nil {
		return false, "", "", 0, nil, fmt.Errorf("查询积分流水失败: %w", err)
	}
	meta := map[string]any{}
	if len(rawMeta) > 0 {
		_ = json.Unmarshal(rawMeta, &meta)
	}
	return true, uid, wsID, delta, meta, nil
}

func (t *pgTxOps) InsertLedger(ctx context.Context, row ledgerRow) (bool, error) {
	metaJSON := "{}"
	if len(row.Meta) > 0 {
		if b, err := json.Marshal(row.Meta); err == nil {
			metaJSON = string(b)
		}
	}
	_, err := t.tx.Exec(ctx, `
		INSERT INTO points_ledger(
			id, user_id, workspace_id, change_type, delta, balance_after,
			ref_type, ref_id, reason, operator_user_id, meta
		) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11::jsonb)
	`, row.ID, row.UserID, row.WorkspaceID, row.ChangeType, row.Delta, row.BalanceAfter,
		row.RefType, row.RefID, row.Reason, row.OperatorUserID, metaJSON)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return true, nil
		}
		return false, fmt.Errorf("写入积分流水失败: %w", err)
	}
	return false, nil
}
