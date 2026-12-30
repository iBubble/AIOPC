package queue

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ai-opc/opc-server/internal/sse"
)

type memRecoveryStore struct {
	tasks     []recoveredTaskRecord
	segments  int
	auxiliary int
	segErr    error
}

func (m *memRecoveryStore) RecoverTasks(_ context.Context, _, _ string) ([]recoveredTaskRecord, error) {
	if len(m.tasks) == 0 {
		return nil, nil
	}
	out := append([]recoveredTaskRecord(nil), m.tasks...)
	m.tasks = nil
	return out, nil
}

func (m *memRecoveryStore) RecoverSegments(_ context.Context, _ string) (int, error) {
	if m.segErr != nil {
		return 0, m.segErr
	}
	n := m.segments
	m.segments = 0
	return n, nil
}

func (m *memRecoveryStore) RecoverAuxiliary(_ context.Context, _ string) int {
	n := m.auxiliary
	m.auxiliary = 0
	return n
}

type mockRecoveryPointsHook struct {
	refundCalls []string
	failRefID   string
}

func (m *mockRecoveryPointsHook) ChargeForTask(_ context.Context, _, _, _, _, _ string) (int64, error) {
	return 0, nil
}

func (m *mockRecoveryPointsHook) RefundForTask(_ context.Context, _, workspaceID, taskID, reason string) (int64, error) {
	m.refundCalls = append(m.refundCalls, workspaceID+":"+taskID+":"+reason)
	if m.failRefID != "" && taskID == m.failRefID {
		return 0, errors.New("模拟积分流水写入异常")
	}
	return 60, nil
}

func TestRecoverStaleTasksSQLContracts(t *testing.T) {
	// 验证主任务回收 SQL 仅针对活跃中间态，保留进度/已完成分段资产，且严禁触碰 pending_review
	for _, want := range []string{
		"status = 'failed'",
		"stage = $1::text",
		"error_message = $2::text",
		"WHERE status IN ('queued', 'running', 'segmented')",
		"RETURNING id, workspace_id, user_id, module, progress, seg_idx, seg_total",
	} {
		if !strings.Contains(recoverStaleTasksSQL, want) {
			t.Fatalf("recoverStaleTasksSQL 缺少必要片段 %q", want)
		}
	}
	for _, forbid := range []string{"pending_review", "progress =", "seg_idx =", "result_payload =", "output_asset_id ="} {
		if strings.Contains(recoverStaleTasksSQL, forbid) {
			t.Fatalf("recoverStaleTasksSQL 不应覆盖或匹配 %q", forbid)
		}
	}

	// 验证分段与辅助项目表清理范围精确可控
	if !strings.Contains(recoverStaleSegmentsSQL, "WHERE status IN ('queued', 'running')") || strings.Contains(recoverStaleSegmentsSQL, "completed") {
		t.Fatalf("recoverStaleSegmentsSQL 状态过滤范围异常: %s", recoverStaleSegmentsSQL)
	}
	if !strings.Contains(recoverClipProjectsSQL, "WHERE status IN ('analyzing', 'rendering')") ||
		strings.Contains(recoverClipProjectsSQL, "reviewing") ||
		strings.Contains(recoverClipProjectsSQL, "draft") {
		t.Fatalf("recoverClipProjectsSQL 不应误伤 reviewing/draft 状态: %s", recoverClipProjectsSQL)
	}
	if !strings.Contains(recoverPublishTasksSQL, "WHERE status = 'publishing'") ||
		strings.Contains(recoverPublishTasksSQL, "ready_to_publish") {
		t.Fatalf("recoverPublishTasksSQL 仅应清理 publishing 状态: %s", recoverPublishTasksSQL)
	}
}

func TestRecoverStaleTasksNilPoolNoOp(t *testing.T) {
	mgr := NewManager(nil, nil)
	report, err := mgr.RecoverStaleTasks(context.Background())
	if err != nil {
		t.Fatalf("空连接池执行 RecoverStaleTasks 不应报错: %v", err)
	}
	if report.TotalRecovered() != 0 || report.RefundedTasks != 0 || len(report.TaskIDs) != 0 {
		t.Fatalf("空连接池期望返回全零报告，实际: %+v", report)
	}
}

func TestRecoverStaleTasksWithRefundBroadcastAndIdempotency(t *testing.T) {
	broker := sse.NewBroker(nil)
	mgr := NewManager(nil, broker)
	hook := &mockRecoveryPointsHook{failRefID: "charge_ref_err"}
	mgr.SetPointsHook(hook)

	store := &memRecoveryStore{
		tasks: []recoveredTaskRecord{
			{
				ID:            "tsk_a249bc59-e0f",
				WorkspaceID:   "ws_admin",
				UserID:        "usr_admin",
				Module:        "video",
				Progress:      47,
				SegIdx:        2,
				SegTotal:      2,
				OutputAssetID: "ast_seg1",
				ChargeRefID:   "tsk_a249bc59-e0f",
			},
			{
				ID:          "tsk_err_refund",
				WorkspaceID: "ws_admin",
				UserID:      "usr_admin",
				Module:      "image",
				Progress:    70,
				SegIdx:      8,
				SegTotal:    9,
				ChargeRefID: "charge_ref_err",
			},
		},
		segments:  4,
		auxiliary: 1,
	}

	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodGet, "/api/v1/events/stream", nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		defer close(done)
		broker.ServeHTTP(rec, req, sse.WorkspaceChannel("ws_admin"))
	}()
	time.Sleep(25 * time.Millisecond)

	report, err := mgr.recoverStaleTasksWithStore(context.Background(), store)
	if err != nil {
		t.Fatalf("recoverStaleTasksWithStore 意外报错: %v", err)
	}
	time.Sleep(25 * time.Millisecond)
	cancel()
	<-done

	if report.RecoveredTasks != 2 || report.RecoveredSegments != 4 || report.RecoveredAuxiliary != 1 {
		t.Fatalf("回收统计异常: %+v", report)
	}
	if report.RefundedTasks != 1 || report.RefundErrors != 1 || len(hook.refundCalls) != 2 {
		t.Fatalf("退款统计或隔离异常（单条退款失败不应阻断另一条）: report=%+v calls=%v", report, hook.refundCalls)
	}
	if len(report.TaskIDs) != 2 || report.TaskIDs[0] != "tsk_a249bc59-e0f" {
		t.Fatalf("TaskIDs 异常: %v", report.TaskIDs)
	}

	body := rec.Body.String()
	if !strings.Contains(body, "event: task.failed") {
		t.Fatalf("SSE 未收到 task.failed 事件: %s", body)
	}
	var payloads []map[string]any
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "data: ") {
			var p map[string]any
			if jErr := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &p); jErr == nil {
				payloads = append(payloads, p)
			}
		}
	}
	if len(payloads) != 2 {
		t.Fatalf("期望收到 2 条 SSE 广播载荷，实际 %d: %s", len(payloads), body)
	}
	first := payloads[0]
	if first["task_id"] != "tsk_a249bc59-e0f" || first["status"] != StatusFailed ||
		first["progress"] != float64(47) || first["seg_idx"] != float64(2) ||
		first["stage"] != DefaultRecoveryStage || first["output_asset_id"] != "ast_seg1" {
		t.Fatalf("SSE 载荷未保留中断进度与资产: %+v", first)
	}

	// 二次调用必须幂等返回 0 回收、不重复触发退款
	report2, err := mgr.recoverStaleTasksWithStore(context.Background(), store)
	if err != nil || report2.TotalRecovered() != 0 || report2.RefundedTasks != 0 || len(hook.refundCalls) != 2 {
		t.Fatalf("二次自愈应保持幂等零变更: report=%+v err=%v calls=%v", report2, err, hook.refundCalls)
	}
}
