package lifecycle

import (
	"context"

	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
	"github.com/kandev/kandev/internal/task/models"
)

// RepositoryBindingDraft replaces one attached repository's stored bindings
// in a conflict check, so callers can test an unsaved edit.
type RepositoryBindingDraft struct {
	RepositoryID string
	Bindings     []models.RepositorySecretBinding
}

// TaskEnvironmentConflicts reports the environment keys that the next launch
// of this task would reject. It considers the executor profile and every
// attached repository's bindings, never reveals a secret, and leaves agent
// profile entries out because they only fill missing keys.
func (m *Manager) TaskEnvironmentConflicts(
	ctx context.Context,
	taskID, workspaceID, executorProfileID string,
	draft *RepositoryBindingDraft,
) ([]*runtimeenv.ConflictError, error) {
	definitions, err := m.repositoryEnvironmentDefinitionsWithDraft(ctx, taskID, workspaceID, draft)
	if err != nil {
		return nil, err
	}
	executorDefinitions, err := m.executorProfileEnvironmentDefinitions(ctx, executorProfileID)
	if err != nil {
		return nil, err
	}
	return runtimeenv.Conflicts(append(definitions, executorDefinitions...)), nil
}
