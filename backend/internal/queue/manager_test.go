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
