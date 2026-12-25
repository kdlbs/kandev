package executor

import (
	"context"

	"go.uber.org/zap"

	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// admitRuntimeCreation precedes repository preparation, which can resolve
// credentials and clone. It refuses a workspace the task has left and keeps the
// task in place until the returned release, by which time the launch has either
// registered its execution or rolled back.
func (e *Executor) admitRuntimeCreation(ctx context.Context, task *v1.Task, sessionID string) (func(), error) {
	admitter, ok := e.repo.(interface {
		AdmitRuntimeCreation(ctx context.Context, taskID, sessionID, expectedWorkspaceID string) (func(context.Context) error, error)
	})
	if !ok || task.WorkspaceID == "" {
		return func() {}, nil
	}
	release, err := admitter.AdmitRuntimeCreation(ctx, task.ID, sessionID, task.WorkspaceID)
	if err != nil {
		return nil, err
	}
	return func() {
		if err := release(context.WithoutCancel(ctx)); err != nil {
			e.logger.Warn("failed to release runtime creation; it expires on its own",
				zap.String("task_id", task.ID), zap.String("session_id", sessionID), zap.Error(err))
		}
	}, nil
}
