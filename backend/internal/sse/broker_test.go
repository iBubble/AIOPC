package sse

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestBrokerHeadersAndInMemoryBroadcast(t *testing.T) {
	broker := NewBroker(nil)
	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodGet, "/api/v1/events/stream", nil).WithContext(ctx)
	rec := httptest.NewRecorder()

	done := make(chan struct{})
	go func() {
		defer close(done)
		broker.ServeHTTP(rec, req, WorkspaceChannel("ws_demo"))
	}()

	time.Sleep(30 * time.Millisecond)
	_ = broker.Publish(context.Background(), WorkspaceChannel("ws_demo"), Event{
		Type: "task.progress",
		Data: map[string]any{"task_id": "tsk_1", "progress": 50},
	})
	time.Sleep(30 * time.Millisecond)
	cancel()
	<-done

	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
		t.Fatalf("SSE Content-Type 缺失: %s", ct)
	}
	if rec.Header().Get("X-Accel-Buffering") != "no" {
		t.Fatalf("SSE 必须设置 X-Accel-Buffering: no")
	}
	if !strings.Contains(rec.Header().Get("Cache-Control"), "no-cache") {
		t.Fatalf("SSE 必须设置 Cache-Control: no-cache")
	}
	body := rec.Body.String()
	if !strings.Contains(body, "event: task.progress") || !strings.Contains(body, `"tsk_1"`) {
		t.Fatalf("SSE 广播内容未收到: %s", body)
	}
}

// syncFlushingRecorder 在第一次 Flush（发送 : connected）时发信号，验证订阅就绪严格先于 : connected 输出。
type syncFlushingRecorder struct {
	*httptest.ResponseRecorder
	firstFlush chan struct{}
	flushed    bool
}

func (s *syncFlushingRecorder) Flush() {
	s.ResponseRecorder.Flush()
	if !s.flushed {
		s.flushed = true
		close(s.firstFlush)
	}
}

func TestBrokerSubscribesBeforeSendingConnected(t *testing.T) {
	broker := NewBroker(nil)
	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodGet, "/api/v1/events/stream", nil).WithContext(ctx)
	rec := &syncFlushingRecorder{
		ResponseRecorder: httptest.NewRecorder(),
		firstFlush:       make(chan struct{}),
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		broker.ServeHTTP(rec, req, WorkspaceChannel("ws_race"))
	}()

	// 一收到 : connected 的首次 Flush 立刻发布事件（0ms 延迟），绝不可丢事件
	<-rec.firstFlush
	_ = broker.Publish(context.Background(), WorkspaceChannel("ws_race"), Event{
		Type: "task.completed",
		Data: map[string]any{"task_id": "tsk_fast", "module": "image", "progress": 100},
	})
	time.Sleep(25 * time.Millisecond)
	cancel()
	<-done

	body := rec.Body.String()
	if !strings.Contains(body, ": connected") || !strings.Contains(body, "event: task.completed") || !strings.Contains(body, `"tsk_fast"`) {
		t.Fatalf("收到 : connected 后立即发布事件丢失: %s", body)
	}
}
