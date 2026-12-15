package service

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
)

type launchRecordEnvRepo struct {
	stubEnvRepo
	clearedTasks []string
}

func (r *launchRecordEnvRepo) DeleteTaskLaunchEnvironments(_ context.Context, taskID string) error {
	r.clearedTasks = append(r.clearedTasks, taskID)
	return nil
}

func TestResetTaskEnvironmentClearsLaunchRecords(t *testing.T) {
	repo := &launchRecordEnvRepo{stubEnvRepo: stubEnvRepo{env: &models.TaskEnvironment{ID: "env-1", TaskID: "task-1"}}}
	svc := newResetTestService(t, &repo.stubEnvRepo)
	svc.taskEnvironments = repo
	svc.SetSessionRunningChecker(&stubRunningChecker{running: false})

	if err := svc.ResetTaskEnvironment(context.Background(), "task-1", ResetOptions{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(repo.clearedTasks) != 1 || repo.clearedTasks[0] != "task-1" {
		t.Fatalf("expected the task's launch records to be cleared, got %v", repo.clearedTasks)
	}
}

func TestResetTaskEnvironmentKeepsLaunchRecordsWhenTeardownFails(t *testing.T) {
	repo := &launchRecordEnvRepo{stubEnvRepo: stubEnvRepo{env: &models.TaskEnvironment{
		ID: "env-1", TaskID: "task-1", ContainerID: "container-abc",
	}}}
	svc := newResetTestService(t, &repo.stubEnvRepo)
	svc.taskEnvironments = repo
	svc.SetSessionRunningChecker(&stubRunningChecker{running: false})
	svc.SetEnvironmentDestroyer(&stubDestroyer{containerErr: errors.New("docker unreachable")})

	if err := svc.ResetTaskEnvironment(context.Background(), "task-1", ResetOptions{}); err == nil {
		t.Fatal("expected the failed teardown to fail the reset")
	}
	if len(repo.clearedTasks) != 0 {
		t.Fatalf("a failed reset must keep launch records, cleared %v", repo.clearedTasks)
	}
}
