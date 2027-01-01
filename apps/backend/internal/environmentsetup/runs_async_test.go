package environmentsetup

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/orchestrator"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

type launchFailureBarrierStore struct {
	*runLaunchTestStore
	launchFailurePersisted chan struct{}
}

func (s *launchFailureBarrierStore) GetEnvironmentSetupRun(ctx context.Context, id string) (*taskmodels.EnvironmentSetupRun, error) {
	select {
	case <-s.launchFailurePersisted:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return s.runLaunchTestStore.GetEnvironmentSetupRun(ctx, id)
}

func (s *launchFailureBarrierStore) SetEnvironmentSetupRunLaunchError(ctx context.Context, id, message string) error {
	if err := s.runLaunchTestStore.SetEnvironmentSetupRunLaunchError(ctx, id, message); err != nil {
		return err
	}
	close(s.launchFailurePersisted)
	return nil
}

func TestEnvironmentSetupRunLaunchFailurePersistsForReload(t *testing.T) {
	store := &launchFailureBarrierStore{
		runLaunchTestStore:     &runLaunchTestStore{stubStore: &stubStore{}},
		launchFailurePersisted: make(chan struct{}),
	}
	launchReturned := make(chan struct{})
	svc, tasks := newRunLaunchTestService(store, launchSessionFunc(func(context.Context, *orchestrator.LaunchSessionRequest) (*orchestrator.LaunchSessionResponse, error) {
		close(launchReturned)
		return nil, errors.New("remote launcher unavailable")
	}), time.Minute)

	view, err := svc.StartRun(context.Background(), "profile-1", &StartRunRequest{
		Repositories:   []RunRepositoryInput{{RepositoryID: "repo-1"}},
		AgentProfileID: "agent-1",
	})
	if err != nil || view == nil || view.Status != taskmodels.EnvironmentSetupRunStarting {
		t.Fatalf("StartRun = %+v, %v, want starting", view, err)
	}
	select {
	case <-launchReturned:
	case <-time.After(time.Second):
		t.Fatal("launch worker did not call launcher")
	}
	select {
	case <-store.launchFailurePersisted:
	case <-time.After(time.Second):
		t.Fatal("launch worker did not persist its failure")
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := svc.Shutdown(shutdownCtx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}

	run := store.snapshot()
	if run == nil || run.Status != taskmodels.EnvironmentSetupRunFailed ||
		!strings.Contains(run.LaunchError, "remote launcher unavailable") {
		t.Fatalf("stored run = %+v, want persisted launch failure", run)
	}
	if tasks.deleteCount != 0 || tasks.resetCount != 1 {
		t.Fatalf("deletes = %d resets = %d, want the task kept and its environment released", tasks.deleteCount, tasks.resetCount)
	}
}

func TestEnvironmentSetupStartRunDeletesPreviousFailedTask(t *testing.T) {
	store := &runLaunchTestStore{stubStore: &stubStore{latestRun: &taskmodels.EnvironmentSetupRun{
		ID: "run-failed", ExecutorProfileID: "profile-1", TaskID: "failed-task",
		Status: taskmodels.EnvironmentSetupRunFailed,
	}}}
	svc, tasks := newRunLaunchTestService(store, launchSessionFunc(func(context.Context, *orchestrator.LaunchSessionRequest) (*orchestrator.LaunchSessionResponse, error) {
		return &orchestrator.LaunchSessionResponse{SessionID: "session-1"}, nil
	}), time.Minute)
	if _, err := svc.StartRun(context.Background(), "profile-1", &StartRunRequest{
		Repositories:   []RunRepositoryInput{{RepositoryID: "repo-1"}},
		AgentProfileID: "agent-1",
	}); err != nil {
		t.Fatalf("StartRun: %v", err)
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := svc.Shutdown(shutdownCtx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if tasks.deleteCount != 1 {
		t.Fatalf("failed setup task deletes = %d, want 1", tasks.deleteCount)
	}
}

func TestEnvironmentSetupProfileDeletionRemovesSetupTask(t *testing.T) {
	for _, status := range []taskmodels.EnvironmentSetupRunStatus{
		taskmodels.EnvironmentSetupRunActive, taskmodels.EnvironmentSetupRunFailed,
	} {
		t.Run(string(status), func(t *testing.T) {
			run := &taskmodels.EnvironmentSetupRun{
				ID: "run-1", ExecutorProfileID: "profile-1", TaskID: "setup-task", Status: status,
			}
			store := &runLaunchTestStore{stubStore: &stubStore{latestRun: run}, activeRun: run}
			svc, tasks := newRunLaunchTestService(store, nil, time.Minute)
			event := bus.NewEvent(events.ExecutorProfileDeleted, "test", map[string]interface{}{"id": "profile-1"})
			if err := svc.onProfileDeleted(context.Background(), event); err != nil {
				t.Fatalf("onProfileDeleted: %v", err)
			}
			if tasks.deleteCount != 1 {
				t.Fatalf("setup task deletes = %d, want 1", tasks.deleteCount)
			}
			if got := store.snapshot(); got.Status == taskmodels.EnvironmentSetupRunActive {
				t.Fatalf("run = %+v, want stopped", got)
			}
		})
	}
}

func TestEnvironmentSetupRunStartupRecoveryFailsAndCleansStartingRun(t *testing.T) {
	store := &runLaunchTestStore{
		stubStore: &stubStore{},
		activeRun: &taskmodels.EnvironmentSetupRun{
			ID: "run-starting", ExecutorProfileID: "profile-1", TaskID: "setup-task",
			Status: taskmodels.EnvironmentSetupRunStarting,
		},
	}
	svc, tasks := newRunLaunchTestService(store, nil, time.Minute)
	if err := svc.Recover(context.Background()); err != nil {
		t.Fatalf("Recover: %v", err)
	}
	run := store.snapshot()
	if run == nil || run.Status != taskmodels.EnvironmentSetupRunFailed ||
		!strings.Contains(run.LaunchError, "backend restarted") {
		t.Fatalf("recovered run = %+v, want failed startup run", run)
	}
	if tasks.deleteCount != 1 {
		t.Fatalf("setup task deletes = %d, want exact interrupted task cleanup", tasks.deleteCount)
	}
}

func TestEnvironmentSetupRunShutdownCancelsAndJoinsLauncher(t *testing.T) {
	store := &runLaunchTestStore{stubStore: &stubStore{}}
	launchStarted := make(chan struct{})
	launchReturned := make(chan struct{})
	svc, tasks := newRunLaunchTestService(store, launchSessionFunc(func(ctx context.Context, _ *orchestrator.LaunchSessionRequest) (*orchestrator.LaunchSessionResponse, error) {
		close(launchStarted)
		<-ctx.Done()
		close(launchReturned)
		return nil, ctx.Err()
	}), time.Minute)
	view, err := svc.StartRun(context.Background(), "profile-1", &StartRunRequest{
		Repositories:   []RunRepositoryInput{{RepositoryID: "repo-1"}},
		AgentProfileID: "agent-1",
	})
	if err != nil || view == nil || view.Status != taskmodels.EnvironmentSetupRunStarting {
		t.Fatalf("StartRun = %+v, %v, want starting", view, err)
	}
	select {
	case <-launchStarted:
	case <-time.After(time.Second):
		t.Fatal("launch worker did not start")
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := svc.Shutdown(shutdownCtx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	select {
	case <-launchReturned:
	default:
		t.Fatal("Shutdown returned before launcher stopped")
	}
	if run := store.snapshot(); run == nil || run.Status != taskmodels.EnvironmentSetupRunFailed {
		t.Fatalf("stored run = %+v, want failed launch after shutdown cancellation", run)
	}
	if tasks.deleteCount != 0 || tasks.resetCount != 1 {
		t.Fatalf("deletes = %d resets = %d, want the task kept and its environment released", tasks.deleteCount, tasks.resetCount)
	}
}

func TestEnvironmentSetupCancelRunPersistsBeforeCancellingLaunch(t *testing.T) {
	store := &runLaunchTestStore{stubStore: &stubStore{}}
	launchStarted := make(chan struct{})
	launchReturned := make(chan struct{})
	svc, tasks := newRunLaunchTestService(store, launchSessionFunc(func(ctx context.Context, _ *orchestrator.LaunchSessionRequest) (*orchestrator.LaunchSessionResponse, error) {
		close(launchStarted)
		<-ctx.Done()
		close(launchReturned)
		return nil, errors.New("launch failed while stop was requested")
	}), time.Minute)
	view, err := svc.StartRun(context.Background(), "profile-1", &StartRunRequest{
		Repositories:   []RunRepositoryInput{{RepositoryID: "repo-1"}},
		AgentProfileID: "agent-1",
	})
	if err != nil || view == nil || view.Status != taskmodels.EnvironmentSetupRunStarting {
		t.Fatalf("StartRun = %+v, %v, want starting", view, err)
	}
	select {
	case <-launchStarted:
	case <-time.After(time.Second):
		t.Fatal("launch worker did not start")
	}
	tasks.deleteErr = repoerrors.ErrTaskNotFound
	if err := svc.CancelRun(context.Background(), "profile-1", view.ID); err != nil {
		t.Fatalf("CancelRun with already-deleted task: %v", err)
	}
	select {
	case <-launchReturned:
	case <-time.After(time.Second):
		t.Fatal("launch worker did not return after cancellation")
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := svc.Shutdown(shutdownCtx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if run := store.snapshot(); run == nil || run.Status != taskmodels.EnvironmentSetupRunCancelled {
		t.Fatalf("stored run = %+v, want cancelled", run)
	}
	if tasks.deleteCount != 1 {
		t.Fatalf("setup task deletes = %d, want one", tasks.deleteCount)
	}
	if updates := store.updates(); len(updates) != 1 || updates[0] != taskmodels.EnvironmentSetupRunCancelled {
		t.Fatalf("run status updates = %v, want one cancelled update", updates)
	}
}
