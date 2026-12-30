package handlers_admin

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/storage"
)

const resMaxBatchIDs = 200

// resNormalizeBatchIDs 对批量输入的 ID 列表去空白、去重并校验上限。
func resNormalizeBatchIDs(raw []string) ([]string, string) {
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		id := strings.TrimSpace(item)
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
		return nil, "请至少选择一条记录"
	}
	if len(out) > resMaxBatchIDs {
		return nil, fmt.Sprintf("单次批量操作最多支持 %d 条记录", resMaxBatchIDs)
	}
	return out, ""
}

// resDiffNotFound 计算请求集合中未命中的 ID 列表。
func resDiffNotFound(requested, affected []string) []string {
	hit := make(map[string]struct{}, len(affected))
	for _, id := range affected {
		hit[id] = struct{}{}
	}
	missing := make([]string, 0)
	for _, id := range requested {
		if _, ok := hit[id]; !ok {
			missing = append(missing, id)
		}
	}
	return missing
}

// resLimitAuditIDs 截断写入审计日志的 ID 列表，防止 JSONB 过大。
func resLimitAuditIDs(ids []string) []string {
	if len(ids) <= 50 {
		return ids
	}
	return ids[:50]
}

type resMediaBatchBlockedItem struct {
	ID          string           `json:"id"`
	Filename    string           `json:"filename"`
	WorkspaceID string           `json:"workspace_id"`
	References  map[string]int64 `json:"references"`
}

func resHandleBatchDeleteMediaAssets(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			IDs            []string `json:"ids"`
			Force          bool     `json:"force"`
			CascadeOutputs bool     `json:"cascade_outputs"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		ids, msg := resNormalizeBatchIDs(req.IDs)
		if msg != "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, msg)
			return
		}
		if !resRequireDB(w, d) {
			return
		}

		deletedIDs := make([]string, 0, len(ids))
		blocked := make([]resMediaBatchBlockedItem, 0)
		notFoundIDs := make([]string, 0)
		var totalFreed int64
		var cascadeTotals resMediaCascadeStats
		effectiveForce := req.Force || req.CascadeOutputs

		for _, id := range ids {
			outcome, err := resDeleteMediaAssetCascade(r.Context(), d, id, effectiveForce, req.CascadeOutputs)
			if err != nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, "批量删除媒体素材失败")
				return
			}
			if !outcome.Found {
				notFoundIDs = append(notFoundIDs, id)
				continue
			}
			if outcome.Blocked {
				blocked = append(blocked, resMediaBatchBlockedItem{
					ID: id, Filename: outcome.Filename, WorkspaceID: outcome.WorkspaceID, References: outcome.BlockedRefs,
				})
				continue
			}
			deletedIDs = append(deletedIDs, id)
			totalFreed += outcome.FileSize
			cascadeTotals.add(outcome.Cascade)
		}

		resRecordAudit(r.Context(), d, r, "assets.media.batch_delete", "media_asset",
			fmt.Sprintf("batch(%d)", len(deletedIDs)),
			fmt.Sprintf("批量清理媒体素材 %d 项（跳过 %d 项）", len(deletedIDs), len(blocked)),
			map[string]any{
				"force":           effectiveForce,
				"cascade_outputs": req.CascadeOutputs,
				"deleted_count":   len(deletedIDs),
				"blocked_count":   len(blocked),
				"freed_bytes":     totalFreed,
				"cascade":         cascadeTotals,
				"deleted_ids":     resLimitAuditIDs(deletedIDs),
			})

		common.OK(w, map[string]any{
			"deleted_ids":   deletedIDs,
			"deleted_count": len(deletedIDs),
			"blocked":       blocked,
			"blocked_count": len(blocked),
			"not_found_ids": notFoundIDs,
			"freed_bytes":   totalFreed,
			"cascade":       cascadeTotals,
		})
	}
}

func resHandleBatchZIPMediaAssets(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			IDs     []string `json:"ids"`
			ZipName string   `json:"zip_name"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		ids, msg := resNormalizeBatchIDs(req.IDs)
		if msg != "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, msg)
			return
		}
		if !resRequireDB(w, d) {
			return
		}
		if d.Storage == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "存储组件未初始化")
			return
		}

		rows, err := d.DB.Pool.Query(r.Context(), `
			SELECT id, workspace_id, asset_type, filename, storage_path
			FROM media_assets
			WHERE id = ANY($1) AND deleted_at IS NULL
			ORDER BY created_at DESC LIMIT 200
		`, ids)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询打包媒体素材失败")
			return
		}
		defer rows.Close()

		entries := make([]storage.ZipEntry, 0, len(ids))
		packedIDs := make([]string, 0, len(ids))
		usedNames := map[string]int{}
		for rows.Next() {
			var id, wsID, aType, filename, relPath string
			if rows.Scan(&id, &wsID, &aType, &filename, &relPath) != nil {
				continue
			}
			absPath, sErr := d.Storage.SafePath(relPath)
			if sErr != nil {
				continue
			}
			if _, stErr := os.Stat(absPath); stErr != nil {
				continue
			}
			cat := aType
			if cat == "" {
				cat = "media"
			}
			key := cat + "/" + filename
			if n := usedNames[key]; n > 0 {
				ext := filepath.Ext(filename)
				filename = strings.TrimSuffix(filename, ext) + fmt.Sprintf("_%d%s", n, ext)
			}
			usedNames[key]++
			entries = append(entries, storage.ZipEntry{Category: cat, Name: filename, AbsPath: absPath})
			packedIDs = append(packedIDs, id)
		}
		if len(entries) == 0 {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "未找到可打包下载的有效素材文件")
			return
		}

		zipName := strings.TrimSpace(req.ZipName)
		if zipName == "" {
			zipName = fmt.Sprintf("opc_admin_assets_%s.zip", time.Now().Format("20060102_150405"))
		}
		if !strings.HasSuffix(strings.ToLower(zipName), ".zip") {
			zipName += ".zip"
		}

		resRecordAudit(r.Context(), d, r, "assets.media.batch_zip", "media_asset",
			fmt.Sprintf("batch(%d)", len(packedIDs)),
			fmt.Sprintf("批量打包下载媒体素材 %d 项", len(packedIDs)),
			map[string]any{"packed_count": len(packedIDs), "ids": resLimitAuditIDs(packedIDs)})

		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename*=UTF-8''%s`, url.PathEscape(zipName)))
		_ = d.Storage.StreamCategoryZIP(w, entries)
	}
}
