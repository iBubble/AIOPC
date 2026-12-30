package handlers_clip_ops

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/go-chi/chi/v5"
)

func handleListClipAnalytics(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		page, size := common.ParsePagination(r)
		offset := (page - 1) * size
		platform := strings.TrimSpace(r.URL.Query().Get("platform"))
		projID := strings.TrimSpace(r.URL.Query().Get("clip_project_id"))

		where := `WHERE a.workspace_id=$1`
		args := []any{claims.WorkspaceID}
		if platform != "" {
			args = append(args, platform)
			where += ` AND a.platform=$` + strFromAny(len(args))
		}
		if projID != "" {
			args = append(args, projID)
			where += ` AND a.clip_project_id=$` + strFromAny(len(args))
		}

		var total int64
		_ = d.DB.Pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM publish_analytics a `+where, args...).Scan(&total)

		listArgs := append(args, size, offset)
		query := `
			SELECT a.id, COALESCE(a.clip_project_id,''), COALESCE(p.name,''), COALESCE(p.template_id,''), COALESCE(p.processing_mode,''),
			       COALESCE(a.asset_id,''), COALESCE(m.filename,''),
			       a.platform, a.account_name, a.post_url, a.metric_scope,
			       a.views, a.valid_views, a.watch_total_sec, a.likes, a.comments, a.shares,
			       a.revenue_amount::double precision, a.revenue_currency, a.notes,
			       COALESCE(a.ctr_rate, 0), COALESCE(a.completion_rate, 0), COALESCE(a.conversion_count, 0), COALESCE(a.diagnosis_json, '{}'::jsonb),
			       a.recorded_at, a.created_at
			FROM publish_analytics a
			LEFT JOIN clip_projects p ON p.id = a.clip_project_id
			LEFT JOIN media_assets m ON m.id = a.asset_id
			` + where + ` ORDER BY a.recorded_at DESC LIMIT $` + strFromAny(len(args)+1) + ` OFFSET $` + strFromAny(len(args)+2)

		rows, err := d.DB.Pool.Query(r.Context(), query, listArgs...)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询分发复盘列表失败")
			return
		}
		defer rows.Close()

		items := make([]map[string]any, 0)
		var sumViews, sumValid, sumWatch, sumLikes, sumComments, sumShares, sumConversions int64
		var sumCTR, sumCompletion float64
		revByCurrency := map[string]float64{}
		for rows.Next() {
			var id, cpid, pname, pTpl, pMode, aid, aName, plat, acc, urlStr, scope, curr, notes string
			var views, validV, watchS, likes, comments, shares int64
			var conversions int
			var rev, ctrRate, compRate float64
			var diagRaw []byte
			var recAt, creAt time.Time
			if err := rows.Scan(&id, &cpid, &pname, &pTpl, &pMode, &aid, &aName, &plat, &acc, &urlStr, &scope,
				&views, &validV, &watchS, &likes, &comments, &shares, &rev, &curr, &notes,
				&ctrRate, &compRate, &conversions, &diagRaw, &recAt, &creAt); err != nil {
				continue
			}
			sumViews += views
			sumValid += validV
			sumWatch += watchS
			sumLikes += likes
			sumComments += comments
			sumShares += shares
			sumConversions += int64(conversions)
			sumCTR += ctrRate
			sumCompletion += compRate
			if curr == "" {
				curr = "CNY"
			}
			revByCurrency[curr] += rev
			items = append(items, map[string]any{
				"id": id, "clip_project_id": cpid, "project_name": pname,
				"project_template_id": pTpl, "project_mode": pMode,
				"asset_id": aid, "asset_filename": aName, "asset_url": assetDownloadURL(aid),
				"platform": plat, "account_name": acc, "post_url": urlStr, "metric_scope": scope,
				"views": views, "valid_views": validV, "watch_total_sec": watchS,
				"likes": likes, "comments": comments, "shares": shares,
				"revenue_amount": rev, "revenue_currency": curr, "notes": notes,
				"ctr_rate": round3(ctrRate), "completion_rate": round3(compRate),
				"conversion_count": conversions, "diagnosis_json": unmarshalJSONOr(diagRaw, map[string]any{}),
				"recorded_at": recAt, "created_at": creAt,
			})
		}
		var avgCTR, avgComp float64
		if len(items) > 0 {
			avgCTR = round3(sumCTR / float64(len(items)))
			avgComp = round3(sumCompletion / float64(len(items)))
		}
		common.OK(w, map[string]any{
			"items": items, "total": total, "page": page, "page_size": size,
			"summary": map[string]any{
				"views": sumViews, "valid_views": sumValid, "watch_total_sec": sumWatch,
				"likes": sumLikes, "comments": sumComments, "shares": sumShares,
				"total_conversion_count": sumConversions, "avg_ctr_rate": avgCTR, "avg_completion_rate": avgComp,
				"revenue_by_currency": revByCurrency,
			},
		})
	}
}

func handleCreateClipAnalytics(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		var req struct {
			ClipProjectID   string         `json:"clip_project_id"`
			AssetID         string         `json:"asset_id"`
			Platform        string         `json:"platform"`
			AccountName     string         `json:"account_name"`
			PostURL         string         `json:"post_url"`
			MetricScope     string         `json:"metric_scope"`
			Views           int64          `json:"views"`
			ValidViews      int64          `json:"valid_views"`
			WatchTotalSec   int64          `json:"watch_total_sec"`
			Likes           int64          `json:"likes"`
			Comments        int64          `json:"comments"`
			Shares          int64          `json:"shares"`
			RevenueAmount   float64        `json:"revenue_amount"`
			RevenueCurrency string         `json:"revenue_currency"`
			CTRRate         float64        `json:"ctr_rate"`
			CompletionRate  float64        `json:"completion_rate"`
			ConversionCount int            `json:"conversion_count"`
			DiagnosisJSON   map[string]any `json:"diagnosis_json"`
			Notes           string         `json:"notes"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		req.Platform = strings.TrimSpace(req.Platform)
		if req.Platform == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "必须指定发布平台 platform")
			return
		}
		if req.CTRRate < 0 || req.CTRRate > 100 || req.CompletionRate < 0 || req.CompletionRate > 100 || req.ConversionCount < 0 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "点击率与完播率须在 0–100 之间且转化数不能为负")
			return
		}
		if req.MetricScope == "" {
			req.MetricScope = "7d"
		}
		if req.RevenueCurrency == "" {
			req.RevenueCurrency = "CNY"
		}
		var projPtr, assetPtr any
		if pid := strings.TrimSpace(req.ClipProjectID); pid != "" {
			var pExists bool
			_ = d.DB.Pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM clip_projects WHERE id=$1 AND workspace_id=$2)`, pid, claims.WorkspaceID).Scan(&pExists)
			if !pExists {
				common.Error(w, http.StatusForbidden, common.CodeForbidden, "关联的剪辑工程不存在或无权访问")
				return
			}
			projPtr = pid
		}
		if aid := strings.TrimSpace(req.AssetID); aid != "" {
			if err := verifyWorkspaceAssetIDs(r.Context(), d, claims.WorkspaceID, []string{aid}); err != nil {
				common.Error(w, http.StatusForbidden, common.CodeForbidden, err.Error())
				return
			}
			assetPtr = aid
		}
		id := newID("anl")
		_, err := d.DB.Pool.Exec(r.Context(), `
			INSERT INTO publish_analytics(id, workspace_id, clip_project_id, asset_id, platform, account_name,
				post_url, metric_scope, views, valid_views, watch_total_sec, likes, comments, shares,
				revenue_amount, revenue_currency, notes, ctr_rate, completion_rate, conversion_count, diagnosis_json)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21::jsonb)
		`, id, claims.WorkspaceID, projPtr, assetPtr, req.Platform, req.AccountName, req.PostURL, req.MetricScope,
			req.Views, req.ValidViews, req.WatchTotalSec, req.Likes, req.Comments, req.Shares,
			req.RevenueAmount, strings.ToUpper(req.RevenueCurrency), req.Notes,
			round3(req.CTRRate), round3(req.CompletionRate), req.ConversionCount, marshalJSON(req.DiagnosisJSON, "{}"))
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "登记分发复盘数据失败")
			return
		}
		common.OK(w, map[string]any{
			"id": id, "platform": req.Platform, "clip_project_id": req.ClipProjectID, "asset_id": req.AssetID,
			"account_name": req.AccountName, "post_url": req.PostURL, "metric_scope": req.MetricScope,
			"views": req.Views, "valid_views": req.ValidViews, "watch_total_sec": req.WatchTotalSec,
			"likes": req.Likes, "comments": req.Comments, "shares": req.Shares,
			"revenue_amount": req.RevenueAmount, "revenue_currency": strings.ToUpper(req.RevenueCurrency),
			"ctr_rate": round3(req.CTRRate), "completion_rate": round3(req.CompletionRate),
			"conversion_count": req.ConversionCount, "diagnosis_json": req.DiagnosisJSON, "notes": req.Notes,
		})
	}
}

func handlePatchClipAnalytics(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		id := chi.URLParam(r, "id")
		var req struct {
			AccountName     *string        `json:"account_name"`
			PostURL         *string        `json:"post_url"`
			MetricScope     *string        `json:"metric_scope"`
			Views           *int64         `json:"views"`
			ValidViews      *int64         `json:"valid_views"`
			WatchTotalSec   *int64         `json:"watch_total_sec"`
			Likes           *int64         `json:"likes"`
			Comments        *int64         `json:"comments"`
			Shares          *int64         `json:"shares"`
			RevenueAmount   *float64       `json:"revenue_amount"`
			RevenueCurrency *string        `json:"revenue_currency"`
			CTRRate         *float64       `json:"ctr_rate"`
			CompletionRate  *float64       `json:"completion_rate"`
			ConversionCount *int           `json:"conversion_count"`
			DiagnosisJSON   map[string]any `json:"diagnosis_json"`
			Notes           *string        `json:"notes"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		if (req.CTRRate != nil && (*req.CTRRate < 0 || *req.CTRRate > 100)) ||
			(req.CompletionRate != nil && (*req.CompletionRate < 0 || *req.CompletionRate > 100)) ||
			(req.ConversionCount != nil && *req.ConversionCount < 0) {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "点击率与完播率须在 0–100 之间且转化数不能为负")
			return
		}
		var diagParam any
		if req.DiagnosisJSON != nil {
			diagParam = marshalJSON(req.DiagnosisJSON, "{}")
		}
		tag, err := d.DB.Pool.Exec(r.Context(), `
			UPDATE publish_analytics
			SET account_name=COALESCE($3, account_name), post_url=COALESCE($4, post_url),
			    metric_scope=COALESCE($5, metric_scope), views=COALESCE($6, views),
			    valid_views=COALESCE($7, valid_views), watch_total_sec=COALESCE($8, watch_total_sec),
			    likes=COALESCE($9, likes), comments=COALESCE($10, comments), shares=COALESCE($11, shares),
			    revenue_amount=COALESCE($12, revenue_amount), revenue_currency=COALESCE($13, revenue_currency),
			    notes=COALESCE($14, notes), ctr_rate=COALESCE($15, ctr_rate),
			    completion_rate=COALESCE($16, completion_rate), conversion_count=COALESCE($17, conversion_count),
			    diagnosis_json=COALESCE($18::jsonb, diagnosis_json), recorded_at=NOW()
			WHERE id=$1 AND workspace_id=$2
		`, id, claims.WorkspaceID, req.AccountName, req.PostURL, req.MetricScope, req.Views,
			req.ValidViews, req.WatchTotalSec, req.Likes, req.Comments, req.Shares,
			req.RevenueAmount, req.RevenueCurrency, req.Notes, req.CTRRate, req.CompletionRate, req.ConversionCount, diagParam)
		if err != nil || tag.RowsAffected() == 0 {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "复盘记录不存在")
			return
		}
		common.OK(w, map[string]any{"id": id, "updated": true})
	}
}

func handleDeleteClipAnalytics(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		id := chi.URLParam(r, "id")
		tag, err := d.DB.Pool.Exec(r.Context(), `DELETE FROM publish_analytics WHERE id=$1 AND workspace_id=$2`, id, claims.WorkspaceID)
		if err != nil || tag.RowsAffected() == 0 {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "复盘记录不存在")
			return
		}
		common.OK(w, map[string]any{"id": id, "deleted": true})
	}
}

func buildAnalyticLineage(ctx context.Context, d *common.Deps, workspaceID, clipProjectID, assetID string) map[string]any {
	lineage := map[string]any{
		"clip_project_id": clipProjectID,
		"asset_id":        assetID,
		"lineage_edges":   []map[string]any{},
	}
	if d == nil || d.DB == nil || d.DB.Pool == nil {
		return lineage
	}
	if clipProjectID != "" {
		var pName, pMode, pStruct, pTpl, pRatio, pRes, pStatus string
		var srcRaw, cfgRaw []byte
		if d.DB.Pool.QueryRow(ctx, `
			SELECT name, processing_mode, content_structure, template_id, aspect_ratio, resolution, status, source_assets, render_config
			FROM clip_projects WHERE id=$1 AND workspace_id=$2
		`, clipProjectID, workspaceID).Scan(&pName, &pMode, &pStruct, &pTpl, &pRatio, &pRes, &pStatus, &srcRaw, &cfgRaw) == nil {
			cfg := unmarshalJSONOr(cfgRaw, map[string]any{})
			outID := strFromAny(cfg["output_asset_id"])
			cleanID := strFromAny(cfg["clean_asset_id"])
			srtID := strFromAny(cfg["srt_asset_id"])
			lineage["clip_project"] = map[string]any{
				"id": clipProjectID, "name": pName, "processing_mode": pMode, "content_structure": pStruct,
				"template_id": pTpl, "aspect_ratio": pRatio, "resolution": pRes, "status": pStatus,
				"source_assets":   unmarshalJSONOr(srcRaw, []map[string]any{}),
				"output_asset_id": outID, "output_url": assetDownloadURL(outID),
				"clean_asset_id": cleanID, "clean_url": assetDownloadURL(cleanID),
				"srt_asset_id": srtID, "srt_url": assetDownloadURL(srtID),
			}
		}
	}
	if assetID != "" {
		if ast, err := loadAsset(ctx, d, workspaceID, assetID); err == nil {
			lineage["asset"] = map[string]any{
				"id": ast.ID, "filename": ast.Filename, "asset_type": ast.AssetType,
				"source_tag": ast.SourceTag, "url": assetDownloadURL(ast.ID),
			}
		}
	}
	if assetID != "" || clipProjectID != "" {
		rows, err := d.DB.Pool.Query(ctx, `
			SELECT id, parent_asset_id, child_asset_id, edge_type, COALESCE(task_id,''), COALESCE(meta,'{}'::jsonb), created_at
			FROM asset_lineage_edges
			WHERE workspace_id=$1 AND (($2 <> '' AND (child_asset_id=$2 OR parent_asset_id=$2)) OR ($3 <> '' AND meta->>'clip_project_id'=$3))
			ORDER BY created_at DESC LIMIT 30
		`, workspaceID, assetID, clipProjectID)
		if err == nil {
			defer rows.Close()
			edges := make([]map[string]any, 0)
			for rows.Next() {
				var eid, pID, cID, eType, tID string
				var metaRaw []byte
				var creAt time.Time
				if rows.Scan(&eid, &pID, &cID, &eType, &tID, &metaRaw, &creAt) == nil {
					edges = append(edges, map[string]any{
						"id": eid, "parent_asset_id": pID, "child_asset_id": cID,
						"edge_type": eType, "task_id": tID, "meta": unmarshalJSONOr(metaRaw, map[string]any{}), "created_at": creAt,
					})
				}
			}
			lineage["lineage_edges"] = edges
		}
	}
	return lineage
}

func handleGetClipAnalytic(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		id := chi.URLParam(r, "id")
		var cpid, aid, plat, acc, urlStr, scope, curr, notes string
		var views, validV, watchS, likes, comments, shares int64
		var conversions int
		var rev, ctrRate, compRate float64
		var diagRaw []byte
		var recAt, creAt time.Time
		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT COALESCE(clip_project_id,''), COALESCE(asset_id,''), platform, account_name, post_url, metric_scope,
			       views, valid_views, watch_total_sec, likes, comments, shares, revenue_amount::double precision, revenue_currency, notes,
			       COALESCE(ctr_rate, 0), COALESCE(completion_rate, 0), COALESCE(conversion_count, 0), COALESCE(diagnosis_json, '{}'::jsonb),
			       recorded_at, created_at
			FROM publish_analytics WHERE id=$1 AND workspace_id=$2
		`, id, claims.WorkspaceID).Scan(&cpid, &aid, &plat, &acc, &urlStr, &scope, &views, &validV, &watchS, &likes, &comments, &shares,
			&rev, &curr, &notes, &ctrRate, &compRate, &conversions, &diagRaw, &recAt, &creAt)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "复盘记录不存在")
			return
		}
		common.OK(w, map[string]any{
			"id": id, "clip_project_id": cpid, "asset_id": aid, "platform": plat, "account_name": acc,
			"post_url": urlStr, "metric_scope": scope, "views": views, "valid_views": validV, "watch_total_sec": watchS,
			"likes": likes, "comments": comments, "shares": shares, "revenue_amount": rev, "revenue_currency": curr,
			"notes": notes, "ctr_rate": round3(ctrRate), "completion_rate": round3(compRate),
			"conversion_count": conversions, "diagnosis_json": unmarshalJSONOr(diagRaw, map[string]any{}),
			"lineage": buildAnalyticLineage(r.Context(), d, claims.WorkspaceID, cpid, aid), "recorded_at": recAt, "created_at": creAt,
		})
	}
}

func runClipAnalyticDiagnosis(ctx context.Context, d *common.Deps, workspaceID string, metric map[string]any, lineage map[string]any, allowExternal bool) (map[string]any, error) {
	sysPrompt := "你是顶级短视频增长策略与剪辑复盘诊断专家。请严格基于真实投放指标与剪辑工程血缘上下文输出纯 JSON 对象，不要夹杂多余解释。"
	userPrompt := fmt.Sprintf(
		"投放平台与指标：%s\n原剪辑工程与血缘上下文：%s\n\n"+
			"请严格输出以下 JSON：\n"+
			"{\"overall_score\":80,\"health_level\":\"excellent|good|warning|critical\","+
			"\"hook_diagnosis\":\"点击率与前3秒钩子诊断\",\"retention_diagnosis\":\"完播率与中段节奏诊断\","+
			"\"conversion_diagnosis\":\"互动与转化效率诊断\",\"bottleneck_stage\":\"hook|retention|conversion|none\","+
			"\"strengths\":[\"亮点\"],\"issues\":[\"问题\"],"+
			"\"action_items\":[{\"priority\":\"P0|P1\",\"target\":\"hook|pacing|subtitle|cta\",\"suggestion\":\"具体可执行修改建议\",\"expected_impact\":\"预期提升\"}],"+
			"\"next_clip_params\":{\"target_duration_sec\":30,\"content_structure\":\"golden_hook\",\"framing_mode\":\"face_track\"}}",
		marshalJSON(metric, "{}"), marshalJSON(lineage, "{}"),
	)
	raw, usedModel, engineSrc, err := runLLMChatLocalFirst(ctx, d, workspaceID, "super_agent", "qwen3.8-27b", allowExternal, []srvor.ChatMessage{
		{Role: "system", Content: sysPrompt},
		{Role: "user", Content: userPrompt},
	}, 0.3, 4096)
	if err != nil {
		return nil, fmt.Errorf("AI 复盘诊断失败: %w", err)
	}
	var diag map[string]any
	if err := json.Unmarshal([]byte(extractJSONBlock(raw)), &diag); err != nil {
		diag = map[string]any{
			"overall_score":        75,
			"health_level":         "good",
			"hook_diagnosis":       raw,
			"retention_diagnosis":  "请参考建议优化中段剪辑节奏",
			"conversion_diagnosis": "建议补充结尾行动号召",
			"bottleneck_stage":     "retention",
			"strengths":            []string{},
			"issues":               []string{},
			"action_items":         []map[string]any{},
		}
	}
	diag["model"] = defaultClipStr(usedModel, "qwen3.8-27b")
	diag["engine"] = defaultClipStr(engineSrc, "srvor_local")
	diag["diagnosed_at"] = time.Now().UTC().Format(time.RFC3339)
	return diag, nil
}

func handleDiagnoseClipAnalytic(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		id := chi.URLParam(r, "id")
		var req struct {
			UseExternal bool `json:"use_external"`
		}
		_ = common.DecodeJSON(r, &req)

		var cpid, aid, plat, acc, scope, notes string
		var views, validV, watchS, likes, comments, shares int64
		var conversions int
		var rev, ctrRate, compRate float64
		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT COALESCE(clip_project_id,''), COALESCE(asset_id,''), platform, account_name, metric_scope,
			       views, valid_views, watch_total_sec, likes, comments, shares,
			       revenue_amount::double precision, notes, COALESCE(ctr_rate, 0), COALESCE(completion_rate, 0), COALESCE(conversion_count, 0)
			FROM publish_analytics WHERE id=$1 AND workspace_id=$2
		`, id, claims.WorkspaceID).Scan(&cpid, &aid, &plat, &acc, &scope, &views, &validV, &watchS,
			&likes, &comments, &shares, &rev, &notes, &ctrRate, &compRate, &conversions)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "复盘记录不存在")
			return
		}
		metric := map[string]any{
			"platform": plat, "account_name": acc, "metric_scope": scope, "views": views, "valid_views": validV,
			"watch_total_sec": watchS, "likes": likes, "comments": comments, "shares": shares,
			"revenue_amount": rev, "ctr_rate": ctrRate, "completion_rate": compRate, "conversion_count": conversions, "notes": notes,
		}
		lineage := buildAnalyticLineage(r.Context(), d, claims.WorkspaceID, cpid, aid)
		diag, err := runClipAnalyticDiagnosis(r.Context(), d, claims.WorkspaceID, metric, lineage, req.UseExternal)
		if err != nil {
			common.Error(w, http.StatusBadGateway, common.CodeUpstream, err.Error())
			return
		}
		_, _ = d.DB.Pool.Exec(r.Context(), `UPDATE publish_analytics SET diagnosis_json=$3::jsonb WHERE id=$1 AND workspace_id=$2`,
			id, claims.WorkspaceID, marshalJSON(diag, "{}"))
		common.OK(w, map[string]any{"id": id, "diagnosis": diag, "diagnosis_json": diag, "lineage": lineage})
	}
}
