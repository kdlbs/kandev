package websocket

import (
	"errors"
	"hash/fnv"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

// Delivery-timing diagnostics are opt-in and bounded. They record only stage
// names, protocol action names, frame sizes, queue depth and caller-observed
// monotonic deltas. Payloads, paths, credentials and identity labels are never
// retained. All call sites begin with deliveryTimingOn so the disabled path is
// a single atomic load.
const deliveryTimingCapacity = 4096

type deliveryStage string

const (
	deliveryOutcomeNormal   = "normal"
	deliveryOutcomeTimeout  = "timeout"
	deliveryOutcomeAbnormal = "abnormal"
	deliveryOutcomeLocal    = "local"
)

const (
	deliveryStageRequest deliveryStage = "request_received"
	deliveryStageHandler deliveryStage = "handler_done"
	deliveryStageEnqueue deliveryStage = "enqueue"
	deliveryStageDequeue deliveryStage = "dequeue"
	deliveryStageWrite   deliveryStage = "write"
	deliveryStagePing    deliveryStage = "ping"
	deliveryStagePong    deliveryStage = "pong"
	deliveryStageClose   deliveryStage = "close"
)

type deliveryLane string

const (
	deliveryLaneRequest     deliveryLane = "request"
	deliveryLaneControl     deliveryLane = "control"
	deliveryLaneSemantic    deliveryLane = "semantic"
	deliveryLaneReplaceable deliveryLane = "replaceable"
	deliveryLaneKeepalive   deliveryLane = "keepalive"
)

type deliveryTimingSample struct {
	Stage      deliveryStage `json:"stage"`
	Lane       deliveryLane  `json:"lane"`
	Action     string        `json:"action,omitempty"`
	Bytes      int           `json:"bytes"`
	Duration   time.Duration `json:"duration_ns"`
	QueueDepth int           `json:"queue_depth,omitempty"`
	Outcome    string        `json:"outcome,omitempty"`
	TraceID    uint64        `json:"trace_id"`
	RequestKey uint32        `json:"request_key,omitempty"`
	At         time.Duration `json:"at_ns"`
}

type deliveryTimingRecorder struct {
	enabled      atomic.Bool
	nextTrace    atomic.Uint64
	mu           sync.Mutex
	samples      []deliveryTimingSample
	next         int
	count        int
	epoch        time.Time
	requests     map[uint32]uint64
	requestOrder []uint32
}

func newDeliveryTimingRecorder(enabled bool) *deliveryTimingRecorder {
	recorder := &deliveryTimingRecorder{
		samples:  make([]deliveryTimingSample, deliveryTimingCapacity),
		epoch:    time.Now(),
		requests: make(map[uint32]uint64),
	}
	recorder.enabled.Store(enabled)
	return recorder
}

// deliveryTiming reads KANDEV_WS_DELIVERY_PROFILE once at process start.
var deliveryTiming = newDeliveryTimingRecorder(os.Getenv("KANDEV_WS_DELIVERY_PROFILE") == "1")

func deliveryTimingOn() bool {
	return deliveryTiming.enabled.Load()
}

func (r *deliveryTimingRecorder) traceID() uint64 {
	if !r.enabled.Load() {
		return 0
	}
	return r.nextTrace.Add(1)
}

// requestKey hashes the opaque request id so cross-host artifacts can join
// stages without retaining the raw id.
func requestKey(requestID string) uint32 {
	if requestID == "" {
		return 0
	}
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(requestID))
	return hash.Sum32()
}

func (r *deliveryTimingRecorder) rememberRequest(traceID uint64, requestID string) uint32 {
	if !r.enabled.Load() || requestID == "" || traceID == 0 {
		return 0
	}
	key := requestKey(requestID)
	r.mu.Lock()
	if _, exists := r.requests[key]; !exists {
		r.requestOrder = append(r.requestOrder, key)
		if len(r.requestOrder) > deliveryTimingCapacity {
			oldest := r.requestOrder[0]
			r.requestOrder = r.requestOrder[1:]
			delete(r.requests, oldest)
		}
	}
	r.requests[key] = traceID
	r.mu.Unlock()
	return key
}

func (r *deliveryTimingRecorder) traceIDForRequest(requestID string) (uint64, uint32) {
	if !r.enabled.Load() || requestID == "" {
		return 0, 0
	}
	key := requestKey(requestID)
	r.mu.Lock()
	traceID := r.requests[key]
	delete(r.requests, key)
	r.mu.Unlock()
	return traceID, key
}

// classifyReadClose separates a normal peer close from a read timeout, a socket
// that this side closed, and an abnormal transport loss. A 1006 close with a
// deadline expiry is a timeout.
func classifyReadClose(err error) string {
	if err == nil {
		return deliveryOutcomeNormal
	}
	var netErr net.Error
	if isTimeoutError(err, &netErr) {
		return deliveryOutcomeTimeout
	}
	switch {
	case errors.Is(err, net.ErrClosed):
		return deliveryOutcomeLocal
	case websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway, websocket.CloseNoStatusReceived):
		return deliveryOutcomeNormal
	case websocket.IsCloseError(err, websocket.CloseAbnormalClosure):
		return deliveryOutcomeAbnormal
	default:
		return deliveryOutcomeAbnormal
	}
}

func isTimeoutError(err error, target *net.Error) bool {
	for err != nil {
		if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
			*target = netErr
			return true
		}
		type unwrapper interface{ Unwrap() error }
		next, ok := err.(unwrapper)
		if !ok {
			return false
		}
		err = next.Unwrap()
	}
	return false
}

func (r *deliveryTimingRecorder) record(sample deliveryTimingSample) {
	if !r.enabled.Load() {
		return
	}
	r.mu.Lock()
	sample.At = time.Since(r.epoch)
	r.samples[r.next] = sample
	r.next = (r.next + 1) % len(r.samples)
	if r.count < len(r.samples) {
		r.count++
	}
	r.mu.Unlock()
}

// snapshot returns retained samples oldest first.
func (r *deliveryTimingRecorder) snapshot() []deliveryTimingSample {
	r.mu.Lock()
	defer r.mu.Unlock()
	result := make([]deliveryTimingSample, 0, r.count)
	if r.count < len(r.samples) {
		return append(result, r.samples[:r.count]...)
	}
	result = append(result, r.samples[r.next:]...)
	return append(result, r.samples[:r.next]...)
}

func (r *deliveryTimingRecorder) reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	clear(r.samples)
	r.next = 0
	r.count = 0
	clear(r.requests)
	r.requestOrder = nil
	r.epoch = time.Now()
}

// deliveryFrameTrace carries only local timing metadata through the outbound
// queues. It is nil when diagnostics are disabled.
type deliveryFrameTrace struct {
	id         uint64
	requestKey uint32
	enqueuedAt time.Time
}

func (c *Client) recordDelivery(
	stage deliveryStage,
	lane deliveryLane,
	action string,
	bytes int,
	duration time.Duration,
	depth int,
	outcome string,
	traceID uint64,
) {
	if !deliveryTimingOn() {
		return
	}
	deliveryTiming.record(deliveryTimingSample{
		Stage:      stage,
		Lane:       lane,
		Action:     action,
		Bytes:      bytes,
		Duration:   duration,
		QueueDepth: depth,
		Outcome:    outcome,
		TraceID:    traceID,
	})
}

// beginFrameTrace starts queue-wait attribution for one admitted outbound
// frame. It returns nil without touching the clock when diagnostics are off.
func (c *Client) beginFrameTrace() *deliveryFrameTrace {
	if !deliveryTimingOn() {
		return nil
	}
	return &deliveryFrameTrace{id: deliveryTiming.traceID(), enqueuedAt: time.Now()}
}

// beginFrameTraceForRequest reuses the inbound trace id for the response to the
// same request, so request, handler, enqueue, dequeue and write stages join.
func (c *Client) beginFrameTraceForRequest(requestID string) *deliveryFrameTrace {
	if !deliveryTimingOn() {
		return nil
	}
	traceID, key := deliveryTiming.traceIDForRequest(requestID)
	if traceID == 0 {
		traceID = deliveryTiming.traceID()
	}
	return &deliveryFrameTrace{id: traceID, requestKey: key, enqueuedAt: time.Now()}
}

func (c *Client) recordFrameEnqueue(
	frame outboundNotification,
	depth int,
	outcome string,
) {
	if !deliveryTimingOn() {
		return
	}
	var traceID uint64
	if frame.trace != nil {
		traceID = frame.trace.id
	}
	c.recordDeliveryKeyed(
		deliveryStageEnqueue, frame.lane, frame.action, len(frame.data), 0, depth, outcome, traceID, frameRequestKey(frame),
	)
}

// noteFrameDequeue records queue wait before the socket write begins.
func (c *Client) noteFrameDequeue(frame outboundNotification) {
	if !deliveryTimingOn() {
		return
	}
	var duration time.Duration
	var traceID uint64
	if frame.trace != nil {
		duration = time.Since(frame.trace.enqueuedAt)
		traceID = frame.trace.id
	}
	c.recordDeliveryKeyed(
		deliveryStageDequeue, frame.lane, frame.action, len(frame.data), duration, 0, "started", traceID, frameRequestKey(frame),
	)
}

// noteFrameWrite records the socket write itself and the total local wait.
func (c *Client) noteFrameWrite(
	frame outboundNotification,
	started time.Time,
	outcome string,
) {
	if !deliveryTimingOn() {
		return
	}
	var traceID uint64
	if frame.trace != nil {
		traceID = frame.trace.id
	}
	c.recordDeliveryKeyed(
		deliveryStageWrite, frame.lane, frame.action, len(frame.data), time.Since(started), 0, outcome, traceID, frameRequestKey(frame),
	)
}

func (c *Client) beginInboundTrace(frameBytes int, action, requestID string) (uint64, time.Time) {
	if !deliveryTimingOn() {
		return 0, time.Time{}
	}
	started := time.Now()
	traceID := deliveryTiming.traceID()
	key := deliveryTiming.rememberRequest(traceID, requestID)
	c.recordDeliveryKeyed(
		deliveryStageRequest, deliveryLaneRequest, action, frameBytes, 0, 0, "received", traceID, key,
	)
	return traceID, started
}

func (c *Client) noteInboundResult(
	traceID uint64,
	action string,
	started time.Time,
	outcome string,
) {
	if traceID == 0 || !deliveryTimingOn() {
		return
	}
	c.recordDelivery(
		deliveryStageHandler, deliveryLaneRequest, action, 0, time.Since(started), 0, outcome, traceID,
	)
}

func frameRequestKey(frame outboundNotification) uint32 {
	if frame.trace == nil {
		return 0
	}
	return frame.trace.requestKey
}

func (c *Client) recordDeliveryKeyed(
	stage deliveryStage,
	lane deliveryLane,
	action string,
	bytes int,
	duration time.Duration,
	depth int,
	outcome string,
	traceID uint64,
	requestKey uint32,
) {
	if !deliveryTimingOn() {
		return
	}
	deliveryTiming.record(deliveryTimingSample{
		Stage:      stage,
		Lane:       lane,
		Action:     action,
		Bytes:      bytes,
		Duration:   duration,
		QueueDepth: depth,
		Outcome:    outcome,
		TraceID:    traceID,
		RequestKey: requestKey,
	})
}

func (c *Client) noteKeepalive(stage deliveryStage, outcome string, duration time.Duration) {
	if !deliveryTimingOn() {
		return
	}
	c.recordDelivery(stage, deliveryLaneKeepalive, "", 0, duration, 0, outcome, 0)
}

// DeliveryTimingEnabled reports whether the opt-in recorder is on.
func DeliveryTimingEnabled() bool { return deliveryTimingOn() }

// DeliveryTimingSnapshot returns retained samples for an opt-in debug endpoint.
func DeliveryTimingSnapshot() []deliveryTimingSample { return deliveryTiming.snapshot() }

// ResetDeliveryTiming clears retained samples for a bounded measurement run.
func ResetDeliveryTiming() { deliveryTiming.reset() }
