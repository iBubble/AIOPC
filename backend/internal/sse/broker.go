package sse

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// Event 定义标准 SSE 事件封包。
type Event struct {
	Type string `json:"type"`
	Data any    `json:"data"`
}

// Broker 基于 Redis Pub/Sub（同时兼容进程内广播）提供多频道 SSE 推流。
type Broker struct {
	rdb  *redis.Client
	mu   sync.RWMutex
	subs map[string]map[chan []byte]struct{}
}

// NewBroker 创建 SSE 推流代理；rdb 为 nil 时自动工作于单机内存模式。
func NewBroker(rdb *redis.Client) *Broker {
	return &Broker{
		rdb:  rdb,
		subs: make(map[string]map[chan []byte]struct{}),
	}
}

// WorkspaceChannel 返回工作空间事件频道名。
func WorkspaceChannel(workspaceID string) string {
	return "opc:sse:ws:" + workspaceID
}

// TaskChannel 返回单任务事件频道名。
func TaskChannel(taskID string) string {
	return "opc:sse:task:" + taskID
}

// Publish 向指定频道发布 SSE 事件（优先写入 Redis Pub/Sub，同时派发本机订阅者）。
func (b *Broker) Publish(ctx context.Context, channel string, ev Event) error {
	raw, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	if b.rdb != nil {
		if err := b.rdb.Publish(ctx, channel, raw).Err(); err == nil {
			return nil
		}
	}
	b.mu.RLock()
	for ch := range b.subs[channel] {
		select {
		case ch <- raw:
		default:
		}
	}
	b.mu.RUnlock()
	return nil
}

// ServeHTTP 将当前 HTTP 响应升级为标准 SSE 长连接，带防缓冲头与 20s 心跳。
func (b *Broker) ServeHTTP(w http.ResponseWriter, r *http.Request, channel string) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)

	_, _ = fmt.Fprint(w, ": connected\n\n")
	flusher.Flush()

	ctx := r.Context()
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()

	// 优先走 Redis Pub/Sub
	if b.rdb != nil {
		pubsub := b.rdb.Subscribe(ctx, channel)
		defer pubsub.Close()
		msgCh := pubsub.Channel()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_, _ = fmt.Fprint(w, ": ping\n\n")
				flusher.Flush()
			case msg, open := <-msgCh:
				if !open {
					return
				}
				writeRawEvent(w, []byte(msg.Payload))
				flusher.Flush()
			}
		}
	}

	// 进程内降级订阅
	ch := make(chan []byte, 32)
	b.mu.Lock()
	if b.subs[channel] == nil {
		b.subs[channel] = make(map[chan []byte]struct{})
	}
	b.subs[channel][ch] = struct{}{}
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		delete(b.subs[channel], ch)
		b.mu.Unlock()
		close(ch)
	}()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_, _ = fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		case raw := <-ch:
			writeRawEvent(w, raw)
			flusher.Flush()
		}
	}
}

func writeRawEvent(w http.ResponseWriter, raw []byte) {
	var ev Event
	if err := json.Unmarshal(raw, &ev); err != nil || ev.Type == "" {
		_, _ = fmt.Fprintf(w, "data: %s\n\n", raw)
		return
	}
	dataBytes, _ := json.Marshal(ev.Data)
	_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.Type, dataBytes)
}
