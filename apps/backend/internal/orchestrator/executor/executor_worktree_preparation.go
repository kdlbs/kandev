package executor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"go.uber.org/zap"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

type worktreePreparationRootStore interface {
	ReserveWorktreePreparationRoot(context.Context, *models.TaskEnvironment, string, string, string) error
	ClearWorktreePreparationRoot(context.Context, *models.TaskEnvironment, string) error
}

type worktreePreparationRootResolver interface {
	WorktreePreparationRoot(string) (string, error)
}

func (e *Executor) launchAgentWithWorktreePreparation(
	ctx context.Context, task *v1.Task, env *models.TaskEnvironment, req *LaunchAgentRequest,
) (*LaunchAgentResponse, error) {
	cleanup, err := e.reserveWorktreePreparation(ctx, task, env, req)
	if err != nil {
		return nil, err
	}
	if cleanup != nil {
		defer cleanup()
	}
	return e.agentManager.LaunchAgent(ctx, req)
}

func (e *Executor) reserveWorktreePreparation(
	ctx context.Context, task *v1.Task, env *models.TaskEnvironment, req *LaunchAgentRequest,
) (func(), error) {
	if !launchOwnsWorktreePreparation(task, env, req) {
		return nil, nil
	}
	resolver, ok := e.agentManager.(worktreePreparationRootResolver)
	store, canReserve := e.repo.(worktreePreparationRootStore)
	if !ok || !canReserve {
		return nil, nil
	}
	root, err := resolver.WorktreePreparationRoot(req.TaskDirName)
	if err != nil {
		return nil, fmt.Errorf("resolve worktree preparation root: %w", err)
	}
	if _, err := os.Lstat(root); !errors.Is(err, os.ErrNotExist) {
		if err != nil {
			return nil, fmt.Errorf("inspect worktree preparation root: %w", err)
		}
		// An existing root must pass normal retained-checkout admission.
		return nil, nil
	}
	if err := store.ReserveWorktreePreparationRoot(ctx, env, req.SessionID, req.TaskDirName, root); err != nil {
		return nil, fmt.Errorf("reserve worktree preparation root: %w", err)
	}
	return func() { e.clearAbsentWorktreePreparation(ctx, store, env, root) }, nil
}

func launchOwnsWorktreePreparation(task *v1.Task, env *models.TaskEnvironment, req *LaunchAgentRequest) bool {
	return env != nil && env.TaskID == req.TaskID && env.MaterializationSessionID == req.SessionID &&
		env.Status == models.TaskEnvironmentStatusCreating && req.ExecutorType == string(models.ExecutorTypeWorktree) &&
		req.UseWorktree && !req.WorkspaceReuseRequired && req.TaskDirName != "" && !taskUsesInheritedWorkspace(task)
}

func (e *Executor) clearAbsentWorktreePreparation(
	ctx context.Context, store worktreePreparationRootStore, env *models.TaskEnvironment, root string,
) {
	if ctx.Err() != nil {
		return
	}
	if _, err := os.Lstat(root); !errors.Is(err, os.ErrNotExist) {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := store.ClearWorktreePreparationRoot(ctx, env, root); err != nil {
		e.logger.Warn("failed to clear empty worktree preparation root", zap.String("task_environment_id", env.ID), zap.Error(err))
	}
}
