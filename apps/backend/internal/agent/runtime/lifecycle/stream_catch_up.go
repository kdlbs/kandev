package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"time"
)

const defaultStreamCatchUpTimeout = 5 * time.Second

// streamCatchUpTimeout bounds the total time spent joining or starting one
// re-attach, reading the journal high-water mark, and waiting for processing
// to finish. Tests may shorten it.
var streamCatchUpTimeout = defaultStreamCatchUpTimeout

var errStreamMessageCatchUpMissing = errors.New("agent updates stream missing before message")

// CatchUpAgentPromptStream gives delayed durable output a bounded chance to
// finish before a user message opens its turn. It returns at once for an
// attached stream, legacy delivery, a missing execution, or blocked recovery.
// A failure or timeout is reported to the caller but never rejects the message.
func (m *Manager) CatchUpAgentPromptStream(ctx context.Context, sessionID string) error {
	if m == nil || m.streamManager == nil || sessionID == "" {
		return nil
	}
	execution, exists := m.GetExecutionBySessionID(sessionID)
	if !exists || !streamCatchUpReady(execution) {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	waitCtx, cancel := context.WithTimeout(ctx, streamCatchUpTimeout)
	defer cancel()
	startupGeneration := execution.startupAttemptSnapshot()
	if !m.streamManager.streamReattachExecutionEligible(execution, startupGeneration) {
		return nil
	}
	if err := m.startOrJoinStreamCatchUp(execution, startupGeneration); err != nil {
		return err
	}
	target, err := m.readStreamHighWater(waitCtx, execution)
	if err != nil {
		return fmt.Errorf("read agent stream high-water mark: %w", err)
	}
	doneWait := m.streamManager.beginE2ECatchUpWait(sessionID)
	defer doneWait()
	return m.waitForStreamCatchUp(waitCtx, execution, startupGeneration, target)
}

func streamCatchUpReady(execution *AgentExecution) bool {
	if execution == nil || execution.DeliveryMode != DurableDeliveryV1 {
		return false
	}
	if execution.IsPassthrough || execution.PassthroughProcessID != "" {
		return false
	}
	if executionStreamAttached(execution) {
		return false
	}
	startupGeneration := execution.startupAttemptSnapshot()
	if execution.streamRecoveryBlockedForStartup(startupGeneration) {
		return false
	}
	return execution.isSessionInitialized() && !execution.startupRecoveryIsCancelled()
}

func executionStreamAttached(execution *AgentExecution) bool {
	if execution == nil {
		return false
	}
	client, release := execution.AcquireAgentCtlClient()
	defer release()
	return client != nil && client.HasAgentStream()
}

func (m *Manager) startOrJoinStreamCatchUp(execution *AgentExecution, startupGeneration uint64) error {
	if execution.streamReattachWorkerActive() {
		return nil
	}
	result := m.streamManager.scheduleStreamReattachAtCursor(
		execution, errStreamMessageCatchUpMissing, startupGeneration,
		streamRecoveryStarterMessage, execution.streamRecoveryCursor(startupGeneration),
	)
	if result == streamReattachNotScheduled {
		return errors.New("agent stream catch-up could not start recovery")
	}
	return nil
}

func (m *Manager) readStreamHighWater(ctx context.Context, execution *AgentExecution) (uint64, error) {
	client, release := execution.AcquireAgentCtlClient()
	if client == nil {
		release()
		return 0, errors.New("agentctl client is unavailable")
	}
	defer release()
	streamID := execution.DeliveryStreamID
	if streamID == "" {
		streamID = execution.SessionID
	}
	status, err := client.GetDeliveryCursorStatus(ctx, streamID)
	if err != nil {
		return 0, err
	}
	if status == nil || status.Stream == nil {
		return 0, errors.New("journal stream status is missing")
	}
	return status.Stream.HighWater, nil
}

func (m *Manager) waitForStreamCatchUp(
	ctx context.Context,
	execution *AgentExecution,
	startupGeneration, target uint64,
) error {
	tracker := execution.streamProjectionTracker()
	for {
		if execution.streamRecoveryBlockedForStartup(startupGeneration) {
			return nil
		}
		changed, done := tracker.waitForProcessed(target)
		if done {
			return nil
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
