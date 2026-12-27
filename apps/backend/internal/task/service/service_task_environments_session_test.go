package service

import (
	"context"
	"fmt"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

// inheritedEnvRepo stores environments by ID; none belongs to the session's task.
type inheritedEnvRepo struct {
	*stubEnvRepo
	byID map[string]*models.TaskEnvironment
}

func (r *inheritedEnvRepo) GetTaskEnvironmentByTaskID(context.Context, string) (*models.TaskEnvironment, error) {
	return nil, nil
}

func (r *inheritedEnvRepo) GetTaskEnvironment(_ context.Context, id string) (*models.TaskEnvironment, error) {
	if env, ok := r.byID[id]; ok {
		return env, nil
	}
	return nil, fmt.Errorf("%w: %s", repoerrors.ErrTaskEnvironmentNotFound, id)
}

func TestGetSessionTaskEnvironmentFallsBackToTheInheritedEnvironment(t *testing.T) {
	parent := &models.TaskEnvironment{ID: "env-parent", TaskID: "parent-task"}
	svc := newResetTestService(t, &stubEnvRepo{})
	svc.taskEnvironments = &inheritedEnvRepo{stubEnvRepo: &stubEnvRepo{}, byID: map[string]*models.TaskEnvironment{parent.ID: parent}}
	ctx := context.Background()

	env, err := svc.GetSessionTaskEnvironment(ctx, &models.TaskSession{TaskID: "child-task", TaskEnvironmentID: parent.ID})
	if err != nil || env != parent {
		t.Fatalf("inherited environment = %+v, %v; want %s", env, err, parent.ID)
	}
	env, err = svc.GetSessionTaskEnvironment(ctx, &models.TaskSession{TaskID: "child-task", TaskEnvironmentID: "env-deleted"})
	if err != nil || env != nil {
		t.Fatalf("deleted inherited environment = %+v, %v; want none", env, err)
	}
	env, err = svc.GetSessionTaskEnvironment(ctx, &models.TaskSession{TaskID: "child-task"})
	if err != nil || env != nil {
		t.Fatalf("unbound session environment = %+v, %v; want none", env, err)
	}
}
