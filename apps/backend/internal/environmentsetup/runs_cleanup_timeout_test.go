package environmentsetup

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	taskmodels "github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

type contextHonoringCleanupStore struct {
	*finishRunStore
	checkCleanupError string
}

func (s *contextHonoringCleanupStore) SetEnvironmentSetupRunCleanupError(ctx context.Context, id, message string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.finishRunStore.SetEnvironmentSetupRunCleanupError(ctx, id, message)
}

func (s *contextHonoringCleanupStore) UpdateEnvironmentSetupRunStatus(ctx context.Context, id string, status taskmodels.EnvironmentSetupRunStatus) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.finishRunStore.UpdateEnvironmentSetupRunStatus(ctx, id, status)
}

func (s *contextHonoringCleanupStore) SetEnvironmentSetupCheckCleanupError(ctx context.Context, _ string, message string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.checkCleanupError = message
	return nil
}

type expiringCleanupTasks struct {
	*stubTasks
}

func (t *expiringCleanupTasks) ResetTaskEnvironment(ctx context.Context, _ string, _ taskservice.ResetOptions) error {
	<-ctx.Done()
	return ctx.Err()
}

func (t *expiringCleanupTasks) DeleteTaskWithLifecycle(ctx context.Context, _ string) error {
	<-ctx.Done()
	return ctx.Err()
}

type expiringSessionCompleter struct{}

func (expiringSessionCompleter) StopSessionSynchronously(ctx context.Context, _, _ string, _ bool) error {
	<-ctx.Done()
	return ctx.Err()
}

func (expiringSessionCompleter) CompleteSessionSynchronously(ctx context.Context, _, _ string, _ bool) error {
	<-ctx.Done()
	return ctx.Err()
}

type freshReleaseContextTasks struct {
	*stubTasks
}

func (t *freshReleaseContextTasks) ResetTaskEnvironment(ctx context.Context, _ string, _ taskservice.ResetOptions) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return taskservice.ErrNoEnvironment
}

func TestEnvironmentSetupFinishRunStoresAndRetriesCleanupErrorAfterTimeout(t *testing.T) {
	run := &taskmodels.EnvironmentSetupRun{
		ID: "run-cleanup-timeout", ExecutorProfileID: "profile-1", TaskID: "setup-task",
		Status: taskmodels.EnvironmentSetupRunActive,
	}
	store := &contextHonoringCleanupStore{finishRunStore: &finishRunStore{stubStore: &stubStore{}, run: run}}
	tasks := &expiringCleanupTasks{stubTasks: &stubTasks{
		profile:  &taskmodels.ExecutorProfile{ID: "profile-1", ExecutorID: "exec-1"},
		executor: &taskmodels.Executor{ID: "exec-1", Type: taskmodels.ExecutorTypeMockRemote},
	}}
	svc := newSetupTestService(store, tasks, Dependencies{})
	svc.cleanupTimeout = 10 * time.Millisecond

	if err := svc.finishSetupRunOnSave(context.Background(), run.ID); err != nil {
		t.Fatalf("finishSetupRunOnSave: %v", err)
	}
	if run.Status != taskmodels.EnvironmentSetupRunFinished {
		t.Fatalf("run status = %q, want finished", run.Status)
	}
	if run.CleanupError == "" || store.checkCleanupError != "" {
		t.Fatalf("run cleanup error = %q, check error = %q", run.CleanupError, store.checkCleanupError)
	}
}

func TestEnvironmentSetupSessionCompletionAndReleaseHaveSeparateBudgets(t *testing.T) {
	run := &taskmodels.EnvironmentSetupRun{
		ID: "run-separate-cleanup-budgets", ExecutorProfileID: "profile-1", TaskID: "setup-task",
		SessionID: "setup-session", Status: taskmodels.EnvironmentSetupRunActive,
	}
	store := &contextHonoringCleanupStore{finishRunStore: &finishRunStore{stubStore: &stubStore{}, run: run}}
	tasks := &freshReleaseContextTasks{stubTasks: &stubTasks{
		profile:  &taskmodels.ExecutorProfile{ID: "profile-1", ExecutorID: "exec-1"},
		executor: &taskmodels.Executor{ID: "exec-1", Type: taskmodels.ExecutorTypeMockRemote},
	}}
	svc := newSetupTestService(store, tasks, Dependencies{SessionStopper: expiringSessionCompleter{}})
	svc.cleanupTimeout = 10 * time.Millisecond

	if err := svc.finishSetupRunOnSave(context.Background(), run.ID); err != nil {
		t.Fatalf("finishSetupRunOnSave: %v", err)
	}
	if run.Status != taskmodels.EnvironmentSetupRunFinished || run.CleanupError != "" {
		t.Fatalf("run = %+v, want finished after a separate release budget", run)
	}
}

func TestEnvironmentSetupCleanupCheckStoresErrorAfterTimeout(t *testing.T) {
	store := &contextHonoringCleanupStore{finishRunStore: &finishRunStore{stubStore: &stubStore{}}}
	tasks := &expiringCleanupTasks{stubTasks: &stubTasks{task: &taskmodels.Task{ID: "check-task"}}}
	svc := newSetupTestService(store, tasks, Dependencies{})
	svc.cleanupTimeout = 10 * time.Millisecond
	check := &taskmodels.EnvironmentSetupCheck{ID: "check-cleanup-timeout", ExecutorProfileID: "profile-1", TaskID: "check-task"}

	svc.cleanupCheckTask(context.Background(), check)
	if check.CleanupError == "" || store.checkCleanupError == "" {
		t.Fatalf("check cleanup error = %q, stored error = %q", check.CleanupError, store.checkCleanupError)
	}
}

type terminalCleanupRunStore struct {
	*stubStore
	run *taskmodels.EnvironmentSetupRun
}

func (s *terminalCleanupRunStore) GetEnvironmentSetupRun(_ context.Context, id string) (*taskmodels.EnvironmentSetupRun, error) {
	if s.run != nil && s.run.ID == id {
		return s.run, nil
	}
	return nil, taskmodels.ErrEnvironmentSetupRunNotFound
}

func (s *terminalCleanupRunStore) UpdateEnvironmentSetupRunStatus(_ context.Context, id string, status taskmodels.EnvironmentSetupRunStatus) error {
	if s.run == nil || s.run.ID != id {
		return taskmodels.ErrEnvironmentSetupRunNotFound
	}
	s.run.Status = status
	return nil
}

func (s *terminalCleanupRunStore) SetEnvironmentSetupRunLaunchError(_ context.Context, id, message string) error {
	if s.run == nil || s.run.ID != id || s.run.Status != taskmodels.EnvironmentSetupRunStarting {
		return taskmodels.ErrEnvironmentSetupRunNotStarting
	}
	s.run.Status = taskmodels.EnvironmentSetupRunFailed
	s.run.LaunchError = message
	return nil
}

func (s *terminalCleanupRunStore) SetEnvironmentSetupRunCleanupError(_ context.Context, id, message string) error {
	if s.run == nil || s.run.ID != id {
		return taskmodels.ErrEnvironmentSetupRunNotFound
	}
	s.run.CleanupError = message
	return nil
}

type scriptedRunDeleteTasks struct {
	*stubTasks
	deleteErrors []error
	deletedIDs   []string
}

func (t *scriptedRunDeleteTasks) DeleteTaskWithLifecycle(_ context.Context, taskID string) error {
	t.deletedIDs = append(t.deletedIDs, taskID)
	if len(t.deleteErrors) == 0 {
		return nil
	}
	err := t.deleteErrors[0]
	t.deleteErrors = t.deleteErrors[1:]
	return err
}

func TestEnvironmentSetupRunCleanupRetriesFailedAndCancelledRuns(t *testing.T) {
	for _, status := range []taskmodels.EnvironmentSetupRunStatus{
		taskmodels.EnvironmentSetupRunCancelled,
		taskmodels.EnvironmentSetupRunFailed,
	} {
		t.Run(string(status), func(t *testing.T) {
			run := &taskmodels.EnvironmentSetupRun{
				ID: "run-terminal-cleanup", ExecutorProfileID: "profile-1", TaskID: "setup-task",
				Status: status,
			}
			if status == taskmodels.EnvironmentSetupRunCancelled {
				run.Status = taskmodels.EnvironmentSetupRunActive
			} else {
				run.Status = taskmodels.EnvironmentSetupRunStarting
			}
			store := &terminalCleanupRunStore{stubStore: &stubStore{}, run: run}
			tasks := &scriptedRunDeleteTasks{
				stubTasks: &stubTasks{
					profile:  &taskmodels.ExecutorProfile{ID: "profile-1", ExecutorID: "exec-1"},
					executor: &taskmodels.Executor{ID: "exec-1", Type: taskmodels.ExecutorTypeMockRemote},
				},
			}
			if status == taskmodels.EnvironmentSetupRunCancelled {
				tasks.deleteErrors = []error{errors.New("task delete failed")}
			} else {
				tasks.resetErr = errors.New("sandbox release failed")
			}
			svc := newSetupTestService(store, tasks, Dependencies{})
			if status == taskmodels.EnvironmentSetupRunCancelled {
				err := svc.CancelRun(context.Background(), "profile-1", run.ID)
				if err == nil {
					t.Fatal("CancelRun returned nil, want task delete failure")
				}
			} else {
				svc.failSetupRun(context.Background(), run, errors.New("launcher failed"))
				if run.LaunchError == "" {
					t.Fatal("launch error was lost after task cleanup failed")
				}
			}
			if run.CleanupError == "" {
				t.Fatal("terminal run cleanup error was not stored")
			}
			if run.Status != status {
				t.Fatalf("run status = %q, want %q", run.Status, status)
			}

			retried, err := svc.RetryRunCleanup(context.Background(), "profile-1", run.ID)
			if err != nil {
				t.Fatalf("RetryRunCleanup: %v", err)
			}
			if retried.CleanupError != "" || run.CleanupError != "" {
				t.Fatalf("cleanup error after retry = %q", run.CleanupError)
			}
			wantDeleted := []string{run.TaskID}
			if status == taskmodels.EnvironmentSetupRunCancelled {
				wantDeleted = append(wantDeleted, run.TaskID)
			}
			if !slices.Equal(tasks.deletedIDs, wantDeleted) {
				t.Fatalf("deleted task IDs = %v, want %v", tasks.deletedIDs, wantDeleted)
			}
		})
	}
}

func TestEnvironmentSetupRunCleanupRetryTreatsMissingTaskAsSuccess(t *testing.T) {
	run := &taskmodels.EnvironmentSetupRun{
		ID: "run-cancelled-missing", ExecutorProfileID: "profile-1", TaskID: "setup-task",
		Status: taskmodels.EnvironmentSetupRunCancelled, CleanupError: "previous deletion failed",
	}
	store := &terminalCleanupRunStore{stubStore: &stubStore{}, run: run}
	tasks := &scriptedRunDeleteTasks{
		stubTasks:    &stubTasks{profile: &taskmodels.ExecutorProfile{ID: "profile-1", ExecutorID: "exec-1"}, executor: &taskmodels.Executor{ID: "exec-1", Type: taskmodels.ExecutorTypeMockRemote}},
		deleteErrors: []error{repoerrors.ErrTaskNotFound},
	}
	svc := newSetupTestService(store, tasks, Dependencies{})

	if _, err := svc.RetryRunCleanup(context.Background(), "profile-1", run.ID); err != nil {
		t.Fatalf("RetryRunCleanup for missing task: %v", err)
	}
	if run.CleanupError != "" {
		t.Fatalf("cleanup error = %q, want cleared after confirmed absence", run.CleanupError)
	}
}
