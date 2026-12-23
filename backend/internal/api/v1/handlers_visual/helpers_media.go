package handlers_visual

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/ai-opc/opc-server/internal/storage"
	"github.com/google/uuid"
)

type memAssetEntry struct {
	WorkspaceID string `json:"workspace_id"`
	AbsPath     string `json:"-"`
	Filename    string `json:"filename"`
	MimeType    string `json:"mime_type"`
	SourceTag   string `json:"source_tag"`
}

var memAssetIndex = struct {
	sync.RWMutex
	items map[string]memAssetEntry
}{items: map[string]memAssetEntry{}}

// saveAndRegisterAsset 将二进制内容写入 LocalStore，探测媒体元信息并注册至 media_assets 表。
func saveAndRegisterAsset(
	ctx context.Context,
	d *common.Deps,
	wsID, userID, assetType, sourceTag, filename, mimeType, projectID, categorySlot string,
	data []byte,
	extraMeta map[string]any,
) (*savedAsset, error) {
	if d == nil || d.Storage == nil {
		return nil, errors.New("本地存储服务未初始化")
	}
	if filename == "" {
		filename = fmt.Sprintf("visual_%s.bin", uuid.NewString()[:8])
	}
	relPath, absPath, size, sha, err := d.Storage.SaveBytes(wsID, sourceTag, filename, bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("落盘媒体资产失败: %w", err)
	}
	return registerExistingFileAsset(ctx, d, wsID, userID, assetType, sourceTag, filename, mimeType, projectID, categorySlot, relPath, absPath, size, sha, extraMeta)
}

// registerExistingFileAsset 将已存在于 LocalStore 的文件探测元信息并注册至 media_assets 表。
func registerExistingFileAsset(
	ctx context.Context,
	d *common.Deps,
	wsID, userID, assetType, sourceTag, filename, mimeType, projectID, categorySlot, relPath, absPath string,
	size int64,
	sha string,
	extraMeta map[string]any,
) (*savedAsset, error) {
	assetID := "ast_" + uuid.NewString()[:12]
	width, height := 0, 0
	var durationSec, fps float64
	isImage := assetType == "image" || strings.HasPrefix(strings.ToLower(mimeType), "image/")
	probedLocal := false
	if isImage && absPath != "" {
		if w, h, ok := storage.ProbeImageDimensions(absPath); ok {
			width, height = w, h
			probedLocal = true
		}
	}
	thumbRel := ""
	if !probedLocal && d.Media != nil && absPath != "" {
		probeCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
		if info, err := d.Media.Probe(probeCtx, absPath); err == nil && info != nil {
			width = toInt(info["width"])
			height = toInt(info["height"])
			durationSec = toFloat(info["duration_sec"])
			fps = toFloat(info["fps"])
		}
		if assetType == "video" && d.Storage != nil {
			thumbAbs := d.Storage.ThumbnailPath(assetID)
			if _, tErr := d.Media.Thumbnail(probeCtx, absPath, thumbAbs, 0.2, 480); tErr == nil {
				thumbRel = filepath.ToSlash(filepath.Join("thumbnails", filepath.Base(thumbAbs)))
			}
		}
		cancel()
	}
	if size <= 0 && absPath != "" {
		if st, err := os.Stat(absPath); err == nil {
			size = st.Size()
		}
	}
	metaJSON := "{}"
	if len(extraMeta) > 0 {
		if b, err := json.Marshal(extraMeta); err == nil {
			metaJSON = string(b)
		}
	}
	if hasDB(d) {
		_, err := d.DB.Pool.Exec(ctx, `
			INSERT INTO media_assets(
				id, workspace_id, user_id, asset_type, source_tag, filename, mime_type,
				file_size, storage_path, thumbnail_path, width, height, duration_sec, fps,
				project_id, category_slot, checksum_sha256, meta
			) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18::jsonb)
		`, assetID, wsID, userID, assetType, sourceTag, filename, mimeType,
			size, relPath, thumbRel, width, height, durationSec, fps,
			projectID, categorySlot, sha, metaJSON)
		if err != nil {
			return nil, fmt.Errorf("写入 media_assets 失败: %w", err)
		}
	} else {
		memAssetIndex.Lock()
		memAssetIndex.items[assetID] = memAssetEntry{
			WorkspaceID: wsID, AbsPath: absPath, Filename: filename, MimeType: mimeType, SourceTag: sourceTag,
		}
		memAssetIndex.Unlock()
	}
	// 使用永久稳定的资产鉴权代理 URL 持久化到任务快照，避免 24h 临时签名直链过期导致作品无法加载
	permURL := fmt.Sprintf("/api/v1/assets/%s/download?inline=1", assetID)
	return &savedAsset{
		ID:           assetID,
		AssetType:    assetType,
		SourceTag:    sourceTag,
		Filename:     filename,
		MimeType:     mimeType,
		FileSize:     size,
		StoragePath:  relPath,
		AbsPath:      absPath,
		Width:        width,
		Height:       height,
		DurationSec:  durationSec,
		FPS:          fps,
		SignedURL:    permURL,
		ProjectID:    projectID,
		CategorySlot: categorySlot,
	}, nil
}

// resolveAssetRecord 按资产 ID 与工作空间校验并解析本地物理路径与元数据。
func resolveAssetRecord(ctx context.Context, d *common.Deps, wsID, assetID string) (string, string, string, error) {
	assetID = strings.TrimSpace(assetID)
	if assetID == "" {
		return "", "", "", errors.New("资产 ID 不能为空")
	}
	if hasDB(d) {
		var storagePath, filename, mimeType string
		err := d.DB.Pool.QueryRow(ctx, `
			SELECT storage_path, filename, mime_type
			FROM media_assets
			WHERE id=$1 AND workspace_id=$2 AND deleted_at IS NULL
		`, assetID, wsID).Scan(&storagePath, &filename, &mimeType)
		if err != nil {
			return "", "", "", fmt.Errorf("未找到工作空间内资产 %s: %w", assetID, err)
		}
		absPath, err := d.Storage.SafePath(storagePath)
		if err != nil {
			return "", "", "", err
		}
		return absPath, filename, mimeType, nil
	}
	// 无数据库测试模式下优先查内存资产索引，再支持直接传入存储相对路径
	memAssetIndex.RLock()
	entry, found := memAssetIndex.items[assetID]
	memAssetIndex.RUnlock()
	if found && (entry.WorkspaceID == wsID || entry.WorkspaceID == "") {
		return entry.AbsPath, entry.Filename, entry.MimeType, nil
	}
	if d != nil && d.Storage != nil {
		if absPath, err := d.Storage.SafePath(assetID); err == nil {
			if st, statErr := os.Stat(absPath); statErr == nil && !st.IsDir() {
				return absPath, filepath.Base(absPath), "application/octet-stream", nil
			}
		}
	}
	return "", "", "", fmt.Errorf("资产 %s 不存在", assetID)
}

func loadAssetFilePart(ctx context.Context, d *common.Deps, wsID, assetID string) (srvor.FilePart, string, error) {
	absPath, filename, _, err := resolveAssetRecord(ctx, d, wsID, assetID)
	if err != nil {
		return srvor.FilePart{}, "", err
	}
	raw, err := os.ReadFile(absPath)
	if err != nil {
		return srvor.FilePart{}, "", fmt.Errorf("读取资产文件失败: %w", err)
	}
	return srvor.FilePart{Filename: filename, Data: raw}, absPath, nil
}
