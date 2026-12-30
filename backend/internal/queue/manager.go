package queue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/ai-opc/opc-server/internal/sse"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// updateTaskProgressSQL 为全平台任务进度更新唯一 SQL：严格保证每个 $N 对应单一 PostgreSQL 类型，杜绝 SQLSTATE 42P08。
const updateTaskProgressSQL = `
	UPDATE generation_tasks
	SET status=$3::text,
	    progress=$4::int,
	    seg_idx=$5::int,
	    seg_total=$6::int,
	    stage=$7::text,
	    error_message=$8::text,
	    output_asset_id=COALESCE($9::text, output_asset_id),
	    result_payload=COALESCE($10::jsonb, result_payload),
	    started_at=COALESCE(started_at, CASE WHEN $3::text IN ('running','segmented') THEN NOW() ELSE NULL END),
	    finished_at=COALESCE($11::timestamptz, finished_at),
	    updated_at=NOW()
	WHERE id=$1::text AND workspace_id=$2::text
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
	WatermarkConfirmed bool           `json:"watermark_confirmed"`
	PricingKey         string         `json:"-"`
	PricingQuantity    int            `json:"-"`
	ChargeRefID        string         `json:"-"`
	CreatedAt          time.Time      `json:"created_at"`
	UpdatedAt          time.Time      `json:"updated_at"`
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

// Manager 维护任务状态持久化、租户隔离取消句柄注册、断点重试分发与 SSE 实时广播。
type Manager struct {
	pool          *pgxpool.Pool
	broker        *sse.Broker
	mu            sync.Mutex
	cancels       map[string]cancelEntry
	taskOwners    map[string]string
	taskModules   map[string]string
	retryHandlers map[string]RetryHandler
	pointsHook    PointsHook
}

// NewManager 初始化异步任务管理器。
func NewManager(pool *pgxpool.Pool, broker *sse.Broker) *Manager {
	return &Manager{
		pool:          pool,
		broker:        broker,
		cancels:       make(map[string]cancelEntry),
		taskOwners:    make(map[string]string),
		taskModules:   make(map[string]string),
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
	if status == StatusCompleted || status == StatusFailed || status == StatusCancelled {
		now := time.Now()
		finishedAt = &now
	}
	return outPtr, resultPtr, finishedAt
}

// UpdateProgress 更新任务状态、百分比、分段进度与产出（强制按 workspace_id 租户隔离），并实时向 SSE 推送。
func (m *Manager) UpdateProgress(ctx context.Context, workspaceID, taskID, status string, progress, segIdx, segTotal int, stage, errMsg, outputAssetID string, result map[string]any) error {
	if workspaceID == "" || taskID == "" {
		return ErrTaskNotFoundOrForbidden
	}
	stage = TruncateRunes(stage, 100)
	if m.pool != nil {
		outPtr, resultPtr, finishedAt := buildProgressNullableArgs(status, outputAssetID, result)
		tag, err := m.pool.Exec(ctx, updateTaskProgressSQL,
			taskID, workspaceID, status, progress, segIdx, segTotal, stage, errMsg, outPtr, resultPtr, finishedAt,
		)
		if err != nil {
			slog.Error("更新异步任务状态 SQL 执行失败",
				"task_id", taskID, "workspace_id", workspaceID, "status", status, "progress", progress, "error", err)
			return fmt.Errorf("更新异步任务状态失败: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrTaskNotFoundOrForbidden
		}
	}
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
		"id":              taskID,
		"task_id":         taskID,
		"module":          mod,
		"status":          status,
		"progress":        progress,
		"seg_idx":         segIdx,
		"seg_total":       segTotal,
		"stage":           stage,
		"error_message":   errMsg,
		"output_asset_id": outputAssetID,
		"updated_at":      time.Now(),
	}
	if outputAssetID != "" {
		payload["output_url"] = fmt.Sprintf("/api/v1/assets/%s/download?inline=1", outputAssetID)
	}
	if len(result) > 0 {
		payload["result_payload"] = sanitizeBroadcastResult(result)
	}
	m.broadcast(ctx, workspaceID, taskID, evType, payload)
	return nil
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
