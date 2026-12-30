package handlers_admin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	errCoreRoleNotFound        = errors.New("目标角色不存在")
	errCoreRoleConflict        = errors.New("该角色编码已存在")
	errCoreInvalidPermCode     = errors.New("包含未定义的权限编码")
	errCoreSystemRoleImmutable = errors.New("系统内置角色禁止删除")
	errCoreSuperAdminProtected = errors.New("内置超级管理员禁止停用且不可移除 admin:access 或 admin:roles:manage 权限")
	errCoreCreatorProtected    = errors.New("内置创作者角色为新用户默认角色，禁止停用")
	errCoreRoleHasUsers        = errors.New("该角色仍有关联用户，请先解绑用户后再删除")
)

var coreRoleCodeRe = regexp.MustCompile(`^[a-z][a-z0-9_-]{1,63}$`)

type coreRoleItem struct {
	ID              string    `json:"id"`
	Code            string    `json:"code"`
	Name            string    `json:"name"`
	Description     string    `json:"description"`
	IsSystem        bool      `json:"is_system"`
	Status          string    `json:"status"`
	Permissions     []string  `json:"permissions"`
	PermissionCount int       `json:"permission_count"`
	UserCount       int64     `json:"user_count"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type coreCreateRoleInput struct {
	Code        string
	Name        string
	Description string
	Status      string
	Permissions []string
}

type coreUpdateRoleInput struct {
	Name        *string
	Description *string
	Status      *string
	Permissions *[]string
}

type coreRoleStore interface {
	ListPermissions(ctx context.Context) ([]security.PermissionDef, error)
	ListRoles(ctx context.Context) ([]coreRoleItem, error)
	CreateRole(ctx context.Context, in coreCreateRoleInput) (*coreRoleItem, error)
	UpdateRole(ctx context.Context, roleID string, in coreUpdateRoleInput) (*coreRoleItem, error)
	DeleteRole(ctx context.Context, roleID string) (string, error)
}

type corePgRoleStore struct {
	pool *pgxpool.Pool
}

func coreNewRoleStore(d *common.Deps) coreRoleStore {
	if d == nil || d.DB == nil || d.DB.Pool == nil {
		return nil
	}
	return &corePgRoleStore{pool: d.DB.Pool}
}

func (s *corePgRoleStore) ListPermissions(ctx context.Context) ([]security.PermissionDef, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT code, module, name, description, kind, sort_order
		FROM permissions
		ORDER BY sort_order ASC, code ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("查询权限字典失败: %w", err)
	}
	defer rows.Close()

	items := make([]security.PermissionDef, 0, 24)
	for rows.Next() {
		var p security.PermissionDef
		if err := rows.Scan(&p.Code, &p.Module, &p.Name, &p.Description, &p.Kind, &p.SortOrder); err != nil {
			return nil, fmt.Errorf("读取权限字典失败: %w", err)
		}
		items = append(items, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return security.BuiltinPermissions(), nil
	}
	return items, nil
}

func (s *corePgRoleStore) ListRoles(ctx context.Context) ([]coreRoleItem, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT r.id, r.code, r.name, r.description, r.is_system, r.status,
		       r.created_at, r.updated_at,
		       COALESCE((SELECT COUNT(*) FROM user_roles ur WHERE ur.role_id = r.id), 0) AS user_count
		FROM roles r
		ORDER BY r.is_system DESC, r.created_at ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("查询角色列表失败: %w", err)
	}
	defer rows.Close()

	items := make([]coreRoleItem, 0, 8)
	idxMap := make(map[string]int, 8)
	for rows.Next() {
		var it coreRoleItem
		if err := rows.Scan(
			&it.ID, &it.Code, &it.Name, &it.Description, &it.IsSystem, &it.Status,
			&it.CreatedAt, &it.UpdatedAt, &it.UserCount,
		); err != nil {
			return nil, fmt.Errorf("读取角色记录失败: %w", err)
		}
		it.Permissions = []string{}
		idxMap[it.ID] = len(items)
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	pRows, err := s.pool.Query(ctx, `SELECT role_id, permission_code FROM role_permissions ORDER BY permission_code ASC`)
	if err != nil {
		return nil, fmt.Errorf("查询角色权限映射失败: %w", err)
	}
	defer pRows.Close()
	for pRows.Next() {
		var rid, code string
		if err := pRows.Scan(&rid, &code); err != nil {
			return nil, err
		}
		if idx, ok := idxMap[rid]; ok {
			items[idx].Permissions = append(items[idx].Permissions, code)
			items[idx].PermissionCount = len(items[idx].Permissions)
		}
	}
	return items, pRows.Err()
}

func (s *corePgRoleStore) getRoleByID(ctx context.Context, roleID string) (*coreRoleItem, error) {
	items, err := s.ListRoles(ctx)
	if err != nil {
		return nil, err
	}
	for i := range items {
		if items[i].ID == roleID {
			cp := items[i]
			return &cp, nil
		}
	}
	return nil, errCoreRoleNotFound
}

func (s *corePgRoleStore) validatePermsTx(ctx context.Context, tx pgx.Tx, perms []string) ([]string, error) {
	clean := coreUniqueStrings(perms)
	if len(clean) == 0 {
		return clean, nil
	}
	rows, err := tx.Query(ctx, `SELECT code FROM permissions WHERE code = ANY($1)`, clean)
	if err != nil {
		return nil, fmt.Errorf("校验权限编码失败: %w", err)
	}
	defer rows.Close()
	validSet := make(map[string]bool, len(clean))
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return nil, err
		}
		validSet[c] = true
	}
	for _, p := range clean {
		if !validSet[p] {
			return nil, errCoreInvalidPermCode
		}
	}
	return clean, rows.Err()
}

func (s *corePgRoleStore) CreateRole(ctx context.Context, in coreCreateRoleInput) (*coreRoleItem, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("开启创建角色事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	perms, err := s.validatePermsTx(ctx, tx, in.Permissions)
	if err != nil {
		return nil, err
	}
	rid := coreNewID("role")
	if _, err := tx.Exec(ctx, `
		INSERT INTO roles(id, code, name, description, is_system, status)
		VALUES($1, $2, $3, $4, FALSE, $5)
	`, rid, in.Code, in.Name, in.Description, in.Status); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, errCoreRoleConflict
		}
		return nil, fmt.Errorf("创建角色失败: %w", err)
	}
	for _, code := range perms {
		if _, err := tx.Exec(ctx, `
			INSERT INTO role_permissions(role_id, permission_code) VALUES($1, $2) ON CONFLICT DO NOTHING
		`, rid, code); err != nil {
			return nil, fmt.Errorf("写入角色权限失败: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("提交创建角色事务失败: %w", err)
	}
	return s.getRoleByID(ctx, rid)
}

func coreCheckSuperAdminGuard(code string, nextStatus string, perms *[]string) error {
	if code == "creator" {
		if nextStatus != "active" {
			return errCoreCreatorProtected
		}
		return nil
	}
	if code != "super_admin" {
		return nil
	}
	if nextStatus != "active" {
		return errCoreSuperAdminProtected
	}
	if perms != nil {
		hasAccess, hasRolesManage := false, false
		for _, p := range *perms {
			if p == "admin:access" {
				hasAccess = true
			}
			if p == "admin:roles:manage" {
				hasRolesManage = true
			}
		}
		if !hasAccess || !hasRolesManage {
			return errCoreSuperAdminProtected
		}
	}
	return nil
}

func (s *corePgRoleStore) UpdateRole(ctx context.Context, roleID string, in coreUpdateRoleInput) (*coreRoleItem, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("开启更新角色事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var code, name, desc, status string
	var isSys bool
	if err := tx.QueryRow(ctx, `
		SELECT code, name, description, is_system, status FROM roles WHERE id=$1 FOR UPDATE
	`, roleID).Scan(&code, &name, &desc, &isSys, &status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errCoreRoleNotFound
		}
		return nil, err
	}

	nextStatus := status
	if in.Status != nil {
		nextStatus = strings.ToLower(coreStr(*in.Status))
	}
	if err := coreCheckSuperAdminGuard(code, nextStatus, in.Permissions); err != nil {
		return nil, err
	}
	if in.Name != nil {
		name = coreStr(*in.Name)
	}
	if in.Description != nil {
		desc = coreStr(*in.Description)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE roles SET name=$2, description=$3, status=$4, updated_at=NOW() WHERE id=$1
	`, roleID, name, desc, nextStatus); err != nil {
		return nil, fmt.Errorf("更新角色基本信息失败: %w", err)
	}
	if in.Permissions != nil {
		cleanPerms, err := s.validatePermsTx(ctx, tx, *in.Permissions)
		if err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM role_permissions WHERE role_id=$1`, roleID); err != nil {
			return nil, err
		}
		for _, p := range cleanPerms {
			if _, err := tx.Exec(ctx, `
				INSERT INTO role_permissions(role_id, permission_code) VALUES($1, $2) ON CONFLICT DO NOTHING
			`, roleID, p); err != nil {
				return nil, err
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("提交更新角色事务失败: %w", err)
	}
	return s.getRoleByID(ctx, roleID)
}

func (s *corePgRoleStore) DeleteRole(ctx context.Context, roleID string) (string, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("开启删除角色事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var code string
	var isSys bool
	if err := tx.QueryRow(ctx, `SELECT code, is_system FROM roles WHERE id=$1 FOR UPDATE`, roleID).Scan(&code, &isSys); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", errCoreRoleNotFound
		}
		return "", err
	}
	if isSys {
		return "", errCoreSystemRoleImmutable
	}
	var userCnt int64
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM user_roles WHERE role_id=$1`, roleID).Scan(&userCnt); err != nil {
		return "", err
	}
	if userCnt > 0 {
		return "", errCoreRoleHasUsers
	}
	if _, err := tx.Exec(ctx, `DELETE FROM roles WHERE id=$1`, roleID); err != nil {
		return "", fmt.Errorf("删除角色失败: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("提交删除角色事务失败: %w", err)
	}
	return code, nil
}

func handleAdminPermissionsList(d *common.Deps) http.HandlerFunc {
	return coreHandleAdminPermissionsList(coreNewRoleStore(d))
}

func coreHandleAdminPermissionsList(store coreRoleStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if store == nil {
			items := security.BuiltinPermissions()
			common.OK(w, map[string]any{"items": items, "total": len(items)})
			return
		}
		items, err := store.ListPermissions(r.Context())
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		common.OK(w, map[string]any{"items": items, "total": len(items)})
	}
}

func handleAdminRolesList(d *common.Deps) http.HandlerFunc {
	return coreHandleAdminRolesList(coreNewRoleStore(d))
}

func coreHandleAdminRolesList(store coreRoleStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if store == nil {
			common.OK(w, map[string]any{"items": []coreRoleItem{}, "total": 0})
			return
		}
		items, err := store.ListRoles(r.Context())
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		common.OK(w, map[string]any{"items": items, "total": len(items)})
	}
}

func handleAdminRoleCreate(d *common.Deps) http.HandlerFunc {
	return coreHandleAdminRoleCreate(d, coreNewRoleStore(d), coreNewAuditStore(d))
}

func coreHandleAdminRoleCreate(d *common.Deps, store coreRoleStore, audit coreAuditStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Code        string   `json:"code"`
			Name        string   `json:"name"`
			Description string   `json:"description"`
			Status      string   `json:"status"`
			Permissions []string `json:"permissions"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		code := strings.ToLower(coreStr(req.Code))
		if !coreRoleCodeRe.MatchString(code) {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "角色编码须以小写字母开头，仅含小写字母/数字/下划线/短横线，长度 2-64")
			return
		}
		name := coreStr(req.Name)
		if name == "" || utf8.RuneCountInString(name) > 120 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "角色名称不能为空且不能超过 120 个字符")
			return
		}
		status := strings.ToLower(coreStr(req.Status))
		if status == "" {
			status = "active"
		}
		if !coreValidUserStatus(status) {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "角色状态仅支持 active 或 disabled")
			return
		}
		if store == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		created, err := store.CreateRole(r.Context(), coreCreateRoleInput{
			Code:        code,
			Name:        name,
			Description: coreStr(req.Description),
			Status:      status,
			Permissions: req.Permissions,
		})
		if err != nil {
			switch {
			case errors.Is(err, errCoreRoleConflict):
				common.Error(w, http.StatusConflict, common.CodeConflict, err.Error())
			case errors.Is(err, errCoreInvalidPermCode):
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			default:
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			}
			return
		}
		if d != nil && d.RBAC != nil {
			d.RBAC.InvalidateAll(r.Context())
		}
		coreRecordAuditWithStore(r.Context(), audit, r, "role.create", "role", created.ID,
			"创建自定义角色: "+created.Code,
			map[string]any{"code": created.Code, "name": created.Name, "permissions": created.Permissions},
		)
		common.OK(w, created)
	}
}

func handleAdminRoleUpdate(d *common.Deps) http.HandlerFunc {
	return coreHandleAdminRoleUpdate(d, coreNewRoleStore(d), coreNewAuditStore(d))
}

func coreHandleAdminRoleUpdate(d *common.Deps, store coreRoleStore, audit coreAuditStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		roleID := coreStr(chi.URLParam(r, "id"))
		if roleID == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少目标角色 ID")
			return
		}
		var req struct {
			Name        *string   `json:"name"`
			Description *string   `json:"description"`
			Status      *string   `json:"status"`
			Permissions *[]string `json:"permissions"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		if req.Name != nil {
			n := coreStr(*req.Name)
			if n == "" || utf8.RuneCountInString(n) > 120 {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "角色名称不能为空且不能超过 120 个字符")
				return
			}
		}
		if req.Status != nil && !coreValidUserStatus(*req.Status) {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "角色状态仅支持 active 或 disabled")
			return
		}
		if store == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		updated, err := store.UpdateRole(r.Context(), roleID, coreUpdateRoleInput{
			Name:        req.Name,
			Description: req.Description,
			Status:      req.Status,
			Permissions: req.Permissions,
		})
		if err != nil {
			switch {
			case errors.Is(err, errCoreRoleNotFound):
				common.Error(w, http.StatusNotFound, common.CodeNotFound, err.Error())
			case errors.Is(err, errCoreSuperAdminProtected), errors.Is(err, errCoreCreatorProtected), errors.Is(err, errCoreInvalidPermCode):
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			default:
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			}
			return
		}
		if d != nil && d.RBAC != nil {
			d.RBAC.InvalidateAll(r.Context())
		}
		coreRecordAuditWithStore(r.Context(), audit, r, "role.update", "role", roleID,
			"更新角色与权限配置: "+updated.Code,
			map[string]any{"code": updated.Code, "status": updated.Status, "permission_count": updated.PermissionCount},
		)
		common.OK(w, updated)
	}
}

func handleAdminRoleDelete(d *common.Deps) http.HandlerFunc {
	return coreHandleAdminRoleDelete(d, coreNewRoleStore(d), coreNewAuditStore(d))
}

func coreHandleAdminRoleDelete(d *common.Deps, store coreRoleStore, audit coreAuditStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		roleID := coreStr(chi.URLParam(r, "id"))
		if roleID == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少目标角色 ID")
			return
		}
		if store == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		code, err := store.DeleteRole(r.Context(), roleID)
		if err != nil {
			switch {
			case errors.Is(err, errCoreRoleNotFound):
				common.Error(w, http.StatusNotFound, common.CodeNotFound, err.Error())
			case errors.Is(err, errCoreSystemRoleImmutable):
				common.Error(w, http.StatusForbidden, common.CodeForbidden, err.Error())
			case errors.Is(err, errCoreRoleHasUsers):
				common.Error(w, http.StatusConflict, common.CodeConflict, err.Error())
			default:
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			}
			return
		}
		if d != nil && d.RBAC != nil {
			d.RBAC.InvalidateAll(r.Context())
		}
		coreRecordAuditWithStore(r.Context(), audit, r, "role.delete", "role", roleID,
			"删除自定义角色: "+code,
			map[string]any{"role_id": roleID, "code": code},
		)
		common.OK(w, map[string]any{"deleted": true, "id": roleID})
	}
}
