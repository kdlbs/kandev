package lifecycle

import (
	"context"
	"errors"

	"github.com/kandev/kandev/internal/task/models"
)

// ErrSandboxTerminalPaused reports a passive attach to a suspended Sandbox.
var ErrSandboxTerminalPaused = errors.New("terminal workspace Sandbox is paused")

type passiveTerminalAttachKey struct{}

func isPassiveTerminalAttach(ctx context.Context) bool {
	passive, _ := ctx.Value(passiveTerminalAttachKey{}).(bool)
	return passive
}

// PassiveTerminalAttachment marks terminal attachment as unable to wake a suspended Sandbox.
func PassiveTerminalAttachment(ctx context.Context) context.Context {
	return context.WithValue(ctx, passiveTerminalAttachKey{}, true)
}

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
