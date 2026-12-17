package handlers_clip_ops

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/ai-opc/opc-server/internal/storage"
	"github.com/google/uuid"
)

type assetRecord struct {
	ID          string  `json:"id"`
	WorkspaceID string  `json:"workspace_id"`
	UserID      string  `json:"user_id"`
	AssetType   string  `json:"asset_type"`
	SourceTag   string  `json:"source_tag"`
	Filename    string  `json:"filename"`
	MimeType    string  `json:"mime_type"`
	FileSize    int64   `json:"file_size"`
	StoragePath string  `json:"storage_path"`
	AbsPath     string  `json:"-"`
	Width       int     `json:"width"`
	Height      int     `json:"height"`
	DurationSec float64 `json:"duration_sec"`
	FPS         float64 `json:"fps"`
}

func requireClaims(w http.ResponseWriter, r *http.Request) (*security.Claims, bool) {
	claims, ok := security.ClaimsFromContext(r.Context())
	if !ok || claims == nil {
		common.Error(w, http.StatusUnauthorized, common.CodeUnauthorized, "未认证请求")
		return nil, false
	}
	return claims, true
}

func requireDB(w http.ResponseWriter, d *common.Deps) bool {
	if d == nil || d.DB == nil || d.DB.Pool == nil {
		common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
		return false
	}
	return true
}

func newID(prefix string) string {
	return prefix + "_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
}

func marshalJSON(v any, fallback string) string {
	if v == nil {
		return fallback
	}
	b, err := json.Marshal(v)
	if err != nil || string(b) == "null" {
		return fallback
	}
	return string(b)
}

func unmarshalJSONOr[T any](raw []byte, fallback T) T {
	if len(raw) == 0 {
		return fallback
	}
	var out T
	if err := json.Unmarshal(raw, &out); err != nil {
		return fallback
	}
	return out
}

// loadAsset 查询工作空间内媒体资产并校验物理文件存在。
func loadAsset(ctx context.Context, d *common.Deps, workspaceID, assetID string) (*assetRecord, error) {
	if d == nil || d.DB == nil || d.DB.Pool == nil {
		return nil, errors.New("数据库未连接")
	}
	var rec assetRecord
	err := d.DB.Pool.QueryRow(ctx, `
		SELECT id, workspace_id, user_id, asset_type, source_tag, filename, mime_type,
		       file_size, storage_path, width, height, duration_sec, fps
		FROM media_assets
		WHERE id=$1 AND workspace_id=$2 AND deleted_at IS NULL
	`, assetID, workspaceID).Scan(
		&rec.ID, &rec.WorkspaceID, &rec.UserID, &rec.AssetType, &rec.SourceTag,
		&rec.Filename, &rec.MimeType, &rec.FileSize, &rec.StoragePath,
		&rec.Width, &rec.Height, &rec.DurationSec, &rec.FPS,
	)
	if err != nil {
		return nil, fmt.Errorf("媒体资产不存在: %w", err)
	}
	if d.Storage != nil {
		abs, err := d.Storage.SafePath(rec.StoragePath)
		if err != nil {
			return nil, err
		}
		rec.AbsPath = abs
	}
	return &rec, nil
}

// registerAssetFromBytes 将内存数据写入本地存储并入库 media_assets。
func registerAssetFromBytes(
	ctx context.Context, d *common.Deps, workspaceID, userID, assetType, sourceTag, filename, mimeType, projectID string,
	data []byte, meta map[string]any,
) (*assetRecord, error) {
	if d.Storage == nil {
		return nil, errors.New("存储组件未初始化")
	}
	rel, abs, size, sum, err := d.Storage.SaveBytes(workspaceID, sourceTag, filename, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return registerAssetAtPath(ctx, d, workspaceID, userID, assetType, sourceTag, filename, mimeType, projectID, rel, abs, size, sum, meta)
}

// registerAssetAtPath 对已落盘文件执行媒体探针并写入 media_assets 表。
func registerAssetAtPath(
	ctx context.Context, d *common.Deps, workspaceID, userID, assetType, sourceTag, filename, mimeType, projectID, relPath, absPath string,
	fileSize int64, sha256Hex string, meta map[string]any,
) (*assetRecord, error) {
	if fileSize <= 0 && absPath != "" {
		if st, err := os.Stat(absPath); err == nil {
			fileSize = st.Size()
		}
	}
	rec := &assetRecord{
		ID:          newID("ast"),
		WorkspaceID: workspaceID,
		UserID:      userID,
		AssetType:   assetType,
		SourceTag:   sourceTag,
		Filename:    filepath.Base(filename),
		MimeType:    mimeType,
		FileSize:    fileSize,
		StoragePath: filepath.ToSlash(relPath),
		AbsPath:     absPath,
	}
	probedLocal := false
	if (assetType == "image" || strings.HasPrefix(strings.ToLower(mimeType), "image/")) && absPath != "" {
		if w, h, ok := storage.ProbeImageDimensions(absPath); ok {
			rec.Width, rec.Height = w, h
			probedLocal = true
		}
	}
	if !probedLocal && d.Media != nil && (assetType == "video" || assetType == "audio" || assetType == "image") && absPath != "" {
		pCtx, pCancel := context.WithTimeout(ctx, 8*time.Second)
		if probed, err := d.Media.Probe(pCtx, absPath); err == nil {
			rec.Width = intFromAny(probed["width"])
			rec.Height = intFromAny(probed["height"])
			rec.DurationSec = floatFromAny(probed["duration_sec"])
			rec.FPS = floatFromAny(probed["fps"])
		}
		pCancel()
	}
	if d.DB != nil && d.DB.Pool != nil {
		_, err := d.DB.Pool.Exec(ctx, `
			INSERT INTO media_assets(id, workspace_id, user_id, asset_type, source_tag, filename, mime_type,
				file_size, storage_path, width, height, duration_sec, fps, project_id, checksum_sha256, meta)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16::jsonb)
		`, rec.ID, workspaceID, userID, assetType, sourceTag, rec.Filename, mimeType,
			rec.FileSize, rec.StoragePath, rec.Width, rec.Height, rec.DurationSec, rec.FPS,
			projectID, sha256Hex, marshalJSON(meta, "{}"))
		if err != nil {
			return nil, fmt.Errorf("注册媒体资产失败: %w", err)
		}
	}
	return rec, nil
}
