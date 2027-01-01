package handlers_core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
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
	Meta                 map[string]any `json:"meta"`
	URL                  string         `json:"url"`
	DownloadURL          string         `json:"download_url"`
	ThumbnailURL         string         `json:"thumbnail_url,omitempty"`
	StartedAt            *time.Time     `json:"started_at,omitempty"`
	FinishedAt           *time.Time     `json:"finished_at,omitempty"`
	GenerationDurationMs *int64         `json:"generation_duration_ms,omitempty"`
	CreatedAt            time.Time      `json:"created_at"`
	UpdatedAt            time.Time      `json:"updated_at"`
}

func resolveAssetVersionMs(meta map[string]any, sourceTag string, createdAt, updatedAt time.Time) int64 {
	if raw, ok := meta["updated_at"]; ok && raw != nil {
		switch x := raw.(type) {
		case int64:
			if x > 0 {
				return x
			}
		case int:
			if x > 0 {
				return int64(x)
			}
		case float64:
			if x > 0 {
				return int64(x)
			}
		case json.Number:
			if v, err := x.Int64(); err == nil && v > 0 {
				return v
			}
		case string:
			if v, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64); err == nil && v > 0 {
				return v
			}
		}
	}
	if !updatedAt.IsZero() && (sourceTag == "grid_storyboard" || updatedAt.Sub(createdAt) > time.Second) {
		return updatedAt.UnixMilli()
	}
	return 0
}

func hydrateAssetURLs(a *assetRecord) {
	a.Category = a.AssetType
	a.Source = a.SourceTag
	a.Size = a.FileSize
	a.Duration = a.DurationSec
	a.DownloadURL = fmt.Sprintf("/api/v1/assets/%s/download", a.ID)
	verMs := resolveAssetVersionMs(a.Meta, a.SourceTag, a.CreatedAt, a.UpdatedAt)
	if verMs > 0 {
		a.URL = fmt.Sprintf("/api/v1/assets/%s/download?inline=1&v=%d", a.ID, verMs)
	} else {
		a.URL = fmt.Sprintf("/api/v1/assets/%s/download?inline=1", a.ID)
	}
	if a.ThumbnailPath != "" || a.AssetType == "image" || a.AssetType == "video" {
		if verMs > 0 {
			a.ThumbnailURL = fmt.Sprintf("/api/v1/assets/%s/download?thumb=1&inline=1&v=%d", a.ID, verMs)
		} else {
			a.ThumbnailURL = fmt.Sprintf("/api/v1/assets/%s/download?thumb=1&inline=1", a.ID)
		}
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
			where = append(where, fmt.Sprintf("(filename ILIKE $%d OR id ILIKE $%d)", idx, idx))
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
			       category_slot, checksum_sha256, meta, created_at, updated_at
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
				&a.CategorySlot, &a.Checksum, &metaRaw, &a.CreatedAt, &a.UpdatedAt,
			); err == nil {
				a.Meta = map[string]any{}
				_ = json.Unmarshal(metaRaw, &a.Meta)
				hydrateAssetURLs(&a)
				populateAssetTimingFromMeta(&a)
				items = append(items, a)
			}
		}
		enrichAssetsTimingFromTasks(r.Context(), d, claims.WorkspaceID, items)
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

		var ecomProjects, quotaBytes, dbSharedVoices, dbSystemVoices int64
		_ = d.DB.Pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM ecommerce_projects WHERE workspace_id=$1`, claims.WorkspaceID).Scan(&ecomProjects)
		_ = d.DB.Pool.QueryRow(r.Context(), `SELECT COALESCE(storage_quota_bytes, 107374182400) FROM workspaces WHERE id=$1`, claims.WorkspaceID).Scan(&quotaBytes)
		_ = d.DB.Pool.QueryRow(r.Context(), `
			SELECT COUNT(*) FILTER (WHERE workspace_id=$1 OR source<>'system'),
			       COUNT(*) FILTER (WHERE workspace_id IS NULL AND source='system')
			FROM voice_profiles WHERE workspace_id IS NULL OR workspace_id=$1
		`, claims.WorkspaceID).Scan(&dbSharedVoices, &dbSystemVoices)

		extSharedVoices := countCatalogItemsJSON(d, "shared_voices.json")
		presetSystemVoices := countCatalogItemsJSON(d, "preset_voices.json")
		sharedVoiceCount := dbSharedVoices + extSharedVoices
		systemVoiceCount := dbSystemVoices + presetSystemVoices

		common.OK(w, map[string]any{
			"total_assets":        total,
			"video_count":         videos,
			"video_hd_count":      hdVideos,
			"image_count":         images,
			"audio_count":         audios,
			"voice_count":         sharedVoiceCount + systemVoiceCount,
			"shared_voice_count":  sharedVoiceCount,
			"system_voice_count":  systemVoiceCount,
			"ecommerce_images":    ecomImages,
			"ecommerce_projects":  ecomProjects,
			"storage_used_bytes":  totalBytes,
			"storage_quota_bytes": quotaBytes,
		})
	}
}

func countCatalogItemsJSON(d *common.Deps, filename string) int64 {
	var candidates []string
	if d != nil && d.Config != nil && d.Config.AssetsDir != "" {
		candidates = append(candidates, filepath.Join(d.Config.AssetsDir, "catalog", filename))
	}
	candidates = append(candidates, filepath.Join("assets", "catalog", filename), filepath.Join("..", "assets", "catalog", filename))
	for _, p := range candidates {
		raw, err := os.ReadFile(p)
		if err != nil || len(raw) == 0 {
			continue
		}
		var wrap struct {
			Items []json.RawMessage `json:"items"`
		}
		if json.Unmarshal(raw, &wrap) == nil && len(wrap.Items) > 0 {
			return int64(len(wrap.Items))
		}
	}
	return 0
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
			       category_slot, checksum_sha256, meta, created_at, updated_at
			FROM media_assets WHERE id=$1 AND workspace_id=$2 AND deleted_at IS NULL
		`, assetID, claims.WorkspaceID).Scan(
			&a.ID, &a.WorkspaceID, &a.UserID, &a.AssetType, &a.SourceTag, &a.Filename, &a.MimeType, &a.FileSize,
			&a.StoragePath, &a.ThumbnailPath, &a.Width, &a.Height, &a.DurationSec, &a.FPS, &a.ProjectID,
			&a.CategorySlot, &a.Checksum, &metaRaw, &a.CreatedAt, &a.UpdatedAt,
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
		populateAssetTimingFromMeta(&a)
		tmp := []assetRecord{a}
		enrichAssetsTimingFromTasks(r.Context(), d, claims.WorkspaceID, tmp)
		common.OK(w, tmp[0])
	}
}

func parseAssetMetaTime(meta map[string]any, keys ...string) *time.Time {
	for _, k := range keys {
		raw, ok := meta[k]
		if !ok || raw == nil {
			continue
		}
		if s, okStr := raw.(string); okStr {
			s = strings.TrimSpace(s)
			if s == "" {
				continue
			}
			for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
				if t, err := time.Parse(layout, s); err == nil {
					return &t
				}
			}
		}
	}
	return nil
}

func parseAssetMetaInt64(raw any) (int64, bool) {
	switch x := raw.(type) {
	case int64:
		return x, true
	case int:
		return int64(x), true
	case float64:
		return int64(x), true
	case json.Number:
		v, err := x.Int64()
		return v, err == nil
	case string:
		v, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		return v, err == nil
	}
	return 0, false
}

func populateAssetTimingFromMeta(a *assetRecord) {
	if a == nil || len(a.Meta) == 0 {
		return
	}
	if a.StartedAt == nil {
		a.StartedAt = parseAssetMetaTime(a.Meta, "generation_started_at", "started_at")
	}
	if a.FinishedAt == nil {
		a.FinishedAt = parseAssetMetaTime(a.Meta, "generation_finished_at", "finished_at")
	}
	if a.GenerationDurationMs == nil {
		if dur, ok := parseAssetMetaInt64(a.Meta["generation_duration_ms"]); ok && dur >= 0 {
			a.GenerationDurationMs = &dur
		}
	}
}

func enrichAssetsTimingFromTasks(ctx context.Context, d *common.Deps, wsID string, items []assetRecord) {
	if d == nil || d.DB == nil || d.DB.Pool == nil || len(items) == 0 {
		return
	}
	assetIDs := make([]string, 0, len(items))
	taskIDSet := make(map[string]struct{})
	needIdx := make([]int, 0, len(items))
	for i := range items {
		a := &items[i]
		if a.SourceTag == "upload" || (a.StartedAt != nil && a.GenerationDurationMs != nil) {
			continue
		}
		needIdx = append(needIdx, i)
		assetIDs = append(assetIDs, a.ID)
		if tid := strings.TrimSpace(a.ProjectID); tid != "" {
			taskIDSet[tid] = struct{}{}
		}
		if a.Meta != nil {
			if s, ok := a.Meta["task_id"].(string); ok && strings.TrimSpace(s) != "" {
				taskIDSet[strings.TrimSpace(s)] = struct{}{}
			}
		}
	}
	if len(needIdx) == 0 {
		return
	}
	taskIDs := make([]string, 0, len(taskIDSet))
	for id := range taskIDSet {
		taskIDs = append(taskIDs, id)
	}
	rows, err := d.DB.Pool.Query(ctx, `
		SELECT id, COALESCE(output_asset_id,''), status, started_at, finished_at, active_started_at, COALESCE(active_duration_ms, 0)
		FROM generation_tasks
		WHERE workspace_id=$1 AND (output_asset_id = ANY($2) OR id = ANY($3))
		ORDER BY created_at DESC
	`, wsID, assetIDs, taskIDs)
	if err != nil {
		return
	}
	defer rows.Close()
	type taskTiming struct {
		startedAt, finishedAt *time.Time
		durMs                 int64
	}
	byAsset, byTask := make(map[string]taskTiming), make(map[string]taskTiming)
	now := time.Now()
	for rows.Next() {
		var id, outID, st string
		var sAt, fAt, aAt *time.Time
		var aDur int64
		if rows.Scan(&id, &outID, &st, &sAt, &fAt, &aAt, &aDur) == nil {
			tt := taskTiming{startedAt: sAt, finishedAt: fAt, durMs: queue.ComputeGenerationDurationMs(st, aDur, aAt, now)}
			if _, ok := byTask[id]; !ok {
				byTask[id] = tt
			}
			if outID != "" {
				if _, ok := byAsset[outID]; !ok {
					byAsset[outID] = tt
				}
			}
		}
	}
	for _, i := range needIdx {
		a := &items[i]
		tt, ok := byAsset[a.ID]
		if !ok && a.Meta != nil {
			if s, okStr := a.Meta["task_id"].(string); okStr {
				tt, ok = byTask[strings.TrimSpace(s)]
			}
		}
		if !ok && strings.TrimSpace(a.ProjectID) != "" {
			tt, ok = byTask[strings.TrimSpace(a.ProjectID)]
		}
		if !ok {
			continue
		}
		if a.StartedAt == nil && tt.startedAt != nil {
			a.StartedAt = tt.startedAt
		}
		if a.FinishedAt == nil && tt.finishedAt != nil {
			a.FinishedAt = tt.finishedAt
		}
		if a.GenerationDurationMs == nil && (tt.durMs > 0 || tt.startedAt != nil) {
			dVal := tt.durMs
			a.GenerationDurationMs = &dVal
		}
	}
}
