package executor

import (
	"context"
	"errors"
	"fmt"

	"go.uber.org/zap"

	runtimeapi "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// admitRuntimeCreation precedes repository preparation, which can resolve
// credentials and clone. It refuses a workspace the task has left and keeps the
// task in place until the returned release, by which time the launch has either
// registered its execution or rolled back. The preparation must use the returned
// context.
//
// A reservation that cannot be stored does not stop the launch. It only makes a
// move wait, and the registration of the execution still refuses a moved task.
func (e *Executor) admitRuntimeCreation(ctx context.Context, task *v1.Task, sessionID string) (context.Context, func(), error) {
	held, release, err := e.reserveRuntimeCreation(ctx, task, sessionID)
	if err == nil || errors.Is(err, ErrTaskMovedBeforeLaunch) || ctx.Err() != nil {
		return held, release, err
	}
	e.logger.Warn("launch continues without holding its task",
		zap.String("task_id", task.ID), zap.String("session_id", sessionID), zap.Error(err))
	return ctx, func() {}, nil
}

func (e *Executor) reserveRuntimeCreation(ctx context.Context, task *v1.Task, sessionID string) (context.Context, func(), error) {
	admitter, ok := e.repo.(interface {
		AdmitRuntimeCreation(ctx context.Context, taskID, sessionID, expectedWorkspaceID string) (context.Context, func(context.Context) error, error)
	})
	if !ok || task.WorkspaceID == "" {
		return ctx, func() {}, nil
	}
	held, release, err := admitter.AdmitRuntimeCreation(ctx, task.ID, sessionID, task.WorkspaceID)
	if errors.Is(err, repoerrors.ErrTaskRepositoryPlacementChanged) {
		return nil, nil, fmt.Errorf("%w: %w", ErrTaskMovedBeforeLaunch, err)
	}
	if err != nil {
		return nil, nil, err
	}
	return withUnheldContext(held, ctx), func() {
		if err := release(context.WithoutCancel(ctx)); err != nil {
			e.logger.Warn("failed to release runtime creation; it expires on its own",
				zap.String("task_id", task.ID), zap.String("session_id", sessionID), zap.Error(err))
		}
	}, nil
}

type unheldContextKey struct{}

// withUnheldContext remembers the context a hold was taken under. Only the
// outermost one outlives every hold.
func withUnheldContext(held, original context.Context) context.Context {
	if outer, ok := original.Value(unheldContextKey{}).(context.Context); ok {
		original = outer
	}
	return context.WithValue(held, unheldContextKey{}, original)
}

// UnheldContext returns ctx with the lifetime it had before any hold, for work
// that outlives its caller, such as an agent start that only its resume attempt
// may cancel.
func UnheldContext(ctx context.Context) context.Context {
	original, ok := ctx.Value(unheldContextKey{}).(context.Context)
	if !ok {
		return ctx
	}
	return lifetimeContext{Context: original, values: ctx}
}

// WithoutHold returns UnheldContext(ctx) without its record of the hold. A hold
// taken under a context derived from it then outlives that context instead of
// the earlier caller, which a separately cancellable operation needs.
func WithoutHold(ctx context.Context) context.Context {
	return context.WithValue(UnheldContext(ctx), unheldContextKey{}, nil)
}

// launchAgent launches under the hold of ctx. The execution can wait for state
// that its caller commits after the hold has ended.
func (e *Executor) launchAgent(ctx context.Context, req *LaunchAgentRequest) (*LaunchAgentResponse, error) {
	return e.agentManager.LaunchAgent(runtimeapi.WithLaunchOwner(ctx, UnheldContext(ctx)), req)
}

// lifetimeContext takes its lifetime from the embedded context and its values
// from another.
type lifetimeContext struct {
	context.Context
	values context.Context
}

func (c lifetimeContext) Value(key any) any { return c.values.Value(key) }

// HoldTask keeps a task in the workspace it was read in while its next session
// is selected, created and launched.
func (e *Executor) HoldTask(ctx context.Context, model *models.Task) (context.Context, func(), error) {
	if e == nil || model == nil {
		return ctx, func() {}, nil
	}
	return e.admitRuntimeCreation(ctx, model.ToAPI(), "")
}

// RequireTaskHold is HoldTask for work that cannot be undone, such as a merge. It
// fails when the reservation cannot be stored.
func (e *Executor) RequireTaskHold(ctx context.Context, model *models.Task) (context.Context, func(), error) {
	if e == nil || model == nil {
		return ctx, func() {}, nil
	}
	return e.reserveRuntimeCreation(ctx, model.ToAPI(), "")
}

// HoldTaskForSession keeps the task of a session in its workspace while the
// caller persists launch state of its own before it launches or resumes. It
// refuses a session that was read before the task moved.
func (e *Executor) HoldTaskForSession(ctx context.Context, session *models.TaskSession) (context.Context, func(), error) {
	if e == nil {
		return ctx, func() {}, nil
	}
	model, err := e.repo.GetTask(ctx, session.TaskID)
	if err != nil {
		return nil, nil, err
	}
	task := model.ToAPI()
	if task == nil {
		return nil, nil, ErrExecutionNotFound
	}
	held, release, err := e.admitRuntimeCreation(ctx, task, session.ID)
	if err != nil {
		return nil, nil, err
	}
	fresh, err := e.repo.GetTaskSession(held, session.ID)
	if err == nil {
		err = refuseSessionReadBeforeMove(session, fresh)
	}
	if err != nil {
		release()
		return nil, nil, err
	}
	return held, release, nil
}

// refuseSessionReadBeforeMove compares the repository of the caller's session
// with the stored one. It selects credentials and a checkout source, and a move
// replaces it. A session without one has read nothing from the source: it
// resolves the attachments and credentials of the workspace that holds the task.
func refuseSessionReadBeforeMove(session, stored *models.TaskSession) error {
	if stored == nil || session.RepositoryID == "" || stored.RepositoryID == "" || session.RepositoryID == stored.RepositoryID {
		return nil
	}
	return fmt.Errorf("%w: session %s", ErrTaskMovedBeforeLaunch, session.ID)
}
