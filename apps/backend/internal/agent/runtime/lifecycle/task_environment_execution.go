package lifecycle

import (
	"context"
	"fmt"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

type taskTerminalSessionReader interface {
	ListTaskSessions(context.Context, string) ([]*models.TaskSession, error)
}

// GetOrEnsureExecutionForTaskEnvironment preserves task ownership when an
// ordinary terminal uses a shared environment owned by another task.
func (m *Manager) GetOrEnsureExecutionForTaskEnvironment(ctx context.Context, taskID, environmentID string) (*AgentExecution, error) {
	if taskID == "" || environmentID == "" {
		return nil, fmt.Errorf("task and task environment are required")
	}
	if err := m.CheckTaskEnvironmentAccess(ctx, taskID, environmentID); err != nil {
		return nil, err
	}
	if err := m.CheckEnvironmentExecAccess(ctx, environmentID); err != nil {
		return nil, err
	}
	session, err := m.terminalTaskSession(ctx, taskID, environmentID)
	if err != nil {
		return nil, err
	}
	// A sibling task's execution may already serve this shared environment.
	// Do not borrow it: restore or create the owner session's own execution.
	execution, err := m.ensureWorkspaceExecutionForTaskEnvironmentSession(ctx, taskID, session.ID, environmentID)
	if err != nil {
		return nil, err
	}
	if execution == nil || execution.TaskID != taskID || execution.SessionID != session.ID || execution.TaskEnvironmentID != environmentID {
		return nil, fmt.Errorf("%w: terminal execution owner changed", ErrSessionWorkspaceNotReady)
	}
	current, err := m.terminalTaskSession(ctx, taskID, environmentID)
	if err != nil {
		return nil, err
	}
	if current.ID != session.ID {
		return nil, fmt.Errorf("%w: terminal task session changed", ErrSessionWorkspaceNotReady)
	}
	return execution, nil
}

func (m *Manager) terminalTaskSession(ctx context.Context, taskID, environmentID string) (*models.TaskSession, error) {
	reader, ok := m.workspaceInfoProvider.(taskTerminalSessionReader)
	if !ok || m.executorProfileReader == nil {
		return nil, fmt.Errorf("%w: terminal task owner unavailable", ErrSessionWorkspaceNotReady)
	}
	sessions, err := reader.ListTaskSessions(ctx, taskID)
	if err != nil {
		return nil, err
	}
	environment, err := m.executorProfileReader.GetTaskEnvironment(ctx, environmentID)
	if err != nil {
		return nil, err
	}
	if environment == nil || environment.ID != environmentID || environment.IsRetired() {
		return nil, fmt.Errorf("%w: terminal task environment unavailable", ErrSessionWorkspaceNotReady)
	}
	if session := matchingTerminalTaskSession(sessions, taskID, environment.ID); session != nil {
		return session, nil
	}
	if primary := matchingTerminalTaskSession(sessions, taskID, ""); primary != nil && primary.IsPrimary {
		if err := m.validateLegacyTerminalSessionEnvironment(ctx, primary, environment); err != nil {
			return nil, err
		}
		return primary, nil
	}
	return nil, fmt.Errorf("%w: terminal task session binding changed", ErrSessionWorkspaceNotReady)
}

func matchingTerminalTaskSession(
	sessions []*models.TaskSession,
	taskID, environmentID string,
) *models.TaskSession {
	var firstMatch *models.TaskSession
	for _, session := range sessions {
		if session == nil || session.ID == "" || session.TaskID != taskID || session.TaskEnvironmentID != environmentID {
			continue
		}
		if session.IsPrimary {
			return session
		}
		if firstMatch == nil {
			firstMatch = session
		}
	}
	return firstMatch
}

func (m *Manager) validateLegacyTerminalSessionEnvironment(ctx context.Context, session *models.TaskSession, environment *models.TaskEnvironment) error {
	if environment.TaskID != session.TaskID {
		return fmt.Errorf("%w: terminal task environment binding changed", ErrSessionWorkspaceNotReady)
	}
	// Legacy unbound sessions may use only their own canonical environment,
	// positively resolved by the existing workspace provider.
	info, err := m.workspaceInfoProvider.GetWorkspaceInfoForSession(ctx, session.TaskID, session.ID)
	if err != nil {
		return err
	}
	if info == nil || info.TaskID != session.TaskID || info.SessionID != session.ID || info.TaskEnvironmentID != environment.ID {
		return fmt.Errorf("%w: terminal legacy workspace binding unavailable", ErrSessionWorkspaceNotReady)
	}
	return nil
}
