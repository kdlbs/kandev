package lifecycle

import (
	"context"
	"errors"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

// ErrSandboxPaused reports passive workspace access to a suspended Sandbox.
var ErrSandboxPaused = errors.New("workspace Sandbox is paused")

// ActivateSandboxTerminalWorkspace handles an explicit request to open a terminal.
func (m *Manager) ActivateSandboxTerminalWorkspace(ctx context.Context, environmentID string) error {
	store, ok := m.runningWriter.(KubernetesEnvironmentStore)
	if !ok {
		return nil
	}
	record, err := store.GetKubernetesEnvironment(ctx, environmentID)
	if errors.Is(err, models.ErrKubernetesEnvironmentNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if record == nil || !isSandboxEnvironment(record.Metadata) {
		return nil
	}
	_, err = m.GetOrEnsureExecutionForEnvironment(ctx, environmentID)
	return err
}
