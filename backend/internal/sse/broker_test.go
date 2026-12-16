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
