package handlers_core

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/ai-opc/opc-server/internal/storage"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

const maxDirectUploadBytes = 50 << 20 // 小文件直传上限 50MB

// allowedUploadExtensions 严格限定允许上传的安全文件扩展名白名单，彻底拦截 .exe/.html/.svg/.js 等高危文件。
var allowedUploadExtensions = map[string]struct{}{
	// 图片
	".png": {}, ".jpg": {}, ".jpeg": {}, ".webp": {}, ".gif": {}, ".bmp": {},
	// 视频
	".mp4": {}, ".mov": {}, ".webm": {}, ".mkv": {}, ".avi": {}, ".m4v": {},
	// 音频
	".mp3": {}, ".wav": {}, ".flac": {}, ".ogg": {}, ".m4a": {}, ".aac": {},
	// 文档 / 字幕 / 压缩包
	".pdf": {}, ".txt": {}, ".md": {}, ".csv": {}, ".json": {},
	".docx": {}, ".doc": {}, ".xlsx": {}, ".pptx": {},
	".srt": {}, ".vtt": {}, ".ass": {}, ".zip": {},
}

func validateUploadFilename(filename string) error {
	name := strings.TrimSpace(filename)
	if name == "" {
		return fmt.Errorf("文件名不能为空")
	}
	ext := strings.ToLower(filepath.Ext(name))
	if ext == "" {
		return fmt.Errorf("不支持无扩展名的文件上传，请上传常见图片/音视频/文档/字幕/压缩包")
	}
	if _, ok := allowedUploadExtensions[ext]; !ok {
		return fmt.Errorf("不支持上传 %s 类型文件，仅允许安全的图片/音视频/文档/字幕/压缩包格式", ext)
	}
	return nil
}

func sanitizeUploadedMime(mimeType, filename string) string {
	mt := strings.ToLower(strings.TrimSpace(strings.Split(mimeType, ";")[0]))
	if mt == "" || mt == "text/html" || mt == "application/xhtml+xml" || mt == "image/svg+xml" ||
		mt == "application/javascript" || mt == "text/javascript" || mt == "application/x-javascript" ||
		mt == "text/xml" || mt == "application/xml" {
		switch strings.ToLower(filepath.Ext(filename)) {
		case ".png":
			return "image/png"
		case ".jpg", ".jpeg":
			return "image/jpeg"
		case ".webp":
			return "image/webp"
		case ".gif":
			return "image/gif"
		case ".mp4", ".m4v":
			return "video/mp4"
		case ".mov":
			return "video/quicktime"
		case ".webm":
			return "video/webm"
		case ".mp3":
			return "audio/mpeg"
		case ".wav":
			return "audio/wav"
		case ".pdf":
			return "application/pdf"
		default:
			return "application/octet-stream"
		}
	}
	return mt
}

func handleUploadInit(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, _ := security.ClaimsFromContext(r.Context())
		var req struct {
			UploadID  string `json:"upload_id"`
			Filename  string `json:"filename"`
			Size      int64  `json:"size"`
			MimeType  string `json:"mime_type"`
			Category  string `json:"category"`
			ChunkSize int64  `json:"chunk_size"`
		}
		if err := common.DecodeJSON(r, &req); err != nil || strings.TrimSpace(req.Filename) == "" || req.Size <= 0 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请提供合法的 filename 与 size")
			return
		}
		if err := validateUploadFilename(req.Filename); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			return
		}
		req.MimeType = sanitizeUploadedMime(req.MimeType, req.Filename)
		if strings.TrimSpace(req.UploadID) != "" {
			if existing, err := d.Storage.GetUploadSession(req.UploadID); err == nil && existing.WorkspaceID == claims.WorkspaceID && existing.TotalSize == req.Size {
				common.OK(w, existing)
				return
			}
		}
		sess, err := d.Storage.InitChunkUpload(claims.WorkspaceID, req.Filename, req.MimeType, req.Category, req.Size, req.ChunkSize)
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			return
		}
		common.OK(w, sess)
	}
}

func handleUploadChunk(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, _ := security.ClaimsFromContext(r.Context())
		uploadID := chi.URLParam(r, "upload_id")
		sess, err := d.Storage.GetUploadSession(uploadID)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "上传会话不存在")
			return
		}
		if sess.WorkspaceID != claims.WorkspaceID {
			common.Error(w, http.StatusForbidden, common.CodeForbidden, "无权操作其他工作空间的上传会话")
			return
		}
		idx, err := strconv.Atoi(chi.URLParam(r, "index"))
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "无效分片序号")
			return
		}
		defer r.Body.Close()
		if err := d.Storage.SaveChunk(uploadID, idx, io.LimitReader(r.Body, 25<<20)); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			return
		}
		common.OK(w, map[string]any{"upload_id": uploadID, "chunk_index": idx, "uploaded": true})
	}
}

func handleUploadComplete(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, _ := security.ClaimsFromContext(r.Context())
		uploadID := chi.URLParam(r, "upload_id")
		preSess, err := d.Storage.GetUploadSession(uploadID)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "上传会话不存在")
			return
		}
		if preSess.WorkspaceID != claims.WorkspaceID {
			common.Error(w, http.StatusForbidden, common.CodeForbidden, "无权完成其他工作空间的上传会话")
			return
		}
		if err := validateUploadFilename(preSess.Filename); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			return
		}
		sess, relPath, absPath, totalSize, sha, err := d.Storage.CompleteChunkUpload(uploadID)
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			return
		}
		asset := registerUploadedAsset(r.Context(), d, claims, sess.Filename, sess.MimeType, sess.Category, relPath, absPath, totalSize, sha)
		common.OK(w, asset)
	}
}

func handleUploadDirect(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, _ := security.ClaimsFromContext(r.Context())
		r.Body = http.MaxBytesReader(w, r.Body, maxDirectUploadBytes+1<<20)
		if err := r.ParseMultipartForm(16 << 20); err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "too large") {
				common.Error(w, http.StatusRequestEntityTooLarge, common.CodePayloadTooBig, "直传文件超过 50MB 上限，请改用 10MB 分片上传")
				return
			}
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "解析上传表单失败: "+err.Error())
			return
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请上传名为 file 的文件字段")
			return
		}
		defer file.Close()
		if header.Size > maxDirectUploadBytes {
			common.Error(w, http.StatusRequestEntityTooLarge, common.CodePayloadTooBig, "直传文件超过 50MB 上限，请改用 10MB 分片上传")
			return
		}
		if err := validateUploadFilename(header.Filename); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			return
		}
		category := strings.TrimSpace(r.FormValue("category"))
		if category == "" {
			category = "general"
		}
		mimeType := sanitizeUploadedMime(header.Header.Get("Content-Type"), header.Filename)
		relPath, absPath, size, sha, err := d.Storage.SaveBytes(claims.WorkspaceID, category, header.Filename, file)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "文件落盘失败: "+err.Error())
			return
		}
		asset := registerUploadedAsset(r.Context(), d, claims, header.Filename, mimeType, category, relPath, absPath, size, sha)
		common.OK(w, asset)
	}
}

func registerUploadedAsset(ctx context.Context, d *common.Deps, claims *security.Claims, filename, mimeType, categorySlot, relPath, absPath string, totalSize int64, sha string) map[string]any {
	assetID := "ast_" + uuid.NewString()[:12]
	assetType := inferAssetType(mimeType, filename)
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}

	var width, height int
	var durationSec, fps float64
	var thumbRel string
	probedLocal := false
	if assetType == "image" && absPath != "" {
		if w, h, ok := storage.ProbeImageDimensions(absPath); ok {
			width, height = w, h
			probedLocal = true
		}
	}
	if d.Media != nil && (assetType == "video" || assetType == "audio" || (assetType == "image" && !probedLocal)) {
		pCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		if info, err := d.Media.Probe(pCtx, absPath); err == nil {
			width, height, durationSec, fps = extractProbeMetrics(info)
		}
		if assetType == "video" {
			thumbAbs := d.Storage.ThumbnailPath(assetID)
			if _, err := d.Media.Thumbnail(pCtx, absPath, thumbAbs, 0.5, 480); err == nil {
				thumbRel = filepath.ToSlash(filepath.Join("thumbnails", filepath.Base(thumbAbs)))
			}
		}
		cancel()
	}

	if d.DB != nil && d.DB.Pool != nil {
		_, _ = d.DB.Pool.Exec(ctx, `
			INSERT INTO media_assets(id, workspace_id, user_id, asset_type, source_tag, filename, mime_type, file_size,
			                         storage_path, thumbnail_path, width, height, duration_sec, fps, category_slot, checksum_sha256)
			VALUES($1,$2,$3,$4,'upload',$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
		`, assetID, claims.WorkspaceID, claims.UserID, assetType, filename, mimeType, totalSize,
			relPath, thumbRel, width, height, durationSec, fps, categorySlot, sha)
		_, _ = d.DB.Pool.Exec(ctx, `UPDATE workspaces SET storage_used_bytes=storage_used_bytes+$2, updated_at=NOW() WHERE id=$1`, claims.WorkspaceID, totalSize)
	}

	res := map[string]any{
		"id": assetID, "asset_type": assetType, "category": assetType, "source_tag": "upload",
		"filename": filename, "mime_type": mimeType, "file_size": totalSize, "size": totalSize,
		"storage_path": relPath, "width": width, "height": height, "duration_sec": durationSec,
		"duration": durationSec, "fps": fps, "checksum_sha256": sha,
		"url":          fmt.Sprintf("/api/v1/assets/%s/download?inline=1", assetID),
		"download_url": fmt.Sprintf("/api/v1/assets/%s/download", assetID),
	}
	if thumbRel != "" {
		res["thumbnail_url"] = fmt.Sprintf("/api/v1/assets/%s/download?thumb=1&inline=1", assetID)
	}
	return res
}

func inferAssetType(mime, filename string) string {
	m := strings.ToLower(mime + " " + filename)
	switch {
	case strings.Contains(m, "video") || strings.HasSuffix(m, ".mp4") || strings.HasSuffix(m, ".mov") || strings.HasSuffix(m, ".mkv") || strings.HasSuffix(m, ".webm"):
		return "video"
	case strings.Contains(m, "audio") || strings.HasSuffix(m, ".wav") || strings.HasSuffix(m, ".mp3") || strings.HasSuffix(m, ".m4a") || strings.HasSuffix(m, ".flac"):
		return "audio"
	case strings.Contains(m, "image") || strings.HasSuffix(m, ".png") || strings.HasSuffix(m, ".jpg") || strings.HasSuffix(m, ".jpeg") || strings.HasSuffix(m, ".webp"):
		return "image"
	case strings.HasSuffix(m, ".srt") || strings.HasSuffix(m, ".ass"):
		return "subtitle"
	default:
		return "archive"
	}
}

func extractProbeMetrics(info map[string]any) (width, height int, durationSec, fps float64) {
	if info == nil {
		return 0, 0, 0, 0
	}
	if nested, ok := info["data"].(map[string]any); ok {
		info = nested
	}
	width = intFromAny(info["width"])
	height = intFromAny(info["height"])
	fps = floatFromAny(info["fps"])
	durationSec = floatFromAny(info["duration_sec"])
	if durationSec == 0 {
		durationSec = floatFromAny(info["duration"])
	}
	return width, height, durationSec, fps
}

func intFromAny(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	default:
		return 0
	}
}

func floatFromAny(v any) float64 {
	if n, ok := v.(float64); ok {
		return n
	}
	return 0
}
