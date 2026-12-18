package handlers_admin

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/go-chi/chi/v5"
)

func resHandleListMediaAssets(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		page, size := resParsePagination(r)
		if !resHasDB(d) {
			common.OK(w, common.PageData{Items: []map[string]any{}, Total: 0, Page: page, PageSize: size})
			return
		}
		assetType := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("asset_type")))
		if assetType == "" {
			assetType = strings.ToLower(strings.TrimSpace(r.URL.Query().Get("category")))
		}
		sourceTag := strings.TrimSpace(r.URL.Query().Get("source_tag"))
		if sourceTag == "" {
			sourceTag = strings.TrimSpace(r.URL.Query().Get("source"))
		}
		wsID := strings.TrimSpace(r.URL.Query().Get("workspace_id"))
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		likeQ := ""
		if q != "" {
			likeQ = "%" + q + "%"
		}

		var total int64
		if err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT COUNT(*)
			FROM media_assets ma
			LEFT JOIN users u ON u.id = ma.user_id
			WHERE ma.deleted_at IS NULL
			  AND ($1='' OR ma.asset_type=$1)
			  AND ($2='' OR ma.source_tag=$2)
			  AND ($3='' OR ma.workspace_id=$3)
			  AND ($4='' OR ma.filename ILIKE $4 OR ma.id ILIKE $4 OR COALESCE(u.username,'') ILIKE $4)
		`, assetType, sourceTag, wsID, likeQ).Scan(&total); err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "统计全站媒体素材总数失败")
			return
		}

		rows, err := d.DB.Pool.Query(r.Context(), `
			SELECT ma.id, ma.workspace_id, ma.user_id, COALESCE(u.username,''),
			       ma.asset_type, ma.source_tag, ma.filename, ma.mime_type, ma.file_size,
			       ma.thumbnail_path, ma.width, ma.height, ma.duration_sec, ma.created_at,
			       (SELECT COUNT(*) FROM generation_tasks gt WHERE gt.output_asset_id = ma.id) +
			       (SELECT COUNT(*) FROM ecommerce_projects ep WHERE ep.master_asset_id = ma.id) AS ref_count
			FROM media_assets ma
			LEFT JOIN users u ON u.id = ma.user_id
			WHERE ma.deleted_at IS NULL
			  AND ($1='' OR ma.asset_type=$1)
			  AND ($2='' OR ma.source_tag=$2)
			  AND ($3='' OR ma.workspace_id=$3)
			  AND ($4='' OR ma.filename ILIKE $4 OR ma.id ILIKE $4 OR COALESCE(u.username,'') ILIKE $4)
			ORDER BY ma.created_at DESC
			LIMIT $5 OFFSET $6
		`, assetType, sourceTag, wsID, likeQ, size, (page-1)*size)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询全站媒体素材失败")
			return
		}
		defer rows.Close()

		items := make([]map[string]any, 0)
		for rows.Next() {
			var id, wID, uID, uName, aType, sTag, fn, mime, thumbPath string
			var fSize, refCount int64
			var width, height int
			var dur float64
			var createdAt time.Time
			if rows.Scan(&id, &wID, &uID, &uName, &aType, &sTag, &fn, &mime, &fSize,
				&thumbPath, &width, &height, &dur, &createdAt, &refCount) == nil {
				thumbURL := ""
				if thumbPath != "" || aType == "image" || aType == "video" {
					thumbURL = fmt.Sprintf("/api/v1/assets/%s/download?thumb=1&inline=1", id)
				}
				items = append(items, map[string]any{
					"id": id, "workspace_id": wID, "user_id": uID, "username": uName,
					"asset_type": aType, "source_tag": sTag, "filename": fn, "mime_type": mime,
					"file_size": fSize, "width": width, "height": height, "duration_sec": dur,
					"url":           fmt.Sprintf("/api/v1/assets/%s/download?inline=1", id),
					"thumbnail_url": thumbURL, "ref_count": refCount, "created_at": createdAt,
				})
			}
		}
		common.OK(w, common.PageData{Items: items, Total: total, Page: page, PageSize: size})
	}
}

func resCheckMediaReferences(ctx context.Context, d *common.Deps, assetID string) map[string]int64 {
	queries := map[string]string{
		"generation_tasks":    `SELECT COUNT(*) FROM generation_tasks WHERE output_asset_id=$1`,
		"ecommerce_projects":  `SELECT COUNT(*) FROM ecommerce_projects WHERE master_asset_id=$1`,
		"avatar_custom_roles": `SELECT COUNT(*) FROM avatar_custom_roles WHERE asset_id=$1`,
		"voice_profiles":      `SELECT COUNT(*) FROM voice_profiles WHERE sample_asset_id=$1`,
		"motion_templates":    `SELECT COUNT(*) FROM motion_templates WHERE source_video_asset_id=$1 OR output_asset_id=$1`,
	}
	refs := map[string]int64{}
	for name, sqlStr := range queries {
		var cnt int64
		if d.DB.Pool.QueryRow(ctx, sqlStr, assetID).Scan(&cnt) == nil && cnt > 0 {
			refs[name] = cnt
		}
	}
	return refs
}

func resHandleDeleteMediaAsset(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(chi.URLParam(r, "id"))
		if id == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少媒体素材 ID")
			return
		}
		if !resRequireDB(w, d) {
			return
		}
		var wsID, relPath, thumbPath string
		var fileSize int64
		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT workspace_id, storage_path, thumbnail_path, file_size
			FROM media_assets
			WHERE id=$1 AND deleted_at IS NULL
		`, id).Scan(&wsID, &relPath, &thumbPath, &fileSize)
		if err != nil {
			if resIsNoRows(err) {
				common.Error(w, http.StatusNotFound, common.CodeNotFound, "媒体素材不存在或已被删除")
				return
			}
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询媒体素材失败")
			return
		}

		force := r.URL.Query().Get("force") == "1" || strings.EqualFold(r.URL.Query().Get("force"), "true")
		if !force {
			if refs := resCheckMediaReferences(r.Context(), d, id); len(refs) > 0 {
				common.WriteJSON(w, http.StatusConflict, common.Envelope{
					Code:    common.CodeConflict,
					Data:    map[string]any{"asset_id": id, "references": refs},
					Message: "该媒体素材正被生成任务或业务项目引用，如需强制清理请传入 force=1",
				})
				return
			}
		}

		if _, err := d.DB.Pool.Exec(r.Context(), `
			UPDATE media_assets SET deleted_at=NOW(), updated_at=NOW() WHERE id=$1
		`, id); err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "删除媒体素材失败")
			return
		}
		_, _ = d.DB.Pool.Exec(r.Context(), `
			UPDATE workspaces SET storage_used_bytes=GREATEST(storage_used_bytes-$2, 0), updated_at=NOW() WHERE id=$1
		`, wsID, fileSize)

		if d.Storage != nil {
			if relPath != "" {
				if absPath, sErr := d.Storage.SafePath(relPath); sErr == nil {
					_ = os.Remove(absPath)
				}
			}
			if thumbPath != "" {
				if absThumb, sErr := d.Storage.SafePath(thumbPath); sErr == nil {
					_ = os.Remove(absThumb)
				}
			}
		}
		resRecordAudit(r.Context(), d, r, "assets.media.delete", "media_asset", id, "清理全站媒体素材: "+id, map[string]any{
			"workspace_id": wsID, "force": force, "freed_bytes": fileSize,
		})
		common.OK(w, map[string]any{"deleted": true, "id": id, "freed_bytes": fileSize})
	}
}
