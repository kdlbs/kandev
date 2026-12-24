package environmentsetup

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/auth/authn"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

type callerContextCheckTasks struct {
	*checkTestTasks
	profileContexts chan bool
	taskContexts    chan bool
}

func (t *callerContextCheckTasks) GetExecutorProfile(ctx context.Context, id string) (*taskmodels.ExecutorProfile, error) {
	identity, ok := authn.IdentityFromContext(ctx)
	owned := ok && identity.UserID == "user-1"
	t.profileContexts <- owned
	if !owned {
		return nil, errors.New("profile owner identity is required")
	}
	return t.checkTestTasks.GetExecutorProfile(ctx, id)
}

func (t *callerContextCheckTasks) CreateTask(ctx context.Context, _ *taskservice.CreateTaskRequest) (taskservice.CreateTaskResult, error) {
	identity, ok := authn.IdentityFromContext(ctx)
	t.taskContexts <- ok && identity.UserID == "user-1"
	return taskservice.CreateTaskResult{}, errors.New("stop after checking caller identity")
}

func (s *checkTestStore) GetRunningEnvironmentSetupCheck(_ context.Context, profileID string) (*taskmodels.EnvironmentSetupCheck, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.check == nil || s.check.ExecutorProfileID != profileID || s.check.Status != taskmodels.EnvironmentSetupCheckRunning {
		return nil, nil
	}
	copy := *s.check
	return &copy, nil
}

func (s *checkTestStore) CreateEnvironmentSetupCheck(_ context.Context, check *taskmodels.EnvironmentSetupCheck) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if check.ID == "" {
		check.ID = "check-1"
	}
	copy := *check
	s.check = &copy
	return nil
}

func (s *checkTestStore) SetEnvironmentSetupRevisionChecking(_ context.Context, revisionID, digest, _ string, bindings []taskmodels.EnvironmentSetupSecretBinding) (*taskmodels.EnvironmentSetupRevision, error) {
	if s.revision == nil || s.revision.ID != revisionID {
		return nil, taskmodels.ErrEnvironmentSetupRevisionNotFound
	}
	s.revision.Status = taskmodels.EnvironmentSetupRevisionChecking
	s.revision.Digest = digest
	s.revision.SecretBindings = append([]taskmodels.EnvironmentSetupSecretBinding(nil), bindings...)
	return s.revision, nil
}

func callerCheckTasks() *callerContextCheckTasks {
	return &callerContextCheckTasks{
		checkTestTasks: &checkTestTasks{
			profile:  &taskmodels.ExecutorProfile{ID: "profile-1", ExecutorID: "executor-1", Name: "Cloud"},
			executor: &taskmodels.Executor{ID: "executor-1", Type: taskmodels.ExecutorTypeMockRemote},
		},
		profileContexts: make(chan bool, 4),
		taskContexts:    make(chan bool, 4),
	}
}

func userCheckContext() context.Context {
	return authn.WithIdentity(context.Background(), authn.Identity{UserID: "user-1"})
}

func receiveIdentityResult(t *testing.T, results <-chan bool) bool {
	t.Helper()
	select {
	case ok := <-results:
		return ok
	case <-time.After(3 * time.Second):
		t.Fatal("check worker did not reach the owner-scoped operation")
		return false
	}
}

func TestApproveRevisionCheckPreservesCallerIdentity(t *testing.T) {
	store := &checkTestStore{revision: &taskmodels.EnvironmentSetupRevision{
		ID: "revision-1", ExecutorProfileID: "profile-1", Status: taskmodels.EnvironmentSetupRevisionProposed, Digest: "digest-1",
	}}
	tasks := callerCheckTasks()
	svc := newSetupTestService(store, tasks, Dependencies{})
	check, err := svc.ApproveRevision(userCheckContext(), "profile-1", "revision-1", "digest-1", nil)
	if err != nil {
		t.Fatalf("ApproveRevision: %v", err)
	}
	defer func() {
		svc.cancelCheckRunner(check.ID)
		svc.runningChecks.Wait()
	}()
	if !receiveIdentityResult(t, tasks.profileContexts) {
		t.Fatal("approval request lost its profile owner identity")
	}
	if !receiveIdentityResult(t, tasks.profileContexts) {
		t.Fatal("candidate check worker lost its profile owner identity")
	}
	if !receiveIdentityResult(t, tasks.taskContexts) {
		t.Fatal("candidate check task creation lost its profile owner identity")
	}
}

func TestStartCheckPreservesCallerIdentityForTaskCreation(t *testing.T) {
	store := &checkTestStore{}
	tasks := callerCheckTasks()
	svc := newSetupTestService(store, tasks, Dependencies{})
	check, err := svc.StartCheck(userCheckContext(), "profile-1", StartCheckRequest{Kind: string(taskmodels.EnvironmentSetupCheckAgents)})
	if err != nil {
		t.Fatalf("StartCheck: %v", err)
	}
	defer func() {
		svc.cancelCheckRunner(check.ID)
		svc.runningChecks.Wait()
	}()
	if !receiveIdentityResult(t, tasks.profileContexts) {
		t.Fatal("check request lost its profile owner identity")
	}
	if !receiveIdentityResult(t, tasks.taskContexts) {
		t.Fatal("test check task creation lost its profile owner identity")
	}
}

func TestEnvironmentSetupShutdownCancelsAndJoinsCheckRunner(t *testing.T) {
	svc := newSetupTestService(&checkTestStore{}, &checkTestTasks{}, Dependencies{})
	started := make(chan struct{})
	stopped := make(chan struct{})
	svc.startCheckRunner(context.Background(), "check-shutdown", func(ctx context.Context) {
		close(started)
		<-ctx.Done()
		close(stopped)
	})
	defer func() {
		svc.cancelCheckRunner("check-shutdown")
		select {
		case <-stopped:
		case <-time.After(3 * time.Second):
			t.Error("check runner did not stop during cleanup")
		}
	}()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("check runner did not start")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := svc.Shutdown(shutdownCtx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	select {
	case <-stopped:
	default:
		t.Fatal("Shutdown returned before the check runner stopped")
	}
}

func TestStartCheckAfterShutdownDoesNotCreateAnUnownedRunner(t *testing.T) {
	store := &checkTestStore{}
	tasks := callerCheckTasks()
	svc := newSetupTestService(store, tasks, Dependencies{})
	shutdownCtx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := svc.Shutdown(shutdownCtx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}

	check, err := svc.StartCheck(userCheckContext(), "profile-1", StartCheckRequest{Kind: string(taskmodels.EnvironmentSetupCheckAgents)})
	if err == nil {
		if check != nil {
			svc.cancelCheckRunner(check.ID)
			svc.runningChecks.Wait()
		}
		t.Fatalf("StartCheck after shutdown = %+v, want an error", check)
	}
	stored, getErr := store.GetEnvironmentSetupCheck(context.Background(), "check-1")
	if getErr != nil || stored == nil || stored.Status != taskmodels.EnvironmentSetupCheckInterrupted {
		t.Fatalf("stored check = %+v, %v; want interrupted", stored, getErr)
	}
}
