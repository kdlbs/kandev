package lifecycle

import (
	"context"
	"errors"
	"math/rand/v2"
	"sync"
	"time"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"go.uber.org/zap"
)

var errDeliveryAckOwnerRetired = errors.New("delivery acknowledgment owner retired")

const (
	durableDeliveryAckDelay       = 20 * time.Millisecond
	durableDeliveryAckBatchSize   = 256
	durableDeliveryAckRequestTime = 3 * time.Second
	durableDeliveryAckStallTime   = 5 * time.Minute
)

// durableDeliveryAckWorker coalesces projected cursors for one transport
// stream. Projection has already committed before schedule is called, so an
// ACK failure only delays the transport watermark and never hides output.
type durableDeliveryAckWorker struct {
	ctx       context.Context
	cancel    context.CancelFunc
	send      func(context.Context, uint64) error
	wake      chan struct{}
	execution *AgentExecution
	done      chan struct{}
	failures  uint
	onFailure func(error, time.Duration)

	mu               sync.Mutex
	pending          uint64
	acknowledged     uint64
	pendingEvents    int
	flushImmediately bool
	pendingSince     time.Time
	lastSuccess      time.Time
	stallReported    bool
}

func newDurableDeliveryAckWorker(send func(context.Context, uint64) error) *durableDeliveryAckWorker {
	ctx, cancel := context.WithCancel(context.Background())
	return &durableDeliveryAckWorker{
		ctx:    ctx,
		cancel: cancel,
		send:   send,
		wake:   make(chan struct{}, 1),
	}
}

func (w *durableDeliveryAckWorker) schedule(sequence uint64, terminal bool) {
	w.mu.Lock()
	if sequence > w.pending {
		if w.pending <= w.acknowledged {
			w.pendingSince = time.Now()
		}
		w.pending = sequence
	}
	w.pendingEvents++
	if terminal || w.pendingEvents >= durableDeliveryAckBatchSize {
		w.flushImmediately = true
	}
	w.mu.Unlock()
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

func (w *durableDeliveryAckWorker) snapshot() (uint64, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.pending <= w.acknowledged {
		return 0, false
	}
	return w.pending, w.flushImmediately
}

func (w *durableDeliveryAckWorker) clearFlush(sequence uint64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.recordProgressLocked(sequence, time.Now())
	w.pendingEvents = 0
	w.flushImmediately = false
}

func (w *durableDeliveryAckWorker) recordProgress(sequence uint64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.recordProgressLocked(sequence, time.Now())
}

func (w *durableDeliveryAckWorker) recordProgressLocked(sequence uint64, now time.Time) {
	if sequence <= w.acknowledged {
		return
	}
	w.acknowledged = sequence
	w.lastSuccess = now
	w.stallReported = false
	w.pendingSince = time.Time{}
	if w.pending > sequence {
		w.pendingSince = now
	}
}

func (w *durableDeliveryAckWorker) failureLog(now time.Time) (fields []zap.Field, stalled, suppress bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.stallReported || w.ctx.Err() != nil {
		return nil, false, true
	}
	fields = []zap.Field{zap.Time("pending_since", w.pendingSince), zap.Time("last_success", w.lastSuccess)}
	if !w.pendingSince.IsZero() && now.Sub(w.pendingSince) >= durableDeliveryAckStallTime {
		w.stallReported = true
		return append(fields, zap.Duration("stalled_for", now.Sub(w.pendingSince)),
			zap.Uint64("acknowledged", w.acknowledged), zap.Uint64("pending", w.pending)), true, false
	}
	return fields, false, false
}

func (w *durableDeliveryAckWorker) run() {
	for {
		if w.ctx.Err() != nil {
			return
		}
		sequence, immediate := w.snapshot()
		if sequence == 0 {
			if !w.waitForWake() {
				return
			}
			continue
		}
		if !immediate && !w.waitForDelay() {
			return
		}
		// A timer may have expired while more projected events arrived. Take
		// the highest cursor immediately before the one in-flight request.
		sequence, _ = w.snapshot()
		if sequence == 0 {
			continue
		}
		if !w.sendPending(sequence) {
			return
		}
	}
}

func (w *durableDeliveryAckWorker) waitForWake() bool {
	select {
	case <-w.wake:
		return true
	case <-w.ctx.Done():
		return false
	}
}

func (w *durableDeliveryAckWorker) waitForDelay() bool {
	timer := time.NewTimer(durableDeliveryAckDelay)
	defer timer.Stop()
	for {
		select {
		case <-timer.C:
			return true
		case <-w.wake:
			if _, immediate := w.snapshot(); immediate {
				return true
			}
		case <-w.ctx.Done():
			return false
		}
	}
}

func (w *durableDeliveryAckWorker) sendPending(sequence uint64) bool {
	requestCtx, cancel := context.WithTimeout(w.ctx, durableDeliveryAckRequestTime)
	err := w.send(requestCtx, sequence)
	cancel()
	if err == nil {
		if w.ctx.Err() != nil {
			return false
		}
		w.failures = 0
		w.clearFlush(sequence)
		return true
	}
	// Keep pending at the highest projected sequence. The next bounded retry is
	// independent of event notification and prompt dispatch.
	if w.ctx.Err() != nil || errors.Is(err, errDeliveryAckOwnerRetired) {
		return false
	}
	if errors.Is(err, journal.ErrOwnerMismatch) {
		if w.onFailure != nil {
			w.onFailure(err, 0)
		}
		w.cancel()
		return false
	}
	w.failures++
	delay := 100 * time.Millisecond << min(w.failures-1, 5)
	delay = min(5*time.Second, delay+time.Duration(rand.Int64N(int64(delay/4)+1)))
	if w.onFailure != nil {
		w.onFailure(err, delay)
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-w.ctx.Done():
		return false
	}
}

func (sm *StreamManager) scheduleDurableDeliveryAck(execution *AgentExecution, client *agentctl.Client, event agentctl.AgentEvent) {
	if !validDeliveryAckTarget(execution, client, event) {
		return
	}
	if sm.isExecutionCurrent != nil && !sm.isExecutionCurrent(execution) {
		return
	}
	execution.withAgentCtlClient(client, func() {
		sm.ackMu.Lock()
		defer sm.ackMu.Unlock()
		if sm.ackStopped {
			return
		}
		streamID := event.DeliveryStreamID
		worker := sm.ackWorkers[streamID]
		if worker == nil || worker.execution != execution || worker.ctx.Err() != nil {
			var previous <-chan struct{}
			if worker != nil {
				worker.cancel()
				previous = worker.done
			}
			worker = newDurableDeliveryAckWorker(nil)
			worker.send = sm.deliveryAckSender(execution, streamID, worker.recordProgress)
			worker.execution, worker.done = execution, make(chan struct{})
			worker.onFailure = sm.deliveryAckFailureLogger(worker, execution, streamID)
			sm.ackWorkers[streamID] = worker
			sm.ackWG.Add(1)
			go func(w *durableDeliveryAckWorker) {
				defer sm.ackWG.Done()
				defer close(w.done)
				if previous != nil {
					select {
					case <-previous:
					case <-w.ctx.Done():
						return
					}
				}
				w.run()
			}(worker)
		}
		terminal := event.Type == streams.EventTypeComplete || event.Type == streams.EventTypeError
		worker.schedule(event.DeliverySequence, terminal)
	})
}

func (sm *StreamManager) deliveryAckFailureLogger(worker *durableDeliveryAckWorker, execution *AgentExecution, streamID string) func(error, time.Duration) {
	return func(err error, delay time.Duration) {
		if sm.isExecutionCurrent != nil && !sm.isExecutionCurrent(execution) {
			return
		}
		fields, stalled, suppress := worker.failureLog(time.Now())
		if suppress {
			return
		}
		fields = append(fields, zap.String("stream_id", streamID), zap.String("execution_id", execution.ID),
			zap.String("reason", deliveryAckFailureReason(err)), zap.Duration("retry_after", delay))
		if stalled {
			sm.logger.Error("durable delivery acknowledgment stalled", fields...)
		} else {
			sm.logger.Warn("durable delivery acknowledgment deferred", fields...)
		}
	}
}

// Each request pins the execution's current authenticated connection. Pending
// cursors survive connection replacement, including streams with no new output.
func (sm *StreamManager) deliveryAckSender(execution *AgentExecution, streamID string, progress func(uint64)) func(context.Context, uint64) error {
	return func(ctx context.Context, sequence uint64) error {
		if sm.isExecutionCurrent != nil && !sm.isExecutionCurrent(execution) {
			return errDeliveryAckOwnerRetired
		}
		client, release := execution.AcquireAgentCtlClient()
		if client == nil {
			return errors.New("delivery acknowledgment connection unavailable")
		}
		defer release()
		if err := ctx.Err(); err != nil {
			return err
		}
		status, err := client.GetDeliveryCursorStatus(ctx, streamID)
		if err != nil {
			return err
		}
		if !deliveryAckDescriptorMatches(status, execution, streamID) {
			return journal.ErrOwnerMismatch
		}
		if err := validateRecoveredReplayStream(*status.Stream, execution, streamID, sequence); err != nil {
			return journal.ErrOwnerMismatch
		}
		if sm.isExecutionCurrent != nil && !sm.isExecutionCurrent(execution) {
			return context.Canceled
		}
		if progress != nil {
			progress(status.Stream.Acknowledged)
		}
		if status.Stream.Acknowledged >= sequence {
			return nil
		}
		return sm.deliveryJournalReleaser().acknowledge(ctx, client, streamID, sequence)
	}
}

func deliveryAckFailureReason(err error) string {
	var response *agentctl.DeliveryHTTPError
	switch {
	case errors.Is(err, errDeliveryDurabilityBarrier):
		return "durability_barrier"
	case errors.Is(err, journal.ErrOwnerMismatch):
		return "owner_mismatch"
	case errors.Is(err, context.Canceled):
		return "owner_cancelled"
	case errors.Is(err, context.DeadlineExceeded):
		return cursorInventoryTimeoutReason
	case errors.As(err, &response):
		return "http_error"
	default:
		return "transport"
	}
}

func validDeliveryAckTarget(execution *AgentExecution, client *agentctl.Client, event agentctl.AgentEvent) bool {
	return execution != nil && client != nil && event.DeliveryStreamID != "" && event.DeliverySequence > 0
}

func deliveryAckDescriptorMatches(status *agentctl.DeliveryStatus, execution *AgentExecution, streamID string) bool {
	return status != nil && status.Durable && journal.SupportsDeliveryVersion(status.Version) && status.Stream != nil && status.SessionID == execution.SessionID && status.IncarnationID == execution.DeliveryIncarnationID && status.HarnessGeneration == execution.DeliveryHarnessGeneration && status.StreamID == streamID
}
