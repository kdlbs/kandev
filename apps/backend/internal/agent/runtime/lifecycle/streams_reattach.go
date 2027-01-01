package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.uber.org/zap"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// streamReattachStatusTimeout bounds each agentctl status probe made while
// deciding whether a dropped updates stream can be re-attached.
const streamReattachStatusTimeout = 5 * time.Second

// streamProcessingFailureLimit is the number of consecutive processing
// failures at one projected cursor before automatic recovery is blocked for
// the startup generation.
const streamProcessingFailureLimit = 3

const (
	streamRecoveryStarterDrop          = "drop"
	streamRecoveryStarterCheck         = "check"
	streamRecoveryStarterMessage       = "message"
	streamRecoveryCauseProcessingError = "processing_failure"
	streamRecoveryCauseTransport       = "transport"
)

var (
	errStreamRecoveryBlocked           = errors.New("agent stream recovery blocked after repeated processing failures")
	errStreamTransportRetriesExhausted = errors.New("agent stream transport retries exhausted")
)

// defaultStreamReattachBackoff is the delay before each re-attach attempt. The
// slice length is the attempt bound, so a persistently unreachable agentctl is
// reported as a stream failure after roughly half a minute.
var defaultStreamReattachBackoff = []time.Duration{
	500 * time.Millisecond, time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 15 * time.Second,
}

type streamRecoveryFailureState struct {
	startupGeneration uint64
	cursor            uint64
	failures          int
	blocked           bool
	eventSequence     uint64
}

type streamProcessingFailure struct {
	err             error
	projectedCursor uint64
	failedSequence  uint64
}

func (e *streamProcessingFailure) Error() string {
	if e == nil || e.err == nil {
		return "agent stream processing failed"
	}
	return e.err.Error()
}

func (e *streamProcessingFailure) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.err
}

func newStreamProcessingFailure(err error, projectedCursor, failedSequence uint64) error {
	if err == nil {
		return nil
	}
	return &streamProcessingFailure{
		err:             err,
		projectedCursor: projectedCursor,
		failedSequence:  failedSequence,
	}
}

func isStreamProcessingFailure(err error) bool {
	var failure *streamProcessingFailure
	return errors.As(err, &failure)
}

func streamProcessingFailureDetails(err error) (projectedCursor, failedSequence uint64, ok bool) {
	var failure *streamProcessingFailure
	if !errors.As(err, &failure) || failure == nil {
		return 0, 0, false
	}
	return failure.projectedCursor, failure.failedSequence, true
}

type streamReattachScheduleResult int

const (
	streamReattachNotScheduled streamReattachScheduleResult = iota
	streamReattachScheduled
	streamReattachAlreadyActive
)

type streamReattachRequest struct {
	disconnectErr     error
	startupGeneration uint64
	starter           string
	projectedCursor   uint64
	promptGeneration  uint64
}

type streamReattachLogContext struct {
	starter         string
	cause           string
	projectedCursor uint64
}

func normalizeStreamRecoveryStarter(starter string) string {
	switch starter {
	case streamRecoveryStarterDrop, streamRecoveryStarterCheck, streamRecoveryStarterMessage:
		return starter
	default:
		return streamRecoveryStarterDrop
	}
}

func streamRecoveryCause(err error) string {
	if isStreamProcessingFailure(err) {
		return streamRecoveryCauseProcessingError
	}
	return streamRecoveryCauseTransport
}

func streamRecoveryFailureCounts(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, agentctl.ErrRuntimeLeaseRetired) ||
		errors.Is(err, errDeliveryReplayReconciled) ||
		errors.Is(err, ErrDurableAdoptionIdentityMismatch) ||
		errors.Is(err, context.Canceled) {
		return false
	}
	return true
}

func (e *AgentExecution) recordStreamProcessingFailure(
	startupGeneration, cursor, eventSequence uint64,
) (failures int, blocked, newlyBlocked bool) {
	if e == nil {
		return 0, false, false
	}
	e.streamRecoveryMu.Lock()
	state := &e.streamRecovery
	if state.failures > 0 && startupGeneration < state.startupGeneration {
		e.streamRecoveryMu.Unlock()
		return 0, false, false
	}
	if state.failures == 0 || state.startupGeneration != startupGeneration || state.cursor != cursor {
		state.startupGeneration = startupGeneration
		state.cursor = cursor
		state.failures = 1
		state.blocked = false
	} else {
		state.failures++
	}
	state.eventSequence = eventSequence
	if state.failures >= streamProcessingFailureLimit {
		newlyBlocked = !state.blocked
		state.blocked = true
	}
	failures = state.failures
	blocked = state.blocked
	e.streamRecoveryMu.Unlock()
	if blocked {
		e.streamProjectionTracker().notifyProcessedWaiters()
	}
	return failures, blocked, newlyBlocked
}

func (e *AgentExecution) streamReattachWorkerActive() bool {
	if e == nil {
		return false
	}
	e.streamReattachMu.Lock()
	defer e.streamReattachMu.Unlock()
	return e.streamReattachActive
}

func (e *AgentExecution) noteStreamProjectionProgress(startupGeneration, cursor uint64) {
	if e == nil {
		return
	}
	e.streamRecoveryMu.Lock()
	defer e.streamRecoveryMu.Unlock()
	state := &e.streamRecovery
	if state.failures == 0 || startupGeneration < state.startupGeneration {
		return
	}
	if state.startupGeneration != startupGeneration || cursor > state.cursor {
		*state = streamRecoveryFailureState{}
	}
}

func (e *AgentExecution) clearStreamRecoveryStateForStartup(startupGeneration uint64) {
	if e == nil {
		return
	}
	e.streamRecoveryMu.Lock()
	defer e.streamRecoveryMu.Unlock()
	if e.streamRecovery.failures > 0 && e.streamRecovery.startupGeneration < startupGeneration {
		e.streamRecovery = streamRecoveryFailureState{}
	}
}

func (e *AgentExecution) streamRecoveryBlockedForStartup(startupGeneration uint64) bool {
	if e == nil {
		return false
	}
	e.streamRecoveryMu.Lock()
	defer e.streamRecoveryMu.Unlock()
	state := &e.streamRecovery
	if state.failures > 0 && state.startupGeneration != startupGeneration {
		if startupGeneration > state.startupGeneration {
			*state = streamRecoveryFailureState{}
		}
		return false
	}
	return state.blocked
}

func (e *AgentExecution) streamRecoveryCursor(startupGeneration uint64) uint64 {
	if e == nil {
		return 0
	}
	e.streamRecoveryMu.Lock()
	defer e.streamRecoveryMu.Unlock()
	if e.streamRecovery.failures > 0 && e.streamRecovery.startupGeneration == startupGeneration {
		return e.streamRecovery.cursor
	}
	return 0
}

func (e *AgentExecution) streamReattachBusy() bool {
	if e == nil {
		return false
	}
	e.streamReattachMu.Lock()
	defer e.streamReattachMu.Unlock()
	return e.streamReattachActive || e.streamReattachPending != nil
}

func (e *AgentExecution) startOrQueueStreamReattach(request streamReattachRequest) (started, busy bool) {
	if e == nil {
		return false, false
	}
	e.streamReattachMu.Lock()
	defer e.streamReattachMu.Unlock()
	e.streamReattachRequests.Add(1)
	if e.streamReattachActive {
		pending := request
		e.streamReattachPending = &pending
		return false, true
	}
	e.streamReattachActive = true
	return true, false
}

func (e *AgentExecution) releaseStreamReattach() {
	if e == nil {
		return
	}
	e.streamReattachMu.Lock()
	e.streamReattachActive = false
	e.streamReattachPending = nil
	e.streamReattachMu.Unlock()
}

// takeSupersedingStreamReattach hands the worker a queued request that belongs
// to a newer startup than the one it was serving.
func (e *AgentExecution) takeSupersedingStreamReattach(startupGeneration uint64) (streamReattachRequest, bool) {
	e.streamReattachMu.Lock()
	defer e.streamReattachMu.Unlock()
	pending := e.streamReattachPending
	if pending == nil || pending.startupGeneration <= startupGeneration {
		return streamReattachRequest{}, false
	}
	e.streamReattachPending = nil
	return *pending, true
}

func (e *AgentExecution) finishAttachedStreamReattach() (next streamReattachRequest, hasNext, released bool) {
	if e == nil {
		return streamReattachRequest{}, false, true
	}
	e.streamReattachMu.Lock()
	defer e.streamReattachMu.Unlock()
	if e.streamReattachPending != nil {
		client, release := e.AcquireAgentCtlClient()
		attached := client != nil && client.HasAgentStream()
		release()
		if !attached {
			next = *e.streamReattachPending
			e.streamReattachPending = nil
			return next, true, false
		}
		e.streamReattachPending = nil
	}
	e.streamReattachActive = false
	return streamReattachRequest{}, false, true
}

// scheduleStreamReattach retries a durable updates stream after a transport
// drop or event processing failure while the agent process may still be
// running inside agentctl. It returns false when no attempt was scheduled or
// another worker already owns this execution, in which case the caller decides
// whether to report a disconnect.
//
// Only durable streams are retried: their writer replays from the projected
// cursor, so no terminal event emitted while disconnected is lost. A legacy
// stream cannot replay a completion, so its drop is reported as before.
//
// The attempt runs on its own goroutine so the dead connection's reader can
// finish unwinding first. If the stream cannot be re-attached, the original
// disconnect is reported against the prompt and startup generations observed
// at the drop, never ones admitted during the retry window.
func (sm *StreamManager) scheduleStreamReattach(
	execution *AgentExecution,
	disconnectErr error,
	startupGeneration uint64,
	starter string,
) bool {
	projectedCursor := execution.streamRecoveryCursor(startupGeneration)
	if failureCursor, _, ok := streamProcessingFailureDetails(disconnectErr); ok {
		projectedCursor = failureCursor
	}
	return sm.scheduleStreamReattachAtCursor(
		execution, disconnectErr, startupGeneration, normalizeStreamRecoveryStarter(starter), projectedCursor,
	) == streamReattachScheduled
}

func (sm *StreamManager) scheduleStreamReattachAtCursor(
	execution *AgentExecution,
	disconnectErr error,
	startupGeneration uint64,
	starter string,
	projectedCursor uint64,
) streamReattachScheduleResult {
	if execution == nil || execution.DeliveryMode != DurableDeliveryV1 ||
		disconnectErr == nil || !streamDropIsReattachable(disconnectErr) {
		return streamReattachNotScheduled
	}
	if !sm.streamReattachExecutionEligible(execution, startupGeneration) {
		return streamReattachNotScheduled
	}
	request := streamReattachRequest{
		disconnectErr:     disconnectErr,
		startupGeneration: startupGeneration,
		starter:           normalizeStreamRecoveryStarter(starter),
		projectedCursor:   projectedCursor,
		promptGeneration:  execution.promptGenerationSnapshot(),
	}
	started, alreadyActive := execution.startOrQueueStreamReattach(request)
	if alreadyActive {
		return streamReattachAlreadyActive
	}
	if !started {
		return streamReattachNotScheduled
	}
	if !sm.start(func() {
		sm.runStreamReattachWorker(execution, request)
	}) {
		execution.releaseStreamReattach()
		return streamReattachNotScheduled
	}
	return streamReattachScheduled
}

func (sm *StreamManager) runStreamReattachWorker(execution *AgentExecution, request streamReattachRequest) {
	released := false
	defer func() {
		if !released {
			execution.releaseStreamReattach()
		}
	}()
	for {
		logContext := streamReattachLogContext{
			starter:         request.starter,
			cause:           streamRecoveryCause(request.disconnectErr),
			projectedCursor: request.projectedCursor,
		}
		attached, exhausted := sm.reattachUpdatesStreamOutcome(
			execution, request.startupGeneration, request.disconnectErr, func() bool {
				return sm.dialReattachedUpdatesStream(execution, request.startupGeneration)
			}, logContext,
		)
		if attached {
			next, hasNext, releasedNow := execution.finishAttachedStreamReattach()
			if releasedNow {
				released = true
			}
			if !hasNext {
				return
			}
			request = next
			continue
		}
		if next, ok := execution.takeSupersedingStreamReattach(request.startupGeneration); ok {
			request = next
			continue
		}
		if execution.streamRecoveryBlockedForStartup(request.startupGeneration) {
			return
		}
		reportErr := request.disconnectErr
		if exhausted {
			reportErr = fmt.Errorf("%w: %w", errStreamTransportRetriesExhausted, request.disconnectErr)
		}
		sm.handleUpdatesDisconnectForGenerations(
			execution, reportErr, request.promptGeneration, request.startupGeneration,
		)
		return
	}
}

func (sm *StreamManager) streamReattachExecutionEligible(
	execution *AgentExecution,
	startupGeneration uint64,
) bool {
	state, ok := sm.executionEligibilitySnapshot(execution)
	if !ok || state.deliveryMode != DurableDeliveryV1 || state.passthrough ||
		state.workspaceRebinding || state.suspended {
		return false
	}
	if execution.startupAttemptSnapshot() != startupGeneration || execution.startupRecoveryIsCancelled() {
		return false
	}
	if state.status != "" && state.status != v1.AgentStatusReady && state.status != v1.AgentStatusRunning {
		return false
	}
	if sm.isExecutionCurrent != nil && !sm.isExecutionCurrent(execution) {
		return false
	}
	if execution.streamRecoveryBlockedForStartup(startupGeneration) {
		return false
	}
	return true
}

func (sm *StreamManager) executionEligibilitySnapshot(execution *AgentExecution) (streamExecutionEligibility, bool) {
	if execution == nil {
		return streamExecutionEligibility{}, false
	}
	if sm != nil && sm.executionEligibilityState != nil {
		return sm.executionEligibilityState(execution)
	}
	return streamExecutionEligibilityFor(execution), true
}

// dialReattachedUpdatesStream makes one exclusive dial for startupGeneration.
// It reports true when a socket is attached. Another path may own a pending
// dial, but that dial can still fail and must not end the bounded retry loop.
func (sm *StreamManager) dialReattachedUpdatesStream(execution *AgentExecution, startupGeneration uint64) bool {
	err := sm.dialUpdatesStream(execution, nil, updatesStreamDialOptions{reattach: true, startupGeneration: startupGeneration})
	if errors.Is(err, agentctl.ErrUpdatesStreamAlreadyActive) {
		client, release := execution.AcquireAgentCtlClient()
		defer release()
		return client != nil && client.HasAgentStream()
	}
	if err != nil {
		return false
	}
	client, release := execution.AcquireAgentCtlClient()
	defer release()
	return client != nil && client.HasAgentStream()
}

// streamDropIsReattachable accepts a lost transport or an event processing
// failure. Reconciliation failures, a retired runtime lease, queue overflow,
// replay reconciliation, and cancellation are not fixed by dialing again.
func streamDropIsReattachable(err error) bool {
	if err == nil {
		return false
	}
	if isStreamProcessingFailure(err) {
		return streamRecoveryFailureCounts(err) &&
			!errors.Is(err, agentctl.ErrAgentEventQueueFull) &&
			!errors.Is(err, errStreamEventProcessorQueueFull)
	}
	return !errors.Is(err, ErrUncertainPromptDelivery) &&
		!errors.Is(err, agentctl.ErrRuntimeLeaseRetired) &&
		!errors.Is(err, agentctl.ErrAgentEventQueueFull) &&
		!errors.Is(err, errStreamEventProcessorQueueFull) &&
		!errors.Is(err, errDeliveryReplayReconciled) &&
		!errors.Is(err, context.Canceled)
}

// reattachUpdatesStream polls agentctl with backoff and calls connect once it
// confirms the agent is still running. It returns true when the stream is
// attached again. It returns false when the attempts are exhausted, agentctl
// reports no running agent, the execution lost its client or was superseded by
// a newer startup, or the manager is stopping.
func (sm *StreamManager) reattachUpdatesStream(
	execution *AgentExecution,
	startupGeneration uint64,
	disconnectErr error,
	connect func() bool,
) bool {
	attached, _ := sm.reattachUpdatesStreamOutcome(
		execution, startupGeneration, disconnectErr, connect,
		streamReattachLogContext{
			starter:         streamRecoveryStarterDrop,
			cause:           streamRecoveryCause(disconnectErr),
			projectedCursor: execution.streamRecoveryCursor(startupGeneration),
		},
	)
	return attached
}

func (sm *StreamManager) reattachUpdatesStreamOutcome(
	execution *AgentExecution,
	startupGeneration uint64,
	disconnectErr error,
	connect func() bool,
	logContext streamReattachLogContext,
) (attached, exhausted bool) {
	backoff := sm.reattachBackoff
	if backoff == nil {
		backoff = defaultStreamReattachBackoff
	}
	fields := []zap.Field{
		zap.String("execution_id", execution.ID),
		zap.String("session_id", execution.SessionID),
		zap.Uint64("projected_cursor", logContext.projectedCursor),
		zap.String("starter", logContext.starter),
		zap.String("cause", logContext.cause),
	}
	for attempt, delay := range backoff {
		if !sm.sleepOrStop(delay) {
			return false, false
		}
		if !sm.streamReattachExecutionEligible(execution, startupGeneration) {
			return false, false
		}
		client, release := execution.AcquireAgentCtlClient()
		if client == nil {
			release()
			return false, false
		}
		ctx, cancel := context.WithTimeout(execution.SessionTraceContext(), streamReattachStatusTimeout)
		status, err := client.GetStatus(ctx)
		cancel()
		release()
		if err != nil {
			sm.logger.Debug("agentctl unreachable while re-attaching agent stream",
				append(fields, zap.Int("attempt", attempt+1), zap.Error(err))...)
			continue
		}
		if !status.IsAgentRunning() {
			sm.logger.Info("agent no longer running after stream drop; not re-attaching",
				append(fields, zap.String("agent_status", status.AgentStatus))...)
			return false, false
		}
		if connect() {
			sm.refreshMCPCatalogAfterRecovery(execution)
			sm.logger.Info("re-attached agent stream after stream drop",
				append(fields, zap.Int("attempt", attempt+1), zap.NamedError("disconnect_error", disconnectErr))...)
			return true, false
		}
	}
	sm.logger.Warn("agent stream re-attach attempts exhausted",
		append(fields, zap.Int("attempts", len(backoff)), zap.Error(disconnectErr))...)
	return false, true
}
