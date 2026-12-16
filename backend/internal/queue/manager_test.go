package queue

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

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
