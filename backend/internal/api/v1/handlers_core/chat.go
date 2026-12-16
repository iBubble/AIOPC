package handlers_core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

var validPresetModes = map[string]string{
	"deep_chat":      "你是 AI-OPC 创业谷的资深全能智能助手。请逻辑清晰、结论先行、用专业中文深入回答用户问题。",
	"task_plan":      "你是资深项目规划与拆解专家。请将用户目标拆解为可执行阶段、里程碑、交付物、风险项与优先级行动清单。",
	"content_create": "你是爆款新媒体内容创作总监。擅长短视频脚本、标题钩子、口播文案、小红书与公众号爆文创作，输出可直接落地的成品文案。",
	"doc_analysis":   "你是严谨的文档分析与信息审计专家。请基于用户提供的附件与文本，准确提炼核心要点、结构化表格、数据事实与潜在漏洞，严禁编造原文未提及信息。",
}

func normalizePresetMode(mode string) string {
	m := strings.TrimSpace(strings.ToLower(mode))
	if _, ok := validPresetModes[m]; ok {
		return m
	}
	return "deep_chat"
}

func normalizeAgentView(view string) string {
	if strings.TrimSpace(strings.ToLower(view)) == "openclaw" {
		return "openclaw"
	}
	return "super_agent"
}

func handleChatSessionsList(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.DB == nil || d.DB.Pool == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		claims, _ := security.ClaimsFromContext(r.Context())
		page, pageSize := common.ParsePagination(r)
		agentView := strings.TrimSpace(r.URL.Query().Get("agent_view"))

		where := "s.workspace_id=$1"
		args := []any{claims.WorkspaceID}
		if agentView != "" {
			where += " AND s.agent_view=$2"
			args = append(args, agentView)
		}

		var total int64
		_ = d.DB.Pool.QueryRow(r.Context(), "SELECT COUNT(*) FROM chat_sessions s WHERE "+where, args...).Scan(&total)
		limitIdx := len(args) + 1
		args = append(args, pageSize, (page-1)*pageSize)

		rows, err := d.DB.Pool.Query(r.Context(), fmt.Sprintf(`
			SELECT s.id, s.title, s.agent_view, s.preset_mode, s.model_id, s.created_at, s.updated_at,
			       (SELECT COUNT(*) FROM chat_messages m WHERE m.session_id = s.id) AS msg_count
			FROM chat_sessions s WHERE %s
			ORDER BY s.updated_at DESC LIMIT $%d OFFSET $%d
		`, where, limitIdx, limitIdx+1), args...)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询会话列表失败")
			return
		}
		defer rows.Close()

		items := make([]map[string]any, 0)
		for rows.Next() {
			var id, title, view, mode, modelID string
			var createdAt, updatedAt time.Time
			var msgCount int64
			if rows.Scan(&id, &title, &view, &mode, &modelID, &createdAt, &updatedAt, &msgCount) == nil {
				items = append(items, map[string]any{
					"id": id, "title": title, "agent_view": view, "preset_mode": mode,
					"model_id": modelID, "message_count": msgCount,
					"created_at": createdAt, "updated_at": updatedAt,
				})
			}
		}
		common.OK(w, common.PageData{Items: items, Total: total, Page: page, PageSize: pageSize})
	}
}

func handleChatSessionCreate(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.DB == nil || d.DB.Pool == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		claims, _ := security.ClaimsFromContext(r.Context())
		var req struct {
			Title      string `json:"title"`
			AgentView  string `json:"agent_view"`
			PresetMode string `json:"preset_mode"`
			ModelID    string `json:"model_id"`
		}
		_ = common.DecodeJSON(r, &req)
		title := strings.TrimSpace(req.Title)
		if title == "" {
			title = "新对话"
		}
		view := normalizeAgentView(req.AgentView)
		mode := normalizePresetMode(req.PresetMode)
		modelID := strings.TrimSpace(req.ModelID)
		if modelID == "" {
			modelID = "qwen3.8-27b"
		}
		id := "chs_" + uuid.NewString()[:12]
		now := time.Now()
		if _, err := d.DB.Pool.Exec(r.Context(), `
			INSERT INTO chat_sessions(id, workspace_id, user_id, title, agent_view, preset_mode, model_id)
			VALUES($1,$2,$3,$4,$5,$6,$7)
		`, id, claims.WorkspaceID, claims.UserID, title, view, mode, modelID); err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "创建对话会话失败")
			return
		}
		common.OK(w, map[string]any{
			"id": id, "title": title, "agent_view": view, "preset_mode": mode,
			"model_id": modelID, "created_at": now, "updated_at": now,
		})
	}
}

func handleChatSessionDelete(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.DB == nil || d.DB.Pool == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		claims, _ := security.ClaimsFromContext(r.Context())
		id := chi.URLParam(r, "id")
		tag, err := d.DB.Pool.Exec(r.Context(), `DELETE FROM chat_sessions WHERE id=$1 AND workspace_id=$2`, id, claims.WorkspaceID)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "删除会话失败")
			return
		}
		if tag.RowsAffected() == 0 {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "会话不存在")
			return
		}
		common.OK(w, map[string]any{"deleted": true, "id": id})
	}
}

func handleChatMessagesList(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.DB == nil || d.DB.Pool == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		claims, _ := security.ClaimsFromContext(r.Context())
		sessID := chi.URLParam(r, "id")
		var exists bool
		_ = d.DB.Pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM chat_sessions WHERE id=$1 AND workspace_id=$2)`, sessID, claims.WorkspaceID).Scan(&exists)
		if !exists {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "会话不存在")
			return
		}
		items := querySessionMessages(r.Context(), d, sessID)
		common.OK(w, map[string]any{"session_id": sessID, "items": items, "total": len(items)})
	}
}

func handleChatSessionExport(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.DB == nil || d.DB.Pool == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		claims, _ := security.ClaimsFromContext(r.Context())
		sessID := chi.URLParam(r, "id")
		var title, view, mode, modelID string
		var createdAt time.Time
		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT title, agent_view, preset_mode, model_id, created_at
			FROM chat_sessions WHERE id=$1 AND workspace_id=$2
		`, sessID, claims.WorkspaceID).Scan(&title, &view, &mode, &modelID, &createdAt)
		if errors.Is(err, errNoRows) {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "会话不存在")
			return
		}
		msgs := querySessionMessages(r.Context(), d, sessID)
		var b strings.Builder
		b.WriteString(fmt.Sprintf("# %s\n\n", title))
		b.WriteString(fmt.Sprintf("- **会话 ID**：`%s`\n- **模式**：`%s` / `%s`\n- **模型**：`%s`\n- **创建时间**：%s\n\n---\n\n",
			sessID, view, mode, modelID, createdAt.Format("2006-01-02 15:04:05")))
		for _, m := range msgs {
			roleLabel := "助手"
			if m["role"] == "user" {
				roleLabel = "用户"
			}
			b.WriteString(fmt.Sprintf("## %s\n\n", roleLabel))
			if rc, ok := m["reasoning_content"].(string); ok && strings.TrimSpace(rc) != "" {
				b.WriteString("<details><summary>思考过程</summary>\n\n" + rc + "\n\n</details>\n\n")
			}
			if content, ok := m["content"].(string); ok {
				b.WriteString(content + "\n\n")
			}
		}
		filename := strings.ReplaceAll(title, "/", "_") + ".md"
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename*=UTF-8''%s`, url.PathEscape(filename)))
		_, _ = w.Write([]byte(b.String()))
	}
}

func querySessionMessages(ctx context.Context, d *common.Deps, sessID string) []map[string]any {
	items := make([]map[string]any, 0)
	rows, err := d.DB.Pool.Query(ctx, `
		SELECT id, role, content, reasoning_content, attachments, status, token_usage, created_at
		FROM chat_messages WHERE session_id=$1 ORDER BY created_at ASC
	`, sessID)
	if err != nil {
		return items
	}
	defer rows.Close()
	for rows.Next() {
		var id, role, content, reasoning, status string
		var attRaw, usageRaw []byte
		var createdAt time.Time
		if rows.Scan(&id, &role, &content, &reasoning, &attRaw, &status, &usageRaw, &createdAt) == nil {
			var atts []any
			usage := map[string]any{}
			_ = json.Unmarshal(attRaw, &atts)
			_ = json.Unmarshal(usageRaw, &usage)
			if atts == nil {
				atts = []any{}
			}
			items = append(items, map[string]any{
				"id": id, "session_id": sessID, "role": role, "content": content,
				"reasoning_content": reasoning, "attachments": atts,
				"status": status, "token_usage": usage, "created_at": createdAt,
			})
		}
	}
	return items
}
