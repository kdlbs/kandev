package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/agents"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/events"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

var (
	// ErrAgentStartedInterruptUnconfirmed means an agent-started turn was
	// interrupted, but the provider process exit could not be proven.
	ErrAgentStartedInterruptUnconfirmed = errors.New("agent process exit is unconfirmed")

	agentStartedInterruptStopTimeout = 15 * time.Second
	agentStartedInterruptExitTimeout = 15 * time.Second
	agentStartedInterruptExitPoll    = 50 * time.Millisecond
	agentStartedInterruptDrainWait   = 2 * time.Second
)

func (m *Manager) cancelAgentStartedTurn(
	ctx context.Context,
	execution *AgentExecution,
	snapshot cancelPromptSnapshot,
	client *agentctl.Client,
) error {
	deadline := time.Now().Add(cancelWaitTimeout)
	locked, err := lockPromptUntil(ctx, &execution.promptMu, deadline)
	if err != nil {
		return err
	}
	if !locked {
		return ErrPromptActivityNotOwned
	}
	defer execution.promptMu.Unlock()

	if m.agentStartedTurnEndConfirmed(execution, snapshot) {
		return nil
	}
	if err := m.validateAgentStartedTurnOwner(execution, snapshot); err != nil {
		return err
	}

	m.logger.Info("cancelling agent-started turn",
		zap.String("execution_id", execution.ID),
		zap.String("task_id", execution.TaskID),
		zap.String("session_id", execution.SessionID))
	cancelEvidence, cancelErr := client.CancelWithEvidence(ctx)
	if cancelErr != nil &&
		!errors.Is(cancelErr, agentctl.ErrTurnCancelNotAcknowledged) &&
		!errors.Is(cancelErr, agentctl.ErrAgentStreamNotConnected) {
		m.logger.Warn("agent-started turn cancellation request failed; retiring its process",
			zap.String("execution_id", execution.ID),
			zap.Error(cancelErr))
	}
	if cancelEvidence.NativeInterruptionConfirmed {
		if err := m.confirmNativeAgentStartedInterrupt(ctx, execution, snapshot); err != nil {
			return err
		}
		return nil
	}
	if errors.Is(cancelErr, agentctl.ErrAgentStreamNotConnected) {
		return m.retireAgentStartedWork(ctx, execution, snapshot, client, cancelErr)
	}
	if !cancelEvidence.ProviderTurnEndEvidenceSupported {
		return m.retireAgentStartedWork(ctx, execution, snapshot, client, cancelErr)
	}
	ended, waitErr := m.waitForAgentStartedTurnEnd(ctx, execution, snapshot, deadline)
	if ended {
		return nil
	}
	if waitErr != nil {
		return errors.Join(fmt.Errorf("%w: %v", ErrAgentStartedInterruptUnconfirmed, waitErr), cancelErr)
	}
	return m.retireAgentStartedWork(ctx, execution, snapshot, client, cancelErr)
}

func (m *Manager) confirmNativeAgentStartedInterrupt(
	ctx context.Context,
	execution *AgentExecution,
	snapshot cancelPromptSnapshot,
) error {
	if m.agentStartedTurnEndConfirmed(execution, snapshot) {
		return nil
	}
	if err := m.validateAgentStartedRetirementOwner(execution, snapshot); err != nil {
		return err
	}
	return m.markReadyEventWithStartupGeneration(
		context.WithoutCancel(ctx),
		execution.ID,
		events.AgentReady,
		true,
		snapshot.startupGeneration,
		nil,
		nil,
	)
}

func (m *Manager) waitForAgentStartedTurnEnd(
	ctx context.Context,
	execution *AgentExecution,
	snapshot cancelPromptSnapshot,
	deadline time.Time,
) (bool, error) {
	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()
	ticker := time.NewTicker(dispatchCancelLockPollInterval)
	defer ticker.Stop()
	for {
		select {
		case signal := <-execution.promptDoneCh:
			if signal.PromptGeneration == 0 &&
				signal.StartupGeneration == snapshot.startupGeneration &&
				m.agentStartedTurnEndConfirmed(execution, snapshot) {
				return true, nil
			}
		case <-ctx.Done():
			return false, ctx.Err()
		case <-timer.C:
			return m.agentStartedTurnEndConfirmed(execution, snapshot), nil
		case <-ticker.C:
			if m.agentStartedTurnEndConfirmed(execution, snapshot) {
				return true, nil
			}
		}
	}
}

func (m *Manager) agentStartedTurnEndConfirmed(
	execution *AgentExecution,
	snapshot cancelPromptSnapshot,
) bool {
	return m.agentStartedTurnEndStillOwned(execution, snapshot)
}

func (m *Manager) agentStartedTurnEndStillOwned(
	execution *AgentExecution,
	snapshot cancelPromptSnapshot,
) bool {
	prompt, exists := m.executionStore.promptLifecycleSnapshot(execution.ID)
	return exists &&
		prompt.execution == execution &&
		prompt.generation == snapshot.prompt.generation &&
		prompt.status == v1.AgentStatusReady &&
		!execution.dispatchedPromptPending.Load() &&
		execution.providerTurnEndSequence.Load() > snapshot.providerTurnEndSequence &&
		execution.startupAttemptSnapshot() == snapshot.startupGeneration &&
		(snapshot.startupAttemptID == "" || execution.currentStartupAttemptID() == snapshot.startupAttemptID)
}

func (m *Manager) retireAgentStartedWork(
	ctx context.Context,
	execution *AgentExecution,
	snapshot cancelPromptSnapshot,
	client *agentctl.Client,
	cancelErr error,
) error {
	if m.agentStartedTurnEndConfirmed(execution, snapshot) {
		return nil
	}
	if err := m.validateAgentStartedTurnOwner(execution, snapshot); err != nil {
		return err
	}

	stopCtx, cancelStop := context.WithTimeout(ctx, agentStartedInterruptStopTimeout)
	err := client.StopAgentProcess(stopCtx)
	cancelStop()
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return errors.Join(fmt.Errorf("%w: %v", ErrAgentStartedInterruptUnconfirmed, ctxErr), cancelErr)
		}
		return errors.Join(
			fmt.Errorf("%w: StopAgentProcess: %v", ErrAgentStartedInterruptUnconfirmed, err),
			cancelErr,
		)
	}
	if err := m.confirmAgentStartedProcessExit(ctx, client); err != nil {
		return errors.Join(err, cancelErr)
	}
	if err := m.validateAgentStartedRetirementOwner(execution, snapshot); err != nil {
		return err
	}

	client.CloseUpdatesStream()
	drainCtx, cancelDrain := context.WithTimeout(ctx, agentStartedInterruptDrainWait)
	drained := execution.retireStartupAttempt(drainCtx)
	cancelDrain()
	if !drained {
		m.logger.Warn("retired agent process with callbacks still in flight",
			zap.String("execution_id", execution.ID))
	}
	execution.promptFinishedMu.Lock()
	execution.promptFinished = nil
	execution.promptFinishedMu.Unlock()
	select {
	case <-execution.promptDoneCh:
	default:
	}
	execution.dispatchedPromptPending.Store(false)

	// Keep completed generations distinct from the next prompt on this execution.
	err = m.executionStore.WithPromptLifecycleLock(execution.ID, func(current *AgentExecution) {
		if current != execution || current.promptGeneration != snapshot.prompt.generation {
			return
		}
		current.Status = v1.AgentStatusReady
		current.initialPromptReservation = 0
		current.initialPromptPending = false
		current.dispatchedPromptGeneration = 0
		current.promptTurnID = ""
		current.agentStartedTurnRetired.Store(true)
	})
	if err != nil {
		return err
	}
	if !execution.agentStartedTurnRetired.Load() {
		return ErrPromptActivityNotOwned
	}
	return nil
}

func (m *Manager) validateAgentStartedTurnOwner(
	execution *AgentExecution,
	snapshot cancelPromptSnapshot,
) error {
	prompt, exists := m.executionStore.promptLifecycleSnapshot(execution.ID)
	if !exists || prompt.execution != execution {
		return ErrPromptActivityNotOwned
	}
	if execution.startupAttemptSnapshot() != snapshot.startupGeneration {
		return ErrPromptActivityNotOwned
	}
	if snapshot.startupAttemptID != "" &&
		execution.currentStartupAttemptID() != snapshot.startupAttemptID {
		return ErrPromptActivityNotOwned
	}
	if !snapshot.agentStarted || prompt.generation != snapshot.prompt.generation ||
		prompt.completedGeneration != prompt.generation || execution.dispatchedPromptPending.Load() {
		return ErrPromptActivityNotOwned
	}
	if prompt.status != v1.AgentStatusRunning && prompt.status != v1.AgentStatusReady {
		return ErrPromptActivityNotOwned
	}
	return nil
}

func (m *Manager) validateAgentStartedRetirementOwner(
	execution *AgentExecution,
	snapshot cancelPromptSnapshot,
) error {
	prompt, exists := m.executionStore.promptLifecycleSnapshot(execution.ID)
	if !exists || prompt.execution != execution || prompt.generation != snapshot.prompt.generation ||
		execution.dispatchedPromptPending.Load() {
		return ErrPromptActivityNotOwned
	}
	if execution.startupAttemptSnapshot() != snapshot.startupGeneration {
		return ErrPromptActivityNotOwned
	}
	if snapshot.startupAttemptID != "" &&
		execution.currentStartupAttemptID() != snapshot.startupAttemptID {
		return ErrPromptActivityNotOwned
	}
	return nil
}

func (m *Manager) confirmAgentStartedProcessExit(ctx context.Context, client *agentctl.Client) error {
	deadline := time.Now().Add(agentStartedInterruptExitTimeout)
	var lastStatus string
	var lastErr error
	for {
		statusCtx, cancelStatus := context.WithTimeout(ctx, 5*time.Second)
		status, err := client.GetStatus(statusCtx)
		cancelStatus()
		lastErr = err
		if err == nil && status != nil {
			lastStatus = status.AgentStatus
			if status.AgentStatus == agentProcessStatusStopped {
				return nil
			}
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return fmt.Errorf("%w: %v", ErrAgentStartedInterruptUnconfirmed, ctxErr)
		}
		if time.Now().After(deadline) {
			if lastErr != nil {
				return fmt.Errorf("%w: status: %v", ErrAgentStartedInterruptUnconfirmed, lastErr)
			}
			if lastStatus == "" {
				lastStatus = "unknown"
			}
			return fmt.Errorf("%w: status=%s", ErrAgentStartedInterruptUnconfirmed, lastStatus)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("%w: %v", ErrAgentStartedInterruptUnconfirmed, ctx.Err())
		case <-time.After(agentStartedInterruptExitPoll):
		}
	}
}

func (m *Manager) ensureAgentStartedTurnResumed(ctx context.Context, execution *AgentExecution) error {
	if execution == nil || !execution.agentStartedTurnRetired.Load() {
		return nil
	}
	if err := execution.remoteInstanceLifecycleMu.LockContext(ctx); err != nil {
		return err
	}
	defer execution.remoteInstanceLifecycleMu.Unlock()

	deadline := time.Now().Add(cancelWaitTimeout)
	locked, err := lockPromptUntil(ctx, &execution.promptMu, deadline)
	if err != nil {
		return err
	}
	if !locked {
		return ErrPromptActivityNotOwned
	}
	defer execution.promptMu.Unlock()

	current, exists := m.executionStore.Get(execution.ID)
	if !exists || current != execution || !execution.agentStartedTurnRetired.Load() {
		return ErrPromptActivityNotOwned
	}
	err = m.restartAgentProcess(ctx, execution.ID, nil, true)
	if err != nil {
		_ = m.executionStore.WithLock(execution.ID, func(current *AgentExecution) {
			current.Status = v1.AgentStatusReady
			current.ErrorMessage = err.Error()
		})
		return fmt.Errorf("failed to restore interrupted agent conversation: %w", err)
	}
	execution.wakeupHoldMu.Lock()
	clearWakeupHoldRetirementLocked(execution)
	execution.agentStartedTurnRetired.Store(false)
	execution.wakeupHoldMu.Unlock()
	return nil
}

// EnsureAgentStartedTurnResumed restores a retired execution before an
// orchestrator cold-resume branch can reap or replace the workspace.
// It is an optional lifecycle capability; legacy agent managers remain unchanged.
func (m *Manager) EnsureAgentStartedTurnResumed(ctx context.Context, sessionID string) error {
	execution, exists := m.GetExecutionBySessionID(sessionID)
	if !exists || execution == nil {
		return nil
	}
	return m.ensureAgentStartedTurnResumed(ctx, execution)
}

func (m *Manager) resumeACPSessionAfterAgentStartedInterrupt(
	ctx context.Context,
	execution *AgentExecution,
	agentConfig agents.Agent,
	mcpServers []agentctltypes.McpServer,
	nativeSessionID string,
) error {
	if m.streamManager != nil {
		updatesReady := make(chan struct{})
		m.streamManager.ConnectAll(execution, updatesReady)
		select {
		case <-updatesReady:
		case <-time.After(10 * time.Second):
			return fmt.Errorf("timeout waiting for interrupted agent updates stream")
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	client, releaseClient := execution.AcquireAgentCtlClient()
	if client == nil {
		return fmt.Errorf("execution %q has no agentctl client", execution.ID)
	}
	result, err := m.sessionManager.InitializeSessionWithDirectories(
		ctx,
		execution,
		client,
		agentConfig,
		nativeSessionID,
		execution.WorkspacePath,
		mcpServers,
		execution.ProjectWritableRoots,
	)
	releaseClient()
	if err != nil {
		return fmt.Errorf("native agent session resume failed: %w", err)
	}
	if result == nil || result.SessionID == "" || result.SessionID != nativeSessionID {
		return fmt.Errorf("native agent session resume changed conversation identity")
	}
	err = m.executionStore.WithLock(execution.ID, func(current *AgentExecution) {
		current.setACPSessionID(nativeSessionID)
		current.setSessionInitialized(true)
	})
	return err
}
