package handlers_core

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/go-chi/chi/v5"
)

type assetRecord struct {
	ID            string         `json:"id"`
	WorkspaceID   string         `json:"workspace_id"`
	UserID        string         `json:"user_id"`
	AssetType     string         `json:"asset_type"`
	Category      string         `json:"category"`
	SourceTag     string         `json:"source_tag"`
	Source        string         `json:"source"`
	Filename      string         `json:"filename"`
	MimeType      string         `json:"mime_type"`
	FileSize      int64          `json:"file_size"`
	Size          int64          `json:"size"`
	StoragePath   string         `json:"storage_path"`
	ThumbnailPath string         `json:"thumbnail_path"`
	Width         int            `json:"width"`
	Height        int            `json:"height"`
	DurationSec   float64        `json:"duration_sec"`
	Duration      float64        `json:"duration"`
	FPS           float64        `json:"fps"`
	ProjectID     string         `json:"project_id"`
	CategorySlot  string         `json:"category_slot"`
	Checksum      string         `json:"checksum_sha256"`
	Meta          map[string]any `json:"meta"`
	URL           string         `json:"url"`
	DownloadURL   string         `json:"download_url"`
	ThumbnailURL  string         `json:"thumbnail_url,omitempty"`
	CreatedAt     time.Time      `json:"created_at"`
}

func hydrateAssetURLs(a *assetRecord) {
	a.Category = a.AssetType
	a.Source = a.SourceTag
	a.Size = a.FileSize
	a.Duration = a.DurationSec
	a.DownloadURL = fmt.Sprintf("/api/v1/assets/%s/download", a.ID)
	a.URL = fmt.Sprintf("/api/v1/assets/%s/download?inline=1", a.ID)
	if a.ThumbnailPath != "" || a.AssetType == "image" || a.AssetType == "video" {
		a.ThumbnailURL = fmt.Sprintf("/api/v1/assets/%s/download?thumb=1&inline=1", a.ID)
	}
}

func handleAssetsList(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.DB == nil || d.DB.Pool == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		claims, _ := security.ClaimsFromContext(r.Context())
		page, pageSize := common.ParsePagination(r)
		category := strings.TrimSpace(strings.ToLower(r.URL.Query().Get("category")))
		source := strings.TrimSpace(r.URL.Query().Get("source"))
		if source == "" {
			source = strings.TrimSpace(r.URL.Query().Get("source_tag"))
		}
		projectID := strings.TrimSpace(r.URL.Query().Get("project_id"))
		keyword := strings.TrimSpace(r.URL.Query().Get("q"))
		if keyword == "" {
			keyword = strings.TrimSpace(r.URL.Query().Get("keyword"))
		}

		// 强制过滤尚未通过无水印验收的高清待审/已驳回资产，彻底堵死从素材库绕过门禁的漏洞
		where := []string{"workspace_id=$1", "deleted_at IS NULL", "source_tag NOT IN ('upscale_pending','upscale_rejected')"}
		args := []any{claims.WorkspaceID}
		idx := 2
		if category != "" && category != "all" {
			if category == "ecommerce" {
				where = append(where, fmt.Sprintf("source_tag=$%d", idx))
				args = append(args, "ecommerce")
				idx++
			} else {
				where = append(where, fmt.Sprintf("asset_type=$%d", idx))
				args = append(args, category)
				idx++
			}
		}
		if source != "" && source != "all" {
			where = append(where, fmt.Sprintf("source_tag=$%d", idx))
			args = append(args, source)
			idx++
		}
		if projectID != "" {
			where = append(where, fmt.Sprintf("project_id=$%d", idx))
			args = append(args, projectID)
			idx++
		}
		if keyword != "" {
			where = append(where, fmt.Sprintf("filename ILIKE $%d", idx))
			args = append(args, "%"+keyword+"%")
			idx++
		}
		cond := strings.Join(where, " AND ")

		var total int64
		if err := d.DB.Pool.QueryRow(r.Context(), "SELECT COUNT(*) FROM media_assets WHERE "+cond, args...).Scan(&total); err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "统计素材总数失败")
			return
		}

		args = append(args, pageSize, (page-1)*pageSize)
		query := fmt.Sprintf(`
			SELECT id, workspace_id, user_id, asset_type, source_tag, filename, mime_type, file_size,
			       storage_path, thumbnail_path, width, height, duration_sec, fps, project_id,
			       category_slot, checksum_sha256, meta, created_at
			FROM media_assets WHERE %s
			ORDER BY created_at DESC LIMIT $%d OFFSET $%d
		`, cond, idx, idx+1)
		rows, err := d.DB.Pool.Query(r.Context(), query, args...)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询素材列表失败")
			return
		}
		defer rows.Close()

		items := make([]assetRecord, 0)
		for rows.Next() {
			var a assetRecord
			var metaRaw []byte
			if err := rows.Scan(
				&a.ID, &a.WorkspaceID, &a.UserID, &a.AssetType, &a.SourceTag, &a.Filename, &a.MimeType, &a.FileSize,
				&a.StoragePath, &a.ThumbnailPath, &a.Width, &a.Height, &a.DurationSec, &a.FPS, &a.ProjectID,
				&a.CategorySlot, &a.Checksum, &metaRaw, &a.CreatedAt,
			); err == nil {
				a.Meta = map[string]any{}
				_ = json.Unmarshal(metaRaw, &a.Meta)
				hydrateAssetURLs(&a)
				items = append(items, a)
			}
		}
		common.OK(w, common.PageData{Items: items, Total: total, Page: page, PageSize: pageSize})
	}
}

func handleAssetsStats(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.DB == nil || d.DB.Pool == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		claims, _ := security.ClaimsFromContext(r.Context())
		var total, videos, hdVideos, images, audios, ecomImages, totalBytes int64
		_ = d.DB.Pool.QueryRow(r.Context(), `
			SELECT COUNT(*),
			       COUNT(*) FILTER (WHERE asset_type='video'),
			       COUNT(*) FILTER (WHERE asset_type='video' AND source_tag='upscale_hd'),
			       COUNT(*) FILTER (WHERE asset_type='image'),
			       COUNT(*) FILTER (WHERE asset_type='audio'),
			       COUNT(*) FILTER (WHERE source_tag='ecommerce'),
			       COALESCE(SUM(file_size), 0)
			FROM media_assets WHERE workspace_id=$1 AND deleted_at IS NULL AND source_tag NOT IN ('upscale_pending','upscale_rejected')
		`, claims.WorkspaceID).Scan(&total, &videos, &hdVideos, &images, &audios, &ecomImages, &totalBytes)

		var ecomProjects, quotaBytes int64
		_ = d.DB.Pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM ecommerce_projects WHERE workspace_id=$1`, claims.WorkspaceID).Scan(&ecomProjects)
		_ = d.DB.Pool.QueryRow(r.Context(), `SELECT COALESCE(storage_quota_bytes, 107374182400) FROM workspaces WHERE id=$1`, claims.WorkspaceID).Scan(&quotaBytes)

		common.OK(w, map[string]any{
			"total_assets":        total,
			"video_count":         videos,
			"video_hd_count":      hdVideos,
			"image_count":         images,
			"audio_count":         audios,
			"ecommerce_images":    ecomImages,
			"ecommerce_projects":  ecomProjects,
			"storage_used_bytes":  totalBytes,
			"storage_quota_bytes": quotaBytes,
		})
	}
}

func handleAssetDetail(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.DB == nil || d.DB.Pool == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		claims, _ := security.ClaimsFromContext(r.Context())
		assetID := chi.URLParam(r, "id")
		var a assetRecord
		var metaRaw []byte
		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT id, workspace_id, user_id, asset_type, source_tag, filename, mime_type, file_size,
			       storage_path, thumbnail_path, width, height, duration_sec, fps, project_id,
			       category_slot, checksum_sha256, meta, created_at
			FROM media_assets WHERE id=$1 AND workspace_id=$2 AND deleted_at IS NULL
		`, assetID, claims.WorkspaceID).Scan(
			&a.ID, &a.WorkspaceID, &a.UserID, &a.AssetType, &a.SourceTag, &a.Filename, &a.MimeType, &a.FileSize,
			&a.StoragePath, &a.ThumbnailPath, &a.Width, &a.Height, &a.DurationSec, &a.FPS, &a.ProjectID,
			&a.CategorySlot, &a.Checksum, &metaRaw, &a.CreatedAt,
		)
		if errors.Is(err, errNoRows) {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "素材不存在或无权访问")
			return
		}
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询素材详情失败")
			return
		}
		a.Meta = map[string]any{}
		_ = json.Unmarshal(metaRaw, &a.Meta)
		hydrateAssetURLs(&a)
		common.OK(w, a)
	}
}
