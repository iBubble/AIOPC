package srvor

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestSlotGateImmediateAcquire(t *testing.T) {
	gate := newInferenceSlotGate()
	var events []InferQueueEvent
	ctx := WithInferStatusHook(context.Background(), func(ev InferQueueEvent) {
		events = append(events, ev)
	})
	rel, err := gate.Acquire(ctx, "avatar_engine", "活体数字人引擎")
	if err != nil {
		t.Fatalf("expected immediate acquire, got err=%v", err)
	}
	rel()
	rel() // 幂等释放不应异常或扣负
	if len(events) != 1 || events[0].Status != "running" {
		t.Fatalf("expected single running event, got %+v", events)
	}
}

func TestSlotGateFIFOQueuingAndPositionUpdates(t *testing.T) {
	gate := newInferenceSlotGate()
	relA, err := gate.Acquire(context.Background(), "npu2_image", "Z-Image 图像引擎")
	if err != nil {
		t.Fatalf("task A acquire failed: %v", err)
	}

	var mu sync.Mutex
	var evB, evC []InferQueueEvent
	bQueued := make(chan struct{})
	cQueued := make(chan struct{})
	bDone := make(chan func())
	cDone := make(chan func())

	ctxB := WithInferStatusHook(context.Background(), func(ev InferQueueEvent) {
		mu.Lock()
		evB = append(evB, ev)
		mu.Unlock()
		if ev.Status == "queued" {
			select {
			case <-bQueued:
			default:
				close(bQueued)
			}
		}
	})
	go func() {
		rel, qErr := gate.Acquire(ctxB, "npu2_image", "Z-Image 图像引擎")
		if qErr != nil {
			t.Errorf("task B acquire err: %v", qErr)
			return
		}
		bDone <- rel
	}()
	<-bQueued

	ctxC := WithInferStatusHook(context.Background(), func(ev InferQueueEvent) {
		mu.Lock()
		evC = append(evC, ev)
		mu.Unlock()
		if ev.Status == "queued" && ev.Ahead == 2 {
			select {
			case <-cQueued:
			default:
				close(cQueued)
			}
		}
	})
	go func() {
		rel, qErr := gate.Acquire(ctxC, "npu2_image", "Z-Image 图像引擎")
		if qErr != nil {
			t.Errorf("task C acquire err: %v", qErr)
			return
		}
		cDone <- rel
	}()
	<-cQueued

	relA()
	relB := <-bDone

	deadline := time.Now().Add(time.Second)
	for {
		mu.Lock()
		hasC1 := len(evC) >= 2 && evC[len(evC)-1].Status == "queued" && evC[len(evC)-1].Ahead == 1
		mu.Unlock()
		if hasC1 || time.Now().After(deadline) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	relB()
	relC := <-cDone
	relC()

	mu.Lock()
	defer mu.Unlock()
	if len(evB) < 2 || evB[0].Status != "queued" || evB[0].Ahead != 1 || evB[len(evB)-1].Status != "running" {
		t.Fatalf("unexpected task B events: %+v", evB)
	}
	if len(evC) < 3 || evC[0].Ahead != 2 || evC[1].Ahead != 1 || evC[len(evC)-1].Status != "running" {
		t.Fatalf("unexpected task C events: %+v", evC)
	}
}

func TestSlotGateCancelWhileQueuedNoLeak(t *testing.T) {
	gate := newInferenceSlotGate()
	relA, err := gate.Acquire(context.Background(), "npu2_image", "MiniMax-H3 4K 图像引擎")
	if err != nil {
		t.Fatalf("acquire A: %v", err)
	}

	ctxB, cancelB := context.WithCancel(context.Background())
	bQueued := make(chan struct{})
	bErr := make(chan error, 1)
	go func() {
		_, err := gate.Acquire(WithInferStatusHook(ctxB, func(ev InferQueueEvent) {
			if ev.Status == "queued" {
				select {
				case <-bQueued:
				default:
					close(bQueued)
				}
			}
		}), "npu2_image", "MiniMax-H3 4K 图像引擎")
		bErr <- err
	}()
	<-bQueued

	cQueued := make(chan struct{})
	var mu sync.Mutex
	var evC []InferQueueEvent
	cDone := make(chan func())
	go func() {
		rel, err := gate.Acquire(WithInferStatusHook(context.Background(), func(ev InferQueueEvent) {
			mu.Lock()
			evC = append(evC, ev)
			mu.Unlock()
			if ev.Status == "queued" && ev.Ahead == 2 {
				select {
				case <-cQueued:
				default:
					close(cQueued)
				}
			}
		}), "npu2_image", "MiniMax-H3 4K 图像引擎")
		if err != nil {
			t.Errorf("acquire C: %v", err)
			return
		}
		cDone <- rel
	}()
	<-cQueued

	cancelB()
	if err := <-bErr; !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled for B, got %v", err)
	}

	relA()
	relC := <-cDone
	relC()

	// 验证槽位归零，下一次可立即无排队占槽
	relD, err := gate.Acquire(context.Background(), "npu2_image", "MiniMax-H3 4K 图像引擎")
	if err != nil {
		t.Fatalf("expected immediate acquire after full drain, got %v", err)
	}
	relD()
}

func TestSlotGateQwenEditSerialCapOne(t *testing.T) {
	gate := newInferenceSlotGate()
	rel1, err := gate.Acquire(context.Background(), "qwen_edit", "Qwen-Edit 图像引擎")
	if err != nil {
		t.Fatalf("acquire 1 failed: %v", err)
	}

	var mu sync.Mutex
	var events []InferQueueEvent
	queuedCh := make(chan struct{})
	doneCh := make(chan func())
	ctx2 := WithInferStatusHook(context.Background(), func(ev InferQueueEvent) {
		mu.Lock()
		events = append(events, ev)
		mu.Unlock()
		if ev.Status == "queued" {
			select {
			case <-queuedCh:
			default:
				close(queuedCh)
			}
		}
	})
	go func() {
		rel2, qErr := gate.Acquire(ctx2, "qwen_edit", "Qwen-Edit 图像引擎")
		if qErr != nil {
			t.Errorf("acquire 2 failed: %v", qErr)
			return
		}
		doneCh <- rel2
	}()
	<-queuedCh
	rel1()
	rel2 := <-doneCh
	rel2()

	mu.Lock()
	defer mu.Unlock()
	if len(events) < 2 || events[0].Status != "queued" || events[0].Ahead != 1 || events[len(events)-1].Status != "running" {
		t.Fatalf("qwen_edit 应严格单槽串行并在第 2 请求排队时回报 Ahead=1，实际: %+v", events)
	}
}

func TestSlotGateNPU2ImageSharedPoolMutualExclusion(t *testing.T) {
	gate := newInferenceSlotGate()
	// 1. Z-Image 占位期间，H3 4K（无论是 npu2_image 还是历史别名 h3_image）必须严格排队
	relZ, err := gate.Acquire(context.Background(), "npu2_image", "Z-Image 图像引擎")
	if err != nil {
		t.Fatalf("Z-Image 占槽失败: %v", err)
	}

	// 验证独立物理池 qwen_edit 不受 npu2_image 占位影响
	relQ, err := gate.Acquire(context.Background(), "qwen_edit", "Qwen-Edit 图像引擎")
	if err != nil {
		t.Fatalf("qwen_edit 应独立并行占槽: %v", err)
	}
	relQ()

	queuedCh := make(chan struct{})
	doneCh := make(chan func())
	ctxH3 := WithInferStatusHook(context.Background(), func(ev InferQueueEvent) {
		if ev.Status == "queued" && ev.Ahead == 1 {
			select {
			case <-queuedCh:
			default:
				close(queuedCh)
			}
		}
	})
	go func() {
		relH3, hErr := gate.Acquire(ctxH3, "h3_image", "MiniMax-H3 4K 图像引擎")
		if hErr != nil {
			t.Errorf("H3 4K 排队获取失败: %v", hErr)
			return
		}
		doneCh <- relH3
	}()
	<-queuedCh
	relZ()
	relH3 := <-doneCh
	relH3()
}
