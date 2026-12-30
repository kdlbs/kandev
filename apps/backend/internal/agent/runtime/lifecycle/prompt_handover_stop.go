package lifecycle

import (
	"context"
	"errors"

	"go.uber.org/zap"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// dispatchAdmittedPrompt writes the prompt once the sender owns the handover.
// A refusal for a scheduled turn returns the decision, so Stop can still win
// before the next attempt.
func (sm *SessionManager) dispatchAdmittedPrompt(
	ctx context.Context,
	execution *AgentExecution,
	prompt string,
	attachments []v1.MessageAttachment,
	promptGeneration uint64,
	steer bool,
	submissionID string,
) error {
	for {
		if !execution.promptHandover.claimDispatch() {
			return ErrPromptCancelledBeforeDispatch
		}
		err := sm.triggerPrompt(ctx, execution, prompt, attachments, promptGeneration, steer, submissionID)
		if !errors.Is(err, agentctl.ErrScheduledTurnActive) {
			return err
		}
		execution.promptHandover.deferDispatch()
		waitErr := sm.waitForScheduledTurnRelease(ctx, execution, promptGeneration)
		if waitErr != nil && !execution.promptHandover.stopped() {
			return &agentctl.RequestNotSentError{Err: errors.Join(err, waitErr)}
		}
	}
}

// abandonStoppedPrompt unwinds a sender that lost its handover to Stop. The
// prompt is proven unsent, so its submission settles without a recovery block.
// Stop owns the execution state, and waits only until finishHandover.
func (sm *SessionManager) abandonStoppedPrompt(
	ctx context.Context,
	execution *AgentExecution,
	delivery *models.AgentDeliverySubmission,
	promptGeneration uint64,
	callbacks sendPromptCallbacks,
	finishHandover func(),
) error {
	err := sm.settleUnsentInitialDelivery(
		ctx, delivery, &agentctl.RequestNotSentError{Err: ErrPromptCancelledBeforeDispatch},
	)
	if callbacks.deliverySubmissionID != "" {
		submissionID := deliverySubmissionIdentityForPrompt(callbacks.deliverySubmissionID, "")
		execution.clearDeliverySubmissionID(submissionID)
		clearInitialDeliverySubmissionID(execution, submissionID)
	}
	if promptGeneration != 0 && sm.turnChangeFailed != nil {
		sm.turnChangeFailed(ctx, execution, promptGeneration, err)
	}
	finishHandover()
	sm.reportPromptFailure(
		execution, promptGeneration, err, callbacks.onAdmissionRejected, callbacks.initialPromptReservation,
	)
	return err
}

// StopPromptBeforeDispatch stops the session's prompt while its sender has not
// written it to agentctl. It reports false when no unsent prompt was stopped,
// and the caller must then cancel the turn that the agent received.
func (m *Manager) StopPromptBeforeDispatch(ctx context.Context, sessionID string) (bool, error) {
	execution, exists := m.executionStore.GetBySessionID(sessionID)
	if !exists || execution.PassthroughProcessID != "" {
		return false, nil
	}
	return m.stopPromptHandover(ctx, execution, 0)
}

// stopPromptHandover resolves a Stop that overlaps a handover. It reports true
// when Stop won and no provider turn remains to cancel. When the sender won, it
// returns after agentctl acknowledged the prompt, so the caller's cancel
// follows the prompt it targets.
func (m *Manager) stopPromptHandover(
	ctx context.Context, execution *AgentExecution, generation uint64,
) (bool, error) {
	run, won := execution.promptHandover.claimCancel(generation)
	if run == nil {
		return false, nil
	}
	waitErr := waitForPromptHandover(ctx, run.done)
	if !won {
		if waitErr != nil {
			m.logger.Warn("prompt was not acknowledged before cancellation",
				zap.String("execution_id", execution.ID), zap.Error(waitErr))
		}
		return false, ctx.Err()
	}
	if waitErr != nil {
		m.logger.Warn("stopped prompt is still leaving its handover",
			zap.String("execution_id", execution.ID), zap.Error(waitErr))
	}
	admitted, scheduledTurn := execution.promptHandover.runState(run)
	if admitted == 0 {
		// The prompt left no state behind. A turn that the agent started on
		// its own still needs an ordinary cancel.
		current, exists := m.executionStore.promptLifecycleSnapshot(execution.ID)
		return !exists || current.status != v1.AgentStatusRunning, ctx.Err()
	}
	m.releaseStoppedPrompt(ctx, execution, admitted)
	if scheduledTurn {
		m.cancelScheduledTurn(ctx, execution)
	}
	return true, ctx.Err()
}

// releaseStoppedPrompt completes the admitted generation and marks the
// execution ready. The event is published asynchronously because callers can
// hold the session guard that its subscribers take.
func (m *Manager) releaseStoppedPrompt(ctx context.Context, execution *AgentExecution, generation uint64) {
	var state capturedDispatchReadyState
	var err error
	execution.withStartupAttempt(execution.startupAttemptSnapshot(), func(attemptID string) {
		execution.promptLifecycleMu.Lock()
		defer execution.promptLifecycleMu.Unlock()
		state, err = m.prepareCapturedDispatchReady(execution, generation, attemptID)
		if err != nil || state.ownershipLost {
			return
		}
		err = m.executionStore.WithLock(execution.ID, func(current *AgentExecution) {
			current.promptCompletionGeneration = generation
		})
	})
	if err != nil {
		m.logger.Warn("failed to release a stopped prompt",
			zap.String("execution_id", execution.ID), zap.Error(err))
		return
	}
	if !state.changed {
		return
	}
	m.logger.Info("prompt stopped before dispatch",
		zap.String("execution_id", execution.ID), zap.Uint64("prompt_generation", generation))
	m.persistExecutorRunning(context.WithoutCancel(ctx), execution)
	go func() {
		_ = m.eventPublisher.publishAgentEventPayload(context.Background(), events.AgentReady, state.payload)
	}()
	m.requestBackgroundSessionMCPReconfiguration(context.WithoutCancel(ctx), execution.SessionID)
}

func (m *Manager) cancelScheduledTurn(ctx context.Context, execution *AgentExecution) {
	client, release := execution.AcquireAgentCtlClient()
	defer release()
	if client == nil {
		return
	}
	if err := client.Cancel(ctx); err != nil {
		m.logger.Warn("failed to cancel the scheduled turn behind a stopped prompt",
			zap.String("execution_id", execution.ID), zap.Error(err))
	}
}
