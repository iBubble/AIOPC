package queue

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ReadinessProbe 判定指定模块所需的下游推理/媒体服务是否已就绪；返回 false 时本轮跳过且不消耗恢复次数。
type ReadinessProbe func(ctx context.Context, module, engine, subMode string) bool

// AutoRecoveryOptions 配置后台中断任务自动恢复调度器的周期、冷却时间与并发上限。
type AutoRecoveryOptions struct {
	StartupDelay   time.Duration
	Interval       time.Duration
	Cooldown       time.Duration
	MaxAttempts    int
	MaxPerTick     int
	MaxConcurrent  int
	ReadinessProbe ReadinessProbe
}

type autoResumeCandidate struct {
	Task
	ChargeQty  int
	PricingKey string
	Attempts   int
}

type autoResumeStore interface {
	ListAutoResumeCandidates(ctx context.Context, cutoff time.Time, maxAttempts int, limit int) ([]autoResumeCandidate, error)
	ClaimAutoResume(ctx context.Context, taskID, workspaceID string, nextAttempt int, nextBilling map[string]any, stage string) (bool, error)
	ResetFailedSegments(ctx context.Context, taskID string) error
	DisableAutoResume(ctx context.Context, taskID, workspaceID, stageHint string) error
}

// IsTransientInfraError 判断失败信息是否属于服务重启、连接中断或上游暂时不可用等可自动恢复故障。
func IsTransientInfraError(errMsg string) bool {
	low := strings.ToLower(strings.TrimSpace(errMsg))
	if low == "" {
		return false
	}
	for _, perm := range []string{
		"暂不支持", "参数错误", "积分不足", "不存在", "无权", "已取消",
		"watermark", "bad request", "unauthorized", "forbidden", "not found",
		"invalid", "http 400", "http 401", "http 403", "http 404", "http 422",
	} {
		if strings.Contains(low, perm) {
			return false
		}
	}
	for _, transient := range []string{
		"服务重启", "服务升级", "connection refused", "connection reset",
		"broken pipe", "unexpected eof", "eof", "dial tcp", "no route to host",
		"bad gateway", "service unavailable", "gateway timeout",
		"context deadline exceeded", "i/o timeout", "timeout",
		"http 502", "http 503", "http 504", "502 ", "503 ", "504 ",
		"media worker", "未就绪", "暂不可用", "服务忙",
	} {
		if strings.Contains(low, transient) {
			return true
		}
	}
	return false
}

type pgAutoResumeStore struct {
	pool *pgxpool.Pool
}

func (s pgAutoResumeStore) ListAutoResumeCandidates(ctx context.Context, cutoff time.Time, maxAttempts int, limit int) ([]autoResumeCandidate, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, workspace_id, user_id, module, sub_mode, engine, title,
		       COALESCE(progress, 0), COALESCE(seg_idx, 0), COALESCE(seg_total, 0),
		       COALESCE(output_asset_id, ''), params_snapshot, result_payload,
		       COALESCE(NULLIF(result_payload->>'auto_resume_attempts', ''), '0')::int
		FROM generation_tasks
		WHERE status = 'failed'
		  AND COALESCE((result_payload->>'auto_resume_pending')::boolean, false) = true
		  AND COALESCE(NULLIF(result_payload->>'auto_resume_attempts', ''), '0')::int < $1::int
		  AND updated_at <= $2::timestamptz
		ORDER BY COALESCE(NULLIF(result_payload->>'auto_resume_attempts', ''), '0')::int ASC, created_at ASC
		LIMIT $3::int
	`, maxAttempts, cutoff, limit)
	if err != nil {
		return nil, fmt.Errorf("查询待自动恢复任务失败: %w", err)
	}
	defer rows.Close()

	var out []autoResumeCandidate
	for rows.Next() {
		var cand autoResumeCandidate
		var paramsRaw, resRaw []byte
		if scanErr := rows.Scan(
			&cand.ID, &cand.WorkspaceID, &cand.UserID, &cand.Module, &cand.SubMode,
			&cand.Engine, &cand.Title, &cand.Progress, &cand.SegIdx, &cand.SegTotal,
			&cand.OutputAssetID, &paramsRaw, &resRaw, &cand.Attempts,
		); scanErr != nil {
			continue
		}
		cand.ParamsSnapshot = map[string]any{}
		cand.ResultPayload = map[string]any{}
		_ = json.Unmarshal(paramsRaw, &cand.ParamsSnapshot)
		_ = json.Unmarshal(resRaw, &cand.ResultPayload)
		cand.PricingKey, cand.ChargeQty = extractAutoBillingSpec(cand.ParamsSnapshot, cand.Module)
		out = append(out, cand)
	}
	return out, rows.Err()
}

func (s pgAutoResumeStore) ClaimAutoResume(ctx context.Context, taskID, workspaceID string, nextAttempt int, nextBilling map[string]any, stage string) (bool, error) {
	billingJSON := "null"
	if len(nextBilling) > 0 {
		if raw, err := json.Marshal(nextBilling); err == nil && len(raw) > 0 {
			billingJSON = string(raw)
		}
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE generation_tasks
		SET status = 'queued',
		    stage = $4::text,
		    error_message = '',
		    active_started_at = NULL,
		    finished_at = NULL,
		    params_snapshot = CASE WHEN jsonb_typeof($5::jsonb) = 'object'
		        THEN COALESCE(params_snapshot, '{}'::jsonb) || jsonb_build_object('_billing', $5::jsonb)
		        ELSE params_snapshot END,
		    result_payload = COALESCE(result_payload, '{}'::jsonb) || jsonb_build_object(
		        'auto_resume_pending', false,
		        'interrupted', false,
		        'auto_resume_attempts', $3::int,
		        'auto_resumed_at', NOW()
		    ),
		    updated_at = NOW()
		WHERE id = $1::text
		  AND workspace_id = $2::text
		  AND status = 'failed'
		  AND COALESCE((result_payload->>'auto_resume_pending')::boolean, false) = true
	`, taskID, workspaceID, nextAttempt, TruncateRunes(stage, 100), billingJSON)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s pgAutoResumeStore) ResetFailedSegments(ctx context.Context, taskID string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE task_segments
		SET status = 'queued', error_message = '', updated_at = NOW()
		WHERE task_id = $1::text AND status = 'failed'
	`, taskID)
	return err
}

func (s pgAutoResumeStore) DisableAutoResume(ctx context.Context, taskID, workspaceID, stageHint string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE generation_tasks
		SET stage = CASE WHEN $3::text <> '' THEN $3::text ELSE stage END,
		    result_payload = COALESCE(result_payload, '{}'::jsonb) || jsonb_build_object('auto_resume_pending', false),
		    updated_at = NOW()
		WHERE id = $1::text AND workspace_id = $2::text AND status = 'failed'
	`, taskID, workspaceID, TruncateRunes(stageHint, 100))
	return err
}

func extractAutoBillingSpec(params map[string]any, fallbackMod string) (string, int) {
	key := strings.TrimSpace(fallbackMod)
	qty := 1
	if params != nil {
		if b, ok := params["_billing"].(map[string]any); ok {
			if pk, ok := b["pricing_key"].(string); ok && strings.TrimSpace(pk) != "" {
				key = strings.TrimSpace(pk)
			}
			switch q := b["quantity"].(type) {
			case float64:
				if int(q) > 0 {
					qty = int(q)
				}
			case int:
				if q > 0 {
					qty = q
				}
			}
		}
	}
	return key, qty
}

// StartAutoRecoveryLoop 在后台定期扫描因重启或下游故障中断的任务，待依赖服务就绪后自动以「继续生成」模式恢复执行。
func (m *Manager) StartAutoRecoveryLoop(ctx context.Context, opts AutoRecoveryOptions) {
	if m == nil || m.pool == nil {
		return
	}
	if opts.StartupDelay <= 0 {
		opts.StartupDelay = 3 * time.Second
	}
	if opts.Interval <= 0 {
		opts.Interval = 15 * time.Second
	}
	go func() {
		timer := time.NewTimer(opts.StartupDelay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		if !m.IsShuttingDown() {
			m.RunAutoRecoveryTick(ctx, opts)
		}
		ticker := time.NewTicker(opts.Interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if m.IsShuttingDown() {
					return
				}
				m.RunAutoRecoveryTick(ctx, opts)
			}
		}
	}()
}

// RunAutoRecoveryTick 执行单轮自动恢复扫描，返回本轮成功恢复派发的任务数。
func (m *Manager) RunAutoRecoveryTick(ctx context.Context, opts AutoRecoveryOptions) int {
	if m == nil || m.pool == nil || m.IsShuttingDown() {
		return 0
	}
	return m.runAutoRecoveryTickWithStore(ctx, pgAutoResumeStore{pool: m.pool}, opts)
}

func (m *Manager) runAutoRecoveryTickWithStore(ctx context.Context, store autoResumeStore, opts AutoRecoveryOptions) int {
	if m == nil || store == nil || m.IsShuttingDown() {
		return 0
	}
	if opts.Cooldown <= 0 {
		opts.Cooldown = 20 * time.Second
	}
	if opts.MaxAttempts <= 0 {
		opts.MaxAttempts = 3
	}
	if opts.MaxPerTick <= 0 {
		opts.MaxPerTick = 3
	}
	if opts.MaxConcurrent <= 0 {
		opts.MaxConcurrent = 4
	}
	if m.ActiveTaskCount() >= opts.MaxConcurrent {
		return 0
	}
	cutoff := time.Now().Add(-opts.Cooldown)
	cands, err := store.ListAutoResumeCandidates(ctx, cutoff, opts.MaxAttempts, 20)
	if err != nil {
		slog.Warn("扫描待自动恢复任务失败", "error", err)
		return 0
	}
	resumed := 0
	hook := m.getPointsHook()
	for i := range cands {
		if ctx.Err() != nil || m.IsShuttingDown() || m.ActiveTaskCount() >= opts.MaxConcurrent || resumed >= opts.MaxPerTick {
			break
		}
		cand := cands[i]
		if !m.HasRetryHandler(cand.Module) {
			_ = store.DisableAutoResume(ctx, cand.ID, cand.WorkspaceID, "")
			continue
		}
		if opts.ReadinessProbe != nil && !opts.ReadinessProbe(ctx, cand.Module, cand.Engine, cand.SubMode) {
			// 下游引擎尚未恢复就绪：跳过本轮，绝不消耗 auto_resume_attempts 次数
			slog.Info("自动恢复等待依赖服务就绪", "task_id", cand.ID, "module", cand.Module, "sub_mode", cand.SubMode)
			continue
		}
		nextAttempt := cand.Attempts + 1
		autoRefID := fmt.Sprintf("%s:auto:%d", cand.ID, nextAttempt)
		var charged int64
		var nextBilling map[string]any
		if hook != nil {
			var cErr error
			if qh, ok := hook.(QtyPointsHook); ok {
				charged, _, cErr = qh.ChargeForTaskWithQty(ctx, cand.UserID, cand.WorkspaceID, cand.PricingKey, autoRefID, cand.Title, cand.ChargeQty)
			} else {
				charged, cErr = hook.ChargeForTask(ctx, cand.UserID, cand.WorkspaceID, cand.PricingKey, autoRefID, cand.Title)
			}
			if cErr != nil {
				slog.Warn("自动恢复预扣积分失败，暂停该任务自动恢复", "task_id", cand.ID, "error", cErr)
				_ = store.DisableAutoResume(ctx, cand.ID, cand.WorkspaceID, "自动恢复跳过：积分校验未通过")
				continue
			}
			nextBilling = map[string]any{"pricing_key": cand.PricingKey, "quantity": cand.ChargeQty, "charge_ref_id": autoRefID}
			if cand.ParamsSnapshot == nil {
				cand.ParamsSnapshot = map[string]any{}
			}
			cand.ParamsSnapshot["_billing"] = nextBilling
		}
		claimed, cErr := store.ClaimAutoResume(ctx, cand.ID, cand.WorkspaceID, nextAttempt, nextBilling, "服务已恢复，自动继续生成")
		if cErr != nil || !claimed {
			if cErr != nil {
				slog.Warn("自动恢复抢占任务失败", "task_id", cand.ID, "error", cErr)
			}
			if charged > 0 && hook != nil {
				_, _ = hook.RefundForTask(context.WithoutCancel(ctx), cand.UserID, cand.WorkspaceID, autoRefID, "自动恢复并发抢占取消预扣")
			}
			continue
		}
		_ = store.ResetFailedSegments(ctx, cand.ID)
		if cand.ParamsSnapshot == nil {
			cand.ParamsSnapshot = map[string]any{}
		}
		cand.ParamsSnapshot["_retry_mode"] = RetryModeResume
		cand.Task.Status = StatusQueued
		cand.Task.RetryMode = RetryModeResume
		m.broadcast(ctx, cand.WorkspaceID, cand.ID, "task.progress", map[string]any{
			"id": cand.ID, "task_id": cand.ID, "module": cand.Module, "status": StatusQueued,
			"progress": cand.Progress, "seg_idx": cand.SegIdx, "seg_total": cand.SegTotal,
			"stage": "服务已恢复，自动继续生成", "output_asset_id": cand.OutputAssetID, "updated_at": time.Now(),
		})
		dispatched, dErr := m.DispatchRetry(&cand.Task)
		if dErr != nil || !dispatched {
			if charged > 0 && hook != nil {
				_, _ = hook.RefundForTask(context.WithoutCancel(ctx), cand.UserID, cand.WorkspaceID, autoRefID, "自动恢复启动失败退还积分")
			}
			errMsg := "自动恢复派发失败"
			if dErr != nil {
				errMsg = dErr.Error()
			}
			_ = m.UpdateProgress(context.WithoutCancel(ctx), cand.WorkspaceID, cand.ID, StatusFailed, 0, 0, 0, "自动恢复启动失败", errMsg, "", nil)
			continue
		}
		slog.Info("中断任务已自动触发断点续跑", "task_id", cand.ID, "module", cand.Module, "sub_mode", cand.SubMode, "attempt", nextAttempt, "seg_idx", cand.SegIdx, "seg_total", cand.SegTotal)
		resumed++
	}
	return resumed
}
