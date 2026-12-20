package lifecycle

import (
	"context"
	"errors"
	"io"
	"net"
	"time"

	"github.com/gorilla/websocket"
	"go.uber.org/zap"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
)

// streamReattachStatusTimeout bounds each agentctl status probe made while
// deciding whether a dropped updates stream can be re-attached.
const streamReattachStatusTimeout = 5 * time.Second

// defaultStreamReattachBackoff is the delay before each re-attach attempt. The
// slice length is the attempt bound, so a persistently unreachable agentctl is
// reported as a stream failure after roughly half a minute.
var defaultStreamReattachBackoff = []time.Duration{
	500 * time.Millisecond, time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 15 * time.Second,
}

// scheduleStreamReattach retries a durable updates stream after a transport
// drop (abnormal websocket closure, unexpected EOF) while the agent process may
// still be running inside agentctl. It returns false when no attempt was
// scheduled, in which case the caller reports the disconnect immediately.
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
) bool {
	if execution == nil || execution.DeliveryMode != DurableDeliveryV1 ||
		disconnectErr == nil || !streamDropIsReattachable(disconnectErr) {
		return false
	}
	promptGeneration := execution.promptGenerationSnapshot()
	return sm.start(func() {
		if sm.reattachUpdatesStream(execution, startupGeneration, disconnectErr, func() bool {
			return sm.dialReattachedUpdatesStream(execution, startupGeneration)
		}) {
			return
		}
		sm.handleUpdatesDisconnectForGenerations(execution, disconnectErr, promptGeneration, startupGeneration)
	})
}

// dialReattachedUpdatesStream makes one exclusive dial for startupGeneration.
// It reports true when a socket is attached. Another path may own a pending
// dial, but that dial can still fail and must not end the bounded retry loop.
func (sm *StreamManager) dialReattachedUpdatesStream(execution *AgentExecution, startupGeneration uint64) bool {
	err := sm.dialUpdatesStream(execution, nil, updatesStreamDialOptions{reattach: true, startupGeneration: startupGeneration})
	if errors.Is(err, agentctl.ErrUpdatesStreamAlreadyActive) {
		client, release := execution.AcquireAgentCtlClient()
		if client == nil {
			return false
		}
		defer release()
		return client.HasAgentStream()
	}
	if err != nil {
		return false
	}
	client, release := execution.AcquireAgentCtlClient()
	if client == nil {
		return false
	}
	defer release()
	return client.HasAgentStream()
}

// streamDropIsReattachable accepts only a lost transport: an abnormal websocket
// closure, an unexpected EOF, or a network error. Everything else (an uncertain
// durable delivery needing reconciliation, a retired runtime lease, queue
// overflow, event-processing failures) is not fixed by dialing again.
func streamDropIsReattachable(err error) bool {
	if errors.Is(err, ErrUncertainPromptDelivery) ||
		errors.Is(err, agentctl.ErrRuntimeLeaseRetired) ||
		errors.Is(err, agentctl.ErrAgentEventQueueFull) ||
		errors.Is(err, errStreamEventProcessorQueueFull) ||
		errors.Is(err, errDeliveryReplayReconciled) {
		return false
	}
	var closeErr *websocket.CloseError
	var netErr net.Error
	return errors.As(err, &closeErr) || errors.As(err, &netErr) ||
		errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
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
	backoff := sm.reattachBackoff
	if backoff == nil {
		backoff = defaultStreamReattachBackoff
	}
	fields := []zap.Field{zap.String("execution_id", execution.ID), zap.String("session_id", execution.SessionID)}
	for attempt, delay := range backoff {
		if !sm.sleepOrStop(delay) {
			return false
		}
		if execution.startupAttemptSnapshot() != startupGeneration {
			return false
		}
		client, release := execution.AcquireAgentCtlClient()
		if client == nil {
			return false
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
			return false
		}
		if connect() {
			sm.refreshMCPCatalogAfterRecovery(execution)
			sm.logger.Info("re-attached agent stream after transport drop",
				append(fields, zap.Int("attempt", attempt+1), zap.NamedError("disconnect_error", disconnectErr))...)
			return true
		}
	}
	sm.logger.Warn("agent stream re-attach attempts exhausted", append(fields, zap.Error(disconnectErr))...)
	return false
}
