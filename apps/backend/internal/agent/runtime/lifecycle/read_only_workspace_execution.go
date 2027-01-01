package lifecycle

import (
	"context"
	"errors"
	"fmt"

	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/workspacesource"
)

type readOnlyWorkspaceExecutionResolver interface {
	ResolveReadOnlyWorkspaceExecution(
		ctx context.Context,
		sessionID string,
	) (*AgentExecution, bool, error)
}

type authorizedWorkspaceHistoryReadKey struct{}

// WithAuthorizedWorkspaceHistoryRead marks a shared Git history read that has
// already passed per-caller workspace.read admission.
func WithAuthorizedWorkspaceHistoryRead(ctx context.Context) context.Context {
	return context.WithValue(ctx, authorizedWorkspaceHistoryReadKey{}, true)
}

func isAuthorizedWorkspaceHistoryRead(ctx context.Context) bool {
	authorized, _ := ctx.Value(authorizedWorkspaceHistoryReadKey{}).(bool)
	return authorized
}

// WorkspaceExecutionLookup returns a session's execution, recovering it on demand.
type WorkspaceExecutionLookup interface {
	GetOrEnsureExecution(ctx context.Context, sessionID string) (*AgentExecution, error)
}

// ResolveExistingReadOnlyWorkspaceExecution returns only a live execution
// selected by the read-only resolver. A false handled result leaves any
// recovery decision to the caller, which must use its own admission context.
func ResolveExistingReadOnlyWorkspaceExecution(
	ctx context.Context,
	lookup WorkspaceExecutionLookup,
	sessionID string,
) (*AgentExecution, bool, error) {
	if lookup == nil {
		return nil, false, nil
	}
	resolver, ok := lookup.(readOnlyWorkspaceExecutionResolver)
	if !ok {
		return nil, false, nil
	}
	return resolveHandledReadOnlyWorkspaceExecution(ctx, resolver, sessionID)
}

// ResolveWorkspaceExecutionForRead resolves the execution that serves read-only
// workspace operations for sessionID. The read-only resolver decides when it
// can; otherwise the session's own execution is recovered.
func ResolveWorkspaceExecutionForRead(
	ctx context.Context,
	lookup WorkspaceExecutionLookup,
	sessionID string,
) (*AgentExecution, error) {
	if lookup == nil {
		return nil, fmt.Errorf("no agent running for session %s", sessionID)
	}
	execution, handled, err := ResolveExistingReadOnlyWorkspaceExecution(ctx, lookup, sessionID)
	if handled {
		return execution, err
	}
	return lookup.GetOrEnsureExecution(ctx, sessionID)
}

func resolveHandledReadOnlyWorkspaceExecution(
	ctx context.Context,
	resolver readOnlyWorkspaceExecutionResolver,
	sessionID string,
) (*AgentExecution, bool, error) {
	execution, handled, err := resolver.ResolveReadOnlyWorkspaceExecution(ctx, sessionID)
	if !handled {
		return nil, false, nil
	}
	if err != nil {
		return nil, true, err
	}
	if execution == nil {
		return nil, true, ErrSessionWorkspaceNotReady
	}
	return execution, true, nil
}

// ResolveReadOnlyWorkspaceExecution resolves an existing live execution for
// read-only workspace operations. The returned handled flag reports whether the
// resolver made the decision: when true, callers must use execution (or err)
// without falling back to GetOrEnsureExecution. When false, the caller may use
// the existing session-scoped recovery path for a non-terminal session.
func (m *Manager) ResolveReadOnlyWorkspaceExecution(
	ctx context.Context,
	sessionID string,
) (*AgentExecution, bool, error) {
	execution, handled, err := m.resolveLiveReadOnlyWorkspaceExecution(ctx, sessionID)
	if handled || err != nil || m == nil || sessionID == "" || !isAuthorizedWorkspaceHistoryRead(ctx) {
		return execution, handled, err
	}
	return m.retainedWorkspaceExecutionForHistory(ctx, sessionID)
}

// retainedWorkspaceExecutionForHistory returns an execution already registered
// for the session, including one whose agent has finished. It never starts compute.
func (m *Manager) retainedWorkspaceExecutionForHistory(
	ctx context.Context,
	sessionID string,
) (*AgentExecution, bool, error) {
	if _, exists := m.executionStore.GetBySessionID(sessionID); !exists {
		return nil, false, nil
	}
	ctx = agentruntime.WithPassiveSandboxAccess(ctx)
	value, err := m.doSerializedExecution(ctx, sessionID, func(sharedCtx context.Context) (interface{}, error) {
		return m.cachedWorkspaceExecution(sharedCtx, sessionID, "")
	})
	if err != nil {
		return nil, true, err
	}
	execution, _ := value.(*AgentExecution)
	return execution, execution != nil, nil
}

func (m *Manager) resolveLiveReadOnlyWorkspaceExecution(
	ctx context.Context,
	sessionID string,
) (*AgentExecution, bool, error) {
	if m == nil || sessionID == "" {
		return nil, false, nil
	}
	if err := m.checkReadOnlyWorkspaceAccess(ctx, sessionID); err != nil {
		return nil, true, err
	}
	if m.executorProfileReader == nil {
		return nil, false, nil
	}
	requested, handled, err := m.loadReadOnlyWorkspaceSession(ctx, sessionID)
	if handled || err != nil || requested == nil {
		return nil, handled, err
	}
	return m.resolveLiveWorkspaceForSession(ctx, requested)
}

func (m *Manager) checkReadOnlyWorkspaceAccess(ctx context.Context, sessionID string) error {
	if isAuthorizedWorkspaceHistoryRead(ctx) {
		return nil
	}
	if check := m.execAccessCheck(); check != nil {
		return check(ctx, sessionID)
	}
	return nil
}

func (m *Manager) resolveLiveWorkspaceForSession(
	ctx context.Context,
	requested *models.TaskSession,
) (*AgentExecution, bool, error) {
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
