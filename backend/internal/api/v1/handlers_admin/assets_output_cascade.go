package handlers_admin

import (
	"context"
	"encoding/json"
	"os"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/jackc/pgx/v5"
)

type resMediaCascadeStats struct {
	TasksDeleted        int `json:"tasks_deleted"`
	TasksUpdated        int `json:"tasks_updated"`
	EcommerceDeleted    int `json:"ecommerce_deleted"`
	EcommerceUpdated    int `json:"ecommerce_updated"`
	PublishTasksDeleted int `json:"publish_tasks_deleted"`
}

func (s *resMediaCascadeStats) add(other resMediaCascadeStats) {
	s.TasksDeleted += other.TasksDeleted
	s.TasksUpdated += other.TasksUpdated
	s.EcommerceDeleted += other.EcommerceDeleted
	s.EcommerceUpdated += other.EcommerceUpdated
	s.PublishTasksDeleted += other.PublishTasksDeleted
}

type resMediaDeleteOutcome struct {
	Found       bool
	Blocked     bool
	BlockedRefs map[string]int64
	WorkspaceID string
	Filename    string
	FileSize    int64
	Cascade     resMediaCascadeStats
}

// resDeleteMediaAssetCascade 在单个数据库事务内删除媒体资产；当 cascadeOutput=true 时，
// 同步级联清理所属用户前台对应的任务、批量输出单图、电商套图槽位、剪辑与运营发布产物。
func resDeleteMediaAssetCascade(ctx context.Context, d *common.Deps, assetID string, force, cascadeOutput bool) (resMediaDeleteOutcome, error) {
	var out resMediaDeleteOutcome
	tx, err := d.DB.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var wsID, filename, sourceTag, projectID, relPath, thumbPath, metaTaskID string
	var fileSize int64
	err = tx.QueryRow(ctx, `
		SELECT workspace_id, filename, source_tag, COALESCE(project_id,''),
		       storage_path, thumbnail_path, file_size,
		       CASE WHEN source_tag IN ('clip_output','white_model') THEN '' ELSE COALESCE(meta->>'task_id','') END
		FROM media_assets
		WHERE id=$1 AND deleted_at IS NULL
		FOR UPDATE
	`, assetID).Scan(&wsID, &filename, &sourceTag, &projectID, &relPath, &thumbPath, &fileSize, &metaTaskID)
	if err != nil {
		if resIsNoRows(err) {
			return out, nil
		}
		return out, err
	}
	out.Found = true
	out.WorkspaceID = wsID
	out.Filename = filename
	out.FileSize = fileSize

	if !cascadeOutput && !force {
		if refs := resCheckMediaReferences(ctx, d, assetID); len(refs) > 0 {
			out.Blocked = true
			out.BlockedRefs = refs
			return out, nil
		}
	}

	var cancelTaskIDs []string
	if cascadeOutput {
		td, tu, cIDs, tErr := resCascadeDeleteGenTasks(ctx, tx, wsID, assetID, projectID, metaTaskID)
		if tErr != nil {
			return out, tErr
		}
		ed, eu, eErr := resCascadeDeleteEcommerce(ctx, tx, wsID, assetID, projectID)
		if eErr != nil {
			return out, eErr
		}
		pd, cErr := resCascadeDeleteClipAndPublish(ctx, tx, wsID, assetID)
		if cErr != nil {
			return out, cErr
		}
		cancelTaskIDs = cIDs
		out.Cascade = resMediaCascadeStats{
			TasksDeleted:        td,
			TasksUpdated:        tu,
			EcommerceDeleted:    ed,
			EcommerceUpdated:    eu,
			PublishTasksDeleted: pd,
		}
	}

	if _, err := tx.Exec(ctx, `
		UPDATE media_assets SET deleted_at=NOW(), updated_at=NOW() WHERE id=$1 AND deleted_at IS NULL
	`, assetID); err != nil {
		return out, err
	}
	_, _ = tx.Exec(ctx, `
		UPDATE workspaces SET storage_used_bytes=GREATEST(storage_used_bytes-$2, 0), updated_at=NOW() WHERE id=$1
	`, wsID, fileSize)

	if err := tx.Commit(ctx); err != nil {
		return out, err
	}
	if d.Queue != nil {
		for _, tid := range cancelTaskIDs {
			_ = d.Queue.Cancel(ctx, wsID, tid)
		}
	}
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
	return out, nil
}

type resCascadeTaskRow struct {
	id         string
	status     string
	outAssetID string
	resRaw     []byte
}

func resCascadeDeleteGenTasks(
	ctx context.Context, tx pgx.Tx, wsID, assetID, projectID, metaTaskID string,
) (tasksDeleted, tasksUpdated int, cancelTaskIDs []string, err error) {
	rows, err := tx.Query(ctx, `
		SELECT id, status, COALESCE(output_asset_id,''), result_payload
		FROM generation_tasks
		WHERE workspace_id=$1
		  AND (
		    output_asset_id=$2
		    OR ($3<>'' AND id=$3)
		    OR ($4<>'' AND id=$4)
		    OR result_payload::text LIKE '%' || $2 || '%'
		  )
		FOR UPDATE
	`, wsID, assetID, projectID, metaTaskID)
	if err != nil {
		return 0, 0, nil, err
	}
	candidates := make([]resCascadeTaskRow, 0)
	for rows.Next() {
		var item resCascadeTaskRow
		if scanErr := rows.Scan(&item.id, &item.status, &item.outAssetID, &item.resRaw); scanErr == nil {
			candidates = append(candidates, item)
		}
	}
	if rErr := rows.Err(); rErr != nil {
		rows.Close()
		return 0, 0, nil, rErr
	}
	rows.Close()

	for _, t := range candidates {
		payload := map[string]any{}
		if len(t.resRaw) > 0 {
			_ = json.Unmarshal(t.resRaw, &payload)
		}
		nextPayload, nextOutID, _, remCount, matched := common.PruneTaskOutputAsset(payload, t.outAssetID, assetID, -1)
		if matched && remCount > 0 {
			if nextOutID == assetID {
				nextOutID = ""
			}
			if nextOutID != "" {
				var exists int
				if tx.QueryRow(ctx, `SELECT 1 FROM media_assets WHERE id=$1 AND deleted_at IS NULL AND id<>$2`, nextOutID, assetID).Scan(&exists) != nil {
					nextOutID = ""
				}
			}
			resBytes, mErr := json.Marshal(nextPayload)
			if mErr != nil {
				return tasksDeleted, tasksUpdated, cancelTaskIDs, mErr
			}
			if _, uErr := tx.Exec(ctx, `
				UPDATE generation_tasks SET result_payload=$2::jsonb, output_asset_id=NULLIF($3,''), updated_at=NOW()
				WHERE id=$1 AND workspace_id=$4
			`, t.id, string(resBytes), nextOutID, wsID); uErr != nil {
				return tasksDeleted, tasksUpdated, cancelTaskIDs, uErr
			}
			tasksUpdated++
			continue
		}
		if (matched && remCount == 0) || (!matched && t.outAssetID == assetID) {
			if _, dSegErr := tx.Exec(ctx, `DELETE FROM task_segments WHERE task_id=$1`, t.id); dSegErr != nil {
				return tasksDeleted, tasksUpdated, cancelTaskIDs, dSegErr
			}
			if _, dTaskErr := tx.Exec(ctx, `DELETE FROM generation_tasks WHERE id=$1 AND workspace_id=$2`, t.id, wsID); dTaskErr != nil {
				return tasksDeleted, tasksUpdated, cancelTaskIDs, dTaskErr
			}
			tasksDeleted++
			if t.status == queue.StatusQueued || t.status == queue.StatusRunning || t.status == queue.StatusSegmented {
				cancelTaskIDs = append(cancelTaskIDs, t.id)
			}
		}
	}
	_, _ = tx.Exec(ctx, `UPDATE task_segments SET output_asset_id=NULL, updated_at=NOW() WHERE output_asset_id=$1`, assetID)
	return tasksDeleted, tasksUpdated, cancelTaskIDs, nil
}

type resCascadeEcomRow struct {
	id       string
	slotsRaw []byte
}

func resCascadeDeleteEcommerce(ctx context.Context, tx pgx.Tx, wsID, assetID, projectID string) (ecomDeleted, ecomUpdated int, err error) {
	rows, err := tx.Query(ctx, `
		SELECT id, slots
		FROM ecommerce_projects
		WHERE workspace_id=$1
		  AND (($2<>'' AND id=$2) OR slots::text LIKE '%' || $3 || '%')
		FOR UPDATE
	`, wsID, projectID, assetID)
	if err != nil {
		return 0, 0, err
	}
	candidates := make([]resCascadeEcomRow, 0)
	for rows.Next() {
		var row resCascadeEcomRow
		if scanErr := rows.Scan(&row.id, &row.slotsRaw); scanErr == nil {
			candidates = append(candidates, row)
		}
	}
	if rErr := rows.Err(); rErr != nil {
		rows.Close()
		return 0, 0, rErr
	}
	rows.Close()

	for _, proj := range candidates {
		var slots []map[string]any
		if len(proj.slotsRaw) > 0 {
			_ = json.Unmarshal(proj.slotsRaw, &slots)
		}
		nextSlots, remActive, changed := common.PruneEcommerceProjectSlots(slots, assetID)
		if !changed {
			continue
		}
		if remActive == 0 {
			if _, dErr := tx.Exec(ctx, `DELETE FROM ecommerce_projects WHERE id=$1 AND workspace_id=$2`, proj.id, wsID); dErr != nil {
				return ecomDeleted, ecomUpdated, dErr
			}
			ecomDeleted++
			continue
		}
		raw, mErr := json.Marshal(nextSlots)
		if mErr != nil {
			return ecomDeleted, ecomUpdated, mErr
		}
		if _, uErr := tx.Exec(ctx, `UPDATE ecommerce_projects SET slots=$2::jsonb, updated_at=NOW() WHERE id=$1 AND workspace_id=$3`, proj.id, string(raw), wsID); uErr != nil {
			return ecomDeleted, ecomUpdated, uErr
		}
		ecomUpdated++
	}
	_, _ = tx.Exec(ctx, `UPDATE ecommerce_projects SET master_asset_id=NULL, updated_at=NOW() WHERE workspace_id=$1 AND master_asset_id=$2`, wsID, assetID)
	return ecomDeleted, ecomUpdated, nil
}

func resCascadeDeleteClipAndPublish(ctx context.Context, tx pgx.Tx, wsID, assetID string) (publishDeleted int, err error) {
	if _, err := tx.Exec(ctx, `
		UPDATE clip_candidates
		SET output_asset_id=CASE WHEN output_asset_id=$1 THEN NULL ELSE output_asset_id END,
		    clean_asset_id=CASE WHEN clean_asset_id=$1 THEN NULL ELSE clean_asset_id END,
		    updated_at=NOW()
		WHERE output_asset_id=$1 OR clean_asset_id=$1
	`, assetID); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE clip_projects
		SET render_config = render_config - 'output_asset_id' - 'output_url',
		    status = CASE WHEN status='completed' THEN 'analyzed' ELSE status END,
		    updated_at=NOW()
		WHERE workspace_id=$1
		  AND (render_config->>'output_asset_id'=$2 OR render_config->>'output_url' LIKE '%' || $2 || '%')
	`, wsID, assetID); err != nil {
		return 0, err
	}
	tag, err := tx.Exec(ctx, `DELETE FROM publish_tasks WHERE workspace_id=$1 AND rendered_asset_id=$2`, wsID, assetID)
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `UPDATE motion_templates SET output_asset_id=NULL, updated_at=NOW() WHERE output_asset_id=$1`, assetID); err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}
