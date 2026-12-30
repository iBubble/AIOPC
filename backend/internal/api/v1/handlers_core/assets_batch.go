package handlers_core

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/security"
)

const maxBatchAssetOps = 200

type assetsBatchDeleteReq struct {
	AssetIDs []string `json:"asset_ids"`
	Force    bool     `json:"force"`
}

type blockedAssetItem struct {
	ID         string           `json:"id"`
	Filename   string           `json:"filename"`
	References map[string]int64 `json:"references"`
}

// normalizeBatchIDs 对批量输入的 ID 列表去空白与去重，并校验非空与单批数量上限。
func normalizeBatchIDs(raw []string, max int) ([]string, string) {
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, v := range raw {
		id := strings.TrimSpace(v)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	if len(out) == 0 {
		return nil, "请至少选择一项素材"
	}
	if max > 0 && len(out) > max {
		return nil, fmt.Sprintf("单次批量操作最多支持 %d 项", max)
	}
	return out, ""
}

func handleAssetsBatchDelete(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req assetsBatchDeleteReq
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		ids, msg := normalizeBatchIDs(req.AssetIDs, maxBatchAssetOps)
		if msg != "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, msg)
			return
		}
		if d.DB == nil || d.DB.Pool == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		claims, _ := security.ClaimsFromContext(r.Context())

		deletedIDs := make([]string, 0, len(ids))
		blocked := make([]blockedAssetItem, 0)
		notFoundIDs := make([]string, 0)
		var freedBytes int64

		for _, assetID := range ids {
			var filename, relPath, thumbPath string
			var fileSize int64
			err := d.DB.Pool.QueryRow(r.Context(), `
				SELECT filename, storage_path, thumbnail_path, file_size
				FROM media_assets
				WHERE id=$1 AND workspace_id=$2 AND deleted_at IS NULL
				  AND source_tag NOT IN ('upscale_pending','upscale_rejected')
			`, assetID, claims.WorkspaceID).Scan(&filename, &relPath, &thumbPath, &fileSize)
			if errors.Is(err, errNoRows) {
				notFoundIDs = append(notFoundIDs, assetID)
				continue
			}
			if err != nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询素材失败")
				return
			}

			if !req.Force {
				if refs := checkAssetReferences(r.Context(), d, assetID); len(refs) > 0 {
					blocked = append(blocked, blockedAssetItem{ID: assetID, Filename: filename, References: refs})
					continue
				}
			}

			tag, err := d.DB.Pool.Exec(r.Context(), `
				UPDATE media_assets SET deleted_at=NOW(), updated_at=NOW()
				WHERE id=$1 AND workspace_id=$2 AND deleted_at IS NULL
			`, assetID, claims.WorkspaceID)
			if err != nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, "批量删除素材记录失败")
				return
			}
			if tag.RowsAffected() == 0 {
				notFoundIDs = append(notFoundIDs, assetID)
				continue
			}

			freedBytes += fileSize
			deletedIDs = append(deletedIDs, assetID)
			if d.Storage != nil {
				if absPath, sErr := d.Storage.SafePath(relPath); sErr == nil {
					_ = os.Remove(absPath)
				}
				if thumbPath != "" {
					if absThumb, sErr := d.Storage.SafePath(thumbPath); sErr == nil {
						_ = os.Remove(absThumb)
					}
				}
			}
		}

		if freedBytes > 0 {
			_, _ = d.DB.Pool.Exec(r.Context(), `
				UPDATE workspaces SET storage_used_bytes=GREATEST(storage_used_bytes-$2, 0), updated_at=NOW()
				WHERE id=$1
			`, claims.WorkspaceID, freedBytes)
		}

		common.OK(w, map[string]any{
			"deleted_ids":   deletedIDs,
			"deleted_count": len(deletedIDs),
			"blocked":       blocked,
			"blocked_count": len(blocked),
			"not_found_ids": notFoundIDs,
			"freed_bytes":   freedBytes,
		})
	}
}
