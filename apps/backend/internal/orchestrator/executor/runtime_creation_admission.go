package executor

import (
	"context"
	"errors"
	"fmt"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/task/repository/repoerrors"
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
	if errors.Is(err, repoerrors.ErrTaskRepositoryPlacementChanged) {
		return nil, fmt.Errorf("%w: %w", ErrTaskMovedBeforeLaunch, err)
	}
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
