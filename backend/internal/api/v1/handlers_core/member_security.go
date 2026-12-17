package handlers_core

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/jackc/pgx/v5"
)

func handleMemberPasswordChange(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.DB == nil || d.DB.Pool == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		claims, _ := security.ClaimsFromContext(r.Context())
		var req struct {
			CurrentPassword string `json:"current_password"`
			OldPassword     string `json:"old_password"`
			NewPassword     string `json:"new_password"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		oldPwd := req.CurrentPassword
		if oldPwd == "" {
			oldPwd = req.OldPassword
		}
		if oldPwd == "" || req.NewPassword == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请提供当前密码与新密码")
			return
		}
		if oldPwd == req.NewPassword {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "新密码不能与当前密码相同")
			return
		}
		newHash, err := security.HashPassword(req.NewPassword)
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			return
		}

		var curHash string
		if err := d.DB.Pool.QueryRow(r.Context(), `SELECT password_hash FROM users WHERE id=$1`, claims.UserID).Scan(&curHash); err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "用户不存在")
			return
		}
		if !security.VerifyPassword(oldPwd, curHash) {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "当前密码不正确")
			return
		}

		var newVer int
		tx, err := d.DB.Pool.Begin(r.Context())
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "开启事务失败")
			return
		}
		defer func() { _ = tx.Rollback(r.Context()) }()
		if err := tx.QueryRow(r.Context(), `
			UPDATE users SET password_hash=$2, session_version=session_version+1, updated_at=NOW()
			WHERE id=$1 RETURNING session_version
		`, claims.UserID, newHash).Scan(&newVer); err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "更新密码失败")
			return
		}
		if _, err := tx.Exec(r.Context(), `UPDATE sessions SET revoked=TRUE WHERE user_id=$1 AND revoked=FALSE`, claims.UserID); err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "吊销历史会话失败")
			return
		}
		if err := tx.Commit(r.Context()); err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "提交密码变更失败")
			return
		}
		// 强制提升 Redis 会话版本并吊销当前令牌，实现全端立即踢下线
		_ = d.Sessions.BumpSessionVersion(r.Context(), claims.UserID, newVer)
		if claims.ID != "" {
			_ = d.Sessions.RevokeToken(r.Context(), claims.ID, 24*time.Hour)
		}
		clearAuthCookie(w, r)
		common.OK(w, map[string]any{
			"password_updated": true,
			"session_version":  newVer,
			"relogin_required": true,
			"message":          "密码已修改，全端历史会话已立即失效，请重新登录",
		})
	}
}

func handleMemberOverview(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.DB == nil || d.DB.Pool == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		claims, _ := security.ClaimsFromContext(r.Context())
		ctx := r.Context()

		var assetTotal, videoCount, imageCount, audioCount, assetBytes int64
		_ = d.DB.Pool.QueryRow(ctx, `
			SELECT COUNT(*),
			       COUNT(*) FILTER (WHERE asset_type='video'),
			       COUNT(*) FILTER (WHERE asset_type='image'),
			       COUNT(*) FILTER (WHERE asset_type='audio'),
			       COALESCE(SUM(file_size), 0)
			FROM media_assets WHERE workspace_id=$1 AND deleted_at IS NULL
		`, claims.WorkspaceID).Scan(&assetTotal, &videoCount, &imageCount, &audioCount, &assetBytes)

		var taskTotal, taskRunning, taskCompleted, taskFailed int64
		_ = d.DB.Pool.QueryRow(ctx, `
			SELECT COUNT(*),
			       COUNT(*) FILTER (WHERE status IN ('queued','running','segmented','pending_review')),
			       COUNT(*) FILTER (WHERE status='completed'),
			       COUNT(*) FILTER (WHERE status='failed')
			FROM generation_tasks WHERE workspace_id=$1
		`, claims.WorkspaceID).Scan(&taskTotal, &taskRunning, &taskCompleted, &taskFailed)

		var chatSessions, ecomProjects, activeSessions int64
		_ = d.DB.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM chat_sessions WHERE workspace_id=$1`, claims.WorkspaceID).Scan(&chatSessions)
		_ = d.DB.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM ecommerce_projects WHERE workspace_id=$1`, claims.WorkspaceID).Scan(&ecomProjects)
		_ = d.DB.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM sessions WHERE user_id=$1 AND revoked=FALSE AND expires_at>NOW()`, claims.UserID).Scan(&activeSessions)

		var tier string
		var pointsBalance, pointsUsed, quotaBytes int64
		var validUntil *time.Time
		_ = d.DB.Pool.QueryRow(ctx, `
			SELECT COALESCE(m.tier,'free'), COALESCE(m.points_balance,0), COALESCE(m.points_total_used,0),
			       m.valid_until, COALESCE(w.storage_quota_bytes, 107374182400)
			FROM workspaces w
			LEFT JOIN memberships m ON m.user_id = $1
			WHERE w.id = $2
		`, claims.UserID, claims.WorkspaceID).Scan(&tier, &pointsBalance, &pointsUsed, &validUntil, &quotaBytes)

		// 近 7 日任务消耗趋势（供前端真实渲染折线/柱状图，替代假数据）
		dailyTrend := make([]map[string]any, 0, 7)
		dayCounts := map[string][2]int64{}
		if dRows, err := d.DB.Pool.Query(ctx, `
			SELECT to_char(created_at AT TIME ZONE 'Asia/Shanghai', 'YYYY-MM-DD') AS day,
			       COUNT(*),
			       COUNT(*) FILTER (WHERE status='completed')
			FROM generation_tasks
			WHERE workspace_id=$1 AND created_at >= NOW() - INTERVAL '7 days'
			GROUP BY 1 ORDER BY 1 ASC
		`, claims.WorkspaceID); err == nil {
			for dRows.Next() {
				var day string
				var cnt, done int64
				if dRows.Scan(&day, &cnt, &done) == nil {
					dayCounts[day] = [2]int64{cnt, done}
				}
			}
			dRows.Close()
		}
		loc := time.FixedZone("CST", 8*3600)
		today := time.Now().In(loc)
		for offset := 6; offset >= 0; offset-- {
			dStr := today.AddDate(0, 0, -offset).Format("2006-01-02")
			pair := dayCounts[dStr]
			dailyTrend = append(dailyTrend, map[string]any{
				"date": dStr, "label": dStr[5:], "tasks": pair[0], "completed": pair[1], "count": pair[0],
			})
		}

		// 按模块聚合真实调用分布
		moduleBreakdown := make([]map[string]any, 0)
		if mRows, err := d.DB.Pool.Query(ctx, `
			SELECT module, COUNT(*) FROM generation_tasks
			WHERE workspace_id=$1 GROUP BY module ORDER BY COUNT(*) DESC LIMIT 12
		`, claims.WorkspaceID); err == nil {
			for mRows.Next() {
				var mod string
				var cnt int64
				if mRows.Scan(&mod, &cnt) == nil {
					moduleBreakdown = append(moduleBreakdown, map[string]any{"module": mod, "count": cnt})
				}
			}
			mRows.Close()
		}

		common.OK(w, map[string]any{
			"workspace_id":        claims.WorkspaceID,
			"tier":                tier,
			"points_balance":      pointsBalance,
			"points_total_used":   pointsUsed,
			"valid_until":         validUntil,
			"storage_used_bytes":  assetBytes,
			"storage_quota_bytes": quotaBytes,
			"assets": map[string]int64{
				"total": assetTotal, "video": videoCount, "image": imageCount, "audio": audioCount,
			},
			"tasks": map[string]int64{
				"total": taskTotal, "running": taskRunning, "completed": taskCompleted, "failed": taskFailed,
			},
			"chat_sessions":      chatSessions,
			"ecommerce_projects": ecomProjects,
			"active_sessions":    activeSessions,
			"daily_trend":        dailyTrend,
			"module_breakdown":   moduleBreakdown,
		})
	}
}

func seedActivationCodes(ctx context.Context, d *common.Deps) {
	if d.DB == nil || d.DB.Pool == nil {
		return
	}
	seeds := []struct {
		id, code, tier string
		days           int
		points         int64
	}{
		{"act_seed_pro30", "OPC-PRO-2026-30D", "pro", 30, 3000},
		{"act_seed_studio90", "OPC-STUDIO-2026-90D", "studio", 90, 12000},
		{"act_seed_ent365", "OPC-ENT-2026-365D", "enterprise", 365, 60000},
		{"act_seed_pts5000", "OPC-POINTS-5000", "pro", 15, 5000},
	}
	for _, s := range seeds {
		_, _ = d.DB.Pool.Exec(ctx, `
			INSERT INTO activation_codes(id, code, tier, duration_days, bonus_points, status)
			VALUES($1, $2, $3, $4, $5, 'unused')
			ON CONFLICT (code) DO NOTHING
		`, s.id, s.code, s.tier, s.days, s.points)
	}
}

func tierRank(tier string) int {
	switch strings.ToLower(tier) {
	case "enterprise":
		return 4
	case "studio":
		return 3
	case "pro":
		return 2
	default:
		return 1
	}
}

var errNoRows = pgx.ErrNoRows
