package security

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

type mockRBACStore struct {
	calls atomic.Int32
	fn    func(userID string) (bool, []RoleInfo, []string, error)
}

func (m *mockRBACStore) LoadUserRBAC(_ context.Context, userID string) (bool, []RoleInfo, []string, error) {
	m.calls.Add(1)
	return m.fn(userID)
}

func TestRBACServiceNilPoolFallback(t *testing.T) {
	svc := NewRBACService(nil, nil)
	ctx := context.Background()

	// 1. admin 降级具备全量 41 个权限并可访问后台
	roles, perms, err := svc.GetUserRolesAndPermissions(ctx, "usr_admin", "admin")
	if err != nil {
		t.Fatalf("admin 降级查询权限失败: %v", err)
	}
	if len(roles) != 1 || roles[0].Code != "super_admin" {
		t.Fatalf("admin 降级角色异常: %+v", roles)
	}
	if len(perms) != 41 {
		t.Fatalf("期望 41 个内置权限点，实际 %d", len(perms))
	}
	canAdmin, err := svc.CanAccessAdmin(ctx, "usr_admin", "admin")
	if err != nil || !canAdmin {
		t.Fatalf("admin 期望允许访问管理后台: ok=%v err=%v", canAdmin, err)
	}
	hasManage, err := svc.HasPermission(ctx, "usr_admin", "admin", "admin:models:manage")
	if err != nil || !hasManage {
		t.Fatalf("admin 期望拥有 admin:models:manage: ok=%v err=%v", hasManage, err)
	}

	// 2. creator 降级具备 18 项默认前台菜单权限且无任何管理权限
	cRoles, cPerms, err := svc.GetUserRolesAndPermissions(ctx, "usr_c", "creator")
	if err != nil {
		t.Fatalf("creator 降级查询权限失败: %v", err)
	}
	if len(cRoles) != 1 || cRoles[0].Code != "creator" || len(cPerms) != 18 {
		t.Fatalf("creator 降级结果异常: roles=%+v len(perms)=%d", cRoles, len(cPerms))
	}
	if ok, _ := svc.HasPermission(ctx, "usr_c", "creator", "menu:ai-assistant"); !ok {
		t.Fatalf("creator 期望默认拥有 menu:ai-assistant")
	}
	if ok, _ := svc.HasPermission(ctx, "usr_c", "creator", "menu:api-config"); ok {
		t.Fatalf("creator 不应默认拥有 menu:api-config")
	}
	if ok, _ := svc.CanAccessAdmin(ctx, "usr_c", "creator"); ok {
		t.Fatalf("creator 不应具备管理后台访问权限")
	}
}

func TestRBACServiceStoreCacheAndInvalidation(t *testing.T) {
	store := &mockRBACStore{
		fn: func(userID string) (bool, []RoleInfo, []string, error) {
			switch userID {
			case "u_legacy_admin":
				return false, nil, nil, nil
			case "u_ops":
				return true, []RoleInfo{{ID: "role_ops_admin", Code: "ops_admin", Name: "运营管理员"}},
					[]string{"admin:access", "admin:overview:view", "admin:users:view"}, nil
			default:
				return true, []RoleInfo{{ID: "role_creator", Code: "creator", Name: "创作者"}}, []string{}, nil
			}
		},
	}
	svc := newRBACServiceWithStore(store, nil)
	ctx := context.Background()

	// 1. 无 user_roles 记录的旧 admin 向下兼容全部内置权限
	_, perms, err := svc.GetUserRolesAndPermissions(ctx, "u_legacy_admin", "admin")
	if err != nil || len(perms) != 41 {
		t.Fatalf("旧 admin 无 user_roles 时应兼容放行 41 项内置权限: len=%d err=%v", len(perms), err)
	}

	// 2. 已分配 user_roles 的用户严格遵循角色权限映射，且命中内存缓存
	if ok, _ := svc.HasPermission(ctx, "u_ops", "admin", "admin:users:view"); !ok {
		t.Fatalf("ops_admin 应拥有 admin:users:view")
	}
	if ok, _ := svc.HasPermission(ctx, "u_ops", "admin", "admin:models:manage"); ok {
		t.Fatalf("ops_admin 不应越权拥有 admin:models:manage")
	}
	if got := store.calls.Load(); got != 2 {
		t.Fatalf("期望命中缓存仅查询存储 2 次，实际 %d 次", got)
	}

	// 3. InvalidateUser 与 InvalidateAll 正确驱逐缓存
	svc.InvalidateUser(ctx, "u_ops")
	_, _, _ = svc.GetUserRolesAndPermissions(ctx, "u_ops", "admin")
	if got := store.calls.Load(); got != 3 {
		t.Fatalf("InvalidateUser 后期望重新查库（共 3 次），实际 %d 次", got)
	}
	svc.InvalidateAll(ctx)
	_, _, _ = svc.GetUserRolesAndPermissions(ctx, "u_legacy_admin", "admin")
	if got := store.calls.Load(); got != 4 {
		t.Fatalf("InvalidateAll 后期望重新查库（共 4 次），实际 %d 次", got)
	}
}

func TestRequirePermissionMiddleware(t *testing.T) {
	sm := NewSessionManager("test-secret-32-bytes-minimum-key!", time.Hour, nil)
	adminTok, _, _, _ := sm.IssueToken("u_admin", "ws_1", "admin", "admin", 1)
	creatorTok, _, _, _ := sm.IssueToken("u_creator", "ws_1", "creator", "creator", 1)
	opsTok, _, _, _ := sm.IssueToken("u_ops", "ws_1", "ops", "creator", 1)

	okHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"code":0,"message":"ok"}`))
	})

	// 1. rbac == nil 时仅放行 role == "admin"
	hNil := AuthMiddleware(sm)(RequirePermission(nil, "admin:settings:manage")(okHandler))
	recUnauth := httptest.NewRecorder()
	hNil.ServeHTTP(recUnauth, httptest.NewRequest(http.MethodGet, "/admin/settings", nil))
	if recUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("未登录期望 401，实际 %d", recUnauth.Code)
	}
	var errResp map[string]any
	_ = json.Unmarshal(recUnauth.Body.Bytes(), &errResp)
	if int(errResp["code"].(float64)) != 40101 {
		t.Fatalf("未登录业务码期望 40101，实际 %v", errResp["code"])
	}

	reqCreator := httptest.NewRequest(http.MethodGet, "/admin/settings", nil)
	reqCreator.Header.Set("Authorization", "Bearer "+creatorTok)
	recCreator := httptest.NewRecorder()
	hNil.ServeHTTP(recCreator, reqCreator)
	if recCreator.Code != http.StatusForbidden {
		t.Fatalf("rbac=nil 时 creator 期望 403，实际 %d", recCreator.Code)
	}

	reqAdmin := httptest.NewRequest(http.MethodGet, "/admin/settings", nil)
	reqAdmin.Header.Set("Authorization", "Bearer "+adminTok)
	recAdmin := httptest.NewRecorder()
	hNil.ServeHTTP(recAdmin, reqAdmin)
	if recAdmin.Code != http.StatusOK {
		t.Fatalf("rbac=nil 时 admin 期望 200，实际 %d", recAdmin.Code)
	}

	// 2. rbac != nil 时校验全部指定权限码，缺少任一返回 40301
	store := &mockRBACStore{
		fn: func(userID string) (bool, []RoleInfo, []string, error) {
			if userID == "u_ops" {
				return true, []RoleInfo{{ID: "role_ops", Code: "ops_admin", Name: "运营管理员"}},
					[]string{"admin:access", "admin:users:view"}, nil
			}
			return true, []RoleInfo{{ID: "role_creator", Code: "creator", Name: "创作者"}}, []string{}, nil
		},
	}
	rbacSvc := newRBACServiceWithStore(store, nil)
	hPerm := AuthMiddleware(sm)(RequirePermission(rbacSvc, "admin:access", "admin:users:manage")(okHandler))

	reqOps := httptest.NewRequest(http.MethodPost, "/admin/users", nil)
	reqOps.Header.Set("Authorization", "Bearer "+opsTok)
	recOps := httptest.NewRecorder()
	hPerm.ServeHTTP(recOps, reqOps)
	if recOps.Code != http.StatusForbidden {
		t.Fatalf("缺少 admin:users:manage 时期望 403，实际 %d", recOps.Code)
	}
	_ = json.Unmarshal(recOps.Body.Bytes(), &errResp)
	if int(errResp["code"].(float64)) != 40301 {
		t.Fatalf("缺少权限业务码期望 40301，实际 %v", errResp["code"])
	}

	hView := AuthMiddleware(sm)(RequirePermission(rbacSvc, "admin:access", "admin:users:view")(okHandler))
	reqOpsOK := httptest.NewRequest(http.MethodGet, "/admin/users", nil)
	reqOpsOK.Header.Set("Authorization", "Bearer "+opsTok)
	recOpsOK := httptest.NewRecorder()
	hView.ServeHTTP(recOpsOK, reqOpsOK)
	if recOpsOK.Code != http.StatusOK {
		t.Fatalf("具备全部指定权限时期望 200，实际 %d", recOpsOK.Code)
	}
}

func TestRBACHasAllPermissions(t *testing.T) {
	store := &mockRBACStore{
		fn: func(userID string) (bool, []RoleInfo, []string, error) {
			switch userID {
			case "u_super":
				return true, []RoleInfo{{ID: "role_super_admin", Code: "super_admin", Name: "超级管理员"}}, BuiltinPermissionCodes(), nil
			case "u_ops_only":
				return true, []RoleInfo{{ID: "role_ops_admin", Code: "ops_admin", Name: "运营管理员"}},
					[]string{"admin:access", "admin:users:view"}, nil
			case "u_asset_mgr":
				return true, []RoleInfo{{ID: "role_asset_admin", Code: "asset_admin", Name: "资产管理员"}},
					[]string{"admin:access", "admin:assets:view"}, nil
			default:
				return true, []RoleInfo{{ID: "role_creator", Code: "creator", Name: "创作者"}}, []string{}, nil
			}
		},
	}
	svc := newRBACServiceWithStore(store, nil)
	ctx := context.Background()

	if ok, err := svc.HasAllPermissions(ctx, "u_super", "admin", "admin:access", "admin:assets:view"); err != nil || !ok {
		t.Fatalf("super_admin 应通过双权限校验: ok=%v err=%v", ok, err)
	}
	if ok, err := svc.HasAllPermissions(ctx, "u_asset_mgr", "creator", "admin:access", "admin:assets:view"); err != nil || !ok {
		t.Fatalf("asset_admin 应通过双权限校验: ok=%v err=%v", ok, err)
	}
	if ok, err := svc.HasAllPermissions(ctx, "u_ops_only", "creator", "admin:access", "admin:assets:view"); err != nil || ok {
		t.Fatalf("仅具 admin:access 缺少 admin:assets:view 应被拒绝: ok=%v err=%v", ok, err)
	}
	if ok, err := svc.HasAllPermissions(ctx, "u_creator", "creator", "admin:access", "admin:assets:view"); err != nil || ok {
		t.Fatalf("普通创作者应被拒绝: ok=%v err=%v", ok, err)
	}
	if ok, err := svc.HasAllPermissions(ctx, "u_ops_only", "creator"); err != nil || !ok {
		t.Fatalf("未传权限码时应按后台入口权限判定放行: ok=%v err=%v", ok, err)
	}
}

func TestRequireAnyPermissionMiddleware(t *testing.T) {
	sm := NewSessionManager("test-secret-32-bytes-minimum-key!", time.Hour, nil)
	creatorTok, _, _, _ := sm.IssueToken("u_creator", "ws_1", "creator", "creator", 1)
	okHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	svc := NewRBACService(nil, nil)

	// 具备默认前台权限放行，未授权限拦截
	hAllowed := AuthMiddleware(sm)(RequireAnyPermission(svc, "menu:ai-assistant")(okHandler))
	reqOK := httptest.NewRequest(http.MethodGet, "/chat", nil)
	reqOK.Header.Set("Authorization", "Bearer "+creatorTok)
	recOK := httptest.NewRecorder()
	hAllowed.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("具备 menu:ai-assistant 期望 200，实际 %d", recOK.Code)
	}

	hBlocked := AuthMiddleware(sm)(RequireAnyPermission(svc, "menu:api-config", "admin:models:view")(okHandler))
	reqDeny := httptest.NewRequest(http.MethodGet, "/providers/ref", nil)
	reqDeny.Header.Set("Authorization", "Bearer "+creatorTok)
	recDeny := httptest.NewRecorder()
	hBlocked.ServeHTTP(recDeny, reqDeny)
	if recDeny.Code != http.StatusForbidden {
		t.Fatalf("缺少 menu:api-config 期望 403，实际 %d", recDeny.Code)
	}

	// rbac=nil 降级时仅纯 admin:* 拒绝 creator，含 menu:* 的路由兼容放行
	hNilMenu := AuthMiddleware(sm)(RequireAnyPermission(nil, "menu:api-config")(okHandler))
	recNilMenu := httptest.NewRecorder()
	hNilMenu.ServeHTTP(recNilMenu, reqDeny)
	if recNilMenu.Code != http.StatusOK {
		t.Fatalf("rbac=nil 降级含 menu:* 路由期望 200，实际 %d", recNilMenu.Code)
	}
}

func TestFrontMenuDirectorStoryboardPlacement(t *testing.T) {
	perms := BuiltinPermissions()
	byCode := make(map[string]PermissionDef, len(perms))
	for _, p := range perms {
		byCode[p.Code] = p
	}

	product360, ok1 := byCode["menu:product-360"]
	director, ok2 := byCode["menu:director-storyboard"]
	videoHD, ok3 := byCode["menu:video-hd"]
	if !ok1 || !ok2 || !ok3 {
		t.Fatalf("缺少目标前台菜单权限定义: product360=%v director=%v videoHD=%v", ok1, ok2, ok3)
	}
	if director.Module != "front_visual" {
		t.Fatalf("期望 menu:director-storyboard 归属 front_visual，实际 %s", director.Module)
	}
	if director.Name != "导演分镜系统" {
		t.Fatalf("期望 menu:director-storyboard 名称为「导演分镜系统」，实际 %s", director.Name)
	}
	if !(product360.SortOrder < director.SortOrder && director.SortOrder < videoHD.SortOrder) {
		t.Fatalf("期望排序顺序 product-360(%d) < director-storyboard(%d) < video-hd(%d)", product360.SortOrder, director.SortOrder, videoHD.SortOrder)
	}
}

func TestFrontMenuPromptLibraryPlacement(t *testing.T) {
	perms := BuiltinPermissions()
	byCode := make(map[string]PermissionDef, len(perms))
	for _, p := range perms {
		byCode[p.Code] = p
	}

	assetLib, ok1 := byCode["menu:asset-lib"]
	promptLib, ok2 := byCode["menu:prompt-library"]
	historyProjects, ok3 := byCode["menu:history-projects"]
	if !ok1 || !ok2 || !ok3 {
		t.Fatalf("缺少目标前台菜单权限定义: assetLib=%v promptLib=%v historyProjects=%v", ok1, ok2, ok3)
	}
	if promptLib.Module != "front_assets_system" {
		t.Fatalf("期望 menu:prompt-library 归属 front_assets_system，实际 %s", promptLib.Module)
	}
	if promptLib.Name != "提示词库" {
		t.Fatalf("期望 menu:prompt-library 名称为「提示词库」，实际 %s", promptLib.Name)
	}
	if !(assetLib.SortOrder < promptLib.SortOrder && promptLib.SortOrder < historyProjects.SortOrder) {
		t.Fatalf("期望排序顺序 asset-lib(%d) < prompt-library(%d) < history-projects(%d)", assetLib.SortOrder, promptLib.SortOrder, historyProjects.SortOrder)
	}
}
