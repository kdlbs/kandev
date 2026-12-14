package lifecycle

import (
	"context"
	"fmt"

	agentctl "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/agentctl"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types"
)

// GetOrEnsureEnvironmentShellExecution pins environment-scoped remote shells
// to the canonical session rather than an arbitrary member of a shared workspace.
func (m *Manager) GetOrEnsureEnvironmentShellExecution(ctx context.Context, environmentID string) (*AgentExecution, error) {
	if err := m.CheckEnvironmentExecAccess(ctx, environmentID); err != nil {
		return nil, err
	}
	info, err := m.terminalEnvironmentOwner(ctx, environmentID)
	if err != nil {
		return nil, err
	}
	if !m.ShouldUseContainerShell(ctx, info.SessionID) {
		return m.GetOrEnsureExecutionForEnvironment(ctx, environmentID)
	}
	execution, err := m.ensureWorkspaceExecutionForTaskEnvironmentSession(ctx, info.TaskID, info.SessionID, environmentID)
	if err != nil {
		return nil, err
	}
	if !matchesTerminalExecution(execution, info.TaskID, info.SessionID, environmentID) {
		return nil, fmt.Errorf("%w: terminal environment owner changed", ErrSessionWorkspaceNotReady)
	}
	return execution, nil
}

func (m *Manager) terminalEnvironmentOwner(ctx context.Context, environmentID string) (*WorkspaceInfo, error) {
	if m.workspaceInfoProvider == nil || environmentID == "" {
		return nil, ErrSessionWorkspaceNotReady
	}
	info, err := m.workspaceInfoProvider.GetWorkspaceInfoForEnvironment(ctx, environmentID)
	if err != nil {
		return nil, err
	}
	if info == nil || info.TaskID == "" || info.SessionID == "" || info.TaskEnvironmentID != environmentID {
		return nil, ErrSessionWorkspaceNotReady
	}
	return info, nil
}

// ExistingTerminalClient is a passive lookup. It never restores an
// execution or chooses another task's runtime when an owner has shut down.
func (m *Manager) ExistingTerminalClient(ctx context.Context, scope types.ShellTerminalScope) (string, func() (*agentctl.Client, func())) {
	if m == nil || m.executionStore == nil {
		return "", nil
	}
	taskID := scope.TaskID
	var sessionID string
	if taskID == "" {
		info, err := m.terminalEnvironmentOwner(ctx, scope.EnvironmentID)
		if err != nil {
			return "", nil
		}
		taskID, sessionID = info.TaskID, info.SessionID
	} else {
		session, err := m.terminalTaskSession(ctx, taskID, scope.EnvironmentID)
		if err != nil {
			return "", nil
		}
		sessionID = session.ID
	}
	execution, _ := m.executionStore.GetBySessionID(sessionID)
	if !matchesTerminalExecution(execution, taskID, sessionID, scope.EnvironmentID) ||
		!m.ShouldUseContainerShell(ctx, sessionID) {
		return "", nil
	}
	return execution.ID, execution.tryAcquireTerminalClient
}

func (e *AgentExecution) tryAcquireTerminalClient() (*agentctl.Client, func()) {
	if !e.agentctlLifecycleMu.TryRLock() {
		return nil, func() {}
	}
	return e.currentAgentCtlClient(), e.agentctlLifecycleMu.RUnlock
}

func matchesTerminalExecution(e *AgentExecution, taskID, sessionID, environmentID string) bool {
	return e != nil && e.TaskID == taskID && e.SessionID == sessionID && e.TaskEnvironmentID == environmentID
}
