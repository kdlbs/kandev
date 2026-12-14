package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
)

func stripCopilotAppGrantSelector(env map[string]string) {
	for key := range env {
		if strings.EqualFold(strings.TrimSpace(key), CopilotAppGrantEnvKey) {
			delete(env, key)
		}
	}
}

func hasExplicitCopilotToken(env map[string]string) bool {
	for key, value := range env {
		if strings.EqualFold(strings.TrimSpace(key), copilotTokenEnvKey) &&
			strings.TrimSpace(value) != "" {
			return true
		}
	}
	return false
}

// resolveCopilotAppGrantToken resolves the selected grant with the exact
// authenticated actor captured at launch admission. Background launches with
// no delegated actor fail closed.
func (m *Manager) resolveCopilotAppGrantToken(
	ctx context.Context,
	execution *AgentExecution,
) (string, int64, error) {
	if execution == nil || strings.TrimSpace(execution.CopilotAppGrantID) == "" {
		return "", 0, nil
	}
	if m.copilotAppGrants == nil {
		return "", 0, errors.New("copilot App grant resolver is not configured")
	}
	actor := strings.TrimSpace(execution.LaunchActorUserID)
	if actor == "" {
		return "", 0, errors.New("copilot App grant requires an authenticated launch actor")
	}
	ctx = authn.WithIdentity(ctx, authn.Identity{
		UserID: actor, Synthetic: execution.LaunchActorSynthetic,
	})
	token, err := m.copilotAppGrants.ResolveCopilotAppGrant(ctx, CopilotAppGrantRequest{
		ActorUserID: actor,
		WorkspaceID: execution.WorkspaceID,
		TaskID:      execution.TaskID,
		SessionID:   execution.SessionID,
		ExecutionID: execution.ID,
		GrantID:     execution.CopilotAppGrantID,
	})
	if err != nil {
		return "", 0, fmt.Errorf("resolve Copilot App grant: %w", err)
	}
	if strings.TrimSpace(token.AccessToken) == "" || token.Revision <= 0 {
		return "", 0, errors.New("copilot App grant resolved an empty access token or revision")
	}
	return token.AccessToken, token.Revision, nil
}

func (e *AgentExecution) setCopilotGrantRevision(revision int64) {
	if e == nil {
		return
	}
	e.copilotGrantMu.Lock()
	e.copilotAppGrantRevision = revision
	e.copilotGrantMu.Unlock()
}

func (e *AgentExecution) copilotGrantBinding() (string, int64, string, bool) {
	if e == nil {
		return "", 0, "", false
	}
	e.copilotGrantMu.Lock()
	defer e.copilotGrantMu.Unlock()
	return e.CopilotAppGrantID, e.copilotAppGrantRevision, e.LaunchActorUserID, e.LaunchActorSynthetic
}

// RejectCopilotAppGrant records an authoritative provider rejection for the
// exact grant revision this execution launched with.
func (m *Manager) RejectCopilotAppGrant(ctx context.Context, executionID string) error {
	if m == nil || m.executionStore == nil {
		return nil
	}
	execution, ok := m.executionStore.Get(executionID)
	if !ok || execution == nil {
		return nil
	}
	grantID, revision, actor, synthetic := execution.copilotGrantBinding()
	if grantID == "" || revision <= 0 || actor == "" {
		return nil
	}
	rejector, ok := m.copilotAppGrants.(CopilotAppGrantRejector)
	if !ok {
		return nil
	}
	rejectCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	rejectCtx = authn.WithIdentity(rejectCtx, authn.Identity{UserID: actor, Synthetic: synthetic})
	return rejector.RejectCopilotAppGrant(rejectCtx, CopilotAppGrantRequest{
		ActorUserID:      actor,
		WorkspaceID:      execution.WorkspaceID,
		TaskID:           execution.TaskID,
		SessionID:        execution.SessionID,
		ExecutionID:      execution.ID,
		GrantID:          grantID,
		RejectedRevision: revision,
	})
}

// HasCopilotAppGrant reports whether the execution was launched with a
// managed Copilot App grant binding.
func (m *Manager) HasCopilotAppGrant(executionID string) bool {
	if m == nil || m.executionStore == nil {
		return false
	}
	execution, ok := m.executionStore.Get(executionID)
	if !ok || execution == nil {
		return false
	}
	grantID, revision, _, _ := execution.copilotGrantBinding()
	return grantID != "" && revision > 0
}

// copilotGrantLaunchCurrent verifies the exact admitted launch after a slow
// grant refresh. A superseded attempt must not deliver its token.
func (m *Manager) copilotGrantLaunchCurrent(execution *AgentExecution, startupGeneration uint64) bool {
	if execution == nil || execution.CopilotAppGrantID == "" {
		return true
	}
	if m.executionStore == nil {
		return false
	}
	current, ok := m.executionStore.Get(execution.ID)
	return ok && current == execution && execution.startupAttemptSnapshot() == startupGeneration
}
