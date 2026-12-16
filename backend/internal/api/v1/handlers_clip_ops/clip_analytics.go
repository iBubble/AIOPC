package handlers_clip_ops

import (
	"net/http"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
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
			SELECT a.id, COALESCE(a.clip_project_id,''), COALESCE(p.name,''), COALESCE(a.asset_id,''),
			       a.platform, a.account_name, a.post_url, a.metric_scope,
			       a.views, a.valid_views, a.watch_total_sec, a.likes, a.comments, a.shares,
			       a.revenue_amount::double precision, a.revenue_currency, a.notes, a.recorded_at, a.created_at
			FROM publish_analytics a
			LEFT JOIN clip_projects p ON p.id = a.clip_project_id
			` + where + ` ORDER BY a.recorded_at DESC LIMIT $` + strFromAny(len(args)+1) + ` OFFSET $` + strFromAny(len(args)+2)

		rows, err := d.DB.Pool.Query(r.Context(), query, listArgs...)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询分发复盘列表失败")
			return
		}
		defer rows.Close()

		items := make([]map[string]any, 0)
		var sumViews, sumValid, sumWatch, sumLikes, sumComments, sumShares int64
		revByCurrency := map[string]float64{}
		for rows.Next() {
			var id, cpid, pname, aid, plat, acc, urlStr, scope, curr, notes string
			var views, validV, watchS, likes, comments, shares int64
			var rev float64
			var recAt, creAt time.Time
			if err := rows.Scan(&id, &cpid, &pname, &aid, &plat, &acc, &urlStr, &scope,
				&views, &validV, &watchS, &likes, &comments, &shares, &rev, &curr, &notes, &recAt, &creAt); err != nil {
				continue
			}
			sumViews += views
			sumValid += validV
			sumWatch += watchS
			sumLikes += likes
			sumComments += comments
			sumShares += shares
			if curr == "" {
				curr = "CNY"
			}
			revByCurrency[curr] += rev
			items = append(items, map[string]any{
				"id": id, "clip_project_id": cpid, "project_name": pname, "asset_id": aid,
				"platform": plat, "account_name": acc, "post_url": urlStr, "metric_scope": scope,
				"views": views, "valid_views": validV, "watch_total_sec": watchS,
				"likes": likes, "comments": comments, "shares": shares,
				"revenue_amount": rev, "revenue_currency": curr, "notes": notes,
				"recorded_at": recAt, "created_at": creAt,
			})
		}
		common.OK(w, map[string]any{
			"items": items, "total": total, "page": page, "page_size": size,
			"summary": map[string]any{
				"views": sumViews, "valid_views": sumValid, "watch_total_sec": sumWatch,
				"likes": sumLikes, "comments": sumComments, "shares": sumShares,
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
			ClipProjectID   string  `json:"clip_project_id"`
			AssetID         string  `json:"asset_id"`
			Platform        string  `json:"platform"`
			AccountName     string  `json:"account_name"`
			PostURL         string  `json:"post_url"`
			MetricScope     string  `json:"metric_scope"`
			Views           int64   `json:"views"`
			ValidViews      int64   `json:"valid_views"`
			WatchTotalSec   int64   `json:"watch_total_sec"`
			Likes           int64   `json:"likes"`
			Comments        int64   `json:"comments"`
			Shares          int64   `json:"shares"`
			RevenueAmount   float64 `json:"revenue_amount"`
			RevenueCurrency string  `json:"revenue_currency"`
			Notes           string  `json:"notes"`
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
		if req.MetricScope == "" {
			req.MetricScope = "7d"
		}
		if req.RevenueCurrency == "" {
			req.RevenueCurrency = "CNY"
		}
		var projPtr, assetPtr any
		if strings.TrimSpace(req.ClipProjectID) != "" {
			projPtr = strings.TrimSpace(req.ClipProjectID)
		}
		if strings.TrimSpace(req.AssetID) != "" {
			assetPtr = strings.TrimSpace(req.AssetID)
		}
		id := newID("anl")
		_, err := d.DB.Pool.Exec(r.Context(), `
			INSERT INTO publish_analytics(id, workspace_id, clip_project_id, asset_id, platform, account_name,
				post_url, metric_scope, views, valid_views, watch_total_sec, likes, comments, shares,
				revenue_amount, revenue_currency, notes)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)
		`, id, claims.WorkspaceID, projPtr, assetPtr, req.Platform, req.AccountName, req.PostURL, req.MetricScope,
			req.Views, req.ValidViews, req.WatchTotalSec, req.Likes, req.Comments, req.Shares,
			req.RevenueAmount, strings.ToUpper(req.RevenueCurrency), req.Notes)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "登记分发复盘数据失败")
			return
		}
		common.OK(w, map[string]any{"id": id, "platform": req.Platform, "clip_project_id": req.ClipProjectID})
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
			AccountName     *string  `json:"account_name"`
			PostURL         *string  `json:"post_url"`
			MetricScope     *string  `json:"metric_scope"`
			Views           *int64   `json:"views"`
			ValidViews      *int64   `json:"valid_views"`
			WatchTotalSec   *int64   `json:"watch_total_sec"`
			Likes           *int64   `json:"likes"`
			Comments        *int64   `json:"comments"`
			Shares          *int64   `json:"shares"`
			RevenueAmount   *float64 `json:"revenue_amount"`
			RevenueCurrency *string  `json:"revenue_currency"`
			Notes           *string  `json:"notes"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		tag, err := d.DB.Pool.Exec(r.Context(), `
			UPDATE publish_analytics
			SET account_name=COALESCE($3, account_name), post_url=COALESCE($4, post_url),
			    metric_scope=COALESCE($5, metric_scope), views=COALESCE($6, views),
			    valid_views=COALESCE($7, valid_views), watch_total_sec=COALESCE($8, watch_total_sec),
			    likes=COALESCE($9, likes), comments=COALESCE($10, comments), shares=COALESCE($11, shares),
			    revenue_amount=COALESCE($12, revenue_amount), revenue_currency=COALESCE($13, revenue_currency),
			    notes=COALESCE($14, notes), recorded_at=NOW()
			WHERE id=$1 AND workspace_id=$2
		`, id, claims.WorkspaceID, req.AccountName, req.PostURL, req.MetricScope, req.Views,
			req.ValidViews, req.WatchTotalSec, req.Likes, req.Comments, req.Shares,
			req.RevenueAmount, req.RevenueCurrency, req.Notes)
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
