package queue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ai-opc/opc-server/internal/sse"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// updateTaskProgressSQL 为全平台任务进度更新唯一 SQL：严格保证每个 $N 对应单一 PostgreSQL 类型，杜绝 SQLSTATE 42P08。
// 当写入 failed / cancelled 且入参 progress/seg_idx/seg_total 为 0 时，自动保留已落库的断点进度。
const updateTaskProgressSQL = `
	UPDATE generation_tasks
	SET status=$3::text,
	    progress=CASE WHEN $3::text IN ('failed','cancelled') AND $4::int = 0 THEN progress ELSE $4::int END,
	    seg_idx=CASE WHEN $3::text IN ('failed','cancelled') AND $5::int = 0 THEN seg_idx ELSE $5::int END,
	    seg_total=CASE WHEN $3::text IN ('failed','cancelled') AND $6::int = 0 THEN seg_total ELSE $6::int END,
	    stage=$7::text,
	    error_message=$8::text,
	    output_asset_id=COALESCE($9::text, output_asset_id),
	    result_payload=COALESCE($10::jsonb, result_payload),
	    started_at=CASE
	        WHEN $3::text IN ('running','segmented') THEN COALESCE(started_at, NOW())
	        WHEN $3::text IN ('completed','pending_review') THEN COALESCE(started_at, created_at)
	        ELSE started_at
	    END,
	    active_duration_ms=CASE
	        WHEN active_started_at IS NOT NULL AND $3::text NOT IN ('running','segmented')
	            THEN active_duration_ms + GREATEST(0, FLOOR(EXTRACT(EPOCH FROM (NOW() - active_started_at)) * 1000))::bigint
	        ELSE active_duration_ms
	    END,
	    active_started_at=CASE
	        WHEN $3::text IN ('running','segmented') THEN COALESCE(active_started_at, NOW())
	        ELSE NULL
	    END,
	    finished_at=CASE
	        WHEN $3::text IN ('queued','running','segmented') THEN NULL
	        WHEN $3::text = 'pending_review' THEN COALESCE($11::timestamptz, NOW())
	        WHEN $3::text = 'completed' THEN COALESCE(finished_at, COALESCE($11::timestamptz, NOW()))
	        ELSE COALESCE($11::timestamptz, finished_at)
	    END,
	    updated_at=NOW()
	WHERE id=$1::text AND workspace_id=$2::text
	RETURNING COALESCE(progress, 0), COALESCE(seg_idx, 0), COALESCE(seg_total, 0), COALESCE(output_asset_id, ''),
	          started_at, finished_at, active_started_at, COALESCE(active_duration_ms, 0)
`

// 异步任务状态机标准枚举。
const (
	StatusQueued        = "queued"
	StatusRunning       = "running"
	StatusSegmented     = "segmented"
	StatusPendingReview = "pending_review"
	StatusCompleted     = "completed"
	StatusCancelled     = "cancelled"
	StatusFailed        = "failed"

	RetryModeResume  = "resume"
	RetryModeRestart = "restart"
)

// Task 描述统一的异步生成任务实体。
type Task struct {
	ID                 string         `json:"id"`
	WorkspaceID        string         `json:"workspace_id"`
	UserID             string         `json:"user_id"`
	Module             string         `json:"module"`
	SubMode            string         `json:"sub_mode"`
	Engine             string         `json:"engine"`
	RemoteTaskID       string         `json:"remote_task_id"`
	Title              string         `json:"title"`
	Status             string         `json:"status"`
	Progress           int            `json:"progress"`
	SegIdx             int            `json:"seg_idx"`
	SegTotal           int            `json:"seg_total"`
	Stage              string         `json:"stage"`
	ErrorMessage       string         `json:"error_message"`
	ParamsSnapshot     map[string]any `json:"params_snapshot"`
	ResultPayload      map[string]any `json:"result_payload"`
	OutputAssetID      string         `json:"output_asset_id"`
	WatermarkConfirmed   bool           `json:"watermark_confirmed"`
	RetryMode            string         `json:"retry_mode,omitempty"`
	PricingKey           string         `json:"-"`
	PricingQuantity      int            `json:"-"`
	ChargeRefID          string         `json:"-"`
	StartedAt            *time.Time     `json:"started_at,omitempty"`
	FinishedAt           *time.Time     `json:"finished_at,omitempty"`
	ActiveStartedAt      *time.Time     `json:"active_started_at,omitempty"`
	ActiveDurationMs     int64          `json:"active_duration_ms"`
	GenerationDurationMs int64          `json:"generation_duration_ms"`
	CreatedAt            time.Time      `json:"created_at"`
	UpdatedAt            time.Time      `json:"updated_at"`
}

// ComputeGenerationDurationMs 计算扣除排队/暂停/等待人工验收后的净耗时（毫秒）。
func ComputeGenerationDurationMs(status string, activeDurationMs int64, activeStartedAt *time.Time, now time.Time) int64 {
	base := activeDurationMs
	if base < 0 {
		base = 0
	}
	if (status == StatusRunning || status == StatusSegmented) && activeStartedAt != nil {
		delta := now.Sub(*activeStartedAt).Milliseconds()
		if delta > 0 {
			base += delta
		}
	}
	return base
}

// ErrTaskNotFoundOrForbidden 表示任务不存在或当前工作空间无权访问/操作该任务。
var ErrTaskNotFoundOrForbidden = errors.New("任务不存在或无权操作")

type cancelEntry struct {
	workspaceID string
	cancel      context.CancelFunc
}

// RetryHandler 定义按模块注册的异步任务断点重试执行器。
type RetryHandler func(task *Task) error

// PointsHook 定义异步任务创建预扣与失败/取消退还积分的钩子接口。
type PointsHook interface {
	ChargeForTask(ctx context.Context, userID, workspaceID, module, taskID, title string) (int64, error)
	RefundForTask(ctx context.Context, userID, workspaceID, taskID, reason string) (int64, error)
}

// QtyPointsHook 定义支持按单价规则键、计费数量及自定义扣费流水 refID 的扩展预扣钩子。
type QtyPointsHook interface {
	ChargeForTaskWithQty(ctx context.Context, userID, workspaceID, pricingKey, chargeRefID, title string, qty int) (charged int64, unitCost int64, err error)
}

type taskTimingState struct {
	startedAt        *time.Time
	finishedAt       *time.Time
	activeStartedAt  *time.Time
	activeDurationMs int64
}

// Manager 维护任务状态持久化、租户隔离取消句柄注册、断点重试分发与 SSE 实时广播。
type Manager struct {
	pool          *pgxpool.Pool
	broker        *sse.Broker
	mu            sync.Mutex
	cancels       map[string]cancelEntry
	taskOwners    map[string]string
	taskModules   map[string]string
	taskTimings   map[string]*taskTimingState
	retryHandlers map[string]RetryHandler
	pointsHook    PointsHook
	shuttingDown  atomic.Bool
}

// NewManager 初始化异步任务管理器。
func NewManager(pool *pgxpool.Pool, broker *sse.Broker) *Manager {
	return &Manager{
		pool:          pool,
		broker:        broker,
		cancels:       make(map[string]cancelEntry),
		taskOwners:    make(map[string]string),
		taskModules:   make(map[string]string),
		taskTimings:   make(map[string]*taskTimingState),
		retryHandlers: make(map[string]RetryHandler),
	}
}

// SetPointsHook 绑定积分预扣与退还服务钩子。
func (m *Manager) SetPointsHook(hook PointsHook) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.pointsHook = hook
	m.mu.Unlock()
}

func (m *Manager) getPointsHook() PointsHook {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	hook := m.pointsHook
	m.mu.Unlock()
	return hook
}

// RegisterRetryHandler 注册指定业务模块的断点重试执行器。
func (m *Manager) RegisterRetryHandler(module string, fn RetryHandler) {
	if m == nil || module == "" || fn == nil {
		return
	}
	m.mu.Lock()
	if m.retryHandlers == nil {
		m.retryHandlers = make(map[string]RetryHandler)
	}
	m.retryHandlers[module] = fn
	m.mu.Unlock()
}

// DispatchRetry 依据任务所属模块派发真正的断点重试执行器；返回是否命中执行器及派发错误。
func (m *Manager) DispatchRetry(task *Task) (bool, error) {
	if m == nil || task == nil || task.Module == "" {
		return false, nil
	}
	m.mu.Lock()
	fn := m.retryHandlers[task.Module]
	if task.ID != "" && task.WorkspaceID != "" {
		m.taskOwners[task.ID] = task.WorkspaceID
		m.taskModules[task.ID] = task.Module
	}
	m.mu.Unlock()
	if fn == nil {
		return false, nil
	}
	return true, fn(task)
}

// BeginShutdown 标记队列进入服务优雅停机阶段，停止将停机引发的取消覆写为人工取消，并通知在途协程平滑退出。
func (m *Manager) BeginShutdown() {
	if m == nil {
		return
	}
	m.shuttingDown.Store(true)
	m.mu.Lock()
	cancels := make([]context.CancelFunc, 0, len(m.cancels))
	for _, entry := range m.cancels {
		if entry.cancel != nil {
			cancels = append(cancels, entry.cancel)
		}
	}
	m.mu.Unlock()
	for _, fn := range cancels {
		fn()
	}
}

// IsShuttingDown 返回队列是否已进入优雅停机阶段。
func (m *Manager) IsShuttingDown() bool {
	return m != nil && m.shuttingDown.Load()
}

// ActiveTaskCount 返回当前登记在途的运行中任务数量。
func (m *Manager) ActiveTaskCount() int {
	if m == nil {
		return 0
	}
	m.mu.Lock()
	n := len(m.cancels)
	m.mu.Unlock()
	return n
}

// HasRetryHandler 判断指定模块是否已注册原地重试/恢复执行器。
func (m *Manager) HasRetryHandler(module string) bool {
	if m == nil || module == "" {
		return false
	}
	m.mu.Lock()
	_, ok := m.retryHandlers[module]
	m.mu.Unlock()
	return ok
}

// TruncateRunes 按 Unicode 字符安全截断字符串，避免触发列宽限制（如历史库 VARCHAR(120) SQLSTATE 22001）。
func TruncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	if maxRunes <= 3 {
		return string(runes[:maxRunes])
	}
	return string(runes[:maxRunes-3]) + "..."
}

// Create 在数据库中新建 queued 状态任务并发布 task.created 事件。
func (m *Manager) Create(ctx context.Context, t *Task) (*Task, error) {
	if m.pool == nil {
		return nil, errors.New("数据库连接池未初始化")
	}
	if t.ID == "" {
		t.ID = "tsk_" + uuid.NewString()[:12]
	}
	if t.Status == "" {
		t.Status = StatusQueued
	}
	if t.Engine == "" {
		t.Engine = "srvor_local"
	}
	t.Title = TruncateRunes(t.Title, 160)
	t.Stage = TruncateRunes(t.Stage, 100)
	t.SubMode = TruncateRunes(t.SubMode, 60)

	pricingKey := t.PricingKey
	if pricingKey == "" {
		pricingKey = t.Module
	}
	qty := t.PricingQuantity
	if qty <= 0 {
		qty = 1
	}
	chargeRefID := t.ChargeRefID
	if chargeRefID == "" {
		chargeRefID = t.ID
	}

	snapMap := make(map[string]any, len(t.ParamsSnapshot)+1)
	for k, v := range t.ParamsSnapshot {
		snapMap[k] = v
	}
	snapMap["_billing"] = map[string]any{
		"pricing_key":   pricingKey,
		"quantity":      qty,
		"charge_ref_id": chargeRefID,
	}
	t.ParamsSnapshot = snapMap

	paramsBytes, _ := json.Marshal(nonNilMap(t.ParamsSnapshot))
	resBytes, _ := json.Marshal(nonNilMap(t.ResultPayload))
	now := time.Now()
	t.CreatedAt, t.UpdatedAt = now, now

	var charged int64
	if hook := m.getPointsHook(); hook != nil {
		var chargeErr error
		if qHook, ok := hook.(QtyPointsHook); ok {
			charged, _, chargeErr = qHook.ChargeForTaskWithQty(ctx, t.UserID, t.WorkspaceID, pricingKey, chargeRefID, t.Title, qty)
		} else {
			charged, chargeErr = hook.ChargeForTask(ctx, t.UserID, t.WorkspaceID, pricingKey, chargeRefID, t.Title)
		}
		if chargeErr != nil {
			return nil, chargeErr
		}
	}

	_, err := m.pool.Exec(ctx, `
		INSERT INTO generation_tasks(id, workspace_id, user_id, module, sub_mode, engine, title, status, progress, seg_idx, seg_total, stage, params_snapshot, result_payload)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13::jsonb,$14::jsonb)
	`, t.ID, t.WorkspaceID, t.UserID, t.Module, t.SubMode, t.Engine, t.Title, t.Status, t.Progress, t.SegIdx, t.SegTotal, t.Stage, string(paramsBytes), string(resBytes))
	if err != nil {
		if charged > 0 {
			if hook := m.getPointsHook(); hook != nil {
				refundCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
				if _, rErr := hook.RefundForTask(refundCtx, t.UserID, t.WorkspaceID, chargeRefID, "任务入库失败自动退还积分"); rErr != nil {
					slog.Error("任务入库失败退还预扣积分异常", "task_id", t.ID, "charge_ref_id", chargeRefID, "user_id", t.UserID, "error", rErr)
				}
				cancel()
			}
		}
		return nil, fmt.Errorf("创建任务失败: %w", err)
	}
	m.mu.Lock()
	m.taskOwners[t.ID] = t.WorkspaceID
	if t.Module != "" {
		m.taskModules[t.ID] = t.Module
	}
	m.mu.Unlock()
	m.broadcast(ctx, t.WorkspaceID, t.ID, "task.created", t)
	return t, nil
}

// RegisterWorkspaceCancel 注册带工作空间强绑定的运行中任务取消句柄。
func (m *Manager) RegisterWorkspaceCancel(workspaceID, taskID string, cancel context.CancelFunc) {
	m.mu.Lock()
	m.cancels[taskID] = cancelEntry{workspaceID: workspaceID, cancel: cancel}
	if workspaceID != "" {
		m.taskOwners[taskID] = workspaceID
	}
	m.mu.Unlock()
}

// RegisterCancel 兼容旧签名注册运行中任务取消句柄，并自动关联 Create 时登记的工作空间。
func (m *Manager) RegisterCancel(taskID string, cancel context.CancelFunc) {
	m.mu.Lock()
	wsID := m.taskOwners[taskID]
	m.cancels[taskID] = cancelEntry{workspaceID: wsID, cancel: cancel}
	m.mu.Unlock()
}

// RegisterTaskModule 登记任务归属模块（供无 DB 降级场景或测试直接指定模块过滤）。
func (m *Manager) RegisterTaskModule(taskID, module string) {
	if taskID == "" || module == "" {
		return
	}
	m.mu.Lock()
	m.taskModules[taskID] = module
	m.mu.Unlock()
}

// UnregisterCancel 释放已完成任务的取消句柄、归属与模块缓存。
func (m *Manager) UnregisterCancel(taskID string) {
	m.mu.Lock()
	delete(m.cancels, taskID)
	delete(m.taskOwners, taskID)
	delete(m.taskModules, taskID)
	m.mu.Unlock()
}

// BelongsToWorkspace 校验指定任务是否归属于目标工作空间（供 SSE 订阅与状态控制防 IDOR）。
func (m *Manager) BelongsToWorkspace(ctx context.Context, workspaceID, taskID string) (bool, error) {
	if workspaceID == "" || taskID == "" {
		return false, nil
	}
	if m.pool != nil {
		var exists bool
		err := m.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM generation_tasks WHERE id=$1 AND workspace_id=$2)`, taskID, workspaceID).Scan(&exists)
		return exists, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if owner, ok := m.taskOwners[taskID]; ok {
		return owner == workspaceID, nil
	}
	if entry, ok := m.cancels[taskID]; ok && entry.workspaceID != "" {
		return entry.workspaceID == workspaceID, nil
	}
	return false, nil
}

// buildProgressNullableArgs 构造严格带类型的可空指针参数，避免 pgx 传递 untyped nil 或触发 42P08。
func buildProgressNullableArgs(status, outputAssetID string, result map[string]any) (outPtr *string, resultPtr *string, finishedAt *time.Time) {
	if outputAssetID != "" {
		v := outputAssetID
		outPtr = &v
	}
	if len(result) > 0 {
		clean := sanitizeBroadcastResult(result)
		if raw, err := json.Marshal(clean); err == nil && len(raw) > 0 && string(raw) != "{}" && string(raw) != "null" {
			s := string(raw)
			resultPtr = &s
		}
	}
	if status == StatusPendingReview || status == StatusCompleted || status == StatusFailed || status == StatusCancelled {
		now := time.Now()
		finishedAt = &now
	}
	return outPtr, resultPtr, finishedAt
}

// ResetTaskTiming 清空内存任务计时状态（用于无数据库单测或从头重跑）。
func (m *Manager) ResetTaskTiming(taskID string) {
	if m == nil || taskID == "" {
		return
	}
	m.mu.Lock()
	delete(m.taskTimings, taskID)
	m.mu.Unlock()
}

func (m *Manager) updateMemTiming(taskID, status string, now time.Time) (*time.Time, *time.Time, *time.Time, int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.taskTimings == nil {
		m.taskTimings = make(map[string]*taskTimingState)
	}
	st, ok := m.taskTimings[taskID]
	if !ok {
		st = &taskTimingState{}
		m.taskTimings[taskID] = st
	}
	switch status {
	case StatusRunning, StatusSegmented:
		if st.startedAt == nil {
			t := now
			st.startedAt = &t
		}
		if st.activeStartedAt == nil {
			t := now
			st.activeStartedAt = &t
		}
		st.finishedAt = nil
	case StatusQueued:
		if st.activeStartedAt != nil {
			delta := now.Sub(*st.activeStartedAt).Milliseconds()
			if delta > 0 {
				st.activeDurationMs += delta
			}
			st.activeStartedAt = nil
		}
		st.finishedAt = nil
	case StatusPendingReview:
		if st.startedAt == nil {
			t := now
			st.startedAt = &t
		}
		if st.activeStartedAt != nil {
			delta := now.Sub(*st.activeStartedAt).Milliseconds()
			if delta > 0 {
				st.activeDurationMs += delta
			}
			st.activeStartedAt = nil
		}
		t := now
		st.finishedAt = &t
	case StatusCompleted:
		if st.startedAt == nil {
			t := now
			st.startedAt = &t
		}
		if st.activeStartedAt != nil {
			delta := now.Sub(*st.activeStartedAt).Milliseconds()
			if delta > 0 {
				st.activeDurationMs += delta
			}
			st.activeStartedAt = nil
		}
		if st.finishedAt == nil {
			t := now
			st.finishedAt = &t
		}
	default:
		if st.activeStartedAt != nil {
			delta := now.Sub(*st.activeStartedAt).Milliseconds()
			if delta > 0 {
				st.activeDurationMs += delta
			}
			st.activeStartedAt = nil
		}
		if st.finishedAt == nil {
			t := now
			st.finishedAt = &t
		}
	}
	cloneTimePtr := func(src *time.Time) *time.Time {
		if src == nil {
			return nil
		}
		cp := *src
		return &cp
	}
	return cloneTimePtr(st.startedAt), cloneTimePtr(st.finishedAt), cloneTimePtr(st.activeStartedAt), st.activeDurationMs
}

// UpdateProgress 更新任务状态、百分比、分段进度与产出（强制按 workspace_id 租户隔离），并实时向 SSE 推送。
func (m *Manager) UpdateProgress(ctx context.Context, workspaceID, taskID, status string, progress, segIdx, segTotal int, stage, errMsg, outputAssetID string, result map[string]any) error {
	if workspaceID == "" || taskID == "" {
		return ErrTaskNotFoundOrForbidden
	}
	if m.IsShuttingDown() && (status == StatusCancelled || status == StatusFailed) {
		return nil
	}
	stage = TruncateRunes(stage, 100)
	var cleanResult map[string]any
	if len(result) > 0 {
		cleanResult = make(map[string]any, len(result))
		for k, v := range result {
			cleanResult[k] = v
		}
		if status == StatusCompleted || status == StatusCancelled {
			stripAutoResumeKeys(cleanResult)
		}
	}
	effProgress, effSegIdx, effSegTotal, effOutID := progress, segIdx, segTotal, outputAssetID
	var startedAt, finishedAt, activeStartedAt *time.Time
	var activeDurationMs int64
	now := time.Now()
	if m.pool != nil {
		outPtr, resultPtr, finArg := buildProgressNullableArgs(status, outputAssetID, cleanResult)
		err := m.pool.QueryRow(ctx, updateTaskProgressSQL,
			taskID, workspaceID, status, progress, segIdx, segTotal, stage, errMsg, outPtr, resultPtr, finArg,
		).Scan(&effProgress, &effSegIdx, &effSegTotal, &effOutID, &startedAt, &finishedAt, &activeStartedAt, &activeDurationMs)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrTaskNotFoundOrForbidden
		}
		if err != nil {
			slog.Error("更新异步任务状态 SQL 执行失败",
				"task_id", taskID, "workspace_id", workspaceID, "status", status, "progress", progress, "error", err)
			return fmt.Errorf("更新异步任务状态失败: %w", err)
		}
		if status == StatusCompleted || status == StatusCancelled {
			_, _ = m.pool.Exec(context.WithoutCancel(ctx), `
				UPDATE generation_tasks
				SET result_payload = COALESCE(result_payload, '{}'::jsonb)
				    - 'auto_resume_pending' - 'interrupted' - 'interrupted_reason' - 'recoverable_fault' - 'auto_resume_stage'
				WHERE id=$1::text AND workspace_id=$2::text
			`, taskID, workspaceID)
		} else if status == StatusFailed && IsTransientInfraError(errMsg) {
			var pending bool
			if fErr := m.pool.QueryRow(context.WithoutCancel(ctx), `
				UPDATE generation_tasks
				SET result_payload = COALESCE(result_payload, '{}'::jsonb) || jsonb_build_object(
				    'interrupted', true,
				    'interrupted_reason', 'upstream_fault',
				    'recoverable_fault', true,
				    'auto_resume_pending', CASE WHEN COALESCE(NULLIF(result_payload->>'auto_resume_attempts',''), '0')::int < 3 THEN true ELSE false END
				)
				WHERE id=$1::text AND workspace_id=$2::text AND status='failed'
				RETURNING COALESCE((result_payload->>'auto_resume_pending')::boolean, false)
			`, taskID, workspaceID).Scan(&pending); fErr == nil {
				if cleanResult == nil {
					cleanResult = map[string]any{}
				}
				cleanResult["interrupted"] = true
				cleanResult["interrupted_reason"] = "upstream_fault"
				cleanResult["recoverable_fault"] = true
				cleanResult["auto_resume_pending"] = pending
			}
		}
	} else {
		startedAt, finishedAt, activeStartedAt, activeDurationMs = m.updateMemTiming(taskID, status, now)
	}
	genDurationMs := ComputeGenerationDurationMs(status, activeDurationMs, activeStartedAt, now)
	evType := "task.progress"
	switch status {
	case StatusCompleted:
		evType = "task.completed"
	case StatusFailed:
		evType = "task.failed"
	case StatusCancelled:
		evType = "task.cancelled"
	}
	if status == StatusFailed || status == StatusCancelled {
		if hook := m.getPointsHook(); hook != nil {
			reason := "任务执行失败自动退还积分"
			if status == StatusCancelled {
				reason = "任务已取消自动退还积分"
			}
			chargeRefID := m.lookupChargeRefID(ctx, workspaceID, taskID)
			refundCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			if _, rErr := hook.RefundForTask(refundCtx, "", workspaceID, chargeRefID, reason); rErr != nil {
				slog.Warn("任务终态自动退还积分失败", "task_id", taskID, "charge_ref_id", chargeRefID, "workspace_id", workspaceID, "status", status, "error", rErr)
			}
			cancel()
		}
	}
	mod := m.lookupTaskModule(ctx, workspaceID, taskID)
	payload := map[string]any{
		"id":                     taskID,
		"task_id":                taskID,
		"module":                 mod,
		"status":                 status,
		"progress":               effProgress,
		"seg_idx":                effSegIdx,
		"seg_total":              effSegTotal,
		"stage":                  stage,
		"error_message":          errMsg,
		"output_asset_id":        effOutID,
		"started_at":             startedAt,
		"finished_at":            finishedAt,
		"active_started_at":      activeStartedAt,
		"active_duration_ms":     activeDurationMs,
		"generation_duration_ms": genDurationMs,
		"updated_at":             now,
	}
	if effOutID != "" {
		payload["output_url"] = fmt.Sprintf("/api/v1/assets/%s/download?inline=1", effOutID)
	}
	if len(cleanResult) > 0 {
		payload["result_payload"] = sanitizeBroadcastResult(cleanResult)
	}
	m.broadcast(ctx, workspaceID, taskID, evType, payload)
	return nil
}

func stripAutoResumeKeys(m map[string]any) {
	if len(m) == 0 {
		return
	}
	delete(m, "auto_resume_pending")
	delete(m, "interrupted")
	delete(m, "interrupted_reason")
	delete(m, "recoverable_fault")
	delete(m, "auto_resume_stage")
}

func (m *Manager) lookupChargeRefID(ctx context.Context, workspaceID, taskID string) string {
	if m.pool == nil {
		return taskID
	}
	qCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	var refID string
	if err := m.pool.QueryRow(qCtx, `
		SELECT COALESCE(NULLIF(params_snapshot->'_billing'->>'charge_ref_id', ''), id)
		FROM generation_tasks WHERE id=$1 AND workspace_id=$2
	`, taskID, workspaceID).Scan(&refID); err == nil && refID != "" {
		return refID
	}
	return taskID
}

func (m *Manager) lookupTaskModule(ctx context.Context, workspaceID, taskID string) string {
	m.mu.Lock()
	mod := m.taskModules[taskID]
	m.mu.Unlock()
	if mod != "" || m.pool == nil {
		return mod
	}
	qCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	if err := m.pool.QueryRow(qCtx, `SELECT module FROM generation_tasks WHERE id=$1 AND workspace_id=$2`, taskID, workspaceID).Scan(&mod); err == nil && mod != "" {
		m.mu.Lock()
		m.taskModules[taskID] = mod
		m.mu.Unlock()
	}
	return mod
}

// sanitizeBroadcastResult 通过 JSON 往返剥离任意嵌套层级的 abs_path，防止物理绝对路径进入 SSE 广播。
func sanitizeBroadcastResult(in map[string]any) map[string]any {
	if len(in) == 0 {
		return nil
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return in
	}
	var decoded any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return in
	}
	cleaned, ok := stripAbsPathValue(decoded).(map[string]any)
	if !ok {
		return in
	}
	return cleaned
}

func stripAbsPathValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			if k == "abs_path" || k == "AbsPath" {
				continue
			}
			out[k] = stripAbsPathValue(val)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = stripAbsPathValue(item)
		}
		return out
	default:
		return v
	}
}

// Cancel 按工作空间强隔离中止运行中任务并标记 cancelled，严防跨租户越权取消。
func (m *Manager) Cancel(ctx context.Context, workspaceID, taskID string) error {
	if workspaceID == "" || taskID == "" {
		return ErrTaskNotFoundOrForbidden
	}
	// 先检查内存记录的工作空间归属，防止跨租户直接触发他人取消句柄
	m.mu.Lock()
	entry, hasCancel := m.cancels[taskID]
	owner := entry.workspaceID
	if owner == "" {
		owner = m.taskOwners[taskID]
	}
	m.mu.Unlock()
	if owner != "" && owner != workspaceID {
		return ErrTaskNotFoundOrForbidden
	}
	if m.pool == nil && owner == "" {
		return ErrTaskNotFoundOrForbidden
	}

	// 数据库侧先执行带 workspace_id 过滤的原子状态更新，确认归属后再触发上下文取消
	if err := m.UpdateProgress(ctx, workspaceID, taskID, StatusCancelled, 0, 0, 0, "用户已取消", "", "", nil); err != nil {
		return err
	}
	m.mu.Lock()
	if cur, ok := m.cancels[taskID]; ok && (cur.workspaceID == "" || cur.workspaceID == workspaceID) {
		delete(m.cancels, taskID)
		delete(m.taskOwners, taskID)
		delete(m.taskModules, taskID)
		m.mu.Unlock()
		if cur.cancel != nil {
			cur.cancel()
		}
		return nil
	}
	delete(m.taskOwners, taskID)
	delete(m.taskModules, taskID)
	m.mu.Unlock()
	if hasCancel && entry.cancel != nil && (entry.workspaceID == "" || entry.workspaceID == workspaceID) {
		entry.cancel()
	}
	return nil
}

func (m *Manager) broadcast(ctx context.Context, workspaceID, taskID, evType string, payload any) {
	if m.broker == nil {
		return
	}
	pubCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	ev := sse.Event{Type: evType, Data: payload}
	_ = m.broker.Publish(pubCtx, sse.WorkspaceChannel(workspaceID), ev)
	_ = m.broker.Publish(pubCtx, sse.TaskChannel(taskID), ev)
}

func nonNilMap(in map[string]any) map[string]any {
	if in == nil {
		return map[string]any{}
	}
	return in
}
