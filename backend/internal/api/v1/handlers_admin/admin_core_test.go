package handlers_admin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/config"
	"github.com/ai-opc/opc-server/internal/points"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/go-chi/chi/v5"
)

type coreMemUserRecord struct {
	item           coreAdminUserItem
	passwordHash   string
	sessionVersion int
	revokedCount   int
}

type coreMemTestBackend struct {
	mu             sync.Mutex
	users          map[string]*coreMemUserRecord
	userRoles      map[string]map[string]bool
	roles          map[string]*coreRoleItem
	rolePerms      map[string]map[string]bool
	totalUsed      map[string]int64
	ledgers        []corePointsLedgerItem
	pricing        map[string]*corePointsPricingRule
	billingEnabled bool
	cards          map[string]*coreActivationCardItem
	settings       map[string]json.RawMessage
	audits         []coreAuditLogItem
}

func coreNewMemTestBackend() *coreMemTestBackend {
	now := time.Now()
	b := &coreMemTestBackend{
		users:     map[string]*coreMemUserRecord{},
		userRoles: map[string]map[string]bool{},
		roles:     map[string]*coreRoleItem{},
		rolePerms: map[string]map[string]bool{},
		totalUsed: map[string]int64{},
		pricing:   map[string]*corePointsPricingRule{},
		cards:     map[string]*coreActivationCardItem{},
		settings:  map[string]json.RawMessage{},
	}
	b.roles["role_super_admin"] = &coreRoleItem{
		ID: "role_super_admin", Code: "super_admin", Name: "超级管理员",
		IsSystem: true, Status: "active", Permissions: security.BuiltinPermissionCodes(),
		PermissionCount: len(security.BuiltinPermissionCodes()), CreatedAt: now, UpdatedAt: now,
	}
	b.roles["role_creator"] = &coreRoleItem{
		ID: "role_creator", Code: "creator", Name: "创作者",
		IsSystem: true, Status: "active", Permissions: []string{},
		CreatedAt: now, UpdatedAt: now,
	}
	for _, r := range b.roles {
		pm := map[string]bool{}
		for _, c := range r.Permissions {
			pm[c] = true
		}
		b.rolePerms[r.ID] = pm
	}
	b.users["usr_adm_1"] = &coreMemUserRecord{
		item: coreAdminUserItem{
			ID: "usr_adm_1", Username: "admin", Nickname: "总控管理员", Role: "admin",
			Status: "active", WorkspaceID: "ws_adm_1", Tier: "enterprise", PlanName: "enterprise",
			PointsBalance: 1000, Credits: 1000, StorageQuotaBytes: 100 * 1024 * 1024 * 1024,
			CreatedAt: now, UpdatedAt: now,
		},
		sessionVersion: 1,
	}
	b.userRoles["usr_adm_1"] = map[string]bool{"role_super_admin": true}
	b.users["usr_crt_1"] = &coreMemUserRecord{
		item: coreAdminUserItem{
			ID: "usr_crt_1", Username: "creator1", Nickname: "创作者一号", Role: "creator",
			Status: "active", WorkspaceID: "ws_crt_1", Tier: "free", PlanName: "free",
			PointsBalance: 500, Credits: 500, StorageQuotaBytes: 100 * 1024 * 1024 * 1024,
			CreatedAt: now, UpdatedAt: now,
		},
		sessionVersion: 1,
	}
	b.userRoles["usr_crt_1"] = map[string]bool{"role_creator": true}
	b.pricing["image"] = &corePointsPricingRule{
		ModuleKey: "image", DisplayName: "智能图片生成", Category: "visual",
		CostPoints: 10, UnitDesc: "次", Enabled: true, UpdatedAt: now,
	}
	return b
}

func (b *coreMemTestBackend) InsertAudit(_ context.Context, item coreAuditLogItem) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.audits = append([]coreAuditLogItem{item}, b.audits...)
	return nil
}

func (b *coreMemTestBackend) ListAudits(_ context.Context, q coreAuditQuery) ([]coreAuditLogItem, int64, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	matched := make([]coreAuditLogItem, 0, len(b.audits))
	kw := strings.ToLower(q.Keyword)
	for _, a := range b.audits {
		if q.Action != "" && a.Action != q.Action {
			continue
		}
		if q.ResourceType != "" && a.ResourceType != q.ResourceType {
			continue
		}
		if q.OperatorUserID != "" && a.OperatorUserID != q.OperatorUserID {
			continue
		}
		if kw != "" && !strings.Contains(strings.ToLower(a.OperatorUsername+a.Action+a.ResourceID+a.Summary), kw) {
			continue
		}
		matched = append(matched, a)
	}
	total := int64(len(matched))
	start := q.Offset
	if start > len(matched) {
		start = len(matched)
	}
	end := start + q.PageSize
	if end > len(matched) {
		end = len(matched)
	}
	return matched[start:end], total, nil
}

func (b *coreMemTestBackend) LoadOverviewMetrics(_ context.Context) (*coreOverviewData, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := coreDefaultOverviewData()
	out.PointsBillingEnabled = b.billingEnabled
	for _, u := range b.users {
		out.UsersTotal++
		if u.item.Status == "active" {
			out.UsersActive++
		}
		out.PointsTotalBalance += u.item.PointsBalance
	}
	if len(b.audits) > 10 {
		out.RecentAudits = append([]coreAuditLogItem{}, b.audits[:10]...)
	} else {
		out.RecentAudits = append([]coreAuditLogItem{}, b.audits...)
	}
	return &out, nil
}

func (b *coreMemTestBackend) userSnapshotLocked(uid string) coreAdminUserItem {
	rec := b.users[uid]
	it := rec.item
	it.PlanName = it.Tier
	it.Credits = it.PointsBalance
	roles := make([]security.RoleInfo, 0)
	for rid := range b.userRoles[uid] {
		if r, ok := b.roles[rid]; ok {
			roles = append(roles, security.RoleInfo{ID: r.ID, Code: r.Code, Name: r.Name})
		}
	}
	sort.Slice(roles, func(i, j int) bool { return roles[i].ID < roles[j].ID })
	it.Roles = roles
	return it
}

func (b *coreMemTestBackend) ListUsers(_ context.Context, q coreUserListQuery) ([]coreAdminUserItem, int64, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	kw := strings.ToLower(q.Keyword)
	matched := make([]coreAdminUserItem, 0, len(b.users))
	for uid := range b.users {
		it := b.userSnapshotLocked(uid)
		if q.Status != "" && it.Status != q.Status {
			continue
		}
		if kw != "" && !strings.Contains(strings.ToLower(it.Username+it.Nickname+it.Email), kw) {
			continue
		}
		if q.RoleCode != "" {
			hasRole := false
			for _, r := range it.Roles {
				if r.Code == q.RoleCode {
					hasRole = true
					break
				}
			}
			if !hasRole {
				continue
			}
		}
		matched = append(matched, it)
	}
	sort.Slice(matched, func(i, j int) bool { return matched[i].ID < matched[j].ID })
	total := int64(len(matched))
	start := q.Offset
	if start > len(matched) {
		start = len(matched)
	}
	end := start + q.PageSize
	if end > len(matched) {
		end = len(matched)
	}
	return matched[start:end], total, nil
}

func (b *coreMemTestBackend) roleHasAdminPermLocked(roleID string) bool {
	for perm := range b.rolePerms[roleID] {
		if perm == "admin:access" || strings.HasPrefix(perm, "admin:") {
			return true
		}
	}
	return false
}

func (b *coreMemTestBackend) resolveRolesLocked(roleIDs, roleCodes []string, defCreator bool) ([]string, bool, error) {
	var out []string
	hasAdm := false
	for _, id := range coreUniqueStrings(roleIDs) {
		r, ok := b.roles[id]
		if !ok {
			return nil, false, errCoreInvalidRoleRef
		}
		out = append(out, r.ID)
		if r.Code == "super_admin" || b.roleHasAdminPermLocked(r.ID) {
			hasAdm = true
		}
	}
	if len(out) == 0 && len(roleCodes) > 0 {
		for _, code := range coreUniqueStrings(roleCodes) {
			var found *coreRoleItem
			for _, r := range b.roles {
				if r.Code == code {
					found = r
					break
				}
			}
			if found == nil {
				return nil, false, errCoreInvalidRoleRef
			}
			out = append(out, found.ID)
			if found.Code == "super_admin" || b.roleHasAdminPermLocked(found.ID) {
				hasAdm = true
			}
		}
	}
	if len(out) == 0 && defCreator {
		out = append(out, "role_creator")
	}
	return coreUniqueStrings(out), hasAdm, nil
}

func (b *coreMemTestBackend) CreateUser(_ context.Context, in coreCreateUserInput) (*coreAdminUserItem, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, u := range b.users {
		if u.item.Username == in.Username {
			return nil, errCoreUserConflict
		}
		if in.Phone != "" && u.item.Phone == in.Phone {
			return nil, errCorePhoneConflict
		}
	}
	rIDs, hasAdm, err := b.resolveRolesLocked(in.RoleIDs, in.RoleCodes, true)
	if err != nil {
		return nil, err
	}
	uid := coreNewID("usr")
	wid := coreNewID("ws")
	now := time.Now()
	roleStr := "creator"
	if hasAdm {
		roleStr = "admin"
	}
	b.users[uid] = &coreMemUserRecord{
		item: coreAdminUserItem{
			ID: uid, Username: in.Username, Nickname: in.Nickname, Email: in.Email, Phone: in.Phone,
			Role: roleStr, Status: in.Status, WorkspaceID: wid, Tier: in.Tier,
			PointsBalance: in.InitialPoints, StorageQuotaBytes: in.StorageQuotaBytes,
			CreatedAt: now, UpdatedAt: now,
		},
		passwordHash:   in.PasswordHash,
		sessionVersion: 1,
	}
	b.userRoles[uid] = map[string]bool{}
	for _, rid := range rIDs {
		b.userRoles[uid][rid] = true
	}
	if in.InitialPoints > 0 {
		b.ledgers = append([]corePointsLedgerItem{{
			ID: coreNewID("pl"), UserID: uid, Username: in.Username, WorkspaceID: wid,
			ChangeType: "admin_adjust", Delta: in.InitialPoints, BalanceAfter: in.InitialPoints,
			RefType: "user_create", RefID: uid, Reason: "管理员新建用户初始积分",
			OperatorUserID: in.OperatorUserID, CreatedAt: now,
		}}, b.ledgers...)
	}
	snap := b.userSnapshotLocked(uid)
	return &snap, nil
}

func (b *coreMemTestBackend) isActiveSuperAdminLocked(uid string) bool {
	rec, ok := b.users[uid]
	if !ok || rec.item.Status != "active" {
		return false
	}
	for rid := range b.userRoles[uid] {
		if r, ok := b.roles[rid]; ok && r.Code == "super_admin" && r.Status == "active" {
			return true
		}
	}
	return false
}

func (b *coreMemTestBackend) UpdateUser(_ context.Context, userID string, in coreUpdateUserInput) (*coreAdminUserItem, int, bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	rec, ok := b.users[userID]
	if !ok {
		return nil, 0, false, errCoreUserNotFound
	}
	wasSuper := b.isActiveSuperAdminLocked(userID)
	nextStatus := rec.item.Status
	if in.Status != nil {
		nextStatus = strings.ToLower(coreStr(*in.Status))
	}
	var resolvedIDs []string
	var nextAdm bool
	willKeepSuper := wasSuper
	if in.RoleIDs != nil {
		var err error
		resolvedIDs, nextAdm, err = b.resolveRolesLocked(*in.RoleIDs, nil, false)
		if err != nil {
			return nil, 0, false, err
		}
		willKeepSuper = false
		for _, rid := range resolvedIDs {
			if r, ok := b.roles[rid]; ok && r.Code == "super_admin" && r.Status == "active" {
				willKeepSuper = true
			}
		}
	}
	if wasSuper && (nextStatus != "active" || !willKeepSuper) {
		others := 0
		for uid := range b.users {
			if uid != userID && b.isActiveSuperAdminLocked(uid) {
				others++
			}
		}
		if others == 0 {
			return nil, 0, false, errCoreLastSuperAdmin
		}
	}
	if in.Nickname != nil {
		rec.item.Nickname = coreStr(*in.Nickname)
	}
	if in.Email != nil {
		rec.item.Email = coreStr(*in.Email)
	}
	if in.Phone != nil {
		nextPhone := coreStr(*in.Phone)
		if nextPhone != "" {
			for uid, u := range b.users {
				if uid != userID && u.item.Phone == nextPhone {
					return nil, 0, false, errCorePhoneConflict
				}
			}
		}
		rec.item.Phone = nextPhone
	}
	if in.RoleIDs != nil {
		if nextAdm {
			rec.item.Role = "admin"
		} else {
			rec.item.Role = "creator"
		}
		b.userRoles[userID] = map[string]bool{}
		for _, rid := range resolvedIDs {
			b.userRoles[userID][rid] = true
		}
	}
	bumped := false
	if nextStatus == "disabled" && rec.item.Status != "disabled" {
		rec.sessionVersion++
		rec.revokedCount++
		bumped = true
	}
	rec.item.Status = nextStatus
	if in.Tier != nil {
		rec.item.Tier = strings.ToLower(coreStr(*in.Tier))
	}
	if in.StorageQuotaBytes != nil {
		rec.item.StorageQuotaBytes = *in.StorageQuotaBytes
	}
	rec.item.UpdatedAt = time.Now()
	snap := b.userSnapshotLocked(userID)
	return &snap, rec.sessionVersion, bumped, nil
}

func (b *coreMemTestBackend) ResetPassword(_ context.Context, userID, passwordHash string) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	rec, ok := b.users[userID]
	if !ok {
		return 0, errCoreUserNotFound
	}
	rec.passwordHash = passwordHash
	rec.sessionVersion++
	rec.revokedCount++
	return rec.sessionVersion, nil
}

func (b *coreMemTestBackend) KickUser(_ context.Context, userID string) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	rec, ok := b.users[userID]
	if !ok {
		return 0, errCoreUserNotFound
	}
	rec.sessionVersion++
	rec.revokedCount++
	return rec.sessionVersion, nil
}

func (b *coreMemTestBackend) ListPermissions(_ context.Context) ([]security.PermissionDef, error) {
	return security.BuiltinPermissions(), nil
}

func (b *coreMemTestBackend) ListRoles(_ context.Context) ([]coreRoleItem, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]coreRoleItem, 0, len(b.roles))
	for _, r := range b.roles {
		cp := *r
		var uCnt int64
		for _, ur := range b.userRoles {
			if ur[r.ID] {
				uCnt++
			}
		}
		cp.UserCount = uCnt
		cp.PermissionCount = len(cp.Permissions)
		out = append(out, cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (b *coreMemTestBackend) validPermSet() map[string]bool {
	m := map[string]bool{}
	for _, p := range security.BuiltinPermissionCodes() {
		m[p] = true
	}
	return m
}

func (b *coreMemTestBackend) CreateRole(_ context.Context, in coreCreateRoleInput) (*coreRoleItem, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, r := range b.roles {
		if r.Code == in.Code {
			return nil, errCoreRoleConflict
		}
	}
	valid := b.validPermSet()
	clean := coreUniqueStrings(in.Permissions)
	for _, p := range clean {
		if !valid[p] {
			return nil, errCoreInvalidPermCode
		}
	}
	now := time.Now()
	rid := coreNewID("role")
	item := &coreRoleItem{
		ID: rid, Code: in.Code, Name: in.Name, Description: in.Description,
		IsSystem: false, Status: in.Status, Permissions: clean,
		PermissionCount: len(clean), CreatedAt: now, UpdatedAt: now,
	}
	b.roles[rid] = item
	pm := map[string]bool{}
	for _, p := range clean {
		pm[p] = true
	}
	b.rolePerms[rid] = pm
	cp := *item
	return &cp, nil
}

func (b *coreMemTestBackend) UpdateRole(_ context.Context, roleID string, in coreUpdateRoleInput) (*coreRoleItem, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	r, ok := b.roles[roleID]
	if !ok {
		return nil, errCoreRoleNotFound
	}
	nextStatus := r.Status
	if in.Status != nil {
		nextStatus = strings.ToLower(coreStr(*in.Status))
	}
	if err := coreCheckSuperAdminGuard(r.Code, nextStatus, in.Permissions); err != nil {
		return nil, err
	}
	if in.Permissions != nil {
		valid := b.validPermSet()
		clean := coreUniqueStrings(*in.Permissions)
		for _, p := range clean {
			if !valid[p] {
				return nil, errCoreInvalidPermCode
			}
		}
		r.Permissions = clean
		r.PermissionCount = len(clean)
		pm := map[string]bool{}
		for _, p := range clean {
			pm[p] = true
		}
		b.rolePerms[roleID] = pm
	}
	if in.Name != nil {
		r.Name = coreStr(*in.Name)
	}
	if in.Description != nil {
		r.Description = coreStr(*in.Description)
	}
	r.Status = nextStatus
	r.UpdatedAt = time.Now()
	cp := *r
	return &cp, nil
}

func (b *coreMemTestBackend) DeleteRole(_ context.Context, roleID string) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	r, ok := b.roles[roleID]
	if !ok {
		return "", errCoreRoleNotFound
	}
	if r.IsSystem {
		return "", errCoreSystemRoleImmutable
	}
	for _, ur := range b.userRoles {
		if ur[roleID] {
			return "", errCoreRoleHasUsers
		}
	}
	code := r.Code
	delete(b.roles, roleID)
	delete(b.rolePerms, roleID)
	return code, nil
}

func (b *coreMemTestBackend) ListPointsUsers(_ context.Context, _, size, offset int, keyword string) ([]corePointsUserAccount, int64, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	kw := strings.ToLower(keyword)
	out := make([]corePointsUserAccount, 0, len(b.users))
	for _, rec := range b.users {
		if kw != "" && !strings.Contains(strings.ToLower(rec.item.Username+rec.item.Nickname), kw) {
			continue
		}
		out = append(out, corePointsUserAccount{
			UserID: rec.item.ID, Username: rec.item.Username, Nickname: rec.item.Nickname,
			WorkspaceID: rec.item.WorkspaceID, Tier: rec.item.Tier, PointsBalance: rec.item.PointsBalance,
			PointsTotalUsed: b.totalUsed[rec.item.ID], Status: rec.item.Status, UpdatedAt: rec.item.UpdatedAt,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UserID < out[j].UserID })
	total := int64(len(out))
	if offset > len(out) {
		offset = len(out)
	}
	end := offset + size
	if end > len(out) {
		end = len(out)
	}
	return out[offset:end], total, nil
}

func (b *coreMemTestBackend) AdjustUserPoints(_ context.Context, params points.AdjustParams) (int64, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	rec, ok := b.users[params.UserID]
	if !ok {
		return 0, errCoreUserNotFound
	}
	newBal := rec.item.PointsBalance + params.Delta
	if params.Delta < 0 && newBal < 0 && !params.AllowNegative {
		return 0, points.ErrInsufficientPoints
	}
	rec.item.PointsBalance = newBal
	rec.item.Credits = newBal
	b.ledgers = append([]corePointsLedgerItem{{
		ID: coreNewID("pl"), UserID: params.UserID, Username: rec.item.Username,
		WorkspaceID: rec.item.WorkspaceID, ChangeType: params.ChangeType, Delta: params.Delta,
		BalanceAfter: newBal, RefType: params.RefType, RefID: params.RefID,
		Reason: params.Reason, OperatorUserID: params.OperatorUserID, CreatedAt: time.Now(),
	}}, b.ledgers...)
	return newBal, nil
}

func (b *coreMemTestBackend) ListLedger(_ context.Context, _, size, offset int, userID, changeType, keyword string) ([]corePointsLedgerItem, int64, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	kw := strings.ToLower(keyword)
	out := make([]corePointsLedgerItem, 0, len(b.ledgers))
	for _, l := range b.ledgers {
		if userID != "" && l.UserID != userID {
			continue
		}
		if changeType != "" && l.ChangeType != changeType {
			continue
		}
		if kw != "" && !strings.Contains(strings.ToLower(l.Username+l.Reason+l.RefID), kw) {
			continue
		}
		out = append(out, l)
	}
	total := int64(len(out))
	if offset > len(out) {
		offset = len(out)
	}
	end := offset + size
	if end > len(out) {
		end = len(out)
	}
	return out[offset:end], total, nil
}

func (b *coreMemTestBackend) GetPricing(_ context.Context) (bool, []corePointsPricingRule, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]corePointsPricingRule, 0, len(b.pricing))
	for _, r := range b.pricing {
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ModuleKey < out[j].ModuleKey })
	return b.billingEnabled, out, nil
}

func (b *coreMemTestBackend) UpdatePricing(_ context.Context, billingEnabled *bool, rules []corePricingRulePatch) (bool, []corePointsPricingRule, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if billingEnabled != nil {
		b.billingEnabled = *billingEnabled
		raw, _ := json.Marshal(map[string]any{"enabled": *billingEnabled})
		b.settings["points_billing"] = raw
	}
	for _, patch := range rules {
		r, ok := b.pricing[coreStr(patch.ModuleKey)]
		if !ok {
			return false, nil, fmt.Errorf("%w: %s", errCoreRuleNotFound, patch.ModuleKey)
		}
		if patch.CostPoints != nil {
			r.CostPoints = *patch.CostPoints
		}
		if patch.Enabled != nil {
			r.Enabled = *patch.Enabled
		}
		r.UpdatedAt = time.Now()
	}
	out := make([]corePointsPricingRule, 0, len(b.pricing))
	for _, r := range b.pricing {
		out = append(out, *r)
	}
	return b.billingEnabled, out, nil
}

func (b *coreMemTestBackend) ListCards(_ context.Context, _, size, offset int, status, keyword string) ([]coreActivationCardItem, int64, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	kw := strings.ToLower(keyword)
	out := make([]coreActivationCardItem, 0, len(b.cards))
	for _, c := range b.cards {
		if status != "" && c.Status != status {
			continue
		}
		if kw != "" && !strings.Contains(strings.ToLower(c.Code+c.RedeemedByUsername), kw) {
			continue
		}
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	total := int64(len(out))
	if offset > len(out) {
		offset = len(out)
	}
	end := offset + size
	if end > len(out) {
		end = len(out)
	}
	return out[offset:end], total, nil
}

func (b *coreMemTestBackend) CreateCardBatch(_ context.Context, count int, tier string, durationDays int, pointsValue int64, prefix string) ([]coreActivationCardItem, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]coreActivationCardItem, 0, count)
	for i := 0; i < count; i++ {
		code, err := coreGenerateCardCode(prefix)
		if err != nil {
			return nil, err
		}
		cid := coreNewID("act")
		card := &coreActivationCardItem{
			ID: cid, Code: code, Tier: tier, DurationDays: durationDays,
			PointsValue: pointsValue, Status: "unused", CreatedAt: time.Now(),
		}
		b.cards[cid] = card
		out = append(out, *card)
	}
	return out, nil
}

func (b *coreMemTestBackend) RevokeCard(_ context.Context, cardID string) (*coreActivationCardItem, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	c, ok := b.cards[cardID]
	if !ok {
		return nil, errCoreCardNotFound
	}
	if c.Status != "unused" {
		return nil, errCoreCardNotUnused
	}
	c.Status = "revoked"
	cp := *c
	return &cp, nil
}

func (b *coreMemTestBackend) LoadRawSettings(_ context.Context, keys []string) (map[string]json.RawMessage, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make(map[string]json.RawMessage, len(keys))
	for _, k := range keys {
		if raw, ok := b.settings[k]; ok {
			out[k] = raw
		}
	}
	return out, nil
}

func (b *coreMemTestBackend) SaveRawSettings(_ context.Context, updates map[string]coreSettingEntry) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	for k, e := range updates {
		b.settings[k] = e.Value
	}
	return nil
}

func coreNewTestEnv(t *testing.T, withMem bool) (*chi.Mux, *common.Deps, *security.SessionManager, *coreMemTestBackend) {
	t.Helper()
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("加载测试配置失败: %v", err)
	}
	cfg.SRVOR.GatewayURL = "http://127.0.0.1:1"
	sm := security.NewSessionManager(cfg.JWTSecret, time.Hour, nil)
	deps := &common.Deps{
		Config:   cfg,
		Sessions: sm,
		RBAC:     security.NewRBACService(nil, nil),
		Points:   points.NewService(nil),
	}
	r := chi.NewRouter()
	var mem *coreMemTestBackend
	r.Route("/api/v1/admin", func(ar chi.Router) {
		ar.Use(security.AuthMiddleware(sm))
		if withMem {
			mem = coreNewMemTestBackend()
			coreRegisterRoutesWithBackend(ar, deps, coreAdminBackend{
				audit: mem, overview: mem, users: mem, roles: mem, points: mem, settings: mem,
			})
		} else {
			registerCoreAdminRoutes(ar, deps)
		}
	})
	return r, deps, sm, mem
}

func coreDoJSONReq(t *testing.T, r http.Handler, method, path, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	var reader *strings.Reader
	if body != "" {
		reader = strings.NewReader(body)
	} else {
		reader = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, reader)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestCoreAdminAuthGuardAndNilDBFallback(t *testing.T) {
	r, deps, sm, _ := coreNewTestEnv(t, false)
	admTok, _, _, _ := sm.IssueToken("usr_adm_1", "ws_adm_1", "admin", "admin", 1)
	crtTok, _, _, _ := sm.IssueToken("usr_crt_1", "ws_crt_1", "creator1", "creator", 1)

	// 1. 未认证请求必须返回 40101
	endpoints := []struct{ method, path string }{
		{http.MethodGet, "/api/v1/admin/overview"},
		{http.MethodGet, "/api/v1/admin/audit-logs"},
		{http.MethodGet, "/api/v1/admin/users"},
		{http.MethodGet, "/api/v1/admin/roles"},
		{http.MethodGet, "/api/v1/admin/points/users"},
		{http.MethodGet, "/api/v1/admin/settings"},
	}
	for _, ep := range endpoints {
		rec := coreDoJSONReq(t, r, ep.method, ep.path, "", "")
		if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "40101") {
			t.Fatalf("未登录访问 %s %s 期望 401/40101，实际 %d: %s", ep.method, ep.path, rec.Code, rec.Body.String())
		}
		// 2. 普通创作者无管理权限必须返回 40301
		recCrt := coreDoJSONReq(t, r, ep.method, ep.path, crtTok, "")
		if recCrt.Code != http.StatusForbidden || !strings.Contains(recCrt.Body.String(), "40301") {
			t.Fatalf("普通用户越权访问 %s %s 期望 403/40301，实际 %d: %s", ep.method, ep.path, recCrt.Code, recCrt.Body.String())
		}
	}

	// 3. DB=nil 时概览接口优雅降级返回零值与 7 日空趋势，并可探测 SRVOR 状态
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	deps.Config.SRVOR.GatewayURL = srv.URL

	ovRec := coreDoJSONReq(t, r, http.MethodGet, "/api/v1/admin/overview", admTok, "")
	if ovRec.Code != http.StatusOK {
		t.Fatalf("空库访问 /overview 期望 200，实际 %d: %s", ovRec.Code, ovRec.Body.String())
	}
	var ovEnv struct {
		Data coreOverviewData `json:"data"`
	}
	if err := json.Unmarshal(ovRec.Body.Bytes(), &ovEnv); err != nil {
		t.Fatalf("解析概览 JSON 失败: %v", err)
	}
	if !ovEnv.Data.SrvorOnline || len(ovEnv.Data.DailyStats) != 7 || ovEnv.Data.UsersTotal != 0 {
		t.Fatalf("空库概览降级字段异常: %+v", ovEnv.Data)
	}

	// 4. DB=nil 时审计接口优雅返回空分页，写操作返回 503
	audRec := coreDoJSONReq(t, r, http.MethodGet, "/api/v1/admin/audit-logs", admTok, "")
	if audRec.Code != http.StatusOK || !strings.Contains(audRec.Body.String(), `"total":0`) {
		t.Fatalf("空库访问 /audit-logs 期望 200 空分页，实际 %d: %s", audRec.Code, audRec.Body.String())
	}
	writeRec := coreDoJSONReq(t, r, http.MethodPost, "/api/v1/admin/users", admTok, `{"username":"u_test","password":"ValidPassword123"}`)
	if writeRec.Code != http.StatusServiceUnavailable {
		t.Fatalf("无库新建用户期望 503，实际 %d: %s", writeRec.Code, writeRec.Body.String())
	}
}

func TestCoreAdminUsersLifecycleAndLastSuperAdminGuard(t *testing.T) {
	r, _, sm, mem := coreNewTestEnv(t, true)
	admTok, _, _, _ := sm.IssueToken("usr_adm_1", "ws_adm_1", "admin", "admin", 1)

	// 1. 密码长度不足 8 位、缺大小写数字或超 128 位拦截
	shortRec := coreDoJSONReq(t, r, http.MethodPost, "/api/v1/admin/users", admTok, `{"username":"new_op","password":"short123"}`)
	if shortRec.Code != http.StatusBadRequest {
		t.Fatalf("弱密码创建用户期望 400，实际 %d", shortRec.Code)
	}
	longPwd := strings.Repeat("Aa1", 43)
	longRec := coreDoJSONReq(t, r, http.MethodPost, "/api/v1/admin/users", admTok, fmt.Sprintf(`{"username":"new_op","password":%q}`, longPwd))
	if longRec.Code != http.StatusBadRequest {
		t.Fatalf("超长密码创建用户期望 400，实际 %d", longRec.Code)
	}

	// 2. 禁止禁用或剥夺最后一个启用状态的 super_admin
	disLast := coreDoJSONReq(t, r, http.MethodPatch, "/api/v1/admin/users/usr_adm_1", admTok, `{"status":"disabled"}`)
	if disLast.Code != http.StatusBadRequest || !strings.Contains(disLast.Body.String(), "最后一个") {
		t.Fatalf("禁用最后一个超管应被拦截，实际 %d: %s", disLast.Code, disLast.Body.String())
	}
	stripLast := coreDoJSONReq(t, r, http.MethodPatch, "/api/v1/admin/users/usr_adm_1", admTok, `{"role_ids":["role_creator"]}`)
	if stripLast.Code != http.StatusBadRequest || !strings.Contains(stripLast.Body.String(), "最后一个") {
		t.Fatalf("剥夺最后一个超管角色应被拦截，实际 %d: %s", stripLast.Code, stripLast.Body.String())
	}

	// 3. 合法创建第二个超级管理员用户，带初始积分 800
	createBody := `{"username":"admin2","password":"StrongPassword2026!","nickname":"副管理员","email":"a2@opc.local","role_ids":["role_super_admin"],"tier":"pro","initial_points":800,"storage_quota_gb":200}`
	createRec := coreDoJSONReq(t, r, http.MethodPost, "/api/v1/admin/users", admTok, createBody)
	if createRec.Code != http.StatusOK {
		t.Fatalf("创建用户期望 200，实际 %d: %s", createRec.Code, createRec.Body.String())
	}
	var cResp struct {
		Data coreAdminUserItem `json:"data"`
	}
	_ = json.Unmarshal(createRec.Body.Bytes(), &cResp)
	newUID := cResp.Data.ID
	if newUID == "" || cResp.Data.PointsBalance != 800 || cResp.Data.Tier != "pro" {
		t.Fatalf("新创建用户数据异常: %+v", cResp.Data)
	}

	// 4. 存在第二个启用超管后，允许禁用 admin2 并触发会话版本号递增
	disRec := coreDoJSONReq(t, r, http.MethodPatch, "/api/v1/admin/users/"+newUID, admTok, `{"status":"disabled"}`)
	if disRec.Code != http.StatusOK {
		t.Fatalf("禁用副超管期望 200，实际 %d: %s", disRec.Code, disRec.Body.String())
	}
	if mem.users[newUID].sessionVersion != 2 || mem.users[newUID].revokedCount == 0 {
		t.Fatalf("禁用用户未递增 session_version 或吊销会话: %+v", mem.users[newUID])
	}

	// 5. 重置密码长度校验及会话踢出
	badReset := coreDoJSONReq(t, r, http.MethodPost, "/api/v1/admin/users/"+newUID+"/reset-password", admTok, `{"new_password":"short"}`)
	if badReset.Code != http.StatusBadRequest {
		t.Fatalf("重置短密码期望 400，实际 %d", badReset.Code)
	}
	okReset := coreDoJSONReq(t, r, http.MethodPost, "/api/v1/admin/users/"+newUID+"/reset-password", admTok, `{"new_password":"AnotherStrongPassword99"}`)
	if okReset.Code != http.StatusOK || mem.users[newUID].sessionVersion != 3 {
		t.Fatalf("重置密码期望 200 且 session_version 递增至 3，实际 %d ver=%d", okReset.Code, mem.users[newUID].sessionVersion)
	}
	kickRec := coreDoJSONReq(t, r, http.MethodPost, "/api/v1/admin/users/"+newUID+"/kick", admTok, "")
	if kickRec.Code != http.StatusOK || mem.users[newUID].sessionVersion != 4 {
		t.Fatalf("踢下线期望 200 且 session_version 递增至 4，实际 %d ver=%d", kickRec.Code, mem.users[newUID].sessionVersion)
	}

	// 6. 列表搜索与角色过滤及手机号更新保存查重
	listRec := coreDoJSONReq(t, r, http.MethodGet, "/api/v1/admin/users?role_code=super_admin&q=admin2", admTok, "")
	if listRec.Code != http.StatusOK || !strings.Contains(listRec.Body.String(), "admin2") {
		t.Fatalf("按 role_code 与关键词过滤用户异常: %d %s", listRec.Code, listRec.Body.String())
	}
	badPhone := coreDoJSONReq(t, r, http.MethodPatch, "/api/v1/admin/users/"+newUID, admTok, `{"phone":"12345"}`)
	if badPhone.Code != http.StatusBadRequest {
		t.Fatalf("后台更新非法手机号期望 400，实际 %d", badPhone.Code)
	}
	okPhone := coreDoJSONReq(t, r, http.MethodPatch, "/api/v1/admin/users/"+newUID, admTok, `{"phone":"13800138888"}`)
	if okPhone.Code != http.StatusOK || !strings.Contains(okPhone.Body.String(), `"phone":"13800138888"`) {
		t.Fatalf("后台更新手机号期望 200 且保存成功，实际 %d: %s", okPhone.Code, okPhone.Body.String())
	}
	dupPhone := coreDoJSONReq(t, r, http.MethodPatch, "/api/v1/admin/users/usr_crt_1", admTok, `{"phone":"13800138888"}`)
	if dupPhone.Code != http.StatusConflict {
		t.Fatalf("后台绑定已被占用手机号期望 409，实际 %d: %s", dupPhone.Code, dupPhone.Body.String())
	}
}

func TestCoreAdminRolesProtection(t *testing.T) {
	r, _, sm, mem := coreNewTestEnv(t, true)
	admTok, _, _, _ := sm.IssueToken("usr_adm_1", "ws_adm_1", "admin", "admin", 1)

	// 1. 权限字典返回全量 41 项，角色列表含 user_count 与 permission_count
	permRec := coreDoJSONReq(t, r, http.MethodGet, "/api/v1/admin/permissions", admTok, "")
	if permRec.Code != http.StatusOK || !strings.Contains(permRec.Body.String(), `"total":41`) {
		t.Fatalf("获取权限列表异常: %d %s", permRec.Code, permRec.Body.String())
	}
	rolesRec := coreDoJSONReq(t, r, http.MethodGet, "/api/v1/admin/roles", admTok, "")
	if rolesRec.Code != http.StatusOK || !strings.Contains(rolesRec.Body.String(), `"super_admin"`) {
		t.Fatalf("获取角色列表异常: %d %s", rolesRec.Code, rolesRec.Body.String())
	}

	// 2. super_admin 禁止停用且禁止移除 admin:access 或 admin:roles:manage；creator 禁止停用
	disSuper := coreDoJSONReq(t, r, http.MethodPut, "/api/v1/admin/roles/role_super_admin", admTok, `{"status":"disabled"}`)
	if disSuper.Code != http.StatusBadRequest {
		t.Fatalf("停用内置超管角色期望 400，实际 %d", disSuper.Code)
	}
	disCreator := coreDoJSONReq(t, r, http.MethodPut, "/api/v1/admin/roles/role_creator", admTok, `{"status":"disabled"}`)
	if disCreator.Code != http.StatusBadRequest {
		t.Fatalf("停用内置创作者角色期望 400，实际 %d", disCreator.Code)
	}
	stripPerm := coreDoJSONReq(t, r, http.MethodPut, "/api/v1/admin/roles/role_super_admin", admTok, `{"permissions":["admin:overview:view"]}`)
	if stripPerm.Code != http.StatusBadRequest {
		t.Fatalf("移除超管核心权限期望 400，实际 %d", stripPerm.Code)
	}

	// 3. 系统内置角色禁止删除
	delSys := coreDoJSONReq(t, r, http.MethodDelete, "/api/v1/admin/roles/role_creator", admTok, "")
	if delSys.Code != http.StatusForbidden {
		t.Fatalf("删除内置角色期望 403，实际 %d", delSys.Code)
	}

	// 4. 创建自定义角色 -> 绑定用户后删角色报 40901 -> 解绑后删除成功
	crRec := coreDoJSONReq(t, r, http.MethodPost, "/api/v1/admin/roles", admTok, `{"code":"auditor","name":"审计员","permissions":["admin:access","admin:audit:view"]}`)
	if crRec.Code != http.StatusOK {
		t.Fatalf("创建自定义角色期望 200，实际 %d: %s", crRec.Code, crRec.Body.String())
	}
	var crEnv struct {
		Data coreRoleItem `json:"data"`
	}
	_ = json.Unmarshal(crRec.Body.Bytes(), &crEnv)
	rid := crEnv.Data.ID

	mem.mu.Lock()
	mem.userRoles["usr_crt_1"][rid] = true
	mem.mu.Unlock()

	delConflict := coreDoJSONReq(t, r, http.MethodDelete, "/api/v1/admin/roles/"+rid, admTok, "")
	if delConflict.Code != http.StatusConflict || !strings.Contains(delConflict.Body.String(), "40901") {
		t.Fatalf("存在关联用户删角色期望 409/40901，实际 %d: %s", delConflict.Code, delConflict.Body.String())
	}

	mem.mu.Lock()
	delete(mem.userRoles["usr_crt_1"], rid)
	mem.mu.Unlock()

	delOK := coreDoJSONReq(t, r, http.MethodDelete, "/api/v1/admin/roles/"+rid, admTok, "")
	if delOK.Code != http.StatusOK {
		t.Fatalf("解绑后删除自定义角色期望 200，实际 %d: %s", delOK.Code, delOK.Body.String())
	}
}

func TestCoreAdminPointsCardsAndSettings(t *testing.T) {
	r, _, sm, mem := coreNewTestEnv(t, true)
	admTok, _, _, _ := sm.IssueToken("usr_adm_1", "ws_adm_1", "admin", "admin", 1)

	// 1. 积分调账防透支 + allow_negative + 账本流水查询
	overRec := coreDoJSONReq(t, r, http.MethodPost, "/api/v1/admin/points/adjust", admTok, `{"user_id":"usr_crt_1","delta":-999,"reason":"异常扣减测试"}`)
	if overRec.Code != http.StatusBadRequest || !strings.Contains(overRec.Body.String(), "40201") {
		t.Fatalf("超额扣分应触发防透支 40201，实际 %d: %s", overRec.Code, overRec.Body.String())
	}
	negOK := coreDoJSONReq(t, r, http.MethodPost, "/api/v1/admin/points/adjust", admTok, `{"user_id":"usr_crt_1","delta":-600,"reason":"允许透支冲账","allow_negative":true}`)
	if negOK.Code != http.StatusOK || mem.users["usr_crt_1"].item.PointsBalance != -100 {
		t.Fatalf("allow_negative 调账异常: %d bal=%d", negOK.Code, mem.users["usr_crt_1"].item.PointsBalance)
	}
	addOK := coreDoJSONReq(t, r, http.MethodPost, "/api/v1/admin/points/adjust", admTok, `{"user_id":"usr_crt_1","delta":350,"reason":"补偿充值"}`)
	if addOK.Code != http.StatusOK || mem.users["usr_crt_1"].item.PointsBalance != 250 {
		t.Fatalf("正数充值后余额期望 250，实际 %d bal=%d", addOK.Code, mem.users["usr_crt_1"].item.PointsBalance)
	}
	ledRec := coreDoJSONReq(t, r, http.MethodGet, "/api/v1/admin/points/ledger?change_type=admin_adjust&user_id=usr_crt_1", admTok, "")
	if ledRec.Code != http.StatusOK || !strings.Contains(ledRec.Body.String(), "补偿充值") {
		t.Fatalf("查询积分流水异常: %d %s", ledRec.Code, ledRec.Body.String())
	}

	// 2. 更新计费总开关与模块定价
	prRec := coreDoJSONReq(t, r, http.MethodPut, "/api/v1/admin/points/pricing", admTok, `{"billing_enabled":true,"rules":[{"module_key":"image","cost_points":25}]}`)
	if prRec.Code != http.StatusOK || !strings.Contains(prRec.Body.String(), `"billing_enabled":true`) || !strings.Contains(prRec.Body.String(), `"cost_points":25`) {
		t.Fatalf("更新定价失败: %d %s", prRec.Code, prRec.Body.String())
	}

	// 3. 卡密批量生成边界 + points_value 映射 + 仅 unused 可作废
	badBatch := coreDoJSONReq(t, r, http.MethodPost, "/api/v1/admin/cards/batch", admTok, `{"count":201,"tier":"pro","duration_days":30,"points_value":3000}`)
	if badBatch.Code != http.StatusBadRequest {
		t.Fatalf("超量制卡 201 期望 400，实际 %d", badBatch.Code)
	}
	okBatch := coreDoJSONReq(t, r, http.MethodPost, "/api/v1/admin/cards/batch", admTok, `{"count":3,"tier":"studio","duration_days":90,"points_value":12000,"prefix":"VIP"}`)
	if okBatch.Code != http.StatusOK || !strings.Contains(okBatch.Body.String(), `"points_value":12000`) {
		t.Fatalf("批量生成卡密异常: %d %s", okBatch.Code, okBatch.Body.String())
	}
	cardsRec := coreDoJSONReq(t, r, http.MethodGet, "/api/v1/admin/cards?status=unused", admTok, "")
	if cardsRec.Code != http.StatusOK || !strings.Contains(cardsRec.Body.String(), `"points_value":12000`) || strings.Contains(cardsRec.Body.String(), "bonus_points") {
		t.Fatalf("查询卡密字段映射异常: %d %s", cardsRec.Code, cardsRec.Body.String())
	}
	var cardList struct {
		Data struct {
			Items []coreActivationCardItem `json:"items"`
		} `json:"data"`
	}
	_ = json.Unmarshal(cardsRec.Body.Bytes(), &cardList)
	cid := cardList.Data.Items[0].ID
	revRec := coreDoJSONReq(t, r, http.MethodPost, "/api/v1/admin/cards/"+cid+"/revoke", admTok, "")
	if revRec.Code != http.StatusOK || !strings.Contains(revRec.Body.String(), `"status":"revoked"`) {
		t.Fatalf("作废未使用卡密失败: %d %s", revRec.Code, revRec.Body.String())
	}
	revAgain := coreDoJSONReq(t, r, http.MethodPost, "/api/v1/admin/cards/"+cid+"/revoke", admTok, "")
	if revAgain.Code != http.StatusConflict {
		t.Fatalf("重复作废非 unused 卡密期望 409，实际 %d", revAgain.Code)
	}

	// 4. 系统设置读写与 security_policy.allow_user_provider_override 同步刷新 llm_policy
	putSet := coreDoJSONReq(t, r, http.MethodPut, "/api/v1/admin/settings", admTok, `{
		"branding":{"brand_name":"创谷AI","brand_subtitle":"企业版","copyright_text":"© 2026"},
		"nav_switches":{"prompt-library":true},
		"security_policy":{"password_min_length":12,"password_max_length":128,"allow_user_provider_override":false}
	}`)
	if putSet.Code != http.StatusOK {
		t.Fatalf("更新系统设置失败: %d %s", putSet.Code, putSet.Body.String())
	}
	var setEnv struct {
		Data coreSystemSettingsPayload `json:"data"`
	}
	_ = json.Unmarshal(putSet.Body.Bytes(), &setEnv)
	if setEnv.Data.Branding.BrandName != "创谷AI" || !setEnv.Data.NavSwitches["prompt-library"] || setEnv.Data.LlmPolicy.AllowUserOverride {
		t.Fatalf("系统设置合并或 llm_policy 联动未生效: %+v", setEnv.Data)
	}
	getSet := coreDoJSONReq(t, r, http.MethodGet, "/api/v1/admin/settings", admTok, "")
	if getSet.Code != http.StatusOK || !strings.Contains(getSet.Body.String(), `"allow_user_override":false`) {
		t.Fatalf("读取系统设置异常: %d %s", getSet.Code, getSet.Body.String())
	}

	// 5. 总览数据与审计筛选验证
	ovRec := coreDoJSONReq(t, r, http.MethodGet, "/api/v1/admin/overview", admTok, "")
	if ovRec.Code != http.StatusOK || !strings.Contains(ovRec.Body.String(), `"users_total":2`) {
		t.Fatalf("总览统计异常: %d %s", ovRec.Code, ovRec.Body.String())
	}
	audRec := coreDoJSONReq(t, r, http.MethodGet, "/api/v1/admin/audit-logs?action=cards.revoke", admTok, "")
	if audRec.Code != http.StatusOK || !strings.Contains(audRec.Body.String(), `"total":1`) {
		t.Fatalf("按 action 过滤审计日志异常: %d %s", audRec.Code, audRec.Body.String())
	}

	// 6. 验证 coreRecordAudit 在无库及合法请求上下文下均可安全执行
	reqCtx := security.WithClaims(context.Background(), &security.Claims{UserID: "usr_adm_1", Username: "admin"})
	reqAudit := httptest.NewRequest(http.MethodPost, "/api/v1/admin/settings", nil).WithContext(reqCtx)
	reqAudit.Header.Set("X-Forwarded-For", "10.0.0.1, 10.0.0.2")
	coreRecordAudit(reqCtx, &common.Deps{}, reqAudit, "test.noop", "system", "1", "无库安全跳过", nil)
	coreRecordAuditWithStore(reqCtx, mem, reqAudit, "test.direct", "system", "1", "直接写入审计", map[string]any{"k": "v"})
	if mem.audits[0].ClientIP != "10.0.0.1" || mem.audits[0].OperatorUsername != "admin" {
		t.Fatalf("审计 IP 或操作人解析异常: %+v", mem.audits[0])
	}
}
