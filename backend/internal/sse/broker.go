package sse

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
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

// Publish 向指定频道发布 SSE 事件（优先写入 Redis Pub/Sub，同时派发本机降级订阅者）。
func (b *Broker) Publish(ctx context.Context, channel string, ev Event) error {
	raw, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	if b.rdb != nil {
		pubCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		pubErr := b.rdb.Publish(pubCtx, channel, raw).Err()
		cancel()
		if pubErr == nil {
			// 若存在因 Redis 抖动降级到进程内的连接，补发一份确保不丢消息（正常 Redis 订阅者不在 b.subs 中，不会重复）
			b.dispatchLocal(channel, raw)
			return nil
		}
		slog.Warn("SSE Redis 发布失败，已回退进程内派发", "channel", channel, "err", pubErr)
	}
	b.dispatchLocal(channel, raw)
	return nil
}

func (b *Broker) dispatchLocal(channel string, raw []byte) {
	b.mu.RLock()
	subs := b.subs[channel]
	for ch := range subs {
		select {
		case ch <- raw:
		default:
		}
	}
	b.mu.RUnlock()
}

func writeSSEHeadersAndConnected(w http.ResponseWriter, flusher http.Flusher) {
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	_, _ = fmt.Fprint(w, ": connected\n\n")
	flusher.Flush()
}

// ServeHTTP 将当前 HTTP 响应升级为标准 SSE 长连接，严格等待订阅就绪后再输出 connected 与 20s 心跳。
func (b *Broker) ServeHTTP(w http.ResponseWriter, r *http.Request, channel string) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	ctx := r.Context()
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()

	// 优先走 Redis Pub/Sub：必须先 Receive 确认订阅握手就绪，再 WriteHeader(200) 与 flush : connected
	if b.rdb != nil {
		pubsub := b.rdb.Subscribe(ctx, channel)
		subCtx, subCancel := context.WithTimeout(ctx, 5*time.Second)
		_, subErr := pubsub.Receive(subCtx)
		subCancel()
		if subErr == nil {
			defer pubsub.Close()
			msgCh := pubsub.Channel()
			writeSSEHeadersAndConnected(w, flusher)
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
		_ = pubsub.Close()
		if ctx.Err() != nil {
			return
		}
		slog.Warn("SSE Redis 订阅握手失败，已优雅降级至进程内广播", "channel", channel, "err", subErr)
	}

	// 进程内订阅：同样先完成通道注册，再发送 : connected 杜绝竞态丢事件
	ch := make(chan []byte, 64)
	b.mu.Lock()
	if b.subs[channel] == nil {
		b.subs[channel] = make(map[chan []byte]struct{})
	}
	b.subs[channel][ch] = struct{}{}
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		delete(b.subs[channel], ch)
		if len(b.subs[channel]) == 0 {
			delete(b.subs, channel)
		}
		b.mu.Unlock()
		close(ch)
	}()

	writeSSEHeadersAndConnected(w, flusher)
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
