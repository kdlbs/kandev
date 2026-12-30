package lifecycle

import (
	"context"
	"errors"
	"time"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"go.uber.org/zap"
)

const turnChangeTerminalCaptureTimeout = 20 * time.Second
const turnChangeSummaryTimeout = 90 * time.Second
const turnChangeTerminalCompletionBudget = time.Second
const turnChangeCancelRequestTimeout = 2 * time.Second
const turnChangeRetryInitialDelay = 250 * time.Millisecond
const turnChangeRetryMaximumDelay = 5 * time.Second

// A completed prompt can publish readiness before its immutable endpoint is
// persisted. Successors wait for that fence before claiming a new generation.
func (sm *SessionManager) waitForTurnChangeCapture(ctx context.Context, execution *AgentExecution) error {
	execution.promptLifecycleMu.Lock()
	done := execution.turnChangeCaptureDone
	execution.promptLifecycleMu.Unlock()
	if done == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, turnChangeTerminalCaptureTimeout)
	defer cancel()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-sm.stopCh:
		return context.Canceled
	}
}

func (m *Manager) admitTurnChangeCapture(ctx context.Context, execution *AgentExecution, generation uint64) error {
	if m == nil || m.turnChangeCaptureHandler == nil || !eligibleTurnChangeExecution(execution) || generation == 0 {
		return nil
	}
	// Launch preparation can finish before its environment checkout inventory
	// is persisted. Refresh at generation admission, after launch persistence,
	// so the immutable start is bound to the checkout the executor will use.
	m.populateLaunchTurnChangeCheckouts(ctx, execution)
	turnID := execution.promptTurnIDForGeneration(generation)
	if turnID == "" {
		return nil
	}
	client, release := execution.AcquireAgentCtlClient()
	defer release()
	return m.turnChangeCaptureHandler.AdmitTurnChanges(ctx, turnChangeAdmission(execution, generation, turnID), client)
}

func (m *Manager) populateLaunchTurnChangeCheckouts(ctx context.Context, execution *AgentExecution) {
	if m == nil || m.workspaceInfoProvider == nil || !eligibleTurnChangeExecution(execution) {
		return
	}
	info, err := m.workspaceInfoProvider.GetWorkspaceInfoForSession(ctx, execution.TaskID, execution.SessionID)
	if err != nil {
		m.logger.Warn("failed to load task checkout manifest for turn-change capture",
			zap.String("task_id", execution.TaskID), zap.String("session_id", execution.SessionID), zap.Error(err))
		return
	}
	if info == nil || info.TaskEnvironmentID != execution.TaskEnvironmentID {
		m.logger.Warn("task checkout manifest does not match execution environment for turn-change capture",
			zap.String("task_id", execution.TaskID), zap.String("session_id", execution.SessionID),
			zap.String("task_environment_id", execution.TaskEnvironmentID))
		return
	}
	executorType := info.ExecutorType
	if executorType == "" {
		executorType = execution.ExecutorType
	}
	execution.TurnChangeCheckouts = turnChangeCheckoutsFromWorkspaceRepositories(info.WorkspaceRepositories, executorType)
}

func (m *Manager) failTurnChangeDispatch(ctx context.Context, execution *AgentExecution, generation uint64, dispatchErr error) {
	if m == nil || m.turnChangeCaptureHandler == nil || !eligibleTurnChangeExecution(execution) || generation == 0 {
		return
	}
	turnID := execution.promptTurnIDForGeneration(generation)
	if turnID == "" {
		return
	}
	terminal := TurnChangeTerminal{
		TurnChangeAdmission: turnChangeAdmission(execution, generation, turnID),
		At:                  time.Now().UTC(),
		Outcome:             "dispatch_error",
	}
	if dispatchErr != nil {
		terminal.Outcome = "dispatch_error: " + dispatchErr.Error()
	}
	if errors.Is(dispatchErr, ErrPromptCancelledBeforeDispatch) {
		// The agent never ran, so there is no end state to capture.
		m.abandonTurnChangeSummary(execution, terminal, dispatchErr)
		return
	}
	ctx, cancel := context.WithTimeout(ctx, turnChangeTerminalCaptureTimeout)
	defer cancel()
	client, release := execution.AcquireAgentCtlClient()
	defer release()
	if err := m.turnChangeCaptureHandler.FinishTurnChanges(ctx, terminal, client); err != nil {
		m.logger.Warn("failed to finalize turn-change capture after prompt dispatch error",
			zap.String("execution_id", execution.ID), zap.Uint64("prompt_generation", generation), zap.Error(err))
		return
	}
	m.scheduleTurnChangeSummary(execution, terminal, 0)
}

func (m *Manager) finishTurnChangeCapture(execution *AgentExecution, event *agentctl.AgentEvent, isError bool, stopReason string) {
	if m == nil || m.turnChangeCaptureHandler == nil || event == nil || event.PromptGeneration == 0 ||
		!eligibleTurnChangeExecution(execution) || event.TurnID == "" {
		return
	}
	if execution.turnChangeCaptureGeneration != event.PromptGeneration {
		return
	}
	// The completion claim keeps the generation immutable. Release its mutex
	// while checkpoint and database I/O run; BeginPrompt observes the fence.
	execution.promptLifecycleMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), turnChangeTerminalCompletionBudget)
	client, release := execution.AcquireAgentCtlClient()
	terminal := turnChangeTerminalForEvent(execution, event, isError, stopReason)
	finishErr := m.turnChangeCaptureHandler.FinishTurnChanges(ctx, terminal, client)
	if finishErr != nil {
		m.logger.Warn("failed to finalize turn-change capture at terminal boundary",
			zap.String("execution_id", execution.ID), zap.Uint64("prompt_generation", event.PromptGeneration), zap.Error(finishErr))
	}
	release()
	cancel()
	if finishErr != nil && permanentTurnChangeError(finishErr) {
		m.startTurnChangeRetry(func() {
			m.completeRetriedTurnChangeCapture(execution, terminal, finishErr)
		})
	}
	execution.promptLifecycleMu.Lock()
	if finishErr == nil {
		clearTurnChangeCaptureAnchor(execution, event.PromptGeneration)
		finishTurnChangeCaptureLocked(execution, event.PromptGeneration)
		execution.promptLifecycleMu.Unlock()
		m.processTurnChangeSummaryBeforeTeardown(execution, terminal)
		execution.promptLifecycleMu.Lock()
	} else if !permanentTurnChangeError(finishErr) {
		m.retryTurnChangeCapture(execution, terminal)
	}
}

func (m *Manager) processTurnChangeSummaryBeforeTeardown(execution *AgentExecution, terminal TurnChangeTerminal) {
	processor, ok := m.turnChangeCaptureHandler.(TurnChangeSummaryProcessor)
	if !ok {
		return
	}
	_, canSettle := m.turnChangeCaptureHandler.(turnChangeAbandoner)
	client, release := execution.AcquireAgentCtlClient()
	ctx, cancel := m.turnChangeAttemptContext(turnChangeSummaryTimeout)
	err := processor.ProcessTurnChanges(ctx, terminal, client)
	cancel()
	release()
	if err != nil {
		if reason := turnChangeSummaryStopReason(err); reason != "" && (!canSettle || permanentTurnChangeError(err)) {
			m.logTurnChangeSummaryStopped(execution, terminal, err, reason, 1)
			if canSettle {
				m.abandonTurnChangeSummary(execution, terminal, err)
			}
			return
		}
		m.logger.Warn("failed to process turn-change summary before executor teardown",
			zap.String("execution_id", execution.ID),
			zap.Uint64("prompt_generation", terminal.PromptGeneration),
			zap.Error(err))
		if permanentTurnChangeError(err) {
			m.abandonTurnChangeSummary(execution, terminal, err)
			return
		}
		m.scheduleTurnChangeSummary(execution, terminal, 1)
	}
}

// startTurnChangeCapture keeps completion publication independent from Git and
// persistence latency. The generation fence remains held until capture succeeds.
func (m *Manager) startTurnChangeCapture(execution *AgentExecution, event *agentctl.AgentEvent, isError bool, stopReason string) {
	if m == nil || m.turnChangeCaptureHandler == nil || event == nil || event.PromptGeneration == 0 ||
		!eligibleTurnChangeExecution(execution) || event.TurnID == "" ||
		execution.turnChangeCaptureGeneration != event.PromptGeneration {
		return
	}
	terminal := turnChangeTerminalForEvent(execution, event, isError, stopReason)
	execution.promptLifecycleMu.Unlock()
	m.scheduleTurnChangeCapture(execution, terminal, 0, turnChangeTerminalCaptureTimeout)
	execution.promptLifecycleMu.Lock()
}

func turnChangeTerminalForEvent(execution *AgentExecution, event *agentctl.AgentEvent, isError bool, stopReason string) TurnChangeTerminal {
	terminal := TurnChangeTerminal{
		TurnChangeAdmission: turnChangeAdmission(execution, event.PromptGeneration, event.TurnID),
		At:                  time.Now().UTC(),
		Outcome:             stopReason,
	}
	if isError {
		terminal.Outcome = kubernetesLaunchOutcomeError
	}
	execution.messageMu.Lock()
	terminal.FinalAssistantMessageID = execution.lastAssistantMessageIDByGeneration[event.PromptGeneration]
	execution.messageMu.Unlock()
	return terminal
}

func (m *Manager) retryTurnChangeCapture(execution *AgentExecution, terminal TurnChangeTerminal) {
	m.scheduleTurnChangeCapture(execution, terminal, turnChangeRetryInitialDelay, turnChangeTerminalCaptureTimeout)
}

func (m *Manager) scheduleTurnChangeCapture(execution *AgentExecution, terminal TurnChangeTerminal, firstDelay, firstTimeout time.Duration) {
	completed := 0
	if firstDelay > 0 {
		completed = 1
	}
	m.startTurnChangeRetry(func() {
		err := m.retryTurnChangeOperation(execution, terminal, completed, firstTimeout, m.turnChangeCaptureHandler.FinishTurnChanges)
		m.completeRetriedTurnChangeCapture(execution, terminal, err)
	})
}

func (m *Manager) completeRetriedTurnChangeCapture(execution *AgentExecution, terminal TurnChangeTerminal, captureErr error) {
	if captureErr != nil && !m.settleTurnChangeCapture(execution, terminal, captureErr) {
		return
	}
	finishRetriedTurnChangeCapture(execution, terminal)
	// A durably abandoned interval needs the same stored-summary notification
	// as a successful capture. Publication failures do not retain its fence.
	m.scheduleTurnChangeSummary(execution, terminal, 0)
}

func (m *Manager) scheduleTurnChangeSummary(execution *AgentExecution, terminal TurnChangeTerminal, completedAttempts int) {
	processor, ok := m.turnChangeCaptureHandler.(TurnChangeSummaryProcessor)
	if !ok {
		return
	}
	completed := completedAttempts
	_, canSettle := m.turnChangeCaptureHandler.(turnChangeAbandoner)
	m.startTurnChangeRetry(func() {
		delay := turnChangeSummaryRetryDelay(completed)
		for attempts := completed + 1; ; attempts++ {
			if !m.waitTurnChangeDelay(delay) {
				return
			}
			client, release := execution.AcquireAgentCtlClient()
			ctx, cancel := m.turnChangeAttemptContext(turnChangeSummaryTimeout)
			err := processor.ProcessTurnChanges(ctx, terminal, client)
			cancel()
			release()
			select {
			case <-m.stopCh:
				return
			default:
			}
			if err == nil {
				return
			}
			if reason := turnChangeSummaryStopReason(err); reason != "" && (!canSettle || permanentTurnChangeError(err)) {
				m.logTurnChangeSummaryStopped(execution, terminal, err, reason, attempts)
				if canSettle {
					m.settleTurnChangeSummary(execution, terminal, err)
				}
				return
			}
			if canSettle && attempts >= turnChangeMaximumAttempts {
				m.settleTurnChangeSummary(execution, terminal, err)
				return
			}
			m.logger.Warn("retrying turn-change summary processing",
				zap.String("execution_id", execution.ID),
				zap.Uint64("prompt_generation", terminal.PromptGeneration), zap.Error(err))
			if delay == 0 {
				delay = turnChangeRetryInitialDelay
			} else {
				delay = min(delay*2, turnChangeRetryMaximumDelay)
			}
		}
	})
}

func turnChangeSummaryRetryDelay(completedAttempts int) time.Duration {
	if completedAttempts <= 0 {
		return 0
	}
	delay := turnChangeRetryInitialDelay
	for attempts := 1; attempts < completedAttempts; attempts++ {
		delay = min(delay*2, turnChangeRetryMaximumDelay)
	}
	return delay
}

func turnChangeSummaryStopReason(err error) string {
	switch {
	case errors.Is(err, repoerrors.ErrTurnChangeSetNotFound):
		return "change_set_missing"
	case errors.Is(err, repoerrors.ErrTurnChangeRelationship):
		return "ownership_invalid"
	default:
		return ""
	}
}

func (m *Manager) logTurnChangeSummaryStopped(execution *AgentExecution, terminal TurnChangeTerminal, err error, reason string, attempts int) {
	m.logger.Warn("stopped turn-change summary processing",
		zap.String("execution_id", execution.ID),
		zap.Uint64("prompt_generation", terminal.PromptGeneration),
		zap.String("reason", reason), zap.Int("attempts", attempts), zap.Error(err))
}

func (m *Manager) turnChangeAttemptContext(timeout time.Duration) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	watchDone := make(chan struct{})
	go func() {
		select {
		case <-m.stopCh:
			cancel()
		case <-watchDone:
		}
	}()
	return ctx, func() {
		close(watchDone)
		cancel()
	}
}

func clearTurnChangeCaptureAnchor(execution *AgentExecution, generation uint64) {
	execution.messageMu.Lock()
	delete(execution.lastAssistantMessageIDByGeneration, generation)
	if len(execution.lastAssistantMessageIDByGeneration) == 0 {
		execution.lastAssistantMessageIDByGeneration = nil
	}
	execution.messageMu.Unlock()
}

func beginTurnChangeCaptureLocked(execution *AgentExecution, generation uint64) {
	if execution.turnChangeCaptureGeneration == generation {
		return
	}
	execution.turnChangeCaptureGeneration = generation
	execution.turnChangeCaptureDone = make(chan struct{})
}

func finishTurnChangeCaptureLocked(execution *AgentExecution, generation uint64) {
	if execution.turnChangeCaptureGeneration != generation {
		return
	}
	execution.turnChangeCaptureGeneration = 0
	if execution.turnChangeCaptureDone != nil {
		close(execution.turnChangeCaptureDone)
		execution.turnChangeCaptureDone = nil
	}
}

// preserveTurnChangesBeforeStop records the terminal interval before runtime
// cleanup. Explicit stops cancel the prompt; backend shutdown has already
// stopped its process. An existing completion capture is joined.
func (m *Manager) preserveTurnChangesBeforeStop(ctx context.Context, execution *AgentExecution, reason string) error {
	if m == nil || m.turnChangeCaptureHandler == nil || !eligibleTurnChangeExecution(execution) {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, turnChangeTerminalCaptureTimeout)
	defer cancel()
	if reason != StopReasonBackendShutdown {
		m.cancelTurnChangePromptBeforeStop(ctx, execution)
	}

	if err := execution.promptLifecycleMu.LockContext(ctx); err != nil {
		return err
	}
	generation := execution.promptGeneration
	turnID := execution.promptTurnIDs[generation]
	if generation == 0 || turnID == "" {
		execution.promptLifecycleMu.Unlock()
		return nil
	}
	if execution.turnChangeCaptureGeneration == generation {
		done := execution.turnChangeCaptureDone
		execution.promptLifecycleMu.Unlock()
		return m.waitForTurnChangeCaptureBeforeStop(ctx, execution, generation, done)
	}
	if execution.promptCompletionGeneration == generation {
		execution.promptLifecycleMu.Unlock()
		return nil
	}
	beginTurnChangeCaptureLocked(execution, generation)
	event := &agentctl.AgentEvent{PromptGeneration: generation, TurnID: turnID}
	terminal := turnChangeTerminalForEvent(execution, event, false, "stopped")
	done := execution.turnChangeCaptureDone
	execution.promptLifecycleMu.Unlock()
	return m.captureTurnChangesBeforeStop(ctx, execution, terminal, done)
}

func (m *Manager) captureTurnChangesBeforeStop(ctx context.Context, execution *AgentExecution, terminal TurnChangeTerminal, done <-chan struct{}) error {
	client, release := execution.AcquireAgentCtlClient()
	captureCtx, cancel := context.WithTimeout(ctx, turnChangeTerminalCompletionBudget)
	err := m.turnChangeCaptureHandler.FinishTurnChanges(captureCtx, terminal, client)
	cancel()
	release()
	if err != nil {
		m.retryTurnChangeCapture(execution, terminal)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if m.shuttingDown.Load() {
			return err
		}
		return m.waitForTurnChangeCaptureBeforeStop(ctx, execution, terminal.PromptGeneration, done)
	}
	if err := execution.promptLifecycleMu.LockContext(ctx); err != nil {
		m.retryTurnChangeCapture(execution, terminal)
		return err
	}
	clearTurnChangeCaptureAnchor(execution, terminal.PromptGeneration)
	finishTurnChangeCaptureLocked(execution, terminal.PromptGeneration)
	execution.promptLifecycleMu.Unlock()
	// The accepted checkpoint is the stop-safety boundary. Summary generation
	// is derived work and continues through the retry worker after teardown.
	m.scheduleTurnChangeSummary(execution, terminal, 0)
	return nil
}

func (m *Manager) cancelTurnChangePromptBeforeStop(ctx context.Context, execution *AgentExecution) {
	if execution.dispatchedPromptPending.Load() {
		client, release := execution.AcquireAgentCtlClient()
		defer release()
		if client != nil {
			cancelCtx, cancel := context.WithTimeout(ctx, turnChangeCancelRequestTimeout)
			err := client.Cancel(cancelCtx)
			cancel()
			if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
				m.logger.Debug("agent turn cancellation before checkpoint returned an error",
					zap.String("execution_id", execution.ID), zap.Error(err))
			}
		}
	}
}

func (m *Manager) waitForTurnChangeCaptureBeforeStop(ctx context.Context, execution *AgentExecution, generation uint64, done <-chan struct{}) error {
	if done == nil {
		return nil
	}
	waitCtx, cancel := context.WithTimeout(ctx, turnChangeTerminalCaptureTimeout)
	defer cancel()
	select {
	case <-done:
		return nil
	case <-waitCtx.Done():
		m.logger.Warn("timed out waiting for in-flight turn-change capture before executor stop",
			zap.String("execution_id", execution.ID), zap.Uint64("prompt_generation", generation), zap.Error(waitCtx.Err()))
		return waitCtx.Err()
	}
}

func eligibleTurnChangeExecution(execution *AgentExecution) bool {
	return execution != nil && execution.TaskID != "" && execution.SessionID != "" &&
		execution.TaskEnvironmentID != "" && execution.Owner.Kind != ExecutionOwnerRun
}

func turnChangeAdmission(execution *AgentExecution, generation uint64, turnID string) TurnChangeAdmission {
	checkouts := append([]TurnChangeCheckout(nil), execution.TurnChangeCheckouts...)
	return TurnChangeAdmission{
		TaskID: execution.TaskID, SessionID: execution.SessionID, TaskEnvironmentID: execution.TaskEnvironmentID,
		TurnID: turnID, ExecutionID: execution.ID, StartupAttemptID: execution.currentStartupAttemptID(),
		PromptGeneration: generation, ExecutionProfileID: execution.AgentProfileID, Checkouts: checkouts,
	}
}
