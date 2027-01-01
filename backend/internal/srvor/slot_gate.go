package srvor

import (
	"context"
	"sync"
)

// InferQueueEvent 描述一次本地槽位或上游推理引擎排队/执行状态变更。
type InferQueueEvent struct {
	Status   string // "queued" | "running"
	Engine   string
	Position int
	Ahead    int
	Reason   string
}

// InferStatusHook 在任务进入排队、位次前移或开始执行推理时触发。
type InferStatusHook func(ev InferQueueEvent)

type inferStatusHookKey struct{}

// WithInferStatusHook 在上下文中注入推理排队与执行状态回调。
func WithInferStatusHook(ctx context.Context, fn InferStatusHook) context.Context {
	if fn == nil {
		return ctx
	}
	return context.WithValue(ctx, inferStatusHookKey{}, fn)
}

// EmitInferStatus 向当前上下文中的推理状态监听回调发送状态事件。
func EmitInferStatus(ctx context.Context, ev InferQueueEvent) {
	if ctx == nil {
		return
	}
	if fn, ok := ctx.Value(inferStatusHookKey{}).(InferStatusHook); ok && fn != nil {
		fn(ev)
	}
}

var defaultPoolCapacities = map[string]int{
	"avatar_engine": 1,
	"lipsync":       1,
	"npu2_image":    1, // 合并共居 NPU 2 的 z_image 与 h3_image 为统一物理互斥池
	"qwen_edit":     1,
}

// normalizeSlotPoolKey 将同居 NPU 2 的 z_image 与 h3_image 统一归一化至物理池 "npu2_image"。
func normalizeSlotPoolKey(key string) string {
	switch key {
	case "z_image", "h3_image":
		return "npu2_image"
	default:
		return key
	}
}

type slotWaiter struct {
	ctx         context.Context
	engineLabel string
	ready       chan struct{}
	removed     bool
	seq         uint64
	emitMu      sync.Mutex
	sentSeq     uint64
	finished    bool
}

func (w *slotWaiter) emitQueued(pos int, seq uint64) {
	w.emitMu.Lock()
	defer w.emitMu.Unlock()
	if w.finished || seq <= w.sentSeq {
		return
	}
	w.sentSeq = seq
	EmitInferStatus(w.ctx, InferQueueEvent{
		Status:   "queued",
		Engine:   w.engineLabel,
		Position: pos,
		Ahead:    pos,
	})
}

func (w *slotWaiter) emitRunning() {
	w.emitMu.Lock()
	w.finished = true
	w.emitMu.Unlock()
	EmitInferStatus(w.ctx, InferQueueEvent{
		Status: "running",
		Engine: w.engineLabel,
	})
}

type slotPool struct {
	cap     int
	inUse   int
	waiters []*slotWaiter
}

type inferenceSlotGate struct {
	mu    sync.Mutex
	pools map[string]*slotPool
}

func newInferenceSlotGate() *inferenceSlotGate {
	return &inferenceSlotGate{pools: make(map[string]*slotPool)}
}

func (g *inferenceSlotGate) poolLocked(key string) *slotPool {
	key = normalizeSlotPoolKey(key)
	if p, ok := g.pools[key]; ok {
		return p
	}
	c := defaultPoolCapacities[key]
	if c <= 0 {
		c = 1
	}
	p := &slotPool{cap: c}
	g.pools[key] = p
	return p
}

// Acquire 为指定引擎池获取 FIFO 并发槽位；若槽位已满则阻塞排队并回调通知前方位次与恢复执行态。
func (g *inferenceSlotGate) Acquire(ctx context.Context, poolKey, engineLabel string) (func(), error) {
	if g == nil {
		EmitInferStatus(ctx, InferQueueEvent{Status: "running", Engine: engineLabel})
		return func() {}, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	poolKey = normalizeSlotPoolKey(poolKey)

	g.mu.Lock()
	p := g.poolLocked(poolKey)
	if p.inUse < p.cap && len(p.waiters) == 0 {
		p.inUse++
		g.mu.Unlock()
		EmitInferStatus(ctx, InferQueueEvent{Status: "running", Engine: engineLabel})
		var once sync.Once
		return func() { once.Do(func() { g.release(poolKey) }) }, nil
	}

	w := &slotWaiter{
		ctx:         ctx,
		engineLabel: engineLabel,
		ready:       make(chan struct{}),
		seq:         1,
	}
	p.waiters = append(p.waiters, w)
	initPos := len(p.waiters)
	g.mu.Unlock()

	w.emitQueued(initPos, 1)

	select {
	case <-w.ready:
		if err := ctx.Err(); err != nil {
			g.release(poolKey)
			return nil, err
		}
		w.emitRunning()
		var once sync.Once
		return func() { once.Do(func() { g.release(poolKey) }) }, nil
	case <-ctx.Done():
		handedOff := g.cancelWaiter(poolKey, w)
		if handedOff {
			g.release(poolKey)
		}
		return nil, ctx.Err()
	}
}

type waiterNotice struct {
	w   *slotWaiter
	pos int
	seq uint64
}

func (g *inferenceSlotGate) release(poolKey string) {
	poolKey = normalizeSlotPoolKey(poolKey)
	var notices []waiterNotice
	g.mu.Lock()
	p := g.poolLocked(poolKey)
	if len(p.waiters) > 0 {
		next := p.waiters[0]
		p.waiters = p.waiters[1:]
		next.removed = true
		close(next.ready)
		notices = collectWaiterNoticesLocked(p.waiters)
	} else if p.inUse > 0 {
		p.inUse--
	}
	g.mu.Unlock()
	for _, n := range notices {
		n.w.emitQueued(n.pos, n.seq)
	}
}

func (g *inferenceSlotGate) cancelWaiter(poolKey string, target *slotWaiter) bool {
	poolKey = normalizeSlotPoolKey(poolKey)
	var notices []waiterNotice
	handedOff := false
	g.mu.Lock()
	p := g.poolLocked(poolKey)
	if target.removed {
		handedOff = true
	} else {
		for i, w := range p.waiters {
			if w == target {
				p.waiters = append(p.waiters[:i], p.waiters[i+1:]...)
				target.removed = true
				break
			}
		}
		notices = collectWaiterNoticesLocked(p.waiters)
	}
	g.mu.Unlock()
	target.emitMu.Lock()
	target.finished = true
	target.emitMu.Unlock()
	for _, n := range notices {
		n.w.emitQueued(n.pos, n.seq)
	}
	return handedOff
}

func collectWaiterNoticesLocked(waiters []*slotWaiter) []waiterNotice {
	if len(waiters) == 0 {
		return nil
	}
	out := make([]waiterNotice, 0, len(waiters))
	for i, w := range waiters {
		w.seq++
		out = append(out, waiterNotice{w: w, pos: i + 1, seq: w.seq})
	}
	return out
}
