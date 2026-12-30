package common

import (
	"context"
	"net/http"
	"strings"

	"github.com/ai-opc/opc-server/internal/config"
	"github.com/ai-opc/opc-server/internal/db"
	"github.com/ai-opc/opc-server/internal/media"
	"github.com/ai-opc/opc-server/internal/points"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/ai-opc/opc-server/internal/sms"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/ai-opc/opc-server/internal/sse"
	"github.com/ai-opc/opc-server/internal/storage"
	"github.com/redis/go-redis/v9"
)

// Deps 为 4 大后端业务子包共享的只读依赖注入容器，避免循环依赖。
type Deps struct {
	Config   *config.Config
	DB       *db.Database
	Redis    *redis.Client
	Cipher   *security.Cipher
	Sessions *security.SessionManager
	RBAC     *security.RBACService
	Points   *points.Service
	SMS      *sms.Service
	SRVOR    *srvor.Client
	Storage  *storage.LocalStore
	Media    *media.Client
	SSE      *sse.Broker
	Queue    *queue.Manager
}

// CanViewCrossWorkspaceAssets 判断当前用户是否具备管理后台跨工作空间素材审查权限（admin:access + admin:assets:view）。
func CanViewCrossWorkspaceAssets(ctx context.Context, d *Deps, claims *security.Claims) bool {
	if claims == nil {
		return false
	}
	if d == nil || d.RBAC == nil {
		return strings.EqualFold(strings.TrimSpace(claims.Role), "admin")
	}
	ok, err := d.RBAC.HasAllPermissions(ctx, claims.UserID, claims.Role, "admin:access", "admin:assets:view")
	return err == nil && ok
}

// RequireAnyPermission 每次请求动态读取 Deps.RBAC，校验用户是否具备任一目标权限码。
func RequireAnyPermission(d *Deps, permCodes ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var rbac *security.RBACService
			if d != nil {
				rbac = d.RBAC
			}
			security.RequireAnyPermission(rbac, permCodes...)(next).ServeHTTP(w, r)
		})
	}
}
