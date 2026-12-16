package service

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
)

// orderedEnvRepo records the order of the reset's repository writes.
type orderedEnvRepo struct {
	*stubEnvRepo
	calls     []string
	detachErr error
}

func (r *orderedEnvRepo) DeleteTaskEnvironment(ctx context.Context, id string) error {
	r.calls = append(r.calls, "delete")
	return r.stubEnvRepo.DeleteTaskEnvironment(ctx, id)
}

func (r *orderedEnvRepo) ReleaseTaskEnvironmentReset(
	ctx context.Context, jobID string, state models.TaskResourceCleanupState, errStr string,
) error {
	r.calls = append(r.calls, "release:"+string(state))
	return r.stubEnvRepo.ReleaseTaskEnvironmentReset(ctx, jobID, state, errStr)
}

func (r *orderedEnvRepo) DetachTaskSessionsFromEnvironment(context.Context, string) ([]string, error) {
	r.calls = append(r.calls, "detach")
	if r.detachErr != nil {
		return nil, r.detachErr
	}
	return []string{"session-1"}, nil
}

func (r *orderedEnvRepo) DeleteTaskLaunchEnvironments(context.Context, string) error {
	r.calls = append(r.calls, "clear")
	return nil
}

func newOrderedResetService(t *testing.T, repo *orderedEnvRepo) *Service {
	t.Helper()
	svc := newResetTestService(t, repo.stubEnvRepo)
	svc.taskEnvironments = repo
	svc.SetSessionRunningChecker(&stubRunningChecker{running: false})
	svc.SetEnvironmentDestroyer(&stubDestroyer{})
	return svc
}

func TestResetTaskEnvironmentReleasesBarrierAfterSessionsAreDetached(t *testing.T) {
	repo := &orderedEnvRepo{stubEnvRepo: &stubEnvRepo{
		env:        &models.TaskEnvironment{ID: "env-1", TaskID: "task-1"},
		resetJobID: "reset-job-1",
	}}
	svc := newOrderedResetService(t, repo)

	if err := svc.ResetTaskEnvironment(context.Background(), "task-1", ResetOptions{}); err != nil {
		t.Fatalf("ResetTaskEnvironment(): %v", err)
	}
	want := []string{"detach", "delete", "clear", "release:" + string(models.TaskResourceCleanupStateSucceeded)}
	if !slices.Equal(repo.calls, want) {
		t.Fatalf("reset writes = %v, want %v", repo.calls, want)
	}
}

func TestResetTaskEnvironmentKeepsEnvironmentWhenDetachFails(t *testing.T) {
	repo := &orderedEnvRepo{
		stubEnvRepo: &stubEnvRepo{
			env:        &models.TaskEnvironment{ID: "env-1", TaskID: "task-1"},
			resetJobID: "reset-job-1",
		},
		detachErr: errors.New("database is locked"),
	}
	svc := newOrderedResetService(t, repo)

	if err := svc.ResetTaskEnvironment(context.Background(), "task-1", ResetOptions{}); err == nil {
		t.Fatal("ResetTaskEnvironment() succeeded although its sessions stayed bound")
	}
	if repo.deleted {
		t.Fatal("environment row deleted although its sessions still reference it")
	}
	want := []string{"detach", "release:" + string(models.TaskResourceCleanupStateFailed)}
	if !slices.Equal(repo.calls, want) {
		t.Fatalf("reset writes = %v, want %v", repo.calls, want)
	}
}
