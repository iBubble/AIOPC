package handlers_core

import (
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/ai-opc/opc-server/internal/sms"
)

func handleLogout(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := security.ClaimsFromContext(r.Context())
		if ok && claims.ID != "" {
			var ttl time.Duration
			if claims.ExpiresAt != nil {
				ttl = time.Until(claims.ExpiresAt.Time)
			}
			_ = d.Sessions.RevokeToken(r.Context(), claims.ID, ttl)
			if d.DB != nil && d.DB.Pool != nil {
				_, _ = d.DB.Pool.Exec(r.Context(), `UPDATE sessions SET revoked=TRUE WHERE token_jti=$1`, claims.ID)
			}
		}
		clearAuthCookie(w, r)
		common.OK(w, map[string]any{"logged_out": true})
	}
}

func handleMe(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, _ := security.ClaimsFromContext(r.Context())
		// 若已有 Bearer 会话尚未写入同源 Cookie，访问 /auth/me 时顺手同步补种，使页面刷新即刻修复媒体直链预览
		if auth := strings.TrimSpace(r.Header.Get("Authorization")); strings.HasPrefix(strings.ToLower(auth), "bearer ") {
			bearerTok := strings.TrimSpace(auth[7:])
			if bearerTok != "" {
				if existing, err := r.Cookie(authCookieName); err != nil || existing.Value != bearerTok {
					exp := time.Now().Add(d.Config.JWTExpiry)
					if claims.ExpiresAt != nil {
						exp = claims.ExpiresAt.Time
					}
					setAuthCookie(w, r, bearerTok, exp)
				}
			}
		}
		roles, perms, canAdmin := resolveUserRBAC(r.Context(), d, claims.UserID, claims.Role)
		resp := map[string]any{
			"id": claims.UserID, "username": claims.Username, "nickname": claims.Username,
			"role": claims.Role, "status": "active", "workspace_id": claims.WorkspaceID,
			"roles": roles, "permissions": perms, "can_access_admin": canAdmin,
			"workspace": map[string]any{"id": claims.WorkspaceID, "name": "默认创作空间", "role": claims.Role},
			"tier":      "free", "plan_name": "free", "points_balance": int64(0), "credits": int64(0),
			"wechat_bound": false, "session_version": claims.SessionVersion,
		}
		if d.DB != nil && d.DB.Pool != nil {
			var nick, email, phone, avatar, wxOpenID, wxNick, userStatus, wsName, tier string
			var pts, quotaBytes, usedBytes int64
			var sessVer int
			var validUntil *time.Time
			err := d.DB.Pool.QueryRow(r.Context(), `
				SELECT u.nickname, u.email, u.phone, u.avatar_url, u.wechat_openid, u.wechat_nickname, u.session_version, u.status,
				       COALESCE(w.name, '默认创作空间'), COALESCE(w.storage_quota_bytes, 107374182400), COALESCE(w.storage_used_bytes, 0),
				       COALESCE(m.tier, 'free'), COALESCE(m.points_balance, 0), m.valid_until
				FROM users u
				LEFT JOIN workspaces w ON w.id = $2
				LEFT JOIN memberships m ON m.user_id = u.id
				WHERE u.id = $1
			`, claims.UserID, claims.WorkspaceID).Scan(
				&nick, &email, &phone, &avatar, &wxOpenID, &wxNick, &sessVer, &userStatus,
				&wsName, &quotaBytes, &usedBytes, &tier, &pts, &validUntil,
			)
			if err == nil {
				resp["nickname"] = nick
				resp["email"] = email
				resp["phone"] = phone
				resp["avatar_url"] = avatar
				resp["status"] = userStatus
				resp["wechat_bound"] = wxOpenID != ""
				resp["wechat_nickname"] = wxNick
				resp["session_version"] = sessVer
				resp["tier"] = tier
				resp["plan_name"] = tier
				resp["points_balance"] = pts
				resp["credits"] = pts
				resp["valid_until"] = validUntil
				resp["workspace"] = map[string]any{
					"id": claims.WorkspaceID, "name": wsName, "role": claims.Role,
					"storage_quota_bytes": quotaBytes, "storage_used_bytes": usedBytes,
				}
			}
		}
		common.OK(w, resp)
	}
}

func handleMemberProfileUpdate(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.DB == nil || d.DB.Pool == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		claims, _ := security.ClaimsFromContext(r.Context())
		var req struct {
			Nickname  *string `json:"nickname"`
			AvatarURL *string `json:"avatar_url"`
			Email     *string `json:"email"`
			Phone     *string `json:"phone"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		var curNick, curAvatar, curEmail, curPhone string
		if err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT nickname, avatar_url, email, phone FROM users WHERE id=$1
		`, claims.UserID).Scan(&curNick, &curAvatar, &curEmail, &curPhone); err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "用户不存在")
			return
		}
		if req.Nickname != nil {
			n := strings.TrimSpace(*req.Nickname)
			if n == "" || utf8.RuneCountInString(n) > 80 {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "昵称不能为空且长度须不超过 80 字")
				return
			}
			curNick = n
		}
		if req.AvatarURL != nil {
			curAvatar = strings.TrimSpace(*req.AvatarURL)
		}
		if req.Email != nil {
			curEmail = strings.TrimSpace(*req.Email)
		}
		if req.Phone != nil {
			nextPhone := strings.TrimSpace(*req.Phone)
			if nextPhone != "" {
				if !sms.IsValidPhone(nextPhone) {
					common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请输入正确的 11 位手机号码")
					return
				}
				var phoneDup bool
				if err := d.DB.Pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM users WHERE phone=$1 AND id<>$2)`, nextPhone, claims.UserID).Scan(&phoneDup); err == nil && phoneDup {
					common.Error(w, http.StatusConflict, common.CodeConflict, "该手机号已被其他账号绑定")
					return
				}
			}
			curPhone = nextPhone
		}
		if _, err := d.DB.Pool.Exec(r.Context(), `
			UPDATE users SET nickname=$2, avatar_url=$3, email=$4, phone=$5, updated_at=NOW() WHERE id=$1
		`, claims.UserID, curNick, curAvatar, curEmail, curPhone); err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "更新个人资料失败")
			return
		}
		common.OK(w, map[string]any{
			"id": claims.UserID, "nickname": curNick, "avatar_url": curAvatar,
			"email": curEmail, "phone": curPhone, "updated": true,
		})
	}
}
