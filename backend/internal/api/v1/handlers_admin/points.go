package handlers_admin

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/points"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	errCoreCardNotFound  = errors.New("目标卡密不存在")
	errCoreCardNotUnused = errors.New("仅未使用状态的卡密允许作废")
	errCoreRuleNotFound  = errors.New("目标计费规则模块不存在")
)

type corePointsUserAccount struct {
	UserID          string    `json:"user_id"`
	Username        string    `json:"username"`
	Nickname        string    `json:"nickname"`
	WorkspaceID     string    `json:"workspace_id"`
	Tier            string    `json:"tier"`
	PointsBalance   int64     `json:"points_balance"`
	PointsTotalUsed int64     `json:"points_total_used"`
	Status          string    `json:"status"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type corePointsLedgerItem struct {
	ID             string         `json:"id"`
	UserID         string         `json:"user_id"`
	Username       string         `json:"username"`
	WorkspaceID    string         `json:"workspace_id"`
	ChangeType     string         `json:"change_type"`
	Delta          int64          `json:"delta"`
	BalanceAfter   int64          `json:"balance_after"`
	RefType        string         `json:"ref_type"`
	RefID          string         `json:"ref_id"`
	Reason         string         `json:"reason"`
	OperatorUserID string         `json:"operator_user_id"`
	Meta           map[string]any `json:"meta"`
	CreatedAt      time.Time      `json:"created_at"`
}

type corePointsPricingRule struct {
	ModuleKey   string    `json:"module_key"`
	DisplayName string    `json:"display_name"`
	Category    string    `json:"category"`
	CostPoints  int64     `json:"cost_points"`
	UnitDesc    string    `json:"unit_desc"`
	Enabled     bool      `json:"enabled"`
	Description string    `json:"description"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type corePricingRulePatch struct {
	ModuleKey   string  `json:"module_key"`
	DisplayName *string `json:"display_name"`
	Category    *string `json:"category"`
	CostPoints  *int64  `json:"cost_points"`
	UnitDesc    *string `json:"unit_desc"`
	Enabled     *bool   `json:"enabled"`
	Description *string `json:"description"`
}

type coreActivationCardItem struct {
	ID                 string     `json:"id"`
	Code               string     `json:"code"`
	Tier               string     `json:"tier"`
	PointsValue        int64      `json:"points_value"`
	DurationDays       int        `json:"duration_days"`
	Status             string     `json:"status"`
	RedeemedBy         string     `json:"redeemed_by"`
	RedeemedByUsername string     `json:"redeemed_by_username"`
	RedeemedAt         *time.Time `json:"redeemed_at"`
	CreatedAt          time.Time  `json:"created_at"`
}

type corePointsStore interface {
	ListPointsUsers(ctx context.Context, page, size, offset int, keyword string) ([]corePointsUserAccount, int64, error)
	AdjustUserPoints(ctx context.Context, params points.AdjustParams) (int64, error)
	ListLedger(ctx context.Context, page, size, offset int, userID, changeType, keyword string) ([]corePointsLedgerItem, int64, error)
	GetPricing(ctx context.Context) (bool, []corePointsPricingRule, error)
	UpdatePricing(ctx context.Context, billingEnabled *bool, rules []corePricingRulePatch) (bool, []corePointsPricingRule, error)
	ListCards(ctx context.Context, page, size, offset int, status, keyword string) ([]coreActivationCardItem, int64, error)
	CreateCardBatch(ctx context.Context, count int, tier string, durationDays int, pointsValue int64, prefix string) ([]coreActivationCardItem, error)
	RevokeCard(ctx context.Context, cardID string) (*coreActivationCardItem, error)
}

type corePgPointsStore struct {
	pool *pgxpool.Pool
	pts  *points.Service
}

func coreNewPointsStore(d *common.Deps) corePointsStore {
	if d == nil || d.DB == nil || d.DB.Pool == nil {
		return nil
	}
	pts := d.Points
	if pts == nil {
		pts = points.NewService(d.DB.Pool)
	}
	return &corePgPointsStore{pool: d.DB.Pool, pts: pts}
}

func (s *corePgPointsStore) ListPointsUsers(ctx context.Context, page, size, offset int, keyword string) ([]corePointsUserAccount, int64, error) {
	whereSQL := ""
	args := make([]any, 0, 3)
	if keyword != "" {
		args = append(args, "%"+keyword+"%")
		whereSQL = " WHERE (u.username ILIKE $1 OR u.nickname ILIKE $1)"
	}

	var total int64
	if err := s.pool.QueryRow(ctx, "SELECT COUNT(*) FROM users u"+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("统计用户积分账户数失败: %w", err)
	}

	limitIdx := len(args) + 1
	offsetIdx := len(args) + 2
	listArgs := append(append([]any{}, args...), size, offset)
	rows, err := s.pool.Query(ctx, fmt.Sprintf(`
		SELECT u.id, u.username, u.nickname, COALESCE(w.id, ''),
		       COALESCE(m.tier, 'free'), COALESCE(m.points_balance, 0), COALESCE(m.points_total_used, 0),
		       u.status, COALESCE(m.updated_at, u.updated_at)
		FROM users u
		LEFT JOIN LATERAL (
			SELECT id FROM workspaces WHERE owner_user_id = u.id ORDER BY created_at ASC LIMIT 1
		) w ON TRUE
		LEFT JOIN memberships m ON m.user_id = u.id%s
		ORDER BY COALESCE(m.points_balance, 0) DESC, u.created_at DESC
		LIMIT $%d OFFSET $%d
	`, whereSQL, limitIdx, offsetIdx), listArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("查询积分账户列表失败: %w", err)
	}
	defer rows.Close()

	items := make([]corePointsUserAccount, 0, size)
	for rows.Next() {
		var it corePointsUserAccount
		if err := rows.Scan(
			&it.UserID, &it.Username, &it.Nickname, &it.WorkspaceID,
			&it.Tier, &it.PointsBalance, &it.PointsTotalUsed, &it.Status, &it.UpdatedAt,
		); err != nil {
			return nil, 0, fmt.Errorf("读取积分账户行失败: %w", err)
		}
		items = append(items, it)
	}
	return items, total, rows.Err()
}

func (s *corePgPointsStore) AdjustUserPoints(ctx context.Context, params points.AdjustParams) (int64, error) {
	var wsID string
	err := s.pool.QueryRow(ctx, `
		SELECT COALESCE((SELECT w.id FROM workspaces w WHERE w.owner_user_id = u.id ORDER BY w.created_at ASC LIMIT 1), '')
		FROM users u WHERE u.id = $1
	`, params.UserID).Scan(&wsID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, errCoreUserNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("校验目标用户失败: %w", err)
	}
	if params.WorkspaceID == "" {
		params.WorkspaceID = wsID
	}
	return s.pts.AdjustPoints(ctx, params)
}

func (s *corePgPointsStore) ListLedger(ctx context.Context, page, size, offset int, userID, changeType, keyword string) ([]corePointsLedgerItem, int64, error) {
	whereParts := make([]string, 0, 3)
	args := make([]any, 0, 5)
	if userID != "" {
		args = append(args, userID)
		whereParts = append(whereParts, fmt.Sprintf("pl.user_id = $%d", len(args)))
	}
	if changeType != "" {
		args = append(args, changeType)
		whereParts = append(whereParts, fmt.Sprintf("pl.change_type = $%d", len(args)))
	}
	if keyword != "" {
		args = append(args, "%"+keyword+"%")
		idx := len(args)
		whereParts = append(whereParts, fmt.Sprintf("(COALESCE(u.username,'') ILIKE $%d OR pl.reason ILIKE $%d OR pl.ref_id ILIKE $%d)", idx, idx, idx))
	}
	whereSQL := ""
	if len(whereParts) > 0 {
		whereSQL = " WHERE " + strings.Join(whereParts, " AND ")
	}

	var total int64
	if err := s.pool.QueryRow(ctx, "SELECT COUNT(*) FROM points_ledger pl LEFT JOIN users u ON u.id = pl.user_id"+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("统计积分流水总数失败: %w", err)
	}

	limitIdx := len(args) + 1
	offsetIdx := len(args) + 2
	listArgs := append(append([]any{}, args...), size, offset)
	rows, err := s.pool.Query(ctx, fmt.Sprintf(`
		SELECT pl.id, pl.user_id, COALESCE(u.username, ''), pl.workspace_id, pl.change_type,
		       pl.delta, pl.balance_after, pl.ref_type, pl.ref_id, pl.reason, pl.operator_user_id, pl.meta, pl.created_at
		FROM points_ledger pl
		LEFT JOIN users u ON u.id = pl.user_id%s
		ORDER BY pl.created_at DESC
		LIMIT $%d OFFSET $%d
	`, whereSQL, limitIdx, offsetIdx), listArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("查询积分流水失败: %w", err)
	}
	defer rows.Close()

	items := make([]corePointsLedgerItem, 0, size)
	for rows.Next() {
		var it corePointsLedgerItem
		var rawMeta []byte
		if err := rows.Scan(
			&it.ID, &it.UserID, &it.Username, &it.WorkspaceID, &it.ChangeType,
			&it.Delta, &it.BalanceAfter, &it.RefType, &it.RefID, &it.Reason,
			&it.OperatorUserID, &rawMeta, &it.CreatedAt,
		); err != nil {
			return nil, 0, err
		}
		it.Meta = map[string]any{}
		if len(rawMeta) > 0 {
			_ = json.Unmarshal(rawMeta, &it.Meta)
		}
		items = append(items, it)
	}
	return items, total, rows.Err()
}

func (s *corePgPointsStore) GetPricing(ctx context.Context) (bool, []corePointsPricingRule, error) {
	enabled := s.pts.IsBillingEnabled(ctx)
	rows, err := s.pool.Query(ctx, `
		SELECT module_key, display_name, category, cost_points, unit_desc, enabled, description, updated_at
		FROM points_pricing_rules
		ORDER BY category ASC, module_key ASC
	`)
	if err != nil {
		return enabled, nil, fmt.Errorf("查询积分定价规则失败: %w", err)
	}
	defer rows.Close()

	items := make([]corePointsPricingRule, 0, 16)
	for rows.Next() {
		var r corePointsPricingRule
		if err := rows.Scan(
			&r.ModuleKey, &r.DisplayName, &r.Category, &r.CostPoints,
			&r.UnitDesc, &r.Enabled, &r.Description, &r.UpdatedAt,
		); err != nil {
			return enabled, nil, err
		}
		items = append(items, r)
	}
	return enabled, items, rows.Err()
}

func (s *corePgPointsStore) UpdatePricing(ctx context.Context, billingEnabled *bool, rules []corePricingRulePatch) (bool, []corePointsPricingRule, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, nil, fmt.Errorf("开启更新定价事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if billingEnabled != nil {
		raw, _ := json.Marshal(map[string]any{"enabled": *billingEnabled})
		if _, err := tx.Exec(ctx, `
			INSERT INTO system_settings(key, value, description, updated_at)
			VALUES('points_billing', $1::jsonb, '积分扣费总开关', NOW())
			ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value, updated_at=NOW()
		`, string(raw)); err != nil {
			return false, nil, fmt.Errorf("更新积分计费总开关失败: %w", err)
		}
	}

	for _, rule := range rules {
		key := coreStr(rule.ModuleKey)
		var curName, curCat, curUnit, curDesc string
		var curCost int64
		var curEnabled bool
		err := tx.QueryRow(ctx, `
			SELECT display_name, category, cost_points, unit_desc, enabled, description
			FROM points_pricing_rules WHERE module_key=$1 FOR UPDATE
		`, key).Scan(&curName, &curCat, &curCost, &curUnit, &curEnabled, &curDesc)
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil, fmt.Errorf("%w: %s", errCoreRuleNotFound, key)
		}
		if err != nil {
			return false, nil, err
		}
		if rule.DisplayName != nil && coreStr(*rule.DisplayName) != "" {
			curName = coreStr(*rule.DisplayName)
		}
		if rule.Category != nil && coreStr(*rule.Category) != "" {
			curCat = coreStr(*rule.Category)
		}
		if rule.CostPoints != nil {
			curCost = *rule.CostPoints
		}
		if rule.UnitDesc != nil && coreStr(*rule.UnitDesc) != "" {
			curUnit = coreStr(*rule.UnitDesc)
		}
		if rule.Enabled != nil {
			curEnabled = *rule.Enabled
		}
		if rule.Description != nil {
			curDesc = coreStr(*rule.Description)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE points_pricing_rules
			SET display_name=$2, category=$3, cost_points=$4, unit_desc=$5, enabled=$6, description=$7, updated_at=NOW()
			WHERE module_key=$1
		`, key, curName, curCat, curCost, curUnit, curEnabled, curDesc); err != nil {
			return false, nil, fmt.Errorf("更新模块计费规则失败: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return false, nil, fmt.Errorf("提交定价更新事务失败: %w", err)
	}
	return s.GetPricing(ctx)
}

const coreCardAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

func coreGenerateCardCode(prefix string) (string, error) {
	seg := func(n int) (string, error) {
		buf := make([]byte, n)
		max := big.NewInt(int64(len(coreCardAlphabet)))
		for i := 0; i < n; i++ {
			idx, err := rand.Int(rand.Reader, max)
			if err != nil {
				return "", err
			}
			buf[i] = coreCardAlphabet[idx.Int64()]
		}
		return string(buf), nil
	}
	s1, err := seg(4)
	if err != nil {
		return "", err
	}
	s2, err := seg(4)
	if err != nil {
		return "", err
	}
	s3, err := seg(4)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s-%s-%s-%s", prefix, s1, s2, s3), nil
}

func coreSanitizeCardPrefix(raw string) string {
	upper := strings.ToUpper(coreStr(raw))
	if upper == "" {
		return "OPC"
	}
	var b strings.Builder
	for _, r := range upper {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
		if b.Len() >= 16 {
			break
		}
	}
	res := strings.Trim(b.String(), "-_")
	if res == "" {
		return "OPC"
	}
	return res
}

func (s *corePgPointsStore) ListCards(ctx context.Context, page, size, offset int, status, keyword string) ([]coreActivationCardItem, int64, error) {
	whereParts := make([]string, 0, 2)
	args := make([]any, 0, 4)
	if status != "" {
		args = append(args, status)
		whereParts = append(whereParts, fmt.Sprintf("ac.status = $%d", len(args)))
	}
	if keyword != "" {
		args = append(args, "%"+keyword+"%")
		idx := len(args)
		whereParts = append(whereParts, fmt.Sprintf("(ac.code ILIKE $%d OR COALESCE(u.username,'') ILIKE $%d)", idx, idx))
	}
	whereSQL := ""
	if len(whereParts) > 0 {
		whereSQL = " WHERE " + strings.Join(whereParts, " AND ")
	}

	var total int64
	if err := s.pool.QueryRow(ctx, "SELECT COUNT(*) FROM activation_codes ac LEFT JOIN users u ON u.id = ac.redeemed_by"+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("统计卡密数量失败: %w", err)
	}

	limitIdx := len(args) + 1
	offsetIdx := len(args) + 2
	listArgs := append(append([]any{}, args...), size, offset)
	rows, err := s.pool.Query(ctx, fmt.Sprintf(`
		SELECT ac.id, ac.code, ac.tier, ac.duration_days, ac.bonus_points, ac.status,
		       COALESCE(ac.redeemed_by, ''), COALESCE(u.username, ''), ac.redeemed_at, ac.created_at
		FROM activation_codes ac
		LEFT JOIN users u ON u.id = ac.redeemed_by%s
		ORDER BY ac.created_at DESC
		LIMIT $%d OFFSET $%d
	`, whereSQL, limitIdx, offsetIdx), listArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("查询卡密列表失败: %w", err)
	}
	defer rows.Close()

	items := make([]coreActivationCardItem, 0, size)
	for rows.Next() {
		var it coreActivationCardItem
		if err := rows.Scan(
			&it.ID, &it.Code, &it.Tier, &it.DurationDays, &it.PointsValue,
			&it.Status, &it.RedeemedBy, &it.RedeemedByUsername, &it.RedeemedAt, &it.CreatedAt,
		); err != nil {
			return nil, 0, err
		}
		items = append(items, it)
	}
	return items, total, rows.Err()
}

func (s *corePgPointsStore) CreateCardBatch(ctx context.Context, count int, tier string, durationDays int, pointsValue int64, prefix string) ([]coreActivationCardItem, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("开启批量制卡事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	items := make([]coreActivationCardItem, 0, count)
	seen := make(map[string]bool, count)
	for i := 0; i < count; i++ {
		var code string
		for retry := 0; retry < 8; retry++ {
			cand, gErr := coreGenerateCardCode(prefix)
			if gErr != nil {
				return nil, gErr
			}
			if !seen[cand] {
				code = cand
				seen[cand] = true
				break
			}
		}
		cid := coreNewID("act")
		var createdAt time.Time
		if err := tx.QueryRow(ctx, `
			INSERT INTO activation_codes(id, code, tier, duration_days, bonus_points, status)
			VALUES($1, $2, $3, $4, $5, 'unused')
			RETURNING created_at
		`, cid, code, tier, durationDays, pointsValue).Scan(&createdAt); err != nil {
			return nil, fmt.Errorf("写入会员卡密失败: %w", err)
		}
		items = append(items, coreActivationCardItem{
			ID:           cid,
			Code:         code,
			Tier:         tier,
			DurationDays: durationDays,
			PointsValue:  pointsValue,
			Status:       "unused",
			CreatedAt:    createdAt,
		})
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("提交批量制卡事务失败: %w", err)
	}
	return items, nil
}

func (s *corePgPointsStore) RevokeCard(ctx context.Context, cardID string) (*coreActivationCardItem, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("开启卡密作废事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var it coreActivationCardItem
	err = tx.QueryRow(ctx, `
		SELECT id, code, tier, duration_days, bonus_points, status, COALESCE(redeemed_by,''), redeemed_at, created_at
		FROM activation_codes WHERE id=$1 FOR UPDATE
	`, cardID).Scan(&it.ID, &it.Code, &it.Tier, &it.DurationDays, &it.PointsValue, &it.Status, &it.RedeemedBy, &it.RedeemedAt, &it.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errCoreCardNotFound
	}
	if err != nil {
		return nil, err
	}
	if it.Status != "unused" {
		return nil, errCoreCardNotUnused
	}
	if _, err := tx.Exec(ctx, `UPDATE activation_codes SET status='revoked' WHERE id=$1`, cardID); err != nil {
		return nil, fmt.Errorf("作废卡密失败: %w", err)
	}
	it.Status = "revoked"
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("提交卡密作废事务失败: %w", err)
	}
	return &it, nil
}

func handleAdminPointsUsers(d *common.Deps) http.HandlerFunc {
	return coreHandleAdminPointsUsers(coreNewPointsStore(d))
}

func coreHandleAdminPointsUsers(store corePointsStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		page, size, offset := coreParsePagination(r)
		if store == nil {
			common.OK(w, common.PageData{Items: []corePointsUserAccount{}, Total: 0, Page: page, PageSize: size})
			return
		}
		items, total, err := store.ListPointsUsers(r.Context(), page, size, offset, coreStr(r.URL.Query().Get("q")))
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		common.OK(w, common.PageData{Items: items, Total: total, Page: page, PageSize: size})
	}
}

func handleAdminPointsAdjust(d *common.Deps) http.HandlerFunc {
	return coreHandleAdminPointsAdjust(coreNewPointsStore(d), coreNewAuditStore(d))
}

func coreHandleAdminPointsAdjust(store corePointsStore, audit coreAuditStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			UserID        string `json:"user_id"`
			Delta         int64  `json:"delta"`
			Reason        string `json:"reason"`
			AllowNegative bool   `json:"allow_negative"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		req.UserID = coreStr(req.UserID)
		req.Reason = coreStr(req.Reason)
		if req.UserID == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少目标用户 ID")
			return
		}
		if req.Delta == 0 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "积分调账变动数值不能为 0")
			return
		}
		if req.Reason == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请填写积分调账原因")
			return
		}
		if store == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		opID, _ := coreOperatorFromRequest(r.Context(), r)
		balAfter, err := store.AdjustUserPoints(r.Context(), points.AdjustParams{
			UserID:         req.UserID,
			ChangeType:     "admin_adjust",
			Delta:          req.Delta,
			RefType:        "admin_adjust",
			RefID:          coreNewID("adj"),
			Reason:         req.Reason,
			OperatorUserID: opID,
			AllowNegative:  req.AllowNegative,
		})
		if err != nil {
			switch {
			case errors.Is(err, errCoreUserNotFound):
				common.Error(w, http.StatusNotFound, common.CodeNotFound, err.Error())
			case errors.Is(err, points.ErrInsufficientPoints):
				common.Error(w, http.StatusBadRequest, common.CodeInsufficientPoints, err.Error())
			default:
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			}
			return
		}
		coreRecordAuditWithStore(r.Context(), audit, r, "points.adjust", "user", req.UserID,
			fmt.Sprintf("管理员积分调账 %+d（原因: %s）", req.Delta, req.Reason),
			map[string]any{"user_id": req.UserID, "delta": req.Delta, "balance_after": balAfter, "allow_negative": req.AllowNegative},
		)
		common.OK(w, map[string]any{"user_id": req.UserID, "balance_after": balAfter, "delta": req.Delta})
	}
}

func handleAdminPointsLedger(d *common.Deps) http.HandlerFunc {
	return coreHandleAdminPointsLedger(coreNewPointsStore(d))
}

func coreHandleAdminPointsLedger(store corePointsStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		page, size, offset := coreParsePagination(r)
		if store == nil {
			common.OK(w, common.PageData{Items: []corePointsLedgerItem{}, Total: 0, Page: page, PageSize: size})
			return
		}
		items, total, err := store.ListLedger(
			r.Context(), page, size, offset,
			coreStr(r.URL.Query().Get("user_id")),
			coreStr(r.URL.Query().Get("change_type")),
			coreStr(r.URL.Query().Get("q")),
		)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		common.OK(w, common.PageData{Items: items, Total: total, Page: page, PageSize: size})
	}
}

func handleAdminPointsPricingGet(d *common.Deps) http.HandlerFunc {
	return coreHandleAdminPointsPricingGet(coreNewPointsStore(d))
}

func coreHandleAdminPointsPricingGet(store corePointsStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if store == nil {
			common.OK(w, map[string]any{"billing_enabled": false, "items": []corePointsPricingRule{}, "total": 0})
			return
		}
		enabled, items, err := store.GetPricing(r.Context())
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		common.OK(w, map[string]any{"billing_enabled": enabled, "items": items, "total": len(items)})
	}
}

func handleAdminPointsPricingUpdate(d *common.Deps) http.HandlerFunc {
	return coreHandleAdminPointsPricingUpdate(coreNewPointsStore(d), coreNewAuditStore(d))
}

func coreHandleAdminPointsPricingUpdate(store corePointsStore, audit coreAuditStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			BillingEnabled *bool                  `json:"billing_enabled"`
			Rules          []corePricingRulePatch `json:"rules"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		for _, rule := range req.Rules {
			if coreStr(rule.ModuleKey) == "" {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "计费规则缺少 module_key")
				return
			}
			if rule.CostPoints != nil && *rule.CostPoints < 0 {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "模块单次积分消耗不能为负数")
				return
			}
		}
		if store == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		enabled, items, err := store.UpdatePricing(r.Context(), req.BillingEnabled, req.Rules)
		if err != nil {
			if errors.Is(err, errCoreRuleNotFound) {
				common.Error(w, http.StatusNotFound, common.CodeNotFound, err.Error())
				return
			}
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		coreRecordAuditWithStore(r.Context(), audit, r, "points.pricing_update", "points_pricing", "global",
			"更新积分计费总开关与模块定价规则",
			map[string]any{"billing_enabled": enabled, "updated_rules": len(req.Rules)},
		)
		common.OK(w, map[string]any{"billing_enabled": enabled, "items": items, "total": len(items)})
	}
}

func handleAdminCardsList(d *common.Deps) http.HandlerFunc {
	return coreHandleAdminCardsList(coreNewPointsStore(d))
}

func coreHandleAdminCardsList(store corePointsStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		page, size, offset := coreParsePagination(r)
		if store == nil {
			common.OK(w, common.PageData{Items: []coreActivationCardItem{}, Total: 0, Page: page, PageSize: size})
			return
		}
		items, total, err := store.ListCards(
			r.Context(), page, size, offset,
			coreStr(r.URL.Query().Get("status")),
			coreStr(r.URL.Query().Get("q")),
		)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		common.OK(w, common.PageData{Items: items, Total: total, Page: page, PageSize: size})
	}
}

func handleAdminCardsBatch(d *common.Deps) http.HandlerFunc {
	return coreHandleAdminCardsBatch(coreNewPointsStore(d), coreNewAuditStore(d))
}

func coreHandleAdminCardsBatch(store corePointsStore, audit coreAuditStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Count        int    `json:"count"`
			Tier         string `json:"tier"`
			DurationDays int    `json:"duration_days"`
			PointsValue  int64  `json:"points_value"`
			BonusPoints  *int64 `json:"bonus_points"`
			Prefix       string `json:"prefix"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		if req.Count < 1 || req.Count > 200 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "单次批量生成卡密数量必须在 1 到 200 之间")
			return
		}
		tier := strings.ToLower(coreStr(req.Tier))
		if tier == "" {
			tier = "pro"
		}
		if !coreValidTier(tier) {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "不支持的卡密会员等级，仅支持 free/pro/studio/enterprise")
			return
		}
		ptsVal := req.PointsValue
		if ptsVal == 0 && req.BonusPoints != nil {
			ptsVal = *req.BonusPoints
		}
		if req.DurationDays < 0 || ptsVal < 0 || (req.DurationDays == 0 && ptsVal == 0) {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "卡密有效天数与赠送积分不能为负数，且不可同时为 0")
			return
		}
		if store == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		prefix := coreSanitizeCardPrefix(req.Prefix)
		items, err := store.CreateCardBatch(r.Context(), req.Count, tier, req.DurationDays, ptsVal, prefix)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		coreRecordAuditWithStore(r.Context(), audit, r, "cards.batch_create", "activation_code", prefix,
			fmt.Sprintf("批量生成 %d 张会员卡密 (%s / %d天 / %d积分)", len(items), tier, req.DurationDays, ptsVal),
			map[string]any{"count": len(items), "tier": tier, "duration_days": req.DurationDays, "points_value": ptsVal, "prefix": prefix},
		)
		common.OK(w, map[string]any{"items": items, "count": len(items), "total": len(items)})
	}
}

func handleAdminCardRevoke(d *common.Deps) http.HandlerFunc {
	return coreHandleAdminCardRevoke(coreNewPointsStore(d), coreNewAuditStore(d))
}

func coreHandleAdminCardRevoke(store corePointsStore, audit coreAuditStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cardID := coreStr(chi.URLParam(r, "id"))
		if cardID == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少卡密 ID")
			return
		}
		if store == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		card, err := store.RevokeCard(r.Context(), cardID)
		if err != nil {
			switch {
			case errors.Is(err, errCoreCardNotFound):
				common.Error(w, http.StatusNotFound, common.CodeNotFound, err.Error())
			case errors.Is(err, errCoreCardNotUnused):
				common.Error(w, http.StatusConflict, common.CodeConflict, err.Error())
			default:
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			}
			return
		}
		coreRecordAuditWithStore(r.Context(), audit, r, "cards.revoke", "activation_code", cardID,
			"作废会员卡密: "+card.Code,
			map[string]any{"card_id": card.ID, "code": card.Code, "status": card.Status},
		)
		common.OK(w, card)
	}
}
