package handlers_core

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/points"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/google/uuid"
)

type registrationPolicy struct {
	AllowRegistration     bool  `json:"allow_registration"`
	DefaultRegisterPoints int64 `json:"default_register_points"`
	DefaultStorageQuotaGB int64 `json:"default_storage_quota_gb"`
}

func loadRegistrationPolicy(ctx context.Context, d *common.Deps) registrationPolicy {
	policy := registrationPolicy{
		AllowRegistration:     true,
		DefaultRegisterPoints: 1000,
		DefaultStorageQuotaGB: 100,
	}
	if d == nil || d.DB == nil || d.DB.Pool == nil {
		return policy
	}
	var raw []byte
	if err := d.DB.Pool.QueryRow(ctx, `SELECT value FROM system_settings WHERE key='registration_policy'`).Scan(&raw); err == nil {
		_ = json.Unmarshal(raw, &policy)
	}
	return policy
}

func resolveUserRBAC(ctx context.Context, d *common.Deps, userID, fallbackRole string) ([]security.RoleInfo, []string, bool) {
	if d != nil && d.RBAC != nil {
		roles, perms, err := d.RBAC.GetUserRolesAndPermissions(ctx, userID, fallbackRole)
		if err == nil {
			return roles, perms, security.HasAdminAccess(perms)
		}
	}
	fallback := security.NewRBACService(nil, nil)
	roles, perms, _ := fallback.GetUserRolesAndPermissions(ctx, userID, fallbackRole)
	return roles, perms, security.HasAdminAccess(perms)
}

const authCookieName = "opc_token"

func isHTTPSRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https")
}

// setAuthCookie 同步下发同源 HttpOnly 认证 Cookie，供浏览器原生 <img>/<video>/<audio> 自动携带凭证预览私有素材。
func setAuthCookie(w http.ResponseWriter, r *http.Request, token string, expiresAt time.Time) {
	maxAge := int(time.Until(expiresAt).Seconds())
	if maxAge <= 0 {
		maxAge = 3600
	}
	http.SetCookie(w, &http.Cookie{
		Name:     authCookieName,
		Value:    token,
		Path:     "/",
		Expires:  expiresAt,
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   isHTTPSRequest(r),
		SameSite: http.SameSiteLaxMode,
	})
}

// clearAuthCookie 立即清除浏览器端同源认证 Cookie（退出登录或修改密码全端踢下线时调用）。
func clearAuthCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     authCookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   isHTTPSRequest(r),
		SameSite: http.SameSiteLaxMode,
	})
}

func handleRegister(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.DB == nil || d.DB.Pool == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		regPolicy := loadRegistrationPolicy(r.Context(), d)
		if !regPolicy.AllowRegistration {
			common.Error(w, http.StatusForbidden, common.CodeForbidden, "当前系统已关闭开放注册，请联系管理员开通账号")
			return
		}
		var req struct {
			Username string `json:"username"`
			Password string `json:"password"`
			Nickname string `json:"nickname"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		req.Username = strings.TrimSpace(req.Username)
		if len(req.Username) < 3 || len(req.Username) > 64 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "用户名长度须为 3-64 字符")
			return
		}
		hash, err := security.HashPassword(req.Password)
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			return
		}
		req.Nickname = strings.TrimSpace(req.Nickname)
		if req.Nickname == "" {
			req.Nickname = req.Username
		}
		if utf8.RuneCountInString(req.Nickname) > 80 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "昵称长度不能超过 80 个字符")
			return
		}
		uid := "usr_" + uuid.NewString()[:12]
		wid := "ws_" + uuid.NewString()[:12]
		mid := "mem_" + uuid.NewString()[:12]
		wsName := req.Nickname + "的创作空间"
		quotaBytes := regPolicy.DefaultStorageQuotaGB * 1024 * 1024 * 1024
		if quotaBytes < 0 {
			quotaBytes = 0
		}

		tx, err := d.DB.Pool.Begin(r.Context())
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "开启事务失败")
			return
		}
		defer func() { _ = tx.Rollback(r.Context()) }()
		if _, err := tx.Exec(r.Context(), `INSERT INTO users(id, username, nickname, password_hash, role) VALUES($1,$2,$3,$4,'creator')`, uid, req.Username, req.Nickname, hash); err != nil {
			common.Error(w, http.StatusConflict, common.CodeConflict, "该用户名已被注册")
			return
		}
		if _, err := tx.Exec(r.Context(), `INSERT INTO workspaces(id, owner_user_id, name, storage_quota_bytes) VALUES($1,$2,$3,$4)`, wid, uid, wsName, quotaBytes); err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "创建工作空间失败")
			return
		}
		if _, err := tx.Exec(r.Context(), `INSERT INTO memberships(id, user_id, tier, points_balance) VALUES($1,$2,'free',0)`, mid, uid); err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "创建会员账户失败")
			return
		}
		var initPoints int64
		if regPolicy.DefaultRegisterPoints > 0 {
			ptsSvc := d.Points
			if ptsSvc == nil {
				ptsSvc = points.NewService(d.DB.Pool)
			}
			initPoints, err = ptsSvc.AdjustPointsTx(r.Context(), tx, points.AdjustParams{
				UserID:         uid,
				WorkspaceID:    wid,
				ChangeType:     "register_bonus",
				Delta:          regPolicy.DefaultRegisterPoints,
				RefType:        "user_register",
				RefID:          uid,
				Reason:         "新用户注册赠送初始积分",
				OperatorUserID: uid,
			})
			if err != nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, "赠送注册初始积分失败")
				return
			}
		}
		if _, err := tx.Exec(r.Context(), `
			INSERT INTO user_roles(user_id, role_id)
			SELECT $1, id FROM roles WHERE code='creator' AND status='active'
			ON CONFLICT DO NOTHING
		`, uid); err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "分配默认创作者角色失败")
			return
		}
		if err := tx.Commit(r.Context()); err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "注册提交失败")
			return
		}
		tok, jti, exp, err := d.Sessions.IssueToken(uid, wid, req.Username, "creator", 1)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "签发令牌失败")
			return
		}
		_, _ = d.DB.Pool.Exec(r.Context(), `
			INSERT INTO sessions(id, user_id, workspace_id, token_jti, session_version, client_ip, user_agent, expires_at)
			VALUES($1,$2,$3,$4,1,$5,$6,$7)
		`, "ses_"+uuid.NewString()[:12], uid, wid, jti, r.RemoteAddr, r.UserAgent(), exp)
		setAuthCookie(w, r, tok, exp)
		roles, perms, canAdmin := resolveUserRBAC(r.Context(), d, uid, "creator")
		common.OK(w, map[string]any{
			"token": tok, "access_token": tok, "expires_at": exp,
			"user": map[string]any{
				"id": uid, "username": req.Username, "nickname": req.Nickname,
				"role": "creator", "status": "active", "workspace_id": wid,
				"roles": roles, "permissions": perms, "can_access_admin": canAdmin,
				"workspace": map[string]any{"id": wid, "name": wsName, "role": "owner", "storage_quota_bytes": quotaBytes},
				"tier":      "free", "plan_name": "free", "points_balance": initPoints, "credits": initPoints,
			},
		})
	}
}

func handleLogin(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.DB == nil || d.DB.Pool == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		var req struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		var uid, username, nickname, hash, role, status, wid, wsName, tier string
		var sessVer int
		var pts int64
		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT u.id, u.username, u.nickname, u.password_hash, u.role, u.status, u.session_version,
			       w.id, w.name, COALESCE(m.tier, 'free'), COALESCE(m.points_balance, 0)
			FROM users u
			JOIN workspaces w ON w.owner_user_id = u.id
			LEFT JOIN memberships m ON m.user_id = u.id
			WHERE u.username=$1 LIMIT 1
		`, strings.TrimSpace(req.Username)).Scan(&uid, &username, &nickname, &hash, &role, &status, &sessVer, &wid, &wsName, &tier, &pts)
		if err != nil || !security.VerifyPassword(req.Password, hash) {
			common.Error(w, http.StatusUnauthorized, common.CodeUnauthorized, "账号或密码错误")
			return
		}
		if status != "active" {
			common.Error(w, http.StatusForbidden, common.CodeForbidden, "该账号已被禁用，请联系管理员")
			return
		}
		tok, jti, exp, err := d.Sessions.IssueToken(uid, wid, username, role, sessVer)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "签发会话令牌失败")
			return
		}
		_, _ = d.DB.Pool.Exec(r.Context(), `UPDATE users SET last_login_at=NOW() WHERE id=$1`, uid)
		_, _ = d.DB.Pool.Exec(r.Context(), `
			INSERT INTO sessions(id, user_id, workspace_id, token_jti, session_version, client_ip, user_agent, expires_at)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8)
		`, "ses_"+uuid.NewString()[:12], uid, wid, jti, sessVer, r.RemoteAddr, r.UserAgent(), exp)
		setAuthCookie(w, r, tok, exp)
		roles, perms, canAdmin := resolveUserRBAC(r.Context(), d, uid, role)
		common.OK(w, map[string]any{
			"token": tok, "access_token": tok, "expires_at": exp,
			"user": map[string]any{
				"id": uid, "username": username, "nickname": nickname, "role": role, "status": status,
				"roles": roles, "permissions": perms, "can_access_admin": canAdmin,
				"workspace_id": wid, "workspace": map[string]any{"id": wid, "name": wsName, "role": role},
				"tier": tier, "plan_name": tier, "points_balance": pts, "credits": pts,
			},
		})
	}
}
