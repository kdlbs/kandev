package lifecycle

import (
	"context"

	"go.uber.org/zap"
)

// runtimeCreationAdmitter reserves a runtime creation in the task store.
type runtimeCreationAdmitter interface {
	AdmitRuntimeCreation(ctx context.Context, taskID, sessionID, expectedWorkspaceID string) (func(context.Context) error, error)
}

// admitRuntimeCreation must precede every read of workspace secrets and every
// backend call of a creation. It refuses a workspace the task has left and
// keeps the task in place until the returned release.
func (m *Manager) admitRuntimeCreation(ctx context.Context, taskID, sessionID, workspaceID string) (func(), error) {
	admitter, ok := m.runningWriter.(runtimeCreationAdmitter)
	if !ok || taskID == "" || workspaceID == "" {
		return func() {}, nil
	}
	release, err := admitter.AdmitRuntimeCreation(ctx, taskID, sessionID, workspaceID)
	if err != nil {
		return nil, err
	}
	return func() {
		if err := release(context.WithoutCancel(ctx)); err != nil {
			m.logger.Warn("failed to release runtime creation; it expires on its own",
				zap.String("task_id", taskID), zap.String("session_id", sessionID), zap.Error(err))
		}
	}, nil
}
