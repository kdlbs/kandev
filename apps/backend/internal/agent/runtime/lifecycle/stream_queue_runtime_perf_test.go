//go:build runtimeperf

package lifecycle

import (
	"context"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"unsafe"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
)

var streamQueueBenchmarkSink agentctl.AgentEvent

func TestStreamQueuePrototypeRetainedHeapDiscovery(t *testing.T) {
	runtime.GC()
	var before, empty, full, drained runtime.MemStats
	runtime.ReadMemStats(&before)
	queue := newBenchmarkPooledQueue()
	runtime.GC()
	runtime.ReadMemStats(&empty)
	for i := 0; i < streamProjectionQueueSize; i++ {
		if !queue.enqueue(t.Context(), agentctl.AgentEvent{}) {
			t.Fatalf("event %d was not admitted", i)
		}
	}
	runtime.GC()
	runtime.ReadMemStats(&full)
	for i := 0; i < streamProjectionQueueSize; i++ {
		queue.receive(<-queue.items)
	}
	runtime.GC()
	runtime.GC()
	runtime.ReadMemStats(&drained)
	runtime.KeepAlive(queue)
	valueSlots := uintptr(streamProjectionQueueSize) * unsafe.Sizeof(streamEventAdmission{})
	pointerSlots := uintptr(streamProjectionQueueSize) * unsafe.Sizeof((*benchmarkPooledAdmission)(nil))
	t.Logf("slot payload bytes: current=%d pointer-prototype=%d", valueSlots, pointerSlots)
	t.Logf("prototype Go heap change: empty=%d full=%d after-drain-and-GC=%d bytes (approximate)",
		int64(empty.HeapAlloc)-int64(before.HeapAlloc), int64(full.HeapAlloc)-int64(before.HeapAlloc), int64(drained.HeapAlloc)-int64(before.HeapAlloc))
}

// BenchmarkStreamQueueAdmissionBaseline measures the existing admission
// handshake without exercising event preparation or projection.
func BenchmarkStreamQueueAdmissionBaseline(b *testing.B) {
	queue := make(chan streamEventAdmission, streamProjectionQueueSize)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	progress := &streamProjectionProgress{ownerID: 1, tracker: &streamProjectionTracker{}}
	done := make(chan struct{})
	go func() {
		defer close(done)
		var last agentctl.AgentEvent
		for admission := range queue {
			select {
			case <-admission.accepted:
			case <-ctx.Done():
				return
			}
			last = admission.event
			progress.completed(1)
		}
		streamQueueBenchmarkSink = last
	}()
	var event agentctl.AgentEvent
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		admission := streamEventAdmission{event: event, accepted: make(chan struct{})}
		select {
		case queue <- admission:
		case <-ctx.Done():
			b.Fatal("unexpected cancellation")
		}
		progress.enqueued()
		close(admission.accepted)
	}
	close(queue)
	<-done
}

type benchmarkPooledAdmission struct {
	mu    sync.Mutex
	event agentctl.AgentEvent
}

type benchmarkCancellableAdmission struct {
	ready chan struct{}
	refs  atomic.Int32
	event agentctl.AgentEvent
}

type benchmarkCancellableQueue struct {
	items    chan *benchmarkCancellableAdmission
	pool     sync.Pool
	progress *streamProjectionProgress
}

func newBenchmarkCancellableQueue() *benchmarkCancellableQueue {
	return &benchmarkCancellableQueue{
		items: make(chan *benchmarkCancellableAdmission, streamProjectionQueueSize),
		pool: sync.Pool{New: func() any {
			return &benchmarkCancellableAdmission{ready: make(chan struct{}, 1)}
		}},
		progress: &streamProjectionProgress{ownerID: 1, tracker: &streamProjectionTracker{}},
	}
}

func (q *benchmarkCancellableQueue) release(item *benchmarkCancellableAdmission) {
	if item.refs.Add(-1) != 0 {
		return
	}
	item.event = agentctl.AgentEvent{}
	select {
	case <-item.ready:
	default:
	}
	q.pool.Put(item)
}

func (q *benchmarkCancellableQueue) enqueue(ctx context.Context, event agentctl.AgentEvent) bool {
	item := q.pool.Get().(*benchmarkCancellableAdmission)
	item.refs.Store(2)
	item.event = event
	select {
	case q.items <- item:
		q.progress.enqueued()
		item.ready <- struct{}{}
		q.release(item)
		return true
	case <-ctx.Done():
		item.event = agentctl.AgentEvent{}
		item.refs.Store(0)
		q.pool.Put(item)
		return false
	}
}

func (q *benchmarkCancellableQueue) receive(ctx context.Context, item *benchmarkCancellableAdmission) (agentctl.AgentEvent, bool) {
	select {
	case <-item.ready:
		event := item.event
		q.release(item)
		q.progress.completed(1)
		return event, true
	case <-ctx.Done():
		q.release(item)
		return agentctl.AgentEvent{}, false
	}
}

func TestStreamQueueCancellablePrototypeInterruptedAdmission(t *testing.T) {
	queue := newBenchmarkCancellableQueue()
	item := queue.pool.Get().(*benchmarkCancellableAdmission)
	item.refs.Store(2)
	item.event = agentctl.AgentEvent{Type: "pending"}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, ok := queue.receive(ctx, item); ok {
		t.Fatal("canceled consumer accepted an unready event")
	}
	item.ready <- struct{}{}
	queue.release(item)
	reused := queue.pool.Get().(*benchmarkCancellableAdmission)
	if reused.event.Type != "" {
		t.Fatal("pooled admission retained the canceled event")
	}
	select {
	case <-reused.ready:
		t.Fatal("pooled admission retained a readiness signal")
	default:
	}
}

func TestStreamQueueCancellablePrototypeConcurrentOrdering(t *testing.T) {
	const count = 10000
	queue := newBenchmarkCancellableQueue()
	results := make(chan []agentctl.AgentEvent, 1)
	go func() {
		events := make([]agentctl.AgentEvent, 0, count)
		for item := range queue.items {
			event, ok := queue.receive(t.Context(), item)
			if !ok {
				break
			}
			events = append(events, event)
		}
		results <- events
	}()
	for i := 0; i < count; i++ {
		if !queue.enqueue(t.Context(), agentctl.AgentEvent{Type: strconv.Itoa(i), Data: map[string]any{"index": i}}) {
			close(queue.items)
			<-results
			t.Fatalf("event %d was not admitted", i)
		}
	}
	close(queue.items)
	events := <-results
	if len(events) != count {
		t.Fatalf("got %d events, want %d", len(events), count)
	}
	for i, event := range events {
		if event.Type != strconv.Itoa(i) || event.Data["index"] != i {
			t.Fatalf("event %d was altered: %#v", i, event)
		}
	}
	snapshot := queue.progress.snapshot()
	if snapshot.enqueued != count || snapshot.completed != count || snapshot.pending != 0 {
		t.Fatalf("invalid progress: %+v", snapshot)
	}
}

type benchmarkPooledQueue struct {
	items    chan *benchmarkPooledAdmission
	pool     sync.Pool
	progress *streamProjectionProgress
}

func newBenchmarkPooledQueue() *benchmarkPooledQueue {
	return &benchmarkPooledQueue{
		items:    make(chan *benchmarkPooledAdmission, streamProjectionQueueSize),
		pool:     sync.Pool{New: func() any { return &benchmarkPooledAdmission{} }},
		progress: &streamProjectionProgress{ownerID: 1, tracker: &streamProjectionTracker{}},
	}
}

func (q *benchmarkPooledQueue) enqueue(ctx context.Context, event agentctl.AgentEvent) bool {
	item := q.pool.Get().(*benchmarkPooledAdmission)
	item.mu.Lock()
	item.event = event
	select {
	case q.items <- item:
		q.progress.enqueued()
		item.mu.Unlock()
		return true
	case <-ctx.Done():
		item.event = agentctl.AgentEvent{}
		item.mu.Unlock()
		q.pool.Put(item)
		return false
	}
}

func (q *benchmarkPooledQueue) receive(item *benchmarkPooledAdmission) agentctl.AgentEvent {
	item.mu.Lock()
	event := item.event
	item.event = agentctl.AgentEvent{}
	item.mu.Unlock()
	q.pool.Put(item)
	q.progress.completed(1)
	return event
}

func TestStreamQueuePrototypeCapacityAndCancellation(t *testing.T) {
	queue := newBenchmarkPooledQueue()
	if cap(queue.items) != streamProjectionQueueSize {
		t.Fatal("prototype capacity changed")
	}
	for i := 0; i < streamProjectionQueueSize; i++ {
		if !queue.enqueue(t.Context(), agentctl.AgentEvent{Type: strconv.Itoa(i)}) {
			t.Fatalf("event %d was not admitted", i)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if queue.enqueue(ctx, agentctl.AgentEvent{Type: "overflow"}) {
		t.Fatal("canceled admission succeeded on a full queue")
	}
	close(queue.items)
	count := 0
	for item := range queue.items {
		event := queue.receive(item)
		if event.Type != strconv.Itoa(count) {
			t.Fatalf("event %d: got %q", count, event.Type)
		}
		count++
	}
	snapshot := queue.progress.snapshot()
	if count != streamProjectionQueueSize || snapshot.enqueued != uint64(count) || snapshot.completed != uint64(count) || snapshot.pending != 0 {
		t.Fatalf("count=%d snapshot=%+v", count, snapshot)
	}
}

func TestStreamQueuePrototypeConcurrentOrderingAndOwnership(t *testing.T) {
	const count = 10000
	queue := newBenchmarkPooledQueue()
	results := make(chan []agentctl.AgentEvent, 1)
	go func() {
		events := make([]agentctl.AgentEvent, 0, count)
		for item := range queue.items {
			events = append(events, queue.receive(item))
		}
		results <- events
	}()
	for i := 0; i < count; i++ {
		if !queue.enqueue(t.Context(), agentctl.AgentEvent{
			Type: strconv.Itoa(i), Data: map[string]any{"index": i},
		}) {
			close(queue.items)
			<-results
			t.Fatalf("event %d was not admitted", i)
		}
	}
	close(queue.items)
	events := <-results
	if len(events) != count {
		t.Fatalf("got %d events, want %d", len(events), count)
	}
	for i, event := range events {
		if event.Type != strconv.Itoa(i) || event.Data["index"] != i {
			t.Fatalf("event %d was altered: %#v", i, event)
		}
	}
	snapshot := queue.progress.snapshot()
	if snapshot.enqueued != count || snapshot.completed != count || snapshot.pending != 0 {
		t.Fatalf("invalid progress: %+v", snapshot)
	}
}

// BenchmarkStreamQueueAdmissionPrototype exercises a test-only pooled handoff;
// it does not establish production ownership, cancellation or close semantics.
func BenchmarkStreamQueueAdmissionPrototype(b *testing.B) {
	queue := newBenchmarkPooledQueue()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		var last agentctl.AgentEvent
		for admission := range queue.items {
			event := queue.receive(admission)
			last = event
		}
		streamQueueBenchmarkSink = last
	}()
	var event agentctl.AgentEvent
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if !queue.enqueue(ctx, event) {
			b.Fatal("unexpected cancellation")
		}
	}
	close(queue.items)
	<-done
}

func BenchmarkStreamQueueAdmissionCancellablePrototype(b *testing.B) {
	queue := newBenchmarkCancellableQueue()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		var last agentctl.AgentEvent
		for admission := range queue.items {
			event, ok := queue.receive(ctx, admission)
			if !ok {
				return
			}
			last = event
		}
		streamQueueBenchmarkSink = last
	}()
	var event agentctl.AgentEvent
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if !queue.enqueue(ctx, event) {
			b.Fatal("unexpected cancellation")
		}
	}
	close(queue.items)
	<-done
}
