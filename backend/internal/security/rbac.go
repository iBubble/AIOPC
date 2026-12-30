package security

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

const (
	rbacMemTTL      = 15 * time.Second
	rbacRedisTTL    = 60 * time.Second
	rbacEpochKey    = "opc:rbac:epoch"
	rbacUserKeyPref = "opc:rbac:u:"
)

type rbacStore interface {
	LoadUserRBAC(ctx context.Context, userID string) (hasUserRoles bool, roles []RoleInfo, perms []string, err error)
}

type pgRBACStore struct {
	pool *pgxpool.Pool
}

func (p *pgRBACStore) LoadUserRBAC(ctx context.Context, userID string) (bool, []RoleInfo, []string, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT r.id, r.code, r.name, r.status
		FROM user_roles ur
		JOIN roles r ON r.id = ur.role_id
		WHERE ur.user_id = $1
		ORDER BY r.created_at ASC
	`, userID)
	if err != nil {
		return false, nil, nil, err
	}
	defer rows.Close()

	totalRows := 0
	roles := make([]RoleInfo, 0)
	for rows.Next() {
		var id, code, name, status string
		if err := rows.Scan(&id, &code, &name, &status); err != nil {
			return false, nil, nil, err
		}
		totalRows++
		if strings.EqualFold(status, "active") {
			roles = append(roles, RoleInfo{ID: id, Code: code, Name: name})
		}
	}
	if err := rows.Err(); err != nil {
		return false, nil, nil, err
	}
	if totalRows == 0 {
		return false, []RoleInfo{}, []string{}, nil
	}
	if len(roles) == 0 {
		return true, []RoleInfo{}, []string{}, nil
	}

	pRows, err := p.pool.Query(ctx, `
		SELECT DISTINCT rp.permission_code
		FROM role_permissions rp
		JOIN user_roles ur ON ur.role_id = rp.role_id
		JOIN roles r ON r.id = ur.role_id
		WHERE ur.user_id = $1 AND r.status = 'active'
		ORDER BY rp.permission_code ASC
	`, userID)
	if err != nil {
		return true, nil, nil, err
	}
	defer pRows.Close()

	perms := make([]string, 0)
	for pRows.Next() {
		var code string
		if err := pRows.Scan(&code); err != nil {
			return true, nil, nil, err
		}
		perms = append(perms, code)
	}
	if err := pRows.Err(); err != nil {
		return true, nil, nil, err
	}
	return true, roles, perms, nil
}

type rbacCacheEntry struct {
	roles     []RoleInfo
	perms     []string
	expiresAt time.Time
}

type rbacRedisPayload struct {
	Roles []RoleInfo `json:"roles"`
	Perms []string   `json:"perms"`
}

// RBACService 管理用户角色与细粒度权限查询，支持无数据库单测降级及 Redis + 内存短缓存。
type RBACService struct {
	store rbacStore
	rdb   *redis.Client
	ttl   time.Duration
	mu    sync.RWMutex
	cache map[string]rbacCacheEntry
}

// NewRBACService 初始化 RBAC 权限服务；pool 与 rdb 均允许为 nil（单测或内存降级模式）。
func NewRBACService(pool *pgxpool.Pool, rdb *redis.Client) *RBACService {
	var store rbacStore
	if pool != nil {
		store = &pgRBACStore{pool: pool}
	}
	return newRBACServiceWithStore(store, rdb)
}

func newRBACServiceWithStore(store rbacStore, rdb *redis.Client) *RBACService {
	return &RBACService{
		store: store,
		rdb:   rdb,
		ttl:   rbacMemTTL,
		cache: make(map[string]rbacCacheEntry),
	}
}

func fallbackRBAC(fallbackRole string) ([]RoleInfo, []string) {
	if strings.EqualFold(strings.TrimSpace(fallbackRole), "admin") {
		return []RoleInfo{{ID: "role_super_admin", Code: "super_admin", Name: "超级管理员"}}, BuiltinPermissionCodes()
	}
	return []RoleInfo{{ID: "role_creator", Code: "creator", Name: "创作者"}}, DefaultCreatorFrontMenuPermissions()
}

func cloneRBAC(roles []RoleInfo, perms []string) ([]RoleInfo, []string) {
	rOut := make([]RoleInfo, len(roles))
	copy(rOut, roles)
	pOut := make([]string, len(perms))
	copy(pOut, perms)
	return rOut, pOut
}

func (s *RBACService) currentEpoch(ctx context.Context) string {
	if s.rdb == nil {
		return "0"
	}
	if v, err := s.rdb.Get(ctx, rbacEpochKey).Result(); err == nil && v != "" {
		return v
	}
	return "0"
}

// GetUserRolesAndPermissions 获取用户激活角色及合并权限码；无 user_roles 行且 fallbackRole=="admin" 时向下兼容全量权限。
func (s *RBACService) GetUserRolesAndPermissions(ctx context.Context, userID, fallbackRole string) ([]RoleInfo, []string, error) {
	fallback := strings.ToLower(strings.TrimSpace(fallbackRole))
	if s == nil || s.store == nil || strings.TrimSpace(userID) == "" {
		r, p := fallbackRBAC(fallback)
		return r, p, nil
	}

	memKey := userID + "|" + fallback
	now := time.Now()
	s.mu.RLock()
	if ent, ok := s.cache[memKey]; ok && now.Before(ent.expiresAt) {
		s.mu.RUnlock()
		r, p := cloneRBAC(ent.roles, ent.perms)
		return r, p, nil
	}
	s.mu.RUnlock()

	epoch := s.currentEpoch(ctx)
	redisKey := fmt.Sprintf("%s%s:%s:%s", rbacUserKeyPref, epoch, userID, fallback)
	if s.rdb != nil {
		if raw, err := s.rdb.Get(ctx, redisKey).Bytes(); err == nil && len(raw) > 0 {
			var decoded rbacRedisPayload
			if json.Unmarshal(raw, &decoded) == nil {
				s.storeMemCache(memKey, decoded.Roles, decoded.Perms)
				r, p := cloneRBAC(decoded.Roles, decoded.Perms)
				return r, p, nil
			}
		}
	}

	hasRows, roles, perms, err := s.store.LoadUserRBAC(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	if !hasRows {
		roles, perms = fallbackRBAC(fallback)
	}
	s.storeMemCache(memKey, roles, perms)
	if s.rdb != nil {
		if raw, mErr := json.Marshal(rbacRedisPayload{Roles: roles, Perms: perms}); mErr == nil {
			_ = s.rdb.Set(ctx, redisKey, raw, rbacRedisTTL).Err()
		}
	}
	r, p := cloneRBAC(roles, perms)
	return r, p, nil
}

func (s *RBACService) storeMemCache(key string, roles []RoleInfo, perms []string) {
	r, p := cloneRBAC(roles, perms)
	s.mu.Lock()
	s.cache[key] = rbacCacheEntry{roles: r, perms: p, expiresAt: time.Now().Add(s.ttl)}
	s.mu.Unlock()
}

// HasAllPermissions 判断指定用户是否同时具备全部目标权限码；未传权限码时校验管理后台入口权限。
func (s *RBACService) HasAllPermissions(ctx context.Context, userID, fallbackRole string, permCodes ...string) (bool, error) {
	_, perms, err := s.GetUserRolesAndPermissions(ctx, userID, fallbackRole)
	if err != nil {
		return false, err
	}
	if len(permCodes) == 0 {
		return HasAdminAccess(perms), nil
	}
	permSet := make(map[string]struct{}, len(perms))
	for _, p := range perms {
		permSet[p] = struct{}{}
	}
	for _, need := range permCodes {
		if _, ok := permSet[need]; !ok {
			return false, nil
		}
	}
	return true, nil
}

// HasPermission 判断指定用户是否具备目标权限码。
func (s *RBACService) HasPermission(ctx context.Context, userID, fallbackRole, permCode string) (bool, error) {
	return s.HasAllPermissions(ctx, userID, fallbackRole, permCode)
}

// HasAnyPermission 判断指定用户是否具备任意一个目标权限码。
func (s *RBACService) HasAnyPermission(ctx context.Context, userID, fallbackRole string, permCodes ...string) (bool, error) {
	_, perms, err := s.GetUserRolesAndPermissions(ctx, userID, fallbackRole)
	if err != nil {
		return false, err
	}
	if len(permCodes) == 0 {
		return true, nil
	}
	permSet := make(map[string]struct{}, len(perms))
	for _, p := range perms {
		permSet[p] = struct{}{}
	}
	for _, need := range permCodes {
		if _, ok := permSet[need]; ok {
			return true, nil
		}
	}
	return false, nil
}

// CanAccessAdmin 判断指定用户是否允许进入管理后台。
func (s *RBACService) CanAccessAdmin(ctx context.Context, userID, fallbackRole string) (bool, error) {
	_, perms, err := s.GetUserRolesAndPermissions(ctx, userID, fallbackRole)
	if err != nil {
		return false, err
	}
	return HasAdminAccess(perms), nil
}

// InvalidateUser 清除指定用户的权限内存及 Redis 缓存。
func (s *RBACService) InvalidateUser(ctx context.Context, userID string) {
	if s == nil || strings.TrimSpace(userID) == "" {
		return
	}
	prefix := userID + "|"
	s.mu.Lock()
	for k := range s.cache {
		if strings.HasPrefix(k, prefix) {
			delete(s.cache, k)
		}
	}
	s.mu.Unlock()
	if s.rdb != nil {
		epoch := s.currentEpoch(ctx)
		_ = s.rdb.Del(ctx,
			fmt.Sprintf("%s%s:%s:admin", rbacUserKeyPref, epoch, userID),
			fmt.Sprintf("%s%s:%s:creator", rbacUserKeyPref, epoch, userID),
			fmt.Sprintf("%s%s:%s:", rbacUserKeyPref, epoch, userID),
		).Err()
	}
}

// InvalidateAll 清空全量 RBAC 缓存（角色权限变更后调用）。
func (s *RBACService) InvalidateAll(ctx context.Context) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.cache = make(map[string]rbacCacheEntry)
	s.mu.Unlock()
	if s.rdb != nil {
		_ = s.rdb.Incr(ctx, rbacEpochKey).Err()
	}
}
