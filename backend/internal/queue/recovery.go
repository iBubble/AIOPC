package queue

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// DefaultRecoveryStage 表示服务重启回收僵尸任务时写入的阶段摘要。
	DefaultRecoveryStage = "服务重启中断"
	// DefaultRecoveryError 表示服务重启中断任务时写入的详细错误提示。
	DefaultRecoveryError = "后端服务重启或升级导致任务中断，已完成进度与局部成果已保留；系统将在服务恢复后自动继续生成，您也可手动点击「继续生成」或「重新生成」。"
	// DefaultRecoveryRefundReason 表示服务重启中断任务触发积分退还的流水说明。
	DefaultRecoveryRefundReason = "服务重启导致任务中断自动退还积分"
)

const (
	recoverStaleTasksSQL = `
		UPDATE generation_tasks
		SET status = 'failed',
		    stage = $1::text,
		    error_message = $2::text,
		    result_payload = COALESCE(result_payload, '{}'::jsonb) || jsonb_build_object(
		        'interrupted', true,
		        'interrupted_reason', 'server_restart',
		        'recoverable_fault', true,
		        'auto_resume_pending', CASE WHEN COALESCE(NULLIF(result_payload->>'auto_resume_attempts',''), '0')::int < 3 THEN true ELSE false END
		    ),
		    active_duration_ms = CASE
		        WHEN active_started_at IS NOT NULL THEN
		            active_duration_ms + GREATEST(0, FLOOR(EXTRACT(EPOCH FROM (GREATEST(active_started_at, COALESCE(updated_at, NOW())) - active_started_at)) * 1000))::bigint
		        ELSE active_duration_ms
		    END,
		    active_started_at = NULL,
		    finished_at = COALESCE(finished_at, NOW()),
		    updated_at = NOW()
		WHERE status IN ('queued', 'running', 'segmented')
		RETURNING id, workspace_id, user_id, module, progress, seg_idx, seg_total,
		          COALESCE(output_asset_id, ''),
		          COALESCE(NULLIF(params_snapshot->'_billing'->>'charge_ref_id', ''), id)
	`

	recoverStaleSegmentsSQL = `
		UPDATE task_segments
		SET status = 'failed',
		    error_message = CASE WHEN COALESCE(error_message, '') = '' THEN $1::text ELSE error_message END,
		    updated_at = NOW()
		WHERE status IN ('queued', 'running')
	`

	recoverClipProjectsSQL = `
		UPDATE clip_projects
		SET status = 'failed', updated_at = NOW()
		WHERE status IN ('analyzing', 'rendering')
	`

	recoverDramaProjectsSQL = `
		UPDATE drama_projects
		SET status = 'failed', updated_at = NOW()
		WHERE status IN ('queued', 'running', 'analyzing')
	`

	recoverEcommerceProjectsSQL = `
		UPDATE ecommerce_projects
		SET status = CASE
		        WHEN EXISTS (
		            SELECT 1 FROM jsonb_array_elements(COALESCE(slots, '[]'::jsonb)) AS elem
		            WHERE elem->>'status' = 'completed'
		        ) THEN 'partial_completed'
		        ELSE 'failed'
		    END,
		    slots = COALESCE((
		        SELECT jsonb_agg(
		            CASE
		                WHEN elem->>'status' IN ('queued', 'running') THEN
		                    elem || jsonb_build_object(
		                        'status', 'failed',
		                        'error', $1::text,
		                        'error_code', 'SERVER_RESTART_INTERRUPTED',
		                        'retryable', true
		                    )
		                ELSE elem
		            END
		            ORDER BY ord
		        )
		        FROM jsonb_array_elements(COALESCE(slots, '[]'::jsonb)) WITH ORDINALITY AS s(elem, ord)
		    ), '[]'::jsonb),
		    updated_at = NOW()
		WHERE status IN ('queued', 'running')
	`

	recoverPublishTasksSQL = `
		UPDATE publish_tasks
		SET status = 'failed',
		    error_message = CASE WHEN COALESCE(error_message, '') = '' THEN $1::text ELSE error_message END,
		    updated_at = NOW()
		WHERE status = 'publishing'
	`
)

// RecoveryReport 汇总服务启动时僵尸任务自愈的执行结果。
type RecoveryReport struct {
	RecoveredTasks     int
	RecoveredSegments  int
	RecoveredAuxiliary int
	RefundedTasks      int
	RefundErrors       int
	TaskIDs            []string
}

// TotalRecovered 返回主任务、分段与辅助项目表累计清理的僵尸记录总数。
func (r RecoveryReport) TotalRecovered() int {
	return r.RecoveredTasks + r.RecoveredSegments + r.RecoveredAuxiliary
}

type recoveredTaskRecord struct {
	ID            string
	WorkspaceID   string
	UserID        string
	Module        string
	Progress      int
	SegIdx        int
	SegTotal      int
	OutputAssetID string
	ChargeRefID   string
}

type recoveryStore interface {
	RecoverTasks(ctx context.Context, stage, errMsg string) ([]recoveredTaskRecord, error)
	RecoverSegments(ctx context.Context, errMsg string) (int, error)
	RecoverAuxiliary(ctx context.Context, errMsg string) int
}

type pgRecoveryStore struct {
	pool *pgxpool.Pool
}

func (s pgRecoveryStore) RecoverTasks(ctx context.Context, stage, errMsg string) ([]recoveredTaskRecord, error) {
	rows, err := s.pool.Query(ctx, recoverStaleTasksSQL, stage, errMsg)
	if err != nil {
		return nil, fmt.Errorf("回收滞留异步任务失败: %w", err)
	}
	defer rows.Close()

	var out []recoveredTaskRecord
	for rows.Next() {
		var rec recoveredTaskRecord
		if scanErr := rows.Scan(
			&rec.ID, &rec.WorkspaceID, &rec.UserID, &rec.Module,
			&rec.Progress, &rec.SegIdx, &rec.SegTotal,
			&rec.OutputAssetID, &rec.ChargeRefID,
		); scanErr != nil {
			return nil, fmt.Errorf("读取被回收异步任务记录失败: %w", scanErr)
		}
		out = append(out, rec)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, fmt.Errorf("遍历被回收异步任务游标失败: %w", rowsErr)
	}
	return out, nil
}

func (s pgRecoveryStore) RecoverSegments(ctx context.Context, errMsg string) (int, error) {
	tag, err := s.pool.Exec(ctx, recoverStaleSegmentsSQL, errMsg)
	if err != nil {
		return 0, fmt.Errorf("回收滞留任务分段失败: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

func (s pgRecoveryStore) RecoverAuxiliary(ctx context.Context, errMsg string) int {
	type auxQuery struct {
		table string
		sql   string
		args  []any
	}
	queries := []auxQuery{
		{table: "clip_projects", sql: recoverClipProjectsSQL},
		{table: "drama_projects", sql: recoverDramaProjectsSQL},
		{table: "ecommerce_projects", sql: recoverEcommerceProjectsSQL, args: []any{errMsg}},
		{table: "publish_tasks", sql: recoverPublishTasksSQL, args: []any{errMsg}},
	}
	total := 0
	for _, q := range queries {
		tag, err := s.pool.Exec(ctx, q.sql, q.args...)
		if err != nil {
			slog.Warn("启动清理关联项目中间态失败", "table", q.table, "error", err)
			continue
		}
		total += int(tag.RowsAffected())
	}
	return total
}

// RecoverStaleTasks 在服务启动时清理旧进程遗留的僵尸任务，保留已完成分段并幂等退还积分。
func (m *Manager) RecoverStaleTasks(ctx context.Context) (RecoveryReport, error) {
	if m == nil || m.pool == nil {
		return RecoveryReport{}, nil
	}
	return m.recoverStaleTasksWithStore(ctx, pgRecoveryStore{pool: m.pool})
}

func (m *Manager) recoverStaleTasksWithStore(ctx context.Context, store recoveryStore) (RecoveryReport, error) {
	var report RecoveryReport
	stage := TruncateRunes(DefaultRecoveryStage, 100)

	tasks, err := store.RecoverTasks(ctx, stage, DefaultRecoveryError)
	if err != nil {
		return report, err
	}
	report.RecoveredTasks = len(tasks)

	segCount, segErr := store.RecoverSegments(ctx, DefaultRecoveryError)
	if segErr != nil {
		slog.Warn("启动僵尸任务自愈回收运行中分段失败", "error", segErr)
	} else {
		report.RecoveredSegments = segCount
	}

	report.RecoveredAuxiliary = store.RecoverAuxiliary(ctx, DefaultRecoveryError)

	hook := m.getPointsHook()
	now := time.Now()
	for _, rec := range tasks {
		report.TaskIDs = append(report.TaskIDs, rec.ID)
		if hook != nil {
			refID := rec.ChargeRefID
			if refID == "" {
				refID = rec.ID
			}
			refundCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			refunded, rErr := hook.RefundForTask(refundCtx, rec.UserID, rec.WorkspaceID, refID, DefaultRecoveryRefundReason)
			cancel()
			if rErr != nil {
				report.RefundErrors++
				slog.Warn("启动僵尸任务自愈退还积分失败", "task_id", rec.ID, "charge_ref_id", refID, "workspace_id", rec.WorkspaceID, "error", rErr)
			} else if refunded > 0 {
				report.RefundedTasks++
			}
		}

		payload := map[string]any{
			"id":              rec.ID,
			"task_id":         rec.ID,
			"module":          rec.Module,
			"status":          StatusFailed,
			"progress":        rec.Progress,
			"seg_idx":         rec.SegIdx,
			"seg_total":       rec.SegTotal,
			"stage":           stage,
			"error_message":   DefaultRecoveryError,
			"output_asset_id": rec.OutputAssetID,
			"result_payload": map[string]any{
				"interrupted":         true,
				"interrupted_reason":  "server_restart",
				"recoverable_fault":   true,
				"auto_resume_pending": true,
			},
			"updated_at": now,
		}
		if rec.OutputAssetID != "" {
			payload["output_url"] = fmt.Sprintf("/api/v1/assets/%s/download?inline=1", rec.OutputAssetID)
		}
		m.broadcast(ctx, rec.WorkspaceID, rec.ID, "task.failed", payload)
	}

	return report, segErr
}
