package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/kandev/kandev/internal/agent/agents"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

var (
	// ErrCopilotAsyncInterruptUnconfirmed means an agent-started Copilot turn
	// was interrupted, but the provider process exit could not be proven.
	ErrCopilotAsyncInterruptUnconfirmed = errors.New("Copilot agent process exit is unconfirmed")

	copilotAsyncInterruptStopTimeout = 15 * time.Second
	copilotAsyncInterruptExitTimeout = 15 * time.Second
	copilotAsyncInterruptExitPoll    = 50 * time.Millisecond
)

func (m *Manager) retireCopilotAsyncAgentStartedWork(
	ctx context.Context,
	execution *AgentExecution,
	snapshot cancelPromptSnapshot,
	client *agentctl.Client,
) error {
	// cancelAgentExecution holds remoteInstanceLifecycleMu until the stop,
	// exit confirmation and retirement are complete.
	deadline := time.Now().Add(cancelWaitTimeout)
	locked, err := lockPromptUntil(ctx, &execution.promptMu, deadline)
	if err != nil {
		return err
	}
	if !locked {
		return ErrPromptActivityNotOwned
	}
	defer execution.promptMu.Unlock()

	if err := m.validateCopilotAsyncInterruptOwner(execution, snapshot); err != nil {
		return err
	}

	client.CloseUpdatesStream()
	stopCtx, cancelStop := context.WithTimeout(ctx, copilotAsyncInterruptStopTimeout)
	err = client.StopAgentProcess(stopCtx)
	cancelStop()
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return fmt.Errorf("%w: %v", ErrCopilotAsyncInterruptUnconfirmed, ctxErr)
		}
		return fmt.Errorf("%w: StopAgentProcess: %v", ErrCopilotAsyncInterruptUnconfirmed, err)
	}
	if err := m.confirmCopilotAsyncAgentExit(ctx, client); err != nil {
		return err
	}
	if err := m.validateCopilotAsyncInterruptOwner(execution, snapshot); err != nil {
		return err
	}

	execution.beginStartupAttempt()
	execution.promptFinishedMu.Lock()
	execution.promptFinished = nil
	execution.promptFinishedMu.Unlock()
	select {
	case <-execution.promptDoneCh:
	default:
	}
	execution.dispatchedPromptPending.Store(false)

	err = m.executionStore.WithLock(execution.ID, func(current *AgentExecution) {
		current.Status = v1.AgentStatusReady
		current.promptGeneration = 0
		current.initialPromptReservation = 0
		current.initialPromptPending = false
		current.promptCompletionGeneration = 0
		current.dispatchedPromptGeneration = 0
		current.promptTurnID = ""
		current.promptTurnIDs = nil
	})
	if err != nil {
		return err
	}
	execution.copilotAsyncInterruptRetired.Store(true)
	return nil
}

func (m *Manager) validateCopilotAsyncInterruptOwner(
	execution *AgentExecution,
	snapshot cancelPromptSnapshot,
) error {
	current, exists := m.executionStore.Get(execution.ID)
	if !exists || current != execution {
		return ErrPromptActivityNotOwned
	}
	if execution.Status != v1.AgentStatusRunning {
		return ErrPromptActivityNotOwned
	}
	if execution.startupAttemptSnapshot() != snapshot.startupGeneration {
		return ErrPromptActivityNotOwned
	}
	if snapshot.startupAttemptID != "" &&
		execution.currentStartupAttemptID() != snapshot.startupAttemptID {
		return ErrPromptActivityNotOwned
	}
	prompt, exists := m.executionStore.promptLifecycleSnapshot(execution.ID)
	if snapshot.prompt.generation != 0 {
		if !exists || prompt.execution != execution || prompt.generation != snapshot.prompt.generation {
			return ErrPromptActivityNotOwned
		}
	} else if exists && prompt.execution == execution && prompt.generation != 0 {
		return ErrPromptActivityNotOwned
	}
	if exists && prompt.execution == execution && prompt.generation != 0 {
		if !snapshot.agentStarted ||
			prompt.completedGeneration != prompt.generation {
			return ErrPromptActivityNotOwned
		}
	}
	if execution.dispatchedPromptPending.Load() {
		return ErrPromptActivityNotOwned
	}
	return nil
}

func (m *Manager) confirmCopilotAsyncAgentExit(ctx context.Context, client *agentctl.Client) error {
	deadline := time.Now().Add(copilotAsyncInterruptExitTimeout)
	var lastStatus string
	var lastErr error
	for {
		statusCtx, cancelStatus := context.WithTimeout(ctx, 5*time.Second)
		status, err := client.GetStatus(statusCtx)
		cancelStatus()
		lastErr = err
		if err == nil && status != nil {
			lastStatus = status.AgentStatus
			if status.AgentStatus == "stopped" {
				return nil
			}
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return fmt.Errorf("%w: %v", ErrCopilotAsyncInterruptUnconfirmed, ctxErr)
		}
		if time.Now().After(deadline) {
			if lastErr != nil {
				return fmt.Errorf("%w: status: %v", ErrCopilotAsyncInterruptUnconfirmed, lastErr)
			}
			if lastStatus == "" {
				lastStatus = "unknown"
			}
			return fmt.Errorf("%w: status=%s", ErrCopilotAsyncInterruptUnconfirmed, lastStatus)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("%w: %v", ErrCopilotAsyncInterruptUnconfirmed, ctx.Err())
		case <-time.After(copilotAsyncInterruptExitPoll):
		}
	}
}

func (m *Manager) ensureCopilotAsyncInterruptResumed(ctx context.Context, execution *AgentExecution) error {
	if execution == nil ||
		execution.AgentID != agents.CopilotACPAgentID ||
		!execution.copilotAsyncInterruptRetired.Load() {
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
	if !exists || current != execution || !execution.copilotAsyncInterruptRetired.Load() {
		return ErrPromptActivityNotOwned
	}
	nativeID := execution.ACPSessionID()
	if nativeID == "" || !execution.isSessionInitialized() {
		return fmt.Errorf("Copilot interrupted conversation has no native session identity")
	}
	replacementTurnID := execution.promptTurnIDSnapshot()

	err = m.restartAgentProcess(ctx, execution.ID, nil, true)
	if err != nil {
		_ = m.executionStore.WithLock(execution.ID, func(current *AgentExecution) {
			current.Status = v1.AgentStatusReady
			current.ErrorMessage = err.Error()
		})
		return fmt.Errorf("failed to resume interrupted Copilot conversation: %w", err)
	}
	execution.setPromptTurnID(replacementTurnID)
	execution.copilotAsyncInterruptRetired.Store(false)
	return nil
}

// EnsureCopilotAsyncInterruptResumed restores a retained Copilot execution
// before any orchestrator cold-resume branch can reap or replace the workspace.
// It is an optional lifecycle capability; legacy agent managers remain unchanged.
func (m *Manager) EnsureCopilotAsyncInterruptResumed(ctx context.Context, sessionID string) error {
	execution, exists := m.GetExecutionBySessionID(sessionID)
	if !exists || execution == nil {
		return nil
	}
	return m.ensureCopilotAsyncInterruptResumed(ctx, execution)
}

func (m *Manager) resumeACPSessionAfterCopilotInterrupt(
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
			return fmt.Errorf("timeout waiting for interrupted Copilot updates stream")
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
		return fmt.Errorf("native Copilot session resume failed: %w", err)
	}
	if result == nil || result.SessionID == "" || result.SessionID != nativeSessionID {
		return fmt.Errorf("native Copilot session resume changed conversation identity")
	}
	err = m.executionStore.WithLock(execution.ID, func(current *AgentExecution) {
		current.setACPSessionID(nativeSessionID)
		current.setSessionInitialized(true)
	})
	return err
}
