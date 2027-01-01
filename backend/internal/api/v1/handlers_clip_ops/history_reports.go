package handlers_clip_ops

import (
	"context"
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
		startDate := strings.TrimSpace(r.URL.Query().Get("start_date"))
		endDate := strings.TrimSpace(r.URL.Query().Get("end_date"))
		assetID := strings.TrimSpace(r.URL.Query().Get("asset_id"))

		where := `WHERE workspace_id=$1`
		args := []any{claims.WorkspaceID}
		if repType != "" && repType != "all" {
			var rTypes []string
			for _, part := range strings.Split(repType, ",") {
				if p := strings.TrimSpace(part); p != "" {
					rTypes = append(rTypes, p)
				}
			}
			if len(rTypes) == 1 {
				args = append(args, rTypes[0])
				where += ` AND report_type=$` + strFromAny(len(args))
			} else if len(rTypes) > 1 {
				args = append(args, rTypes)
				where += ` AND report_type = ANY($` + strFromAny(len(args)) + `)`
			}
		}
		if q != "" {
			args = append(args, "%"+q+"%")
			idx := strFromAny(len(args))
			where += ` AND (title ILIKE $` + idx + ` OR summary ILIKE $` + idx + ` OR ref_id ILIKE $` + idx + `)`
		}
		if startDate != "" {
			tStart, err := parseHistoryDateFilter(startDate, false)
			if err != nil {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "start_date 格式无效，请使用 YYYY-MM-DD 或 RFC3339")
				return
			}
			args = append(args, tStart)
			where += ` AND created_at >= $` + strFromAny(len(args))
		}
		if endDate != "" {
			tEnd, err := parseHistoryDateFilter(endDate, true)
			if err != nil {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "end_date 格式无效，请使用 YYYY-MM-DD 或 RFC3339")
				return
			}
			args = append(args, tEnd)
			where += ` AND created_at <= $` + strFromAny(len(args))
		}
		if assetID != "" {
			args = append(args, "%"+assetID+"%")
			idx := strFromAny(len(args))
			where += ` AND (ref_id ILIKE $` + idx + ` OR report_payload::text ILIKE $` + idx + `)`
		}
		var total int64
		_ = d.DB.Pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM history_reports `+where, args...).Scan(&total)

		listArgs := append(args, size, offset)
		rows, err := d.DB.Pool.Query(r.Context(), `
			SELECT id, report_type, ref_id, title, duration_sec, resolution, summary, created_at,
			       COALESCE(report_payload->>'generation_started_at',''),
			       COALESCE(report_payload->>'generation_finished_at',''),
			       COALESCE(report_payload->>'generation_duration_ms','')
			FROM history_reports `+where+` ORDER BY created_at DESC LIMIT $`+strFromAny(len(args)+1)+` OFFSET $`+strFromAny(len(args)+2), listArgs...)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询历史报告失败")
			return
		}
		defer rows.Close()
		items := make([]map[string]any, 0)
		for rows.Next() {
			var id, rtype, refID, title, res, summary, rawStart, rawFinish, rawDur string
			var dur float64
			var creAt time.Time
			if rows.Scan(&id, &rtype, &refID, &title, &dur, &res, &summary, &creAt, &rawStart, &rawFinish, &rawDur) == nil {
				item := map[string]any{
					"id": id, "report_type": rtype, "ref_id": refID, "title": title,
					"duration_sec": dur, "resolution": res, "summary": summary, "created_at": creAt,
				}
				attachHistoryReportTiming(item, rawStart, rawFinish, rawDur)
				items = append(items, item)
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
		edges, nodes := queryHistoryReportLineage(r.Context(), d, claims.WorkspaceID, row.RefID, row.Payload)
		out := map[string]any{
			"id": row.ID, "report_type": row.ReportType, "ref_id": row.RefID,
			"title": row.Title, "duration_sec": row.DurationSec, "resolution": row.Resolution,
			"summary": row.Summary, "report_payload": row.Payload, "created_at": row.CreatedAt,
			"lineage_edges": edges, "lineage_nodes": nodes,
		}
		attachHistoryReportTiming(out, row.Payload["generation_started_at"], row.Payload["generation_finished_at"], row.Payload["generation_duration_ms"])
		common.OK(w, out)
	}
}

func attachHistoryReportTiming(out map[string]any, rawStart, rawFinish, rawDur any) {
	if s := strFromAny(rawStart); s != "" {
		out["started_at"] = s
	}
	if f := strFromAny(rawFinish); f != "" {
		out["finished_at"] = f
	}
	if dMs := int64(floatFromAny(rawDur)); dMs > 0 {
		out["generation_duration_ms"] = dMs
	}
}

// HandleGetHistoryReportLineage GET /history/reports/{id}/lineage：查询报告关联资产血缘图谱。
func HandleGetHistoryReportLineage(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		id := chi.URLParam(r, "id")
		var refID string
		var payRaw []byte
		err := d.DB.Pool.QueryRow(r.Context(), `SELECT ref_id, report_payload FROM history_reports WHERE id=$1 AND workspace_id=$2`, id, claims.WorkspaceID).Scan(&refID, &payRaw)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "历史报告不存在")
			return
		}
		payload := unmarshalJSONOr(payRaw, map[string]any{})
		edges, nodes := queryHistoryReportLineage(r.Context(), d, claims.WorkspaceID, refID, payload)
		common.OK(w, map[string]any{
			"report_id": id, "lineage_edges": edges, "lineage_nodes": nodes,
			"edges": edges, "nodes": nodes, "total": len(edges),
		})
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

// handleExportHistoryReports 支持单条记忆文件、流式阅读版 Markdown (.md) 与智能体消费版 (.jsonl) 导出。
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
		repType := strings.TrimSpace(r.URL.Query().Get("report_type"))
		q := strings.TrimSpace(r.URL.Query().Get("q"))

		where := `WHERE workspace_id=$1`
		args := []any{claims.WorkspaceID}
		if singleID != "" {
			args = append(args, singleID)
			where += ` AND id=$` + strFromAny(len(args))
		} else if idsParam != "" {
			var validIDs []string
			for _, part := range strings.Split(idsParam, ",") {
				if p := strings.TrimSpace(part); p != "" {
					validIDs = append(validIDs, p)
				}
			}
			if len(validIDs) > 0 {
				args = append(args, validIDs)
				where += ` AND id = ANY($` + strFromAny(len(args)) + `)`
			}
		}
		if repType != "" && repType != "all" {
			var rTypes []string
			for _, part := range strings.Split(repType, ",") {
				if p := strings.TrimSpace(part); p != "" {
					rTypes = append(rTypes, p)
				}
			}
			if len(rTypes) == 1 {
				args = append(args, rTypes[0])
				where += ` AND report_type=$` + strFromAny(len(args))
			} else if len(rTypes) > 1 {
				args = append(args, rTypes)
				where += ` AND report_type = ANY($` + strFromAny(len(args)) + `)`
			}
		}
		if q != "" {
			args = append(args, "%"+q+"%")
			idx := strFromAny(len(args))
			where += ` AND (title ILIKE $` + idx + ` OR summary ILIKE $` + idx + `)`
		}
		query := `SELECT id, report_type, ref_id, title, duration_sec, resolution, summary, report_payload, created_at FROM history_reports ` + where + ` ORDER BY created_at DESC LIMIT 2000`
		rows, err := d.DB.Pool.Query(r.Context(), query, args...)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询导出报告失败")
			return
		}
		defer rows.Close()
		flusher, _ := w.(http.Flusher)

		switch format {
		case "jsonl":
			w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
			w.Header().Set("Content-Disposition", `attachment; filename="history_reports.jsonl"`)
			w.WriteHeader(http.StatusOK)
			for rows.Next() {
				var row historyReportRow
				var payRaw []byte
				if rows.Scan(&row.ID, &row.ReportType, &row.RefID, &row.Title, &row.DurationSec, &row.Resolution, &row.Summary, &payRaw, &row.CreatedAt) == nil {
					row.Payload = unmarshalJSONOr(payRaw, map[string]any{})
					if b, err := json.Marshal(row); err == nil {
						_, _ = w.Write(b)
						_, _ = w.Write([]byte("\n"))
					}
					if flusher != nil {
						flusher.Flush()
					}
				}
			}
		case "memory":
			if !rows.Next() {
				common.Error(w, http.StatusNotFound, common.CodeNotFound, "未找到可导出的记忆报告")
				return
			}
			var row historyReportRow
			var payRaw []byte
			if err := rows.Scan(&row.ID, &row.ReportType, &row.RefID, &row.Title, &row.DurationSec, &row.Resolution, &row.Summary, &payRaw, &row.CreatedAt); err != nil {
				common.Error(w, http.StatusNotFound, common.CodeNotFound, "读取记忆报告失败")
				return
			}
			row.Payload = normalizeHistoryDramaPayload(row.ReportType, unmarshalJSONOr(payRaw, map[string]any{}))
			edges, nodes := queryHistoryReportLineage(r.Context(), d, claims.WorkspaceID, row.RefID, row.Payload)
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="memory_%s.json"`, row.ID))
			enc := json.NewEncoder(w)
			enc.SetIndent("", "  ")
			_ = enc.Encode(map[string]any{
				"memory_schema": "ai-opc-memory-v2",
				"exported_at":   time.Now().Format(time.RFC3339),
				"report":        row,
				"lineage_edges": edges,
				"lineage_nodes": nodes,
			})
		default: // 流式 Markdown
			w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
			w.Header().Set("Content-Disposition", `attachment; filename="history_reports.md"`)
			w.WriteHeader(http.StatusOK)
			_, _ = fmt.Fprintf(w, "# AI-OPC 历史项目分析与短剧拆解归档报告\n\n- 导出时间：%s\n\n---\n\n", time.Now().Format("2006-01-02 15:04:05"))
			idx := 0
			for rows.Next() {
				var row historyReportRow
				var payRaw []byte
				if rows.Scan(&row.ID, &row.ReportType, &row.RefID, &row.Title, &row.DurationSec, &row.Resolution, &row.Summary, &payRaw, &row.CreatedAt) == nil {
					idx++
					row.Payload = unmarshalJSONOr(payRaw, map[string]any{})
					_, _ = fmt.Fprint(w, formatSingleHistoryMarkdown(idx, row))
					if flusher != nil {
						flusher.Flush()
					}
				}
			}
		}
	}
}

func formatSingleHistoryMarkdown(idx int, item historyReportRow) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("## %d. %s\n\n", idx, item.Title))
	sb.WriteString(fmt.Sprintf("- **报告 ID**：`%s` | **类型**：`%s` | **时长**：`%.1fs` | **分辨率**：`%s`\n", item.ID, item.ReportType, item.DurationSec, item.Resolution))
	sb.WriteString(fmt.Sprintf("- **创建时间**：%s\n", item.CreatedAt.Format(time.RFC3339)))
	sb.WriteString(fmt.Sprintf("- **核心摘要**：%s\n\n", item.Summary))
	raw, _ := json.MarshalIndent(item.Payload, "", "  ")
	sb.WriteString("```json\n")
	sb.Write(raw)
	sb.WriteString("\n```\n\n---\n\n")
	return sb.String()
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

func collectPayloadAssetIDs(refID string, payload map[string]any) []string {
	seen := map[string]bool{}
	out := make([]string, 0, 8)
	add := func(id string) {
		id = strings.TrimSpace(id)
		if strings.HasPrefix(id, "ast_") && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	add(refID)
	for _, k := range []string{"source_asset_id", "source_video_asset_id", "output_asset_id", "asset_id"} {
		add(strFromAny(payload[k]))
	}
	for _, sub := range []string{"clay_white_model", "depth"} {
		if m, ok := payload[sub].(map[string]any); ok {
			add(strFromAny(m["output_asset_id"]))
		}
	}
	return out
}

func queryHistoryReportLineage(ctx context.Context, d *common.Deps, workspaceID, refID string, payload map[string]any) ([]map[string]any, []map[string]any) {
	edges := make([]map[string]any, 0)
	nodes := make([]map[string]any, 0)
	if d == nil || d.DB == nil || d.DB.Pool == nil {
		return edges, nodes
	}
	seedIDs := collectPayloadAssetIDs(refID, payload)
	if len(seedIDs) == 0 {
		return edges, nodes
	}
	rows, err := d.DB.Pool.Query(ctx, `
		SELECT id, parent_asset_id, child_asset_id, edge_type, task_id, meta, created_at
		FROM asset_lineage_edges
		WHERE workspace_id=$1 AND (parent_asset_id = ANY($2) OR child_asset_id = ANY($2))
		ORDER BY created_at ASC LIMIT 200
	`, workspaceID, seedIDs)
	if err != nil {
		return edges, nodes
	}
	nodeIDs := map[string]bool{}
	for _, id := range seedIDs {
		nodeIDs[id] = true
	}
	for rows.Next() {
		var id, pid, cid, et, tid string
		var metaRaw []byte
		var ca time.Time
		if rows.Scan(&id, &pid, &cid, &et, &tid, &metaRaw, &ca) == nil {
			edges = append(edges, map[string]any{
				"id": id, "parent_asset_id": pid, "child_asset_id": cid,
				"edge_type": et, "task_id": tid, "meta": unmarshalJSONOr(metaRaw, map[string]any{}), "created_at": ca,
			})
			nodeIDs[pid] = true
			nodeIDs[cid] = true
		}
	}
	rows.Close()
	idsSlice := make([]string, 0, len(nodeIDs))
	for id := range nodeIDs {
		idsSlice = append(idsSlice, id)
	}
	if aRows, aErr := d.DB.Pool.Query(ctx, `
		SELECT id, asset_type, source_tag, filename, width, height, duration_sec
		FROM media_assets WHERE workspace_id=$1 AND id = ANY($2) AND deleted_at IS NULL
	`, workspaceID, idsSlice); aErr == nil {
		defer aRows.Close()
		for aRows.Next() {
			var id, at, st, fn string
			var w, h int
			var dur float64
			if aRows.Scan(&id, &at, &st, &fn, &w, &h, &dur) == nil {
				nodes = append(nodes, map[string]any{
					"id": id, "asset_type": at, "source_tag": st, "filename": fn,
					"width": w, "height": h, "duration_sec": dur,
					"url": assetDownloadURL(id), "thumbnail_url": fmt.Sprintf("/api/v1/assets/%s/download?thumb=1&inline=1", id),
				})
			}
		}
	}
	return edges, nodes
}

func parseHistoryDateFilter(raw string, endOfDay bool) (time.Time, error) {
	s := strings.TrimSpace(raw)
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, nil
	}
	if t, err := time.ParseInLocation("2006-01-02", s, time.Local); err == nil {
		if endOfDay {
			return t.Add(24*time.Hour - time.Nanosecond), nil
		}
		return t, nil
	}
	return time.Time{}, fmt.Errorf("invalid date: %s", s)
}
