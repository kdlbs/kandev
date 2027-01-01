package environmentsetup

import (
	"context"
	"errors"
	"strings"
	"testing"

	taskmodels "github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/service"
)

func (s *finishRunStore) SetEnvironmentSetupRunCleanupError(_ context.Context, id, message string) error {
	if s.run == nil || s.run.ID != id {
		return taskmodels.ErrEnvironmentSetupRunNotFound
	}
	s.run.CleanupError = message
	return nil
}

func TestEnvironmentSetupFinishRunStoresAndRetriesCleanupError(t *testing.T) {
	run := &taskmodels.EnvironmentSetupRun{
		ID: "run-cleanup", ExecutorProfileID: "profile-1", TaskID: "setup-task",
		Status: taskmodels.EnvironmentSetupRunActive,
	}
	store := &finishRunStore{stubStore: &stubStore{}, run: run}
	tasks := &stubTasks{
		profile:  &taskmodels.ExecutorProfile{ID: "profile-1", ExecutorID: "exec-1"},
		executor: &taskmodels.Executor{ID: "exec-1", Type: taskmodels.ExecutorTypeMockRemote},
		resetErr: errors.New("sandbox release failed"),
	}
	tasks.onReset = func() {
		if run.Status != taskmodels.EnvironmentSetupRunActive {
			t.Errorf("run status during sandbox release = %q, want active until cleanup finishes", run.Status)
		}
	}
	svc := newSetupTestService(store, tasks, Dependencies{})

	if err := svc.finishSetupRunOnSave(context.Background(), run.ID); err != nil {
		t.Fatalf("finishSetupRunOnSave: %v", err)
	}
	tasks.onReset = nil
	if run.Status != taskmodels.EnvironmentSetupRunFinished || !strings.Contains(run.CleanupError, "sandbox release failed") {
		t.Fatalf("run = %+v, want finished with cleanup error", run)
	}
	if visible := svc.visibleActiveRun(context.Background(), run); visible == nil || visible.CleanupError == "" {
		t.Fatalf("visible finished run = %+v, want cleanup failure available after task is gone", visible)
	}

	tasks.resetErr = errors.New("sandbox release still failed")
	retried, err := svc.RetryRunCleanup(context.Background(), "profile-1", run.ID)
	if err != nil {
		t.Fatalf("RetryRunCleanup after failure: %v", err)
	}
	if retried.CleanupError == "" || !strings.Contains(retried.CleanupError, "still failed") {
		t.Fatalf("retry run = %+v, want updated cleanup error", retried)
	}

	tasks.resetErr = service.ErrNoEnvironment
	retried, err = svc.RetryRunCleanup(context.Background(), "profile-1", run.ID)
	if err != nil {
		t.Fatalf("RetryRunCleanup after environment is gone: %v", err)
	}
	if retried.CleanupError != "" || run.CleanupError != "" {
		t.Fatalf("cleanup error after successful retry = %q, want cleared", retried.CleanupError)
	}
	if tasks.resetCount != 3 {
		t.Fatalf("environment reset attempts = %d, want 3", tasks.resetCount)
	}
}
