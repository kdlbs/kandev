package lifecycle

import (
	"context"
	"fmt"

	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
	"github.com/kandev/kandev/internal/task/models"
)

// RepositoryBindingDraft replaces one attached repository's stored bindings
// in a conflict check, so callers can test an unsaved edit.
type RepositoryBindingDraft struct {
	RepositoryID string
	Bindings     []models.RepositorySecretBinding
}

// TaskEnvironmentConflictRequest names the launch inputs of one task session.
// Draft, when set, replaces one attached repository's stored bindings.
type TaskEnvironmentConflictRequest struct {
	TaskID            string
	WorkspaceID       string
	ExecutorProfileID string
	AgentProfileID    string
	Draft             *RepositoryBindingDraft
}

// TaskEnvironmentConflicts reports the environment keys that the next launch
// of this task would reject. It evaluates the same repository, executor
// profile, and agent profile definitions a launch resolves, and never reveals
// a secret.
func (m *Manager) TaskEnvironmentConflicts(ctx context.Context, req TaskEnvironmentConflictRequest) ([]*runtimeenv.ConflictError, error) {
	definitions, err := m.taskEnvironmentDefinitions(ctx, req)
	if err != nil {
		return nil, err
	}
	return runtimeenv.Conflicts(definitions), nil
}

// TaskEnvironmentPending reports the keys whose current user-manageable
// definitions differ from the session's launch record. recorded is false
// when the session has no record. It never reveals a secret.
func (m *Manager) TaskEnvironmentPending(ctx context.Context, sessionID string, req TaskEnvironmentConflictRequest) (changes []runtimeenv.KeyChange, recorded bool, err error) {
	record, err := m.readLaunchEnvironmentRecord(ctx, sessionID)
	if err != nil || record == nil {
		return nil, false, err
	}
	req.Draft = nil
	definitions, err := m.taskEnvironmentDefinitions(ctx, req)
	if err != nil {
		return nil, true, err
	}
	revision, err := m.secretValueRevisions(ctx, definitions)
	if err != nil {
		return nil, true, err
	}
	return runtimeenv.DiffLaunchRecord(*record, definitions, revision), true, nil
}

// taskEnvironmentDefinitions collects the repository, executor profile, and
// agent profile definitions a launch of this task resolves.
func (m *Manager) taskEnvironmentDefinitions(ctx context.Context, req TaskEnvironmentConflictRequest) ([]runtimeenv.Definition, error) {
	definitions, err := m.repositoryEnvironmentDefinitionsWithDraft(ctx, req.TaskID, req.WorkspaceID, req.Draft)
	if err != nil {
		return nil, err
	}
	executorDefinitions, err := m.executorProfileEnvironmentDefinitions(ctx, req.ExecutorProfileID)
	if err != nil {
		return nil, err
	}
	definitions = append(definitions, executorDefinitions...)
	if m.profileResolver != nil && req.AgentProfileID != "" {
		profileInfo, err := m.profileResolver.ResolveProfile(ctx, req.AgentProfileID)
		if err != nil {
			return nil, fmt.Errorf("load agent profile: %w", err)
		}
		appendAgentProfileDefinitions(&definitions, profileInfo)
	}
	return definitions, nil
}
