package handlers_admin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/points"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/ai-opc/opc-server/internal/sms"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	errCoreUserNotFound   = errors.New("目标用户不存在")
	errCoreUserConflict   = errors.New("该用户名已存在")
	errCorePhoneConflict  = errors.New("该手机号已被其他账号使用")
	errCoreLastSuperAdmin = errors.New("禁止禁用或剥夺最后一个启用状态的超级管理员")
	errCoreInvalidRoleRef = errors.New("包含不存在的角色标识")
)

type coreAdminUserItem struct {
	ID                string              `json:"id"`
	Username          string              `json:"username"`
	Nickname          string              `json:"nickname"`
	Email             string              `json:"email"`
	Phone             string              `json:"phone"`
	AvatarURL         string              `json:"avatar_url"`
	Role              string              `json:"role"`
	Roles             []security.RoleInfo `json:"roles"`
	Status            string              `json:"status"`
	WorkspaceID       string              `json:"workspace_id"`
	Tier              string              `json:"tier"`
	PlanName          string              `json:"plan_name"`
	PointsBalance     int64               `json:"points_balance"`
	Credits           int64               `json:"credits"`
	StorageUsedBytes  int64               `json:"storage_used_bytes"`
	StorageQuotaBytes int64               `json:"storage_quota_bytes"`
	LastLoginAt       *time.Time          `json:"last_login_at"`
	CreatedAt         time.Time           `json:"created_at"`
	UpdatedAt         time.Time           `json:"updated_at"`
}

type coreUserListQuery struct {
	Page     int
	PageSize int
	Offset   int
	Keyword  string
	Status   string
	RoleCode string
}

type coreCreateUserInput struct {
	Username          string
	PasswordHash      string
	Nickname          string
	Email             string
	Phone             string
	Status            string
	RoleIDs           []string
	RoleCodes         []string
	Tier              string
	InitialPoints     int64
	StorageQuotaBytes int64
	OperatorUserID    string
}

type coreUpdateUserInput struct {
	Nickname          *string
	Email             *string
	Phone             *string
	Status            *string
	RoleIDs           *[]string
	Tier              *string
	StorageQuotaBytes *int64
}

type coreUserStore interface {
	ListUsers(ctx context.Context, q coreUserListQuery) ([]coreAdminUserItem, int64, error)
	CreateUser(ctx context.Context, in coreCreateUserInput) (*coreAdminUserItem, error)
	UpdateUser(ctx context.Context, userID string, in coreUpdateUserInput) (*coreAdminUserItem, int, bool, error)
	ResetPassword(ctx context.Context, userID, passwordHash string) (int, error)
	KickUser(ctx context.Context, userID string) (int, error)
}

type corePgUserStore struct {
	pool *pgxpool.Pool
	pts  *points.Service
}

func coreNewUserStore(d *common.Deps) coreUserStore {
	if d == nil || d.DB == nil || d.DB.Pool == nil {
		return nil
	}
	pts := d.Points
	if pts == nil {
		pts = points.NewService(d.DB.Pool)
	}
	return &corePgUserStore{pool: d.DB.Pool, pts: pts}
}

func coreValidTier(tier string) bool {
	switch strings.ToLower(coreStr(tier)) {
	case "free", "pro", "studio", "enterprise":
		return true
	default:
		return false
	}
}

func coreValidUserStatus(status string) bool {
	switch strings.ToLower(coreStr(status)) {
	case "active", "disabled":
		return true
	default:
		return false
	}
}

func coreUniqueStrings(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		trimmed := coreStr(s)
		if trimmed == "" {
			continue
		}
		if _, ok := seen[trimmed]; !ok {
			seen[trimmed] = struct{}{}
			out = append(out, trimmed)
		}
	}
	return out
}

func (s *corePgUserStore) ListUsers(ctx context.Context, q coreUserListQuery) ([]coreAdminUserItem, int64, error) {
	whereParts := make([]string, 0, 3)
	args := make([]any, 0, 5)
	if q.Status != "" {
		args = append(args, q.Status)
		whereParts = append(whereParts, fmt.Sprintf("u.status = $%d", len(args)))
	}
	if q.Keyword != "" {
		args = append(args, "%"+q.Keyword+"%")
		idx := len(args)
		whereParts = append(whereParts, fmt.Sprintf("(u.username ILIKE $%d OR u.nickname ILIKE $%d OR u.email ILIKE $%d OR u.phone ILIKE $%d)", idx, idx, idx, idx))
	}
	if q.RoleCode != "" {
		args = append(args, q.RoleCode)
		whereParts = append(whereParts, fmt.Sprintf(
			"EXISTS (SELECT 1 FROM user_roles ur JOIN roles r ON r.id = ur.role_id WHERE ur.user_id = u.id AND r.code = $%d)",
			len(args),
		))
	}
	whereSQL := ""
	if len(whereParts) > 0 {
		whereSQL = " WHERE " + strings.Join(whereParts, " AND ")
	}

	var total int64
	if err := s.pool.QueryRow(ctx, "SELECT COUNT(*) FROM users u"+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("统计用户总数失败: %w", err)
	}

	limitIdx := len(args) + 1
	offsetIdx := len(args) + 2
	listArgs := append(append([]any{}, args...), q.PageSize, q.Offset)
	rows, err := s.pool.Query(ctx, fmt.Sprintf(`
		SELECT u.id, u.username, u.nickname, u.email, u.phone, u.avatar_url, u.role, u.status,
		       COALESCE(w.id, ''), COALESCE(m.tier, 'free'), COALESCE(m.points_balance, 0),
		       COALESCE((SELECT SUM(ma.file_size) FROM media_assets ma WHERE ma.workspace_id = w.id AND ma.deleted_at IS NULL), w.storage_used_bytes, 0),
		       COALESCE(w.storage_quota_bytes, 107374182400),
		       u.last_login_at, u.created_at, u.updated_at
		FROM users u
		LEFT JOIN LATERAL (
			SELECT id, storage_used_bytes, storage_quota_bytes
			FROM workspaces WHERE owner_user_id = u.id
			ORDER BY created_at ASC LIMIT 1
		) w ON TRUE
		LEFT JOIN memberships m ON m.user_id = u.id%s
		ORDER BY u.created_at DESC
		LIMIT $%d OFFSET $%d
	`, whereSQL, limitIdx, offsetIdx), listArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("查询用户列表失败: %w", err)
	}
	defer rows.Close()

	items := make([]coreAdminUserItem, 0, q.PageSize)
	userIDs := make([]string, 0, q.PageSize)
	for rows.Next() {
		var it coreAdminUserItem
		if err := rows.Scan(
			&it.ID, &it.Username, &it.Nickname, &it.Email, &it.Phone, &it.AvatarURL, &it.Role, &it.Status,
			&it.WorkspaceID, &it.Tier, &it.PointsBalance,
			&it.StorageUsedBytes, &it.StorageQuotaBytes,
			&it.LastLoginAt, &it.CreatedAt, &it.UpdatedAt,
		); err != nil {
			return nil, 0, fmt.Errorf("读取用户记录失败: %w", err)
		}
		it.PlanName = it.Tier
		it.Credits = it.PointsBalance
		it.Roles = []security.RoleInfo{}
		items = append(items, it)
		userIDs = append(userIDs, it.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("遍历用户列表失败: %w", err)
	}
	if len(userIDs) > 0 {
		roleMap, err := s.loadUsersRolesMap(ctx, userIDs)
		if err != nil {
			return nil, 0, err
		}
		for i := range items {
			if rs, ok := roleMap[items[i].ID]; ok {
				items[i].Roles = rs
			}
		}
	}
	return items, total, nil
}

func (s *corePgUserStore) loadUsersRolesMap(ctx context.Context, userIDs []string) (map[string][]security.RoleInfo, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT ur.user_id, r.id, r.code, r.name
		FROM user_roles ur
		JOIN roles r ON r.id = ur.role_id
		WHERE ur.user_id = ANY($1)
		ORDER BY r.created_at ASC
	`, userIDs)
	if err != nil {
		return nil, fmt.Errorf("查询用户角色列表失败: %w", err)
	}
	defer rows.Close()
	out := make(map[string][]security.RoleInfo, len(userIDs))
	for rows.Next() {
		var uid string
		var ri security.RoleInfo
		if err := rows.Scan(&uid, &ri.ID, &ri.Code, &ri.Name); err != nil {
			return nil, err
		}
		out[uid] = append(out[uid], ri)
	}
	return out, rows.Err()
}

func (s *corePgUserStore) getUserByID(ctx context.Context, userID string) (*coreAdminUserItem, error) {
	var it coreAdminUserItem
	err := s.pool.QueryRow(ctx, `
		SELECT u.id, u.username, u.nickname, u.email, u.phone, u.avatar_url, u.role, u.status,
		       COALESCE(w.id, ''), COALESCE(m.tier, 'free'), COALESCE(m.points_balance, 0),
		       COALESCE((SELECT SUM(ma.file_size) FROM media_assets ma WHERE ma.workspace_id = w.id AND ma.deleted_at IS NULL), w.storage_used_bytes, 0),
		       COALESCE(w.storage_quota_bytes, 107374182400),
		       u.last_login_at, u.created_at, u.updated_at
		FROM users u
		LEFT JOIN LATERAL (
			SELECT id, storage_used_bytes, storage_quota_bytes
			FROM workspaces WHERE owner_user_id = u.id
			ORDER BY created_at ASC LIMIT 1
		) w ON TRUE
		LEFT JOIN memberships m ON m.user_id = u.id
		WHERE u.id = $1
	`, userID).Scan(
		&it.ID, &it.Username, &it.Nickname, &it.Email, &it.Phone, &it.AvatarURL, &it.Role, &it.Status,
		&it.WorkspaceID, &it.Tier, &it.PointsBalance,
		&it.StorageUsedBytes, &it.StorageQuotaBytes,
		&it.LastLoginAt, &it.CreatedAt, &it.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errCoreUserNotFound
	}
	if err != nil {
		return nil, err
	}
	it.PlanName = it.Tier
	it.Credits = it.PointsBalance
	it.Roles = []security.RoleInfo{}
	roleMap, err := s.loadUsersRolesMap(ctx, []string{userID})
	if err == nil {
		if rs, ok := roleMap[userID]; ok {
			it.Roles = rs
		}
	}
	return &it, nil
}

func (s *corePgUserStore) resolveRolesTx(ctx context.Context, tx pgx.Tx, roleIDs, roleCodes []string, defaultCreator bool) ([]string, bool, error) {
	ids := coreUniqueStrings(roleIDs)
	codes := coreUniqueStrings(roleCodes)
	resolved := make([]string, 0, len(ids)+len(codes))
	hasAdminAccess := false

	if len(ids) > 0 {
		rows, err := tx.Query(ctx, `
			SELECT r.id, r.code,
			       EXISTS(SELECT 1 FROM role_permissions rp WHERE rp.role_id = r.id AND (rp.permission_code = 'admin:access' OR rp.permission_code LIKE 'admin:%'))
			FROM roles r WHERE r.id = ANY($1)
		`, ids)
		if err != nil {
			return nil, false, err
		}
		found := map[string]bool{}
		for rows.Next() {
			var id, code string
			var isAdm bool
			if err := rows.Scan(&id, &code, &isAdm); err != nil {
				rows.Close()
				return nil, false, err
			}
			found[id] = true
			resolved = append(resolved, id)
			if code == "super_admin" || isAdm {
				hasAdminAccess = true
			}
		}
		rows.Close()
		for _, want := range ids {
			if !found[want] {
				return nil, false, errCoreInvalidRoleRef
			}
		}
	} else if len(codes) > 0 {
		rows, err := tx.Query(ctx, `
			SELECT r.id, r.code,
			       EXISTS(SELECT 1 FROM role_permissions rp WHERE rp.role_id = r.id AND (rp.permission_code = 'admin:access' OR rp.permission_code LIKE 'admin:%'))
			FROM roles r WHERE r.code = ANY($1)
		`, codes)
		if err != nil {
			return nil, false, err
		}
		found := map[string]bool{}
		for rows.Next() {
			var id, code string
			var isAdm bool
			if err := rows.Scan(&id, &code, &isAdm); err != nil {
				rows.Close()
				return nil, false, err
			}
			found[code] = true
			resolved = append(resolved, id)
			if code == "super_admin" || isAdm {
				hasAdminAccess = true
			}
		}
		rows.Close()
		for _, want := range codes {
			if !found[want] {
				return nil, false, errCoreInvalidRoleRef
			}
		}
	} else if defaultCreator {
		var creatorID string
		if err := tx.QueryRow(ctx, `SELECT id FROM roles WHERE code='creator' LIMIT 1`).Scan(&creatorID); err == nil && creatorID != "" {
			resolved = append(resolved, creatorID)
		}
	}
	return coreUniqueStrings(resolved), hasAdminAccess, nil
}

func (s *corePgUserStore) CreateUser(ctx context.Context, in coreCreateUserInput) (*coreAdminUserItem, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("开启创建用户事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	roleIDs, hasAdmin, err := s.resolveRolesTx(ctx, tx, in.RoleIDs, in.RoleCodes, true)
	if err != nil {
		return nil, err
	}
	fallbackRole := "creator"
	if hasAdmin {
		fallbackRole = "admin"
	}

	uid := coreNewID("usr")
	wid := coreNewID("ws")
	mid := coreNewID("mem")
	wsName := in.Nickname + "的创作空间"

	if in.Phone != "" {
		_, _ = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('opc_phone:' || $1))`, in.Phone)
		var phoneDup bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE phone=$1)`, in.Phone).Scan(&phoneDup); err == nil && phoneDup {
			return nil, errCorePhoneConflict
		}
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO users(id, username, nickname, email, phone, password_hash, role, status)
		VALUES($1, $2, $3, $4, $5, $6, $7, $8)
	`, uid, in.Username, in.Nickname, in.Email, in.Phone, in.PasswordHash, fallbackRole, in.Status); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, errCoreUserConflict
		}
		return nil, fmt.Errorf("创建用户失败: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO workspaces(id, owner_user_id, name, storage_quota_bytes)
		VALUES($1, $2, $3, $4)
	`, wid, uid, wsName, in.StorageQuotaBytes); err != nil {
		return nil, fmt.Errorf("创建用户工作空间失败: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO memberships(id, user_id, tier, points_balance)
		VALUES($1, $2, $3, 0)
	`, mid, uid, in.Tier); err != nil {
		return nil, fmt.Errorf("创建会员账户失败: %w", err)
	}
	if in.InitialPoints > 0 && s.pts != nil {
		if _, err := s.pts.AdjustPointsTx(ctx, tx, points.AdjustParams{
			UserID: uid, WorkspaceID: wid, ChangeType: "admin_adjust", Delta: in.InitialPoints,
			RefType: "user_create", RefID: uid, Reason: "管理员新建用户初始积分", OperatorUserID: in.OperatorUserID,
		}); err != nil {
			return nil, fmt.Errorf("写入初始积分流水失败: %w", err)
		}
	}
	for _, rid := range roleIDs {
		if _, err := tx.Exec(ctx, `INSERT INTO user_roles(user_id, role_id) VALUES($1, $2) ON CONFLICT DO NOTHING`, uid, rid); err != nil {
			return nil, fmt.Errorf("绑定用户角色失败: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("提交创建用户事务失败: %w", err)
	}
	return s.getUserByID(ctx, uid)
}

func (s *corePgUserStore) UpdateUser(ctx context.Context, userID string, in coreUpdateUserInput) (*coreAdminUserItem, int, bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, 0, false, fmt.Errorf("开启更新用户事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var curStatus, curNick, curEmail, curPhone, curRole string
	if err := tx.QueryRow(ctx, `SELECT status, nickname, email, COALESCE(phone, ''), role FROM users WHERE id=$1 FOR UPDATE`, userID).
		Scan(&curStatus, &curNick, &curEmail, &curPhone, &curRole); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, 0, false, errCoreUserNotFound
		}
		return nil, 0, false, err
	}

	var wasSuperAdmin bool
	_ = tx.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM user_roles ur JOIN roles r ON r.id = ur.role_id
			WHERE ur.user_id = $1 AND r.code = 'super_admin' AND r.status = 'active'
		)
	`, userID).Scan(&wasSuperAdmin)

	nextStatus := curStatus
	if in.Status != nil {
		nextStatus = strings.ToLower(coreStr(*in.Status))
	}
	var resolvedRoleIDs []string
	nextHasAdmin := curRole == "admin"
	willKeepSuperAdmin := wasSuperAdmin
	if in.RoleIDs != nil {
		var rErr error
		resolvedRoleIDs, nextHasAdmin, rErr = s.resolveRolesTx(ctx, tx, *in.RoleIDs, nil, false)
		if rErr != nil {
			return nil, 0, false, rErr
		}
		willKeepSuperAdmin = false
		if len(resolvedRoleIDs) > 0 {
			_ = tx.QueryRow(ctx, `
				SELECT EXISTS(SELECT 1 FROM roles WHERE id = ANY($1) AND code = 'super_admin' AND status = 'active')
			`, resolvedRoleIDs).Scan(&willKeepSuperAdmin)
		}
	}

	if curStatus == "active" && wasSuperAdmin && (nextStatus != "active" || !willKeepSuperAdmin) {
		var otherCount int
		if err := tx.QueryRow(ctx, `
			SELECT COUNT(DISTINCT u.id)
			FROM users u
			JOIN user_roles ur ON ur.user_id = u.id
			JOIN roles r ON r.id = ur.role_id
			WHERE u.id <> $1 AND u.status = 'active' AND r.code = 'super_admin' AND r.status = 'active'
		`, userID).Scan(&otherCount); err != nil {
			return nil, 0, false, err
		}
		if otherCount == 0 {
			return nil, 0, false, errCoreLastSuperAdmin
		}
	}

	if in.Nickname != nil {
		curNick = coreStr(*in.Nickname)
	}
	if in.Email != nil {
		curEmail = coreStr(*in.Email)
	}
	if in.Phone != nil {
		curPhone = coreStr(*in.Phone)
		if curPhone != "" {
			_, _ = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('opc_phone:' || $1))`, curPhone)
			var phoneDup bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE phone=$1 AND id<>$2)`, curPhone, userID).Scan(&phoneDup); err == nil && phoneDup {
				return nil, 0, false, errCorePhoneConflict
			}
		}
	}
	if in.RoleIDs != nil {
		if nextHasAdmin {
			curRole = "admin"
		} else {
			curRole = "creator"
		}
		if _, err := tx.Exec(ctx, `DELETE FROM user_roles WHERE user_id = $1`, userID); err != nil {
			return nil, 0, false, err
		}
		for _, rid := range resolvedRoleIDs {
			if _, err := tx.Exec(ctx, `INSERT INTO user_roles(user_id, role_id) VALUES($1, $2) ON CONFLICT DO NOTHING`, userID, rid); err != nil {
				return nil, 0, false, err
			}
		}
	}

	var newVer int
	bumped := false
	if nextStatus == "disabled" && curStatus != "disabled" {
		if err := tx.QueryRow(ctx, `
			UPDATE users
			SET nickname=$2, email=$3, phone=$4, status=$5, role=$6, session_version=session_version+1, updated_at=NOW()
			WHERE id=$1 RETURNING session_version
		`, userID, curNick, curEmail, curPhone, nextStatus, curRole).Scan(&newVer); err != nil {
			return nil, 0, false, err
		}
		if _, err := tx.Exec(ctx, `UPDATE sessions SET revoked=TRUE WHERE user_id=$1 AND revoked=FALSE`, userID); err != nil {
			return nil, 0, false, err
		}
		bumped = true
	} else {
		if _, err := tx.Exec(ctx, `
			UPDATE users SET nickname=$2, email=$3, phone=$4, status=$5, role=$6, updated_at=NOW() WHERE id=$1
		`, userID, curNick, curEmail, curPhone, nextStatus, curRole); err != nil {
			return nil, 0, false, err
		}
	}

	if in.Tier != nil {
		tier := strings.ToLower(coreStr(*in.Tier))
		if _, err := tx.Exec(ctx, `
			INSERT INTO memberships(id, user_id, tier, points_balance) VALUES($1, $2, $3, 0)
			ON CONFLICT (user_id) DO UPDATE SET tier=EXCLUDED.tier, updated_at=NOW()
		`, coreNewID("mem"), userID, tier); err != nil {
			return nil, 0, false, err
		}
	}
	if in.StorageQuotaBytes != nil {
		if _, err := tx.Exec(ctx, `
			UPDATE workspaces SET storage_quota_bytes=$2, updated_at=NOW() WHERE owner_user_id=$1
		`, userID, *in.StorageQuotaBytes); err != nil {
			return nil, 0, false, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, 0, false, fmt.Errorf("提交更新用户事务失败: %w", err)
	}
	item, err := s.getUserByID(ctx, userID)
	return item, newVer, bumped, err
}

func (s *corePgUserStore) ResetPassword(ctx context.Context, userID, passwordHash string) (int, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("开启重置密码事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var newVer int
	err = tx.QueryRow(ctx, `
		UPDATE users SET password_hash=$2, session_version=session_version+1, updated_at=NOW()
		WHERE id=$1 RETURNING session_version
	`, userID, passwordHash).Scan(&newVer)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, errCoreUserNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("更新用户密码失败: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE sessions SET revoked=TRUE WHERE user_id=$1 AND revoked=FALSE`, userID); err != nil {
		return 0, fmt.Errorf("撤销用户会话失败: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("提交重置密码事务失败: %w", err)
	}
	return newVer, nil
}

func (s *corePgUserStore) KickUser(ctx context.Context, userID string) (int, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("开启强制下线事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var newVer int
	err = tx.QueryRow(ctx, `
		UPDATE users SET session_version=session_version+1, updated_at=NOW()
		WHERE id=$1 RETURNING session_version
	`, userID).Scan(&newVer)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, errCoreUserNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("递增用户会话版本失败: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE sessions SET revoked=TRUE WHERE user_id=$1 AND revoked=FALSE`, userID); err != nil {
		return 0, fmt.Errorf("吊销用户历史会话失败: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("提交强制下线事务失败: %w", err)
	}
	return newVer, nil
}

func handleAdminUsersList(d *common.Deps) http.HandlerFunc {
	return coreHandleAdminUsersList(coreNewUserStore(d))
}

func coreHandleAdminUsersList(store coreUserStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		page, size, offset := coreParsePagination(r)
		if store == nil {
			common.OK(w, common.PageData{Items: []coreAdminUserItem{}, Total: 0, Page: page, PageSize: size})
			return
		}
		q := coreUserListQuery{
			Page:     page,
			PageSize: size,
			Offset:   offset,
			Keyword:  coreStr(r.URL.Query().Get("q")),
			Status:   coreStr(r.URL.Query().Get("status")),
			RoleCode: coreStr(r.URL.Query().Get("role_code")),
		}
		items, total, err := store.ListUsers(r.Context(), q)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		common.OK(w, common.PageData{Items: items, Total: total, Page: page, PageSize: size})
	}
}

func handleAdminUserCreate(d *common.Deps) http.HandlerFunc {
	return coreHandleAdminUserCreate(d, coreNewUserStore(d), coreNewAuditStore(d))
}

func coreHandleAdminUserCreate(_ *common.Deps, store coreUserStore, audit coreAuditStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Username       string   `json:"username"`
			Password       string   `json:"password"`
			Nickname       string   `json:"nickname"`
			Email          string   `json:"email"`
			Phone          string   `json:"phone"`
			Status         string   `json:"status"`
			RoleIDs        []string `json:"role_ids"`
			RoleCodes      []string `json:"role_codes"`
			Tier           string   `json:"tier"`
			InitialPoints  *int64   `json:"initial_points"`
			PointsBalance  *int64   `json:"points_balance"`
			StorageQuotaGB *int64   `json:"storage_quota_gb"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		req.Username = coreStr(req.Username)
		if len(req.Username) < 3 || len(req.Username) > 64 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "用户名长度须为 3 到 64 个字符")
			return
		}
		hash, err := security.HashPassword(req.Password)
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			return
		}
		req.Nickname = coreStr(req.Nickname)
		if req.Nickname == "" {
			req.Nickname = req.Username
		}
		if utf8.RuneCountInString(req.Nickname) > 80 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "昵称长度不能超过 80 个字符")
			return
		}
		status := strings.ToLower(coreStr(req.Status))
		if status == "" {
			status = "active"
		}
		if !coreValidUserStatus(status) {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "不支持的用户状态，仅支持 active 或 disabled")
			return
		}
		tier := strings.ToLower(coreStr(req.Tier))
		if tier == "" {
			tier = "free"
		}
		if !coreValidTier(tier) {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "不支持的会员等级，仅支持 free/pro/studio/enterprise")
			return
		}
		var initPts int64
		if req.InitialPoints != nil {
			initPts = *req.InitialPoints
		} else if req.PointsBalance != nil {
			initPts = *req.PointsBalance
		}
		if initPts < 0 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "初始积分不能为负数")
			return
		}
		quotaGB := int64(100)
		if req.StorageQuotaGB != nil {
			quotaGB = *req.StorageQuotaGB
		}
		if quotaGB < 0 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "存储配额不能为负数")
			return
		}
		req.Phone = coreStr(req.Phone)
		if req.Phone != "" && !sms.IsValidPhone(req.Phone) {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请输入正确的 11 位手机号码")
			return
		}
		if store == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		opID, _ := coreOperatorFromRequest(r.Context(), r)
		created, err := store.CreateUser(r.Context(), coreCreateUserInput{
			Username:          req.Username,
			PasswordHash:      hash,
			Nickname:          req.Nickname,
			Email:             coreStr(req.Email),
			Phone:             req.Phone,
			Status:            status,
			RoleIDs:           req.RoleIDs,
			RoleCodes:         req.RoleCodes,
			Tier:              tier,
			InitialPoints:     initPts,
			StorageQuotaBytes: quotaGB * 1024 * 1024 * 1024,
			OperatorUserID:    opID,
		})
		if err != nil {
			switch {
			case errors.Is(err, errCoreUserConflict), errors.Is(err, errCorePhoneConflict):
				common.Error(w, http.StatusConflict, common.CodeConflict, err.Error())
			case errors.Is(err, errCoreInvalidRoleRef):
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			default:
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			}
			return
		}
		coreRecordAuditWithStore(r.Context(), audit, r, "user.create", "user", created.ID,
			"创建用户账号: "+created.Username,
			map[string]any{"username": created.Username, "tier": created.Tier, "initial_points": initPts},
		)
		common.OK(w, created)
	}
}

func handleAdminUserUpdate(d *common.Deps) http.HandlerFunc {
	return coreHandleAdminUserUpdate(d, coreNewUserStore(d), coreNewAuditStore(d))
}

func coreHandleAdminUserUpdate(d *common.Deps, store coreUserStore, audit coreAuditStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := coreStr(chi.URLParam(r, "id"))
		if userID == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少目标用户 ID")
			return
		}
		var req struct {
			Nickname       *string   `json:"nickname"`
			Email          *string   `json:"email"`
			Phone          *string   `json:"phone"`
			Status         *string   `json:"status"`
			RoleIDs        *[]string `json:"role_ids"`
			Tier           *string   `json:"tier"`
			StorageQuotaGB *int64    `json:"storage_quota_gb"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		if req.Nickname != nil {
			n := coreStr(*req.Nickname)
			if n == "" || utf8.RuneCountInString(n) > 80 {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "昵称不能为空且长度不超过 80 个字符")
				return
			}
		}
		if req.Status != nil && !coreValidUserStatus(*req.Status) {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "不支持的用户状态，仅支持 active 或 disabled")
			return
		}
		if req.Tier != nil && !coreValidTier(*req.Tier) {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "不支持的会员等级，仅支持 free/pro/studio/enterprise")
			return
		}
		var quotaBytes *int64
		if req.StorageQuotaGB != nil {
			if *req.StorageQuotaGB < 0 {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "存储配额不能为负数")
				return
			}
			v := *req.StorageQuotaGB * 1024 * 1024 * 1024
			quotaBytes = &v
		}
		if req.Phone != nil {
			p := coreStr(*req.Phone)
			if p != "" && !sms.IsValidPhone(p) {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请输入正确的 11 位手机号码")
				return
			}
			req.Phone = &p
		}
		if store == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}

		updated, newVer, bumped, err := store.UpdateUser(r.Context(), userID, coreUpdateUserInput{
			Nickname:          req.Nickname,
			Email:             req.Email,
			Phone:             req.Phone,
			Status:            req.Status,
			RoleIDs:           req.RoleIDs,
			Tier:              req.Tier,
			StorageQuotaBytes: quotaBytes,
		})
		if err != nil {
			switch {
			case errors.Is(err, errCoreUserNotFound):
				common.Error(w, http.StatusNotFound, common.CodeNotFound, err.Error())
			case errors.Is(err, errCorePhoneConflict):
				common.Error(w, http.StatusConflict, common.CodeConflict, err.Error())
			case errors.Is(err, errCoreLastSuperAdmin):
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			case errors.Is(err, errCoreInvalidRoleRef):
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			default:
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			}
			return
		}
		if bumped && d != nil && d.Sessions != nil {
			_ = d.Sessions.BumpSessionVersion(r.Context(), userID, newVer)
		}
		if d != nil && d.RBAC != nil {
			d.RBAC.InvalidateUser(r.Context(), userID)
		}
		coreRecordAuditWithStore(r.Context(), audit, r, "user.update", "user", userID,
			"更新用户信息与权限: "+updated.Username,
			map[string]any{"status": updated.Status, "tier": updated.Tier, "roles": updated.Roles},
		)
		common.OK(w, updated)
	}
}

func handleAdminUserResetPassword(d *common.Deps) http.HandlerFunc {
	return coreHandleAdminUserResetPassword(d, coreNewUserStore(d), coreNewAuditStore(d))
}

func coreHandleAdminUserResetPassword(d *common.Deps, store coreUserStore, audit coreAuditStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := coreStr(chi.URLParam(r, "id"))
		if userID == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少目标用户 ID")
			return
		}
		var req struct {
			NewPassword string `json:"new_password"`
			Password    string `json:"password"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		pwd := req.NewPassword
		if pwd == "" {
			pwd = req.Password
		}
		hash, err := security.HashPassword(pwd)
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			return
		}
		if store == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		newVer, err := store.ResetPassword(r.Context(), userID, hash)
		if err != nil {
			if errors.Is(err, errCoreUserNotFound) {
				common.Error(w, http.StatusNotFound, common.CodeNotFound, err.Error())
				return
			}
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		if d != nil && d.Sessions != nil {
			_ = d.Sessions.BumpSessionVersion(r.Context(), userID, newVer)
		}
		coreRecordAuditWithStore(r.Context(), audit, r, "user.reset_password", "user", userID,
			"管理员重置用户登录密码并吊销历史会话",
			map[string]any{"user_id": userID, "session_version": newVer},
		)
		common.OK(w, map[string]any{
			"updated":         true,
			"user_id":         userID,
			"session_version": newVer,
		})
	}
}

func handleAdminUserKick(d *common.Deps) http.HandlerFunc {
	return coreHandleAdminUserKick(d, coreNewUserStore(d), coreNewAuditStore(d))
}

func coreHandleAdminUserKick(d *common.Deps, store coreUserStore, audit coreAuditStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID := coreStr(chi.URLParam(r, "id"))
		if userID == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少目标用户 ID")
			return
		}
		if store == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		newVer, err := store.KickUser(r.Context(), userID)
		if err != nil {
			if errors.Is(err, errCoreUserNotFound) {
				common.Error(w, http.StatusNotFound, common.CodeNotFound, err.Error())
				return
			}
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		if d != nil && d.Sessions != nil {
			_ = d.Sessions.BumpSessionVersion(r.Context(), userID, newVer)
		}
		coreRecordAuditWithStore(r.Context(), audit, r, "user.kick", "user", userID,
			"管理员强制用户全端下线",
			map[string]any{"user_id": userID, "session_version": newVer},
		)
		common.OK(w, map[string]any{
			"kicked":          true,
			"user_id":         userID,
			"session_version": newVer,
		})
	}
}
