package handlers_core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/security"
)

// pruneTaskOutputAsset 委托公共裁剪工具移除指定单张输出并推进剩余输出索引。
func pruneTaskOutputAsset(
	payload map[string]any,
	currentOutAssetID string,
	targetAssetID string,
	targetIndex int,
) (nextPayload map[string]any, nextOutAssetID string, removedAssetID string, remainingCount int, matched bool) {
	return common.PruneTaskOutputAsset(payload, currentOutAssetID, targetAssetID, targetIndex)
}

func deleteSingleWorkspaceAsset(ctx context.Context, d *common.Deps, workspaceID, assetID string) (bool, string) {
	if assetID == "" || d == nil || d.DB == nil || d.DB.Pool == nil {
		return false, ""
	}
	if refs := checkAssetReferences(ctx, d, assetID); len(refs) > 0 {
		return false, "referenced"
	}
	var relPath, thumbPath string
	var fileSize int64
	if err := d.DB.Pool.QueryRow(ctx, `
		SELECT storage_path, thumbnail_path, file_size FROM media_assets
		WHERE id=$1 AND workspace_id=$2 AND deleted_at IS NULL
	`, assetID, workspaceID).Scan(&relPath, &thumbPath, &fileSize); err != nil {
		return false, ""
	}
	if _, err := d.DB.Pool.Exec(ctx, `UPDATE media_assets SET deleted_at=NOW(), updated_at=NOW() WHERE id=$1 AND workspace_id=$2`, assetID, workspaceID); err != nil {
		return false, ""
	}
	_, _ = d.DB.Pool.Exec(ctx, `UPDATE workspaces SET storage_used_bytes=GREATEST(storage_used_bytes-$2, 0), updated_at=NOW() WHERE id=$1`, workspaceID, fileSize)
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
	return true, ""
}

func handleTaskOutputAssetDelete(
	d *common.Deps, w http.ResponseWriter, r *http.Request,
	taskID, targetAssetID string, targetIndex int, delAsset bool,
) {
	claims, _ := security.ClaimsFromContext(r.Context())
	tx, err := d.DB.Pool.Begin(r.Context())
	if err != nil {
		common.Error(w, http.StatusInternalServerError, common.CodeInternal, "开启删除事务失败")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	var status, outAssetID string
	var resRaw []byte
	err = tx.QueryRow(r.Context(), `
		SELECT status, COALESCE(output_asset_id,''), result_payload
		FROM generation_tasks WHERE id=$1 AND workspace_id=$2 FOR UPDATE
	`, taskID, claims.WorkspaceID).Scan(&status, &outAssetID, &resRaw)
	if errors.Is(err, errNoRows) {
		common.Error(w, http.StatusNotFound, common.CodeNotFound, "任务不存在或无权删除")
		return
	}
	if err != nil {
		common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询任务信息失败")
		return
	}

	payload := map[string]any{}
	if len(resRaw) > 0 {
		_ = json.Unmarshal(resRaw, &payload)
	}
	nextPayload, nextOutAssetID, removedAssetID, remainingCount, matched := pruneTaskOutputAsset(payload, outAssetID, targetAssetID, targetIndex)
	if !matched {
		common.Error(w, http.StatusNotFound, common.CodeNotFound, "任务输出中未找到指定图片")
		return
	}

	if remainingCount > 0 {
		if nextOutAssetID != "" {
			var exists int
			if tx.QueryRow(r.Context(), `SELECT 1 FROM media_assets WHERE id=$1 AND deleted_at IS NULL`, nextOutAssetID).Scan(&exists) != nil {
				nextOutAssetID = ""
			}
		}
		resBytes, mErr := json.Marshal(nextPayload)
		if mErr != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "序列化更新后的任务输出失败")
			return
		}
		if _, uErr := tx.Exec(r.Context(), `
			UPDATE generation_tasks SET result_payload=$2::jsonb, output_asset_id=NULLIF($3,''), updated_at=NOW()
			WHERE id=$1 AND workspace_id=$4
		`, taskID, string(resBytes), nextOutAssetID, claims.WorkspaceID); uErr != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "更新任务剩余输出失败")
			return
		}
		if cErr := tx.Commit(r.Context()); cErr != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "提交删除事务失败")
			return
		}
		assetDeleted, assetKeptReason := false, ""
		if delAsset && removedAssetID != "" {
			assetDeleted, assetKeptReason = deleteSingleWorkspaceAsset(r.Context(), d, claims.WorkspaceID, removedAssetID)
		}
		resp := map[string]any{
			"deleted": true, "task_deleted": false, "id": taskID,
			"removed_asset_id": removedAssetID, "remaining_count": remainingCount,
			"output_asset_id": nextOutAssetID, "result_payload": sanitizeResultPayload(nextPayload, nextOutAssetID),
			"asset_deleted": assetDeleted,
		}
		if nextOutAssetID != "" {
			resp["output_url"] = fmt.Sprintf("/api/v1/assets/%s/download?inline=1", nextOutAssetID)
		}
		if assetKeptReason != "" {
			resp["asset_kept_reason"] = assetKeptReason
		}
		common.OK(w, resp)
		return
	}

	// 仅剩最后 1 张被删除：先确保无活跃队列协程锁冲突，再整条删除任务记录
	needCancel := (status == queue.StatusQueued || status == queue.StatusRunning || status == queue.StatusSegmented) && d.Queue != nil
	if needCancel {
		_ = tx.Rollback(r.Context())
		_ = d.Queue.Cancel(r.Context(), claims.WorkspaceID, taskID)
		_, _ = d.DB.Pool.Exec(r.Context(), `DELETE FROM task_segments WHERE task_id=$1`, taskID)
		tag, dErr := d.DB.Pool.Exec(r.Context(), `DELETE FROM generation_tasks WHERE id=$1 AND workspace_id=$2`, taskID, claims.WorkspaceID)
		if dErr != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "删除任务记录失败")
			return
		}
		if tag.RowsAffected() == 0 {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "任务不存在或已被删除")
			return
		}
	} else {
		_, _ = tx.Exec(r.Context(), `DELETE FROM task_segments WHERE task_id=$1`, taskID)
		tag, dErr := tx.Exec(r.Context(), `DELETE FROM generation_tasks WHERE id=$1 AND workspace_id=$2`, taskID, claims.WorkspaceID)
		if dErr != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "删除任务记录失败")
			return
		}
		if tag.RowsAffected() == 0 {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "任务不存在或已被删除")
			return
		}
		if cErr := tx.Commit(r.Context()); cErr != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "提交任务删除失败")
			return
		}
	}

	assetDeleted, assetKeptReason := false, ""
	if delAsset && removedAssetID != "" {
		assetDeleted, assetKeptReason = deleteSingleWorkspaceAsset(r.Context(), d, claims.WorkspaceID, removedAssetID)
	}
	resp := map[string]any{
		"deleted": true, "task_deleted": true, "id": taskID,
		"removed_asset_id": removedAssetID, "remaining_count": 0, "asset_deleted": assetDeleted,
	}
	if assetKeptReason != "" {
		resp["asset_kept_reason"] = assetKeptReason
	}
	common.OK(w, resp)
}
