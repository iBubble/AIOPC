package queue

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ai-opc/opc-server/internal/sse"
)

func TestWorkspaceIsolationOnCancelAndBelongs(t *testing.T) {
	mgr := NewManager(nil, sse.NewBroker(nil))
	var cancelled atomic.Bool
	mgr.RegisterWorkspaceCancel("ws_alice", "tsk_001", func() {
		cancelled.Store(true)
	})

	// 校验归属判断
	okAlice, err := mgr.BelongsToWorkspace(context.Background(), "ws_alice", "tsk_001")
	if err != nil || !okAlice {
		t.Fatalf("合法租户归属判断失败: ok=%v err=%v", okAlice, err)
	}
	okBob, err := mgr.BelongsToWorkspace(context.Background(), "ws_bob", "tsk_001")
	if err != nil || okBob {
		t.Fatalf("跨租户归属判断应返回 false: ok=%v err=%v", okBob, err)
	}

	// 跨租户尝试取消必须被拒绝且绝不触发原任务 cancel()
	err = mgr.Cancel(context.Background(), "ws_bob", "tsk_001")
	if !errors.Is(err, ErrTaskNotFoundOrForbidden) {
		t.Fatalf("跨租户取消期望 ErrTaskNotFoundOrForbidden，实际: %v", err)
	}
	if cancelled.Load() {
		t.Fatalf("跨租户取消越权触发了原任务 cancel()")
	}

	// 合法租户取消成功并触发 cancel()
	if err := mgr.Cancel(context.Background(), "ws_alice", "tsk_001"); err != nil {
		t.Fatalf("合法租户取消失败: %v", err)
	}
	if !cancelled.Load() {
		t.Fatalf("合法租户取消未触发原任务 cancel()")
	}
}

func TestUpdateProgressSQLSingleTypePerParamAndTypedNilArgs(t *testing.T) {
	// 1. 验证 SQL 常量不包含导致 PostgreSQL 42P08 的同参数多类型强转
	if outPtr, resPtr, finAt := buildProgressNullableArgs(StatusRunning, "", nil); outPtr != nil || resPtr != nil || finAt != nil {
		t.Fatalf("running 空参数应全部返回 typed nil 指针: out=%v res=%v fin=%v", outPtr, resPtr, finAt)
	}
	if outPtr, resPtr, finAt := buildProgressNullableArgs(StatusRunning, "", map[string]any{}); outPtr != nil || resPtr != nil || finAt != nil {
		t.Fatalf("空 result map 应返回 nil 保留库中原值: res=%v", resPtr)
	}
	outPtr, resPtr, finAt := buildProgressNullableArgs(StatusCompleted, "ast_123", map[string]any{"url": "/media/1.png"})
	if outPtr == nil || *outPtr != "ast_123" || resPtr == nil || *resPtr != `{"url":"/media/1.png"}` || finAt == nil {
		t.Fatalf("completed 非空参数构造异常: out=%v res=%v fin=%v", outPtr, resPtr, finAt)
	}
	// 验证 SQL 中 $9/$10/$11 显式单类型强转且不再有 $10::text
	for _, want := range []string{"COALESCE($9::text,", "COALESCE($10::jsonb,", "COALESCE($11::timestamptz,"} {
		if !containsSubstr(updateTaskProgressSQL, want) {
			t.Fatalf("updateTaskProgressSQL 缺少强类型片段 %q", want)
		}
	}
	if containsSubstr(updateTaskProgressSQL, "$10::text") {
		t.Fatalf("updateTaskProgressSQL 仍包含 42P08 冲突写法 $10::text")
	}
}

func TestUpdateProgressBroadcastIncludesModuleAndSanitizedResultPayload(t *testing.T) {
	broker := sse.NewBroker(nil)
	mgr := NewManager(nil, broker)
	mgr.RegisterTaskModule("tsk_img_99", "image")

	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodGet, "/api/v1/events/stream", nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		defer close(done)
		broker.ServeHTTP(rec, req, sse.WorkspaceChannel("ws_demo"))
	}()
	time.Sleep(25 * time.Millisecond)

	err := mgr.UpdateProgress(context.Background(), "ws_demo", "tsk_img_99", StatusCompleted, 100, 1, 1, "图像生成完成", "", "ast_999", map[string]any{
		"assets": []map[string]any{{
			"id":       "ast_999",
			"url":      "/api/v1/assets/ast_999/download?inline=1",
			"abs_path": "/mnt/data/opc/storage/secret.png",
		}},
	})
	if err != nil {
		t.Fatalf("UpdateProgress 失败: %v", err)
	}
	time.Sleep(25 * time.Millisecond)
	cancel()
	<-done

	body := rec.Body.String()
	if !strings.Contains(body, "event: task.completed") {
		t.Fatalf("未收到 task.completed 事件: %s", body)
	}
	if strings.Contains(body, "abs_path") || strings.Contains(body, "/mnt/data/opc/storage") {
		t.Fatalf("SSE 广播泄露了宿主机物理路径 abs_path: %s", body)
	}
	// 解析最后一条 data: JSON 验证 module 与 result_payload 完整下发
	var dataLine string
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "data: ") {
			dataLine = strings.TrimPrefix(line, "data: ")
		}
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(dataLine), &payload); err != nil {
		t.Fatalf("解析 SSE data 失败: %v, raw=%s", err, dataLine)
	}
	if payload["module"] != "image" || payload["output_asset_id"] != "ast_999" {
		t.Fatalf("SSE 广播缺少 module 或 output_asset_id: %+v", payload)
	}
	if _, ok := payload["result_payload"].(map[string]any); !ok {
		t.Fatalf("SSE 广播缺少 result_payload: %+v", payload)
	}
	// 释放取消句柄后 module 缓存同步清理
	mgr.UnregisterCancel("tsk_img_99")
	if mod := mgr.lookupTaskModule(context.Background(), "ws_demo", "tsk_img_99"); mod != "" {
		t.Fatalf("UnregisterCancel 未清理 taskModules 缓存: %s", mod)
	}
}

func TestTruncateStageAndRetryHandlerDispatch(t *testing.T) {
	longStage := strings.Repeat("超长错误信息阶段描述测试", 25) // 300 runes
	cut := TruncateRunes(longStage, 100)
	if len([]rune(cut)) > 100 || !strings.HasSuffix(cut, "...") {
		t.Fatalf("TruncateRunes 截断异常: len=%d val=%q", len([]rune(cut)), cut)
	}

	mgr := NewManager(nil, nil)
	var dispatchedID string
	mgr.RegisterRetryHandler("orbit_360", func(task *Task) error {
		dispatchedID = task.ID
		return nil
	})
	ok, err := mgr.DispatchRetry(&Task{ID: "tsk_retry_01", WorkspaceID: "ws_1", Module: "orbit_360"})
	if err != nil || !ok || dispatchedID != "tsk_retry_01" {
		t.Fatalf("DispatchRetry 未触发已注册模块执行器: ok=%v err=%v id=%s", ok, err, dispatchedID)
	}
	okMiss, errMiss := mgr.DispatchRetry(&Task{ID: "tsk_retry_02", WorkspaceID: "ws_1", Module: "unknown_mod"})
	if errMiss != nil || okMiss {
		t.Fatalf("未注册模块不应误报已派发: ok=%v err=%v", okMiss, errMiss)
	}
}

func containsSubstr(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

type mockPointsHook struct {
	refundCalls []string
}

func (m *mockPointsHook) ChargeForTask(_ context.Context, _, _, _, _, _ string) (int64, error) {
	return 0, nil
}

func (m *mockPointsHook) RefundForTask(_ context.Context, _, workspaceID, taskID, reason string) (int64, error) {
	m.refundCalls = append(m.refundCalls, workspaceID+":"+taskID+":"+reason)
	return 10, nil
}

func TestPointsHookOnFailedAndCancelled(t *testing.T) {
	mgr := NewManager(nil, nil)
	hook := &mockPointsHook{}
	mgr.SetPointsHook(hook)
	mgr.RegisterWorkspaceCancel("ws_ok", "tsk_p1", func() {})

	// running 与 completed 不触发退款
	_ = mgr.UpdateProgress(context.Background(), "ws_ok", "tsk_p1", StatusRunning, 50, 0, 0, "运行中", "", "", nil)
	_ = mgr.UpdateProgress(context.Background(), "ws_ok", "tsk_p1", StatusCompleted, 100, 0, 0, "完成", "", "", nil)
	if len(hook.refundCalls) != 0 {
		t.Fatalf("非失败/取消状态不应触发退还积分: %v", hook.refundCalls)
	}

	// 跨租户取消被拒绝且不触发退款
	if err := mgr.Cancel(context.Background(), "ws_other", "tsk_p1"); !errors.Is(err, ErrTaskNotFoundOrForbidden) {
		t.Fatalf("跨租户取消期望被拒，实际: %v", err)
	}
	if len(hook.refundCalls) != 0 {
		t.Fatalf("跨租户取消被拒不应触发退款: %v", hook.refundCalls)
	}

	// 合法取消与 failed 均触发退款钩子
	if err := mgr.Cancel(context.Background(), "ws_ok", "tsk_p1"); err != nil {
		t.Fatalf("合法取消失败: %v", err)
	}
	if err := mgr.UpdateProgress(context.Background(), "ws_ok", "tsk_p2", StatusFailed, 0, 0, 0, "失败", "err", "", nil); err != nil {
		t.Fatalf("标记失败异常: %v", err)
	}
	if len(hook.refundCalls) != 2 {
		t.Fatalf("期望触发 2 次退款钩子，实际 %d: %v", len(hook.refundCalls), hook.refundCalls)
	}
}

type mockQtyPointsHook struct {
	mockPointsHook
	qtyCalls []string
}

func (m *mockQtyPointsHook) ChargeForTaskWithQty(_ context.Context, userID, workspaceID, pricingKey, chargeRefID, title string, qty int) (int64, int64, error) {
	m.qtyCalls = append(m.qtyCalls, userID+":"+workspaceID+":"+pricingKey+":"+chargeRefID+":"+title)
	return int64(5 * qty), 5, nil
}

func TestQtyPointsHookContractLookupFallbackAndDispatchRetry(t *testing.T) {
	mgr := NewManager(nil, nil)
	qtyHook := &mockQtyPointsHook{}
	var baseHook PointsHook = qtyHook
	mgr.SetPointsHook(baseHook)

	if qh, ok := mgr.getPointsHook().(QtyPointsHook); !ok {
		t.Fatalf("期望实现 QtyPointsHook 接口")
	} else if charged, unit, err := qh.ChargeForTaskWithQty(context.Background(), "u1", "ws1", "image", "ref_img_1", "电商套图", 4); err != nil || charged != 20 || unit != 5 {
		t.Fatalf("按量计费钩子返回异常: charged=%d unit=%d err=%v", charged, unit, err)
	}

	if got := mgr.lookupChargeRefID(context.Background(), "ws1", "tsk_q1"); got != "tsk_q1" {
		t.Fatalf("无库时 lookupChargeRefID 期望回退 tsk_q1，实际 %q", got)
	}

	var retried bool
	mgr.RegisterRetryHandler("image", func(task *Task) error {
		retried = task != nil && task.ID == "tsk_q2" && task.PricingKey == "image" && task.PricingQuantity == 2
		return nil
	})
	dispatched, err := mgr.DispatchRetry(&Task{
		ID:              "tsk_q2",
		WorkspaceID:     "ws1",
		Module:          "image",
		PricingKey:      "image",
		PricingQuantity: 2,
	})
	if err != nil || !dispatched || !retried {
		t.Fatalf("DispatchRetry 异常: dispatched=%v retried=%v err=%v", dispatched, retried, err)
	}
	if err := mgr.Cancel(context.Background(), "ws1", "tsk_q2"); err != nil {
		t.Fatalf("重试后取消失败: %v", err)
	}
	if len(qtyHook.refundCalls) != 1 || qtyHook.refundCalls[0] != "ws1:tsk_q2:任务已取消自动退还积分" {
		t.Fatalf("取消退款参数异常: %v", qtyHook.refundCalls)
	}
}

func TestTaskTimingExcludesQueuedReviewAndRetryWait(t *testing.T) {
	broker := sse.NewBroker(nil)
	mgr := NewManager(nil, broker)
	ctx := context.Background()

	// 1. 模拟本地排队等待 80ms（不应计入生成耗时）
	time.Sleep(80 * time.Millisecond)
	if err := mgr.UpdateProgress(ctx, "ws_time", "tsk_time_1", StatusRunning, 10, 0, 0, "开始推理", "", "", nil); err != nil {
		t.Fatalf("首次进入 running 失败: %v", err)
	}
	mgr.mu.Lock()
	firstStart := *mgr.taskTimings["tsk_time_1"].startedAt
	mgr.mu.Unlock()

	// 2. 第一段推理跑 80ms，随后上游队列排队暂停 100ms
	time.Sleep(80 * time.Millisecond)
	if err := mgr.UpdateProgress(ctx, "ws_time", "tsk_time_1", StatusQueued, 15, 0, 0, "上游队列排队中", "", "", nil); err != nil {
		t.Fatalf("切回 queued 失败: %v", err)
	}
	mgr.mu.Lock()
	stAfterQ := mgr.taskTimings["tsk_time_1"]
	if stAfterQ.activeStartedAt != nil {
		mgr.mu.Unlock()
		t.Fatalf("切回 queued 后 activeStartedAt 必须置 nil")
	}
	pausedAcc := stAfterQ.activeDurationMs
	mgr.mu.Unlock()
	if pausedAcc < 60 {
		t.Fatalf("首段活跃计时偏小: %dms", pausedAcc)
	}

	time.Sleep(100 * time.Millisecond)
	// 3. 重新恢复 running 跑 60ms，随后进入 pending_review（在此锁定 finished_at）
	if err := mgr.UpdateProgress(ctx, "ws_time", "tsk_time_1", StatusRunning, 50, 0, 0, "恢复计算", "", "", nil); err != nil {
		t.Fatalf("恢复 running 失败: %v", err)
	}
	time.Sleep(60 * time.Millisecond)
	if err := mgr.UpdateProgress(ctx, "ws_time", "tsk_time_1", StatusPendingReview, 100, 0, 0, "待人工验收", "", "ast_r1", nil); err != nil {
		t.Fatalf("进入 pending_review 失败: %v", err)
	}
	mgr.mu.Lock()
	lockedFin := *mgr.taskTimings["tsk_time_1"].finishedAt
	mgr.mu.Unlock()

	// 4. 模拟人工验收等待 100ms 后点击确认完成
	time.Sleep(100 * time.Millisecond)
	if err := mgr.UpdateProgress(ctx, "ws_time", "tsk_time_1", StatusCompleted, 100, 0, 0, "已确认", "", "ast_r1", nil); err != nil {
		t.Fatalf("确认 completed 失败: %v", err)
	}
	mgr.mu.Lock()
	finalSt := mgr.taskTimings["tsk_time_1"]
	finalStart := *finalSt.startedAt
	finalFin := *finalSt.finishedAt
	finalDur := finalSt.activeDurationMs
	mgr.mu.Unlock()

	if !finalStart.Equal(firstStart) {
		t.Fatalf("started_at 应保持首次进入活跃态时间: got=%v want=%v", finalStart, firstStart)
	}
	if !finalFin.Equal(lockedFin) {
		t.Fatalf("finished_at 应锁定在 pending_review 时刻，不受人工确认延后影响: got=%v want=%v", finalFin, lockedFin)
	}
	if finalDur < 110 || finalDur >= 240 {
		t.Fatalf("净耗时应接近 140ms 并严格排除 280ms 等待时间，实际=%dms", finalDur)
	}

	// 5. 故障中断等待与续跑 + ResetTaskTiming 重跑验证
	_ = mgr.UpdateProgress(ctx, "ws_time", "tsk_time_2", StatusRunning, 20, 0, 0, "第一阶段", "", "", nil)
	time.Sleep(70 * time.Millisecond)
	_ = mgr.UpdateProgress(ctx, "ws_time", "tsk_time_2", StatusFailed, 20, 0, 0, "网络抖动", "timeout", "", nil)
	time.Sleep(80 * time.Millisecond)
	_ = mgr.UpdateProgress(ctx, "ws_time", "tsk_time_2", StatusRunning, 60, 0, 0, "断点续跑", "", "", nil)
	time.Sleep(50 * time.Millisecond)
	_ = mgr.UpdateProgress(ctx, "ws_time", "tsk_time_2", StatusCompleted, 100, 0, 0, "完成", "", "", nil)
	mgr.mu.Lock()
	dur2 := mgr.taskTimings["tsk_time_2"].activeDurationMs
	mgr.mu.Unlock()
	if dur2 < 90 || dur2 >= 180 {
		t.Fatalf("断点续跑净耗时异常（应排除 failed 期间 80ms 等待）: %dms", dur2)
	}

	mgr.ResetTaskTiming("tsk_time_1")
	_ = mgr.UpdateProgress(ctx, "ws_time", "tsk_time_1", StatusRunning, 5, 0, 0, "重新生成", "", "", nil)
	mgr.mu.Lock()
	resetSt := mgr.taskTimings["tsk_time_1"]
	mgr.mu.Unlock()
	if resetSt.activeDurationMs != 0 || !resetSt.startedAt.After(finalFin) {
		t.Fatalf("ResetTaskTiming 后应清零累计并刷新开始时间: acc=%d start=%v", resetSt.activeDurationMs, resetSt.startedAt)
	}
}
