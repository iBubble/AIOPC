package handlers_core

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/ai-opc/opc-server/internal/storage"
	"github.com/go-chi/chi/v5"
)

func handleAssetSignedURL(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.DB == nil || d.DB.Pool == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		claims, _ := security.ClaimsFromContext(r.Context())
		assetID := chi.URLParam(r, "id")
		var filename, relPath, sourceTag string
		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT filename, storage_path, source_tag FROM media_assets
			WHERE id=$1 AND workspace_id=$2 AND deleted_at IS NULL
		`, assetID, claims.WorkspaceID).Scan(&filename, &relPath, &sourceTag)
		if errors.Is(err, errNoRows) {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "素材不存在")
			return
		}
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询素材路径失败")
			return
		}
		if sourceTag == "upscale_pending" || sourceTag == "upscale_rejected" {
			common.Error(w, http.StatusForbidden, common.CodeForbidden, "该视频尚未通过无水印人工验收，禁止签发公网下载直链")
			return
		}
		ttlSec, _ := strconv.Atoi(r.URL.Query().Get("ttl"))
		if ttlSec <= 0 || ttlSec > 86400 {
			ttlSec = 7200
		}
		signedURL, token, exp, err := d.Storage.SignPublicURL(relPath, filename, time.Duration(ttlSec)*time.Second)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "签发公网签名直链失败")
			return
		}
		common.OK(w, map[string]any{
			"asset_id": assetID, "url": signedURL, "signed_url": signedURL,
			"token": token, "expires_at": exp,
		})
	}
}

// checkAssetWatermarkAccess 校验无水印验收门禁：普通用户严禁访问已驳回素材，管理员可在线预览待审/隔离素材以便核查清理。
func checkAssetWatermarkAccess(sourceTag string, isInlinePreview, forceDownload, canAdminReview bool) (bool, string) {
	switch sourceTag {
	case "upscale_rejected":
		if canAdminReview && isInlinePreview && !forceDownload {
			return true, ""
		}
		return false, "该视频已被标记存在水印并隔离，禁止访问或下载"
	case "upscale_pending":
		if !isInlinePreview || forceDownload {
			return false, "该高清成片尚未通过无水印人工验收，请先在验收台播放确认无水印后再下载"
		}
	}
	return true, ""
}

func handleAssetDownload(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.DB == nil || d.DB.Pool == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		claims, ok := security.ClaimsFromContext(r.Context())
		if !ok || claims == nil {
			common.Error(w, http.StatusUnauthorized, common.CodeUnauthorized, "未认证请求")
			return
		}
		assetID := chi.URLParam(r, "id")
		canAdminView := common.CanViewCrossWorkspaceAssets(r.Context(), d, claims)

		var assetWorkspaceID, filename, mimeType, relPath, thumbPath, sourceTag string
		var err error
		if canAdminView {
			err = d.DB.Pool.QueryRow(r.Context(), `
				SELECT workspace_id, filename, mime_type, storage_path, thumbnail_path, source_tag FROM media_assets
				WHERE id=$1 AND deleted_at IS NULL
			`, assetID).Scan(&assetWorkspaceID, &filename, &mimeType, &relPath, &thumbPath, &sourceTag)
		} else {
			err = d.DB.Pool.QueryRow(r.Context(), `
				SELECT workspace_id, filename, mime_type, storage_path, thumbnail_path, source_tag FROM media_assets
				WHERE id=$1 AND workspace_id=$2 AND deleted_at IS NULL
			`, assetID, claims.WorkspaceID).Scan(&assetWorkspaceID, &filename, &mimeType, &relPath, &thumbPath, &sourceTag)
		}
		if errors.Is(err, errNoRows) {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "素材不存在")
			return
		}
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询素材失败")
			return
		}

		wantThumb, maxW := storage.ParseThumbRequest(r.URL.Query().Get("thumb"), r.URL.Query().Get("w"))
		isInlinePreview := wantThumb || r.URL.Query().Get("inline") == "1" ||
			r.URL.Query().Get("disposition") == "inline" || r.URL.Query().Get("preview_task") != ""
		forceDownload := r.URL.Query().Get("download") == "1"
		if allowed, msg := checkAssetWatermarkAccess(sourceTag, isInlinePreview, forceDownload, canAdminView); !allowed {
			common.Error(w, http.StatusForbidden, common.CodeForbidden, msg)
			return
		}

		targetRel := relPath
		serveName := filename
		customWidth := strings.TrimSpace(r.URL.Query().Get("w")) != ""
		usingPrebuiltThumb := false
		if wantThumb && !customWidth && thumbPath != "" {
			if preAbs, pErr := d.Storage.SafePath(thumbPath); pErr == nil {
				if st, stErr := os.Stat(preAbs); stErr == nil && st.Size() > 0 {
					targetRel = thumbPath
					mimeType = "image/jpeg"
					serveName = assetID + "_thumb.jpg"
					usingPrebuiltThumb = true
				}
			}
		}
		absPath, err := d.Storage.SafePath(targetRel)
		if err != nil {
			common.Error(w, http.StatusForbidden, common.CodeForbidden, err.Error())
			return
		}
		servedThumb := usingPrebuiltThumb
		if wantThumb && !usingPrebuiltThumb && storage.IsThumbnailSupportedImage(absPath, mimeType) {
			if cachedThumb, tErr := d.Storage.EnsureImageThumbnail(absPath, maxW); tErr == nil {
				absPath = cachedThumb
				mimeType = "image/jpeg"
				serveName = assetID + "_thumb.jpg"
				servedThumb = true
			}
		}
		if wantThumb && !servedThumb && storage.IsThumbnailSupportedVideo(absPath, mimeType) {
			if cachedThumb, tErr := d.Storage.EnsureVideoThumbnail(absPath, maxW); tErr == nil {
				absPath = cachedThumb
				mimeType = "image/jpeg"
				serveName = assetID + "_thumb.jpg"
				servedThumb = true
			} else if d.Media != nil {
				thumbAbs := d.Storage.ThumbnailPath(assetID)
				tCtx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
				_, mErr := d.Media.Thumbnail(tCtx, absPath, thumbAbs, 0.2, maxW)
				cancel()
				if mErr == nil {
					if st, stErr := os.Stat(thumbAbs); stErr == nil && st.Size() > 0 {
						absPath = thumbAbs
						mimeType = "image/jpeg"
						serveName = assetID + "_thumb.jpg"
						servedThumb = true
						newThumbRel := filepath.ToSlash(filepath.Join("thumbnails", filepath.Base(thumbAbs)))
						_, _ = d.DB.Pool.Exec(r.Context(), `UPDATE media_assets SET thumbnail_path=$2 WHERE id=$1 AND workspace_id=$3 AND thumbnail_path=''`, assetID, newThumbRel, assetWorkspaceID)
					}
				}
			}
			if !servedThumb {
				common.Error(w, http.StatusNotFound, common.CodeNotFound, "暂未能生成该视频的封面缩略图")
				return
			}
		}
		f, err := os.Open(absPath)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "底层存储文件不存在")
			return
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "读取文件状态失败")
			return
		}
		wantInline := servedThumb || r.URL.Query().Get("inline") == "1" || r.URL.Query().Get("disposition") == "inline"
		safeMime, disposition := resolveSafeServeHeaders(mimeType, serveName, wantInline)
		w.Header().Set("Content-Type", safeMime)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		// 带版本戳 v= 的 URL 可安全使用 1h 私有缓存；无版本戳的 URL 强制协商缓存，防止整图原位更新后读取旧缓存
		w.Header().Set("Cache-Control", resolveAssetCacheControl(r.URL.Query().Get("v")))
		w.Header().Set("Content-Disposition", fmt.Sprintf(`%s; filename*=UTF-8''%s`, disposition, url.PathEscape(filepath.Base(serveName))))
		w.Header().Set("Accept-Ranges", "bytes")
		// http.ServeContent 原生完整支持 Range 字节断点续传与视频播放器拖动
		http.ServeContent(w, r, serveName, info.ModTime(), f)
	}
}

// resolveAssetCacheControl 根据版本查询参数决定 HTTP 缓存策略：带 ?v= 允许 1 小时私有缓存，未带版本参数强制 no-cache 协商校验。
func resolveAssetCacheControl(version string) string {
	if strings.TrimSpace(version) != "" {
		return "private, max-age=3600"
	}
	return "private, no-cache"
}

// resolveSafeServeHeaders 严格拦截同源 Stored XSS：仅安全媒体 MIME 白名单允许 inline 渲染，
// 其余（尤其 text/html、image/svg+xml、javascript 等）一律强制降级为 application/octet-stream + attachment。
func resolveSafeServeHeaders(rawMime, filename string, wantInline bool) (contentType, disposition string) {
	mt := strings.ToLower(strings.TrimSpace(strings.Split(rawMime, ";")[0]))
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(filename)))
	dangerousExt := ext == ".html" || ext == ".htm" || ext == ".xhtml" || ext == ".svg" ||
		ext == ".js" || ext == ".mjs" || ext == ".xml" || ext == ".exe" || ext == ".sh"
	safeInline := false
	if !dangerousExt {
		switch {
		case mt == "image/png" || mt == "image/jpeg" || mt == "image/jpg" || mt == "image/webp" || mt == "image/gif" || mt == "image/bmp" || mt == "application/pdf":
			safeInline = true
		case strings.HasPrefix(mt, "video/") || strings.HasPrefix(mt, "audio/"):
			safeInline = true
		}
	}
	if !safeInline {
		return "application/octet-stream", "attachment"
	}
	if wantInline {
		return mt, "inline"
	}
	return mt, "attachment"
}

func handleAssetsBatchZIP(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.DB == nil || d.DB.Pool == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		claims, _ := security.ClaimsFromContext(r.Context())
		var req struct {
			AssetIDs  []string `json:"asset_ids"`
			ProjectID string   `json:"project_id"`
			Category  string   `json:"category"`
			ZipName   string   `json:"zip_name"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		if len(req.AssetIDs) == 0 && strings.TrimSpace(req.ProjectID) == "" && strings.TrimSpace(req.Category) == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请指定 asset_ids、project_id 或 category")
			return
		}

		where := []string{"workspace_id=$1", "deleted_at IS NULL", "source_tag NOT IN ('upscale_pending','upscale_rejected')"}
		args := []any{claims.WorkspaceID}
		idx := 2
		if len(req.AssetIDs) > 0 {
			where = append(where, fmt.Sprintf("id = ANY($%d)", idx))
			args = append(args, req.AssetIDs)
			idx++
		}
		if p := strings.TrimSpace(req.ProjectID); p != "" {
			where = append(where, fmt.Sprintf("project_id=$%d", idx))
			args = append(args, p)
			idx++
		}
		if c := strings.TrimSpace(req.Category); c != "" && c != "all" {
			if c == "ecommerce" {
				where = append(where, "source_tag='ecommerce'")
			} else {
				where = append(where, fmt.Sprintf("asset_type=$%d", idx))
				args = append(args, c)
			}
		}

		rows, err := d.DB.Pool.Query(r.Context(), `
			SELECT id, asset_type, category_slot, filename, storage_path
			FROM media_assets WHERE `+strings.Join(where, " AND ")+` ORDER BY created_at DESC LIMIT 500
		`, args...)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询打包素材失败")
			return
		}
		defer rows.Close()

		entries := make([]storage.ZipEntry, 0)
		usedNames := map[string]int{}
		for rows.Next() {
			var id, assetType, slot, filename, relPath string
			if rows.Scan(&id, &assetType, &slot, &filename, &relPath) != nil {
				continue
			}
			absPath, err := d.Storage.SafePath(relPath)
			if err != nil {
				continue
			}
			if _, err := os.Stat(absPath); err != nil {
				continue
			}
			cat := slot
			if cat == "" {
				cat = assetType
			}
			key := cat + "/" + filename
			if n := usedNames[key]; n > 0 {
				ext := filepath.Ext(filename)
				filename = strings.TrimSuffix(filename, ext) + fmt.Sprintf("_%d%s", n, ext)
			}
			usedNames[key]++
			entries = append(entries, storage.ZipEntry{Category: cat, Name: filename, AbsPath: absPath})
		}
		if len(entries) == 0 {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "未找到可打包下载的有效素材文件")
			return
		}

		zipName := strings.TrimSpace(req.ZipName)
		if zipName == "" {
			zipName = fmt.Sprintf("opc_assets_%s.zip", time.Now().Format("20060102_150405"))
		}
		if !strings.HasSuffix(strings.ToLower(zipName), ".zip") {
			zipName += ".zip"
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename*=UTF-8''%s`, url.PathEscape(zipName)))
		_ = d.Storage.StreamCategoryZIP(w, entries)
	}
}

func handleAssetDelete(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.DB == nil || d.DB.Pool == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		claims, _ := security.ClaimsFromContext(r.Context())
		assetID := chi.URLParam(r, "id")
		var relPath, thumbPath string
		var fileSize int64
		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT storage_path, thumbnail_path, file_size FROM media_assets
			WHERE id=$1 AND workspace_id=$2 AND deleted_at IS NULL
		`, assetID, claims.WorkspaceID).Scan(&relPath, &thumbPath, &fileSize)
		if errors.Is(err, errNoRows) {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "素材不存在")
			return
		}
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询素材失败")
			return
		}

		force := r.URL.Query().Get("force") == "true" || r.URL.Query().Get("force") == "1"
		if !force {
			refs := checkAssetReferences(r.Context(), d, assetID)
			if len(refs) > 0 {
				common.WriteJSON(w, http.StatusConflict, common.Envelope{
					Code:    common.CodeConflict,
					Data:    map[string]any{"asset_id": assetID, "references": refs},
					Message: "该素材正被其他业务记录引用，如需强制删除请传入 force=true",
				})
				return
			}
		}

		if _, err := d.DB.Pool.Exec(r.Context(), `UPDATE media_assets SET deleted_at=NOW(), updated_at=NOW() WHERE id=$1 AND workspace_id=$2`, assetID, claims.WorkspaceID); err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "删除素材记录失败")
			return
		}
		_, _ = d.DB.Pool.Exec(r.Context(), `UPDATE workspaces SET storage_used_bytes=GREATEST(storage_used_bytes-$2, 0), updated_at=NOW() WHERE id=$1`, claims.WorkspaceID, fileSize)

		if absPath, err := d.Storage.SafePath(relPath); err == nil {
			_ = os.Remove(absPath)
		}
		if thumbPath != "" {
			if absThumb, err := d.Storage.SafePath(thumbPath); err == nil {
				_ = os.Remove(absThumb)
			}
		}
		common.OK(w, map[string]any{"deleted": true, "id": assetID, "freed_bytes": fileSize})
	}
}

func checkAssetReferences(ctx context.Context, d *common.Deps, assetID string) map[string]int64 {
	queries := map[string]string{
		"ecommerce_projects":  `SELECT COUNT(*) FROM ecommerce_projects WHERE master_asset_id=$1`,
		"avatar_custom_roles": `SELECT COUNT(*) FROM avatar_custom_roles WHERE asset_id=$1`,
		"voice_profiles":      `SELECT COUNT(*) FROM voice_profiles WHERE sample_asset_id=$1`,
		"motion_templates":    `SELECT COUNT(*) FROM motion_templates WHERE source_video_asset_id=$1 OR output_asset_id=$1`,
		"generation_tasks":    `SELECT COUNT(*) FROM generation_tasks WHERE output_asset_id=$1`,
		"drama_projects":      `SELECT COUNT(*) FROM drama_projects WHERE source_asset_id=$1`,
		"publish_tasks":       `SELECT COUNT(*) FROM publish_tasks WHERE source_asset_id=$1 OR rendered_asset_id=$1`,
		"character_catalog":   `SELECT COUNT(*) FROM character_catalog WHERE meta->>'asset_id'=$1 OR image_path LIKE '%/api/v1/assets/' || $1 || '/%'`,
		"clip_projects":       `SELECT COUNT(*) FROM clip_projects WHERE source_assets::text LIKE '%' || $1 || '%'`,
		"director_packs":      `SELECT COUNT(*) FROM director_packs WHERE assets_manifest::text LIKE '%' || $1 || '%'`,
	}
	refs := map[string]int64{}
	for name, sqlStr := range queries {
		var cnt int64
		if err := d.DB.Pool.QueryRow(ctx, sqlStr, assetID).Scan(&cnt); err == nil && cnt > 0 {
			refs[name] = cnt
		}
	}
	return refs
}
