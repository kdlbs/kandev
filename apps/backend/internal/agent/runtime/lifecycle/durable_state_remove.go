package lifecycle

import (
	"context"
	"errors"
	"fmt"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

// ErrDurableStateRemovalUnsupported means the selected executor defers the
// removal to its next authenticated reconcile sweep.
var ErrDurableStateRemovalUnsupported = errors.New("durable state removal unsupported by executor")

// SessionDurableStateRemoval is the post-commit identity of one deleted
// session. It contains only non-secret inventory captured before deletion.
type SessionDurableStateRemoval struct {
	SessionID         string
	TaskID            string
	TaskEnvironmentID string
	ExecutorType      string
	Layout            models.TaskSessionStateLayout
	RuntimeMetadata   map[string]interface{}
}

// RemoveSessionDurableState removes one exact session hash after the backend
// has committed its deletion. Executors without a reachable authenticated
// control path report unsupported so the next sweep can retry.
func (m *Manager) RemoveSessionDurableState(
	ctx context.Context,
	removal *SessionDurableStateRemoval,
) error {
	if removal == nil || removal.SessionID == "" {
		return errors.New("durable state removal requires a session")
	}
	backend, err := m.getExecutorBackend(removal.ExecutorType)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrDurableStateRemovalUnsupported, err)
	}
	remover, ok := backend.(interface {
		RemoveSessionDurableState(context.Context, *SessionDurableStateRemoval) error
	})
	if !ok {
		return ErrDurableStateRemovalUnsupported
	}
	return remover.RemoveSessionDurableState(ctx, removal)
}
