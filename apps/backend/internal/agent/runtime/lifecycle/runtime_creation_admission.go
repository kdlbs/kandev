package lifecycle

import (
	"context"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

// runtimeCreationAdmitter reserves a runtime creation in the task store.
type runtimeCreationAdmitter interface {
	AdmitRuntimeCreation(ctx context.Context, taskID, sessionID, expectedWorkspaceID string) (context.Context, func(context.Context) error, error)
}

// admitRuntimeCreation must precede every read of workspace secrets and every
// backend call of a creation. It refuses a workspace the task has left and
// keeps the task in place until the returned release. The creation must use the
// returned context.
func (m *Manager) admitRuntimeCreation(ctx context.Context, taskID, sessionID, workspaceID string) (context.Context, func(), error) {
	admitter, ok := m.runningWriter.(runtimeCreationAdmitter)
	if !ok || taskID == "" || workspaceID == "" {
		return ctx, func() {}, nil
	}
	held, release, err := admitter.AdmitRuntimeCreation(ctx, taskID, sessionID, workspaceID)
	if repoerrors.ReservationUnavailable(ctx, err) {
		m.logger.Warn("runtime creation continues without holding its task",
			zap.String("task_id", taskID), zap.String("session_id", sessionID), zap.Error(err))
		return ctx, func() {}, nil
	}
	if err != nil {
		return nil, nil, err
	}
	return held, func() {
		if err := release(context.WithoutCancel(ctx)); err != nil {
			m.logger.Warn("failed to release runtime creation; it expires on its own",
				zap.String("task_id", taskID), zap.String("session_id", sessionID), zap.Error(err))
		}
	}, nil
}
