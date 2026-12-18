package handlers_admin

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// coreAuditLogItem 描述管理后台操作审计日志单条记录。
type coreAuditLogItem struct {
	ID               string         `json:"id"`
	OperatorUserID   string         `json:"operator_user_id"`
	OperatorUsername string         `json:"operator_username"`
	Action           string         `json:"action"`
	ResourceType     string         `json:"resource_type"`
	ResourceID       string         `json:"resource_id"`
	Summary          string         `json:"summary"`
	Detail           map[string]any `json:"detail"`
	ClientIP         string         `json:"client_ip"`
	CreatedAt        time.Time      `json:"created_at"`
}

// coreAuditQuery 定义审计日志分页查询条件。
type coreAuditQuery struct {
	Page           int
	PageSize       int
	Offset         int
	Keyword        string
	Action         string
	ResourceType   string
	OperatorUserID string
}

// coreAuditStore 抽象审计日志写入与分页检索存储接口，便于单元测试隔离。
type coreAuditStore interface {
	InsertAudit(ctx context.Context, item coreAuditLogItem) error
	ListAudits(ctx context.Context, q coreAuditQuery) ([]coreAuditLogItem, int64, error)
}

type corePgAuditStore struct {
	pool *pgxpool.Pool
}

func coreNewAuditStore(d *common.Deps) coreAuditStore {
	if d == nil || d.DB == nil || d.DB.Pool == nil {
		return nil
	}
	return &corePgAuditStore{pool: d.DB.Pool}
}

func coreStr(s string) string {
	return strings.TrimSpace(s)
}

func coreNewID(prefix string) string {
	raw := strings.ReplaceAll(uuid.NewString(), "-", "")
	if len(raw) > 12 {
		raw = raw[:12]
	}
	return prefix + "_" + raw
}

func coreParsePagination(r *http.Request) (int, int, int) {
	page, size := common.ParsePagination(r)
	offset := (page - 1) * size
	return page, size, offset
}

func coreRequireDB(w http.ResponseWriter, d *common.Deps) bool {
	if d == nil || d.DB == nil || d.DB.Pool == nil {
		common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
		return false
	}
	return true
}

func coreClientIP(r *http.Request) string {
	if r == nil {
		return ""
	}
	ip := ""
	if xff := coreStr(r.Header.Get("X-Forwarded-For")); xff != "" {
		if idx := strings.Index(xff, ","); idx >= 0 {
			ip = coreStr(xff[:idx])
		} else {
			ip = xff
		}
	}
	if ip == "" {
		ip = coreStr(r.Header.Get("X-Real-IP"))
	}
	if ip == "" {
		ip = coreStr(r.RemoteAddr)
	}
	if len(ip) > 64 {
		ip = ip[:64]
	}
	return ip
}

func coreOperatorFromRequest(ctx context.Context, r *http.Request) (string, string) {
	if r != nil {
		if claims, ok := security.ClaimsFromContext(r.Context()); ok {
			return claims.UserID, claims.Username
		}
	}
	if ctx != nil {
		if claims, ok := security.ClaimsFromContext(ctx); ok {
			return claims.UserID, claims.Username
		}
	}
	return "system", "system"
}

func (s *corePgAuditStore) InsertAudit(ctx context.Context, item coreAuditLogItem) error {
	detailJSON := "{}"
	if len(item.Detail) > 0 {
		if b, err := json.Marshal(item.Detail); err == nil {
			detailJSON = string(b)
		}
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO admin_audit_logs(
			id, operator_user_id, operator_username, action, resource_type, resource_id, summary, detail, client_ip
		) VALUES($1, $2, $3, $4, $5, $6, $7, $8::jsonb, $9)
	`, item.ID, item.OperatorUserID, item.OperatorUsername, item.Action,
		item.ResourceType, item.ResourceID, item.Summary, detailJSON, item.ClientIP)
	return err
}

func (s *corePgAuditStore) ListAudits(ctx context.Context, q coreAuditQuery) ([]coreAuditLogItem, int64, error) {
	whereParts := make([]string, 0, 4)
	args := make([]any, 0, 6)
	addCond := func(cond string, val any) {
		args = append(args, val)
		whereParts = append(whereParts, fmt.Sprintf(cond, len(args)))
	}
	if q.Action != "" {
		addCond("action = $%d", q.Action)
	}
	if q.ResourceType != "" {
		addCond("resource_type = $%d", q.ResourceType)
	}
	if q.OperatorUserID != "" {
		addCond("operator_user_id = $%d", q.OperatorUserID)
	}
	if q.Keyword != "" {
		args = append(args, "%"+q.Keyword+"%")
		idx := len(args)
		whereParts = append(whereParts, fmt.Sprintf(
			"(operator_username ILIKE $%d OR action ILIKE $%d OR resource_id ILIKE $%d OR summary ILIKE $%d)",
			idx, idx, idx, idx,
		))
	}
	whereSQL := ""
	if len(whereParts) > 0 {
		whereSQL = " WHERE " + strings.Join(whereParts, " AND ")
	}

	var total int64
	if err := s.pool.QueryRow(ctx, "SELECT COUNT(*) FROM admin_audit_logs"+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("统计审计日志总数失败: %w", err)
	}

	limitIdx := len(args) + 1
	offsetIdx := len(args) + 2
	listArgs := append(append([]any{}, args...), q.PageSize, q.Offset)
	rows, err := s.pool.Query(ctx, fmt.Sprintf(`
		SELECT id, operator_user_id, operator_username, action, resource_type, resource_id, summary, detail, client_ip, created_at
		FROM admin_audit_logs%s
		ORDER BY created_at DESC
		LIMIT $%d OFFSET $%d
	`, whereSQL, limitIdx, offsetIdx), listArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("查询审计日志列表失败: %w", err)
	}
	defer rows.Close()

	items := make([]coreAuditLogItem, 0, q.PageSize)
	for rows.Next() {
		var it coreAuditLogItem
		var rawDetail []byte
		if err := rows.Scan(
			&it.ID, &it.OperatorUserID, &it.OperatorUsername, &it.Action,
			&it.ResourceType, &it.ResourceID, &it.Summary, &rawDetail, &it.ClientIP, &it.CreatedAt,
		); err != nil {
			return nil, 0, fmt.Errorf("读取审计日志行失败: %w", err)
		}
		it.Detail = map[string]any{}
		if len(rawDetail) > 0 {
			_ = json.Unmarshal(rawDetail, &it.Detail)
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("遍历审计日志结果失败: %w", err)
	}
	return items, total, nil
}

// coreRecordAudit 将管理后台操作审计事件持久化写入 admin_audit_logs，无库时静默跳过。
func coreRecordAudit(ctx context.Context, d *common.Deps, r *http.Request, action, resourceType, resourceID, summary string, detail map[string]any) {
	store := coreNewAuditStore(d)
	coreRecordAuditWithStore(ctx, store, r, action, resourceType, resourceID, summary, detail)
}

func coreRecordAuditWithStore(ctx context.Context, store coreAuditStore, r *http.Request, action, resourceType, resourceID, summary string, detail map[string]any) {
	if store == nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	opID, opName := coreOperatorFromRequest(ctx, r)
	if detail == nil {
		detail = map[string]any{}
	}
	err := store.InsertAudit(ctx, coreAuditLogItem{
		ID:               coreNewID("aud"),
		OperatorUserID:   opID,
		OperatorUsername: opName,
		Action:           coreStr(action),
		ResourceType:     coreStr(resourceType),
		ResourceID:       coreStr(resourceID),
		Summary:          coreStr(summary),
		Detail:           detail,
		ClientIP:         coreClientIP(r),
		CreatedAt:        time.Now(),
	})
	if err != nil {
		slog.Warn("写入管理后台操作审计日志失败", "action", action, "resource_type", resourceType, "err", err)
	}
}

func handleAdminAuditLogs(d *common.Deps) http.HandlerFunc {
	return coreHandleAdminAuditLogs(coreNewAuditStore(d))
}

func coreHandleAdminAuditLogs(store coreAuditStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		page, size, offset := coreParsePagination(r)
		if store == nil {
			common.OK(w, common.PageData{Items: []coreAuditLogItem{}, Total: 0, Page: page, PageSize: size})
			return
		}
		q := coreAuditQuery{
			Page:           page,
			PageSize:       size,
			Offset:         offset,
			Keyword:        coreStr(r.URL.Query().Get("q")),
			Action:         coreStr(r.URL.Query().Get("action")),
			ResourceType:   coreStr(r.URL.Query().Get("resource_type")),
			OperatorUserID: coreStr(r.URL.Query().Get("operator_user_id")),
		}
		items, total, err := store.ListAudits(r.Context(), q)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		common.OK(w, common.PageData{Items: items, Total: total, Page: page, PageSize: size})
	}
}
