package security

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
)

type ctxKey string

const claimsContextKey ctxKey = "opc_auth_claims"

// WithClaims 将已认证载荷注入请求上下文（亦供单元测试使用）。
func WithClaims(ctx context.Context, claims *Claims) context.Context {
	return context.WithValue(ctx, claimsContextKey, claims)
}

// ClaimsFromContext 从请求上下文读取当前登录用户载荷。
func ClaimsFromContext(ctx context.Context) (*Claims, bool) {
	v, ok := ctx.Value(claimsContextKey).(*Claims)
	return v, ok && v != nil
}

func extractToken(r *http.Request) string {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	// 兼容浏览器原生 EventSource SSE 通过 Query 传 token
	if q := strings.TrimSpace(r.URL.Query().Get("token")); q != "" {
		return q
	}
	// 兼容浏览器原生 <img>/<video>/<audio> 通过同源 HttpOnly Cookie 携带 opc_token
	if c, err := r.Cookie("opc_token"); err == nil {
		if v := strings.TrimSpace(c.Value); v != "" {
			return v
		}
	}
	return ""
}

func writeAuthError(w http.ResponseWriter, status, code int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"code":    code,
		"data":    nil,
		"message": msg,
	})
}

// AuthMiddleware 强制校验登录态并写入 Claims。
func AuthMiddleware(sm *SessionManager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := extractToken(r)
			if token == "" {
				writeAuthError(w, http.StatusUnauthorized, 40101, "未登录或缺少访问令牌")
				return
			}
			claims, err := sm.VerifyToken(r.Context(), token)
			if err != nil {
				writeAuthError(w, http.StatusUnauthorized, 40101, "会话已失效，请重新登录")
				return
			}
			next.ServeHTTP(w, r.WithContext(WithClaims(r.Context(), claims)))
		})
	}
}

// RequireRole 基于 RBAC 校验当前登录用户是否具备允许角色（如 admin）。
func RequireRole(allowedRoles ...string) func(http.Handler) http.Handler {
	allowed := make(map[string]struct{}, len(allowedRoles))
	for _, role := range allowedRoles {
		allowed[strings.ToLower(role)] = struct{}{}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, ok := ClaimsFromContext(r.Context())
			if !ok {
				writeAuthError(w, http.StatusUnauthorized, 40101, "未认证请求")
				return
			}
			if _, pass := allowed[strings.ToLower(claims.Role)]; !pass {
				writeAuthError(w, http.StatusForbidden, 40301, "权限不足，该操作仅限授权角色执行")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
