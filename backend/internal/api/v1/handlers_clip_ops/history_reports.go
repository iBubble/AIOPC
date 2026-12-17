package handlers_clip_ops

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/go-chi/chi/v5"
)

type historyReportRow struct {
	ID          string         `json:"id"`
	ReportType  string         `json:"report_type"`
	RefID       string         `json:"ref_id"`
	Title       string         `json:"title"`
	DurationSec float64        `json:"duration_sec"`
	Resolution  string         `json:"resolution"`
	Summary     string         `json:"summary"`
	Payload     map[string]any `json:"report_payload"`
	CreatedAt   time.Time      `json:"created_at"`
}

func handleListHistoryReports(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		page, size := common.ParsePagination(r)
		offset := (page - 1) * size
		repType := strings.TrimSpace(r.URL.Query().Get("report_type"))
		q := strings.TrimSpace(r.URL.Query().Get("q"))

		where := `WHERE workspace_id=$1`
		args := []any{claims.WorkspaceID}
		if repType != "" {
			args = append(args, repType)
			where += ` AND report_type=$` + strFromAny(len(args))
		}
		if q != "" {
			args = append(args, "%"+q+"%")
			where += ` AND (title ILIKE $` + strFromAny(len(args)) + ` OR summary ILIKE $` + strFromAny(len(args)) + `)`
		}
		var total int64
		_ = d.DB.Pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM history_reports `+where, args...).Scan(&total)

		listArgs := append(args, size, offset)
		rows, err := d.DB.Pool.Query(r.Context(), `
			SELECT id, report_type, ref_id, title, duration_sec, resolution, summary, created_at
			FROM history_reports `+where+` ORDER BY created_at DESC LIMIT $`+strFromAny(len(args)+1)+` OFFSET $`+strFromAny(len(args)+2), listArgs...)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询历史报告失败")
			return
		}
		defer rows.Close()
		items := make([]map[string]any, 0)
		for rows.Next() {
			var id, rtype, refID, title, res, summary string
			var dur float64
			var creAt time.Time
			if rows.Scan(&id, &rtype, &refID, &title, &dur, &res, &summary, &creAt) == nil {
				items = append(items, map[string]any{
					"id": id, "report_type": rtype, "ref_id": refID, "title": title,
					"duration_sec": dur, "resolution": res, "summary": summary, "created_at": creAt,
				})
			}
		}
		common.OK(w, common.PageData{Items: items, Total: total, Page: page, PageSize: size})
	}
}

func handleGetHistoryReport(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		id := chi.URLParam(r, "id")
		var row historyReportRow
		var payRaw []byte
		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT id, report_type, ref_id, title, duration_sec, resolution, summary, report_payload, created_at
			FROM history_reports WHERE id=$1 AND workspace_id=$2
		`, id, claims.WorkspaceID).Scan(&row.ID, &row.ReportType, &row.RefID, &row.Title, &row.DurationSec, &row.Resolution, &row.Summary, &payRaw, &row.CreatedAt)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "历史报告不存在")
			return
		}
		row.Payload = normalizeHistoryDramaPayload(row.ReportType, unmarshalJSONOr(payRaw, map[string]any{}))
		common.OK(w, row)
	}
}

// normalizeHistoryDramaPayload 对历史项目中归档的短剧拆解报告统一 director_thinking / character_bible / storyboard 字段。
func normalizeHistoryDramaPayload(reportType string, payload map[string]any) map[string]any {
	if payload == nil {
		return map[string]any{}
	}
	if reportType != "drama_decompose" && payload["character_bible"] == nil && payload["storyboard"] == nil {
		return payload
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return payload
	}
	var parsed dramaDecomposeJSON
	if json.Unmarshal(raw, &parsed) != nil {
		return payload
	}
	if len(parsed.CharacterBible) > 0 || len(parsed.Storyboard) > 0 || parsed.DirectorThinking != nil {
		normalizeDramaDecomposePayload(&parsed, strFromAny(payload["title"]), intFromAny(payload["target_segment_sec"]))
		payload["director_thinking"] = parsed.DirectorThinking
		payload["character_bible"] = parsed.CharacterBible
		payload["storyboard"] = parsed.Storyboard
	}
	return payload
}

func handleDeleteHistoryReport(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		id := chi.URLParam(r, "id")
		tag, err := d.DB.Pool.Exec(r.Context(), `DELETE FROM history_reports WHERE id=$1 AND workspace_id=$2`, id, claims.WorkspaceID)
		if err != nil || tag.RowsAffected() == 0 {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "历史报告不存在")
			return
		}
		common.OK(w, map[string]any{"id": id, "deleted": true})
	}
}

// handleExportHistoryReports 支持单条记忆文件、阅读版 Markdown (.md) 与智能体消费版 (.jsonl) 导出。
func handleExportHistoryReports(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
		if format == "" {
			format = "md"
		}
		singleID := strings.TrimSpace(r.URL.Query().Get("id"))
		idsParam := strings.TrimSpace(r.URL.Query().Get("ids"))

		query := `SELECT id, report_type, ref_id, title, duration_sec, resolution, summary, report_payload, created_at FROM history_reports WHERE workspace_id=$1`
		args := []any{claims.WorkspaceID}
		if singleID != "" {
			query += ` AND id=$2`
			args = append(args, singleID)
		} else if idsParam != "" {
			idList := strings.Split(idsParam, ",")
			query += ` AND id = ANY($2)`
			args = append(args, idList)
		}
		query += ` ORDER BY created_at DESC LIMIT 500`

		rows, err := d.DB.Pool.Query(r.Context(), query, args...)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询导出报告失败")
			return
		}
		defer rows.Close()
		list := make([]historyReportRow, 0)
		for rows.Next() {
			var row historyReportRow
			var payRaw []byte
			if rows.Scan(&row.ID, &row.ReportType, &row.RefID, &row.Title, &row.DurationSec, &row.Resolution, &row.Summary, &payRaw, &row.CreatedAt) == nil {
				row.Payload = unmarshalJSONOr(payRaw, map[string]any{})
				list = append(list, row)
			}
		}

		switch format {
		case "jsonl":
			w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
			w.Header().Set("Content-Disposition", `attachment; filename="history_reports.jsonl"`)
			_, _ = w.Write([]byte(formatHistoryJSONL(list)))
		case "memory":
			if len(list) == 0 {
				common.Error(w, http.StatusNotFound, common.CodeNotFound, "未找到可导出的记忆报告")
				return
			}
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="memory_%s.json"`, list[0].ID))
			enc := json.NewEncoder(w)
			enc.SetIndent("", "  ")
			_ = enc.Encode(map[string]any{
				"memory_schema": "ai-opc-memory-v1",
				"exported_at":   time.Now().Format(time.RFC3339),
				"report":        list[0],
			})
		default: // md
			w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
			w.Header().Set("Content-Disposition", `attachment; filename="history_reports.md"`)
			_, _ = w.Write([]byte(formatHistoryMarkdown(list)))
		}
	}
}

func formatHistoryMarkdown(list []historyReportRow) string {
	var sb strings.Builder
	sb.WriteString("# AI-OPC 历史项目分析与短剧拆解归档报告\n\n")
	sb.WriteString(fmt.Sprintf("- 导出时间：%s\n- 记录总数：%d\n\n---\n\n", time.Now().Format("2006-01-02 15:04:05"), len(list)))
	for i, item := range list {
		sb.WriteString(fmt.Sprintf("## %d. %s\n\n", i+1, item.Title))
		sb.WriteString(fmt.Sprintf("- **报告 ID**：`%s` | **类型**：`%s` | **时长**：`%.1fs` | **分辨率**：`%s`\n", item.ID, item.ReportType, item.DurationSec, item.Resolution))
		sb.WriteString(fmt.Sprintf("- **创建时间**：%s\n", item.CreatedAt.Format(time.RFC3339)))
		sb.WriteString(fmt.Sprintf("- **核心摘要**：%s\n\n", item.Summary))
		raw, _ := json.MarshalIndent(item.Payload, "", "  ")
		sb.WriteString("```json\n")
		sb.Write(raw)
		sb.WriteString("\n```\n\n---\n\n")
	}
	return sb.String()
}

func formatHistoryJSONL(list []historyReportRow) string {
	var sb strings.Builder
	for _, item := range list {
		b, err := json.Marshal(item)
		if err != nil {
			continue
		}
		sb.Write(b)
		sb.WriteByte('\n')
	}
	return sb.String()
}
