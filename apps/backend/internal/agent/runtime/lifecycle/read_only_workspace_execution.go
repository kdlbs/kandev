package lifecycle

import (
	"context"
	"errors"
	"fmt"

	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/workspacesource"
)

// ResolveReadOnlyWorkspaceExecution resolves an existing live execution for
// read-only workspace operations. The returned handled flag reports whether the
// resolver made the decision: when true, callers must use execution (or err)
// without falling back to GetOrEnsureExecution. When false, the caller may use
// the existing session-scoped recovery path for a non-terminal session.
func (m *Manager) ResolveReadOnlyWorkspaceExecution(
	ctx context.Context,
	sessionID string,
) (*AgentExecution, bool, error) {
	if m == nil || sessionID == "" {
		return nil, false, nil
	}
	if check := m.execAccessCheck(); check != nil {
		if err := check(ctx, sessionID); err != nil {
			return nil, true, err
		}
	}
	if m.executorProfileReader == nil {
		return nil, false, nil
	}
	requested, handled, err := m.loadReadOnlyWorkspaceSession(ctx, sessionID)
	if handled || err != nil || requested == nil {
		return nil, handled, err
	}
	if requested.TaskEnvironmentID == "" {
		return failedSessionWorkspaceResult(requested)
	}
	sourceRepo, ok := m.executorProfileReader.(workspacesource.Repository)
	if !ok {
		return failedSessionWorkspaceResult(requested)
	}
	if err := m.checkReadOnlyWorkspaceCleanup(ctx, requested); err != nil {
		return nil, true, err
	}
	sources, ok := workspacesource.Resolve(ctx, sourceRepo, requested, m.logger)
	if !ok {
		return failedSessionWorkspaceResult(requested)
	}
	if execution := m.findLiveWorkspaceExecution(sources); execution != nil {
		if err := m.checkPassiveSpriteExecution(agentruntime.WithPassiveSandboxAccess(ctx), execution); err != nil {
			return nil, true, err
		}
		return execution, true, nil
	}
	if requested.State == models.TaskSessionStateFailed {
		// The failed session itself is terminal, but a sibling may attach to
		// the shared task environment later; keep read retries possible.
		return nil, true, fmt.Errorf("%w: no live workspace execution is available", ErrSessionWorkspaceNotReady)
	}
	return nil, false, nil
}

func (m *Manager) loadReadOnlyWorkspaceSession(
	ctx context.Context,
	sessionID string,
) (*models.TaskSession, bool, error) {
	requested, err := m.executorProfileReader.GetTaskSession(ctx, sessionID)
	if errors.Is(err, models.ErrTaskSessionNotFound) {
		return nil, true, models.ErrTaskSessionNotFound
	}
	if err != nil {
		return nil, false, nil
	}
	return requested, false, nil
}

func failedSessionWorkspaceResult(requested *models.TaskSession) (*AgentExecution, bool, error) {
	if requested.State == models.TaskSessionStateFailed {
		return nil, true, ErrSessionTerminal
	}
	return nil, false, nil
}

func (m *Manager) checkReadOnlyWorkspaceCleanup(
	ctx context.Context,
	requested *models.TaskSession,
) error {
	if requested.TaskID == "" {
		return nil
	}
	err := m.ensureWorkspaceCleanupInactive(ctx, requested.TaskID, &workspaceAdmissionSnapshot{
		session: requested,
	})
	if errors.Is(err, ErrTaskCleanupActive) {
		return fmt.Errorf("%w: %w", ErrSessionWorkspaceNotReady, err)
	}
	return err
}

func (m *Manager) findLiveWorkspaceExecution(sources *workspacesource.Sources) *AgentExecution {
	for _, sourceSessionID := range sources.SessionIDs {
		execution, exists := m.executionStore.GetBySessionID(sourceSessionID)
		if !exists || execution == nil {
			continue
		}
		if !sources.MatchesExecution(execution.TaskEnvironmentID, execution.WorkspacePath) {
			continue
		}
		if !m.workspaceExecutionStatusReusable(execution) {
			continue
		}
		client, releaseClient := execution.AcquireAgentCtlClient()
		releaseClient()
		if client == nil {
			continue
		}
		return execution
	}
	return nil
}
